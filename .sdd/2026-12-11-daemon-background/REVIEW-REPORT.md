# Review Report — Daemon Runs in the Background

**Reviewed HEAD:** d94394c9ae5a752c9321df0dd4c59aa21b877225 (diff `origin/main...HEAD`, `gen/**`, `go.sum`, `.sdd/**` excluded)
**Reviewer:** review-agent (independent model), round 1
**Inputs:** `ARCH.md`, `.sdd/REVIEW.md`, `CONTRACT.md`

## Verdict: PASS

No Important finding, no contract violation. Three Nits, one Pre-existing note.

## Tool results

| Check | Result |
|---|---|
| `go build ./... && go vet ./...` | clean |
| `go test ./...` | all packages `ok` (cmd/cajex, internal/daemon, internal/infrastructure/process re-run with `-count=1`: ok) |
| `golangci-lint run` | 0 issues |
| `gosec` (`./cmd ./internal/daemon ./internal/infrastructure/process ./internal/infrastructure/daemonclient`) | one G101 on `agentTokenEnvironment = "CAJEX_AGENT_TOKEN"` (`detached_process_proxy.go:16`): false positive, the constant is an environment variable *name*. Gosec also printed export-data import warnings (toolchain mismatch), so its coverage is partial |
| `go test -tags acceptance` | AC-REPORT shows 22/22 at 3aaf6cd; HEAD adds only a test commit |

## Focus-area checks (all pass)

- **StopDaemon Developer-only.** `daemon.Register` is mounted on the mux; `DaemonService` is in neither `agentServices`
  (`cmd/cajex/daemon.go:124`) nor `subtreeProcedures` (`:128`); the Caller Guard code is untouched;
  `daemon_control_test.go:20` pins both facts; the acceptance test proves a 403 for an agent's raw request.
- **Detached spawn.** `detached_process_proxy.go:52-60`: argv exec (no shell), `Setsid`, stdin `/dev/null`, stdout and stderr
  to the log, `CAJEX_AGENT_TOKEN` filtered by exact `NAME=` prefix. The program path is `os.Executable()` with links
  resolved, arguments are the Developer's own flags.
- **Log.** Opened `0600`, `Chmod(0600)` on an existing file (`:34-41`), inside the `0700` home; rotation by rename keeps
  the mode. No secrets are newly logged.
- **Caller decision / process group.** `serveDaemon` still checks `Getpgrp() == Getpid()`; a session leader satisfies
  it, so every program the Daemon runs keeps the Daemon as group and is never the Developer.
- **Stop path.** `RequestStop` cancels the same context SIGINT/SIGTERM cancel, so StopBegins, StopStages, serve end,
  jobs, store run in the existing order (`daemon.go:421-437`). The handler returns at once; `uds.Serve` uses
  `Shutdown` (graceful), so the in-flight StopDaemon reply is written before connections close.
- **Pid polling / zombies.** `Alive` = `kill(pid,0)` (EPERM counts as alive). Every started child is reaped by a goroutine
  from `Start` on (`:65, :85`), so a Daemon started by the long-lived TUI never lingers as a zombie; the `daemon start`
  starter exits and init reaps.
- **Start timeout.** `control_usecase.go:52-60`: SIGTERM, wait the kill grace, `Kill`, wait for the reaped exit, then
  `ErrDaemonStartTimedOut`; the `exited` channel is buffered(1) so the reaper never blocks.
- **Early-exit output.** `NewOutput` reads the log from the offset recorded before the start, so only this attempt's text is
  shown, plus the log path (`daemon_control.go:93-96`).
- **Flag validation.** `start` validates with the same `parseDaemonSettings` as `serve` and exits 2 before any spawn or
  home creation side effect beyond `prepareHome`; usage exits 2.
- **TUI auto-start.** `tui.go` calls the shared `startBackgroundDaemon`; failure exits 1 before the UI opens.
- **Supervisor removal.** No dead references in code (`grep -i supervis` hits only historical SDD docs and a comment).
- **Architecture rules.** `internal/daemon` imports no infrastructure; proxies sit in `internal/infrastructure`; mocks embed
  `mock.Mock` only; interfaces named by capability; no static factories on models.
- **Docs.** README, CLAUDE.md, tech-stack, progress, UL-MAP updated and consistent with the code.

## Findings

### Important
None.

### Nit

- **N-1 `internal/daemon/control_usecase.go:48-64`.** Two clients start at once (for example `cajex tui` in two terminals, or
  `daemon start` while a TUI auto-starts). Client B spawns a child that exits at once on the home lock (exit 1), but the
  loop re-checks health first, so it sees A's Daemon answer and returns `Started` with B's dead child's pid, and prints
  "started (pid X)" for a process that is gone. Harmless to the Daemon, wrong in the message. Fix: when the check
  succeeds, test `Exited()` non-blockingly and report `AlreadyRunning` if the child already ended.
- **N-2 `cmd/cajex/daemon_control.go:95`.** The early-exit text is the Daemon's log read back and written to the
  Developer's terminal without `terminaltext`. Today the text is the Daemon's own start-up errors (which can embed a
  Developer-supplied `--database` / `--worktree-home` path), so the exposure is small, but `.sdd/REVIEW.md` requires
  repository- or agent-derived text to pass the filter. Cheap hardening: wrap with `terminaltext`.
- **N-3 `internal/infrastructure/process/detached_process_proxy.go:29`.** The log rotates only at a start. A Daemon that
  runs for months with chatty logging (for example a Cleanup job error every interval) grows `daemon.log` unbounded
  between starts. Matches the PRD wording; consider in-flight rotation later.

### Pre-existing

- **P-1 `cmd/cajex/daemon.go` (`--database`, `--home`).** A program an agent runs can itself run `cajex daemon start --home <other>
  --database <real db>` and become the "Developer" of that new Daemon. It could equally open the owner-readable
  database file directly, so the Agent Subtree boundary is unchanged by this feature; recorded for the isolation
  model, not a regression.

## Security pass summary

No network listener added (UDS only); no string-built shell or SQL; no secret written to log or output; the child never
inherits an Agent Token; the new RPC is Developer-only by default-deny; the log and home are owner-only; no
started process is left behind on a normal stop (timeout path ends it; reaper collects it).
