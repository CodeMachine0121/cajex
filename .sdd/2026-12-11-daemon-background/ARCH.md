# Daemon Runs in the Background — Architecture Design

**Status:** Confirmed (autonomous run: approved by main-agent)
**Source PRD:** `.sdd/2026-12-11-daemon-background/PRD.md`
**Tech context:** Go 1.27 · Package-by-Feature · Connect-RPC over UDS · single `cajex` binary · macOS + Linux

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** the Daemon is always a detached process (own session, stdin `/dev/null`, output to
  `<home>/daemon.log`) started by one use case that `cajex daemon start` and `cajex tui` share, and stopped by a
  Developer-only RPC that triggers the very stop path a terminate signal triggers.
- **Guiding principle:** one way in, one way out.
  - **Starting** is `daemon.DaemonControlUseCase.Start` — the CLI and the TUI never spawn or poll by themselves.
  - **Stopping** is `DaemonService.StopDaemon` → the composition root's stop request → the existing stop sequence
    (StopBegins → StopStages → serving ends → jobs → store). No second stop sequence is written.
  - **Who may stop** is decided by the existing Caller Guard: `DaemonService` is simply not on the agent allow-list.

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `proto/cajex/daemon/v1/daemon.proto` | **Add** | `service DaemonService { rpc StopDaemon(StopDaemonRequest) returns (StopDaemonResponse); }`, `StopDaemonResponse { int32 process_id = 1; }`. Regenerate with `go generate ./...` (`go tool buf`). |
| `internal/daemon` | **Modify** | Gains the Daemon Stop service (use case + delivery) and the Daemon Control use case the clients run; `HomeDomain` gains `LogPath()` and `RotatedLogPath()`. |
| `internal/infrastructure/daemonclient` | **Add file** | `DaemonControlProxy`: Health Check and StopDaemon over a socket path. |
| `internal/infrastructure/process` | **Add file** | `DetachedProcessProxy`: start a detached child, rotate/open the log, probe a process id. |
| `cmd/cajex/daemon.go`, `cmd/cajex/daemon_control.go` | **Modify / Add** | `cajex daemon start|stop|serve` dispatch (in `daemon_control.go`); settings parsing shared by `start` (validate only) and `serve` (run); `serve` is today's `runDaemon` plus the stop request; registers `daemon.Register`. |
| `cmd/cajex/daemon_supervisor.go` (+ test) | **Delete** | The detached Daemon leads its own session; the Supervisor, its link pipe and `CAJEX_DAEMON_SUPERVISED` go. |
| `cmd/cajex/tui.go` | **Modify** | Ensure a Daemon runs (via `DaemonControlUseCase.Start`) before the UI opens. |
| `cmd/cajex/main.go` | **Modify** | Usage line for `daemon`: "start or stop the Cajex daemon". |
| `internal/authorization`, Caller Guard | **Not touched** | `DaemonService` is absent from `agentServices` / `subtreeProcedures` → Developer-only by default. A composition-root unit test pins this. |
| `test/acceptance/` | **Modify (ac-agent)** | Harness starts with `cajex daemon start`, stops with `cajex daemon stop`; Supervisor scenarios replaced by PRD US-01 / US-05. |

## 3. New Classes / Modules

| Name | Kind | Responsibility | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `daemon.IStopRequester` | Interface (`daemon/repository.go`) | `RequestStop()` — ask the running Daemon to begin its stop; returns at once | implemented in `cmd/cajex/daemon.go` (cancels the stop context) | US-02 |
| `daemon.DaemonStopUseCase` | UseCase (`daemon/stop_usecase.go`) | `Stop(ctx) DaemonStopDto{ProcessID}`: requests the stop, answers with the Daemon's process id | `IStopRequester` | US-02 |
| `daemon.Handler` + `daemon.Register(mux, Deps{StopRequester, ProcessID})` | Delivery (`daemon/delivery.go`) | Connect-RPC `StopDaemon` | `DaemonStopUseCase` | US-02 |
| `daemon.IDaemonControlProxy` | Interface | `Check(ctx, socketPath) error` (nil = answered), `StopDaemon(ctx, socketPath) (processID int, err error)`; unreachable → `ErrDaemonUnreachable`; Caller Guard refusal → `ErrDeveloperOnly`-like domain error carrying the server's message (`domainerror.PermissionDenied`) | `daemonclient.DaemonControlProxy` | US-01..03 |
| `daemon.IDetachedProcessProxy` | Interface | `Start(DetachedLaunchVo) (IDetachedProcess, error)`; `IsAlive(processID int) bool` | `process.DetachedProcessProxy` | US-01, US-02 |
| `daemon.IDetachedProcess` | Interface | `ProcessID() int`; `Exited() <-chan int` (exit code, closed once reaped); `NewOutput() string` (log text written since this start); `Terminate()`; `Kill()`. The proxy reaps every started program in a background goroutine from `Start` on, so a stopped Daemon never lingers as a zombie of a long-lived starter such as the TUI (no separate `Detach()`) | — | US-01, US-03 |
| `daemon.DetachedLaunchVo` | VO | Program path, arguments, environment, log path, rotated log path, rotate-at size (10 MiB) | — | US-01 |
| `daemon.ControlTimingVo` | VO | Start limit 15 s, stop limit 30 s, kill grace 5 s, poll interval 50 ms (tests pass short ones) | — | §4 |
| `daemon.DaemonControlUseCase` | UseCase (`daemon/control_usecase.go`) | `Start(ctx, StartDaemonDto{Home HomeDomain, ProgramPath, Arguments, Environment}) (DaemonStartDto{Status: Started/AlreadyRunning, ProcessID, LogPath}, error)`; `Stop(ctx, HomeDomain) (DaemonStopResultDto{Status: Stopped/NotRunning, ProcessID}, error)`. Errors: `ErrDaemonExitedEarly` (wraps exit code + new log output), `ErrDaemonStartTimedOut`, `ErrDaemonStopTimedOut`, permission refusal passed through | both proxies, `ControlTimingVo` | US-01..03 |
| `daemonclient.DaemonControlProxy` | Proxy | Connect clients for Health and Daemon services over `uds.NewHTTPClient(socketPath)`; maps a failed dial to `ErrDaemonUnreachable` and a connection that broke off later to `ErrDaemonConnectionLost`, `PermissionDenied` to the domain refusal | gen clients | — |
| `process.DetachedProcessProxy` | Proxy | Creates the home log owner-only (`0600`, append; chmod an existing one), renames a log ≥ rotate size to `daemon.log.1` first; `exec.Command` with `SysProcAttr{Setsid: true}`, `Stdin` = `/dev/null`, `Stdout`/`Stderr` = the log; environment minus `CAJEX_AGENT_TOKEN`; a goroutine `Wait`s and publishes the exit code; `Alive` = `kill(pid, 0)` succeeds | `os/exec`, `syscall` | US-01 |

## 4. Flows

**`cajex daemon start [daemon flags]`** (`cmd/cajex/daemon.go`)
1. Parse and validate every daemon flag with the same function `serve` uses (`parseDaemonSettings`); a bad flag → exit 2, nothing started.
2. Resolve the home; create it `0700` (as `serve` does) so the log can be opened.
3. `DaemonControlUseCase.Start` with `ProgramPath` = resolved `os.Executable()`, `Arguments` = `["daemon","serve", <the original flags>...]`, `Environment` = `os.Environ()`:
   1. `Check` answers → `AlreadyRunning` (no spawn).
   2. `Start` the detached child, then poll `Check` every interval until it answers (→ `Started`), the child exits (→ `ErrDaemonExitedEarly` with `NewOutput()`), or the start limit passes (→ `Terminate()`, after the kill grace `Kill()`, → `ErrDaemonStartTimedOut`).
4. Print per §5 and exit 0 / 1.

**`cajex daemon stop [--home]`** → `DaemonControlUseCase.Stop`: `StopDaemon` unreachable → `NotRunning`; refused → exit 1 with the server's message; else poll `IsAlive(processID)` until false (→ `Stopped`) or the stop limit (→ `ErrDaemonStopTimedOut`).

**`cajex daemon serve [daemon flags]`** (hidden) = today's `runDaemon` minus the Supervisor link. The run context is cancelled by SIGINT, SIGTERM **or** the stop request: `stopRequested, requestStop := context.WithCancel(...)`; `daemon.Register(mux, daemon.Deps{StopRequester: <type wrapping requestStop>, ProcessID: os.Getpid()})` is wired in `registerFeatures` (one more line, `featureSettings` gains the requester). `uds.Serve` already lets the in-flight StopDaemon answer finish before serving ends. Setpgid stays (a session leader already leads its group; a `serve` run from a script still gets its own group).

**`cajex tui [--home]`** — before `tea.NewProgram`: `DaemonControlUseCase.Start` with `Arguments` = `["daemon","serve"]` plus `--home <dir>` when chosen; `Started` → one line on stderr; `AlreadyRunning` → silent; error → §5 failure text with prefix `cajex tui:`, exit 1, UI not opened.

**`cajex daemon` / `cajex daemon <other>`** → usage (§5) on stderr, exit 2.

## 5. User-facing texts (exact)

| Case | Stream | Text | Exit |
|---|---|---|---|
| started | stdout | `cajex daemon started (pid <n>, home <dir>, log <dir>/daemon.log)` | 0 |
| already running | stdout | `cajex daemon is already running (home <dir>)` | 0 |
| exited early | stderr | `cajex daemon: the daemon did not start (exit <code>); log <file>` then the log output of this attempt | 1 |
| start timed out | stderr | `cajex daemon: the daemon did not answer within 15s; log <file>` | 1 |
| stopped | stdout | `cajex daemon stopped (home <dir>)` | 0 |
| not running | stdout | `cajex daemon is not running (home <dir>)` | 0 |
| the answer broke off (start too) | stderr | `cajex daemon: connection to the cajex daemon was lost; it may still be running` | 1 |
| refused | stderr | `cajex daemon: this action is for the Developer only` | 1 |
| stop timed out | stderr | `cajex daemon: the daemon did not end within 30s (pid <n>)` | 1 |
| TUI started it | stderr | `cajex tui: started the daemon (pid <n>, log <file>)` | — |
| TUI failure | stderr | as the two start failures, prefix `cajex tui:` | 1 |
| usage | stderr | `usage: cajex daemon <start\|stop> [flags]` + one line per action | 2 |

The `start` line is the acceptance harness's source of the Daemon's process id; `daemon.log` is its source of the
Daemon's own output.

## 6. Security

- `StopDaemon` is Developer-only through the unchanged Caller Guard default; a composition-root unit test asserts the
  procedure is in neither `agentServices` nor `subtreeProcedures`.
- The log is owner-only, inside the owner-only home; the Daemon already logs no secrets.
- The child never inherits an Agent Token; the start arguments are cajex's own flags passed as an argv (no shell).
- The Daemon still leads its own process group (now via its own session), so the Caller decision's "a program the
  Daemon runs is not the Developer" rule is unchanged.

## 7. Testing

- Unit (`internal/daemon`): `DaemonControlUseCase` table tests with `MockDaemonControlProxy`, `MockDetachedProcessProxy`,
  `MockDetachedProcess` — already running, started, exited early, timed out (terminate then kill), stop not running,
  stopped, stop timed out, refused. `DaemonStopUseCase` with `MockStopRequester`. `HomeDomain.LogPath`.
- Unit (`internal/infrastructure/process`): detached start against a tiny helper (e.g. `/bin/sh -c`) — own session,
  stdin is `/dev/null`, log `0600`, rotation at the threshold, `CAJEX_AGENT_TOKEN` dropped.
- Unit (`cmd/cajex`): dispatch/usage, flag validation exit 2, Developer-only registration.
- Acceptance: PRD scenarios through the binary only.

## 8. Docs to update

`README.md`, `docs/tech-stack.md` (process model + a spec correction entry), `docs/progress.md`, `.sdd/UL-MAP.md`
(Daemon, Daemon Log, Daemon Start, Daemon Stop), `.sdd/PLAYBOOK.md` and `CLAUDE.md` (`cajex daemon start
--spawn-models`), `.sdd/REVIEW.md` Sensitive paths (`internal/daemon/**` stop service, `cmd/cajex/daemon.go` remains).
