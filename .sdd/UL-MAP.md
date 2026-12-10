# 📔 Ubiquitous Language Map

**Project:** Cajex
**Bounded Context:** Local multi-project agent orchestration (control plane Daemon + clients)
**Maintainer:** the Cajex agents (the owner delegated all wording and terminology decisions to them on 2026-12-10)
**Last Updated:** 2026-12-10

**Status values** (from the ubiquitous-language-mapping skill): `Archeology` = found in code, meaning not yet verified;
`Confirmed` = verified; `To Be Deleted` = retired, kept as history. Because the owner delegated the vocabulary to the
agents, a row is `Confirmed` once an agent has checked its technical name, label and rules against the code and the
screens on `main`. Every row below was checked on 2026-12-10. A new term enters as `Archeology` and is promoted by the
next agent that verifies it.

---

## 1. Nouns & Concepts

### Projects

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Project | `project.Project` / `ProjectDomain` / `ProjectDto` | Project | A local git repository registered with Cajex. Identified by `project_id`; its Top Folder is unique across Projects. | Confirmed |
| Top Folder | `Project.RootPath` (`root_path`) | Folder | The repository's top-level folder (links resolved) a Project stands for. Registering any folder inside it registers the repository. | Confirmed |
| Display Name | `Project.Name` | Name | Short unique name of a Project; defaults to the Top Folder's name. Commands accept it in place of the identifier. | Confirmed |
| Project Context | `ProjectContextDomain` in `ProjectContextRegistry` | — | The isolated runtime space of one open Project. Everything the Daemon holds for a Project (agents, worktrees, Terminals, Inbox) is scoped by its `project_id`; nothing crosses from one Project Context to another. | Confirmed |
| Open / Closed Project | `ProjectContextRegistry` | open / closed | A Project is open while it has a Project Context. Open state lives only in the running Daemon: every Project is closed after a restart. Closing a Project ends its Terminals. | Confirmed |
| Current Project | `window.WindowDomain` current project (`tui/window`) | `<name> ▾` | The one Project every Page shows; nothing of another Project appears. Chosen in the Project Switcher. | Confirmed |
| Project Folder | — (planned: `.sdd/2026-12-10-folder-project`) | Folder | Any folder the Developer registers as a Project, kept exactly as chosen (never widened to a repository's top folder). No Project Folder contains another. Replaces **Top Folder** when the feature ships. | Archeology |
| Project Repository | — (planned: `.sdd/2026-12-10-folder-project`) | repo | A repository found by itself inside a Project Folder: the folder itself or any folder below it, at any depth, including one created after registration. Hidden folders and installed-dependency folders are skipped, and no search goes inside a repository already found. A Project may have none, one or many. | Archeology |
| Repository Place | — (planned: `.sdd/2026-12-10-folder-project`) | repo name (`backend`, `services/api`) | A Project Repository's folder relative to the Project Folder; how the Developer and agents name it. A repository that holds the Project Folder (registered from inside it) has the place of the Project Folder itself. | Archeology |

### Agents

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Agent | `agent.Agent` / `AgentDomain` / `AgentDto` | Agent | One coding-agent program (Claude Code) running in a Daemon-owned PTY, in its own process group, on behalf of exactly one Project for its whole life. | Confirmed |
| Root Agent | `Agent` with `spawn_depth = 0` | `root` (tile title) | An agent the Developer started (`cajex agent start`, `s` on the Agents Page), not spawned by another agent. Never waits in the Spawn Queue but counts toward the Concurrency Cap. | Confirmed |
| Sub-agent | `Agent` with `parent_agent_id` set | — | An agent spawned by another agent of the same Project through `cajex_spawn_agent`. | Confirmed |
| Parent Agent | `parent_agent_id` | — | The agent that spawned a Sub-agent; receives its Result Report. | Confirmed |
| Spawn Depth | `spawn_depth` | Depth | Distance from the Root Agent (root = 0). | Confirmed |
| Agent Role | `orchestrator.AgentRole` (`role`) | Role | The purpose the spawner gives a Sub-agent: `architect`, `coder`, `reviewer`, `tester`, `researcher`. Recorded and listed; it does not change what the agent program runs. | Confirmed |
| Agent Status | `agent.AgentStatus` | START / RUN / QUEUE #n / FROZEN / EXIT n | Lifecycle state of an agent (values in §4). | Confirmed |
| Live Agent | `AgentStatus` starting, running or frozen | — | An agent whose program has started and not ended. Queued and exited agents are not live. | Confirmed |
| Exit Code | `exit_code` | EXIT n | How an exited agent's program ended: its own code, or 128 + signal number when ended by a signal (stop: 143, forced: 137). Absent when interrupted by restart or never started. | Confirmed |
| Exit Reason | `agent.ExitReason` | — | Why an agent is exited (values in §4). | Confirmed |
| Scrollback | `ScrollbackDomain` | ↑ N lines back | Ring buffer of an agent's (or Terminal's) recent output kept by the Daemon so clients can join late; the mouse wheel scrolls a screen back through it. After an agent ends, only the 20 most recently ended agents keep theirs (`EndedOutputsDomain`); an older one replays empty, as after a restart. | Confirmed |
| Watcher | `agent.WatchDomain` | — | A client following an agent's or Terminal's output: the Scrollback first, then live output, until it ends or leaves. Many per agent; watchers never keep an agent alive; one that falls behind is disconnected. | Confirmed |
| Spawn Settings | `SpawnSettingsDomain` (`--spawn-program`, `--spawn-args`) | — | The program (default `claude`) and extra options every spawned agent runs with; the task always follows `--`. One program for all spawns; a spawner may pick a model only from the Allowed Models. | Confirmed |
| Allowed Models | `SpawnSettingsDomain` (`--spawn-models`, `CAJEX_SPAWN_MODELS`) | model | Models a spawner may name for a Sub-agent (`model` on `cajex_spawn_agent`). Default none: every model choice is refused. A chosen model replaces the Spawn Settings' `--model` for that Sub-agent only; it is recorded and shown in the team list. | Archeology |
| Folder Trust | `IFolderTrustProxy` / `claudecode.FolderTrustProxy` (`--claude-folder-trust on\|off`) | — | Before starting Claude Code in a folder, the Daemon marks exactly that folder trusted in Claude Code's user config (`.claude.json`), unless it or a folder above it already is, keeping the previous file as `.claude.json.cajex-backup`. Nothing else is changed; a missing or unreadable config is left alone. On by default. | Archeology |
| Launch Files | `ClaudeLaunchFilesDomain` → `<home>/agents/<agent_id>/` | — | Owner-only per-agent Bridge settings and hooks written at start (they hold the Agent Token); removed when the agent ends or is found interrupted. | Confirmed |

### Agent Workspace and worktrees

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Agent Workspace | `orchestrator.AgentWorkspace` (`workspace` on `cajex_spawn_agent`, `--workspace`) | new_worktree / shared_worktree / project_folder | Where a spawned Sub-agent works, chosen by the spawner (values in §4). Default `new_worktree`. `base_branch` is refused outside `new_worktree`, `share_with_agent_id` outside `shared_worktree`; a `shared_worktree` spawn is refused when that agent's worktree no longer exists. | Confirmed |
| Working Directory | `working_directory` (spawn answer) | — | The folder a spawned agent runs in: its own worktree, the shared worktree, or the Top Folder. | Confirmed |
| Worktree | `worktree.Worktree` / `WorktreeDomain` / `WorktreeDto` | worktree | A git worktree at `.worktrees/<worktree_id>` on branch `cajex/<owner slug>`, cut from a Base Branch. Cut for one agent; other agents of the same Project may share it. Stopping or exiting an agent never removes a worktree; a worktree cannot be removed while an agent works in it. | Confirmed |
| Agent's Worktree Link | `orchestrator.AgentWorktree` | — | Record tying an agent to the worktree it works in; several agents may link to one worktree. A failed spawn removes a worktree only if that spawn cut it. | Confirmed |
| Worktree Owner | `owner_name` | Owner | Who a Worktree was cut for (for a spawn: the new agent's name). Its slug names the branch `cajex/<slug>`. | Confirmed |
| Worktree Identifier | `worktree_id` | — | `wt-` + 8 lower-case hex characters; names the folder `.worktrees/<worktree_id>`. Independent of `agent_id`. | Confirmed |
| Base Branch | `base_branch` | Base | The branch a worktree was cut from (default: the spawner's branch) and the merge target. If it is deleted, the worktree falls back to the branch that one was cut from, up the recorded worktrees, then to the repository's Default Branch; the corrected base is stored. Removing a worktree re-points worktrees cut from its branch to its own base. | Confirmed |
| Default Branch | `BaseLineageDomain` fallback | — | The repository's main line: `origin/HEAD`, else `main`, else `master`, else the branch checked out in the Top Folder. | Confirmed |
| Private Ignore List | `.git/info/exclude` (`ExcludeListDomain`) | — | The repository's uncommitted ignore list; Cajex keeps the line `.worktrees/` in it exactly once. | Confirmed |
| Worktree Clean-up | `WorktreeGarbageCollectionJob` (`--worktree-gc-interval`) | — | Background job (default every 10 minutes, 0 turns it off) for worktrees whose folder vanished: skips a repository it cannot reach; forgets the worktree **and deletes its branch** only when its work is already on the Base Branch (judged by content, so squash-merged work counts); keeps it otherwise. Runs `git worktree prune`. | Confirmed |
| Worktree In Use | `worktree.ErrWorktreeInUse` / `IAgentPresenceReader.NamesWorkingIn` | worktree is in use by an agent: <names> | A worktree some agent that has not exited was started in (its folder or a folder inside it). Removing it — even forced — and merging it with removal are refused, naming the agents; merging without removal is allowed. | Confirmed |
| Merged Change | `MergeResultDto.MergedCommitID` | `merged <wt> into <base> as <id>` | The single new change a successful merge adds on top of the Base Branch's latest change (one parent). Message given by the Developer or `Merge work of <owner> (<branch>)`. Merging is refused while the worktree has uncommitted changes. | Confirmed |
| Conflicting Files | `MergeTreeVo.ConflictingPaths` | `conflict: nothing was merged` | Files both the Base Branch and the worktree changed incompatibly; a conflicting merge changes nothing and lists them for the Developer. | Confirmed |
| Open Folder (of a branch) | `IWorktreeProxy.CheckoutOfBranch` | — | A folder (Top Folder or a worktree) whose current branch is the Base Branch. A merge keeps it in step and refuses if it has unsaved edits to tracked files. | Confirmed |
| Diff Summary | `worktree.FileChangeDto` (`DiffWorktree`) | `cajex worktree diff` | Per-file lines added / removed by a worktree's committed work since it left its Base Branch. Not what the Agent Tile counts. | Confirmed |
| Change Counts | `worktree.DiffStatsDto` | — (in the Result Report) | Files changed, lines added, lines removed in a worktree against its Split-off Point (committed, uncommitted and new files). A shared worktree's counts include every sharer's work; an agent in the project folder, or whose worktree was removed, reports zero; counts that cannot be taken are reported as unavailable. | Confirmed |
| Worktree Home | — (planned: `.sdd/2026-12-10-folder-project`) | — | The one place new worktrees are kept: under the Cajex Home by default, or a place the Developer chooses when starting the Daemon. Sorted as `<Project>/<Repository Place>/<branch>`; nothing is added inside the user's repositories. Worktrees made elsewhere earlier stay where they are. | Archeology |
| Started Branch | — (planned: `.sdd/2026-12-10-folder-project`) | — | A branch Cajex itself started for a worktree (named by the caller or made up under `cajex/`). Only a Started Branch is ever deleted, by removing its worktree or by Worktree Clean-up. | Archeology |
| Taken-over Branch | — (planned: `.sdd/2026-12-10-folder-project`) | — | A branch that already existed (locally, or only on the shared remote) when a worktree was asked for on it. Removing the worktree or Worktree Clean-up never deletes it. | Archeology |

### Agent tools, tokens and messages

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Bridge | `cajex mcp` (`orchestrator` MCP delivery) | cajex-orchestrator | The stdio MCP server every agent loads; forwards each agent-tool call to the Daemon with the caller's Agent Token. | Confirmed |
| Agent Tools | `OrchestratorService` / `cajex_spawn_agent`, `cajex_list_agents`, `cajex_send_message`, `cajex_read_inbox`, `cajex_report_result` | — | The Daemon actions every agent may use, besides the Health Check and the Subtree Actions on its own Agent Subtree. Each needs a valid Agent Token; the Project always comes from the token. `cajex orchestrator …` and `cajex inbox` are the command-line forms. | Confirmed |
| Agent Token | `AgentTokenClaimsVo` signed by `AgentTokenKeyDomain`; env `CAJEX_AGENT_TOKEN` | — | HMAC-signed credential binding `(project_id, agent_id, spawn_depth, expiry)`, injected into the agent. Lifecycle: issued at start; accepted only while its agent is not exited (queued, starting, running, frozen) and only for its own agent when used from inside an Agent's Work; refused once the agent exits, is stopped or is found interrupted; 7 days is the outer limit. Every refusal reads "missing or invalid". | Confirmed |
| Agent Token Secret | `<home>/agent-token.key` | — | Owner-only random secret in the Cajex Home that signs every Agent Token. | Confirmed |
| Message | `orchestrator.Message` / `MessageDomain` (kind `message`) | message | A note from one agent to another agent **of the same Project**. Cross-project delivery is impossible: the target is looked up inside the sender's Project. | Confirmed |
| Inbox | `ReadInbox` over unread `Message` rows | — | Per-agent unread Messages and Result Reports, pulled with `cajex_read_inbox` / `cajex inbox` (which mark them read). Nothing is pushed into an agent's terminal: an idle agent is not woken. | Confirmed |
| Turn Reminder | `cajex inbox --hook` (Claude Code `UserPromptSubmit` and `Stop` hooks) | — | Shows the agent its unread messages when a turn starts or when it is about to stop (then it does not stop), and marks them read. | Confirmed |
| Result Report | `ResultReportDomain` (message kind `result_report`) | report | A Sub-agent's declaration that its task is finished, with a summary and Change Counts, delivered to its Parent Agent's Inbox. Never counts toward the Message Rate Limit. | Confirmed |
| Messages View | `overlayMessages` (`v` on the Agents Page) / `cajex messages` | Messages | The Developer's read-only list of a Project's Messages and Result Reports; never marks them read. | Confirmed |

### Caller and authorization

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Caller | `authorization.CallerVo` (`CallerKind`) | — | Who a request to the Daemon comes from: a Developer's Call or an Agent's Call. Decided once per request from the peer process tree, before any feature sees it. | Confirmed |
| Agent's Work | `ProcessLineageVo` of the agent program | — | The agent program and everything it started (commands, Bridge, Turn Reminder) while the agent is not exited. Nothing it left behind counts once it has exited. Terminals are never an agent's work. | Confirmed |
| Agent's Call | `CallerKindAgent` | — | A request from inside an Agent's Work, from a program the Daemon itself runs (git and its hooks) outside a Terminal, one carrying an Agent Token, or one whose origin cannot be read. May use the Agent Tools, the Health Check and, when it belongs to a known agent (from its work or by its Agent Token), the Subtree Actions on that agent's Agent Subtree. | Confirmed |
| Developer's Call | `CallerKindDeveloper` | — | Any other request: the Developer's own terminal, the Terminal UI, `cajex attach`, a Terminal. May use every Developer Action. | Confirmed |
| Developer Action | every service except `HealthService` and `OrchestratorService` | — | Any Daemon action that is not an Agent Tool or the Health Check: agents, worktrees, Changes, Viewed Marks, Projects, Terminals, Messages View, freeze / thaw — reads included. New actions are Developer Actions by default. | Confirmed |
| Developer Only | `authorization.ErrDeveloperOnly` (Connect `permission_denied`) | this action is for the Developer only | Refusal of a Developer Action requested by an Agent's Call (other than a Subtree Action on its own Agent Subtree); nothing changes. | Confirmed |
| Agent Subtree | `authorization.ReachDomain` | — | An agent itself and every agent it spawned, transitively (Parent Agent links, same Project). A Worktree belongs to it when it is a Cut Worktree of one of its agents and no live agent outside it works there. | Confirmed |
| Subtree Action | `subtreeProcedures` (`cmd/cajex/daemon.go`), `AccessSubtree` | — | A Developer Action an agent may do on its own Agent Subtree: get, list, stop, watch, type into and resize an agent; merge, remove and diff a Worktree; read its Changes and set Viewed Marks. Not for a program the Daemon runs. | Confirmed |
| Outside Reach | `authorization.ErrOutsideReach` (Connect `permission_denied`) | this action is for the Developer only, or for an agent on itself and the agents it started | Refusal of a Subtree Action whose target is outside the caller's Agent Subtree; nothing changes and an unknown target reads the same. | Confirmed |
| Cut Worktree | `orchestrator.AgentWorktree.Cut`, `authorization.CutWorktreeVo` | — | A Worktree a spawn made for its Sub-agent (not one it was given to share). Only a Cut Worktree can belong to an Agent Subtree. | Confirmed |
| Caller Guard | `authorization.CallerGuard` + `CallerPolicyDomain` | — | The gate wrapped around every Daemon service: decides the Caller per connection and applies the allow-list. | Confirmed |

### Guardrails

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Guardrails | `daemon.GuardrailSettingsDomain` | — | The three limits chosen at Daemon start (option > environment > default): Max Spawn Depth, Concurrency Cap, Message Rate Limit. 0 turns a limit off. | Confirmed |
| Max Spawn Depth | `SpawnDepthLimitDomain` (`--max-spawn-depth`) | — | Deepest Spawn Depth a spawn may create; default 2. Checked before anything else is created. | Confirmed |
| Concurrency Cap | `SpawnQueueDomain` capacity (`--project-concurrency`) | — | Most Live Agents a Project may have before spawns wait; default 6. Root Agents never wait but count. | Confirmed |
| Spawn Queue | `SpawnQueueDomain` | QUEUE #n | Per-Project first-in-first-out line of spawns waiting for a free place; they start by themselves in order. | Confirmed |
| Queue Position | `queue_position` | #n | 1-based place of a queued Sub-agent in its Project's Spawn Queue. | Confirmed |
| Message Rate Limit | `MessageRateDomain` (`--message-rate`) | — | Messages the agents of one Project may send in any 60 s; default 20. Result Reports never count. | Confirmed |
| Rate-limit Warning | `RateLimitWarningDto` | ! rate limit hit (N refused) · c clear | Mark on a Project whose message was refused for the rate limit: refused count and last time; stays until the Developer clears it. | Confirmed |
| Kill Switch | `AgentService.FreezeProjects` / `cajex freeze` | f freeze project · F freeze all | Pauses (`SIGSTOP`) every agent process group of one or all Projects, keeping their state; the Project becomes a Frozen Project. | Confirmed |
| Frozen Project | `AgentUseCase.FrozenProjectIDs` / `frozen_project_ids` | ‖ frozen | A Project whose agents are paused by the Kill Switch; it accepts no new agent and holds its Spawn Queue until thawed. | Confirmed |
| Thaw | `ThawProjects` / `cajex thaw` | thaw | Resume the agents of a frozen Project (or all) and let its Spawn Queue move. | Confirmed |

### Daemon

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Daemon | `cajex daemon` | daemon | The local control plane process; owns every Project Context, agent, worktree and Terminal. Leads its own process group. | Confirmed |
| Cajex Home | `daemon.HomeDomain` (`--home` > `CAJEX_HOME` > `~/.cajex`) | — | The owner-only folder holding one Daemon's socket, lock, record store, Agent Token Secret, Launch Files and disposable change snapshots (`snapshots/`, wiped at start and removed on stop). At most one Daemon runs per Cajex Home. | Confirmed |
| Health Check | `HealthService.Check` | — | A client asking whether the Daemon is alive; the answer is `serving` plus the Daemon's version. Open to every Caller. | Confirmed |

### Terminal UI

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Terminal UI | `tui.Model` / `cajex tui` | — | The full-screen terminal window that shows and drives everything the Daemon holds. A Developer's client of the Daemon only. | Confirmed |
| Page | `tui.IPage` | 1 Agents · 2 Terminals · 3 Review | One full screen of the Terminal UI, switched with alt+1-3 (opt+1-3 on macOS) or a click on its tab. Opens on the Agents Page. | Confirmed |
| Project Switcher | `ProjectSwitcherDomain` | Projects (ctrl+p) | Searchable overlay listing every Project; choosing one makes it the Current Project (opening it if closed); also offers Add project. | Confirmed |
| Command Palette | `PaletteDomain` | Cajex Everywhere (ctrl+k) | Overlay listing every Terminal UI action by name, filtered as the Developer types. | Confirmed |
| Live Agent Count | `window.WindowDomain.LiveAgentCount` | ● daemon · N live | Number of the Current Project's Live Agents, on the top bar. | Confirmed |
| Agents Page | `AgentsPage` | 1 Agents | Page showing every agent of the Current Project live, each in an Agent Tile, arranged by the Tile Layout. | Confirmed |
| Agent Tile | `screen.TerminalScreenDomain` + tile view (`tui/agents`) | tile | Bordered area showing one agent's live screen; title: status dot, name, status word, branch, `+N −M` (line totals of the worktree's Changes, range All: committed, uncommitted and new files, the same numbers the Review Page shows; refreshed every few seconds), `root` label. The agent's terminal is sized to the tile's inside. | Confirmed |
| Tile Layout | `TileLayoutDomain` | — | Automatic arrangement by hierarchy: one group per Root Agent side by side; the root takes the left (one group) or top (several groups) half, the agents it started share the rest. One blank column between tiles side by side. Minimum tile 60 columns × 12 rows. | Confirmed |
| Overflow Strip | `TileLayoutDomain` strip | +N more | One-line row of cards for agents with no room in the Tile Layout; tab cycles, enter swaps the card's agent into the focused tile. | Confirmed |
| Zoom | `TileLayoutDomain` zoom | ZOOMED · N more · z to restore | The focused tile fills the whole Page; `z` toggles. | Confirmed |
| Typing (into an agent or Terminal) | `FocusTyping` | TYPING · ctrl+g to leave | Focus state in which every key goes to one agent or Terminal, except the page keys and the Leave Keys. Shift+Enter and Option+Enter send a newline. | Confirmed |
| Leave Key | `KeyScopeDomain.IsLeaveKey` (tui) / `KeystrokeFilterDomain`, `ControlSequenceVo.IsDetachKey` (attach) | ctrl+g, ctrl+] | Key that leaves Typing (ctrl+g or ctrl+]) or ends `cajex attach` (ctrl+], byte `0x1d`) and leaves the agent running; recognised as the plain control character, the kitty keyboard form and the xterm modifyOtherKeys form. | Confirmed |
| Finished Tile | tile of an exited agent | EXIT n | The dimmed tile an ended agent keeps, with its last screen, until the Developer closes it with `x`. | Confirmed |
| Key Hints | `KeyHintVo` | bottom line / `?` | The keys that work where focus is, plus the global keys; the bottom line shows them, `?` the full list. | Confirmed |
| Text Selection | `TextSelectionDomain` | copied N chars | A drag with the left button inside one agent tile, Terminal or the Review changes; released, the text is copied with OSC 52. Over a program that asked for mouse reports the drag goes to it; Shift+drag selects anyway. | Confirmed |
| Attached Client | `attach.AttachUseCase` / `cajex attach` | — | A terminal connected to an agent in raw mode: Scrollback replay then live output, keystrokes and window size forwarded. Many per agent; leaving never stops the agent. | Confirmed |

### Review

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Changes | `change.ChangeUseCase` (`ChangeService`) | Changes | What a worktree changed: its changed files (kind, counts, flags) and, per file, its Changed Sections. Read-only; reflects the worktree folder at the moment of asking. | Confirmed |
| Split-off Point | merge-base of the branch and the Base Branch | — | The latest change a worktree's branch and its Base Branch share; computed on every read so later Base Branch work never shows. | Confirmed |
| Range (of Changes) | `ChangeRange` | scope All / Committed / Uncommitted | Which part of a worktree's work is shown (values in §4). | Confirmed |
| Kind of Change | `ChangeKind` + binary flag | A / M / D / R / B | How a file changed. A renamed file keeps old and new path and may also have content changes (one entry). Binary files carry old/new size and no lines. | Confirmed |
| Changed Section | `FileDiffDomain` hunk → `ChangedSectionDto` | — | A run of removed / added lines with up to 3 unchanged lines before and after; changes ≤ 6 unchanged lines apart share one section. Removed lines have an old number, added lines a new number, unchanged lines both. | Confirmed |
| Changed Words | `ChangedRunDomain.MarkChangedWords` / `ChangedWordsDomain` | strong band | Byte ranges inside a removed / added line that differ from its paired version. Lines pair when shared visible characters are ≥ half of both lines' visible characters. | Confirmed |
| Whitespace Only | `whitespace_only` | whitespace only | A changed text file all of whose changes are spaces, tabs or carriage returns. Still listed (0/0) when whitespace is ignored (`i`). | Confirmed |
| Large File | `large` | large · confirm to open | A text file with more than 5000 added + removed lines; its lines are returned only when asked for explicitly. | Confirmed |
| Unchanged Lines | `GetUnchangedLines` | ⋯ N unchanged lines | Lines of the new version fetched on demand by number range, each with its new and old line number. | Confirmed |
| Viewed Mark | `change.ViewedMark` / `ViewedMarkDomain` | ✓ viewed (v) | The Developer's tick on one file of one worktree, stored with a fingerprint of the file's content; survives restarts. | Confirmed |
| Changed Since Viewed | `changed_since_viewed` | changed since viewed | A marked file whose content fingerprint changed: it counts as not viewed until marked again. | Confirmed |
| Lines Left | `lines_left` | L lines left | Added + removed lines of listed files that are not viewed. | Confirmed |
| Review Page | `ReviewPage` | 3 Review | Read-only page showing one worktree's Changes: file list with Viewed Marks, Split / Unified View, Folds, search over every line of the open file (a match inside a Fold opens it when jumped to). Opened with alt+3 or `d` on an Agent Tile. | Confirmed |
| Worktree Picker | `WorktreePickerDomain` | Pick a worktree to review | Box listing the Current Project's worktrees (owner, branch, files and lines changed); shows by itself while nothing is reviewed; `w` opens it. | Confirmed |
| Split View / Unified View | `ReviewSettingsDomain.IsSplit` | s split/unified | Split: old version left, new right, line numbers on both sides (needs ≥ 120 columns). Unified: removed lines above added lines in one column (automatic below 120 columns). | Confirmed |
| Fold | `FoldVo` | ⋯ N unchanged lines · enter to expand | One line standing for an unchanged stretch of more than 8 lines between or around changes (3 lines kept next to each change); enter expands it. | Confirmed |
| Current Line | `ReviewCursorDomain` | amber bar in the changes margin | The Developer's place in the changes: moved by j/k and n/N, kept on the same line number across live refresh. | Confirmed |

### Terminals

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Terminals Page | `TerminalsPage` | 2 Terminals | Page of the Developer's own Terminals of the Current Project, one tab each. | Confirmed |
| Terminal | `shell.ShellDomain` / `ShellDto` (Daemon), tab (window) | terminal / tab | A shell the Developer opened for an open Project, in the Top Folder or one of its worktrees. Owned by the Daemon: survives the window; ends when its tab is closed, when it exits, when its Project closes or the Daemon stops. Never an agent, never guarded, always a Developer's Call. | Confirmed |
| Remembered Terminal | `shell.Shell` record (`IShellRepository`) | — | A Terminal kept in the record store while it is open. Forgotten when its tab is closed, its shell exits by itself, its Project is closed or forgotten, or its place is gone; a Daemon stop or crash keeps it. The next open of its Project after a restart reopens it (Terminal Restore): same identity, name and place, fresh shell, oldest first. | Archeology |
| Shell | `SHELL` | shell | The program a Terminal runs: the Daemon's `SHELL`, else `/bin/sh`. | Confirmed |
| Terminal Place | `ShellPlaceVo` (`worktree_id`, empty = project folder) | project folder / `<owner>` | Where a Terminal starts: the Top Folder or one worktree of the same Project. | Confirmed |
| Terminal Name | `ShellNamingDomain` | `main`, `auth-worker`, `main (2)` | `main` for the project folder, the Worktree Owner otherwise; the lowest free number from 2 among the Project's Terminals in the same place. | Confirmed |
| Exited Terminal | `ShellStatus` `exited` | `<name> · exited` | A Terminal whose shell ended by itself; keeps its tab and last screen until closed. | Confirmed |

### Retired terms

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Project Rail | — (removed by PR #9) | — | Left column of the three-column window. Replaced by the **Project Switcher**. | To Be Deleted |
| Preview | — (removed by PR #9) | — | Read-only rendering of one agent's output. Replaced by the **Agent Tile** on the **Agents Page**. | To Be Deleted |
| Detach Key | — | — | Merged into **Leave Key** (one term for ctrl+g / ctrl+]). | To Be Deleted |
| Guardrail Settings | — | — | Merged into **Guardrails**. | To Be Deleted |
| Diff stats (label) | — | — | The label was never shown; the term is **Change Counts**. | To Be Deleted |
| Merge Ready (label) | — | — | Never shown; a finished Sub-agent sends a **Result Report** and its worktree is merged by the Developer. | To Be Deleted |

---

## 2. Actions & Processes

| Business Action | Technical Method | Trigger | Business Impact | Notes |
| :--- | :--- | :--- | :--- | :--- |
| Register a project | `ProjectService.RegisterProject` / `cajex project add` | Developer | New closed Project | Folder must be inside a git work tree; Top Folder and name unique |
| Register a folder project | — (planned: `.sdd/2026-12-10-folder-project`) | Developer | New closed Project on any folder | Archeology. Replaces the row above when shipped: no repository needed; Project Folders never contain one another |
| Take over a branch | — (planned: `.sdd/2026-12-10-folder-project`) | Developer, or a `new_worktree` spawn naming an existing branch | Worktree on the existing branch; nothing new started | Archeology. Refused while the branch is in use elsewhere; a branch only on the shared remote becomes a local branch following it |
| Open / close a project | `OpenProject` / `CloseProject` / `cajex project open\|close` | Developer (Project Switcher, CLI) | Project Context created / dropped; Terminals end on close | |
| Unregister a project | `UnregisterProject` / `cajex project remove` | Developer | Cajex forgets the Project; the repository is untouched | Refused while the Project is open |
| Start an agent | `AgentService.StartAgent` / `cajex agent start` / `s` | Developer | Root Agent in a PTY with its Agent Token and Launch Files | Any folder (`--dir`); never queued |
| Spawn a sub-agent | `cajex_spawn_agent` / `cajex orchestrator spawn` | An agent | Sub-agent in the chosen Agent Workspace, or queued, or refused (Max Spawn Depth, frozen Project) | Task passed after `--` |
| Send a message | `cajex_send_message` / `cajex orchestrator send` | An agent | Message in the target's Inbox | Same Project only; rate-limited |
| Read inbox | `cajex_read_inbox` / `cajex inbox` | An agent, its Turn Reminder or its polling loop | Messages marked read | |
| List agents | `cajex_list_agents` / `cajex orchestrator list` | An agent | Read-only list of the caller's Project | |
| Report result | `cajex_report_result` / `cajex orchestrator report` | A finished Sub-agent | Result Report with Change Counts in the Parent Agent's Inbox | Always reaches the parent; unavailable counts are said so |
| Authenticate an agent tool call | `OrchestratorUseCase.Authenticate` | Every agent-tool request | Token claims, or "missing or invalid" | Signature, expiry, same agent as the caller, agent not exited |
| Decide the caller | `CallerGuard` / `CallerPolicyDomain.Classify` | Every request | Developer's Call or Agent's Call; Developer Actions refused for agents except Subtree Actions on their own Agent Subtree | Before any feature runs; the handler checks the Subtree Action's target |
| Attach to an agent | `AttachUseCase.Attach` / `cajex attach` | Developer, or an agent on its Agent Subtree | Live raw terminal of the agent | ctrl+] leaves; agent keeps running |
| Type into an agent | `AgentService.SendInput` via `AgentsPage` | Developer presses enter on a tile | Keys reach the agent until a Leave Key | Running agents only |
| Resize an agent's terminal | `ResizeAgent` | Tile Layout, Zoom or window size changes | The agent redraws for its tile | Last resize wins |
| Watch an agent | `StreamOutput` / `cajex agent logs` | Client | Scrollback replay then live output | Read-only |
| Stop an agent | `StopAgent` / `cajex agent stop` / `x` | Developer, or an agent on its Agent Subtree | Process group terminated, Agent Token dead | Polite request, forced after 5 s; no-op on an exited agent; never removes a worktree |
| Freeze / thaw | `FreezeProjects` / `ThawProjects` / `cajex freeze\|thaw` / `f`, `F` | Developer | Kill Switch on / off | |
| Create a worktree | `WorktreeService.CreateWorktree` / `cajex worktree create` | Developer, or a `new_worktree` spawn | Branch `cajex/<slug>` + folder from the Base Branch | Refused if the branch exists |
| List worktrees | `ListWorktrees` / `cajex worktree list` | Developer | Read-only, per repository, oldest first | |
| Diff a worktree | `DiffWorktree` / `cajex worktree diff` | Developer, or an agent on its Agent Subtree | Read-only Diff Summary | Committed work only |
| Merge a worktree | `MergeWorktree` / `cajex worktree merge` / Command Palette | Developer, or an agent on its Agent Subtree | Dry run first; clean → one Merged Change on the Base Branch; conflict → nothing changes, Conflicting Files listed | `--remove` removes it after success (refused up front for a Worktree In Use) |
| Remove a worktree | `RemoveWorktree` / `cajex worktree remove` | Developer, or an agent on its Agent Subtree | Folder, branch and record deleted; worktrees cut from it re-pointed | Unsaved edits block it unless forced; a Worktree In Use is refused even forced |
| Clean up worktrees | `WorktreeGarbageCollectionJob` | Background job | Vanished worktrees whose work is on the Base Branch forgotten with their branch; `git worktree prune` | Unreachable repositories and unmerged work are kept |
| Read a worktree's changes | `ChangeService.ListChanges` / `GetFileChange` / `cajex worktree changes` | Developer (Review Page, CLI) | Read-only list or one file's Changed Sections | Project-scoped |
| Fetch unchanged lines | `ChangeService.GetUnchangedLines` / `cajex worktree changes --lines` | Developer expands a Fold | Read-only | New-version numbering |
| Mark / unmark viewed | `MarkViewed` / `UnmarkViewed` / `cajex worktree viewed` / `v` | Developer | Viewed Mark stored / deleted | Withdrawn automatically when content changes |
| Review a worktree | `ReviewPage` | Developer presses `d` on a tile or picks a worktree | Its Changes shown, nothing altered | Current Project's worktrees only |
| Open a terminal | `ShellService.OpenShell` | ctrl+t on the Terminals Page | New Terminal in the chosen place, new current tab, Typing | Open Projects only |
| Close a terminal | `ShellService.CloseShell` | ctrl+w | Shell hung up (forced after 2 s), tab removed | Also when the Project closes |
| Type into a terminal | `SendShellInput` via `TerminalsPage` | enter, or arriving on the page | Keys reach the shell until a Leave Key | Running Terminals only |
| Select and copy text | `TextSelectionDomain` | Developer drags with the mouse | Text copied on release (OSC 52) | One pane per drag |
| Show messages | `MessageService.ListMessages` / `cajex messages` / `v` | Developer | Read-only Messages View | Never marks read |

---

## 3. Ambiguities & Conflicts

| Ambiguous Term | Meaning in Context A | Meaning in Context B | Resolution |
| :--- | :--- | :--- | :--- |
| Worker | Spec UI: any non-root agent | Spec roles: no `worker` role exists | Use **Sub-agent** for the relationship and **Agent Role** for its purpose; never "worker" in code |
| Session | Claude Code session inside an agent | Terminal multiplexer session | Not a domain term; say **Agent** for the process, **Terminal** for the Developer's shell |
| Merge | Git merge of branches | "Merge Ready" readiness | **Merge** = the Developer's action producing a Merged Change; readiness is a **Result Report** |
| Project | Cajex registered project | Go module / proto package | **Project** only means a registered repository in domain code |
| Workspace | The TUI's snapshot of the Daemon and Current Project (formerly `tui/workspace`) | **Agent Workspace** (where a spawned agent works) | **Agent Workspace** is the domain term. The TUI's model is package `tui/window` (`WindowDomain`, `WindowSnapshotDto`, `IWindowProxy`, `page.SnapshotChangedMsg`) (done in the TUI follow-up PR); "workspace" alone is not used |
| Pass / token | "pass" in the agent-authorization brief | `AgentToken…` in code (`AgentTokenKeyDomain`, `AgentTokenClaimsVo`) | **Agent Token** everywhere |
| User / Developer | "user" in early specs | "Developer" in UI and code | **Developer** for the person at the keyboard; agents are never "users" |
| Running | `AgentStatus` `running` | The top bar's agent count, which also counts starting and frozen agents | The top bar counts **Live Agents**: `● daemon · N live` (`WindowDomain.LiveAgentCount`) (done in the TUI follow-up PR) |
| Manager | `IWorktreeManager` (orchestrator) | Banned suffix (`code-style.md`) | Split into **`IWorktreeProvisioner`** (Create, Get, List, Remove) and **`IWorktreeChangeCounter`** (DiffStats) (done in #27); naming rule in `naming.md` |

---

## 4. External & Enum Mapping

| Category | Code Value / Key | Domain Label | Description |
| :--- | :--- | :--- | :--- |
| Agent Status | `queued` | QUEUE #n | Waiting in the Spawn Queue |
| Agent Status | `starting` | START | Program launching |
| Agent Status | `running` | RUN | Program alive |
| Agent Status | `frozen` | FROZEN | Paused by the Kill Switch (`SIGSTOP`) |
| Agent Status | `exited` | EXIT n | Program ended; see Exit Reason |
| Exit Reason | `process_exited` | — | The program ended by itself |
| Exit Reason | `stopped` | — | The Developer stopped it |
| Exit Reason | `interrupted_by_restart` | — | The Daemon that owned it went away |
| Exit Reason | `start_failed` | — | A queued Sub-agent whose program could not be started |
| Agent Role | `architect` / `coder` / `reviewer` / `tester` / `researcher` | Role | Recorded purpose of a Sub-agent |
| Agent Workspace | `new_worktree` | new worktree | A worktree and branch of its own, cut from `base_branch` (default: the spawner's branch). Default |
| Agent Workspace | `shared_worktree` | shared worktree | The worktree of `share_with_agent_id`, an agent of the same Project (the spawner may name itself) |
| Agent Workspace | `project_folder` | project folder | The Top Folder; no worktree, no branch of its own; reports zero Change Counts |
| Message Kind | `message` / `result_report` | message / report | What an Inbox entry is |
| Caller Kind | `developer` / `agent` | — | Who a request comes from |
| Change Range | `all` / `committed` / `uncommitted` | a / c / u | All = Split-off Point → folder; Committed = Split-off Point → branch tip; Uncommitted = branch tip → folder (staged, unstaged, never-added; ignored files excluded) |
| Change Kind | `added` / `modified` / `deleted` / `renamed` (+ binary) | A / M / D / R / B | How a file changed |
| Terminal Status | `running` / `exited` | — / exited | Whether a Terminal's shell is alive |
| Guardrail default | `max_spawn_depth = 2` | — | Root → Sub-agent → helper |
| Guardrail default | `project_concurrency = 6` | — | Live Agents per Project |
| Guardrail default | `message_rate = 20` per 60 s | — | Messages per Project |
| Env var | `CAJEX_AGENT_TOKEN` | — | Injected into every agent program |
| Env var | `CAJEX_HOME`, `CAJEX_DATABASE` | — | Cajex Home and record store location |
| Env var | `CAJEX_SPAWN_PROGRAM`, `CAJEX_SPAWN_ARGS` | — | Spawn Settings |
| Env var | `CAJEX_MAX_SPAWN_DEPTH`, `CAJEX_PROJECT_CONCURRENCY`, `CAJEX_MESSAGE_RATE` | — | Guardrails |
| Env var | `CAJEX_BACKGROUND_JOBS`, `CAJEX_WORKTREE_GC_INTERVAL` | — | Background job switch and Worktree Clean-up interval |
| Path | `.worktrees/<worktree_id>` | — | Worktree folder, kept in the Private Ignore List |
| Path | `<home>/agents/<agent_id>/` | — | Launch Files |
| Branch | `cajex/<owner slug>` | — | Created per worktree |
| Connect code | `permission_denied` | this action is for the Developer only | Developer Only refusal |
| Connect code | `permission_denied` | this action is for the Developer only, or for an agent on itself and the agents it started | Outside Reach refusal |
| Connect code | `unauthenticated` | missing or invalid | Agent Token refused |
