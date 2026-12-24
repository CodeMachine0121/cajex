# Agent Runtime — Architecture Design

**Status:** Confirmed (autonomous run)

> **Superseded in part (2026-12-10):** later changes: after an agent ends only the 20 most recently ended agents keep their output (an older one replays empty) — PR #23; agent actions are Developer-only — PR #21, except an agent's own Agent Subtree (stop, watch, type into, resize its Sub-agents) — PR #25; agents started by Cajex run without Claude Code prompt suggestions — PR #13. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Source PRD:** `.sdd/2026-12-09-agent-runtime/PRD.md`
**Tech context:** Go 1.27 · package-by-feature · Connect-RPC over UDS · GORM + glebarez/sqlite · `github.com/creack/pty`
**Binding conventions:** `.sdd/2026-12-09-skeleton/ARCH.md` §6 (proto layout, `Register(mux, Deps)`, persistence, domain errors, harness).

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** an `agent` feature whose `AgentUseCase` starts programs through an `IProcessProxy` (PTY + own
  session/process group), pumps each agent's output into a per-agent `ScrollbackDomain` (2 MiB ring + live watcher
  fan-out), persists `Agent` records through `IAgentRepository`, and exposes start / list / get / stop / input / resize /
  stream over Connect-RPC — plus `cajex agent …` CLI commands that are thin Connect clients.
- **Guiding principle:** **the live process is hidden behind one deep seam.** Everything OS-specific (PTY, `Setsid`,
  group signals, wait-status → exit code, environment merge, draining output after exit) lives in
  `internal/infrastructure/pty`; everything about output history and watchers lives in `ScrollbackDomain`; the use case
  only sequences them. F5 (spawn), F6 (freeze = `SIGSTOP` the group), F9 (attach = stream + input + resize) are
  additions on top of these three, not rewrites.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `proto/cajex/agent/v1/agent.proto` + `gen/cajex/agent/v1/...` | **Add** | `AgentService` contract (generated code committed) |
| `internal/agent/` | **Add** | entity, domain, dto, repository (interfaces), mocks, usecase, delivery |
| `internal/infrastructure/pty/` | **Add** | `ProcessProxy` implementing `agent.IProcessProxy` with `creack/pty` |
| `internal/infrastructure/sqlite/agent_repository.go` | **Add** | `AgentRepository` (AutoMigrates `agent.Agent`) |
| `internal/infrastructure/uds/client.go` | **Add** | `NewHTTPClient(socketPath)` h2c-over-UDS client for CLI commands (anticipated in F0 ARCH §8). If `main` already has an equivalent at rebase time, use it instead |
| `cmd/cajex/daemon.go` | **Modify** | `registerFeatures` gains the agent line and returns **stop hooks**; `runDaemon` runs the hooks when a stop signal arrives, *before* the HTTP graceful shutdown and the store close |
| `cmd/cajex/main.go` | **Modify** | dispatch `agent`; usage lists `agent` |
| `cmd/cajex/agent.go` | **Add** | `runAgent(args, stdout, stderr)`: `start` / `list` / `stop` / `logs` |
| `go.mod` | **Modify** | add `github.com/creack/pty` |
| `test/acceptance/agent_test.go` | **Add** (ac-agent) | one subtest per PRD scenario |
| `.sdd/UL-MAP.md` | **Modify** | add *Watcher*, *Exit Code*, *Exit Reason*; Agent Status note |
| `internal/project`, worktree, token, attach, tui | **Not touched** | Other features; project id is an opaque string |
| `test/acceptance/harness.go` | **Not touched** | existing API suffices (`WithHome` + `WithFileDatabase` + `Kill` for restarts, `RunCLI`/`StartCLI` with `CAJEX_HOME`) |

---

## 3. New Classes / Modules

### 3.1 Proto (`package cajex.agent.v1`)

```proto
service AgentService {
  rpc StartAgent(StartAgentRequest) returns (StartAgentResponse);
  rpc ListAgents(ListAgentsRequest) returns (ListAgentsResponse);
  rpc GetAgent(GetAgentRequest) returns (GetAgentResponse);
  rpc StopAgent(StopAgentRequest) returns (StopAgentResponse);
  rpc SendInput(SendInputRequest) returns (SendInputResponse);
  rpc ResizeAgent(ResizeAgentRequest) returns (ResizeAgentResponse);
  rpc StreamOutput(StreamOutputRequest) returns (stream StreamOutputResponse);
}
message TerminalSize { uint32 columns = 1; uint32 rows = 2; }
message Agent {
  string agent_id = 1; string project_id = 2; string name = 3; string working_directory = 4;
  string command = 5; repeated string args = 6;
  AgentStatus status = 7;
  optional int32 exit_code = 8;          // set only when the process ended and its code is known
  ExitReason exit_reason = 9;            // UNSPECIFIED while not exited
  int64 created_at_unix_milli = 10;
  int64 exited_at_unix_milli = 11;       // 0 while not exited
}
enum AgentStatus { AGENT_STATUS_UNSPECIFIED = 0; AGENT_STATUS_STARTING = 1; AGENT_STATUS_RUNNING = 2; AGENT_STATUS_EXITED = 3; }
enum ExitReason { EXIT_REASON_UNSPECIFIED = 0; EXIT_REASON_PROCESS_EXITED = 1; EXIT_REASON_STOPPED = 2; EXIT_REASON_INTERRUPTED_BY_RESTART = 3; }
message StartAgentRequest {
  string project_id = 1; string name = 2; string working_directory = 3;
  string command = 4;                    // empty → "claude"
  repeated string args = 5;
  map<string, string> env = 6;
  TerminalSize size = 7;                 // absent → 80×24; present → both 1..1000
}
message StartAgentResponse { Agent agent = 1; }
message ListAgentsRequest { string project_id = 1; }   // empty → all
message ListAgentsResponse { repeated Agent agents = 1; }
message GetAgentRequest { string agent_id = 1; }      message GetAgentResponse { Agent agent = 1; }
message StopAgentRequest { string agent_id = 1; }     message StopAgentResponse { Agent agent = 1; }
message SendInputRequest { string agent_id = 1; bytes data = 2; }   message SendInputResponse {}
message ResizeAgentRequest { string agent_id = 1; TerminalSize size = 2; }  message ResizeAgentResponse {}
message StreamOutputRequest { string agent_id = 1; }
message StreamOutputResponse { bytes data = 1; }
```

No well-known types (keeps buf managed mode trivial). `ResizeAgent` with an absent `size` is `invalid terminal size`.

### 3.2 Files

```text
internal/agent/
├── entity.go           # Agent (GORM) + ToDomain()
├── domain.go           # sentinels, AgentStatus, ExitReason, TerminalSizeVo, AgentDomain, ScrollbackDomain, WatchDomain
├── dto.go              # StartAgentDto, AgentDto, ProcessSpecDto
├── repository.go       # IAgentRepository, IProcessProxy, IRunningProcess, ProcessSignal
├── repository_mock.go  # MockAgentRepository, MockProcessProxy, MockRunningProcess (testify/mock only)
├── usecase.go          # AgentUseCase (+ unexported runningAgent bookkeeping)
├── usecase_test.go  domain_test.go  delivery_test.go
└── delivery.go         # Handler, Deps, Register
internal/infrastructure/pty/process_proxy.go (+ _test)      # ProcessProxy, runningProcess
internal/infrastructure/sqlite/agent_repository.go (+ _test) # AgentRepository
internal/infrastructure/uds/client.go (+ _test)              # NewHTTPClient
cmd/cajex/agent.go (+ agent_test.go)
```

### 3.3 Units

| Name | Kind | Responsibility | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `agent.Agent` | Entity | `ID string` (primary key), `ProjectID` (indexed), `Name`, `WorkingDirectory`, `Command`, `Arguments []string` (`serializer:json`), `Status string`, `ExitCode *int`, `ExitReason string`, `CreatedAt`, `ExitedAt *time.Time`. Extra env and size are **not** persisted (env may hold secrets; size is live state). `ToDomain()` | — | US-06, US-07 |
| `TerminalSizeVo` | VO | `NewTerminalSizeVo(columns, rows uint32) (TerminalSizeVo, error)`: both 1..1000 else `ErrInvalidTerminalSize`. `DefaultTerminalSize` 80×24 | — | US-01, US-05 |
| `AgentDomain` | Domain | `NewAgentDomain(StartAgentDto, now time.Time) (*AgentDomain, error)`: validates project (`ErrProjectRequired`), defaults command `claude`, name = `filepath.Base(command)`, size; generates the id (`crypto/rand`, 12 hex chars). Status `starting`. `ProcessSpec() ProcessSpecDto`; `MarkRunning()`; `MarkExited(code int, reason ExitReason, now)`; `MarkInterrupted(now)` (status exited, no code, reason `interrupted_by_restart`); `IsExited()`; `ToEntity()`; `ToDto()` | — | US-01, US-02, US-07 |
| `ScrollbackDomain` | Domain (stateful, mutex) | `NewScrollbackDomain(capacity int)` (2 MiB in production). `Write(p)` appends to a ring keeping the newest `capacity` bytes and fans a **copy** out to every watcher; a watcher whose channel buffer (256 chunks) is full is dropped (channel closed, `Err()` = `ErrWatcherTooSlow`). `Watch() (replay []byte, *WatchDomain)` snapshots the ring and registers the watcher **under the same lock** (no gap, no duplicate). `Close()` marks finished and closes every watcher; `Watch()` after `Close` returns the replay and an already-closed watcher. `WatchDomain.Output() <-chan []byte`, `Err() error`, `Stop()` (unregister) | — | US-04 |
| `IAgentRepository` | Interface | `Create(ctx, *Agent) error`, `Update(ctx, *Agent) error`, `FindByID(ctx, id) (*Agent, error)` (`ErrAgentNotFound` when missing), `FindAll(ctx, projectID string) ([]Agent, error)` (empty → all; ordered `created_at` ascending), `FindActive(ctx) ([]Agent, error)` (status `starting` or `running`) | — | US-06, US-07 |
| `IProcessProxy` | Interface | `Start(ProcessSpecDto) (IRunningProcess, error)`. Maps a missing/non-directory working dir → `ErrWorkingDirectoryMissing`, any other start failure → wrapped `ErrCannotStart` | — | US-01 |
| `IRunningProcess` | Interface | `Read(p) (int, error)` — PTY output; returns `io.EOF` once output is finished. `Write(p) (int, error)` — input. `Resize(TerminalSizeVo) error`. `Signal(ProcessSignal) error` — to the **whole process group** (`Terminate`, `Kill`). `Wait() int` — blocks until the process exits, returns the exit code (signal → 128+n). `Close() error` — releases the PTY (unblocks `Read`) | — | US-02, US-03, US-05 |
| `ProcessSpecDto` | DTO | `Command`, `Arguments`, `WorkingDirectory`, `Environment map[string]string` (extras only), `Size TerminalSizeVo` | — | US-01 |
| `AgentUseCase` | UseCase (owns live state) | Fields: repository, proxy, `stopGracePeriod` (5 s), mutex + `map[id]*runningAgent`. Methods below | all above | all |
| `runningAgent` (unexported, `usecase.go`) | Bookkeeping | `domain *AgentDomain`, `process IRunningProcess`, `scrollback *ScrollbackDomain`, `stopRequested bool`, `done chan struct{}` (closed after the exit is persisted) | — | US-02…05 |
| `pty.ProcessProxy` | Infrastructure | `exec.Command` + `pty.StartWithAttrs(cmd, size, &SysProcAttr{Setsid: true, Setctty: true})` — **Setsid gives the agent its own session and process group** (pgid = pid; `Setpgid` cannot be combined with `Setsid`). Env = `os.Environ()` + `TERM=xterm-256color` + extras, **later keys win** (dedupe by key). `Stat(dir)` first for `ErrWorkingDirectoryMissing`. `Signal` → `syscall.Kill(-pid, sig)` (ignore `ESRCH`). `Read` maps `EIO` (Linux after slave close) to `io.EOF`. `Wait` converts `syscall.WaitStatus` | `creack/pty` | US-01…05 |
| `sqlite.AgentRepository` | Infrastructure | `NewAgentRepository(db) (*AgentRepository, error)` AutoMigrates `agent.Agent`; GORM API only; `gorm.ErrRecordNotFound` → `agent.ErrAgentNotFound` | GORM | US-06, US-07 |
| `agent.Handler`, `Deps`, `Register` | Delivery | proto ↔ DTO; `StreamOutput` sends the replay (chunks ≤ 32 KiB) then live chunks until the watcher closes or the request context ends; watcher dropped as too slow → stream ends with `ErrWatcherTooSlow` | `AgentUseCase`, `rpcerror` | all |
| `uds.NewHTTPClient(socketPath)` | Infrastructure | h2c `http.Client` dialing the socket (same as harness dialer) | — | US-08 |
| `runAgent` (`cmd/cajex/agent.go`) | CLI (composition root side) | Flags per sub-command, socket from `daemon.NewHomeDomain(--home, $CAJEX_HOME, userHome).SocketPath()`, Connect client, output formatting, exit codes | `agentv1connect` client | US-08 |

### 3.4 `AgentUseCase` methods

| Method | Behaviour |
| :--- | :--- |
| `Start(ctx, StartAgentDto) (AgentDto, error)` | `NewAgentDomain` → `proxy.Start(spec)` (error → return it, nothing recorded) → `MarkRunning` → `repository.Create` (error → `Signal(Kill)`, `Close`, return error) → register `runningAgent` → start **pump** (`Read` → `scrollback.Write` until EOF/error) and **waiter** goroutines → return dto |
| waiter goroutine | `code := process.Wait()`; wait for the pump to finish, at most 1 s (helpers may hold the PTY open); `process.Close()`; reason = `stopped` if `stopRequested` else `process_exited`; `MarkExited`; `repository.Update` with a **background** context (error → `slog` log, keep going); remove from the live map; `scrollback.Close()`; `close(done)`. Order matters: a watcher's stream ending implies the record already says exited |
| `List(ctx, projectID)` / `Get(ctx, id)` | Repository read → `ToDomain().ToDto()`. Records are the single source of truth (live agents are written on every transition) |
| `Stop(ctx, id) (AgentDto, error)` | Live? → set `stopRequested`, `Signal(Terminate)`, wait `done` up to `stopGracePeriod` **or `ctx` done**, then `Signal(Kill)` and wait `done`. Not live → `Get` (exited → unchanged; not found → `ErrAgentNotFound`). Returns the fresh record |
| `SendInput(ctx, id, data)` / `Resize(ctx, id, size)` | Size validated first (`ErrInvalidTerminalSize`). Live → `process.Write` / `process.Resize`. Not live → `FindByID`: exists → `ErrAgentNotRunning`, else `ErrAgentNotFound` |
| `Watch(ctx, id) ([]byte, *WatchDomain, error)` | Live → `scrollback.Watch()`. Not live but recorded → the **last scrollback of agents that exited during this daemon's life is kept** in a `map[id]*ScrollbackDomain` (closed) so a late watcher still gets the replay (PRD "watching an exited agent replays its output"); after a restart the replay is empty. Unknown → `ErrAgentNotFound` |
| `RecoverInterrupted(ctx) error` | `FindActive` → `MarkInterrupted` → `Update` each. Called once by `Register` before serving |
| `StopAll(ctx)` | `Stop` every live agent concurrently with the given ctx (the caller's deadline shortens the grace) and wait for all |

Kept scrollbacks of exited agents are bounded by the same 2 MiB each; this memory is released on daemon restart.
(Eviction policy for very many exited agents is deferred — see §8.)

### 3.5 Sentinels (`domain.go`)

| Sentinel | Kind | Message |
| :--- | :--- | :--- |
| `ErrProjectRequired` | `InvalidArgument` | `project is required` |
| `ErrWorkingDirectoryMissing` | `InvalidArgument` | `working directory does not exist` |
| `ErrInvalidTerminalSize` | `InvalidArgument` | `invalid terminal size` |
| `ErrCannotStart` | `FailedPrecondition` | `cannot start program` (the proxy wraps it: `fmt.Errorf("%w: %s", ErrCannotStart, cause)` — the interceptor only sees the sentinel message, which is fine) |
| `ErrAgentNotFound` | `NotFound` | `agent not found` |
| `ErrAgentNotRunning` | `FailedPrecondition` | `agent is not running` |
| `ErrWatcherTooSlow` | `ResourceExhausted` | `watcher fell behind and was disconnected` |
| `ErrDaemonStopping` | `FailedPrecondition` | `daemon is stopping` (round-1 fix: `StopAll` sets a closing flag under the use-case mutex). *2026-12-10 debt sweep:* only a start that begins after the flag is refused; a start already in flight returns its agent (its caller may have set things up for it, e.g. a cut worktree), and `StopAll`, which waits for in-flight starts, stops it. |

Note: check how `rpcerror` treats wrapped domain errors — it must use `errors.As`, so wrapped sentinels keep their kind.

---

## 4. Modified Components

### 4.1 `cmd/cajex/daemon.go`

```go
// registerFeatures is the only place features are wired: one statement (or one block) per feature.
// It returns stop hooks that run when the daemon is asked to stop, before serving ends and before the store closes.
func registerFeatures(mux *http.ServeMux, store *gorm.DB, programVersion string) ([]func(context.Context), error) {
	health.Register(mux, health.Deps{Version: programVersion})
	agentRepository, err := sqlite.NewAgentRepository(store)
	if err != nil { return nil, err }
	stopAgents, err := agent.Register(mux, agent.Deps{AgentRepository: agentRepository, ProcessProxy: pty.NewProcessProxy()})
	if err != nil { return nil, err }
	return []func(context.Context){stopAgents}, nil
}
```

`runDaemon`: `serveCtx, cancelServe := context.WithCancel(context.Background())`; a goroutine waits for the signal
context, runs every stop hook with a **3 s** deadline (keeps the whole daemon stop under the harness's 5 s), then
`cancelServe()`. `uds.Serve(serveCtx, …)`. Running agents are therefore stopped (their streams end) before HTTP shutdown,
and their exits are persisted before the store closes.

`agent.Register(mux, deps) (func(context.Context), error)`: builds the use case, runs `RecoverInterrupted` (error →
returned, daemon exits 1), mounts the handler with the error interceptor, returns `useCase.StopAll`.

> Rebase note: F1/F2 also edit `registerFeatures`. Keep every feature's lines; the return type above (slice of stop
> hooks) is additive — features without hooks simply don't append.

### 4.2 `cmd/cajex/main.go`

`case "agent": return runAgent(args[1:], stdout, stderr)`; usage line `agent     manage agents (start, list, stop, logs)`.

### 4.3 CLI behaviour (`cmd/cajex/agent.go`)

| Command | Behaviour |
| :--- | :--- |
| `cajex agent start --project <project> --dir <path> [--name <n>] [--home <dir>] -- <program> [args…]` | missing `--project` or `--dir` → stderr `cajex agent start: --project and --dir are required`, exit 2. `--dir` made absolute. No program → server default. Prints `<agent_id>\n`, exit 0 |
| `cajex agent list [--project <project>] [--home <dir>]` | `<project>` is an id or name, resolved by the daemon through the project reader; unknown → `cajex agent: project not found`, exit 1. `text/tabwriter` table: header `ID  PROJECT  NAME  STATUS  EXIT`; status lower-case (`starting`/`running`/`exited`); EXIT = code, `-` if none, `interrupted` for interrupted-by-restart |
| `cajex agent stop [--home <dir>] <id>` | prints the agent line (same format, no header); exit 0 |
| `cajex agent logs [--home <dir>] <id>` | streams raw bytes to stdout until the stream ends → exit 0; SIGINT → exit 0 |
| any | unknown sub-command / missing id → usage on stderr, exit 2; an unknown sub-command is named first (`cajex agent: unknown action "<name>"`, an empty line). Daemon unreachable (Connect `unavailable` or dial error) → `cajex agent: cannot reach the cajex daemon at <socket>`, exit 1. Other server error → `cajex agent: <message>`, exit 1 |

---

## 5. Component Relationships

```mermaid
flowchart TD
    CLI[cmd/cajex agent] -->|Connect over UDS| H[agent.Handler]
    D[registerFeatures] --> R[agent.Register]
    R --> UC[AgentUseCase]
    H --> UC
    UC --> AD[AgentDomain]
    UC --> SB[ScrollbackDomain]
    UC --> IR[IAgentRepository]
    UC --> IP[IProcessProxy]
    SQ[sqlite.AgentRepository] -.implements.-> IR
    PP[pty.ProcessProxy] -.implements.-> IP
    D --> SQ
    D --> PP
```

---

## 6. Behavior Details

- **Exit codes recorded:** normal → program code; signal n → 128+n (SIGTERM 143, SIGKILL 137). Interrupted → none.
- **Stop timings:** grace 5 s (`stopGracePeriod`, constructor parameter so unit tests use milliseconds); daemon stop
  hook deadline 3 s. *2026-12-10 debt sweep:* each stop hook has a budget of its own (`cmd/cajex/daemon.go`
  `stopStages`): agents (3 s) and Terminals (their 2 s hang-up grace + 1 s) stop side by side, then the change
  snapshots are removed. A program that ends when forced lets the Daemon stop within about 5 s; the waits after a
  forced end are bounded (an agent's last output ≤ 2 s, a forced Terminal ≤ 3 s), so every stop ends.
- **Records outside the lock (2026-12-10):** agent states are staged under the use-case mutex and written after it is
  released by `orderedRecords`, which skips a write when a later state of the same agent is already stored.
- **Stop on a starting agent (2026-12-10):** an agent whose program runs but which is not live yet (first record still
  being written, or recorded and not registered) is waited for and stopped once live.
- **Output drain:** after `Wait` returns, the pump gets ≤ 1 s to hit EOF before `Close` (a helper that inherited the PTY
  would otherwise keep the agent "running" forever). Closing the master hangs up remaining session members.
- **macOS PTY caveat:** a short-lived program (`echo hello`) may exit before the first `Read`; the master still holds
  the bytes, so reading continues until EOF/EIO **before** `Close`. Never close the master before the pump has had its
  drain window. Unit-test this in `pty` with `echo` and `stty size`.
- **Watch chunking:** replay sent in ≤ 32 KiB messages; live chunks forwarded as read (≤ 32 KiB read buffer).
- **Concurrency:** `AgentUseCase` map guarded by a mutex; `ScrollbackDomain` has its own mutex; never hold the use-case
  mutex while blocking on a process.
- **Id:** 12 lower-case hex characters from `crypto/rand`.

---

## 7. Testing Notes

- Unit: `AgentDomain`, `TerminalSizeVo`, `ScrollbackDomain` directly (ring wrap, replay+live without gap, slow watcher
  dropped, watch after close). `AgentUseCase` with `MockAgentRepository` / `MockProcessProxy` / `MockRunningProcess`
  (a mock `Read` can return `io.EOF`; `Wait` can block on a channel via `.Run`). `pty.ProcessProxy` and
  `sqlite.AgentRepository` against the real PTY / `file::memory:`. CLI via `run([...])` against an in-process daemon
  (pattern of `daemon_test.go`).
- Acceptance (ac-agent, black-box): drive `agentv1connect.AgentServiceClient` and `RunCLI`/`StartCLI` with
  `CAJEX_HOME=<d.Home>`. Programs: `sh`, `cat`, `echo`, `sleep`, `stty size`, `head`, `tr` — never `claude` (the default
  program scenario only checks the recorded program; it may fail to start → assert either the record says `claude`, or
  the start is refused with "cannot start" because `claude` is not installed — ac-agent should set `PATH` in the
  daemon's env to a temp dir containing an executable `claude` shell script that sleeps, via `WithEnv`).
  Restart scenarios: `StartDaemon(WithFileDatabase())`, then `Kill`/`Stop` and `StartDaemon(WithHome(d.Home), WithFileDatabase())`.

---

## 8. Extensibility & Handoff Notes

- **Most likely next requirements:** F5 spawn (start with parent id, depth, token env, worktree dir), F6 freeze
  (`SIGSTOP`/`SIGCONT` the group), F9 attach (stream + input + resize — already there), idle detection.
- **Where they land:** spawn → new fields on `StartAgentDto` / entity and a new caller of `AgentUseCase.Start`;
  freeze → two new `ProcessSignal` values + `Freeze`/`Thaw` on the use case + status `frozen`; idle → an output-rate
  observer fed by the pump, beside `ScrollbackDomain`.
- **Do not hardcode:** signals outside `pty`; scrollback capacity and grace period outside the `Register` wiring.
- **Known debt / deferred:** project id unchecked (F5 links it); kept scrollbacks of exited agents are never evicted
  during a daemon's life; programs that create their own process group escape stop; no auth beyond socket permissions.

---

## 9. Traceability

| PRD Scenario | Fulfilled by | Verified by |
| :--- | :--- | :--- |
| An agent starts with the given details | `AgentUseCase.Start`, `AgentDomain`, `ProcessProxy` | AC + usecase test |
| Without a name the agent is named after its program | `NewAgentDomain` | AC + domain test |
| Without a program the agent runs the Claude Code agent | `NewAgentDomain` default | AC (fake `claude` on PATH) + domain test |
| Without a terminal size the agent gets 80 by 24 | `DefaultTerminalSize`, `ProcessProxy` | AC `stty size` → `24 80` |
| The chosen terminal size is used | `TerminalSizeVo`, `ProcessProxy` | AC → `40 120` |
| Extra settings reach the agent | `ProcessProxy` env merge | AC + pty test |
| A project is required | `ErrProjectRequired` | AC (`invalid_argument`) + domain test |
| The working folder must exist | `ProcessProxy` → `ErrWorkingDirectoryMissing` | AC + pty test |
| A program that cannot be found is refused | `ProcessProxy` → `ErrCannotStart` | AC + pty test |
| A zero terminal size is refused | `NewTerminalSizeVo` | AC + domain test |
| A program that finishes successfully / with a failure code | waiter, `MarkExited` | AC (poll `GetAgent`) + usecase test |
| Stopping a running agent | `Stop`, `Signal(Terminate)` | AC → exit 143 |
| Stopping also ends the agent's helper processes | group signal (`-pid`) | AC: `sh -c 'sleep 300 & echo $!; wait'`, helper pid gone after stop |
| An agent that ignores the polite request is forced to end | `Stop` grace → `Signal(Kill)` | AC `sh -c 'trap "" TERM; while :; do sleep 1; done'` → 137 within 10 s |
| Stopping an exited agent changes nothing | `Stop` not-live path | AC + usecase test |
| Stopping an unknown agent | `ErrAgentNotFound` | AC `not_found` |
| A watcher first sees the recent output, then new output | `ScrollbackDomain.Watch`, `StreamOutput` | AC + domain test |
| Two watchers see the same output | `ScrollbackDomain` fan-out | AC |
| Watching an exited agent replays its output and ends | kept closed scrollback | AC + usecase test |
| A watch ends when the agent exits | `scrollback.Close()` in waiter | AC |
| The agent keeps running after its last watcher leaves | watcher `Stop` only unregisters | AC (cancel stream, `GetAgent` running) |
| Only the most recent output is kept | ring capacity 2 MiB | AC (`echo the-start; head -c 3145728 /dev/zero \| tr '\0' a; echo the-end`) + domain test |
| Watching an unknown agent | `ErrAgentNotFound` | AC |
| Keystrokes reach the agent | `SendInput` → `Write` | AC `cat` |
| Resizing a running agent | `Resize` | AC (`sh` loop printing `stty size`) |
| Keystrokes to / resizing an exited agent are refused | `ErrAgentNotRunning` | AC `failed_precondition` |
| A zero terminal size is refused on resize | `ErrInvalidTerminalSize` | AC |
| Keystrokes to / resizing an unknown agent | `ErrAgentNotFound` | AC |
| Listing all / one project's / empty project | `FindAll` order + filter | AC + repository test |
| Looking at one agent / unknown agent | `Get` | AC |
| An exited agent is remembered after a restart | `sqlite.AgentRepository` | AC file DB + `Stop`/restart |
| A running agent of a crashed Daemon is shown as interrupted | `RecoverInterrupted` | AC `Kill` + restart |
| A Daemon that is stopping refuses new agents | closing flag, `ErrDaemonStopping` | AC: trap-TERM agent, SIGTERM daemon, `StartAgent` → `failed_precondition` "daemon is stopping" |
| A Daemon that is asked to stop stops its agents first | stop hooks → `StopAll` | AC: agent prints `$$`; after daemon `Stop`, pid gone; after restart listed exited |
| CLI start / list / logs / stop | `runAgent` | AC `RunCLI` with `CAJEX_HOME` |
| Agent commands without a Daemon | `runAgent` unreachable mapping | AC: exit 1, stderr `cannot reach the cajex daemon` |
| Starting without a project or folder is a usage error | `runAgent` flags | AC: exit 2, stderr `--project and --dir are required` |

---

## 10. Risks & Open Decisions

- **PTY read/exit races on macOS** — mitigated by the drain window; covered by pty unit tests and AC.
- **3 s daemon-stop deadline** vs 5 s agent grace: on daemon stop, agents ignoring SIGTERM are killed after 3 s.
- **Unbounded kept scrollbacks** of exited agents in one daemon life (≤ 2 MiB each) — acceptable for MVP.
