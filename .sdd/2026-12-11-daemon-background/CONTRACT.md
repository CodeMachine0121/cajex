# Contract Check — Daemon Runs in the Background

**Checked HEAD:** d94394c9ae5a752c9321df0dd4c59aa21b877225
**Reviewer:** review-agent (independent model)
**Evidence:** `PRD.md` (oracle), `AC-REPORT.md` (22/22 pass at 3aaf6cd), `test/acceptance/daemon_background_test.go`
(623 lines), unit tests in `internal/daemon`, `internal/infrastructure/{process,daemonclient}`, `cmd/cajex`; the
production code in `cmd/cajex/daemon_control.go`, `cmd/cajex/daemon.go`, `cmd/cajex/tui.go`,
`internal/daemon/control_usecase.go`, `internal/infrastructure/process/detached_process_proxy.go`.
HEAD d94394c only adds a test commit on top of the AC-REPORT head (test-only), so the AC result carries over.
Unit tests were re-run on this HEAD (`cmd/cajex`, `internal/daemon`, `internal/infrastructure/process` all `ok`).

Method: for each scenario the expected outcome was written down from the PRD first, then the asserting test and the
producing code were checked against it.

## Traceability Matrix

| Story | Scenario | Expected (from spec) | Test asserts it | Code produces it | Verdict |
|---|---|---|---|---|---|
| US-01 | Start returns once the Daemon answers | exit 0, "started" line with pid/home/log, Health Check answers | yes | `startDaemon` prints `cajex daemon started (pid, home, log)` after `Check` succeeds | conforms |
| US-01 | Survives its terminal | Daemon answers after starter's group and session are gone | yes | `Setsid: true`, child not tied to starter | conforms |
| US-01 | Detached from terminal | own session leader, stdin not a tty, `daemon.log` 0600 | yes (pid==sid, lsof//proc fd 0, mode) | `Setsid`, stdin `/dev/null`, log opened 0600 + chmod | conforms |
| US-01 | Accepts every old setting | all 11 flags reach the Daemon (e.g. `--spawn-models`) | yes (spawn with model) | start forwards raw args to `serve`, same `parseDaemonSettings` | conforms |
| US-01 | Settings from environment | env reaches the Daemon (`CAJEX_PROJECT_CONCURRENCY`) | yes | `Environment: os.Environ()` minus the Agent Token | conforms |
| US-01 | Bad setting refused | exit 2, names setting, nothing runs | yes | `parseDaemonSettings` before any spawn, returns 2 | conforms |
| US-01 | Already running not doubled | exit 0, "already running", same pid | yes | `Check` ok gives `AlreadyRunning`, no spawn | conforms |
| US-01 | Cannot come up reported | exit 1, Daemon's own error, log named, nothing runs | yes | `DaemonExitedEarlyError` carries this attempt's log text; printed with log path | conforms |
| US-01 | Still stopping keeps its home | exit 1, "already running" | yes | listener closed so `Check` unreachable, child spawned, fails on the home lock, early-exit path shows its error | conforms |
| US-01 | Leftover socket | exit 0, new Daemon answers | yes | `uds.Listen` reclaims a stale socket (unchanged) | conforms |
| US-01 | Log rotation | >= 10 MiB gives `daemon.log.1` plus a new `daemon.log` | yes | `Start` renames at `>= RotateAtBytes` (10 MiB) | conforms |
| US-02 | Stop ends gracefully | agent + Terminal stopped and recorded, process gone at return, exit 0 | yes | `StopDaemon` cancels the stop context, existing stop sequence runs, client polls `Alive(pid)` | conforms |
| US-02 | Stop when nothing runs | exit 0 "not running" | yes | unreachable gives `NotRunning` | conforms |
| US-02 | Agent may not stop | refused "for the Developer only", Daemon keeps serving | yes (CLI + raw request, HTTP 403) | `DaemonService` not in `agentServices` / `subtreeProcedures`; pinned by `TestDaemonService_IsForTheDeveloperOnly` | conforms |
| US-02 | Start again after stop | new Daemon, file-store records still there | yes | unchanged store close on stop | conforms |
| US-03 | TUI starts a missing Daemon | Daemon answers, UI opens | yes (cursor hide) | `runTui` calls `startBackgroundDaemon` before `tea.NewProgram` | conforms |
| US-03 | Daemon survives the TUI | still answers after TUI ends | yes | detached child, reaper goroutine only | conforms |
| US-03 | TUI uses a running Daemon | no second Daemon | yes | `AlreadyRunning`, silent | conforms |
| US-03 | TUI reports failure | exit 1, no UI, Daemon error and log named | yes | same early-exit path, prefix `cajex tui:` | conforms |
| US-04 | Old foreground form gone | exit 2, usage names start and stop | yes | `runDaemon` no action or unknown action gives `daemonUsage`, 2 | conforms |
| US-04 | Command list | "daemon" line describes start/stop | yes | `main.go` usage line | conforms |
| US-05 | Background agent is not Developer | Developer action refused | yes | Caller decision untouched; Daemon leads its own group (`Setpgid` no-op for a session leader, then `Getpgrp()==pid` check) | conforms |
| §4 | start <= 15 s, stop <= 30 s | limits | indirectly (suite timeouts) | `daemonControlTiming` 15 s / 30 s | conforms |
| §4 | Existing acceptance scenarios keep passing on start/stop | all pass | AC-REPORT whole suite ok | harness uses `daemon start` / `stop` | conforms |

## Gaps, shallow tests, orphans

- No clause is unasserted and no behaviour violates the PRD: **no contract violations**.
- C-1 (note, not a violation): US-01 "The log is kept from growing without bound" is specified and tested only at a
  start; a Daemon that runs for weeks is not rotated in flight. The PRD wording ("Given 10 MiB or larger ... When the
  Developer runs start") matches the code, so this is conformance; see REVIEW-REPORT N-3.
- C-2 (note): US-01 "Start returns once the Daemon answers" has no scenario for two concurrent starts; the code can
  print a pid of a child that lost the race (REVIEW-REPORT N-1). Outside the PRD.
- Orphans: the hidden `cajex daemon serve` action is in ARCH §4 and is not in the usage text by design.
- Supervisor removal: grep finds no remaining code reference to `Supervisor`, `takeSupervisorLink` or
  `CAJEX_DAEMON_SUPERVISED`; only historical SDD docs and one explanatory test comment mention it.

**Verdict: CONFORMS (24 clauses, 0 violations, 0 gaps).**
