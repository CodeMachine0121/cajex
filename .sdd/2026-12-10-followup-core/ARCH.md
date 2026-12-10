# Follow-up core — Architecture Design

**Status:** Confirmed (main-agent, autonomous run)
**Source PRD:** `.sdd/2026-12-10-followup-core/PRD.md`
**Tech context:** Go Daemon, package-by-feature (`internal/<feature>/`), Connect-RPC over UDS, MCP Bridge, GORM +
SQLite (Code First). Rules: `.claude/rules/` (architecture, naming, persistence, testing).

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** (A) `internal/shell` remembers open Terminals in the record store and reopens them when their
  Project is next opened; (B) the spawn request carries an optional `model`, validated against the Developer's Allowed
  Models inside `SpawnSettingsDomain`, which also rewrites the spawn arguments; (C) the launch preparer asks a new
  folder-trust Proxy to mark the agent's starting folder trusted in Claude Code's user config before Claude Code starts.
- **Guiding principle:** each rule lives in exactly one deep place. Which Terminals come back is decided only inside
  `ShellUseCase` (the record is written and forgotten at the same points where the live shell changes); which
  arguments a Sub-agent gets is decided only inside `SpawnSettingsDomain`; everything about Claude Code's config file
  format lives only inside one infrastructure Proxy behind a capability interface.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `internal/shell` | **Modify** | Entity `Shell` + `IShellRepository`; remember / forget / restore; implements two new project listeners |
| `internal/project` | **Modify** | `IProjectOpenListener`, `IProjectUnregisterListener`, `AddOpenListener`, `AddUnregisterListener`; told after the lock is released |
| `internal/infrastructure/sqlite` | **Add** `shell_repository.go` | GORM `AutoMigrate(&shell.Shell{})`, no SQL |
| `internal/orchestrator` (spawn) | **Modify** | `SpawnSettingsDomain` gains Allowed Models and the model rewrite; `SpawnPlanDomain` validates the model at construction; MCP tool + Connect handler carry `model`; team list shows it |
| `internal/agent` | **Modify** | `StartAgentDto.Model`, `Agent.Model` column (AutoMigrate), `AgentDto.Model`; `LaunchDto.WorkingDirectory` |
| `proto/cajex/orchestrator/v1` + `gen/` | **Modify** | `SpawnAgentRequest.model = 7`, `TeamAgent.model = 13` (additive, `buf generate`) |
| `internal/orchestrator/launch.go` | **Modify** | `AgentLaunchPreparer` calls `IFolderTrustProxy.Trust` for Claude Code when folder trust is on |
| `internal/infrastructure/claudecode` | **Add** | `FolderTrustProxy`: the only code that knows Claude Code's config file |
| `internal/daemon` | **Modify** | `FolderTrustSettingsDomain` (on/off parsing, default on) |
| `cmd/cajex/daemon.go` | **Modify** | flags `--spawn-models` / `CAJEX_SPAWN_MODELS`, `--claude-folder-trust on\|off` / `CAJEX_CLAUDE_FOLDER_TRUST`; wiring of listeners, repository, proxy |
| `cmd/cajex/orchestrator.go` | **Modify** | `spawn --model <name>`; `list` prints the model as a last column (`-` when none) |
| `tui/` | **Not touched** | The window lists Terminals via the existing service; restored ones simply appear. Owned by followup-tui |
| Project open state | **Not touched** | Projects stay closed after a restart (confirmed UL rule) |
| Root Agent start (`cajex agent start`) | **Not touched** for the model | The Developer types the whole command line already |

---

## 3. New Classes / Modules

| Name | Kind | Responsibility | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `shell.Shell` (`entity.go`) | Entity | Remembered Terminal: `ID` (pk), `ProjectID` (index), `WorktreeID`, `PlaceName`, `Name`, `Number`, `CreatedAt`. `ToDomain(place ShellPlaceVo) *ShellDomain` keeps id, name, number, created time | — | US-01 all |
| `shell.IShellRepository` (`repository.go`) | Interface | `Create`, `Delete(id)`, `ListByProject(projectID)` (oldest `CreatedAt` first, then `ID`), `DeleteByProject(projectID)` | sqlite impl | US-01 |
| `sqlite.ShellRepository` | Repository | GORM implementation, `AutoMigrate` | GORM | US-01 |
| `project.IProjectOpenListener` | Interface | `ProjectOpened(ctx, projectID)` — told once when a closed Project becomes open | shell | US-01 restore |
| `project.IProjectUnregisterListener` | Interface | `ProjectUnregistered(ctx, projectID)` — told after a Project is forgotten | shell | US-01 "Forgetting a Project" |
| `orchestrator.IFolderTrustProxy` (`repository.go`) | Interface | `Trust(folder string) error` — make the program not ask the trust question for this exact folder; no-op when already trusted (folder or an ancestor), when the config is missing, unreadable or not understood (returns a wrapped `ErrFolderTrustUnavailable` so the caller can log) | claudecode impl | US-03 |
| `claudecode.FolderTrustProxy` | Proxy | Config path: `$CLAUDE_CONFIG_DIR/.claude.json`, else `<user home>/.claude.json` (resolved by the constructor from values the composition root passes). `Trust`: mutex; resolve symlinks of the folder; read file; parse top level as `map[string]json.RawMessage` and `projects` as `map[string]map[string]json.RawMessage`; walk the folder and its ancestors — any `hasTrustDialogAccepted: true` → done; else copy the original bytes to `<config>.cajex-backup` (mode 0600, overwritten each change) and write the updated JSON (only `projects[folder].hasTrustDialogAccepted = true` set; that project's other keys and every other key kept) to a temp file in the same folder with the original mode, then rename | filesystem | US-03 |
| `daemon.FolderTrustSettingsDomain` | Domain Model | Parses `on`/`off` from flag > env > default `on`; refuses anything else | — | US-03 "turned off" |

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `ShellUseCase` | Live Terminals in memory | Gains `IShellRepository`. **Remember**: after a successful `Open` holds the shell, `Create` its record (a failure closes the shell and returns the error). **Forget**: `Close` (tab) deletes the record; `run` deletes it when the shell exits by itself; `ProjectClosed` calls `DeleteByProject` then closes the shells; `ProjectUnregistered` calls `DeleteByProject`. None of these deletes once `stopping` is set (`StopAll`), so a Daemon stop keeps the records; a crash never deletes. **Restore** (`ProjectOpened`): `ListByProject`; list worktrees once; for each record not held: place = project folder (empty `WorktreeID`) or the worktree with that id (gone → `Delete`, skip); start the shell with the record's identity via `record.ToDomain(place)` through the same start path as `Open` (shared private method, used by both public methods); a start failure → `Delete`, log, continue; when the record's number is already taken in that place (a Terminal opened meanwhile) it takes `ShellNamingDomain.Choose`'s number and the record is updated (delete + create). Restored Terminals start with `agent.DefaultTerminalSize`; the window resizes them as today |
| `ShellDomain` | Shell rules | `ToEntity() Shell` |
| `ProjectUseCase` | Open / close / unregister | `Open` tells open listeners after releasing the lock, only when it created the context; `Unregister` tells unregister listeners after success. Same pattern as close listeners |
| `SpawnSettingsDomain` | Program + arguments | Constructor takes `SpawnSettingsSourcesDto{ChosenProgram, EnvironmentProgram, ChosenArguments, EnvironmentArguments, ChosenModels, EnvironmentModels}` (models: comma-separated, flag > env > none; each trimmed; empty entries dropped; an entry with a blank inside, starting with `-` or holding `=` is refused → Daemon does not start). New `ArgumentsFor(model string) ([]string, error)`: empty → `Arguments()` unchanged; on the list → `Arguments()` with every `--model X` / `--model=X` removed, then `--model`, model; else `ErrModelNotAllowed.WithDetail("allowed: opus, sonnet")` or `WithDetail("no model may be chosen")` (`domainerror` InvalidArgument). `AllowedModels()` for the start-up log |
| `SpawnPlanDomain` | Validated spawn | `NewSpawnPlanDomain(dto, caller, settings)` trims `dto.Model` and resolves the arguments through `settings.ArgumentsFor` before any worktree is cut (a refused model leaves nothing behind); `AgentRequest(workingDirectory)` sets `Arguments: resolved + "--" + task` and `Model` |
| `OrchestratorUseCase.Spawn` | Spawn flow | Builds the plan with its settings; no other change |
| `agent` (`StartAgentDto`, `Agent`, `AgentDomain`, `AgentDto`, `LaunchDto`) | Agent records | `Model string` carried and stored (new nullable column via AutoMigrate); `LaunchDto.WorkingDirectory` set from the agent's folder |
| Team-list mapping (`orchestrator` → `TeamAgent`) | Team list | `model` copied |
| MCP `cajex_spawn_agent` input | Tool schema | `model string json:"model,omitempty"` with a description: "optional: model for the new agent, one of the models the Developer allows; omit to use the Daemon's spawn options" |
| `AgentLaunchPreparer.Prepare` | Token + Claude launch files | When the program is Claude Code and folder trust is on: `files.Trust(dto.WorkingDirectory)`; any error is logged (`slog`, warn, no Agent Token in the message) and the launch continues |

---

## 5. Component Relationships

```mermaid
flowchart TD
    ProjectUC[ProjectUseCase] -- ProjectOpened / Closed / Unregistered --> ShellUC[ShellUseCase]
    ShellUC --> ShellRepo[(IShellRepository → sqlite)]
    ShellUC --> Proc[IShellProcessProxy]
    ShellUC --> WT[IWorktreeLister]
    Spawn[OrchestratorUseCase.Spawn] --> Plan[SpawnPlanDomain]
    Plan --> Settings[SpawnSettingsDomain.ArgumentsFor]
    Spawn --> AgentRunner[IAgentRunner → AgentUseCase]
    AgentRunner --> Prep[AgentLaunchPreparer.Prepare]
    Prep --> Trust[IFolderTrustProxy → claudecode.FolderTrustProxy]
    Trust --> Config[(Claude Code user config + .cajex-backup)]
```

---

## 6. Axis of Change

- **More remembered Terminal state** (size, a command to rerun): add columns to `Shell` and use them in
  `ToDomain` / the restore path; no listener or interface change.
- **Restoring other things at Project open** (e.g. agents): another `IProjectOpenListener`, one line in the
  composition root.
- **More per-spawn choices** (effort, fallback model): another field on the spawn request and another method on
  `SpawnSettingsDomain` with its own allow-list; argument building stays in one place.
- **Another agent program** (Codex): a second `IFolderTrustProxy` implementation; the preparer picks by program.

---

## 7. Security Notes

- The model never reaches the program unchecked: only exact Allowed Model strings pass, and the Developer's list
  itself refuses entries starting with `-` or holding blanks / `=`; the task still follows `--` (REVIEW.md fail
  condition on spawn arguments).
- Folder trust writes only `projects[<exact resolved folder>].hasTrustDialogAccepted`; no `allowedTools`, no other
  folder, no permission mode. Backup and temp file are created owner-only (0600) and the replaced file keeps its mode.
- The folder comes from the Daemon's own agent record (the folder it is about to start in), never from caller text
  other than the path already validated by the start / spawn flows.
- Terminal records hold no secrets (no environment, no output).

---

## 8. Traceability

| PRD scenario | Component(s) |
| :--- | :--- |
| US-01 Terminals left open come back when the Project is next opened | `ShellUseCase` remember (Open) + restore (`ProjectOpened`), `Shell.ToDomain`, `ShellRepository.ListByProject` order, `ProjectUseCase` open listener |
| US-01 Numbered Terminals keep their names | `Shell.Number` / `Name` kept by `ToDomain` |
| US-01 Nothing comes back before the Project is opened | restore only in `ProjectOpened`; `Open` refuses closed Projects (existing) |
| US-01 Terminals come back after the Daemon ended unexpectedly | records only deleted by the forget points, never on crash |
| US-01 A restored Terminal comes back again after another restart | restore keeps the record (same id) |
| US-01 A closed tab does not come back | `Close` deletes the record |
| US-01 A Terminal whose shell ended by itself does not come back | `run` deletes on self-exit when not stopping |
| US-01 Terminals of a closed Project do not come back | `ProjectClosed` → `DeleteByProject` |
| US-01 A Terminal whose worktree is gone is forgotten | restore: missing worktree / start failure → `Delete` |
| US-01 Forgetting a Project forgets its Terminals | `ProjectUnregistered` → `DeleteByProject` |
| US-02 An allowed model is used for the Sub-agent | `SpawnSettingsDomain.ArgumentsFor`, `Agent.Model`, `TeamAgent.model` |
| US-02 A model not on the list is refused | `ErrModelNotAllowed` with allowed list, raised in `NewSpawnPlanDomain` before any worktree |
| US-02 No model may be chosen when the Developer allows none | same, empty list detail |
| US-02 No model named, none allowed: unchanged spawn | `ArgumentsFor("")` = `Arguments()` |
| US-02 No model named, some allowed: unchanged spawn | same |
| US-02 Blanks around the model are ignored | trim in `NewSpawnPlanDomain` |
| US-02 A chosen model replaces the spawn options' model only | `--model` removal + append in `ArgumentsFor`; `--` + task appended by `AgentRequest` |
| US-02 The next spawn without a model uses the spawn options again | settings are immutable; `ArgumentsFor` returns copies |
| US-02 The Daemon refuses an unusable allow-list | `NewSpawnSettingsDomain` model validation → Daemon start error |
| US-03 A new folder is trusted before Claude Code starts in it | `AgentLaunchPreparer.Prepare` → `FolderTrustProxy.Trust` (backup, single key) |
| US-03 A folder inside a trusted folder is left alone | ancestor walk in `FolderTrustProxy` |
| US-03 An already trusted folder is left alone | same |
| US-03 Missing settings stay missing | `FolderTrustProxy` returns unavailable, writes nothing |
| US-03 Unreadable settings are left alone | same |
| US-03 The Developer turned the behaviour off | `FolderTrustSettingsDomain` → preparer skips |
| US-03 Programs other than Claude Code are not affected | preparer's existing Claude Code check |
| US-03 Sub-agents are covered too | `Prepare` runs for every agent start, `LaunchDto.WorkingDirectory` |

---

## 9. Test Notes

- Unit: `ShellUseCase` with `MockShellRepository` (remember / forget / restore table cases incl. stopping),
  `SpawnSettingsDomain` (models parsing, `ArgumentsFor` incl. `--model=x` and `--model x` removal), `SpawnPlanDomain`,
  `FolderTrustSettingsDomain`, `ProjectUseCase` listeners, `FolderTrustProxy` against real temp files (ancestor walk,
  backup content, other keys preserved, mode kept, missing / invalid file untouched, symlinked folder).
- Acceptance (black box): restart with `WithHome` + `WithFileDatabase` and `SHELL=/bin/sh`; spawn options observable
  through the team list and a stub spawn program that prints its arguments (`cajex agent logs`); folder trust with
  `CLAUDE_CONFIG_DIR` set to a temp folder for the Daemon and an agent program file named `claude`.

---

## 10. Implementation Notes (recorded after IMPLE_DONE)

- Restore keeps (does not forget) worktree Terminals when the worktree list cannot be read at all: a transient
  failure must not lose them. A missing worktree or a failed start still forgets the record.
- The refusal reads `model not allowed: allowed: opus, sonnet` / `model not allowed: no model may be chosen`
  (`domainerror.WithDetail` form).
- `cajex orchestrator` prints every cell through `terminaltext` (a gap found on the way, fixed in the same change).
- Unit-test daemons in `cmd/cajex` run with `--claude-folder-trust off`; the acceptance harness gives every Daemon its
  own empty `CLAUDE_CONFIG_DIR`, so no test touches the Developer's real Claude Code config.
- Review round 1 decisions without code change: **N3** the backup holds the file as it was before Cajex's most recent
  change (not the first one ever): restoring a months-old first copy would drop everything Claude Code wrote since,
  while the latest copy undoes exactly one Cajex write. **N8** a failed forget is logged and the Terminal may come back
  once after a restart: the safe direction (an extra Terminal, never a lost one); retrying a failing record store would
  only add noise. **P1** a trust mark is permanent, like the Developer's own answer to the question; it is only ever
  written for a folder the Daemon itself starts an agent in (a registered Project folder or a worktree it cut).
- Review round 1 code changes (supersede §3 / §4 where they differ):
  - `IShellRepository.Create` became `Save` (GORM upsert). Every held shell is saved, a restored one too, and a
    renumbered one is one `Save`. `ProjectOpened` is serialized per Project, so an Open / Close / Open overlap starts
    each Terminal once and leaves every running one remembered.
  - `ShellUseCase.BeginStop()` sets `stopping`; the composition root calls it (`servedFeatures.StopBegins`) as soon as
    the Daemon begins to stop, before any stop stage, so a shell ending during shutdown is not forgotten. `StopAll`
    calls it too.
  - Worktrees are listed at restore only when a remembered Terminal has a `WorktreeID`.
  - `IFolderTrustProxy.Trust(folder, environment)`: the config is the one the agent will read: the agent's own
    `CLAUDE_CONFIG_DIR` (from `LaunchDto.Environment`; set but empty = user home), else the Daemon's, else the user
    home. A Developer client may pass its own environment to a Root Agent, so the two can differ.
  - Claude Code's file is edited through `internal/utilities/orderedjson` (member order, repeated keys and each value's
    exact text kept, no HTML escaping), re-indented with two spaces; the temp file is synced before the rename.

- Review round 2 code changes: a Terminal is saved before it becomes visible (`List`), so a tab close can never be
  undone by a late save; a shell that exits by itself is forgotten only after a short wait (the drain window, 1 s)
  and only if it is still held and the Daemon has not begun to stop. Claude Code's file is left alone when any text
  follows its top-level object; keys and values keep their text as read, only the white space between members is laid
  out again with two spaces.
- Review round 3 code changes: a shell that ends by itself shows as exited only after its record is decided: the wait
  (drain window) ends early when its tab is closed (`dropped`, forgotten once) or the Daemon begins to stop
  (`stopBegun`, kept); otherwise the record is forgotten, then the status turns exited. So a Terminal the Developer has
  seen exit never comes back, and one still shown running when the Daemon stops always does.
- Accepted by design after review: **R3-N2** an ended shell stays listed running for the wait (about 1 s) because its
  record is decided before it shows exited; typing into it in that second is refused as "not running". **R2-N3** a
  shell killed by a system shutdown before the Daemon receives its own stop signal is forgotten like any shell that
  ends by itself; the Daemon cannot tell the two apart, and the outcome is safe (one Terminal not restored).
- Closing check: the self-exit record delete runs under the shell mutex on purpose (it is what makes the decision
  atomic with `Close` and `BeginStop`); it is one local record-store write, the same store every request already waits
  on, so it adds no new way to stall. `forget` for a closed tab or a gone place reads `stopping` without the lock; the
  only race there is with a Daemon stop, where keeping or dropping the record are both correct.
