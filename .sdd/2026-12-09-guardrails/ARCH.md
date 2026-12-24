# Guardrails — Architecture Design

**Status:** Confirmed (autonomous run)

> **Superseded in part (2026-12-10):** the Project Rail marks described here moved to the top bar of the page-based window (PR #9: `‖ frozen`, `! rate limit hit`); the Daemon-side rules are unchanged. Freeze and thaw are Developer-only since PR #21. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Source PRD:** `.sdd/2026-12-09-guardrails/PRD.md`
**Tech context:** Go 1.27 · package-by-feature · Connect-RPC over UDS · GORM + glebarez/sqlite · Bubble Tea v2 TUI.
**Binding conventions:** `.sdd/2026-12-09-skeleton/ARCH.md` §6. Reuses agent-runtime (`AgentUseCase`), orchestrator-mcp
(`OrchestratorUseCase`, launch preparer, message repository), project-context (`IProjectReader`) and the TUI
(`IDaemonProxy`, `WindowDomain`, palette) — no logic is duplicated, no new feature package is created.

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** the **agent** feature gains a per-project admission book (`SpawnQueueDomain`: live counts,
  FIFO waiting line, frozen marks) consulted on every start and exit, plus pause/resume signals; the **orchestrator**
  feature checks the max spawn depth before anything else, asks to be queued when full, and meters messages through a
  per-project sliding window (`MessageRateDomain`) that raises a warning; both expose user RPCs, the CLI and the TUI.
- **Guiding principle:** **each limit lives next to the state it guards.** Concurrency and freeze need the live process
  table → `AgentUseCase` (the only owner of running processes). Depth and message rate need the Agent Token claims and
  the message flow → `OrchestratorUseCase`. The composition root only passes numbers (`GuardrailSettingsDomain`).
  A future limit (per-project overrides, token budget) is one more field in the settings domain and one more check in
  the use case that owns the state.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `internal/agent/` | **Modify** | statuses `queued`/`frozen`, exit reason `start_failed`, `SpawnQueueDomain`, admission in `Start`, auto-start on exit/thaw, `Freeze`/`Thaw`, queued stop, `QueuePosition`, launch-file release, pause/resume signals |
| `proto/cajex/agent/v1/agent.proto` + gen | **Modify** (additive) | enum values, `queue_position`, `frozen_project_ids`, `FreezeProjects` / `ThawProjects` RPCs |
| `internal/infrastructure/pty/process_proxy.go` | **Modify** | `ProcessSignalPause` → `SIGSTOP`, `ProcessSignalResume` → `SIGCONT` (whole group) |
| `internal/infrastructure/sqlite/agent_repository.go` | **Modify** | `ListActive` includes `queued`, `frozen` |
| `internal/orchestrator/` | **Modify** | depth check, `QueueWhenFull`, `MessageRateDomain`, user `MessageService` handler, `ListByProject`, preparer `Release`, MCP outputs gain `status`/`queue_position` |
| `proto/cajex/orchestrator/v1/orchestrator.proto` + gen | **Modify** (additive) | `TeamAgent.queue_position`, new `MessageService` |
| `internal/infrastructure/sqlite/message_repository.go` | **Modify** | `ListByProject` |
| `internal/infrastructure/filesystem/private_file_proxy.go` | **Modify** | `RemoveDirectory` |
| `internal/daemon/domain.go` | **Modify** | `GuardrailSettingsDomain` |
| `cmd/cajex/daemon.go` | **Modify** | three flags + env, log line, wiring |
| `cmd/cajex/freeze.go`, `messages.go` (new), `agent.go`, `main.go`, `project.go` | **Add/Modify** | `cajex freeze`, `cajex thaw`, `cajex messages`; agent list `QUEUE` column; usage; close help text |
| `tui/` | **Modify** | statuses, frozen/warning marks, messages pane, keys `f` `F` `v` `c`, palette actions, proxy methods |
| `.sdd/2026-12-09-tui/DESIGN.md` | **Modify** | §6 Guardrails additions |
| `.sdd/UL-MAP.md` | **Modify** | new terms |
| `test/acceptance/guardrails_test.go` | **Add** (ac-agent) | PRD scenarios |
| `project`, `worktree`, `attach`, `job`, `health`, token format, shim transport | **Not touched** | closing a project keeps agents running (documented only) |

---

## 3. New Classes / Modules

### 3.1 `agent` feature

| Name | Kind | Responsibility | Satisfies |
| :--- | :--- | :--- | :--- |
| `AgentStatusQueued = "queued"`, `AgentStatusFrozen = "frozen"`, `ExitReasonStartFailed = "start_failed"` | consts | new states | US-02, US-04 |
| `ErrProjectFrozen` | sentinel | `FailedPrecondition`, `project is frozen` | US-04 |
| `ErrFreezeTargetRequired` | sentinel | `InvalidArgument`, `name a project or all projects` | US-07 |
| `ProcessSignalPause`, `ProcessSignalResume` | `ProcessSignal` values | pause / resume the whole process group | US-04 |
| `SpawnQueueDomain` (`domain.go`) | Domain (stateful, **not** goroutine-safe; owned by `liveAgents`, guarded by its mutex) | Per-project book: `live int`, `frozen bool`, `waiting []*AgentDomain` (FIFO). `NewSpawnQueueDomain(capacity int)` (0 = no cap). `Admit(projectID string) (Admission, error)`: frozen → `ErrProjectFrozen`; `capacity>0 && live>=capacity` → `AdmissionQueue`; else `live++`, `AdmissionStart`. `AdmitNow`: the same without the cap, for a start that does not wait. `Enqueue(projectID, *AgentDomain) (position int)`. `Release(projectID)` (`live--`, floor 0). `NextToStart(projectID) (*AgentDomain, bool)`: not frozen, room, non-empty → pop head, `live++`. `Remove(projectID, agentID) bool`. `Position(projectID, agentID) int` (1-based, 0 = not waiting). `Freeze(projectID)`, `Thaw(projectID)`, `IsFrozen(projectID)`, `FrozenProjectIDs() []string` (sorted), `ProjectIDsWithAgents() []string` (live>0 or waiting>0, sorted), `DrainAll() []*AgentDomain` | US-02, US-04 |
| `FreezeDto{ProjectReference string; AllProjects bool}`, `FreezeResultDto{ProjectIDs []string; AgentCount int}` | DTO | freeze / thaw input and outcome | US-04, US-07 |

`AgentDomain` gains: `MarkQueued()` (status queued), `MarkFrozen()`, `MarkThawed()` (frozen → running),
`MarkStoppedWhileQueued(now)` (exited, reason `stopped`, no exit code), `MarkStartFailed(now)` (exited, reason
`start_failed`, no exit code), `IsFrozen()`, `ProjectID()`, `ID()`. `AgentDto` gains `QueuePosition int`.
`StartAgentDto` gains `QueueWhenFull bool` (set only by the orchestrator; RPC `StartAgent` never sets it).

### 3.2 `orchestrator` feature

| Name | Kind | Responsibility | Satisfies |
| :--- | :--- | :--- | :--- |
| `GuardrailLimitsVo{MaxSpawnDepth, MessageRatePerMinute int}` | VO | the two limits this feature enforces (0 = none) | US-01, US-03 |
| `ErrSpawnDepthLimit` | sentinel | `ResourceExhausted`, `spawn depth limit reached`; returned as `.WithDetail(fmt.Sprintf("max %d, finish the task yourself instead of spawning another agent", max))` | US-01 |
| `ErrMessageRateLimit` | sentinel | `ResourceExhausted`, `message rate limit reached`; returned `.WithDetail(fmt.Sprintf("%d per minute in this project, stop sending messages and wait for the developer", limit))` | US-03 |
| `NewSpawnDepthLimitDomain(max int)` → `CheckDepth(callerDepth int) error` | Domain | `max>0 && callerDepth+1 > max` → detailed `ErrSpawnDepthLimit` | US-01 |
| `MessageRateDomain` | Domain (stateful, **goroutine-safe**, own `sync.Mutex`; created inside `NewOrchestratorUseCase`, never injected) | `NewMessageRateDomain(limit int)`; `Allow(projectID string, now time.Time) bool`: prune timestamps `<= now-60s`; `limit==0 || len<limit` → append now, true; else refused: warning `{RefusedCount++, LastRefusedAt=now}`, false. `Warnings() []RateLimitWarningDto` (sorted by project id), `Warning(projectID) (RateLimitWarningDto, bool)`, `Clear(projectID)`, `Limit() int` | US-03 |
| `RateLimitWarningDto{ProjectID string; RefusedCount int; LastRefusedAt time.Time; LimitPerMinute int}` | DTO | | US-03, US-06, US-07 |
| `ProjectMessageDto{MessageID, SenderAgentID, SenderName, RecipientAgentID, RecipientName string; Kind MessageKind; Body string; SentAt time.Time; Read bool}`, `ProjectMessagesDto{ProjectID string; Messages []ProjectMessageDto; Warning *RateLimitWarningDto}` | DTO | user listing | US-06, US-07 |
| `MessageHandler` (`message_delivery.go`) | Delivery | serves `MessageService`; **no token** (owner-only socket, like every other user service) | US-03, US-06, US-07 |

`Message` entity gains `ToProjectMessageDto(recipientName string) ProjectMessageDto` (Read = `ReadAt != nil`).

### 3.3 Daemon settings (`internal/daemon/domain.go`)

`GuardrailSettingsDomain`: `NewGuardrailSettingsDomain(chosenDepth, environmentDepth, chosenConcurrency,
environmentConcurrency, chosenRate, environmentRate string) (GuardrailSettingsDomain, error)` — flag > env > default
(2 / 6 / 20); `strconv.Atoi`, must be `>= 0`; errors (exactly):
`invalid max spawn depth "<v>" (use a whole number, 0 for no limit)`,
`invalid project concurrency "<v>" (use a whole number, 0 for no limit)`,
`invalid message rate "<v>" (use a whole number, 0 for no limit)`. Getters `MaxSpawnDepth()`, `ProjectConcurrency()`,
`MessageRatePerMinute()`.

---

## 4. Modified Components

### 4.1 Contracts (additive only)

```proto
// agent.proto
service AgentService {
  ... existing ...
  rpc FreezeProjects(FreezeProjectsRequest) returns (FreezeProjectsResponse);
  rpc ThawProjects(ThawProjectsRequest) returns (ThawProjectsResponse);
}
enum AgentStatus { ... AGENT_STATUS_QUEUED = 4; AGENT_STATUS_FROZEN = 5; }
enum ExitReason { ... EXIT_REASON_START_FAILED = 4; }
message Agent { ... uint32 queue_position = 15; }          // 0 unless queued
message ListAgentsResponse { repeated Agent agents = 1; repeated string frozen_project_ids = 2; }
message FreezeProjectsRequest { string project = 1; bool all = 2; }   // project id or name, or all — exactly one
message FreezeProjectsResponse { repeated string project_ids = 1; uint32 agent_count = 2; }
message ThawProjectsRequest { string project = 1; bool all = 2; }
message ThawProjectsResponse { repeated string project_ids = 1; uint32 agent_count = 2; }

// orchestrator.proto
message TeamAgent { ... uint32 queue_position = 11; }
service MessageService {
  rpc ListMessages(ListMessagesRequest) returns (ListMessagesResponse);
  rpc ListRateLimitWarnings(ListRateLimitWarningsRequest) returns (ListRateLimitWarningsResponse);
  rpc ClearRateLimitWarning(ClearRateLimitWarningRequest) returns (ClearRateLimitWarningResponse);
}
message ListMessagesRequest { string project = 1; uint32 limit = 2; }  // id or name; limit 0 → 200, capped at 1000
message ProjectMessage {
  string message_id = 1; string sender_agent_id = 2; string sender_name = 3;
  string recipient_agent_id = 4; string recipient_name = 5; MessageKind kind = 6; string body = 7;
  int64 sent_at_unix_milli = 8; bool read = 9;
}
message RateLimitWarning { string project_id = 1; uint32 refused_count = 2; int64 last_refused_at_unix_milli = 3; uint32 limit_per_minute = 4; }
message ListMessagesResponse { repeated ProjectMessage messages = 1; RateLimitWarning warning = 2; }  // oldest first; warning unset if none
message ListRateLimitWarningsRequest {}
message ListRateLimitWarningsResponse { repeated RateLimitWarning warnings = 1; }
message ClearRateLimitWarningRequest { string project = 1; }
message ClearRateLimitWarningResponse {}
```

Regenerate with `go generate ./...`.

### 4.2 `AgentUseCase`

Constructor: `NewAgentUseCase(repository, proxy, projects, preparer, stopGracePeriod, scrollbackCapacity, concurrencyCap int)`;
`Deps` gains `ConcurrencyCap int`. Field `queue *SpawnQueueDomain`. `IAgentLaunchPreparer` gains
`Release(ctx, agentID string) error`.

- **Start(dto):** unchanged up to `AssignProject`. Then under the mutex of `liveAgents`: `queue.Admit(projectID)`, or
  `queue.AdmitNow(projectID)` without `dto.QueueWhenFull` (err → return `ErrProjectFrozen`).
  - `AdmissionQueue`: `domain.MarkQueued()`, `queue.Enqueue`, `repository.Create(queued record)` **while still holding
    the mutex** (one insert; guarantees the record exists before any exit can dequeue it); on create error remove from
    queue and return it. Return `ToDto()` with `QueuePosition`.
  - `AdmissionStart`: `launch(ctx, domain, …)`; on error `queue.Release(projectID)` (under mutex) and return.
- **launch(ctx, domain, create bool) error** (private, shared by `Start` and the dequeue path — 2 callers):
  `preparer.Prepare` → `proxy.Start` → `MarkRunning` → `repository.Create` or `Update` → register in `running` under the
  mutex; **if `queue.IsFrozen(projectID)` at registration** → `process.Signal(Pause)`, `MarkFrozen`, update record →
  start pump + waiter (existing code moved, not rewritten).
- **Waiter (on exit):** existing steps, then under mutex `queue.Release(projectID)`; then
  `preparer.Release(context.Background(), id)` (error logged); then `u.startWaiting(projectID)`.
- **startWaiting(projectID)** (private; callers: waiter, `Thaw`): loop { under the mutex of `liveAgents`: skip if `stopping`;
  `next, ok := queue.NextToStart(projectID)`; !ok → return }; `launch(context.Background(), next, …)`;
  error → under mutex `queue.Release`, `next.MarkStartFailed(now)`, update record, log, continue }.
- **List:** each queued DTO gets `QueuePosition = queue.Position(...)` (under mutex). `FrozenProjectIDs()` public
  method (under mutex) used by the handler for `ListAgents.frozen_project_ids`.
- **Stop(id):** not live → load record; if status `queued` and `queue.Remove` under mutex → `MarkStoppedWhileQueued`,
  update, return it. Live and frozen → after `Signal(Terminate)` also `Signal(Resume)` (a paused group must run to act
  on the request); the forced path (`Kill`) works on paused groups as is.
- **Freeze(ctx, FreezeDto) (FreezeResultDto, error)** / **Thaw**: exactly one of reference / All else
  `ErrFreezeTargetRequired`. Reference → `projects.Get` (not found passes through) → its id. All → freeze:
  `queue.ProjectIDsWithAgents()`; thaw: `queue.FrozenProjectIDs()`. Under mutex for each project: `queue.Freeze` /
  `Thaw`; for each `running` agent of the project not exited (freeze: status running; thaw: status frozen) →
  `Signal(Pause|Resume)`, `MarkFrozen|MarkThawed`, collect entity. After unlock: update the collected records; thaw then
  calls `startWaiting` per project. Result = project ids + count of agents changed.
- **StopAll:** under mutex set stopping, `DrainAll()` → each `MarkStoppedWhileQueued` + update; then existing behaviour
  (Stop resumes frozen agents).
- **RecoverInterrupted:** `ListActive` now returns starting/running/queued/frozen; each marked interrupted **and**
  `preparer.Release(ctx, id)` (error logged, not returned).

Delivery: `FreezeProjects` / `ThawProjects` handlers; `protoStatuses` / `protoExitReasons` gain new values;
`toProtoAgent` sets `queue_position`; `Register` passes `deps.ConcurrencyCap`.

### 4.3 `OrchestratorUseCase`

Constructor gains `limits GuardrailLimitsVo` (last-but-one, before clock); creates `NewSpawnDepthLimitDomain` and
`NewMessageRateDomain` internally. `Deps` gains `Limits GuardrailLimitsVo`.

- **SpawnAgent:** step 0 `depth.CheckDepth(claims.SpawnDepth)` before `NewSpawnPlanDomain`. `SpawnPlanDomain.AgentRequest`
  sets `QueueWhenFull: true`. A frozen project surfaces as `agent.ErrProjectFrozen` from `agents.Start`; the existing
  clean-up removes the worktree (nothing left). Queued spawns keep the link row (worktree belongs to the queued agent).
  `TeamAgentDto` gains `QueuePosition` (from `AgentDto`); `TeamMemberDomain.ToDto` copies it.
- **SendMessage:** existing validation (sender, body, target, project match) first; then
  `if !rate.Allow(claims.ProjectID, clock())` → detailed `ErrMessageRateLimit`; then create. **ReportResult unchanged**
  (never metered).
- **ListProjectMessages(ctx, reference string, limit int) (ProjectMessagesDto, error):** `projects.Get(reference)` →
  `messages.ListByProject(ctx, id, limit)` (newest `limit`, returned oldest first) → recipient names from
  `agents.List(ctx, id)` (missing → empty name) → warning from `rate.Warning(id)`.
- **RateLimitWarnings() []RateLimitWarningDto**; **ClearRateLimitWarning(ctx, reference) error** (resolves the project;
  clearing a project without a warning is fine).
- `IMessageRepository.ListByProject(ctx, projectID string, limit int) ([]Message, error)`.
- `AgentLaunchPreparer.Release(ctx, agentID)`: refuse ids that are empty or not a single path element
  (`filepath.Base(id) != id`, `.`, `..`) with an error; else `files.RemoveDirectory(<AgentFilesDirectory>/<agentID>)`
  (missing directory = success). `IPrivateFileProxy.RemoveDirectory(path string) error` (`os.RemoveAll`).
- MCP (`mcp_delivery.go`): `cajex_spawn_agent` output adds `status` and `queue_position`; description says a queued
  agent starts by itself. `cajex_list_agents` rows add `queue_position`. Errors already pass the Connect message through.

### 4.4 Composition root (`cmd/cajex/daemon.go`)

Flags `--max-spawn-depth` (`CAJEX_MAX_SPAWN_DEPTH`), `--project-concurrency` (`CAJEX_PROJECT_CONCURRENCY`),
`--message-rate` (`CAJEX_MESSAGE_RATE`) → `daemon.NewGuardrailSettingsDomain` → error: `cajex daemon: <err>` exit 2.
After listening, log once: `logger.Info("guardrails", "max_spawn_depth", d, "project_concurrency", c,
"message_rate_per_minute", r)` (text handler → `msg=guardrails max_spawn_depth=2 project_concurrency=24
message_rate_per_minute=20`). `featureSettings` gains `Guardrails daemon.GuardrailSettingsDomain`; agent `Deps` gets
`ConcurrencyCap`, orchestrator `Deps` gets `Limits`; `orchestrator.Register` also mounts `MessageService`.

### 4.5 CLI

Shared style of existing commands (`--home` anywhere, unreachable → `cajex <cmd>: cannot reach the cajex daemon at <socket>`
exit 1, refusal → `cajex <cmd>: <message>` exit 1, usage → stderr exit 2; a count of one is singular).

| Command | Behaviour |
| :--- | :--- |
| `cajex freeze (--project <ref> \| --all)` | `FreezeProjects`; prints `frozen <n> agents in <k> projects`; neither/both → usage, exit 2 |
| `cajex thaw (--project <ref> \| --all)` | `ThawProjects`; prints `thawed <n> agents in <k> projects` |
| `cajex messages <project> [--limit N]` | warning line first when present: `! rate limit hit: <n> messages refused, last at <RFC3339 UTC> (limit <l>/min)`; then per message `--- <RFC3339 UTC> <message\|result report> from <sender> (<id>) to <recipient> (<id>) ---` + body; none → `no messages` |
| `cajex messages <project> --clear-warning` | clears; prints `warning cleared` |
| `cajex agent list` | header `ID PROJECT NAME STATUS EXIT QUEUE`; status names add `queued`, `frozen`; QUEUE = `#<n>` or `-`; exit column shows `start failed` for that reason |
| `cajex project` usage | `close <project>  close a project (its agents keep running)` |
| `main.go` usage | `freeze    freeze agents (kill switch)`, `thaw      resume frozen agents`, `messages  list a project's agent messages` |

### 4.6 TUI (`tui/`) — follows DESIGN.md §6 (added by this feature)

- `dto.go`: `AgentStatusQueued`, `AgentStatusFrozen`; `AgentDto.QueuePosition int`; `WindowSnapshotDto` gains
  `FrozenProjectIDs []string`, `Warnings []RateLimitWarningDto{ProjectID string; RefusedCount int}`;
  new `MessageDto{SenderName, RecipientName string; IsReport bool; Body string; SentAtUnixMilli int64}`.
- `repository.go` `IDaemonProxy` gains: `Freeze(ctx, projectID string) error` / `Thaw(ctx, projectID string) error`
  (`""` = all projects), `ListMessages(ctx, projectID string) ([]MessageDto, error)`,
  `ClearRateLimitWarning(ctx, projectID string) error`. `Snapshot` additionally fills frozen ids (from
  `ListAgents.frozen_project_ids`) and warnings (`ListRateLimitWarnings`). Mock updated.
- `domain.go` `WindowDomain`: `IsFrozen(projectID) bool`, `Warning(projectID) (RateLimitWarningDto, bool)`,
  `Warnings()`; agent badge / suffix rules (`QUEUE` + `#n`, `FROZEN`).
- `delivery.go`: `rightPane` mode (`preview` | `messages`), toggled by `v`; in messages mode each refresh also calls
  `ListMessages(selected project)`. Keys: `f` → freeze or thaw selected project (by `IsFrozen`), `F` / `shift+f` →
  `Freeze(ctx, "")`, `c` → clear selected project's warning, `v` → toggle pane. Unavailable (no project selected) →
  amber `select a project first`. Success messages: `✓ froze <name>`, `✓ thawed <name>`, `✓ froze all projects`,
  `✓ thawed all projects`, `✓ cleared warning of <name>`.
- `palette.go`: `ActionFreezeProject` ("Freeze project", PROJECT, `f`), `ActionThawProject` ("Thaw project", PROJECT,
  `f`), `ActionFreezeAll` ("Freeze all projects", APP, `F`), `ActionThawAll` ("Thaw all projects", APP, —),
  `ActionShowMessages` ("Show messages", PROJECT, `v`), `ActionClearWarning` ("Clear rate-limit warning", PROJECT, `c`).
- `view.go`: rail marks, badges, messages pane, persistent status-bar warning (DESIGN §6).

---

## 5. Component Relationships

```mermaid
flowchart TD
    MCP[cajex mcp / orchestrator CLI] -->|token| OH[orchestrator.Handler]
    OH --> OU[OrchestratorUseCase]
    OU --> DL[SpawnDepthLimitDomain]
    OU --> MR[MessageRateDomain]
    OU -->|IAgentRunner.Start QueueWhenFull| AU[AgentUseCase]
    AU --> SQ[SpawnQueueDomain]
    AU -->|IProcessProxy Pause/Resume| PTY[pty.ProcessProxy]
    AU -->|IAgentLaunchPreparer.Release| LP[AgentLaunchPreparer]
    LP -->|RemoveDirectory| FS[PrivateFileProxy]
    User[TUI / cajex freeze, thaw, messages] -->|AgentService.Freeze/Thaw/List| AH[agent.Handler] --> AU
    User -->|MessageService| MH[orchestrator.MessageHandler] --> OU
    Root[cmd/cajex/daemon.go] -->|GuardrailSettingsDomain| AU & OU
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** per-project limit overrides or a token/cost budget. Lands in
  `GuardrailSettingsDomain` (value source) + the owning use case (`SpawnQueueDomain` capacity per project, or a new
  check next to the depth check). The TUI/CLI only display what the RPCs return.
- **Automatic pause on rate limit** (spec's original wording): `OrchestratorUseCase` would call a freeze seam
  (`IAgentRunner` + `Freeze`) when `Allow` refuses — one line plus an interface method.
- **Do not:** count queued agents as live; let the TUI compute queue positions; read limits from env outside the
  composition root; meter result reports.
- **Documented behaviour:** closing a project keeps its agents and its Spawn Queue running (unchanged; help text says so).
- **Known debt:** queue / frozen marks / warnings are memory-only; a Sub-agent's worktree stays after it exits.

### Notes for ac-agent (black-box)

- Entry points: `AgentServiceClient` (`FreezeProjects`, `ThawProjects`, `ListAgents.frozen_project_ids`,
  `Agent.queue_position`, statuses `QUEUED`/`FROZEN`), `OrchestratorServiceClient` (bearer token),
  `MessageServiceClient` (`orchestratorv1connect.NewMessageServiceClient`, no token), CLI `freeze`, `thaw`, `messages`,
  `agent list`, daemon flags `--max-spawn-depth`, `--project-concurrency`, `--message-rate` (pass via `WithArgs`, keep
  the default args such as `--database file::memory:` and `--home`), and the TUI via teatest as in `tui_test.go`.
- Use the existing fake-program technique (orchestrator AC): agents' tokens come from a dump written by a fake program;
  `CAJEX_SPAWN_PROGRAM` = a script that dumps and then sleeps. Use small limits (cap 1–2, rate 3) instead of 6 / 20.
- "Program makes no progress while frozen": a fake program that appends a counter line to a file every 100 ms; while
  frozen the file stops growing (check over ≥ 500 ms), after thaw it grows again. Status via `GetAgent`.
- The sixty-second window boundary is covered by unit tests on `MessageRateDomain` (no clock control from outside).
- Defaults scenario: assert the daemon's stderr contains `max_spawn_depth=2 project_concurrency=24 message_rate_per_minute=20`.
- Launch files: a fake program **named `claude`** (first on `PATH`) gets `<home>/agents/<id>/`; after it exits / after a
  `Kill` + restart with the same home and `WithFileDatabase()`, the folder is gone.

---

## 7. Traceability

| PRD Scenario | Fulfilled by | Verified by |
| :--- | :--- | :--- |
| A root agent spawns a Sub-agent at depth 1 | `SpawnDepthLimitDomain.CheckDepth` passes | AC + domain test |
| A depth-1 agent spawns a Sub-agent at depth 2 | same | AC + domain test |
| A depth-2 agent is told to finish the task itself | `CheckDepth` → `ErrSpawnDepthLimit.WithDetail` before any side effect | AC + usecase test (no worktree/agent calls) |
| The depth check comes before the spawn details are checked | step 0 in `SpawnAgent` | AC + usecase test |
| A max spawn depth of 1 stops depth-1 agents | `CheckDepth` (max=1) | AC (`--max-spawn-depth 1`) + domain test |
| A max spawn depth of 0 means no limit | `CheckDepth` (max=0) | AC + domain test |
| A spawn below the concurrency cap starts at once | `SpawnQueueDomain.Admit` → start | AC + domain test |
| A spawn at the concurrency cap waits in the Spawn Queue | `Admit` → queue, `Enqueue`, queued record, worktree created first | AC + usecase test |
| Queued Sub-agents start in spawn order when places free up | waiter → `Release` → `startWaiting` / `NextToStart` | AC + usecase/domain test |
| One project's full Spawn Queue does not delay another project | per-project book in `SpawnQueueDomain` | AC + domain test |
| Stopping a queued Sub-agent removes it from the Spawn Queue | `Stop` → `Remove`, `MarkStoppedWhileQueued` | AC + usecase test |
| The Developer's own agent is never queued | `StartAgent` RPC leaves `QueueWhenFull=false` | AC + domain test |
| Frozen agents count as live | `live` unchanged by freeze | AC + domain test |
| A concurrency cap of 0 means no limit | `capacity==0` | AC + domain test |
| A message under the rate limit is delivered | `MessageRateDomain.Allow` | AC + domain test |
| A message over the rate limit is refused and the project is flagged | `Allow` false → warning; `ErrMessageRateLimit` | AC (`MessageService.ListMessages.warning`) + usecase test |
| Messages older than one minute no longer count | prune window | domain test (clock) |
| The message rate limit is per project | per-project window | AC + domain test |
| Result reports are never refused or counted | `ReportResult` not metered | AC + usecase test |
| The Developer clears the rate-limit warning | `ClearRateLimitWarning` | AC |
| A message rate limit of 0 means no limit | `limit==0` | AC + domain test |
| Freezing a project pauses all its agents | `AgentUseCase.Freeze`, `ProcessSignalPause` (SIGSTOP group) | AC (counter file) + usecase test |
| Freezing all projects pauses every project with agents | `Freeze{AllProjects}` → `ProjectIDsWithAgents` | AC |
| Thawing a project resumes its agents | `Thaw`, `ProcessSignalResume` | AC + usecase test |
| A frozen project accepts no new agent | `Admit` → `ErrProjectFrozen` | AC + domain test |
| A frozen project accepts no spawn | `agents.Start` → `ErrProjectFrozen`, worktree removed | AC + usecase test |
| A frozen project holds its Spawn Queue | `NextToStart` refuses while frozen; `Thaw` → `startWaiting` | AC + domain test |
| A frozen agent can be stopped | `Stop` sends Resume after Terminate | AC + usecase test |
| Freezing a project without agents marks it frozen | `queue.Freeze` + `frozen_project_ids` | AC |
| Freezing an unknown project is refused | `projects.Get` → `project not found` | AC |
| Thawing all when nothing is frozen changes nothing | `FrozenProjectIDs()` empty | AC |
| Defaults apply when nothing is chosen | `GuardrailSettingsDomain` defaults + log line | AC (stderr) + domain test |
| A start option wins over the environment setting | flag > env | domain test + AC (log line) |
| A setting of 0 removes that limit | `0` accepted | domain test + AC |
| A setting that is not a whole number of zero or more stops the Daemon | parse error → exit 2 | AC + domain test |
| A queued agent shows its queue position | `toProtoAgent.queue_position` → TUI badge | AC (teatest) + tui domain test |
| A frozen agent and its project are marked | `frozen_project_ids`, `FROZEN` badge, rail mark | AC + tui test |
| The freeze key toggles the selected project | `f` → `Freeze` / `Thaw` | AC + delivery test |
| The kill switch key freezes all projects | `F` → `Freeze(ctx, "")` | AC + delivery test |
| The messages view shows the project's messages and result reports | `v` → `ListMessages` (no read marking) | AC + delivery test |
| The rate-limit warning stays visible until cleared | snapshot warnings, status bar, `c` | AC + delivery test |
| Freeze and thaw one project from the command line | `cajex freeze/thaw --project` | AC |
| Freeze and thaw all projects from the command line | `--all` | AC |
| The freeze command needs exactly one target | CLI usage check | AC |
| Listing a project's messages shows the warning | `cajex messages` | AC |
| Clearing the warning from the command line | `cajex messages --clear-warning` | AC |
| The agent list shows queued and frozen agents | `cajex agent list` QUEUE column | AC |
| Launch files are removed when an agent ends | waiter → `preparer.Release` | AC (fake `claude`) + unit |
| Launch files of agents interrupted by a restart are removed | `RecoverInterrupted` → `Release` | AC + usecase test |

---

## 8. Risks & Open Decisions

- **Claude Code under SIGSTOP/SIGCONT:** verified in the real end-to-end run (`E2E.md`).
- **Holding the agent mutex during the queued insert:** one SQLite insert; acceptable for MVP.
- **Bubble Tea key string for shift+f:** handle both `F` and `shift+f`.
- **Parallel safety:** this feature runs alone (wave 3); no rebase conflicts expected.
