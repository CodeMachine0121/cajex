# Multi Agent Program — Architecture Design

**Status:** Confirmed (owner, 2026-12-11)
**Source PRD:** `.sdd/2026-12-11-multi-agent-program/PRD.md`
**Tech context:** Go Daemon · package-by-feature (`internal/<feature>/`) · Connect-RPC over UDS + MCP over stdio ·
GORM/SQLite Code First · Bubble Tea TUI

Research behind every program-specific choice below (flags, files, hook protocols) was done on 2026-12-11 against
the installed builds (Antigravity `agy`, Junie 26.11.4, OpenCode 2.3.2) and the Codex docs/source
(`learn.chatgpt.com/docs`, `openai/codex`); Codex is not installed on the owner's machine. Items marked **spike** are
not verified at runtime and must be proven by `/implement` before the program is called fully supported (§8).

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** any of five Agent Programs (Claude Code, Codex, OpenCode, Junie, Antigravity) can be a Root
  Agent or a Sub-agent with the Agent Tools; a spawner chooses program, model and Permission Level inside what the
  Developer allows; programs that cannot take Turn Reminders join degraded and marked.
- **Guiding principle:** program differences live in exactly two places —
  1. **facts** (which levels a program offers, whether it takes Turn Reminders, whether it asks about folder trust,
     the names it is installed under) in one capability table on `AgentProgramKind` (pure domain data), and
  2. **translation** (flags, environment, owner-only launch files, hooks, folder trust, where the task goes) in one
     `IAgentProgramProxy` implementation per program under `internal/infrastructure/agentprogram/<program>/`.

  Nothing else in the code base names a concrete program. Adding a sixth program or upgrading a degraded one is a new
  row + a new/changed proxy, never an edit to a use case, the proto or the TUI.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `internal/agentprogram/` | **Add** | New feature: kinds + capabilities, Permission Level, per-program settings, catalog (installed + choice validation), use case, delivery (`AgentProgramService.ListAgentPrograms`). |
| `internal/infrastructure/agentprogram/{claudecode,codex,opencode,junie,antigravity}/` | **Add** | One `XxxAgentProgramProxy` each. `internal/infrastructure/claudecode/` (FolderTrustProxy) moves into `agentprogram/claudecode/`. |
| `internal/infrastructure/process/` | **Modify** | Add `ExecutableLocatorProxy` (look up a name on `PATH`, check an explicit place is an executable file). |
| `internal/agent/` | **Modify** | Record `Program`, `PermissionLevel`, `Task`; Developer starts go through the chooser (unsupported refused); DTO exposes program, level, Turn Reminder, unsupported mark. |
| `internal/orchestrator/` | **Modify** | Spawn takes `program` and `permission_level`; `SpawnSettingsDomain`, `ClaudeLaunchFilesDomain`, `IFolderTrustProxy` and the basename check in `AgentLaunchPreparer` are removed; the preparer dispatches to the program's proxy. |
| `internal/daemon/` | **Modify** | `FolderTrustSettingsDomain` text becomes program-neutral (`--folder-trust`). |
| `proto/` (`agent`, `orchestrator`, new `agentprogram`) | **Modify/Add** | New fields and one new service (§4). |
| `cmd/cajex/` | **Modify** | Daemon flags (§4.4), `agent start --permission-level`, `inbox --hook <program>`, `mcp` without a token serves no tools. |
| `tui/` | **Modify** | Start-agent dialog: program picker + level; tile shows `no turn reminder`. |
| `test/acceptance/` | **Modify** | Harness isolates `HOME` and every program's config folder; stand-in programs are given as a program's place (§7). |
| `internal/worktree`, guardrails, `authorization`, token, `shell` | **Not touched** | The spawn checks keep their order after the new choice checks; caller guard and token are unchanged. |
| A per-run permission relay to the Parent Agent, a read-only plan level | **Not touched** | Out of scope in the PRD. |

---

## 3. New Classes / Modules

### 3.1 `internal/agentprogram/`

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `AgentProgramKind` (`claude-code`, `codex`, `opencode`, `junie`, `antigravity`) | Domain enum (`domain.go`) | Names the five programs; `NewAgentProgramKind(nameOrPath)` recognises an id or a usual program name by base name (`claude`, `codex`, `opencode`/`opencode-cli`, `junie`, `agy`); `DisplayName()`; `Capabilities()` returns its fixed row. | — | US-02 unsupported, US-06 |
| `AgentProgramCapabilitiesVo` | VO | `OfferedLevels []PermissionLevel`, `ReceivesTurnReminders bool`, `AsksFolderTrust bool`, `UsualNames []string`, `ModelChoice bool`. The capability table (§3.3) is the single source. | — | US-04 not offered, US-05 degraded, US-08 |
| `PermissionLevel` (`ask_every_time` < `approve_edits` < `auto` < `approve_everything`) | Domain enum | Parse, order (`Exceeds`), display text. | — | US-04 |
| `AgentProgramSettingsDomain` | Domain Model (`settings_domain.go`) | Built once at Daemon start from flags > environment > defaults: default program (Claude Code), highest level (auto), and per program: place, extra options (shellwords), Allowed Models (same validation as today). Refuses unknown program ids, bad levels, bad models. | `shellwords` | US-01, US-03 |
| `AgentProgramCatalogDomain` | Domain Model (`catalog_domain.go`) | Settings + resolved install state. `Choose(ProgramChoiceDto) (ProgramLaunchVo, error)` — **the one deep call** doing, in order: resolve program (named → recognised; empty → default), supported, installed, model in that program's Allowed Models, level (named, else highest offered ≤ min(auto, spawner level)), level ≤ highest allowed and ≤ spawner level (Sub-agents only), level offered. `Programs()` for the picker. | — | US-01..04, US-06 |
| `ProgramChoiceDto` | DTO | `Program` (id, name or exact place), `Model`, `PermissionLevel`, `SpawnerLevel` (empty for a Root Agent), `Root bool`. | — | — |
| `ProgramLaunchVo` | VO | Chosen `Kind`, `Executable` (absolute place), `Options` (the Developer's extra options), `Model`, `PermissionLevel`, `ReceivesTurnReminders`. | — | — |
| `AgentProgramUseCase` | UseCase | Resolves install state once at construction (`IExecutableLocatorProxy`), logs a warning per not-installed program with an explicit place; exposes `Choose` and `List`. Stateless after construction. | `IExecutableLocatorProxy` | US-01 warnings, US-07 |
| `IExecutableLocatorProxy` | Interface (`repository.go`) | `Find(name string) (string, error)`, `Check(place string) error`. | infra `process.ExecutableLocatorProxy` | US-01 |
| `delivery.go` | Handler | `AgentProgramService.ListAgentPrograms` (Developer Action): each program's id, display name, installed, offered levels, Turn Reminder, default flag; plus the highest level. | `AgentProgramUseCase` | US-07 |

### 3.2 Program proxies — `internal/infrastructure/agentprogram/<program>/`

Consumer interface in `internal/orchestrator/repository.go`:

```go
// IAgentProgramProxy turns one agent's launch into what its Agent Program needs.
type IAgentProgramProxy interface {
    // Prepare writes the agent's owner-only launch files under folder and returns the arguments placed before the
    // Developer's options, the arguments after them (the model, the level, the task in the program's own form) and
    // the environment overlay. Folder trust is applied here when asked; a trust failure is only logged.
    Prepare(ctx context.Context, dto ProgramLaunchDto) (ProgramLaunchAdditionsDto, error)
    // Release undoes, once the agent has ended, what Prepare left outside the agent's own files folder (Antigravity:
    // the trusted folder it added); it runs before that folder is removed.
    Release(ctx context.Context, dto ProgramLaunchDto) error
}
```

`ProgramLaunchDto`: `AgentID`, `Token`, `CajexProgram` (absolute path of the running `cajex`), `CajexHome`,
`AgentFilesFolder` (`<home>/agents/<id>/`, removed on Release as today), `WorkingDirectory`, `RepositoryRoot`,
`Environment`, `Model`, `PermissionLevel`, `Task`, `TrustFolders`.

Each proxy owns its program's files and protocols — and nothing else does:

| Proxy | Agent Tools (Bridge) | Turn Reminder | Levels → program | Model | Task | Folder trust |
|---|---|---|---|---|---|---|
| `ClaudeCodeAgentProgramProxy` | `--mcp-config <files>/mcp.json` (today's file) | `--settings <files>/settings.json` hooks `UserPromptSubmit`/`Stop` → `cajex inbox --hook claude-code` | `--permission-mode default / acceptEdits / auto / bypassPermissions` | `--model` | `-- <task>` | today's `.claude.json` edit (moved here unchanged) |
| `CodexAgentProgramProxy` | `-c mcp_servers.cajex-orchestrator.command=…`, `.args=["mcp"]`, `.env_vars=["CAJEX_AGENT_TOKEN","CAJEX_HOME"]` (token never on argv) | `-c hooks.UserPromptSubmit=…`, `-c hooks.Stop=…` → `cajex inbox --hook codex`, plus `--dangerously-bypass-hook-trust` (**spike**) | `-s read-only -a on-request` / `-s workspace-write -a on-request` / `--approve-for-me` / `--dangerously-bypass-approvals-and-sandbox` | `-m` | `-- <task>` | `-c projects."<RepositoryRoot>".trust_level="trusted"` per run, no file write (**spike**); `--no-daemon` if needed for overrides (**spike**) |
| `OpenCodeAgentProgramProxy` | env `OPENCODE_CONFIG=<files>/opencode.json` with `mcp.servers.cajex-orchestrator {type:"local",command:[cajex,"mcp"]}` (environment inherited) | none — **degraded** | rules in the same file: `*`→ask / + `edit`→allow / — / `--auto` | `model` key in the same file | `--standalone --prompt <task>` | none (never asks) |
| `JunieAgentProgramProxy` | `--mcp-location=<files>/mcp` holding `mcp.json` `{mcpServers:{…,env:{token,home}}}` (owner-only) | none — **degraded** (hooks are Early Access) | — / default / — / `--brave` | `--model=` | `--prompt=<task>` | `--trust-project` (**spike**: suppresses the interactive question) |
| `AntigravityAgentProgramProxy` | one-time, idempotent entry `cajex-orchestrator` in `~/.gemini/config/mcp_config.json` → `<cajex> mcp` (token from the agent's environment, **spike**) | one-time entry `cajex` in `~/.gemini/config/hooks.json`: `PreInvocation` + `Stop` → `cajex inbox --hook antigravity` | `--settings {"agentMode":"default"}` / `--mode accept-edits` / `--mode auto` / `--dangerously-skip-permissions` | `--model` | `-i <task>` | add the folder to `trustedWorkspaces` in `~/.gemini/antigravity-cli/settings.json` (needed: untrusted folders load nothing) |

Global-file edits (Claude trust, Antigravity MCP/hooks/trust) follow the existing `claudecode.FolderTrustProxy`
discipline: serialised by a mutex, keep `<file>.cajex-backup` before the first change, edit with
`utilities/orderedjson` (other keys and text untouched), write atomically keeping the mode, leave a missing or
unreadable file alone and return a wrapped error that the preparer only logs — except that an Antigravity MCP entry
that cannot be written fails the launch (the agent could not join its team). Entries are rewritten only when the
Cajex program path changed. Entries left in the Developer's own agy sessions are harmless: without
`CAJEX_AGENT_TOKEN`, `cajex mcp` serves no tools and `cajex inbox --hook` prints nothing.

### 3.3 Capability table (on `AgentProgramKind`)

| Kind | Usual names | Offered levels | Turn Reminder | Asks folder trust | Model choice |
|---|---|---|---|---|---|
| claude-code | `claude` | all four | yes | yes | yes |
| codex | `codex` | all four | yes | yes | yes |
| opencode | `opencode`, `opencode-cli` | ask, approve edits, approve everything | **no** | no | yes |
| junie | `junie` | approve edits, approve everything | **no** | yes | yes |
| antigravity | `agy` | all four | yes | yes | yes |

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `agent.Agent` (entity) | Stores command, arguments (task included) | Add `Program`, `PermissionLevel`, `Task`. No migration: old rows have empty `Program`; `ToDomain` derives the kind from `Command` with `NewAgentProgramKind`, and an unrecognised command is the **unsupported program** history mark. |
| `agent.StartAgentDto` / `AgentDto` | — | Add `Program`, `PermissionLevel`, `Task`, `SpawnerLevel` (orchestrator only). `AgentDto` adds `Program`, `PermissionLevel`, `ReceivesTurnReminders`, `UnsupportedProgram`. `DefaultCommand` removed. |
| `agent.AgentUseCase.Start` | Starts any command | First calls `IAgentProgramChooser.Choose` (consumer interface in `agent/repository.go`, implemented by `AgentProgramUseCase`). Root start: `Program` = the Developer's command (id, name or place), not capped. Sub-agent start: the orchestrator already chose; it passes the chosen `ProgramLaunchVo` through (`StartAgentDto.Launch`), so Choose runs once per spawn. The process starts `Executable` with `Options` and the proxy's additions. |
| `agent.LaunchDto` / `LaunchAdditionsDto` | Command + env | Carries `ProgramLaunchVo`, `Task`; additions gain `TrailingArguments` (after the Developer's options). |
| `orchestrator.AgentLaunchPreparer` | Token + Claude files when basename is `claude` | Issues the token, then `proxies[kind].Prepare(...)`. Holds `map[AgentProgramKind]IAgentProgramProxy` built in `daemon.go`. `Release(ctx, LaunchDto)` (was: agent id) first calls `proxies[kind].Release`, then removes `<home>/agents/<id>/`; when the proxy cannot undo its part, the folder that records it is kept and the error logged. |
| `orchestrator.SpawnPlanDomain` | Validates spawn + model via `SpawnSettingsDomain` | Validates name/role/task/workspace as now; program/model/level are validated by `IAgentProgramChooser.Choose` in `OrchestratorUseCase.SpawnAgent`, with `SpawnerLevel` read from the caller's agent (`IAgentRunner.Get`). Order: Spawn Depth (the guardrails scenario "The depth check comes before the spawn details are checked") → name/role/task/workspace → caller level + program/model/level choice → project open, frozen, worktree, queue. Every check before the worktree and the start creates nothing, so any refusal creates nothing. |
| `orchestrator` `SpawnSettingsDomain`, `ClaudeLaunchFilesDomain`, `IFolderTrustProxy` | Claude-only | **Removed** (behaviour moves into §3). |
| `cmd/cajex/inbox.go` | `--hook` speaks Claude's protocol | `--hook <protocol>`: `claude-code` and `codex` (same shape: plain text on `UserPromptSubmit`, `{"decision":"block","reason"}` on `Stop`), `antigravity` (`PreInvocation` with `invocationNum==0` → `{"injectSteps":[{"systemMessage":{"systemMessage":…}}]}`; `Stop` → `{"decision":"continue","reason":…}`; camelCase). Bare `--hook` stays `claude-code` for launch files written before the upgrade. |
| `cmd/cajex/mcp.go` | Bridge | With no `CAJEX_AGENT_TOKEN`, start and list no tools (a Developer's own Antigravity session shows an empty server, not an error). |
| `cmd/cajex/daemon.go` | Flags + wiring | Replace `--spawn-program`, `--spawn-args`, `--spawn-models`, `--claude-folder-trust` with the flags in §4.4; build `AgentProgramUseCase` and the five proxies; register `agentprogram.Register`. |
| `cmd/cajex/agent.go` | `start … -- <program> [args]` | Add `--permission-level`; the program word may be an id (`codex`), a usual name or a place. |
| `orchestrator` MCP `cajex_spawn_agent` / `cajex_list_agents` | — | Inputs `program`, `permission_level`; outputs and list rows `program`, `permission_level`, `turn_reminder`. |
| `tui` start dialog (`frame_actions.go`) | Text field "Program" = `claude` | Picker of `ListAgentPrograms` (installed normal colour; others dimmed + `not installed`, not confirmable), default preselected or first installed, level selector defaulting to auto; `no agent program is installed` when none. Tile title adds `no turn reminder` when `ReceivesTurnReminders` is false. |

### 4.1 Proto

- `agent.v1.StartAgentRequest`: `+ string permission_level = 8` (empty = auto). `command` empty = Default Agent Program.
- `agent.v1.Agent`: `+ string program = 16`, `+ string permission_level = 17`, `+ bool turn_reminder = 18`,
  `+ bool unsupported_program = 19`.
- `orchestrator.v1.SpawnAgentRequest`: `+ string program = 10`, `+ string permission_level = 11`.
  `SpawnAgentResponse` and `TeamAgent`: `+ program`, `+ permission_level`, `+ turn_reminder`.
- New `agentprogram.v1.AgentProgramService.ListAgentPrograms` (Developer Action; not on the Subtree list).

### 4.2 Refusals (domain errors → Connect / MCP text, exact)

`ErrProgramUnsupported` (invalid_argument): `<name> is not a supported agent program; use one of: Claude Code, Codex,
OpenCode, Junie, Antigravity` — for a Developer start the text is `not a supported agent program; open a Terminal for
that`. `ErrProgramNotInstalled` (failed_precondition): `<Program> is not installed` / `the default agent program
<Program> is not installed`. `ErrModelNotAllowed`: `model <m> is not allowed for <Program>; allowed: …` /
`no model may be chosen for <Program>`. `ErrPermissionLevelTooHigh` (permission_denied): `permission level <l> is
above the highest allowed: <h>` / `… is above your own: <own>`. `ErrPermissionLevelNotOffered` (invalid_argument):
`<Program> does not offer <l>; it offers: …`.

### 4.3 Flows

```
spawn:  MCP/RPC → OrchestratorUseCase.SpawnAgent
          → SpawnDepthLimitDomain.Check (first, as the guardrails require)
          → SpawnPlanDomain (name/role/task/workspace)
          → IAgentRunner.Get(caller) → spawner level
          → IAgentProgramChooser.Choose(program, model, level, spawner level)   ← all program checks, nothing created yet
          → project open / frozen / worktree / queue (unchanged)
          → IAgentRunner.Start(StartAgentDto{Launch: ProgramLaunchVo, Task})
          → AgentLaunchPreparer.Prepare → token → proxies[kind].Prepare → files, args, env
          → process: Executable  [leading] Options [trailing incl. model, level, task]
root:   RPC/TUI → AgentUseCase.Start → Choose(root) → same launch path
```

### 4.4 Daemon flags (option > environment > default)

| Flag | Environment | Default |
|---|---|---|
| `--default-program <id>` | `CAJEX_DEFAULT_PROGRAM` | `claude-code` |
| `--program-path <id>=<place>` (repeatable) | `CAJEX_PROGRAM_PATH_<ID>` (`_CLAUDE_CODE`, `_CODEX`, …) | the usual names on `PATH` |
| `--program-args <id>=<options>` (repeatable) | `CAJEX_PROGRAM_ARGS_<ID>` | none |
| `--program-models <id>=<m1,m2>` (repeatable) | `CAJEX_PROGRAM_MODELS_<ID>` | none (every model refused) |
| `--highest-permission-level <level>` | `CAJEX_HIGHEST_PERMISSION_LEVEL` | `auto` |
| `--folder-trust on\|off` | `CAJEX_FOLDER_TRUST` | `on` |

The old four flags and their variables are removed (breaking; noted in the PR and `docs/progress.md`).

---

## 5. Component Relationships

```mermaid
flowchart TD
    MCP[cajex_spawn_agent] --> OUC[OrchestratorUseCase]
    RPC[AgentService.StartAgent / TUI picker] --> AUC[AgentUseCase]
    TUI[TUI start dialog] --> APD[AgentProgramService.ListAgentPrograms]
    OUC -->|IAgentProgramChooser| APU[AgentProgramUseCase]
    AUC -->|IAgentProgramChooser| APU
    APD --> APU
    APU --> CAT[AgentProgramCatalogDomain]
    CAT --> SET[AgentProgramSettingsDomain]
    CAT --> KIND[AgentProgramKind + capabilities]
    APU -->|IExecutableLocatorProxy| LOC[process.ExecutableLocatorProxy]
    OUC -->|IAgentRunner| AUC
    AUC -->|IAgentLaunchPreparer| PREP[AgentLaunchPreparer]
    PREP -->|IAgentProgramProxy by kind| CC[ClaudeCode…Proxy]
    PREP --> CX[Codex…Proxy]
    PREP --> OC[OpenCode…Proxy]
    PREP --> JU[Junie…Proxy]
    PREP --> AG[Antigravity…Proxy]
    CC & CX & AG -.hooks.-> INBOX[cajex inbox --hook program]
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** upgrade Junie or OpenCode to full Turn Reminders (Junie hooks leave Early
  Access; an OpenCode plugin), or add a sixth program.
- **Where it lands:** the capability row on `AgentProgramKind` + that program's proxy package (+ one
  `cajex inbox --hook <protocol>` encoder if its hook shape is new).
- **How to add it:** add the kind constant and its row; implement `IAgentProgramProxy` in
  `internal/infrastructure/agentprogram/<name>/`; register it in the `daemon.go` proxy map. Nothing in `agent`,
  `orchestrator`, the proto or the TUI changes — the picker and the list read the catalog.
- **Patterns applied & why:** Strategy (one proxy per program) on the axis that changes with every vendor release;
  a capability table so rules (levels, degraded mark) are data, not `switch` statements in use cases.
- **Do not hardcode:** program names/flags outside the proxy package; `claude` anywhere outside `agentprogram`
  (kinds) and `infrastructure/agentprogram/claudecode`.
- **Known debt / deferred:** per-run permission relay; a read-only plan level; install state is read only at Daemon
  start (a program installed later needs a restart — revisit if the Developer finds that annoying).

---

## 7. Testing

Granularity is deliberately coarse (owner's request, 2026-12-11): behaviour is tested once, at the UseCase, through
public methods; domain tests remain only for pure computations; proxies are tested on the files/arguments they
produce.

**New tests**
- `AgentProgramUseCase` / catalog — one table over `Choose` covering every US-01..04, US-06 refusal and default
  (mock `IExecutableLocatorProxy`). Settings precedence — one table.
- Each proxy — one table per proxy: level × model × task → arguments/env/files (golden content), trust on/off, global
  edit idempotency and backup for Antigravity and Claude (temp `HOME`).
- `cajex inbox --hook <protocol>` — one table over protocol × event × unread/none.
- Spawn ceiling — `SpawnAgent` rows: above highest, above own, equal, default below auto, nothing created on refusal.

**Consolidation (from the 2026-12-11 audit; ~250 → ~150 cases in the touched files)**
- Delete (covered by UseCase rows): `TestAgentRole_IsKnown`, `TestSpawnPlanDomain_BaseBranch`,
  `TestSpawnPlanDomain_AgentRequest` (depth rows), `TestSpawnPlanDomain_WorktreeRequest`, `TestSpawnPlanDomain_Model`,
  `TestAgentDomain_ProcessSpecWith` (move its "addition wins" env case into
  `TestAgentUseCase_Start_AppliesLaunchAdditionsWithoutStoringThem`), the name/role/task rows of
  `TestNewSpawnPlanDomain`, `TestNewAgentDomain` rows duplicated by `TestAgentUseCase_Start`.
- Merge: `TestNewTeamMemberDomain` into `TestOrchestratorUseCase_ListAgents`; model allow-list checks into one
  `SpawnAgent` table; keep only "0 means no limit" and "max 1" in `TestSpawnDepthLimitDomain_Check`.
- Drop same-branch duplicate rows inside tables (`TestNewSpawnPlanDomain` ≈6, `ArgumentsFor`, Release path rows down
  to `""`, `..`, `a/b`; TaskIsNeverAnOption down to 2).
- Replace, not adapt: `TestClaudeLaunchFilesDomain`, the basename rows of `launch_test.go`,
  `TestNewSpawnSettingsDomain`, the `--spawn-models` CLI row, TUI "default program is claude" rows, agent domain
  "defaults to Claude Code".
- Acceptance: one name/role/task refusal instead of three; drop followup US02 "blanks around the model" and the
  options sub-table; drop followup US03 trust rows already covered by the proxy table (keep "new folder trusted",
  "Sub-agents covered"); keep one of `SpawnChoosesTheWorkspace` (cmd) / US08 "by hand" (acceptance).
- **Never dropped:** token/authenticate tests, caller guard, `TestHandler_EveryCallNeedsAValidAgentToken`, depth
  limit refusal, frozen and rate-limit tests, Release path-traversal rows, task-as-option rows, folder-trust failure
  and "untouched" rows, every Permission Level ceiling row.

**Acceptance harness**
- Every daemon gets a temp `HOME` (and `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `JUNIE_HOME`) so no test can touch the
  Developer's real `~/.claude*`, `~/.codex`, `~/.gemini`, `~/.junie`, `~/.config/opencode`.
- Stand-in agents: a tiny script given as `--program-path <id>=<script>` that records its argv/env/launch files and
  then sleeps; the old `sleep`/`sh`/`echo`/`cat` agents are replaced by it. One US-05 outline row per program proves
  the Bridge wiring by having the stand-in call `cajex orchestrator …` with the token it received.

---

## 8. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 A program found under its usual name is installed | `AgentProgramUseCase` + `ExecutableLocatorProxy.Find` + capability `UsualNames` |
| US-01 A program the Developer pointed to is installed | `AgentProgramSettingsDomain` (`--program-path`) + `ExecutableLocatorProxy.Check` |
| US-01 A program that is only a personal shell shortcut is not installed | `ExecutableLocatorProxy.Find` (PATH only; shell aliases are invisible) |
| US-01 A place that does not exist leaves the program not installed and is warned about | `AgentProgramUseCase` construction warning |
| US-01 The Developer chooses the Default Agent Program | `AgentProgramSettingsDomain` (`--default-program`) + `Catalog.Choose` |
| US-01 Each Agent Program starts with its own extra options | `AgentProgramSettingsDomain` (`--program-args`) → `ProgramLaunchVo.Options` |
| US-02 The named Agent Program runs | `Catalog.Choose` + `AgentLaunchPreparer` dispatch + `TeamAgent.program` |
| US-02 No Agent Program named runs the default | `Catalog.Choose` |
| US-02 A program that is not installed is refused | `Catalog.Choose` → `ErrProgramNotInstalled`, before any creation in `SpawnAgent` |
| US-02 A program that is not supported is refused | `NewAgentProgramKind` → `ErrProgramUnsupported` |
| US-02 A default that is not installed is refused | `Catalog.Choose` → `ErrProgramNotInstalled` (default text) |
| US-03 An Allowed Model of the chosen program is accepted | `Catalog.Choose` + proxy model argument + `TeamAgent.model` |
| US-03 A model allowed only for another program is refused | `Catalog.Choose` → `ErrModelNotAllowed` |
| US-03 No model named keeps the Developer's options | `ProgramLaunchVo.Options` (no model argument added) |
| US-03 A program without Allowed Models refuses every model | `Catalog.Choose` → `ErrModelNotAllowed` (none text) |
| US-04 The chosen level is applied in the program's own terms | each `XxxAgentProgramProxy` level mapping (§3.2) |
| US-04 The same level applies whichever program runs | proxy tables for Claude Code and Antigravity `approve_edits` |
| US-04 No level named runs at auto | `Catalog.Choose` default |
| US-04 Exactly the Highest Permission Level is allowed | `PermissionLevel.Exceeds` in `Catalog.Choose` |
| US-04 A level above the Highest Permission Level is refused | `Catalog.Choose` → `ErrPermissionLevelTooHigh` |
| US-04 A spawner cannot give more than its own level | `SpawnAgent` reads caller level via `IAgentRunner.Get` + `Catalog.Choose` |
| US-04 With no level named, a spawner below auto passes on its own level | `Catalog.Choose` default rule |
| US-04 A level the program does not offer is refused | capability `OfferedLevels` + `ErrPermissionLevelNotOffered` |
| US-04 With no level named, a program without auto runs at its highest level below auto | `Catalog.Choose` default rule + capability `OfferedLevels` |
| US-05 An agent on any supported program uses the Agent Tools (outline) | each proxy's Bridge wiring + `cajex mcp`; acceptance stand-in per program |
| US-05 A program without Turn Reminders is degraded and marked | capability `ReceivesTurnReminders` → `AgentDto.ReceivesTurnReminders` → `TeamAgent` + TUI tile |
| US-05 A degraded agent sees a message only when it reads its Inbox | no hook written by OpenCode/Junie proxies; Inbox unchanged |
| US-05 A Claude Code agent is not marked degraded | capability row |
| US-06 A plain command shell is refused as an agent | `AgentUseCase.Start` → `Catalog.Choose` → `ErrProgramUnsupported` (Developer text) |
| US-06 A supported program started by its exact place is accepted | `NewAgentProgramKind` by base name + `ExecutableLocatorProxy.Check` |
| US-06 The Developer chooses the Permission Level of a Root Agent | `StartAgentRequest.permission_level` + `Choose(Root)` (not capped) |
| US-06 A Root Agent with no level named runs at auto | `Catalog.Choose` default |
| US-06 An earlier agent on an unsupported program stays as history | `Agent.ToDomain` derivation → `AgentDto.UnsupportedProgram` |
| US-07 The picker shows installed and not-installed programs apart | `ListAgentPrograms` + TUI picker |
| US-07 A not-installed program cannot be confirmed | TUI picker |
| US-07 The first installed program is chosen when the default is not installed | TUI picker preselection from `ListAgentPrograms` order |
| US-07 No installed program means nothing can start | TUI picker empty state |
| US-08 A program that asks about folder trust has its folder trusted first | capability `AsksFolderTrust` + proxy trust (Claude file, Codex `-c`, Junie flag, Antigravity file) |
| US-08 A program that never asks is left alone | OpenCode proxy (no trust step) |
| US-08 Folder Trust off marks nothing | `ProgramLaunchDto.TrustFolders` false |

---

## 9. Risks & Open Decisions

- **Spikes `/implement` must run first** (a failing spike makes that program degraded or BLOCKED, reported in the PR;
  never silently shipped):
  1. Antigravity passes the agent's environment (`CAJEX_AGENT_TOKEN`, `CAJEX_HOME`) to a stdio MCP server from the
     global `mcp_config.json`, and `trustedWorkspaces` on a worktree folder lets `.agents`-free sessions start
     without the trust question.
  2. Codex accepts `-c` for `mcp_servers`, `hooks` and `projects.<root>.trust_level` in the interactive UI (with
     `--dangerously-bypass-hook-trust`, and `--no-daemon` if overrides do not reach a shared server).
  3. Junie `--trust-project` suppresses the interactive trust question; `--mcp-location` loads `mcp.json` from that
     folder.
  4. OpenCode `--prompt` submits the task in the TUI (not only pre-fills it) and `--standalone` keeps env/config per
     process.
- **Trade-offs:** Antigravity needs global entries (owner-approved 2026-12-11) — mitigated by backups, idempotent
  edits and no-op behaviour without a token. Codex "ask every time" is `read-only` + `on-request` (reads never ask);
  "approve edits" also lets sandboxed commands run — documented as the closest mapping. Junie's lowest level is
  approve edits because Junie never asks before in-project edits.
- **Breaking:** the four old daemon flags are removed; `CLAUDE.md`, `.sdd/PLAYBOOK.md`, `README.md`,
  `docs/progress.md`, `docs/tech-stack.md` (new amendment 9; amendment 8 generalised), `.sdd/PROJECT.md` (out-of-scope
  line) and `.sdd/UL-MAP.md` (Agent, Spawn Settings, Allowed Models, Folder Trust, Launch Files, Turn Reminder rows)
  are updated in the same branch.
- **Open (for implementation):** exact wording of the TUI picker rows; whether the Antigravity `Stop` hook needs the
  `continuationActive` guard to avoid loops (follow Claude's `stop_hook_active` precedent).
