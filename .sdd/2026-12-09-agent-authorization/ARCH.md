# Agent Authorization — Architecture Design

**Status:** Confirmed (autonomous; owner away). **Revised 2026-12-10** — Agent Subtree (§8) and Ctrl-C (§9).
**Source PRD:** `.sdd/2026-12-09-agent-authorization/PRD.md`
**Tech context:** Go daemon · Connect-RPC over UDS · package-by-feature (`internal/<feature>/`)

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** every request reaching the daemon socket is classified once — *Developer* or *Agent* — from the
  peer process of the UDS connection and the presence of an Agent Token; Agent callers may reach only an allow-list of
  Connect services (health + orchestrator); and an Agent Token is accepted only while its agent has not exited and only
  for its own agent.
- **Guiding principle:** **one gate in front of the whole mux, deny-by-default for agents.** No feature's `Register`
  or handler changes for the Developer-only rule; a new Developer RPC is protected the day it is added. The allow-list
  is data passed in by the composition root, so widening agent access later is a one-line change there.

**Why process identity (not a Developer secret):** agents run as the Developer's OS user and get `CAJEX_HOME`; any
secret file the Developer CLI/TUI can read, an agent can read too. What an agent cannot fake by copying a file is that
its commands run inside its own process tree. Every agent is started by the PTY proxy with `Setsid` → its pid is also
its session id and process-group id, and every child inherits them; the parent chain leads back to it as well.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `internal/authorization/` | **Add** | New feature: caller classification + the HTTP gate (`CallerGuard`) + `CallerVo` in request context. |
| `internal/infrastructure/process/` | **Add** | `ProcessTreeProxy`: peer pid of a UDS connection and its lineage (pid, pgid, sid, ancestors). Build-tagged darwin / linux. |
| `internal/infrastructure/uds/server.go` | **Modify** | `Serve` takes an optional `connContext func(context.Context, net.Conn) context.Context` and sets `http.Server.ConnContext`. |
| `internal/shell` | **Modify** | `ShellUseCase.HasLiveShellAmongProcessIDs(ids []int) bool` (shells already run through `agent.IRunningProcess`, which gains `ProcessID()`). |
| `internal/agent` | **Modify** | `IRunningProcess.ProcessID() int`; `AgentUseCase.LiveAgentByProcessIDs(ids []int) (string, bool)`. |
| `internal/infrastructure/pty/process_proxy.go` | **Modify** | `runningProcess.ProcessID()` returns `command.Process.Pid`. |
| `internal/orchestrator` | **Modify** | `Authenticate(ctx, raw)` also checks the agent has not exited and that the caller's process agent (if any) is the token's agent. Handler passes `ctx`. |
| `cmd/cajex/daemon.go` | **Modify** | Build the `CallerGuard`, wrap the mux, pass `guard.ConnContext` to `uds.Serve`; `registerFeatures` returns a struct (handler/conn-context/jobs/stop hooks) instead of a growing tuple. |
| `orchestrator.TokenLifetime` (7 days) | **Not touched** | Stays as the outer ceiling; lifecycle check is the real revocation. |
| Every other feature's `delivery.go` / `Register` | **Not touched** | The gate sits in front of the mux. |
| CLI / TUI / MCP bridge / hooks | **Not touched** | They already send the token only on orchestrator calls (bridge, `cajex inbox`); Developer commands send none. |
| Agent Token format, Agent Token Secret | **Not touched** | Out of scope. |

---

## 3. New Classes / Modules

Package `internal/authorization` (files by role):

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `CallerKind` (`developer` / `agent`) + `CallerVo{Kind, AgentID string}` (`dto.go`) | VO | What the gate decided about one request. `AgentID` is the agent whose process tree the call came from; empty when the call is an agent call only because it carries a token or because the origin is unknown. | — | all |
| `ProcessLineageVo{ProcessID, ProcessGroupID, SessionID int; AncestorIDs []int; Known bool}` (`dto.go`) | VO | Normalised answer of the OS about the peer process. `Known=false` when the peer could not be read. `CandidateIDs()` returns pid, pgid, sid and ancestors (deduped, >1). | — | US-01, US-04 |
| `CallerPolicyDomain` (`domain.go`) | Domain Model | Pure decisions: `Classify(lineage, processAgentID string, found bool, hasToken bool) CallerVo` and `Allows(caller CallerVo, procedure string) bool`. Built with `NewCallerPolicyDomain(agentServices []string)`; a procedure `/<service>/<method>` is allowed for an agent iff `<service>` is in the list. Rules, in order: unknown lineage → agent (fail closed); lineage in a live agent's tree → agent with that id; the Daemon's own pid is among the lineage's candidate ids (pid, pgid, sid, ancestors; the peer being the Daemon itself excepted) and the lineage is not in a live Terminal's tree → agent with empty id (Daemon helper, e.g. a git hook run by `git worktree add`); token header present → agent with empty id; else developer. The Daemon pid is given to `NewCallerPolicyDomain(agentServices, daemonProcessID)` by the composition root (`os.Getpid()`); `Classify` receives the Terminal lookup result as another boolean. | — | US-01, US-04 #3 |
| `ILiveTerminalDirectory` (`repository.go`) | Interface | `HasLiveShellAmongProcessIDs(ids []int) bool` — whether one of `ids` is the program pid of a Terminal whose shell is still running. | `shell.ShellUseCase` | US-01 Terminal, US-01 Daemon helper |
| `IProcessTreeProxy` (`repository.go`) | Interface | `Lineage(conn net.Conn) ProcessLineageVo` — never errors; unreadable → `Known=false`. | impl in infrastructure | US-01 |
| `ILiveAgentDirectory` (`repository.go`) | Interface | `LiveAgentByProcessIDs(ids []int) (agentID string, found bool)` — the agent whose program pid is one of `ids` and whose program is still running (running or frozen; queued/exited have none). | `agent.AgentUseCase` | US-01, US-04 |
| `CallerGuard` (`delivery.go`) | Delivery (HTTP middleware) | `ConnContext(ctx, conn)`: stores the connection's lineage once per connection. `Wrap(next http.Handler) http.Handler`: per request, looks up the live agent from the lineage's candidate ids (at request time, so an agent that exited no longer counts), classifies, rejects disallowed procedures with Connect `permission_denied` "this action is for the Developer only" (written with `connect.NewErrorWriter()`, so unary and streaming RPCs both get a proper Connect error), otherwise stores `CallerVo` in the request context and calls `next`. | `IProcessTreeProxy`, `ILiveAgentDirectory`, `CallerPolicyDomain` | US-01 all, US-04 #3 |
| `CallerFromContext(ctx) CallerVo` (`delivery.go`) | Function | Read side for features (orchestrator). Absent value → `CallerVo{Kind: agent}` (fail closed). | — | US-04 #1 |
| `ErrDeveloperOnly` (`domain.go`) | Sentinel | `domainerror.PermissionDenied`, "this action is for the Developer only". | — | US-01 |

Package `internal/infrastructure/process`:

| Name | Kind | Responsibility | Satisfies |
| :--- | :--- | :--- | :--- |
| `ProcessTreeProxy` (`process_tree_proxy.go` + `_darwin.go` / `_linux.go`) | Proxy | Implements `IProcessTreeProxy`. Peer pid: darwin `unix.GetsockoptInt(fd, unix.SOL_LOCAL, unix.LOCAL_PEERPID)`, linux `unix.GetsockoptUcred(fd, SOL_SOCKET, SO_PEERCRED).Pid` via `(*net.UnixConn).SyscallConn().Control`. pgid `unix.Getpgid`, sid `unix.Getsid`. Ancestors: darwin `unix.SysctlKinfoProc("kern.proc.pid", pid).Eproc.Ppid`, linux `/proc/<pid>/stat` field 4; walk until pid ≤ 1, a repeat, or 64 steps. Any failure on the peer pid → `Known=false`; failure mid-walk keeps what was gathered. | US-01 |

`golang.org/x/sys` moves from indirect to a direct requirement.

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `uds.Serve(ctx, listener, handler)` | Serves HTTP/1 + h2c | Add parameter `connContext func(context.Context, net.Conn) context.Context` (nil = none) → `http.Server.ConnContext`. Update its tests' call sites. |
| `agent.IRunningProcess` | Read/Write/Resize/Signal/Wait/Close | Add `ProcessID() int`. Update `repository_mock.go` mock. |
| `agent.AgentUseCase` | Its `liveAgents` owns `running map[string]*runningAgent` | Add `LiveAgentByProcessIDs(ids []int) (string, bool)`: under the existing lock, an entry of `running` whose `isProgramRunning()` and whose `process.ProcessID()` ∈ ids. |
| `orchestrator.OrchestratorUseCase.Authenticate` | `key.Verify(raw, now)` | New signature `Authenticate(ctx context.Context, raw string, caller authorization.CallerVo) (AgentTokenClaimsVo, error)`: (1) `Verify`; (2) `caller.AgentID != "" && caller.AgentID != claims.AgentID` → `ErrAgentTokenInvalid`; (3) `agents.Get(ctx, claims.AgentID)` not found or `Status == exited` → `ErrAgentTokenInvalid` (any other Get error is returned as is → internal). Same single error for every failure. |
| `orchestrator.Handler.authenticate` | Reads bearer header | Takes `ctx` too; passes `authorization.CallerFromContext(ctx)`. All five RPCs call it with their ctx. MCP delivery is a client of the daemon (bridge) and is unchanged. |
| `cmd/cajex/daemon.go` | Wires features, serves mux | `registerFeatures` returns `servedFeatures{Handler http.Handler; ConnContext func(...); Jobs; StopHooks}`. It builds `authorization.NewCallerGuard(process.NewProcessTreeProxy(), agentUseCase, authorization.NewCallerPolicyDomain([]string{healthv1connect.HealthServiceName, orchestratorv1connect.OrchestratorServiceName}))` and returns `guard.Wrap(mux)` + `guard.ConnContext`. |

Request flow:

```
UDS accept ─► guard.ConnContext: lineage = processTree.Lineage(conn)   (once per connection)
request    ─► guard.Wrap: agentID,found = directory.LiveAgentByProcessIDs(lineage.CandidateIDs())
              caller = policy.Classify(lineage, agentID, found, hasBearerHeader)
              !policy.Allows(caller, r.URL.Path) ─► permission_denied "this action is for the Developer only"
              else ctx += caller ─► mux ─► feature handler
orchestrator handler ─► useCase.Authenticate(ctx, token, CallerFromContext(ctx))
              verify sig+expiry ─► same agent as process tree? ─► agent not exited? ─► claims
```

Decision table (`Classify` + `Allows`):

| Lineage known | In live agent X's tree | Bearer header | Caller | Health / Orchestrator | Any other service |
| :--- | :--- | :--- | :--- | :--- | :--- |
| no | — | any | agent, id "" | allowed (token still required by orchestrator) | **denied** |
| yes | yes | any | agent, id X | allowed; token must be X's | **denied** |
| yes | no (Daemon pid among candidate ids, not in a live Terminal's tree) | any | agent, id "" | allowed; token's agent must be live (and process agent id is empty) | **denied** |
| yes | no | yes | agent, id "" | allowed; token's agent must be live | **denied** |
| yes | no | no | developer | allowed (orchestrator then refuses: no token) | allowed |

---

## 5. Component Relationships

```mermaid
flowchart TD
    Conn[UDS connection] --> Guard[authorization.CallerGuard]
    Guard --> Tree[IProcessTreeProxy<br/>infrastructure/process]
    Guard --> Dir[ILiveAgentDirectory<br/>agent.AgentUseCase]
    Guard --> Policy[CallerPolicyDomain]
    Guard --> Mux[http.ServeMux: all features]
    Mux --> Orch[orchestrator.Handler]
    Orch --> Auth[OrchestratorUseCase.Authenticate]
    Auth --> Key[AgentTokenKeyDomain.Verify]
    Auth --> Runner[IAgentRunner.Get]
```

Dependency direction: `orchestrator → authorization` (reads `CallerVo`), `authorization` imports nothing of other
features; `infrastructure/process → authorization` (implements its interface); `agent` does not know `authorization`
(it just has a method that satisfies `ILiveAgentDirectory`). Composition only in `cmd/cajex/daemon.go`.

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** let agents use one more read-only Developer call (e.g. Changes of their own
  Worktree), or scope a Developer service per project for agents.
- **Where it lands:** the allow-list passed to `NewCallerPolicyDomain` (service-level) in `daemon.go`. Finer
  per-procedure or per-project rules go into `CallerPolicyDomain.Allows`, and the handler of that service reads
  `CallerFromContext(ctx).AgentID` to scope the answer.
- **How to add it:** add the service name to the list (add-only); for per-project scoping, read `CallerVo` in that
  feature's delivery — never re-derive the caller.
- **Do not hardcode:** service names inside `internal/authorization` (they come from the composition root); the token
  lifetime stays a constant in orchestrator.
- **Daemon helpers (review round 1, I-1):** every program the Daemon runs (git and whatever git runs: hooks,
  `core.fsmonitor`, filter drivers…) executes repository content the agents control, so a request from a Daemon
  descendant that is not a Terminal is never the Developer. Fixed at the root in `Classify` rather than per git option;
  the Daemon's git keeps honouring the repository's hooks (LFS etc. keep working for the Developer's own merges).
  Round 2 (I-2): a hook's background job re-parented to launchd lost the Daemon from its ancestors, so `runDaemon`
  makes the Daemon lead its own process group at start (`setpgid(0,0)`; refuses to start if it cannot) and the Daemon
  pid is matched against every candidate id — the group survives re-parenting.
- **Known debt / deferred:** a deliberately hostile program can leave the agent's tree (new session + double fork →
  re-parented to launchd/init) and call with no token; it is then classified as Developer. Closing that needs OS-level
  separation (separate user / sandbox) — out of scope (PRD §7). Lineage is read once per connection; an HTTP/2
  connection never changes its peer process, so that is exact.

### Testing notes

- Unit (`internal/authorization`): `CallerPolicyDomain` table tests (decision table above, allow-list match on
  `/<service>/<method>`, malformed paths denied for agents); `CallerGuard` with mocked `IProcessTreeProxy` and
  `ILiveAgentDirectory` using `httptest` (denied → Connect error `permission_denied` with the message; allowed → next
  sees `CallerFromContext`). `CallerFromContext` with empty context → agent.
- Unit (`internal/orchestrator`): `Authenticate` cases — valid; foreign process agent; agent exited; agent not found;
  expired. Unit (`internal/agent`): `LiveAgentByProcessIDs` matches only running programs.
- Unit (`internal/infrastructure/process`): `Lineage` of a real `net.Pipe`-less UDS pair in the test process returns
  `Known=true` and the test's own pid (+ a child `sh` connecting gives the parent among ancestors).
- **Acceptance** (`test/acceptance/`, ac-agent): drive "a command run by agent A" by starting a root agent whose
  program is `sh -c '<cajex binary> <command> ...; echo $? > out/code; ... ; sleep 300'` with `CAJEX_HOME` pointed at
  the daemon (the harness already starts agents with `sh -c` scripts and records files — see
  `TestOrchestrator_US01_AgentToken`). Refusal text and exit code are read from files the script writes. "Developer's
  terminal" = the test process itself (Connect clients / `RunCLI`). Terminals: open a Terminal via ShellService and
  send `<cajex> worktree merge ...` input, then check the merge happened. Daemon restart: `WithFileDatabase` + `Stop` +
  `StartDaemon` again. Seven-day token: not reachable black-box without a clock — covered by the existing unit test of
  `Verify`; the AC may assert it via a hand-forged expired token signed with the secret read from
  `<home>/agent-token.key` (test-only).
- Entry points (public): Connect services `AgentService`, `WorktreeService`, `ProjectService`, `HealthService`,
  `OrchestratorService`, `ShellService`; CLI sub-commands `cajex agent start|list|stop`, `cajex worktree merge`,
  `cajex freeze|thaw`, `cajex project add|list`, `cajex inbox`. Refusal: Connect code `permission_denied`, message
  contains "for the Developer only"; token refusal: `unauthenticated`, "agent token is missing or invalid".

---

## 7. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 The Developer starts an agent from their own terminal | `CallerPolicyDomain.Classify` → developer; `CallerGuard` passes through |
| US-01 An agent's command cannot start an agent | `ProcessTreeProxy.Lineage` + `AgentUseCase.LiveAgentByProcessIDs` → agent; `Allows` false → `ErrDeveloperOnly` |
| US-01 An agent's command cannot merge and remove another agent's worktree | same gate (WorktreeService not allow-listed) |
| US-01 An agent's command cannot freeze a project | same gate (AgentService.FreezeProjects) |
| US-01 An agent's command cannot read another project's agents | same gate (reads denied too) |
| US-01 A program started by an agent cannot register a project | lineage ancestors / pgid / sid include the agent pid → agent; ProjectService denied |
| US-01 An agent's command may ask whether the Daemon is alive | allow-list contains HealthService |
| US-01 The Developer merges a worktree from a Terminal | Terminal shells are not in `liveAgents.running` → developer |
| US-01 The Developer keeps every Developer action from their own terminal | developer classification; no feature handler changed |
| US-01 A program the Daemon runs during an agent's spawn cannot register a project | `Classify`: Daemon pid among ancestors, not in a live Terminal (`ILiveTerminalDirectory`) → agent; ProjectService denied |
| US-01 Developer actions work again once the agent has exited | lookup at request time: exited agent no longer in `liveAgents.running` → developer |
| US-02 A running agent spawns a Sub-agent with its own token | gate allows OrchestratorService; `Authenticate` same-agent + live checks pass |
| US-02 A running agent reads its inbox with its own token | as above |
| US-02 The Developer cannot use an agent tool without a token | unchanged `Verify` failure → `ErrAgentTokenInvalid` |
| US-03 A running agent's token works | `Authenticate` live check (running) |
| US-03 A frozen agent's token still works | `Authenticate` live check (frozen ≠ exited) |
| US-03 A stopped agent's token is refused | `Authenticate` → status exited → `ErrAgentTokenInvalid` |
| US-03 The token of an agent that exited by itself is refused | as above; inbox not taken because Authenticate fails first |
| US-03 A token is refused after the Daemon restarted | `RecoverInterrupted` marks it exited → `Authenticate` refuses |
| US-03 A token older than seven days is refused | existing `AgentTokenKeyDomain.Verify` expiry |
| US-04 A Sub-agent using its parent's token is refused | `CallerVo.AgentID` (H) ≠ claims.AgentID (P) → `ErrAgentTokenInvalid` |
| US-04 A token used from outside every agent's work acts as its agent | `Classify` → agent id ""; `Authenticate` accepts live token |
| US-04 A token does not unlock Developer actions | `Classify`: bearer header → agent; `Allows` false → `ErrDeveloperOnly` |

---

## 8. Revision 2026-12-10 — agents manage their own Agent Subtree (PRD US-05)

### 8.1 Principle

The gate stays **deny-by-default**. Agents now reach three kinds of procedures:

| Kind | Who decides | Example |
| :--- | :--- | :--- |
| **Agent services** (whole service) | `CallerGuard`, from the service name | Health, Orchestrator (not the Message service: the notes view stays Developer-only) |
| **Subtree procedures** (listed one by one) | `CallerGuard` lets an agent call **that belongs to a known agent** through; the feature handler then checks the **target** against the caller's Agent Subtree before doing anything | `AgentService/StopAgent`, `WorktreeService/MergeWorktree`, `ChangeService/ListChanges` |
| Everything else | `CallerGuard` refuses agents | `AgentService/StartAgent`, `FreezeProjects`, `ProjectService/*`, `ShellService/*`, `WorktreeService/CreateWorktree`, `ListWorktrees` |

Both lists are data passed by the composition root (generated `…Procedure` constants), so a new RPC is Developer-only
until it is added deliberately. The target is known only after the request is decoded, which is why the check is a
call in the handler and not in the HTTP gate (the gate never decodes bodies). The handler reads the target from the
decoded request and calls one line (`authorization.RequireAgentInReach` / `RequireWorktreeInReach` /
`AgentReachFromContext`); a Developer's call returns at once without any lookup.

### 8.2 New / changed components (`internal/authorization`)

| Name | Kind | Responsibility |
| :--- | :--- | :--- |
| `CallerSource` + `CallerVo.Source` (`dto.go`) | VO field | Why the caller is what it is: `unknown`, `agentWork` (in a live agent's process tree), `daemonHelper`, `token` (outside every agent's work, carries a token), `developer`. Only `agentWork` and `token` may own an Agent Subtree. |
| `AgentNodeVo{AgentID, ParentAgentID, ProjectID}` (`dto.go`) | VO | One agent of a project as the tree reader gives it. |
| `CutWorktreeVo{AgentID, CheckoutPath}` (`dto.go`) | VO | The agent a Worktree was cut for and its folder. |
| `ReachDomain` (`domain.go`) | Domain Model | What a caller may act on. `NewReachDomain(rootAgentID, projectAgents)` walks the Parent Agent links down from the root (breadth first, visited set — a malformed cycle cannot loop, an unknown root reaches nothing); the Developer's reach (`everything`) is built only inside the package. `IncludesAgent(id)`, `IncludesProject(id)`, `IncludesWorktree(cut CutWorktreeVo, liveWorkerIDs []string)` = cut for a member **and** every live agent working in it is a member. |
| `CallerPolicyDomain` (`domain.go`) | Domain Model (changed) | `NewCallerPolicyDomain(agentServices, subtreeProcedures, daemonProcessID)`. `Classify` also sets `Source`. `Decide(caller, procedure) AccessVerdict` → `allowed` / `denied` / `subtree` (Developer: allowed; agent: agent service → allowed; subtree procedure and `Source ∈ {agentWork, token}` → subtree; else denied). `Allows` is removed (replaced by `Decide`). |
| `ErrOutsideReach` (`domain.go`) | Sentinel | `PermissionDenied`, "this action is for the Developer only, or for an agent on itself and the agents it started". One text for unknown, sibling, parent, other project, not cut, shared with an outsider. |
| `IAgentTreeReader` (`repository.go`) | Interface | `ProjectAgentsOf(ctx, agentID) ([]AgentNodeVo, error)` — every agent (any status) of the agent's project; `LiveAgentIDsWorkingIn(ctx, folder) ([]string, error)` — agents of any project, not exited, whose working folder is the folder or inside it. **Implemented by `agent.AgentUseCase`.** |
| `IWorktreeCutReader` (`repository.go`) | Interface | `WorktreeCutFor(ctx, worktreeID) (CutWorktreeVo, bool, error)` — the agent a spawn cut the Worktree for. **Implemented by `orchestrator.OrchestratorUseCase`** (owner of the agent ↔ worktree links). |
| `IMergeTargetReader` (`repository.go`) | Interface | `MergeTargetOf(ctx, worktreeID) (targetWorktreeID, found, error)` — the Worktree whose branch is the base branch a merge of the Worktree writes into (the live base, re-pointed as `Merge` would). **Implemented by `worktree.WorktreeUseCase`** (review round 4, I-3). |
| `IAgentTokenReader` (`repository.go`) | Interface | `FindAgentByToken(ctx, raw, caller) (string, error)` — the agent a token acts for, under exactly the rules of `Authenticate` (valid, live, same agent as the process tree). **Implemented by `orchestrator.OrchestratorUseCase`.** |
| `ReachUseCase` (`usecase.go`) | Use case | `Reach(ctx, caller)`, `RequireAgent(ctx, caller, agentID)`, `RequireWorktree(ctx, caller, worktreeID)`. A caller with no agent gets `ErrDeveloperOnly`; a reader error is returned as is (internal), never turned into an allow. |
| `CallerGuard` (`delivery.go`) | Middleware (changed) | On `subtree`: if the request carries `Authorization`, resolve it with `IAgentTokenReader` (failure → `unauthenticated` "agent token is missing or invalid"; the agent it names becomes `CallerVo.AgentID`); a caller still without an agent is refused "for the Developer only". Then stores the caller **and** the `ReachUseCase` in the context. |
| `RequireAgentInReach(ctx, id)`, `RequireWorktreeInReach(ctx, id)`, `AgentReachFromContext(ctx) (ReachDomain, error)`, `ContextWithCaller(ctx, caller)` (`delivery.go`) | Context functions | Read side for features. Developer → nil / everything. Agent without a `ReachUseCase` in the context (handler reached without the gate) → `ErrDeveloperOnly` (fail closed). `ContextWithCaller` is what the guard uses and what handler unit tests use to act as the Developer. |

### 8.3 Changes in other features

| Component | Change |
| :--- | :--- |
| `orchestrator.AgentWorktree` | New column `cut` (`CreatedForAgent bool`) (GORM `AutoMigrate`): `SpawnAgent` records `cut` (true only for a worktree this spawn made). Rows from before read `false` → agents cannot reach them (fail closed). |
| `orchestrator.IAgentWorktreeRepository` + `sqlite.AgentWorktreeRepository` | `FindCutByWorktreeID(ctx, worktreeID) (*AgentWorktree, error)` (`ErrAgentWorktreeNotFound` when none). |
| `orchestrator.OrchestratorUseCase` | `WorktreeCutFor`, `FindAgentByToken` (both thin, reuse `Authenticate` / the link). `orchestrator.Register` returns the use case. |
| `orchestrator.TeamAgent` (proto) / `TeamAgentDto` / MCP `cajex_spawn_agent`, `cajex_list_agents` / `cajex orchestrator spawn\|list` | New `worktree_id` (field 12; extra last column `WORKTREE` / fourth spawn field in the CLI): the only way an agent learns the identifier of a Sub-agent's worktree, since `ListWorktrees` stays Developer-only. Empty for the project folder. |
| `agent.AgentUseCase` | `ProjectAgentsOf`, `LiveAgentIDsWorkingIn` (reuses `AgentDomain.WorksIn`, the same rule as the "in use" guard). New repository need: none (`FindByID`, `List`, `ListActive`). |
| `agent.Handler` | `GetAgent`, `StopAgent`, `SendInput`, `ResizeAgent`, `StreamOutput` → `RequireAgentInReach(agent_id)` first. `ListAgents` → `AgentReachFromContext`: a project outside the reach → `ErrOutsideReach`; the answer keeps only agents and frozen projects in reach. |
| `worktree.Handler` | `MergeWorktree` → `RequireMergeInReach(worktree_id)`; `RemoveWorktree`, `DiffWorktree` → `RequireWorktreeInReach(worktree_id)` first. `WorktreeUseCase.MergeTargetOf` implements `IMergeTargetReader`. The existing "in use" guard of `Remove` / `Merge --remove` runs unchanged under the worktree lock. |
| `change.Handler` | `ListChanges`, `GetFileChange`, `GetUnchangedLines`, `MarkViewed`, `UnmarkViewed` → `RequireWorktreeInReach(worktree_id)` first (the use case still checks the Worktree belongs to the named project). |
| `test/acceptance/harness.go` | `StartDaemon` starts the Daemon as a group leader; `WithoutOwnProcessGroup()` (§9). |
| `cmd/cajex/daemon.go` | Builds `ReachUseCase(agentUseCase, orchestratorUseCase)`, the guard with `orchestratorUseCase` as token reader, and the subtree procedure list from the generated constants. |

Dependency direction: `agent`, `worktree`, `change`, `orchestrator` → `authorization`; `authorization` imports no
feature. Composition only in `daemon.go`.

### 8.4 Procedure → target

| Procedure | Target read from the request | Check |
| :--- | :--- | :--- |
| `AgentService/GetAgent`, `StopAgent`, `SendInput`, `ResizeAgent`, `StreamOutput` | `agent_id` | agent ∈ subtree |
| `AgentService/ListAgents` | `project_id` (empty = all) | project = caller's project or empty; result filtered to the subtree |
| `WorktreeService/MergeWorktree` | `worktree_id` | cut for a member, no live outsider works in it; **and** the Worktree owning its base branch (if any) passes the same check (`RequireMergeInReach`, I-3) |
| `WorktreeService/RemoveWorktree`, `DiffWorktree` | `worktree_id` | cut for a member, no live outsider works in it |
| `ChangeService/ListChanges`, `GetFileChange`, `GetUnchangedLines`, `MarkViewed`, `UnmarkViewed` | `worktree_id` | same |

### 8.5 Security notes (edge cases decided)

- **Forged parent chains:** the Parent Agent link is set only by `SpawnAgent` from a verified token; `StartAgent` (the
  only other way to create an agent) is not reachable by agents and takes no parent. Editing the record store directly
  is the same-user limit (PRD §7).
- **Borrowed tokens:** on a subtree procedure a token is resolved with the `Authenticate` rules, so a token that is not
  the process tree's agent is refused; the subtree is always that of the identified agent.
- **Daemon helpers / unknown origin:** `Source` is `daemonHelper` / `unknown` → `Decide` says `denied` for subtree
  procedures even with a token.
- **Races at agent exit:** the caller is identified per request (lineage → live program); an agent whose program ended
  is no longer `agentWork`. A request accepted just before the exit completes, as any request does.
- **Writing outside through a merge (review round 4, I-3):** a spawn may cut a Sub-agent's worktree from any existing
  branch, including a sibling's; merging it would then move the sibling's branch and checkout. The merge check also
  requires the Worktree owning the base branch to be in reach. A branch owned by no Worktree (the project folder's)
  stays allowed — that is the Root Agent's normal "merge my team's work into main".
- **Letter case (review round 5, I-4):** on a file system that ignores case, git resolves `refs/heads/CAJEX/H2` to the
  loose ref `cajex/h2`, so a spawn could record a base no Worktree "owns" by exact name and the merge check would allow
  writing into the sibling's branch. `WorktreeProxy.BranchExists` now lists `refs/heads/` and compares names exactly
  (such a spawn is refused: the base does not exist), and `MergeTargetOf` matches owners regardless of case (defence in
  depth).
- **Check then act:** membership of agents cannot change (parents are immutable, ids are never reused). A Worktree's
  outsiders can change between the check and the action only by a spawn sharing it; the one step where that matters —
  removing the folder — is re-checked by the "in use" guard under the worktree lock. A merge without removal racing
  with such a spawn merges only committed work of a member's branch; accepted. The base branch a merge writes into
  can change between the check and the merge (a concurrent removal re-points it — review round 5, N-6): the check
  returns the base branch it approved, `MergeWorktreeDto.ApprovedBaseBranch` carries it, and `Merge` refuses with
  `ErrMergeBaseChanged` when, under the repository lock (record read again there — P-2), the live base differs.

### 8.6 Testing notes

- Unit: `ReachDomain` table tests (root, child, grandchild, sibling, parent, other project, cycle, unknown root,
  worktree cut for member / outsider / live outsider worker / not cut); `CallerPolicyDomain.Classify` sources and
  `Decide`; `ReachUseCase` with mocked readers (errors propagate, no agent → developer-only); `CallerGuard` subtree
  path (token resolved, token refused, helper refused, context carries reach); handler tests act as the Developer via
  `ContextWithCaller`, plus agent-in-reach / out-of-reach cases per handler; `AgentUseCase.ProjectAgentsOf` /
  `LiveAgentIDsWorkingIn`; `OrchestratorUseCase.WorktreeCutFor` / `FindAgentByToken`; `SpawnAgent` records `CreatedForAgent`.
- Acceptance (`test/acceptance/authorization_test.go`, US-05): commands run by fake agents through the real CLI
  (`cajex agent stop|list`, `cajex worktree merge|remove|changes`) against the real Daemon; the token case uses a
  Connect client from the test process with `Authorization: Bearer`.

## 9. Revision 2026-12-10 — the Daemon stops on Ctrl-C (PRD US-06, review N-3)

- **Cause:** `runDaemon` called `setpgid(0,0)` so every helper keeps the Daemon's pid as its process group (I-2). A
  terminal sends Ctrl-C to its *foreground* group; when `cajex daemon` was a script's foreground command, that group
  is the script's, which the Daemon had just left.
- **Fix (`cmd/cajex/daemon.go`, `daemon_supervisor.go`):** if `cajex daemon` already leads its process group
  (interactive shell job, launchd, systemd, the acceptance harness) nothing changes. Otherwise it becomes a
  **supervisor**: it re-starts the same program with the same arguments as the leader of a new process group
  (`SysProcAttr.Setpgid`), stays in the original group, and passes `SIGINT`, `SIGTERM` and `SIGHUP` on to the Daemon
  (`SIGHUP` as `SIGTERM`, so a closed terminal stops it cleanly), then exits with the Daemon's code. The Daemon is told
  it is supervised by an inherited pipe (`ExtraFiles`, fd 3) plus `CAJEX_DAEMON_SUPERVISED=1` (removed from its
  environment at once, so agents never inherit it); when the pipe reads end-of-file — the supervisor died, even by
  `SIGKILL` — the Daemon stops cleanly. A supervised Daemon that still does not lead its group refuses to start (no
  re-start loop). The security property is unchanged: the Daemon (the child) leads its group and its pid is the one
  `CallerPolicyDomain` matches.
- **Acceptance harness:** `StartDaemon` starts the Daemon as a group leader (as a shell job would), so crash tests
  (`Kill`) still kill the Daemon itself; `WithoutOwnProcessGroup()` starts it like a script's command to exercise the
  supervisor.

