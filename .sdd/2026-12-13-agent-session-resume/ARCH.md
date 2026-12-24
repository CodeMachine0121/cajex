# ARCH — Agent Session Resume and Delete Project

Contract: `PRD.md` (US-01 … US-04). Decisions: `BRIEF.md` → Assumptions. Vocabulary: `.sdd/UL-MAP.md`
(Program Session, Resumable Agent, Exit Reason `daemon_stopped`).

> **Revised 2026-12-13 (owner decision):** resume is per Project (`ResumeProject`), not per agent. §2, §3.2, §3.6, §3.7
> and §7 describe the per-Project design. **Revised again 2026-12-13 (owner decision change 2):** OpenCode and
> Antigravity are Resumable too — see §3.8 and the US-05 rows of §7; there is no `ResumeAgent` RPC, no `cajex agent resume`, no `r` key.

## 1. Design goal

Make an agent's conversation survive the Daemon: record the Agent Program's **Program Session** when the agent first
launches, and let the Developer relaunch a **Resumable Agent** on that session as the same agent record. Keep every
program-specific flag inside that program's proxy, keep the "is it resumable?" rule in `AgentDomain`, and reuse the
existing launch path (`AgentUseCase.launch`) for resume so a resumed agent gets Launch Files, Agent Token, scrollback,
exit recording and queue accounting exactly like a started one.

## 2. Change scope

| Area | Change | Why (PRD) |
|---|---|---|
| `internal/agentprogram/domain.go` | `AgentProgramCapabilitiesVo.Resumable bool` (`true` for Claude Code, OpenCode, Antigravity) and `DiscoversSession bool` (`true` for Antigravity only) | US-01 rule "program cannot resume" |
| `internal/agent/entity.go` | `Agent.ProgramSessionID string` (GORM `AutoMigrate` adds the column; old rows empty) | US-01, US-02 |
| `internal/agent/domain.go` | `programSessionID`; `ExitReasonDaemonStopped = "daemon_stopped"`; `IsResumable()`; `FixProgramSession(id)`; `Resume()`; `IsActive()` (queued/starting/running/frozen) if not present; `LaunchRequest()` carries `ProgramSessionID` and `Resume`; `ToDto()` sets `Resumable` | US-01, US-02 |
| `internal/agent/dto.go` | `AgentDto.Resumable bool`; `LaunchDto.ProgramSessionID`, `LaunchDto.Resume bool`; `LaunchAdditionsDto.ProgramSessionID` | US-02 |
| `internal/agent/usecase.go` `launch` | after `preparer.Prepare`, `domain.FixProgramSession(additions.ProgramSessionID)` before the record is staged; the exit waiter records `ExitReasonDaemonStopped` instead of `ExitReasonStopped` when the stop came from `StopAll` | US-01 |
| `internal/agent/stop_usecase.go` `StopAll` | queued agents are drained from memory only, their records stay `queued` (no `MarkStoppedWhileQueued`); running ones end as `daemon_stopped` | US-01, US-03 |
| `internal/agent/query_usecase.go` `RecoverInterrupted` → rename `RecoverAfterRestart` | starting/running/frozen → `MarkInterrupted` + release Launch Files (as today); queued → re-enqueued in their project's `SpawnQueueDomain` in record order (`created_at`, then id), never started here | US-01, US-03 |
| **new** `internal/agent/resume_usecase.go` | `AgentUseCase.ResumeProject(ctx, projectReference) (ResumeProjectDto, error)` | US-02 |
| **new** `internal/agent/project_listener_usecase.go` | `ProjectOpened` (start the project's waiting agents: `go startWaiting`), `ProjectUnregistered` (delete the project's agent records), `CountActive(ctx, projectID)` | US-03, US-04 |
| `internal/agent/repository.go` | `IAgentRepository.DeleteByProject(ctx, projectID)`; new `IFolderProxy { Exists(folder string) bool }` | US-02, US-04 |
| `internal/agent/delivery.go`, `proto/cajex/agent/v1/agent.proto` | `rpc ResumeProject(ResumeProjectRequest{string project = 1}) returns (ResumeProjectResponse{repeated ResumedAgent agents = 1})`, `ResumedAgent{Agent agent = 1; ResumeOutcome outcome = 2; string reason = 3}`, `enum ResumeOutcome {UNSPECIFIED, RESUMED, QUEUED, NOT_RESUMABLE, FAILED}`; `Agent.resumable = 21`; `EXIT_REASON_DAEMON_STOPPED = 5`; `buf generate` | US-02 |
| `internal/orchestrator` | `LaunchDto`→`ProgramLaunchDto` carries `ProgramSessionID`, `Resume`; `ProgramLaunchAdditionsDto.ProgramSessionID` passed back by `AgentLaunchPreparer.Prepare`; `OrchestratorUseCase.ProjectUnregistered` deletes the project's `Message` and `AgentWorktree` rows (new repository methods) | US-02, US-04 |
| `internal/infrastructure/agentprogram/claudecode` | new session: generate a UUID v4 (`github.com/google/uuid`, already in `go.mod`) and add `--session-id <uuid>`; resume: `--resume <id>` and **no task**; strip `--session-id`, `--resume`/`-r`, `--continue`/`-c`, `--fork-session` from the Developer's options | US-02 |
| `internal/infrastructure/agentprogram/opencode`, `.../antigravity` | session at start / resume per §3.8 | US-05 |
| Codex, Junie proxies | unchanged (they ignore `ProgramSessionID` / `Resume`; `Resumable=false`) — since amended: both report their session through a hook and resume (`.sdd/2026-12-13-hook-reported-sessions/`, then the Junie session resume change) | US-01 #4, US-05 #5 |
| `internal/project/usecase.go` `Unregister` | refuse with new `ErrProjectHasActiveAgents` ("project <name> still has active agents; stop them first", `domainerror` failed-precondition) when `IActiveAgentCounter.CountActive > 0`; else close an open Project (tell close listeners) instead of `ErrProjectOpen`; then delete and tell unregister listeners | US-04 |
| `internal/project/repository.go` | `IActiveAgentCounter { CountActive(ctx, projectID string) (int, error) }`; injected by `ProjectUseCase.SetActiveAgentCounter(counter)` (composition root; the agent use case is built after the project use case) | US-04 |
| `internal/infrastructure/sqlite` | `DeleteByProject` for agents, messages, agent worktrees (GORM `Where(...).Delete`, no SQL strings) | US-04 |
| `internal/infrastructure/filesystem` | `FolderProxy.Exists` (`os.Stat` + `IsDir`) | US-02 #6 |
| `cmd/cajex/daemon.go` | wire `FolderProxy`, `projectUseCase.AddOpenListener(agentUseCase)`, `AddUnregisterListener(agentUseCase)`, `AddUnregisterListener(orchestratorUseCase)`, `SetActiveAgentCounter(agentUseCase)`; call `RecoverAfterRestart` | all |
| `cmd/cajex/project.go` | `cajex project resume <project>` (one line per agent) | US-02 |
| `tui/client`, `tui/window`, `tui/agents`, `tui/` frame | `ResumeProject`, `UnregisterProject` on the Daemon Proxy; `window.AgentDto.Resumable`, `ExitReason`; tile/card words; resume offer on opening a Project; Project Switcher `ctrl+r` (resume) and `ctrl+d` (delete, typed-name confirmation) | US-01 #4, US-02, US-04 |
| `docs/`, `.sdd/UL-MAP.md`, `.sdd/REVIEW.md` | progress entry, help text, `cajex project resume` in the CLI docs | — |

**Deliberately not touched:** Codex and Junie proxies (amended: both changed later for resume); the Caller Guard and `subtreeProcedures` (a new RPC is Developer-only by default — keep
it out of `subtreeProcedures`); `AgentTokenKeyDomain` (a resumed agent simply gets a newly issued token); Scrollback
(no persistence); worktree GC (it forgets only worktrees whose folder is gone).

## 3. Components

### 3.1 `AgentDomain` (rules)

```go
// IsResumable: exited, reason interrupted_by_restart or daemon_stopped, program Resumable, programSessionID != "",
// and not an unsupported program.
func (a *AgentDomain) IsResumable() bool
// FixProgramSession records the session the proxy fixed at the first launch; an already fixed session never changes.
func (a *AgentDomain) FixProgramSession(id string)
// Resume turns a resumable agent back into a starting one: clears exit code, exit reason, exited-at.
// ErrAgentNotResumable otherwise. LaunchRequest().Resume is programSessionID != "" (see §3.2 step 5).
func (a *AgentDomain) Resume() error
```

`ErrAgentNotResumable` (failed precondition) reads `agent <name> cannot be resumed`.

### 3.2 `AgentUseCase.ResumeProject`

```go
// ResumeProjectDto lists every agent the call considered, in the order handled.
type ResumeProjectDto struct{ Agents []ResumedAgentDto }
type ResumedAgentDto struct{ Agent AgentDto; Outcome ResumeOutcome; Reason string } // resumed | queued | not_resumable | failed
```

1. `projects.Get(reference)`: not open → `ErrProjectNotOpen` ("the project is not open"). Refuse when `liveAgents.stopping`.
2. `List(projectID)` → domains; keep the **interrupted** ones (exited, reason `interrupted_by_restart` or
   `daemon_stopped`); sort by Spawn Depth, then `created_at`, then id (parents before Sub-agents).
3. For each, in order:
   - `!IsResumable()` → `not_resumable`, reason `"<Program> cannot be resumed"` (or `"no conversation was recorded"`).
   - `!folders.Exists(workingDirectory)` → `not_resumable`, reason `"its folder is gone"` (record unchanged).
   - `liveAgents.ClaimResume`, under its mutex: skip when the id is in `running`, `starting` values, the queue or a `resuming` set
     (a concurrent second call); else `domain.Resume()` and `queue.Admit(projectID)`:
     - `AdmissionQueue` → `MarkQueued`, `Enqueue`, stage the record → `queued` (it keeps its resume mark, so
       `startWaiting` → `launch` continues its session without the task).
     - admitted → `launch(ctx, domain, false)`; error → `queue.Release`, outcome `failed` with the error text; the
       record is not written before the program starts, so it stays resumable.
4. Nothing to consider → empty `Agents`; the CLI/TUI say "no agent to resume".
5. `liveAgents.inFlight` handled like `Start`. The queued record's resume mark must survive a restart too: a queued record with a
   `ProgramSessionID` is launched with `Resume = true` (a queued agent that never launched has no session yet).
   Therefore `LaunchRequest().Resume` = `programSessionID != ""`; `Resume()` itself only changes the status.

`ErrAgentNotResumable` is no longer needed as an RPC error (kept internal or dropped).

### 3.3 Program Session through the launch path

`AgentDomain.LaunchRequest()` → `agent.LaunchDto{ProgramSessionID, Resume}` → `AgentLaunchPreparer.Prepare` →
`orchestrator.ProgramLaunchDto{ProgramSessionID, Resume}` → proxy. The proxy returns
`ProgramLaunchAdditionsDto.ProgramSessionID` (the session it used: generated on a new launch of a Resumable program,
echoed on resume, empty for others) → `agent.LaunchAdditionsDto.ProgramSessionID` → `domain.FixProgramSession`.
The proxy owns the session-id format, so a new Resumable program is one proxy change plus one capability flag.

### 3.4 Restart and Daemon stop

- `StopAll`: set `liveAgents.stopping` (as today); the waiter, seeing in `AwaitProgramEnd` that the program ended by itself **and** `stopping`, records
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
- **Resume offer:** when the Current Project becomes a Project (the Developer chose it in the switcher, which opens it)
  whose snapshot has agents with `Resumable`, the frame shows a confirm dialog "Resume N agents of <name>? enter
  resume · esc not now" (once per choosing, not on every refresh). `enter` → `DaemonProxy.ResumeProject`; the result
  becomes a notice "resumed N · queued M · not resumable: <name> (<reason>), …" (names through `terminaltext`).
- Project Switcher `ctrl+r`: on the highlighted Project — open it if closed, then the same confirm dialog and result
  (shown even when N = 0 as "no agent to resume").
- Project Switcher `ctrl+d`: opens a one-field `FormDomain` titled `Delete project <name>`, with the explanation line
  from PRD §5; `enter` submits only when the value equals the name (otherwise the form says `type <name> to confirm`
  and stays); `esc` cancels. Submit → `DaemonProxy.UnregisterProject`; error → error notice; success → refresh the
  project list; when it was the Current Project, switch to the first remaining Project (or none).
- Every label passes `terminaltext` as today (names come from the Developer).

### 3.7 CLI

`cajex project resume <project>`: exactly one project, else `exactly one project is required`; calls `ResumeProject`,
prints one line per agent: `<id> <name> resumed` / `queued #n` / `not resumable: <reason>` / `failed: <error>`, or
`no agent to resume`. Developer-only (an agent gets "this action is for the Developer only" from the Caller Guard).

### 3.8 OpenCode and Antigravity (owner decision change 2)

Checked on 2026-12-13 against the installed programs (OpenCode 2.3.2, `agy` on the Developer's machine).

**OpenCode** (`--session, -s <id>`: "Session ID to continue, or to create if it does not exist"; ids look like
`ses_` + 26 letters and digits; a Cajex-chosen `ses_…` id was accepted and created, then deleted):
- New launch: the proxy generates `ses_` + 26 random characters from `[0-9A-Za-z]` (`crypto/rand`), adds
  `--session <id>`, returns it as `ProgramSessionID`; the task stays `--prompt=<task>` as today.
- Resume: `--session <id>` and **no** `--prompt`.
- The Developer's options lose `--session`/`-s`, `--continue`/`-c` and `--fork` (both spellings, as the proxy already
  does for `--auto`).

**Antigravity** (`--conversation <id>`, alias `-r`/`--resume`: "Resume a previous conversation by ID"; it chooses its
own UUID; its store `<home>/.gemini/antigravity-cli/conversation_summaries.db`, table `conversation_summaries`, holds
`conversation_id` and `workspace_uris` — a JSON array of `file://` URIs of the folders it works in):
- New launch: `Prepare` takes a **snapshot** of the conversation ids in that table (home as `homeOf(environment)`
  already resolves it; a missing file or table is an empty snapshot) and keeps it in the proxy's memory by agent id;
  it returns no `ProgramSessionID`.
- **Discovery seam:** `IAgentProgramProxy` gains `FindSession(ctx, ProgramLaunchDto) (ProgramSessionFindingVo, error)`
  with outcomes `found(id)`, `not_yet`, `ambiguous`. Every other proxy returns `not_yet` without work (never called
  for them: the agent use case calls it only when the program `DiscoversSession` and no session is fixed).
  `AgentLaunchPreparer.FindSession(ctx, agent.LaunchDto)` passes it through (`IAgentLaunchPreparer` gains the method).
- Antigravity's `FindSession`: candidates = ids now in the table whose `workspace_uris` contains the agent's working
  directory (links resolved, compared as a `file://` URI), minus the snapshot, minus ids the proxy already handed to
  another agent in this Daemon run (a `claimed` set under the proxy's mutex). None → `not_yet`. A candidate may go to
  this agent only if **no other agent still waiting for its conversation in the same folder could own it** (one whose
  snapshot does not contain it). Exactly one candidate and this agent its only possible owner → claim it, `found`.
  Otherwise (several candidates, or another waiting agent of that folder could own the candidate) → mark the
  candidates contested and answer `ambiguous` to **every** waiting agent of that folder that could own one (review
  R3-1: never swap conversations between agents sharing a worktree).
- A store read error at `Prepare` stores **no** snapshot (a missing file or table still means an empty snapshot);
  `FindSession` for an agent without a snapshot answers `ambiguous` (not discoverable) at once (review R3-2). A read
  error in `FindSession` is logged once per agent, then answered `not_yet` silently (review R3-3). Read the store read-only (`mode=ro`), through GORM with a model
  struct for the two columns (no SQL strings); any read error → `not_yet` with a log line.
- **Agent use case:** after `launch` registers the agent, when `DiscoversSession` and `ProgramSessionID == ""`, a
  goroutine asks `FindSession` every 2 s until `found` (then, under the mutex of `liveAgents`, `FixProgramSession` + stage and write the
  record), `ambiguous`, the agent ends, or 10 minutes pass (a root agent without a task creates its conversation only
  when the Developer types). No session → the agent simply is not resumable (`IsResumable` needs a session).
- `Release` forgets the agent's snapshot (claimed ids stay claimed for the Daemon run).
- Resume: `--conversation <id>` and **no** `-i=<task>`. The Developer's options lose `--conversation`, `--resume`, `-r`,
  `--continue`, `-c` (Go-flag spellings, as the proxy already strips `--model`).
- Acceptance stand-in: the test (acting as Antigravity's store) creates `<HOME>/.gemini/antigravity-cli/
  conversation_summaries.db` with a `conversation_summaries(conversation_id TEXT, workspace_uris TEXT)` table and
  inserts a row for the agent's folder after the agent starts; the proxy must work with only those two columns.

## 4. Depth check

- `AgentUseCase.ResumeProject(project)` is one call; the caller never sequences "list, check, order, launch".
- `IActiveAgentCounter` and `IFolderProxy` are one method each. `IAgentProgramProxy` keeps its two methods; only its
  DTOs grow.
- The resumable rule lives only in `AgentDomain.IsResumable`; the TUI and CLI read `resumable` from the DTO.

## 5. Axis of change

1. **Another Resumable program** (Codex, Junie): flip `Resumable` (and `DiscoversSession` when it chooses its own id)
   in the capability table and implement `Prepare`/`FindSession` in that proxy; the domain rule and the discovery loop
   do not change. (Superseded: discovery and `FindSession` were removed by `.sdd/2026-12-13-hook-reported-sessions/`;
   Codex and Junie took that feature's §5 seam, a session hook in the proxy.)
2. **Auto-resume:** a setting that calls `ResumeProject` when a Project opens — `ProjectOpened` is already the seam.
3. **Resume a Developer-stopped agent:** widen `IsResumable` only. **Per-agent resume:** a filter on the same loop.

## 6. Security notes

- `ResumeProject` is not added to `subtreeProcedures` → Developer-only through the Caller Guard (PRD US-02 "An agent may
  not resume an agent").
- A resumed agent receives a newly issued Agent Token through its Launch Files; tokens are bound to the agent id and to
  the calling process tree (an old token acts only as the same resumed agent and is refused from another agent's
  tree; a caller outside every agent tree, such as the Developer, gains nothing by holding it). Launch Files are removed on every end, as today.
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
| US-02 same conversation, same folder, no task | `ResumeProject` → `launch`; claudecode `--resume <id>` without task |
| US-02 Sub-agent keeps its place | sort by Spawn Depth; same record; new Agent Token in `AgentLaunchPreparer`; Subtree from records |
| US-02 cannot be resumed skipped | `IsResumable` → `not_resumable` |
| US-02 folder gone skipped | `IFolderProxy` → `not_resumable` "its folder is gone" |
| US-02 beyond the cap queued | `queue.Admit`; `startWaiting` launches with `Resume` |
| US-02 closed Project refused | `ResumeProject` step 1 `ErrProjectNotOpen` |
| US-02 nothing to resume | empty result; CLI/TUI "no agent to resume" |
| US-02 running agents left alone | only interrupted records are considered |
| US-02 agent may not resume | Caller Guard (not in `subtreeProcedures`) |
| US-02 TUI offers resume on open / decline | frame resume offer (§3.6) |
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
| US-05 OpenCode continues its conversation | opencode proxy `--session ses_…` at start, `--session` without `--prompt` on resume |
| US-05 Antigravity found conversation continues | antigravity `Prepare` snapshot + `FindSession` found; discovery loop → `FixProgramSession`; `--conversation <id>` on resume |
| US-05 Antigravity conversation not found | `FindSession` `not_yet` until end/timeout → no session → not resumable |
| US-05 two Antigravity agents indistinguishable | `FindSession` `ambiguous` (contested claim) for both |
| US-05 two agents in one folder never swapped | `FindSession` possible-owner rule → `ambiguous` for both |
| US-05 store unreadable at start | no snapshot → `ambiguous` |
| US-05 Codex cannot be resumed | capability `Resumable=false` |

## 8. Test notes

- Unit: `AgentDomain` (`IsResumable` table, `Resume`, `FixProgramSession`), `AgentUseCase.ResumeProject` (mocks:
  repository, process proxy, project reader, folder proxy, preparer), `StopAll` / `RecoverAfterRestart` reasons and
  queue, `ProjectUseCase.Unregister` (counter mock), claudecode proxy arguments (new / resume / stripped options).
- Acceptance (public entry points only: Connect-RPC `AgentService.ResumeProject`, `ListAgents`, `ProjectService.
  UnregisterProject`, CLI `cajex project resume`, `cajex project remove`, TUI in a PTY for the resume offer, `ctrl+r` and `ctrl+d`): use
  `WithFileDatabase()` so records survive `Stop` / `Kill` + `StartDaemon` on the same home; stand in for Claude Code
  with `--program-path claude-code=<script>` that prints its arguments, so `--session-id <id>` on start and
  `--resume <same id>` (and no task) on resume are observable in the agent's output.
