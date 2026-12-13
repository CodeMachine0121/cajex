# ARCH — Agent Session Resume and Delete Project

Contract: `PRD.md` (US-01 … US-04). Decisions: `BRIEF.md` → Assumptions. Vocabulary: `.sdd/UL-MAP.md`
(Program Session, Resumable Agent, Exit Reason `daemon_stopped`).

## 1. Design goal

Make an agent's conversation survive the Daemon: record the Agent Program's **Program Session** when the agent first
launches, and let the Developer relaunch a **Resumable Agent** on that session as the same agent record. Keep every
program-specific flag inside that program's proxy, keep the "is it resumable?" rule in `AgentDomain`, and reuse the
existing launch path (`AgentUseCase.launch`) for resume so a resumed agent gets Launch Files, Agent Token, scrollback,
exit recording and queue accounting exactly like a started one.

## 2. Change scope

| Area | Change | Why (PRD) |
|---|---|---|
| `internal/agentprogram/domain.go` | `AgentProgramCapabilitiesVo.Resumable bool`; `true` for Claude Code only | US-01 rule "program cannot resume" |
| `internal/agent/entity.go` | `Agent.ProgramSessionID string` (GORM `AutoMigrate` adds the column; old rows empty) | US-01, US-02 |
| `internal/agent/domain.go` | `programSessionID`; `ExitReasonDaemonStopped = "daemon_stopped"`; `IsResumable()`; `FixProgramSession(id)`; `Resume()`; `IsActive()` (queued/starting/running/frozen) if not present; `LaunchRequest()` carries `ProgramSessionID` and `Resume`; `ToDto()` sets `Resumable` | US-01, US-02 |
| `internal/agent/dto.go` | `AgentDto.Resumable bool`; `LaunchDto.ProgramSessionID`, `LaunchDto.Resume bool`; `LaunchAdditionsDto.ProgramSessionID` | US-02 |
| `internal/agent/usecase.go` `launch` | after `preparer.Prepare`, `domain.FixProgramSession(additions.ProgramSessionID)` before the record is staged; the exit waiter records `ExitReasonDaemonStopped` instead of `ExitReasonStopped` when the stop came from `StopAll` | US-01 |
| `internal/agent/stop_usecase.go` `StopAll` | queued agents are drained from memory only, their records stay `queued` (no `MarkStoppedWhileQueued`); running ones end as `daemon_stopped` | US-01, US-03 |
| `internal/agent/query_usecase.go` `RecoverInterrupted` → rename `RecoverAfterRestart` | starting/running/frozen → `MarkInterrupted` + release Launch Files (as today); queued → re-enqueued in their project's `SpawnQueueDomain` in record order (`created_at`, then id), never started here | US-01, US-03 |
| **new** `internal/agent/resume_usecase.go` | `AgentUseCase.Resume(ctx, agentID) (AgentDto, error)` | US-02 |
| **new** `internal/agent/project_listener_usecase.go` | `ProjectOpened` (start the project's waiting agents: `go startWaiting`), `ProjectUnregistered` (delete the project's agent records), `CountActive(ctx, projectID)` | US-03, US-04 |
| `internal/agent/repository.go` | `IAgentRepository.DeleteByProject(ctx, projectID)`; new `IFolderProxy { Exists(folder string) bool }` | US-02, US-04 |
| `internal/agent/delivery.go`, `proto/cajex/agent/v1/agent.proto` | `rpc ResumeAgent(ResumeAgentRequest{agent_id}) returns (ResumeAgentResponse{agent})`; `Agent.resumable = 21`; `EXIT_REASON_DAEMON_STOPPED = 5`; `buf generate` | US-02 |
| `internal/orchestrator` | `LaunchDto`→`ProgramLaunchDto` carries `ProgramSessionID`, `Resume`; `ProgramLaunchAdditionsDto.ProgramSessionID` passed back by `AgentLaunchPreparer.Prepare`; `OrchestratorUseCase.ProjectUnregistered` deletes the project's `Message` and `AgentWorktree` rows (new repository methods) | US-02, US-04 |
| `internal/infrastructure/agentprogram/claudecode` | new session: generate a UUID v4 (`github.com/google/uuid`, already in `go.mod`) and add `--session-id <uuid>`; resume: `--resume <id>` and **no task**; strip `--session-id`, `--resume`/`-r`, `--continue`/`-c`, `--fork-session` from the Developer's options | US-02 |
| other four proxies | unchanged (they ignore `ProgramSessionID` / `Resume`; capability `Resumable=false` keeps them from being resumed) | US-01 #4 |
| `internal/project/usecase.go` `Unregister` | refuse with new `ErrProjectHasActiveAgents` ("project <name> still has active agents; stop them first", `domainerror` failed-precondition) when `IActiveAgentCounter.CountActive > 0`; else close an open Project (tell close listeners) instead of `ErrProjectOpen`; then delete and tell unregister listeners | US-04 |
| `internal/project/repository.go` | `IActiveAgentCounter { CountActive(ctx, projectID string) (int, error) }`; injected by `ProjectUseCase.UseActiveAgentCounter(counter)` (composition root; the agent use case is built after the project use case) | US-04 |
| `internal/infrastructure/sqlite` | `DeleteByProject` for agents, messages, agent worktrees (GORM `Where(...).Delete`, no SQL strings) | US-04 |
| `internal/infrastructure/filesystem` | `FolderProxy.Exists` (`os.Stat` + `IsDir`) | US-02 #6 |
| `cmd/cajex/daemon.go` | wire `FolderProxy`, `projectUseCase.AddOpenListener(agentUseCase)`, `AddUnregisterListener(agentUseCase)`, `AddUnregisterListener(orchestratorUseCase)`, `UseActiveAgentCounter(agentUseCase)`; call `RecoverAfterRestart` | all |
| `cmd/cajex/agent.go` | `cajex agent resume <agent-id>` (prints like `start`) | US-02 |
| `tui/client`, `tui/window`, `tui/agents`, `tui/` frame | `ResumeAgent`, `UnregisterProject` on the Daemon Proxy; `window.AgentDto.Resumable`, `ExitReason`; Agents Page `r` + tile/card words; Project Switcher `ctrl+d` + typed-name confirmation form | US-01 #4, US-02, US-04 |
| `docs/`, `.sdd/UL-MAP.md`, `.sdd/REVIEW.md` | progress entry, help text, `cajex agent resume` in the CLI docs | — |

**Deliberately not touched:** the Caller Guard and `subtreeProcedures` (a new RPC is Developer-only by default — keep
it out of `subtreeProcedures`); `AgentTokenKeyDomain` (a resumed agent simply gets a newly issued token); Scrollback
(no persistence); worktree GC (it forgets only worktrees whose folder is gone); Codex, OpenCode, Junie, Antigravity
proxies.

## 3. Components

### 3.1 `AgentDomain` (rules)

```go
// IsResumable: exited, reason interrupted_by_restart or daemon_stopped, program Resumable, programSessionID != "",
// and not an unsupported program.
func (a *AgentDomain) IsResumable() bool
// FixProgramSession records the session the proxy fixed at the first launch; an already fixed session never changes.
func (a *AgentDomain) FixProgramSession(id string)
// Resume turns a resumable agent back into a starting one: clears exit code, exit reason, exited-at, marks resume so
// LaunchRequest() asks the proxy to continue the session without the task. ErrAgentNotResumable otherwise.
func (a *AgentDomain) Resume() error
```

`ErrAgentNotResumable` (failed precondition) reads `agent <name> cannot be resumed`.

### 3.2 `AgentUseCase.Resume`

1. `FindByID` → `ToDomain`; under `u.mutex` refuse when the id is in `u.running`, in `u.starting`'s values, or in a
   new `u.resuming` set (concurrent double resume → the second one is `ErrAgentNotResumable`); `domain.Resume()`.
2. `projects.Get(projectID)`: not open → `ErrProjectNotOpen` ("the project is not open").
3. `folders.Exists(workingDirectory)` false → new `ErrAgentFolderGone` ("the agent's folder is gone").
4. `u.queue.Admit(projectID, false)` — full → the existing concurrency refusal (a Resume never queues).
5. `u.launch(ctx, domain, false)`; on error `u.queue.Release`. Nothing is written before the program started, so a
   refused or failed resume leaves the record resumable.
6. `stopping` and `inFlight` handled exactly like `Start`.

### 3.3 Program Session through the launch path

`AgentDomain.LaunchRequest()` → `agent.LaunchDto{ProgramSessionID, Resume}` → `AgentLaunchPreparer.Prepare` →
`orchestrator.ProgramLaunchDto{ProgramSessionID, Resume}` → proxy. The proxy returns
`ProgramLaunchAdditionsDto.ProgramSessionID` (the session it used: generated on a new launch of a Resumable program,
echoed on resume, empty for others) → `agent.LaunchAdditionsDto.ProgramSessionID` → `domain.FixProgramSession`.
The proxy owns the session-id format, so a new Resumable program is one proxy change plus one capability flag.

### 3.4 Restart and Daemon stop

- `StopAll`: set `u.stopping` (as today); the waiter, seeing `markProgramEnded()` true **and** `u.stopping`, records
  `ExitReasonDaemonStopped`. Queued: `queue.DrainAll()` without changing their records.
- `RecoverAfterRestart` (Daemon start, before serving): as in §2. Re-enqueued agents keep `QueuePosition` order.
- `ProjectOpened(projectID)`: `go u.startWaiting(projectID)`. (An exit in a closed Project may also start waiting
  agents, as it does today; accepted.)

### 3.5 Delete Project

`ProjectUseCase.Unregister(ctx, reference)`: resolve → `counter.CountActive(projectID)` (> 0 →
`ErrProjectHasActiveAgents`) → `closeContext` if open and tell close listeners → `repository.Delete` → unregister
listeners: `ShellUseCase` (today), `AgentUseCase.ProjectUnregistered` (`DeleteByProject`), `OrchestratorUseCase.
ProjectUnregistered` (messages, agent worktree links). Listener errors are logged, never undo the delete. `CountActive`
counts records whose status is queued, starting, running or frozen.

### 3.6 TUI

- `window.AgentDto`: `Resumable bool`, `ExitReason string`. `StatusWord()` unchanged; the tile title of an exited agent
  appends `resumable` (emerald) when `Resumable`, and `cannot be resumed` (dim) when its exit reason is
  `interrupted_by_restart` or `daemon_stopped` but not resumable. Strip cards show the same word.
- Agents Page `r`: resumable → `DaemonProxy.ResumeAgent`, then refresh; otherwise a notice `<name> cannot be resumed`.
  Hint `r resume` when the chosen agent is resumable; `r` in `hintsHelpAll`.
- Project Switcher `ctrl+d`: opens a one-field `FormDomain` titled `Delete project <name>`, with the explanation line
  from PRD §5; `enter` submits only when the value equals the name (otherwise the form says `type <name> to confirm`
  and stays); `esc` cancels. Submit → `DaemonProxy.UnregisterProject`; error → error notice; success → refresh the
  project list; when it was the Current Project, switch to the first remaining Project (or none).
- Every label passes `terminaltext` as today (names come from the Developer).

### 3.7 CLI

`cajex agent resume <agent-id>`: exactly one id, else `exactly one agent id is required`; calls `ResumeAgent`, prints
like `start`. Developer-only (an agent gets "this action is for the Developer only" from the Caller Guard).

## 4. Depth check

- `AgentUseCase.Resume(id)` is one call; the caller never sequences "check, open, launch".
- `IActiveAgentCounter` and `IFolderProxy` are one method each. `IAgentProgramProxy` keeps its two methods; only its
  DTOs grow.
- The resumable rule lives only in `AgentDomain.IsResumable`; the TUI and CLI read `resumable` from the DTO.

## 5. Axis of change

1. **Another Resumable program** (OpenCode `--session <id>`, or Codex/Junie/Antigravity which pick their own id):
   flip `Resumable` in the capability table and implement the session in that proxy. For programs that choose their own
   session, the proxy (or a later hook) reports it back into `ProgramSessionID`; the domain rule does not change.
2. **Auto-resume on Daemon start:** a `--resume-agents on` setting whose job calls `Resume` for every resumable agent
   when its Project opens — `ProjectOpened` is already the seam.
3. **Resume a Developer-stopped agent:** widen `IsResumable` only.

## 6. Security notes

- `ResumeAgent` is not added to `subtreeProcedures` → Developer-only through the Caller Guard (PRD US-02 "An agent may
  not resume an agent").
- A resumed agent receives a newly issued Agent Token through its Launch Files; tokens are bound to the agent id and to
  the calling process tree (an old token is only usable from inside the resumed agent's own process tree, which
  already holds a valid one). Launch Files are removed on every end, as today.
- Session ids are passed as separate arguments (`--session-id`, `<uuid>`), never concatenated; the task stays after
  `--`, and is absent on resume.
- Deleting removes rows with GORM `Delete` by `project_id`; nothing on disk is touched.

## 7. Traceability

| PRD scenario | Component(s) |
|---|---|
| US-01 running agent resumable after Daemon stop | `StopAll` → `daemon_stopped`; `IsResumable`; `FixProgramSession` in `launch`; claudecode proxy `--session-id` |
| US-01 Daemon went away without stopping | `RecoverAfterRestart` → `MarkInterrupted`; `IsResumable` |
| US-01 frozen agent resumable | `RecoverAfterRestart` (frozen is active); `StopAll` |
| US-01 program cannot resume | capability `Resumable=false`; `IsResumable`; TUI tile "cannot be resumed" |
| US-01 Developer-stopped not resumable | `Stop` keeps `ExitReasonStopped` (not `stopping`); `IsResumable` |
| US-01 ended on its own not resumable | `process_exited`; `IsResumable` |
| US-01 recorded before this change | empty `ProgramSessionID`; `IsResumable` |
| US-02 same conversation, same folder, no task | `Resume` → `launch`; claudecode `--resume <id>` without task |
| US-02 Sub-agent keeps its place | same record (parent, role, depth); new Agent Token in `AgentLaunchPreparer`; Subtree from records |
| US-02 cannot be resumed refused | `AgentDomain.Resume` → `ErrAgentNotResumable` |
| US-02 running agent refused | `ErrAgentNotResumable` (status / `u.running`) |
| US-02 closed Project refused | `Resume` step 2 `ErrProjectNotOpen` |
| US-02 folder gone refused | `IFolderProxy`; `ErrAgentFolderGone` |
| US-02 full Project refused | `queue.Admit(…, false)` |
| US-02 agent may not resume | Caller Guard (not in `subtreeProcedures`) |
| US-02 resumable again after next restart | `FixProgramSession` keeps the id; `StopAll` → `daemon_stopped` |
| US-03 waiting agent starts once Project opened | `StopAll` keeps `queued`; `RecoverAfterRestart` re-enqueue; `ProjectOpened` |
| US-03 still waits while closed | `RecoverAfterRestart` never starts |
| US-03 keeps order | re-enqueue in record order |
| US-04 delete forgets agents and messages | `Unregister`; `AgentUseCase.ProjectUnregistered`; `OrchestratorUseCase.ProjectUnregistered`; TUI `ctrl+d` form |
| US-04 wrong name cannot confirm | TUI confirmation form |
| US-04 running agent refused | `IActiveAgentCounter` → `ErrProjectHasActiveAgents` |
| US-04 waiting agent refused | `CountActive` includes queued |
| US-04 open Project closed and deleted | `Unregister` closes and tells close listeners (`ShellUseCase`) |
| US-04 resumable agents forgotten | exited records are not active; `DeleteByProject` |
| US-04 cancel changes nothing | TUI `esc` |

## 8. Test notes

- Unit: `AgentDomain` (`IsResumable` table, `Resume`, `FixProgramSession`), `AgentUseCase.Resume` (mocks:
  repository, process proxy, project reader, folder proxy, preparer), `StopAll` / `RecoverAfterRestart` reasons and
  queue, `ProjectUseCase.Unregister` (counter mock), claudecode proxy arguments (new / resume / stripped options).
- Acceptance (public entry points only: Connect-RPC `AgentService.ResumeAgent`, `ListAgents`, `ProjectService.
  UnregisterProject`, CLI `cajex agent resume`, `cajex project remove`, TUI in a PTY for `r` and `ctrl+d`): use
  `WithFileDatabase()` so records survive `Stop` / `Kill` + `StartDaemon` on the same home; stand in for Claude Code
  with `--program-path claude-code=<script>` that prints its arguments, so `--session-id <id>` on start and
  `--resume <same id>` (and no task) on resume are observable in the agent's output.
