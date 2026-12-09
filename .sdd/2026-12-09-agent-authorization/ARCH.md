# Agent Authorization — Architecture Design

**Status:** Confirmed (autonomous; owner away)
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
| `agent.AgentUseCase` | Owns `running map[string]*runningAgent` | Add `LiveAgentByProcessIDs(ids []int) (string, bool)`: under the existing lock, an entry of `running` whose `isProgramRunning()` and whose `process.ProcessID()` ∈ ids. |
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
| US-01 The Developer merges a worktree from a Terminal | Terminal shells are not in `AgentUseCase.running` → developer |
| US-01 The Developer keeps every Developer action from their own terminal | developer classification; no feature handler changed |
| US-01 A program the Daemon runs during an agent's spawn cannot register a project | `Classify`: Daemon pid among ancestors, not in a live Terminal (`ILiveTerminalDirectory`) → agent; ProjectService denied |
| US-01 Developer actions work again once the agent has exited | lookup at request time: exited agent no longer in `running` → developer |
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
