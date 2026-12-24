# Orchestrator for Agents — Architecture Design

**Status:** Confirmed (autonomous run)

> **Superseded in part (2026-12-10):** later changes: the spawner chooses the Agent Workspace and the spawn answer names `working_directory` instead of `worktree_path` — PR #17 (`docs/tech-stack.md` amendment 5); the task is passed after `--` — PR #20; an Agent Token is accepted only while its agent has not exited and only for its own agent, with 7 days as the outer limit — PR #21 (`.sdd/2026-12-09-agent-authorization/`); a `shared_worktree` spawn is refused once that worktree is gone — PR #23. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Source PRD:** `.sdd/2026-12-09-orchestrator-mcp/PRD.md`
**Tech context:** Go 1.27 · package-by-feature · Connect-RPC over UDS · GORM + glebarez/sqlite · `github.com/modelcontextprotocol/go-sdk` (v1.8.0, already in the module cache).
**Binding conventions:** `.sdd/2026-12-09-skeleton/ARCH.md` §6. Reuses project-context, worktree-lifecycle and
agent-runtime through consumer-defined interfaces (§3.4) — no logic is duplicated.

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** a new `orchestrator` feature that (a) signs and verifies Agent Tokens, (b) prepares every agent
  launch (token env + Claude Code wiring) through a seam the `agent` feature calls, (c) serves an
  `OrchestratorService` whose every RPC is authenticated by the bearer Agent Token and scoped to the token's project,
  and (d) ships the `cajex mcp` stdio shim, `cajex inbox [--hook]` and `cajex orchestrator …` as thin Connect clients.
- **Guiding principle:** **the project comes from exactly one place — the verified token.** Use-case methods take an
  `AgentTokenClaimsVo` (never a project id from the request); every repository query is keyed by
  `claims.ProjectID`. Everything Claude-Code-specific (config files, hook command, argument order) lives in one
  object, `AgentLaunchPreparer`, so supporting another agent CLI later is an addition there.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `proto/cajex/orchestrator/v1/orchestrator.proto` + `gen/...` | **Add** | `OrchestratorService` (regenerate with `go generate ./...`) |
| `internal/orchestrator/` | **Add** | entity, domain, dto, repository (interfaces), mocks, usecase, launch preparer, delivery (Connect), MCP tool server |
| `internal/infrastructure/sqlite/message_repository.go`, `agent_worktree_repository.go` | **Add** | GORM repositories (each AutoMigrates its entity) |
| `internal/infrastructure/filesystem/private_file_proxy.go` | **Add** | owner-only file writes + token secret load-or-create |
| `internal/infrastructure/git/worktree_proxy.go` | **Modify** | add `DiffStats` |
| `internal/worktree/` | **Modify** | `DiffStatsDto`, `IWorktreeProxy.DiffStats`, `WorktreeUseCase.DiffStats` (+ mock, tests) |
| `internal/agent/` | **Modify** | parent / depth / role on DTO, entity, domain, proto; open-project check; launch-preparer seam; `Register` returns the use case |
| `proto/cajex/agent/v1/agent.proto` | **Modify** | `Agent` gains `parent_agent_id = 12`, `spawn_depth = 13`, `role = 14` (additive) |
| `internal/project/delivery.go` | **Modify** | `Register` returns `*ProjectUseCase` (one-line change anticipated by project ARCH §6) |
| `internal/daemon/domain.go` | **Modify** | `HomeDomain.AgentTokenSecretPath()`, `HomeDomain.AgentFilesDirectory()` |
| `cmd/cajex/daemon.go` | **Modify** | flags `--spawn-program`, `--spawn-args`; wiring of orchestrator; `registerFeatures` takes a settings struct |
| `cmd/cajex/main.go` | **Modify** | dispatch `mcp`, `inbox`, `orchestrator`; usage lines |
| `cmd/cajex/mcp.go`, `inbox.go`, `orchestrator.go` | **Add** | CLI clients |
| `go.mod` | **Modify** | require `github.com/modelcontextprotocol/go-sdk v1.8.0` |
| `test/acceptance/orchestrator_test.go` | **Add** (ac-agent) | PRD scenarios; `agent_test.go` updated so its agents use a registered, open project |
| `.sdd/UL-MAP.md` | **Modify** | Bridge, Turn Reminder, Change Counts, Spawn Settings, Agent Token Secret |
| Guardrails (depth limit, queue, rate limit, freeze), merge, attach, TUI | **Not touched** | F6 / F7 / F9 / F8 |
| `job/`, `health/`, `rpcerror`, `uds` | **Not touched** | reused as-is |

---

## 3. New Classes / Modules

### 3.1 Contract — `proto/cajex/orchestrator/v1/orchestrator.proto`

The Agent Token travels in the request header **`Authorization: Bearer <token>`**; no message has a project field.

```proto
syntax = "proto3";
package cajex.orchestrator.v1;

service OrchestratorService {
  rpc SpawnAgent(SpawnAgentRequest) returns (SpawnAgentResponse);
  rpc ListAgents(ListAgentsRequest) returns (ListAgentsResponse);
  rpc SendMessage(SendMessageRequest) returns (SendMessageResponse);
  rpc ReadInbox(ReadInboxRequest) returns (ReadInboxResponse);
  rpc ReportResult(ReportResultRequest) returns (ReportResultResponse);
}
message TeamAgent {
  string agent_id = 1; string name = 2; string role = 3;
  string status = 4;                 // "starting" | "running" | "exited"
  string parent_agent_id = 5;        // empty for a root agent
  uint32 spawn_depth = 6;
  string branch = 7; string base_branch = 8;   // empty unless the agent was spawned (has a worktree)
  string working_directory = 9;
  int64 created_at_unix_milli = 10;
}
message SpawnAgentRequest { string name = 1; string role = 2; string task_prompt = 3; string base_branch = 4; }
message SpawnAgentResponse { TeamAgent agent = 1; }
message ListAgentsRequest {}
message ListAgentsResponse { repeated TeamAgent agents = 1; }
message SendMessageRequest { string target_agent_id = 1; string body = 2; }
message SendMessageResponse { string message_id = 1; }
message ReadInboxRequest {}
message ReadInboxResponse { repeated InboxMessage messages = 1; }
enum MessageKind { MESSAGE_KIND_UNSPECIFIED = 0; MESSAGE_KIND_MESSAGE = 1; MESSAGE_KIND_RESULT_REPORT = 2; }
message InboxMessage {
  string message_id = 1; string sender_agent_id = 2; string sender_name = 3;
  MessageKind kind = 4; string body = 5; int64 sent_at_unix_milli = 6;
}
message DiffStats { uint32 files_changed = 1; uint32 insertions = 2; uint32 deletions = 3; }
message ReportResultRequest { string summary = 1; }
message ReportResultResponse { string message_id = 1; string parent_agent_id = 2; DiffStats stats = 3; }
```

### 3.2 `internal/orchestrator/` files

```text
entity.go            Message, AgentWorktree (+ ToDomain / ToDto)
domain.go            sentinels, constants, AgentTokenClaimsVo, AgentTokenKeyDomain, AgentRole, SpawnSettingsDomain,
                     SpawnPlanDomain, MessageDomain, ResultReportDomain, ClaudeLaunchFilesDomain
dto.go               SpawnAgentDto, TeamAgentDto, InboxMessageDto, ReportResultDto, LaunchSettingsVo
repository.go        IMessageRepository, IAgentWorktreeRepository, IPrivateFileProxy,
                     IProjectReader, IWorktreeManager, IAgentRunner
repository_mock.go   testify mocks for all six
usecase.go           OrchestratorUseCase
launch.go            AgentLaunchPreparer (implements agent.IAgentLaunchPreparer)
delivery.go          Handler, Deps, Register (Connect)
mcp_delivery.go      NewToolServer (MCP tools → Connect client)
*_test.go
```

### 3.3 Units

| Name | Kind | Responsibility | Satisfies |
| :--- | :--- | :--- | :--- |
| `AgentTokenClaimsVo` | VO | `ProjectID, AgentID string; SpawnDepth int; ExpiresAt time.Time` | US-01 |
| `AgentTokenKeyDomain` | Domain | `NewAgentTokenKeyDomain(secret []byte) (AgentTokenKeyDomain, error)` (secret < 32 bytes → error). `Issue(claims) string`: token = `"v1." + b64url(json claims) + "." + b64url(HMAC-SHA256(secret, "v1." + payload))` (raw URL encoding, JSON keys `p`,`a`,`d`,`e` (unix seconds)). `Verify(raw string, now time.Time) (AgentTokenClaimsVo, error)`: wrong shape / version / bad base64 / `!hmac.Equal` / bad JSON / empty project or agent / `now >= ExpiresAt` → `ErrAgentTokenInvalid`. Stateless after construction (safe to share) | US-01 |
| `AgentRole` | string type | `architect`, `coder`, `reviewer`, `tester`, `researcher`; `IsKnown()` | US-03 |
| `SpawnSettingsDomain` | Domain | `NewSpawnSettingsDomain(chosenProgram, environmentProgram, chosenArgs, environmentArgs string)`; precedence flag > env > default; program default `claude`; args = `strings.Fields` (default none). `Program()`, `Arguments()` (copy) | US-03 |
| `SpawnPlanDomain` | Domain | `NewSpawnPlanDomain(dto SpawnAgentDto, caller AgentTokenClaimsVo) (SpawnPlanDomain, error)`: trims; empty name → `ErrNameRequired`; unknown role → `ErrRoleUnknown`; empty task → `ErrTaskRequired` (checked in that order: name, role, task). `BaseBranch(callerBranch string) string` (requested, else caller's branch, else empty = repository current branch). `WorktreeRequest(repositoryPath, callerBranch) worktree.CreateWorktreeDto`. `AgentRequest(settings SpawnSettingsDomain, checkoutPath string) agent.StartAgentDto` (ProjectID = caller's, Name, Role, WorkingDirectory, Command = settings program, Arguments = settings args + `--` + task (the end-of-options marker keeps a task starting with `-` a message, never an option), ParentAgentID = caller agent, SpawnDepth = caller depth + 1) | US-03 |
| `MessageDomain` | Domain | `NewMessageDomain(projectID string, sender agent.AgentDto, recipientID string, kind MessageKind, body string, now)`: blank body → `ErrMessageBodyRequired`; > 64 KiB → `ErrMessageBodyTooLong`; id `msg-` + 12 hex (`crypto/rand`). `ToEntity()` | US-05/06 |
| `ResultReportDomain` | Domain | `NewResultReportDomain(sender agent.AgentDto, link *AgentWorktree, stats worktree.DiffStatsDto, summary string)`; `Body()`: `"Result report from <name> (<id>)"` + (`" on branch <branch> (base <base>)"` when link) + `"\n<n> files changed, <i> insertions(+), <d> deletions(-)\n\n<summary>"` | US-06 |
| `ClaudeLaunchFilesDomain` | Domain | `NewClaudeLaunchFilesDomain(programPath, token, homeDirectory string)`; `McpConfig() []byte` = `{"mcpServers":{"cajex-orchestrator":{"type":"stdio","command":<programPath>,"args":["mcp"],"env":{"CAJEX_AGENT_TOKEN":<token>,"CAJEX_HOME":<home>}}}}`; `Settings() []byte` = `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":<hook>}]}],"Stop":[{"hooks":[{"type":"command","command":<hook>}]}]}}` with `<hook>` = shell-single-quoted program path + `" inbox --hook"`. Built with `encoding/json` from structs (no string concatenation of JSON) | US-07 |
| `Message` entity | Entity | `ID` (pk), `ProjectID` (index), `SenderAgentID`, `SenderName`, `RecipientAgentID` (index), `Kind string`, `Body`, `CreatedAt`, `ReadAt *time.Time`. `ToDto() InboxMessageDto` | US-05 |
| `AgentWorktree` entity | Entity | `AgentID` (pk), `ProjectID` (index), `WorktreeID`, `Branch`, `BaseBranch`, `CheckoutPath`, `CreatedAt` — links a spawned agent to its worktree | US-03/04/06 |
| `IMessageRepository` | Interface | `Create(ctx, *Message) error`; `TakeUnread(ctx, projectID, recipientAgentID string, readAt time.Time) ([]Message, error)` — in **one transaction** selects unread rows of that project + recipient ordered `created_at, id`, sets `read_at`, returns them | US-05 |
| `IAgentWorktreeRepository` | Interface | `Create(ctx, *AgentWorktree) error`; `FindByAgentID(ctx, agentID) (*AgentWorktree, error)` (missing → `ErrAgentWorktreeNotFound`, an internal sentinel never returned to callers); `ListByProject(ctx, projectID) ([]AgentWorktree, error)` | US-03/04/06 |
| `IPrivateFileProxy` | Interface | `WriteFile(path string, content []byte) error` (parents `0700`, file `0600`, replaces); `ReadOrCreateSecret(path string) ([]byte, error)` (missing → 32 random bytes written `0600`; existing → chmod `0600`, return content) | US-01/07 |
| `AgentLaunchPreparer` | Component (stateless) | `NewAgentLaunchPreparer(key AgentTokenKeyDomain, files IPrivateFileProxy, settings LaunchSettingsVo, clock func() time.Time)`; implements `agent.IAgentLaunchPreparer`: `Prepare(ctx, agent.LaunchDto) (agent.LaunchAdditionsDto, error)` → token with expiry `now + TokenLifetime` (7 × 24 h); env `CAJEX_AGENT_TOKEN`, `CAJEX_HOME`; when `filepath.Base(dto.Command) == "claude"`: writes `<AgentFilesDirectory>/<agent_id>/mcp.json` and `settings.json` via `files`, arguments `["--mcp-config", <mcp.json>, "--settings", <settings.json>]` | US-01/07 |
| `LaunchSettingsVo` | VO | `ProgramPath` (absolute path of the running `cajex`), `HomeDirectory`, `AgentFilesDirectory` | US-07 |
| `OrchestratorUseCase` | UseCase | §3.5 | US-01, 03–06 |
| `Handler`, `Deps`, `Register` | Delivery | Every RPC: `claims, err := h.useCase.Authenticate(bearer(request.Header()))` (`Authorization` must start with `Bearer `; else empty → invalid) → use case → proto. `Deps{TokenKey AgentTokenKeyDomain; ProjectReader IProjectReader; WorktreeManager IWorktreeManager; AgentRunner IAgentRunner; MessageRepository IMessageRepository; AgentWorktreeRepository IAgentWorktreeRepository; SpawnSettings SpawnSettingsDomain}`; `Register(mux, deps)` mounts with the error interceptor | all |
| `NewToolServer` (`mcp_delivery.go`) | Delivery (MCP) | `NewToolServer(client orchestratorv1connect.OrchestratorServiceClient, token, version string) *mcp.Server`: server `Implementation{Name: "cajex-orchestrator", Version}`; registers the five tools (§3.6) with `mcp.AddTool`; each handler builds a Connect request, sets `Authorization: Bearer <token>`, calls the client and maps the response to the tool output struct. A Connect error becomes a tool error whose text is `connectError.Message()`; `connect.CodeUnavailable` → `cannot reach the cajex daemon` | US-08 |

Sentinels (`domain.go`; message = what callers see):

| Sentinel | Kind | Message |
| :--- | :--- | :--- |
| `ErrAgentTokenInvalid` | Unauthenticated | `agent token is missing or invalid` |
| `ErrNameRequired` | InvalidArgument | `name is required` |
| `ErrRoleUnknown` | InvalidArgument | `role must be one of architect, coder, reviewer, tester, researcher` |
| `ErrTaskRequired` | InvalidArgument | `task is required` |
| `ErrMessageBodyRequired` | InvalidArgument | `message body is required` |
| `ErrMessageBodyTooLong` | InvalidArgument | `message body is too long` |
| `ErrProjectNotOpen` | FailedPrecondition | `project is not open` |
| `ErrAgentNotFound` | NotFound | `agent not found` |
| `ErrNoParent` | FailedPrecondition | `agent has no parent to report to` |

Worktree errors (`worktree branch already exists`, `base branch not found`) and project / agent errors pass through
unchanged — they are already domain errors with the right kind.

### 3.4 Consumer-defined interfaces (`orchestrator/repository.go`) and who satisfies them

| Interface | Methods | Satisfied by (in `registerFeatures`) |
| :--- | :--- | :--- |
| `IProjectReader` | `Get(ctx, reference string) (project.ProjectDto, error)` | `*project.ProjectUseCase` |
| `IWorktreeManager` | `Create(ctx, worktree.CreateWorktreeDto) (worktree.WorktreeDto, error)`; `Remove(ctx, worktree.RemoveWorktreeDto) error`; `DiffStats(ctx, worktreeID string) (worktree.DiffStatsDto, error)` | `*worktree.WorktreeUseCase` |

> *2026-12-10 debt sweep:* `Manager` is a banned suffix (`naming.md`, "跨 feature 的消費端介面"). `IWorktreeManager` is
> split into `IWorktreeProvisioner` (`Create`, `Remove`, `Get`, `List`) and `IWorktreeChangeCounter` (`DiffStats`);
> `Deps.WorktreeManager` became `Deps.WorktreeProvisioner` + `Deps.WorktreeChangeCounter` (both `*worktree.WorktreeUseCase`).
> Mentions of `IWorktreeManager` elsewhere in this document and in the daemon-lifecycle ARCH are historical.
| `IAgentRunner` | `Start(ctx, agent.StartAgentDto) (agent.AgentDto, error)`; `Get(ctx, id) (agent.AgentDto, error)`; `List(ctx, projectID) ([]agent.AgentDto, error)`; `Stop(ctx, id) (agent.AgentDto, error)` | `*agent.AgentUseCase` |

Importing another feature's **DTO types** is allowed (precedent: `job.IWorktreeGarbageCollector` uses
`worktree.GarbageCollectionDto`); no feature calls another's internals.

Dependency graph (no cycles): `orchestrator → agent, worktree, project`; `agent → project` (DTO only).

### 3.5 `OrchestratorUseCase` (`NewOrchestratorUseCase(key, projects, worktrees, agents, messages, links, settings, clock)`)

| Method | Behaviour |
| :--- | :--- |
| `Authenticate(raw string) (AgentTokenClaimsVo, error)` | `key.Verify(raw, clock())` |
| `SpawnAgent(ctx, claims, SpawnAgentDto) (TeamAgentDto, error)` | 1 `NewSpawnPlanDomain` (refusals before any side effect). 2 `projects.Get(ctx, claims.ProjectID)`; `!IsOpen` → `ErrProjectNotOpen`. 3 caller branch = `links.FindByAgentID(claims.AgentID)` → `Branch` (not found → `""`). 4 `worktrees.Create(plan.WorktreeRequest(project.RootPath, callerBranch))`. 5 `agents.Start(plan.AgentRequest(settings, wt.CheckoutPath))`; error → `worktrees.Remove({wt.WorktreeID, Force: true})`, return `errors.Join(err, removeErr)` (the start error's kind wins in the interceptor — it uses `errors.As` on the first match). 6 `links.Create(AgentWorktree{…})` with `context.WithoutCancel`; error → `agents.Stop` + `worktrees.Remove(force)`, return the error. 7 return the team view |
| `ListAgents(ctx, claims)` | `agents.List(ctx, claims.ProjectID)` + `links.ListByProject(claims.ProjectID)` joined by agent id → `[]TeamAgentDto` (oldest first, as the agent list already is) |
| `SendMessage(ctx, claims, targetID, body) (string, error)` | `target := agents.Get(targetID)`; `ErrAgentNotFound` from agent **or** `target.ProjectID != claims.ProjectID` → `ErrAgentNotFound`. `sender := agents.Get(claims.AgentID)` (missing → `ErrAgentNotFound`). `NewMessageDomain(...)` → `messages.Create`. Body validated **before** the target lookup |
| `ReadInbox(ctx, claims) ([]InboxMessageDto, error)` | `messages.TakeUnread(ctx, claims.ProjectID, claims.AgentID, clock())` |
| `ReportResult(ctx, claims, summary) (ReportResultDto, error)` | `caller := agents.Get(claims.AgentID)`; `caller.ParentAgentID == ""` → `ErrNoParent`. `link := links.FindByAgentID` (missing → no stats, zero counts); `stats := worktrees.DiffStats(link.WorktreeID)`. `NewResultReportDomain(...).Body()` → `NewMessageDomain(claims.ProjectID, caller, caller.ParentAgentID, MessageKindResultReport, body, now)` → `messages.Create` → `{MessageID, ParentAgentID, Stats}` |

### 3.6 MCP tools (`mcp_delivery.go`)

Input / output structs use `json` tags (snake_case) and `jsonschema` descriptions; the SDK derives the schemas.

| Tool | Input | Output |
| :--- | :--- | :--- |
| `cajex_spawn_agent` | `name`, `role` (enum in description), `task_prompt`, `base_branch` (optional) | `agent_id`, `name`, `role`, `branch`, `base_branch`, `worktree_path`, `parent_agent_id`, `spawn_depth` |
| `cajex_list_agents` | — | `agents: [{agent_id, name, role, status, parent_agent_id, spawn_depth, branch, working_directory}]` |
| `cajex_send_message` | `target_agent_id`, `body` | `message_id` |
| `cajex_read_inbox` | — | `messages: [{message_id, from_agent_id, from_name, kind ("message" \| "result_report"), body, sent_at (RFC 3339)}]` |
| `cajex_report_result` | `summary` | `message_id`, `parent_agent_id`, `files_changed`, `insertions`, `deletions` |

Descriptions tell the model what each tool is for (e.g. report: "Call when your assigned task is finished; your
parent agent receives your summary and change counts").

### 3.7 Infrastructure

- **`sqlite.MessageRepository`** / **`sqlite.AgentWorktreeRepository`**: constructors AutoMigrate their entity; GORM
  typed API only; `TakeUnread` uses `db.Transaction` (`Where(&Message{ProjectID, RecipientAgentID}).Where("read_at IS NULL")`
  is acceptable as GORM's parameterised condition; then `Model(&Message{}).Where("id IN ?", ids).Update("read_at", t)`).
- **`filesystem.PrivateFileProxy`** (`internal/infrastructure/filesystem/private_file_proxy.go`).
- **`git.WorktreeProxy.DiffStats(ctx, checkoutPath, baseBranch)`**: counts everything in the worktree without touching
  its real index: `mergeBase := git -C checkout merge-base HEAD <base>`; temp index = copy of
  `git rev-parse --git-path index` (absolute) into `os.CreateTemp`; with env `GIT_INDEX_FILE=<temp>`:
  `git -C checkout add -A` then `git -C checkout diff --cached --shortstat <mergeBase>`; parse
  `N file(s) changed, I insertion(s)(+), D deletion(s)(-)` (any part may be missing; empty output → zeros); remove the
  temp file. Missing base → `worktree.ErrBaseBranchNotFound`.

### 3.8 CLI (`cmd/cajex/`)

All clients: socket from `daemon.NewHomeDomain(--home, $CAJEX_HOME, userHome).SocketPath()`, client via
`uds.NewHTTPClient`, token from `$CAJEX_AGENT_TOKEN` sent as `Authorization: Bearer`. Unreachable daemon →
`cajex <cmd>: cannot reach the cajex daemon at <socket>`, exit 1; refusal → `cajex <cmd>: <message>`, exit 1; usage
error → usage on stderr, exit 2; token unset → `cajex <cmd>: CAJEX_AGENT_TOKEN is not set`, exit 1.

| Command | Behaviour |
| :--- | :--- |
| `cajex mcp [--home <dir>]` | token unset → exit 1 at once. Else `orchestrator.NewToolServer(client, token, version).Run(ctx, &mcp.StdioTransport{})` until stdin closes / SIGINT / SIGTERM; exit 0 |
| `cajex inbox [--home <dir>] [--hook]` | `ReadInbox`. Without `--hook`: no messages → `no unread messages`; else the reminder text below. With `--hook`: reads stdin JSON (best effort) for `hook_event_name`; no messages → prints nothing; `Stop` → prints `{"decision":"block","reason":<reminder text>}`; anything else → prints the reminder text. In hook mode **every failure** (token unset, daemon unreachable, refusal) prints to stderr and exits **0** so the agent is never blocked |
| `cajex orchestrator spawn --name N --role R --task T [--base B]` | prints `<agent_id>\t<branch>\t<worktree_path>` |
| `cajex orchestrator list` | `tabwriter` table `ID NAME ROLE STATUS PARENT DEPTH BRANCH` (`-` for empty values) |
| `cajex orchestrator send <agent-id> <body>` | prints `sent <message_id>` |
| `cajex orchestrator report <summary>` | prints `reported to <parent> (<n> files changed, <i> insertions(+), <d> deletions(-))` |

Reminder text: first line `[cajex] <n> unread messages` (`1 unread message`); per message a header
`--- message from <name> (<id>) at <RFC 3339 UTC> ---` (or `--- result report from …`) then the body.
`--home` and flags may appear before or after positionals (same parsing pattern as `cmd/cajex/worktree.go`).

---

## 4. Modified Components

### 4.1 `internal/agent`

- `StartAgentDto` + `ParentAgentID string`, `SpawnDepth int`, `Role string` (set only by the orchestrator; the
  `StartAgent` RPC leaves them empty → root agent). `AgentDto`, `Agent` entity (`ParentAgentID`, `SpawnDepth`,
  `Role` columns), `AgentDomain` and `toProtoAgent` carry them.
- New DTOs: `LaunchDto{AgentID, ProjectID string; SpawnDepth int; Command string}`,
  `LaunchAdditionsDto{Environment map[string]string; Arguments []string}`.
- New interfaces in `repository.go`: `IProjectReader { Get(ctx, reference string) (project.ProjectDto, error) }`,
  `IAgentLaunchPreparer { Prepare(ctx, LaunchDto) (LaunchAdditionsDto, error) }`.
- New sentinel `ErrProjectNotOpen` (FailedPrecondition, `project is not open`).
- `AgentUseCase.Start`: `NewAgentDomain` (still refuses empty project with `ErrProjectRequired`) → `projects.Get(ctx,
  dto.ProjectID)` (not found passes through as `project not found`) → `!IsOpen` → `ErrProjectNotOpen` → the domain is
  built with the **resolved project id** → `preparer.Prepare(LaunchDto{...})` → `proxy.Start(domain.ProcessSpecWith(additions))`.
  `ProcessSpecWith` puts `additions.Arguments` **before** the agent's own arguments and overlays
  `additions.Environment` on the caller's environment (additions win). Additions are **never persisted**: the record
  keeps the caller's arguments.
- `Deps` + `ProjectReader`, `LaunchPreparer`; `NewAgentUseCase(repository, proxy, projects, preparer, grace, capacity)`.
- `Register(mux, deps) (*AgentUseCase, error)` — the composition root uses `useCase.StopAll` as the stop hook.
- Existing unit tests updated for the new constructor (mocks: `MockProjectReader`, `MockAgentLaunchPreparer`).

### 4.2 `internal/worktree`

`DiffStatsDto{FilesChanged, Insertions, Deletions int}`; `IWorktreeProxy.DiffStats(ctx, checkoutPath, baseBranch string) (DiffStatsDto, error)`;
`WorktreeUseCase.DiffStats(ctx, worktreeID) (DiffStatsDto, error)`: `FindByID` → proxy with the record's checkout and
base branch. Mock + unit test.

### 4.3 `internal/project/delivery.go`

`func Register(mux, deps) *ProjectUseCase` (returns the use case it builds).

### 4.4 `internal/daemon/domain.go`

`AgentTokenSecretPath()` = `<home>/agent-token.key`; `AgentFilesDirectory()` = `<home>/agents`.

### 4.5 `cmd/cajex/daemon.go`

- Flags `--spawn-program` (env `CAJEX_SPAWN_PROGRAM`, default `claude`) and `--spawn-args` (env `CAJEX_SPAWN_ARGS`,
  split like a shell splits words, default empty) → `orchestrator.NewSpawnSettingsDomain`. *2026-12-10 debt sweep:* the
  options were split on white space, so one could not hold a blank; they are now split by
  `internal/utilities/shellwords` (the grammar the TUI's program field uses, moved there so both share it), and options
  a shell could not split (unclosed quote, trailing backslash) stop the Daemon at start with exit code 2.
- `programPath, _ := os.Executable()` then `filepath.EvalSymlinks` (failure → exit 1).
- `registerFeatures(mux, store, settings featureSettings)` where
  `type featureSettings struct { Version string; Jobs job.BackgroundJobSettingsDomain; Home daemon.HomeDomain; Spawn orchestrator.SpawnSettingsDomain; ProgramPath string }`
  (one struct so future features add a field instead of a parameter). Wiring order:

```go
projectUseCase := project.Register(mux, project.Deps{...})
worktreeUseCase := worktree.Register(mux, worktree.Deps{...})
files := filesystem.NewPrivateFileProxy()
secret, err := files.ReadOrCreateSecret(settings.Home.AgentTokenSecretPath())         // err → return
tokenKey, err := orchestrator.NewAgentTokenKeyDomain(secret)                         // err → return
preparer := orchestrator.NewAgentLaunchPreparer(tokenKey, files, orchestrator.LaunchSettingsVo{
	ProgramPath: settings.ProgramPath, HomeDirectory: settings.Home.Directory(),
	AgentFilesDirectory: settings.Home.AgentFilesDirectory()}, time.Now)
agentUseCase, err := agent.Register(mux, agent.Deps{AgentRepository: ..., ProcessProxy: pty.NewProcessProxy(),
	ProjectReader: projectUseCase, LaunchPreparer: preparer})
messages, err := sqlite.NewMessageRepository(store); links, err := sqlite.NewAgentWorktreeRepository(store)
orchestrator.Register(mux, orchestrator.Deps{TokenKey: tokenKey, ProjectReader: projectUseCase,
	WorktreeManager: worktreeUseCase, AgentRunner: agentUseCase, MessageRepository: messages,
	AgentWorktreeRepository: links, SpawnSettings: settings.Spawn})
// stop hooks: []func(context.Context){agentUseCase.StopAll}
```

> Rebase note: F7+F9 and F8 also touch `registerFeatures`, `main.go` and possibly `IWorktreeProxy`. Keep every side.

### 4.6 `cmd/cajex/main.go`

Dispatch `mcp` → `runMcp`, `inbox` → `runInbox`, `orchestrator` → `runOrchestrator` (remove `mcp` from the
not-implemented stub list). Usage lines: `mcp       run the agent bridge (stdio MCP server)`,
`inbox     show the calling agent's unread messages`, `orchestrator  act as an agent: spawn, list, send, report`.

---

## 5. Component Relationships

```mermaid
flowchart TD
    Claude[Claude Code agent] -->|stdio MCP| Shim[cajex mcp → NewToolServer]
    Claude -->|hooks| Inbox[cajex inbox --hook]
    Shim -->|Connect + Bearer token| H[orchestrator.Handler]
    Inbox -->|Connect + Bearer token| H
    CLI[cajex orchestrator …] -->|Connect + Bearer token| H
    H --> UC[OrchestratorUseCase]
    UC --> K[AgentTokenKeyDomain]
    UC -->|IProjectReader| PU[project.ProjectUseCase]
    UC -->|IWorktreeManager| WU[worktree.WorktreeUseCase]
    UC -->|IAgentRunner| AU[agent.AgentUseCase]
    UC --> MR[(IMessageRepository)]
    UC --> LR[(IAgentWorktreeRepository)]
    AU -->|IProjectReader| PU
    AU -->|IAgentLaunchPreparer| LP[AgentLaunchPreparer]
    LP --> K
    LP -->|IPrivateFileProxy| FS[filesystem.PrivateFileProxy]
    WU --> GP[git.WorktreeProxy + DiffStats]
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** F6 guardrails — refuse spawns past depth 2, queue spawns past 6 active agents,
  rate-limit messages, freeze.
- **Where it lands:** all in `OrchestratorUseCase.SpawnAgent` / `SendMessage` (claims already carry depth; the
  project id is the queue/rate key) plus a `SpawnQueue` component; no change to the token, shim or delivery. Freeze
  is agent-runtime (`SIGSTOP`).
- **Another agent CLI (Codex, OpenCode):** add a branch in `AgentLaunchPreparer` (its own launch-files domain);
  nothing else changes.
- **Do not hardcode:** the token lifetime outside `TokenLifetime`; `claude` detection outside the preparer; project
  ids taken from requests anywhere in the orchestrator.
- **Known debt / deferred:** no token renewal (7-day lifetime) or revocation when an agent exits; per-agent launch
  files under `<home>/agents/` are never cleaned; a Sub-agent's Worktree stays after it exits; the Agent Token protects
  only the orchestrator service — other services on the owner-only socket remain reachable by any owner process.

### Notes for ac-agent (black-box)

- Public entry points: `orchestratorv1connect.OrchestratorServiceClient` (header `Authorization: Bearer <token>`),
  the existing `ProjectService` / `AgentService` / `WorktreeService` clients, `RunCLI` / `StartCLI` for
  `mcp`, `inbox`, `orchestrator`, and **`cajex mcp` driven as an MCP client** with
  `github.com/modelcontextprotocol/go-sdk/mcp` (`mcp.NewClient` + `&mcp.CommandTransport{Command: exec.Command(BinaryPath, "mcp")}`
  with env `CAJEX_HOME=<d.Home>`, `CAJEX_AGENT_TOKEN=<token>`). Importing the SDK in tests is allowed.
- **Never run real Claude Code.** Put an executable fake `claude` script first in the daemon's `PATH` (`WithEnv`) that
  writes its arguments (one per line), `$CAJEX_AGENT_TOKEN`, `$CAJEX_HOME`, `$PWD` and the contents of the files after
  `--mcp-config` / `--settings` into a dump file under a temp dir named by an env var you pass to the daemon (inherited
  by agents), keyed by `$$` or `$PWD`, then `exec sleep 300`. Read the token of a root agent from its dump. Alternatively
  `CAJEX_SPAWN_PROGRAM` / `CAJEX_SPAWN_ARGS` choose the spawn program and extra args.
- **Existing `agent_test.go`** must be updated: agents now need a registered, open project (register a temp git repo,
  open it, use its id or name). This is a spec change, not a test bug.
- Expired / six-day token scenarios are covered by unit tests on `AgentTokenKeyDomain` (no clock control from
  outside); the AC covers missing and altered tokens.
- Paths: compare after `filepath.EvalSymlinks` (macOS `/var` → `/private/var`).
- Report counts: create a file with 3 lines in the Sub-agent's worktree (no commit needed) → `1 file changed,
  3 insertions(+), 0 deletions(-)`.
- Refusal kinds: `unauthenticated`, `invalid_argument`, `not_found`, `failed_precondition`, `already_exists`.

---

## 7. Traceability

| PRD Scenario | Fulfilled by | Verified by |
| :--- | :--- | :--- |
| A started agent receives its Agent Token and the Cajex Home | `AgentLaunchPreparer.Prepare`, `ProcessSpecWith` | AC (fake program dump) + unit |
| Each agent receives its own Agent Token | `AgentTokenKeyDomain.Issue` (agent id in claims) | AC + unit |
| A request without an Agent Token is refused | `Handler` bearer parsing, `Authenticate` | AC `unauthenticated` |
| An altered Agent Token is refused | `AgentTokenKeyDomain.Verify` (`hmac.Equal`) | AC + unit |
| An expired Agent Token is refused | `Verify` expiry check | unit (`AgentTokenKeyDomain`) |
| An Agent Token six days old is still accepted | `Verify`, `TokenLifetime` | unit |
| An agent is started for an open project named by its Display Name | `AgentUseCase.Start` + `IProjectReader` | AC + agent usecase test |
| An agent for an unknown project is refused | `project.ErrProjectNotFound` pass-through | AC `not_found` |
| An agent for a closed project is refused | `agent.ErrProjectNotOpen` | AC `failed_precondition` |
| A root agent spawns a Sub-agent from the current branch | `SpawnAgent`, `SpawnPlanDomain`, worktree + agent use cases, `AgentWorktree` | AC (MCP + dump) + usecase test |
| Without a Base Branch a Sub-agent's Sub-agent starts from its parent's branch | `SpawnPlanDomain.BaseBranch`, `links.FindByAgentID` | AC (child token from dump) + domain test |
| A named Base Branch is used | `SpawnPlanDomain` | AC |
| An unknown role is refused | `ErrRoleUnknown` | AC + domain test |
| An empty task is refused | `ErrTaskRequired` | AC + domain test |
| An empty name is refused | `ErrNameRequired` | AC + domain test |
| A name whose branch already exists is refused | `worktree.ErrWorktreeBranchExists` pass-through | AC `already_exists` |
| An unknown Base Branch is refused | `worktree.ErrBaseBranchNotFound` pass-through | AC `not_found` |
| Spawning in a closed project is refused | `SpawnAgent` step 2 → `ErrProjectNotOpen` | AC |
| The Developer's extra start options reach spawned Claude Code agents | `SpawnSettingsDomain`, `SpawnPlanDomain.AgentRequest` | AC (`CAJEX_SPAWN_ARGS`) + domain test |
| A task that looks like an option stays the first message | `SpawnPlanDomain.AgentRequest` | domain test (table of `-`/`--` tasks) + AC (`--` right before the task) |
| The Developer can choose the program for spawned agents | `SpawnSettingsDomain` (`CAJEX_SPAWN_PROGRAM`) | AC |
| Listing shows the caller's project only | `ListAgents` keyed by `claims.ProjectID` | AC (two projects) |
| A message reaches the target's Inbox | `SendMessage`, `ReadInbox`, `TakeUnread` | AC |
| A read message is not handed out again | `TakeUnread` marks read in a transaction | AC + repository test |
| Messages arrive oldest first | `TakeUnread` order | AC + repository test |
| A message to another project's agent is refused as unknown | `SendMessage` project check → `ErrAgentNotFound` | AC |
| A message to an unknown agent is refused | `ErrAgentNotFound` | AC |
| An empty message is refused | `ErrMessageBodyRequired` | AC + domain test |
| A Sub-agent reports with its change counts | `ReportResult`, `ResultReportDomain`, `WorktreeProxy.DiffStats` | AC + git proxy test |
| A Sub-agent that changed nothing reports zero changes | `DiffStats` empty output → zeros | AC + git proxy test |
| A root agent cannot report | `ErrNoParent` | AC |
| A Claude Code agent is started with the bridge and the turn reminders | `AgentLaunchPreparer`, `ClaudeLaunchFilesDomain` | AC (fake `claude` dump: args + file contents) + unit |
| A spawned Claude Code agent is wired the same way | same preparer for every start | AC |
| A program that is not Claude Code only gets its Agent Token | preparer `claude` detection | AC (`sh` prints env) + unit |
| Unread messages are shown when a turn begins | `cajex inbox --hook` (UserPromptSubmit) | AC (`RunCLI` with stdin) |
| Unread messages hold back an agent that is about to stop | `cajex inbox --hook` (Stop → block JSON) | AC |
| Nothing is shown when there is no unread message | hook mode prints nothing, exit 0 | AC |
| The bridge answers tool calls for the agent holding the Agent Token | `cajex mcp`, `NewToolServer` | AC (MCP client: list tools + calls) |
| The bridge command without an Agent Token stops at once | `runMcp` token check | AC (`RunCLI mcp` → exit 1) |
| Commands spawn, list, send and report by hand | `runOrchestrator`, `runInbox` | AC |
| A command-line refusal ends unsuccessfully | CLI error mapping | AC (exit 1, stderr message) |

---

## 8. Risks & Open Decisions

- **Claude Code option drift** (`--mcp-config`, `--settings`, hook JSON shape): isolated in `AgentLaunchPreparer` /
  `ClaudeLaunchFilesDomain`; verified only against a fake `claude` in AC. Owner should try one real spawn.
- **Diff stats on huge worktrees:** `git add -A` into a temp index hashes changed files — fine for MVP.
- **Parallel-wave rebase:** `registerFeatures` signature change + `IWorktreeProxy` additions will conflict with F7;
  resolve by keeping both sides.
- **Agent test churn:** agent-runtime AC needs open projects now (planned, ac-agent updates it).
