# 📔 Ubiquitous Language Map

**Project:** Cajex
**Bounded Context:** Local multi-project agent orchestration (control plane daemon + clients)
**Maintainer:** CodeMachine0121
**Last Updated:** 2026-12-10

---

## 1. Nouns & Concepts

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Project | `Project` / `ProjectDomain` | Project | A local git repository registered with Cajex. Identified by `project_id`; its root path is unique across registered projects. | Archeology |
| Project Context | `ProjectContext` | — | The isolated runtime space of one open project: its agents, worktrees, inbox and event stream. Nothing crosses from one Project Context to another. | Archeology |
| Top Folder | `root_path` | Folder | The repository's top-level folder (links resolved) that a Project stands for. Unique across Projects. | Archeology |
| Display Name | `name` | Name | Short unique name of a Project; defaults to the Top Folder's name. Commands accept it in place of the identifier. | Archeology |
| Open / Closed Project | `ProjectContextRegistry` / `ProjectContextDomain` | open / closed | A Project is open while it has a Project Context. Open state lives only in the running Daemon; every Project is closed after a restart. | Archeology |
| Agent | `Agent` / `AgentDomain` | Agent | One coding-agent process (MVP: Claude Code) running in a PTY on behalf of a project. Belongs to exactly one project for its whole life. | Archeology |
| Root Agent | `Agent` with `spawn_depth = 0` | ROOT | An agent started by the user, not by another agent. | Archeology |
| Sub-agent | `Agent` with `parent_agent_id` set | — | An agent spawned by another agent of the same project. | Archeology |
| Parent Agent | `parent_agent_id` | — | The agent that spawned a sub-agent; receives its result report. | Archeology |
| Spawn Depth | `spawn_depth` | Depth | Distance from the root agent (root = 0). Spawning is refused when the new depth would exceed the max spawn depth (default 2). | Archeology |
| Agent Role | `role` | Role | Template of the agent's purpose: `architect`, `coder`, `reviewer`, `tester`, `researcher`. | Archeology |
| Agent Status | `status` | RUN / WAIT / … | Lifecycle state of an agent (see §4). | Archeology |
| Worktree | `Worktree` / `WorktreeDomain` | wt | A git worktree checked out at `.worktrees/<worktree_id>` on branch `cajex/<owner-slug>`. Cut for the agent it is named after; other agents of the same project may share it (Agent Workspace `shared_worktree`). | Archeology |
| Agent Workspace | `AgentWorkspace` (`workspace` on `cajex_spawn_agent`) | new_worktree / shared_worktree / project_folder | Where a spawned Sub-agent works, chosen by the caller: a worktree and branch of its own (default), the worktree of another agent of the same project, or the project folder. Spawning never forces a worktree. | Archeology |
| Base Branch | `base_branch` | Base | The branch a worktree is created from; defaults to the parent agent's branch. Merge target of the worktree. | Archeology |
| Agent Token | `AgentToken` | — | HMAC-signed credential binding `(project_id, agent_id, spawn_depth, expiry)`, injected as `CAJEX_AGENT_TOKEN`. The router trusts only the project inside the token. Accepted only while its agent has not exited, and only for its own agent when used from inside an Agent's Work. | Archeology |
| Message | `Message` | ✉ message | A note from one agent to another agent **of the same project**. Cross-project delivery is forbidden. | Archeology |
| Inbox | `Inbox` | Inbox | Per-agent queue of unread messages, pulled by the agent via `cajex_read_inbox`. | Archeology |
| Result Report | `Report` | Merge Ready | A sub-agent's declaration that its task is finished, with change summary and diff stats, addressed to its parent. | Archeology |
| Scrollback | `Scrollback` | — | Ring buffer of an agent's recent terminal output kept by the daemon so clients can attach late. | Archeology |
| Watcher | `WatchDomain` | — | A client following an agent's output: it first receives the scrollback, then live output, until the agent exits or it leaves. Many watchers per agent; watchers never keep an agent alive. A watcher that falls behind is disconnected. | Archeology |
| Exit Code | `exit_code` | Exit | How an exited agent's program ended: its own code, or 128 + signal number when ended by a signal (stop: 143, forced: 137). Absent when interrupted by restart. | Archeology |
| Exit Reason | `ExitReason` | — | Why an agent is exited: `process_exited` (ended by itself), `stopped` (the Developer stopped it), `interrupted_by_restart` (the Daemon that owned it went away). | Archeology |
| Daemon | `cajex daemon` | Daemon | The local control plane process; owns all project contexts, agents and worktrees. | Archeology |
| Spawn Queue | `SpawnQueue` | Queued | Per-project FIFO of spawn requests waiting because the project hit its concurrency cap. | Archeology |
| Cajex Home | `HomeDomain` (`--home` > `CAJEX_HOME` > `~/.cajex`) | Home | The owner-only folder holding one Daemon's socket, lock and record store. At most one Daemon runs per Cajex Home. | Archeology |
| Health Check | `HealthService.Check` | — | A client asking the Daemon whether it is alive; the answer is `serving` plus the Daemon's version. | Archeology |
| Worktree Owner | `owner_name` | Owner | Who a Worktree is for (later: the agent). Its slug names the branch `cajex/<slug>`. | Archeology |
| Worktree Identifier | `worktree_id` | wt id | `wt-` + 8 lower-case hex characters; names the folder `.worktrees/<worktree_id>`. Until agents own worktrees (F5) it is independent of `agent_id`. | Archeology |
| Private Ignore List | `.git/info/exclude` | — | The repository's uncommitted ignore list; Cajex keeps the line `.worktrees/` in it exactly once. | Archeology |
| Worktree Clean-up | `WorktreeGarbageCollectionJob` | GC | Background job forgetting Worktree records whose folder vanished and running `git worktree prune`; interval from config, 0 disables. Keeps branches. | Archeology |
| Merged Change | `MergeResultDto.MergedCommitID` | merged as | The single new change a successful merge adds on top of the Base Branch's latest change (one parent). Message given by the Developer or `Merge work of <owner> (<branch>)`. | Archeology |
| Conflicting Files | `MergeTreeVo.ConflictingPaths` | conflict | Files both the Base Branch and the Worktree changed incompatibly; a conflicting merge changes nothing and hands these to the Developer. | Archeology |
| Open Folder (of a branch) | `CheckoutOfBranch` | — | A folder (repository folder or a Worktree) whose current branch is the Base Branch. A merge keeps it in step, and refuses if it has unsaved edits to tracked files. | Archeology |
| Diff Summary | `FileChangeDto` | diff | Per-file lines added / removed by a Worktree's saved work since it left its Base Branch. | Archeology |
| Attached Client | `AttachUseCase` | attach | A terminal connected to an agent: replay + live output, keystrokes and window size forwarded. Many per agent; leaving never stops the agent. | Archeology |
| Detach Key | `KeystrokeFilterDomain` (ctrl+], byte `0x1d`) | ctrl+] | Ends attach and leaves the agent running. | Archeology |
| Bridge | `cajex mcp` / `orchestrator.NewToolServer` | cajex-orchestrator | The stdio MCP server every Claude Code agent loads; forwards each tool call to the Daemon with the caller's Agent Token. | Archeology |
| Agent Token Secret | `<home>/agent-token.key` | — | Owner-only random secret in the Cajex Home that signs every Agent Token. | Archeology |
| Turn Reminder | `cajex inbox --hook` | — | Claude Code hook (turn start, about to stop) that shows the agent its unread messages and marks them read. | Archeology |
| Change Counts | `DiffStatsDto` | Diff stats | Files changed, lines added, lines removed in a Sub-agent's Worktree against the point its branch left the Base Branch (committed, uncommitted and new files). A shared Worktree's counts include every sharer's work; an agent in the project folder reports zero. | Archeology |
| Spawn Settings | `SpawnSettingsDomain` (`--spawn-program`, `--spawn-args`) | — | The Developer's choice of program (default `claude`) and extra arguments for spawned agents. | Archeology |
| Terminal UI | `tui.Model` / `cajex tui` | Cajex TUI | The full-screen terminal window that shows and drives everything the Daemon holds. A client of the Daemon only. | Archeology |
| Project Rail | `WorkspaceDomain.Projects` | Projects | Left column of the Terminal UI: every Project with its open/closed marker and Live Agent Count. | Archeology |
| Live Agent Count | `WorkspaceDomain.LiveAgentCount` | count | Number of a Project's agents that have not exited. | Archeology |
| Preview | `PreviewDomain` | Preview | Simplified live rendering of the selected agent's output (scrollback replay, then live). Read-only; attach is the way to interact. | Archeology |
| Command Palette | `PaletteDomain` | Cajex Everywhere (ctrl+k) | Overlay listing every Terminal UI action by name, filtered as the Developer types. | Archeology |
| Concurrency Cap | `SpawnQueueDomain` capacity (`--project-concurrency`) | Concurrency cap | Most live agents (starting, running or frozen) a project may have before spawns wait; default 6, 0 = none. The Developer's own agents never wait but count. | Archeology |
| Queue Position | `queue_position` | #n | 1-based place of a queued Sub-agent in its project's Spawn Queue. | Archeology |
| Max Spawn Depth | `SpawnDepthLimitDomain` (`--max-spawn-depth`) | Max depth | Deepest Spawn Depth a spawn may create; default 2, 0 = none. Checked before anything else. | Archeology |
| Message Rate Limit | `MessageRateDomain` (`--message-rate`) | Rate limit | Messages agents of one project may send in any 60 s; default 20, 0 = none. Result reports never count. | Archeology |
| Rate-limit Warning | `RateLimitWarningDto` | ! rate limit hit | Mark on a project whose message was refused for the rate limit: refused count and last time; stays until the Developer clears it. | Archeology |
| Frozen Project | `SpawnQueueDomain.Freeze` / `frozen_project_ids` | ‖ frozen | A project whose agents are paused by the kill switch; it accepts no new agent and holds its Spawn Queue until thawed. | Archeology |
| Thaw | `ThawProjects` / `cajex thaw` | thaw | Resume the agents of a frozen project (or all) and let its Spawn Queue move. | Archeology |
| Launch Files | `<home>/agents/<agent_id>/` | — | Per-agent bridge and hook files written at start; removed when the agent ends or is found interrupted. | Archeology |
| Messages View | `tui` right pane (`v`) / `cajex messages` | Messages | The Developer's read-only list of a project's messages and result reports; never marks them read. | Archeology |
| Guardrail Settings | `GuardrailSettingsDomain` | — | The three limits chosen at Daemon start: option > environment > default. | Archeology |
| Page | `tui` page component (`IPage`) | 1 Agents · 2 Terminals · 3 Review | One full screen of the Terminal UI, switched with alt+1-3 from anywhere. The window opens on the Agents page. | Archeology |
| Current Project | `WorkspaceDomain` current project | `<name> ▾` | The one Project every Page shows; nothing of another Project appears. Chosen in the Project Switcher. | Archeology |
| Project Switcher | `ProjectSwitcherDomain` | Projects (ctrl+p) | Searchable overlay listing every Project; choosing one makes it the Current Project (opening it if closed); also offers Add project. Replaces the Project Rail. | Archeology |
| Agents Page | `AgentsPage` | 1 Agents | Page showing every agent of the Current Project live, each in an Agent Tile, arranged by the Tile Layout. Replaces the Preview. | Archeology |
| Agent Tile | `AgentScreenDomain` + tile view | tile | Bordered area showing one agent's live screen; title: status dot, name, status word, branch, line counts, `root` label. The agent's terminal is sized to the tile's inside. | Archeology |
| Tile Layout | `TileLayoutDomain` | — | Automatic arrangement by hierarchy: one group per Root Agent side by side; the root takes the left (one group) or top (several groups) half, the agents it started share the rest. Minimum tile 60 columns × 12 rows. | Archeology |
| Overflow Strip | `TileLayoutDomain` strip | +N more | One-line row of small cards for agents that have no room in the Tile Layout; tab cycles, enter swaps the card's agent into the focused tile. | Archeology |
| Zoom | `TileLayoutDomain` zoom | ZOOMED | The focused tile fills the whole Page; `z` toggles. | Archeology |
| Typing (into an agent) | `FocusTyping` | TYPING · ctrl+g to leave | Focus state in which every key goes to one agent, except alt+1-3 and the Leave Keys. Replaces full-screen attach inside the window. | Archeology |
| Leave Key | `LeaveKeyDomain` (tui) / `DetachKeyDomain` (attach) | ctrl+g, ctrl+] | Key that returns from Typing (ctrl+g or ctrl+]) or ends `cajex attach` (ctrl+]); recognised as the plain control character, the kitty keyboard protocol form and the xterm modifyOtherKeys form. | Archeology |
| Finished Tile | tile of an exited agent | EXIT <code> | The dimmed tile an ended agent keeps, with its last screen, until the Developer closes it with `x`. | Archeology |
| Key Hints | `KeyHintVo` | bottom line / `?` | The keys that work for the place with focus plus the global keys; the bottom line shows them, `?` shows the full list. | Archeology |
| Changes | `change.ChangeUseCase` / `ChangeService` | Changes | What a Worktree changed: its changed files (kind, counts, flags) and, per file, its Changed Sections. Read-only; reflects the Worktree folder at the moment of asking. | Archeology |
| Split-off Point | merge-base of the branch and Base Branch | — | The latest change a Worktree's branch and its Base Branch share; computed on every read so later Base Branch work never shows. | Archeology |
| Range (of Changes) | `ChangeRange` (`all` / `committed` / `uncommitted`) | scope All / Committed / Uncommitted | All = Split-off Point → folder; Committed = Split-off Point → branch tip; Uncommitted = branch tip → folder (staged, unstaged, never-added; ignored files excluded). | Archeology |
| Kind of Change | `ChangeKind` (`added` / `modified` / `deleted` / `renamed`) + binary | A / M / D / R / B | How a file changed. A renamed file keeps old and new path and may also have content changes (one entry). Binary files carry old/new size in bytes and no lines. | Archeology |
| Changed Section | `ChangedSectionDomain` | — | A run of removed / added lines with up to 3 unchanged lines before and after; changes ≤ 6 unchanged lines apart share one section. Removed lines have an old number, added lines a new number, unchanged lines both. | Archeology |
| Changed Words | `ChangedWordsDomain` | strong band | Byte ranges inside a removed / added line that differ from its paired other version. Lines pair when shared visible characters are ≥ half of both lines' visible characters. | Archeology |
| Whitespace Only | `whitespace_only` | whitespace only | A changed text file all of whose changes are spaces / tabs / carriage returns. Still listed (0/0) when whitespace is ignored. | Archeology |
| Large File | `large` | large · confirm to open | A text file with more than 5000 added + removed lines; its lines are returned only when asked for explicitly. | Archeology |
| Unchanged Lines | `GetUnchangedLines` | ⋯ N unchanged lines | Lines of the new version fetched on demand by number range, each with its new and old line number. | Archeology |
| Viewed Mark | `ViewedMark` / `ViewedMarkDomain` | viewed ✓ | The Developer's tick on one file of one Worktree, stored with a fingerprint of the file's folder content; survives restarts. | Archeology |
| Changed Since Viewed | `changed_since_viewed` | changed since viewed | A marked file whose current content fingerprint differs from the marked one: it counts as not viewed until marked again. | Archeology |
| Lines Left | `lines_left` | L lines left | Added + removed lines of listed files that are not viewed. | Archeology |
| Review Page | `ReviewPage` (tui) | 3 Review | Read-only page showing one Worktree's Changes: file list with Viewed Marks, Split / Unified View, folds, search. Opened with alt+3 or `d` on an Agent Tile. | Archeology |
| Worktree Picker | `WorktreePickerDomain` | Pick a worktree to review | Box listing the Current Project's Worktrees (owner, branch, files and lines changed); shows by itself while nothing is reviewed; `w` opens it. | Archeology |
| Split View / Unified View | `ReviewLayoutDomain` | view Split / Unified | Split: old version left, new right, line numbers on both sides (needs ≥ 120 columns). Unified: removed lines above added lines in one column (automatic below 120 columns). | Archeology |
| Fold | `FoldVo` | ⋯ N unchanged lines · enter to expand | One line standing for an unchanged stretch of more than 8 lines between or around changes (3 lines kept next to each change); enter expands it. | Archeology |
| Current Line | `ReviewCursorDomain` | amber bar in the changes margin | The Developer's place in the changes area: moved by j/k and n/N, kept on the same line number across live refresh. | Archeology |
| Terminals Page | `TerminalsPage` | 2 Terminals | Page of the Developer's own Terminals of the Current Project, one tab each; alt+2. | Archeology |
| Terminal | `Shell` / `ShellDomain` (Daemon), tab (window) | terminal / tab | A shell the Developer opened for a Project, in the project folder or one of its Worktrees. Owned by the Daemon: survives the window, ends when its tab is closed, when it exits, when its Project is closed or the Daemon stops. Never an Agent, never guarded. | Archeology |
| Shell | `Shell` | shell | The program a Terminal runs: the Daemon's default shell (`SHELL`, else `/bin/sh`). | Archeology |
| Terminal Place | `worktree_id` (empty = project folder) | project folder / `<owner>` | Where a Terminal starts: the project folder or one Worktree of the same Project. | Archeology |
| Terminal Name | `ShellDomain.Name` | `main`, `auth-worker`, `main (2)` | `main` for the project folder, the Worktree Owner otherwise; the lowest free number from 2 on among the Project's Terminals in the same place. | Archeology |
| Exited Terminal | `ShellStatus` exited | `<name> · exited` | A Terminal whose shell ended by itself; keeps its tab and last screen until closed. | Archeology |
| Caller | `authorization.CallerVo` (`developer` / `agent`) | — | Who a request to the Daemon comes from: an Agent's Call or a Developer's Call. Decided once per request before any feature sees it. | Archeology |
| Agent's Work | process tree of the agent program (`ProcessLineageVo`) | — | The agent program and everything it started (commands, Bridge, Turn Reminder) while the agent has not exited. Terminals are never an agent's work. | Archeology |
| Agent's Call | `CallerKind` agent | — | A request from inside an Agent's Work, or one carrying an Agent Token (or whose origin cannot be read). May use the agent tools, the Health Check and — when it belongs to a known agent — the Subtree Actions on that agent's Agent Subtree. | Archeology |
| Developer's Call | `CallerKind` developer | — | Any other request: the Developer's terminal, the Terminal UI, attach, Terminals. May use every Developer action. | Archeology |
| Developer Only | `authorization.ErrDeveloperOnly` | this action is for the Developer only | Refusal of a Developer action requested by an Agent's Call; nothing changes. | Archeology |
| Agent Subtree | `authorization.ReachDomain` | — | An agent itself and every agent it spawned, transitively (Parent Agent links). A Worktree is in it when it was cut for one of its agents and no live agent outside it works there. | Archeology |
| Subtree Action | subtree procedures (`CallerPolicyDomain`, `AccessVerdict` subtree) | — | A Developer action an agent may do on its own Agent Subtree: stop / see / watch / type into / resize an agent; merge, remove, diff, Changes and Viewed Marks of a Worktree. | Archeology |
| Outside Reach | `authorization.ErrOutsideReach` | this action is for the Developer only, or for an agent on itself and the agents it started | Refusal of a Subtree Action whose target is outside the caller's Agent Subtree; nothing changes and nothing is revealed about the target. | Archeology |
| Cut Worktree | `AgentWorktree.Cut` | — | A Worktree a spawn made for the Sub-agent (not one it was given to share). Only a Cut Worktree can belong to an Agent Subtree. | Archeology |

---

## 2. Actions & Processes

| Business Action | Technical Method | Trigger | Business Impact | Notes |
| :--- | :--- | :--- | :--- | :--- |
| Register a project | `RegisterProject` | User adds a repo | New project with its own context | Path must be a git work tree |
| Open / close a project | `OpenProject` / `CloseProject` | User switches in the rail | Context loaded / frozen | |
| Unregister a project | `UnregisterProject` / `cajex project remove` | User removes a repo | Cajex forgets the Project; the repository is untouched | Refused while the Project is open |
| Start an agent | `StartAgent` | User starts a root agent | Agent process + PTY + token | |
| Spawn a sub-agent | `cajex_spawn_agent` | An agent calls the MCP tool | Child agent in the chosen Agent Workspace (new worktree + branch, a shared worktree, or the project folder), or queued, or refused at max depth | |
| Send a message | `cajex_send_message` | An agent calls the MCP tool | Message lands in the target's inbox | Same project only; rate-limited |
| Read inbox | `cajex_read_inbox` | Agent tool call or hook | Messages marked read | |
| List agents | `cajex_list_agents` | Agent tool call / TUI | Read-only | Scoped to the caller's project |
| Report result | `cajex_report_result` | Sub-agent finishes | Parent notified; worktree becomes merge-ready | |
| Attach to an agent | `AttachUseCase.Attach` / `cajex attach` | User | Live raw terminal of the agent | ctrl+] detaches; agent keeps running |
| Merge a worktree | `WorktreeService.MergeWorktree` / `cajex worktree merge` | User | Dry-run first; clean → one Merged Change on the base branch; conflict → nothing changes, Conflicting Files handed to user | Optional removal after success |
| Diff a worktree | `WorktreeService.DiffWorktree` / `cajex worktree diff` | User | Read-only Diff Summary | Saved work only |
| Remove a worktree (GC) | `RemoveWorktree` | Merge done or agent closed | Worktree + temp branch deleted | |
| Create a worktree | `WorktreeService.CreateWorktree` / `cajex worktree create` | User or (later) spawn | New branch `cajex/<slug>` + checkout from the Base Branch | Refused if the branch exists |
| List worktrees | `WorktreeService.ListWorktrees` / `cajex worktree list` | User / TUI | Read-only, per repository, oldest first | |
| Stop an agent | `StopAgent` | User | Process group terminated | Polite request, forced after 5 s; no-op on an exited agent |
| Watch an agent | `StreamOutput` | Client / `cajex agent logs` | Scrollback replay then live output | Read-only |
| Kill switch | `AgentService.FreezeProjects` / `cajex freeze` | User key `f` / `F` (TUI) or CLI | All agent process groups of one / all projects `SIGSTOP`ped, state preserved; project frozen | Thaw with `ThawProjects` / `cajex thaw` |
| Type into an agent | `SendInput` via `AgentsPage` | User presses enter on a tile | Keys reach the agent until a Leave Key | Only running agents |
| Resize an agent's terminal | `ResizeAgent` | Tile Layout, Zoom or window size changes | The agent redraws for its tile's size | Last resize wins |
| Read a worktree's changes | `ChangeService.ListChanges` / `GetFileChange` / `cajex worktree changes` | Developer (Review page, CLI) | Read-only list or one file's Changed Sections | Project-scoped; never alters the Worktree |
| Fetch unchanged lines | `ChangeService.GetUnchangedLines` / `cajex worktree changes --lines` | Developer expands a fold | Read-only | New-version numbering |
| Mark / unmark viewed | `ChangeService.MarkViewed` / `UnmarkViewed` / `cajex worktree viewed` | Developer | Viewed Mark stored / deleted | Withdrawn automatically when content changes |
| Review a worktree | `ReviewPage` | Developer presses `d` on a tile or picks a Worktree | Its Changes shown, nothing altered | Current Project's Worktrees only |
| Open a terminal | `ShellService.OpenShell` | ctrl+t on the Terminals Page | New shell in the chosen Terminal Place, new current tab, typing | Open Projects only |
| Close a terminal | `ShellService.CloseShell` | ctrl+w | Shell hung up (forced after 2 s), tab removed | Also when the Project closes |
| Type into a terminal | `SendShellInput` via `TerminalsPage` | enter, or arriving on the page | Keys reach the shell until a Leave Key | Running shells only |

---

## 3. Ambiguities & Conflicts

| Ambiguous Term | Meaning in Context A | Meaning in Context B | Resolution |
| :--- | :--- | :--- | :--- |
| Worker | Spec UI: any non-root agent | Spec roles: no `worker` role exists | Use **Sub-agent** for the relationship and **Role** for its purpose; drop "Worker" in code |
| Session | Claude Code session inside an agent | herdr / tmux terminal session | Avoid "session" in Cajex domain code; say **Agent** for the process |
| Merge | Git merge of branches | "Merge Ready" report status | **Merge** = the git action; **Result Report** = the readiness signal |
| Project | Cajex registered project | Go module / proto package | **Project** only means a registered repo in domain code |
| Workspace | herdr / IDE layout concept | Spec "Workspace Canvas" UI area | Not a domain term; UI-only word |

---

## 4. External & Enum Mapping

| Category | Code Value / Key | Domain Label | Description |
| :--- | :--- | :--- | :--- |
| Agent Status | `starting` | Starting | Process launching |
| Agent Status | `running` | RUN | Process alive and working |
| Agent Status | `idle` | WAIT | Alive, waiting for input |
| Agent Status | `queued` | Queued | Waiting in the spawn queue |
| Agent Status | `frozen` | Frozen | Stopped by kill switch (`SIGSTOP`) |
| Exit Reason | `start_failed` | could not start | A queued Sub-agent whose program could not be started |
| Agent Status | `exited` | Exited | Process ended |
| Agent Role | `architect` / `coder` / `reviewer` / `tester` / `researcher` | Role | Spawn templates |
| Guardrail | `max_spawn_depth = 2` | Max depth | Root → sub-agent → helper |
| Guardrail | `project_concurrency = 6` | Concurrency cap | Active agents per project |
| Guardrail | `message_rate = 20/min` | Message rate limit | Cross-agent messages per project per minute |
| Env var | `CAJEX_AGENT_TOKEN` | Agent token | Injected into every agent process |
| Path | `.worktrees/<agent_id>` | Worktree path | Auto-excluded via `.git/info/exclude` |
| Branch | `cajex/<agent-slug>` | Agent branch | Created per worktree |

---

## Notes

All 18 nouns are `Archeology`: derived from the spec, not yet confirmed with the domain expert (the owner).
