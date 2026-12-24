# 📔 Ubiquitous Language Map

**Project:** Cajex
**Bounded Context:** Local multi-project agent orchestration (control plane Daemon + clients)
**Maintainer:** the Cajex agents (the owner delegated all wording and terminology decisions to them on 2026-12-10)
**Last Updated:** 2026-12-24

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
| Project | `project.Project` / `ProjectDomain` / `ProjectDto` | Project | Any local folder registered with Cajex (its Project Folder), holding none, one or many Project Repositories. Identified by `project_id`. The collaboration boundary: agents of one Project spawn, list and message one another whichever repository each works in; nothing crosses to another Project. | Confirmed |
| Top Folder | `Project.RootPath` (`root_path`) | Folder | Retired by Folder Projects: a Project is no longer widened to a repository's top folder. See **Project Folder**; `root_path` now holds the Project Folder (for a Project registered before, the same folder). | To Be Deleted |
| Display Name | `Project.Name` | Name | Short unique name of a Project; defaults to the Project Folder's own name. It names the Project's folder in the Worktree Home, so it may not hold `/` or `\` nor be `.` or `..`. Commands accept it in place of the identifier. | Confirmed |
| Project Context | `ProjectContextDomain` in `ProjectContextRegistry` | — | The isolated runtime space of one open Project. Everything the Daemon holds for a Project (agents, worktrees, Terminals, Inbox) is scoped by its `project_id`; nothing crosses from one Project Context to another. | Confirmed |
| Open / Closed Project | `ProjectContextRegistry` | open / closed | A Project is open while it has a Project Context. Open state lives only in the running Daemon: every Project is closed after a restart. Closing a Project ends its Terminals. | Confirmed |
| Current Project | `window.WindowDomain` current project (`tui/window`) | `<name> ▾` | The one Project every Page shows; nothing of another Project appears. Chosen in the Project Switcher. | Confirmed |
| Project Folder | `Project.RootPath` (`root_path`), `project.ProjectFolderDomain` | Folder | Any existing folder the Developer registers as a Project, kept exactly as chosen with links resolved (never widened to a repository's top folder). No Project Folder is, holds or lies inside another, compared by whole path segments (`workspace-v2` is apart from `workspace`). Opening a Project needs only its folder to exist. | Confirmed |
| Project Repository | `ProjectUseCase.Repositories` / `ProjectRepositoryDto` (`ListProjectRepositories`, `cajex project repos`) | repo | A repository found by itself inside a Project Folder, searched on every call (so one created after registration is found): the one repository holding the Project Folder, else every repository below it at any depth. Hidden folders, `node_modules`, `bower_components`, `vendor`, `venv`, `__pycache__`, `target`, `Pods`, the Worktree Home and links are not searched; no search goes inside a repository already found; a linked worktree is never one. | Confirmed |
| Repository Place | `ProjectRepositoryDto.Place`, `WorktreeDto.RepositoryPlace`, `TeamAgent.repository` | repo name (`backend`, `services/api`) | A Project Repository's folder relative to the Project Folder; how the Developer and agents name it. The repository at or holding the Project Folder has place `.` (not shown in the window). | Confirmed |
| Place (spawn) | `place` on `cajex_spawn_agent`, `ProjectUseCase.Locate` / `ProjectPlaceDto` | — | A folder inside the Project (relative to the Project Folder, or absolute) a new worktree is cut from: its repository, with the new agent starting in the matching folder inside the worktree. Default: where the spawner works. Refused outside the Project (links followed), inside the Worktree Home, in no repository the Project lists (a hidden, dependency or nested repository or a linked worktree is none), or in a Project with no repository. | Confirmed |

### Agents

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Agent | `agent.Agent` / `AgentDomain` / `AgentDto` | Agent | One Agent Program running in a Daemon-owned PTY, in its own process group, on behalf of exactly one Project for its whole life. Its program, model and Permission Level are recorded for its whole life. | Confirmed |
| Root Agent | `Agent` with `spawn_depth = 0` | `root` (tile title) | An agent the Developer started (`cajex agent start`, `s` on the Agents Page), not spawned by another agent. Never waits in the Spawn Queue but counts toward the Concurrency Cap. | Confirmed |
| Sub-agent | `Agent` with `parent_agent_id` set | — | An agent spawned by another agent of the same Project through `cajex_spawn_agent`. | Confirmed |
| Parent Agent | `parent_agent_id` | — | The agent that spawned a Sub-agent; receives its Result Report. | Confirmed |
| Board | `agent.Board` / `BoardDomain` / `BoardDto` (`ListBoards`, `cajex board`) | board | A named group of agents inside one Project, for one piece of work. Every agent is on exactly one Board for its whole life (`Agent.BoardID`). Name rules as the Display Name; compared without surrounding spaces and letter case; unique among a Project's open Boards. Grants nothing and is tied to no worktree. Kept after closing so closed agents still name it. | Archeology |
| Main Board | — (retired 2026-12-14) | — | Retired: Boards are flat. A Project may have no Board and any Board can be closed. An agent started on the former Main Board has `BoardID ""`: it is on no Board, shown on no tab and never resumed. A Root Agent must name a Board. | Retired |
| Board Tab | `tui/agents.BoardTabsDomain` / `BoardTabVo` | `<name> N` · `<name> ✓` | One tab per open Board in a row under the top bar of the Agents Page, in opening order; shows the Board's Live Agent count (✓ once it has agents and all ended) and the warning colour when one is frozen or failed (non-zero exit by itself, start failed, interrupted by restart). | Archeology |
| Spawn Depth | `spawn_depth` | Depth | Distance from the Root Agent (root = 0). | Confirmed |
| Agent Role | `orchestrator.AgentRole` (`role`) | Role | The purpose the spawner gives a Sub-agent: `architect`, `coder`, `reviewer`, `tester`, `researcher`. Recorded and listed; it does not change what the agent program runs. | Confirmed |
| Agent Status | `agent.AgentStatus` | START / RUN / QUEUE #n / FROZEN / EXIT n | Lifecycle state of an agent (values in §4). | Confirmed |
| Live Agent | `AgentStatus` starting, running or frozen | — | An agent whose program has started and not ended. Queued and exited agents are not live. | Confirmed |
| Exit Code | `exit_code` | EXIT n | How an exited agent's program ended: its own code, or 128 + signal number when ended by a signal (stop: 143, forced: 137). Absent when interrupted by restart or never started. | Confirmed |
| Exit Reason | `agent.ExitReason` | — | Why an agent is exited (values in §4). | Confirmed |
| Scrollback | `ScrollbackDomain` | ↑ N lines back | Ring buffer of an agent's (or Terminal's) recent output kept by the Daemon so clients can join late; the mouse wheel scrolls a screen back through it. After an agent ends, only the 20 most recently ended agents keep theirs (`EndedOutputsDomain`); an older one replays empty, as after a restart. | Confirmed |
| Watcher | `agent.WatchDomain` | — | A client following an agent's or Terminal's output: the Scrollback first, then live output, until it ends or leaves. Many per agent; watchers never keep an agent alive; one that falls behind is disconnected. | Confirmed |
| Spawn Settings | `SpawnSettingsDomain` (`--spawn-program`, `--spawn-args`) | — | Replaced on 2026-12-11 by the Agent Program settings (`AgentProgramSettingsDomain`: `--default-program`, `--program-path`, `--program-arguments`, `--program-models`, `--highest-permission-level`). | To Be Deleted |
| Allowed Models | `AgentProgramSettingsDomain.AllowedModels` (`--program-models <program>=<m1,m2>`, `CAJEX_PROGRAM_MODELS_<PROGRAM>`) | model | Models a spawner may name for a Sub-agent on that Agent Program (`model` on `cajex_spawn_agent`). Default none: every model may be named. A list set by the Developer limits the choice ("model <m> is not allowed for <Program>; allowed: …"). A chosen model replaces any model the program's extra options name, for that Sub-agent only; recorded and shown in the team list. | Confirmed |
| Reported Models | `agentprogram.ModelsReportDto`, `ProgramReportUseCase.Look` / `LookAfresh` (`models` in `cajex_list_programs`) | models | The models an Agent Program itself says it can run, passed on unchanged. Cajex keeps no list of its own and judges no name. A program that cannot list them is shown so. Reused for at most 1 hour unless a fresh look is asked for. | Confirmed |
| Allowance | `agentprogram.AllowanceVo` / `AllowanceLimitVo` (`allowance` in `cajex_list_programs`, `ReportAllowance`) | allowance left | How much of its usage limit an Agent Program's account has left, per limit, and when it resets. Unknown when it cannot be learned; always carries its age. Reused for at most 1 minute unless a fresh look is asked for; Claude Code's is the last figure learned from a running agent. | Confirmed |
| Agent Program | `agentprogram.AgentProgramKind` (`claude-code`, `codex`, `opencode`, `junie`, `antigravity`); capability table `AgentProgramCapabilitiesVo`; one `IAgentProgramProxy` per program | Claude Code · Codex · OpenCode · Junie · Antigravity | One of the five supported coding-agent programs an agent runs. Each has its own settings (where it is, extra options, Allowed Models). Any other program is refused as an agent. | Confirmed |
| Default Agent Program | `AgentProgramSettingsDomain.DefaultProgram` (`--default-program`, `CAJEX_DEFAULT_PROGRAM`) | default | The Agent Program a Sub-agent runs when its spawner names none, chosen by the Developer at Daemon start; Claude Code when not chosen. | Confirmed |
| Installed (Agent Program) | `AgentProgramUseCase` + `IExecutableLocatorProxy` (`--program-path <program>=<place>`, `CAJEX_PROGRAM_PATH_<PROGRAM>`) | installed · not installed | An Agent Program is installed when found under its usual name or at the place the Developer pointed to for it. Only installed ones can run. | Confirmed |
| Permission Level | `agentprogram.PermissionLevel` (`ask_every_time`, `approve_edits`, `auto`, `approve_everything`; `permission_level`) | ask every time · approve edits · auto · approve everything | How freely an agent acts without asking, ordered lowest to highest. Default Auto. Cajex turns it into what each Agent Program needs. | Confirmed |
| Highest Permission Level | `AgentProgramSettingsDomain.HighestLevel` (`--highest-permission-level`, `CAJEX_HIGHEST_PERMISSION_LEVEL`) | — | The highest Permission Level a spawner may give a Sub-agent, chosen by the Developer at Daemon start; Auto when not chosen. A spawner can also never give more than its own level. Root Agents are not limited by it. | Confirmed |
| Degraded Agent | `receives_turn_reminders = false` on `Agent` / `TeamAgent` (capability `ReceivesTurnReminders`) | no turn reminder | An agent whose Agent Program cannot receive Turn Reminders: still in the team, marked in the team list and on its tile; it sees messages only by reading its Inbox. | Confirmed |
| Unsupported Program (history) | `unsupported_program` on `Agent`; derived in `agent.Agent.ToDomain` from a record with no program | unsupported program | An ended agent recorded before this change that ran a program now refused: still listed with its program name and this mark; cannot be started again. | Confirmed |
| Folder Trust | each `IAgentProgramProxy` (`--folder-trust on\|off`, `CAJEX_FOLDER_TRUST`) | — | Before an agent starts in a folder, the Daemon marks exactly that folder trusted for every Agent Program that asks: Claude Code (`.claude.json`, backup `.claude.json.cajex-backup`), Antigravity (`trustedWorkspaces` in `~/.gemini/antigravity-cli/settings.json`, backup kept), Codex (`-c projects=…`, that run only), Junie (`--trust-project`, that run only). A folder already trusted, or a missing or unreadable file, is left alone and only warned about. On by default. OpenCode never asks. | Confirmed |
| Program Session | `program_session_id` on `Agent` (fixed by the program's `IAgentProgramProxy` at launch for Claude Code and OpenCode, then replaced by every newer Session Report) | — | The conversation of its Agent Program an agent is having now; the last one the program reported (or the one fixed at launch when none was reported). A resume continues it. Never shown in the Terminal UI. | Archeology |
| Resumable (Agent Program) | `AgentProgramCapabilitiesVo.Resumable` | — | An Agent Program Cajex can return to a conversation of: every supported program — Claude Code, OpenCode, Antigravity, Codex and Junie (each reports its Program Session through a Session Report). The flag stays so a program added later can join without it. | Archeology |
| Session Report | `OrchestratorService.ReportProgramSession` / `cajex agent report-session --hook-protocol <program>` / `AgentUseCase.RecordProgramSession` | — | The agent's program telling the Daemon, from a hook Cajex installed with the launch and with the agent's own Agent Token, which Program Session it is in now; carries a growing `sequence`, so an older report never replaces a newer one. Only for a live agent, only about itself. | Archeology |
| Resumable Agent | `resumable` on `Agent` (derived in `AgentDomain.IsResumable`) | resumable · cannot be resumed | An exited agent ended by the restart or by the Daemon stop, of a Resumable Agent Program, with a Program Session. The Developer resumes it with its whole Project (Resume a Project): same id, name, folder, role, parent, Spawn Depth, program, model and level; new Launch Files and Agent Token; task not given again. Skipped (reported) when its folder is gone. | Archeology |
| Launch Files | each `IAgentProgramProxy` → `<home>/agents/<agent_id>/` | — | Owner-only per-agent files written at start (Claude Code: Bridge, Turn Reminder and Session Report hooks; Junie: Bridge and a `junie-config.json` with the Session Report hook, read through `--config-location`; OpenCode: Bridge, permission rules, model and the `opencode-plugin/` folder with Cajex's plugin: Session Report, Turn Reminder and Agent Wake; Codex: the socket and log of its own server), some holding the Agent Token; removed when the agent ends or is found interrupted. | Confirmed |

### Agent Workspace and worktrees

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Agent Workspace | `orchestrator.AgentWorkspace` (`workspace` on `cajex_spawn_agent`, `--workspace`) | new_worktree / shared_worktree / project_folder | Where a spawned Sub-agent works, chosen by the spawner (values in §4). Default `new_worktree`. `base_branch` is refused outside `new_worktree`, `share_with_agent_id` outside `shared_worktree`; a `shared_worktree` spawn is refused when that agent's worktree no longer exists. | Confirmed |
| Working Directory | `working_directory` (spawn answer) | — | The folder a spawned agent runs in: its own worktree (or the folder inside it matching the place named), the shared worktree, or the Project Folder. | Confirmed |
| Worktree | `worktree.Worktree` / `WorktreeDomain` / `WorktreeDto` | worktree | A git worktree of one Project Repository, kept under the Worktree Home at `<Project>/<Repository Place>/<branch>`, on a Started or Taken-over Branch. Records its Project, Repository Place and Branch Origin. Cut for one agent; other agents of the same Project may share it. Stopping or exiting an agent never removes a worktree; a worktree cannot be removed while an agent works in it. Worktrees made before Folder Projects stay at `<repository>/.worktrees/<worktree_id>` and are adopted by their Project at Daemon start. | Confirmed |
| Agent's Worktree Link | `orchestrator.AgentWorktree` | — | Record tying an agent to the worktree it works in; several agents may link to one worktree. A failed spawn removes a worktree only if that spawn cut it. | Confirmed |
| Worktree Owner | `owner_name` | Owner | Who a Worktree was cut for (for a spawn: the new agent's name). With no branch named, its slug makes up the branch `cajex/<slug>`. | Confirmed |
| Worktree Identifier | `worktree_id` | — | `wt-` + 8 lower-case hex characters. Independent of `agent_id` and of the folder. | Confirmed |
| Base Branch | `base_branch` | Base | The branch a worktree was cut from (default: the spawner's branch when it works in a worktree of the same repository, else the branch the repository is on; a Taken-over Branch records one too) and the merge target. If it is deleted, the worktree falls back to the branch that one was cut from, up the recorded worktrees, then to the repository's Default Branch; the corrected base is stored. Removing a worktree re-points worktrees cut from its branch to its own base. | Confirmed |
| Default Branch | `BaseLineageDomain` fallback | — | The repository's main line: `origin/HEAD`, else `main`, else `master`, else the branch checked out in the repository's own folder. | Confirmed |
| Private Ignore List | `.git/info/exclude` | — | Retired by Folder Projects: worktrees are kept under the Worktree Home, so Cajex writes nothing to a repository's ignore list any more (`ExcludeListDomain` is gone). | To Be Deleted |
| Worktree Clean-up | `WorktreeGarbageCollectionJob` (`--worktree-cleanup-interval`) | — | Background job (default every 10 minutes, 0 turns it off) for worktrees whose folder vanished, visiting every repository with a recorded worktree: skips a repository it cannot reach; a worktree on a Taken-over Branch is forgotten and its branch kept; one on a Started Branch is forgotten **with its branch** only when its work is already on the Base Branch (judged by content, so squash-merged work counts), and kept otherwise. Never deletes a branch no worktree owns, whatever its name (the reclaim of unowned `cajex/` branches was dropped with Folder Projects). Runs `git worktree prune`. | Confirmed |
| Worktree In Use | `worktree.ErrWorktreeInUse` / `IAgentPresenceReader.NamesWorkingIn` | worktree is in use by an agent: <names> | A worktree some agent that has not exited was started in (its folder or a folder inside it). Removing it — even forced — and merging it with removal are refused, naming the agents; merging without removal is allowed. | Confirmed |
| Removal Request | `worktree.RemovalRequestUseCase` / `RemovalRequestDto` (`ListRemovalRequests`, `AnswerRemovalRequest`) | Remove worktree? | An agent's wish to remove a worktree of its Project, waiting at most 5 minutes (Removal Patience) for the Developer's answer in the window. Only the Developer lists and answers it; kept in memory. | Confirmed |
| Removal Loss | `worktree.RemovalLossVo` | Lost: … | What removing a worktree loses: uncommitted files and, with a Started Branch, commits its Base Branch does not contain. An approval holds only for the loss it showed. | Confirmed |
| Merged Change | `MergeResultDto.MergedCommitID` | `merged <wt> into <base> as <id>` | The single new change a successful merge adds on top of the Base Branch's latest change (one parent). Message given by the Developer or `Merge work of <owner> (<branch>)`. Merging is refused while the worktree has uncommitted changes. | Confirmed |
| Conflicting Files | `MergeTreeVo.ConflictingPaths` | `conflict: nothing was merged` | Files both the Base Branch and the worktree changed incompatibly; a conflicting merge changes nothing and lists them for the Developer. | Confirmed |
| Open Folder (of a branch) | `IWorktreeProxy.CheckoutOfBranch` | — | A folder (the repository's own folder or a worktree) whose current branch is the Base Branch. A merge keeps it in step and refuses if it has unsaved edits to tracked files. | Confirmed |
| Diff Summary | `worktree.FileChangeDto` (`DiffWorktree`) | `cajex worktree diff` | Per-file lines added / removed by a worktree's committed work since it left its Base Branch. Not what the Agent Tile counts. | Confirmed |
| Change Counts | `worktree.DiffStatsDto` | — (in the Result Report) | Files changed, lines added, lines removed in a worktree against its Split-off Point (committed, uncommitted and new files). A shared worktree's counts include every sharer's work; an agent in the project folder, or whose worktree was removed, reports zero; counts that cannot be taken are reported as unavailable. | Confirmed |
| Worktree Home | `worktree.WorktreeHomeDomain`, `daemon.HomeDomain.WorktreeHome` (`--worktree-home`, `CAJEX_WORKTREE_HOME`) | — | The one place new worktrees are kept: `<Cajex Home>/worktrees` (owner-only) by default, or a place the Developer chooses when starting the Daemon. Sorted as `<Project>/<Repository Place>/<branch>`; a branch name that would lead out of its repository's folder there is refused. Nothing is added inside the user's repositories. Worktrees made elsewhere earlier stay where they are. Never searched for repositories, and no place to cut a worktree from. | Confirmed |
| Branch Origin | `worktree.BranchOrigin` (`branch_origin`: `started` / `taken_over`) | — | Whether Cajex started a worktree's branch or took it over, decided by `BranchPlanDomain`. A record made before origins were kept reads as started (Cajex then only ever started branches). | Confirmed |
| Started Branch | `BranchOriginStarted`, `WorktreeDomain.OwnsBranch` | — | A branch Cajex itself started for a worktree (named by the caller and missing, or made up under `cajex/`), from the Base Branch. Only a Started Branch is ever deleted: by removing its worktree (also after a merge with removal, or a failed spawn) or by Worktree Clean-up. | Confirmed |
| Taken-over Branch | `BranchOriginTakenOver` | — | A branch that already existed when a worktree was asked for on it: one on this machine is checked out as it is; one only on the shared remote becomes a local branch following it. Refused while in use in another folder, naming it. Removing the worktree or Worktree Clean-up never deletes it, even one named under `cajex/`. | Confirmed |

### Agent tools, tokens and messages

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Bridge | `cajex mcp` (`orchestrator` MCP delivery) | cajex-orchestrator | The stdio MCP server every agent loads; forwards each agent-tool call to the Daemon with the caller's Agent Token. | Confirmed |
| Agent Tools | `OrchestratorService` / `cajex_spawn_agent`, `cajex_list_agents`, `cajex_send_message`, `cajex_read_inbox`, `cajex_report_result`, `cajex_list_programs`, `cajex_get_agent`, `cajex_type_to_agent`; and over Subtree Actions `cajex_stop_agent`, `cajex_diff_worktree`, `cajex_mark_viewed`, `cajex_merge_worktree`, `cajex_remove_worktree`, `cajex_list_boards`, `cajex_close_board` | — | The Daemon actions every agent may use, besides the Health Check and the Subtree Actions on its own Agent Subtree. Each needs a valid Agent Token; the Project always comes from the token. `cajex orchestrator …` and `cajex inbox` are the command-line forms. | Confirmed |
| Agent Token | `AgentTokenClaimsVo` signed by `AgentTokenKeyDomain`; env `CAJEX_AGENT_TOKEN` | — | HMAC-signed credential binding `(project_id, agent_id, spawn_depth, expiry)`, injected into the agent. Lifecycle: issued at start; accepted only while its agent is not exited (queued, starting, running, frozen) and only for its own agent when used from inside an Agent's Work; refused once the agent exits, is stopped or is found interrupted; 7 days is the outer limit. Every refusal reads "missing or invalid". | Confirmed |
| Agent Token Secret | `<home>/agent-token.key` | — | Owner-only random secret in the Cajex Home that signs every Agent Token. | Confirmed |
| Message | `orchestrator.Message` / `MessageDomain` (kind `request`, `reply` or `note`) | message | What one agent sends to another agent **of the same Project**: a Request, a Reply or a Note. Cross-project delivery is impossible: the target is looked up inside the sender's Project. | Confirmed |
| Inbox | `ReadInbox` over unread `Message` rows | — | Per-agent unread Messages and Result Reports, pulled with `cajex_read_inbox` / `cajex inbox` (which mark them read). A hook hands them out at the beginning and the end of a turn. Nothing is pushed into an agent's terminal; an idle agent is woken by an Agent Wake. | Confirmed |
| Turn Reminder | `cajex inbox --hook-protocol <claude-code\|codex\|antigravity\|opencode>` (Claude Code and Codex `UserPromptSubmit`/`Stop`, Antigravity `PreInvocation`/`Stop` hooks, Cajex's OpenCode plugin); `TurnMoment` | — | Shows the agent its unread messages when a turn starts or when it is about to stop (then it does not stop; a Note alone does not keep it going), and marks them read. Also tells the Daemon when the agent works and when it is idle. Antigravity is reminded at a turn's first model call and never at a stop a Stop hook itself caused. Not given to a Degraded Agent. | Confirmed |
| Result Report | `ResultReportDomain` (message kind `result_report`) | report | A Sub-agent's declaration that its task is finished, with a summary and Change Counts, delivered to its Parent Agent's Inbox. Never counts toward the Message Rate Limit. | Confirmed |
| Task | `Agent.Task` | task | The work a Sub-agent was given when it was spawned; a Root Agent has none. | Archeology |
| Quiet | `agent.QuietDomain`, `AgentScreenDomain` (`quiet_seconds` in `cajex_get_agent`) | quiet for N | An agent whose screen content has not changed for a while. A moving timer or animation is activity; a blinking cursor or the same content drawn again is not. Says nothing about the cause. | Confirmed |
| Quiet Notice | `orchestrator.QuietNoticeDomain`, `job.QuietNoticeJob` (message kind `quiet_notice`, `--quiet-time`) | quiet notice | A note Cajex puts in the Parent Agent's Inbox when a Sub-agent that owes a Result Report has been Quiet for the Quiet Time (default 2 minutes) or ended by itself, with its recent output. Once per quiet spell; never counts toward the Message Rate Limit. | Confirmed |
| Agent Wake | `AgentWakeUseCase`, `AgentWakeDomain`, `IAgentWakeProxy` | cannot be woken · not yet tried | Cajex makes an idle agent work on what is unread in its Inbox. Caused by a Request, a Reply to a Request, a Result Report or a Quiet Notice from the same Project; never disturbs an agent that works or waits for the Developer. On by default. For Claude Code, Antigravity, Codex (not yet tried) and OpenCode. | Confirmed |
| Request | `MessageKind` `request` | request | A Message whose receiver has to do something. The kind of every Message whose sender says nothing else. Wakes an idle receiver; from its Parent Agent it makes a Sub-agent owe a Result Report again. | Confirmed |
| Reply | `MessageKind` `reply`, `ReplyToMessageID` | reply | A Message that answers something its sender received. Wakes the receiver only when it answers a Request, so conversations end by themselves. | Confirmed |
| Note | `MessageKind` `note` | note | A Message for information only. Wakes nobody; seen the next time the receiver works. | Confirmed |
| Messages View | `MessagesDomain` (`v` on the Agents Page) / `cajex messages` | Messages | The Developer's read-only list of a Project's Messages and Result Reports; never marks them read. | Confirmed |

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
| Subtree Action | `subtreeProcedures` (`cmd/cajex/daemon.go`), `AccessSubtree` | — | A Developer Action an agent may do on its own Agent Subtree: get, list, stop, watch, type into and resize an agent; merge and diff a Worktree (removing one is a Removal Request, for any Worktree of its Project); read its Changes and set Viewed Marks. Not for a program the Daemon runs. | Confirmed |
| Outside Reach | `authorization.ErrOutsideReach` (Connect `permission_denied`) | this action is for the Developer only, or for an agent on itself and the agents it started | Refusal of a Subtree Action whose target is outside the caller's Agent Subtree; nothing changes and an unknown target reads the same. | Confirmed |
| Cut Worktree | `orchestrator.AgentWorktree.CreatedForAgent`, `authorization.CutWorktreeVo` | — | A Worktree a spawn made for its Sub-agent (not one it was given to share). Only a Cut Worktree can belong to an Agent Subtree. | Confirmed |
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
| Daemon | `cajex daemon start\|stop` (process: hidden `cajex daemon serve`) | daemon | The local control plane process; owns every Project Context, agent, worktree and Terminal. Runs in the background, detached from any terminal in a session of its own (so it leads its own process group). | Confirmed |
| Daemon Start | `daemon.DaemonControlUseCase.Start` / `cajex daemon start`, `cajex tui` | started · already running | Starting the Daemon detached and waiting until it answers a Health Check; a running Daemon is reported, never doubled. | Confirmed |
| Daemon Stop | `DaemonService.StopDaemon` / `cajex daemon stop` | stopped · not running | The Developer asking the Daemon to stop gracefully: agents and Terminals stop, then serving, then the record store. Developer only. | Confirmed |
| Daemon Log | `HomeDomain.LogPath()` (`<home>/daemon.log`, `daemon.log.1`) | log | The owner-only file the background Daemon writes its output to; rotated at a start when 10 MiB or larger. | Confirmed |
| Cajex Home | `daemon.HomeDomain` (`--home` > `CAJEX_HOME` > `~/.cajex`) | — | The owner-only folder holding one Daemon's socket, lock, record store, Agent Token Secret, Launch Files and disposable change snapshots (`snapshots/`, wiped at start and removed on stop). At most one Daemon runs per Cajex Home. | Confirmed |
| Health Check | `HealthService.Check` | — | A client asking whether the Daemon is alive; the answer is `serving` plus the Daemon's version and process id (Daemon Start uses it to tell its own Daemon from one started at the same time). Open to every Caller. | Confirmed |

### Terminal UI

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Terminal UI | `tui.Model` / `cajex tui` | — | The full-screen terminal window that shows and drives everything the Daemon holds. A Developer's client of the Daemon only. | Confirmed |
| Page | `tui.IPage` | 1 Agents · 2 Terminals · 3 Review | One full screen of the Terminal UI, switched with alt+1-3 (opt+1-3 on macOS) or a click on its tab. Opens on the Agents Page. | Confirmed |
| Project Switcher | `ProjectSwitcherDomain` | Projects (ctrl+p) | Searchable pop-up listing every Project; choosing one makes it the Current Project (opening it if closed); also offers Add project. | Confirmed |
| Command Palette | `PaletteDomain` | Cajex Everywhere (ctrl+k) | Pop-up listing every Terminal UI action by name, filtered as the Developer types. | Confirmed |
| Live Agent Count | `window.WindowDomain.LiveAgentCount` | ● daemon · N live | Number of the Current Project's Live Agents, on the top bar. | Confirmed |
| Agents Page | `AgentsPage` | 1 Agents | Page showing every agent of the Current Project live, each in an Agent Tile, arranged by the Tile Layout. | Confirmed |
| Agent Tile | `screen.TerminalScreenDomain` + tile view (`tui/agents`) | tile | Bordered area showing one agent's live screen; title: status dot, name, status word, Repository Place (none for `.` or an agent in no repository), branch, `+N −M` (line totals of the worktree's Changes, range All: committed, uncommitted and new files, the same numbers the Review Page shows; refreshed every few seconds), `root` label. The agent's terminal is sized to the tile's inside. | Confirmed |
| Tile Layout | `TileLayoutDomain` | — | Automatic arrangement by hierarchy: one group per Root Agent side by side; the root takes the left (one group) or top (several groups) half, the agents it started share the rest. One blank column between tiles side by side. Minimum tile 60 columns × 12 rows. The focused agent always has a tile. | Confirmed |
| Agent Switcher | `AgentSwitcherDomain` | Agents (opt+0 / alt+0) | Pop-up listing the agents of every Board of the Current Project as a tree of who started whom; the chosen one takes the focused tile. | Confirmed |
| Overflow Strip | — (retired 2026-12-24) | — | Retired: agents without a tile were named in one line below the tiles. Use **Agent Switcher**. | To Be Deleted |
| Zoom | `TileLayoutDomain` zoom | ZOOMED · N more · z to restore | The focused tile fills the whole Page; `z` toggles. | Confirmed |
| Typing (into an agent or Terminal) | `FocusTyping` | TYPING · ctrl+g to leave | Focus state in which every key goes to one agent or Terminal, except the page keys and the Leave Keys. Shift+Enter and Option+Enter send a newline. | Confirmed |
| Leave Key | `KeyScopeDomain.IsLeaveKey` (tui) / `KeystrokeFilterDomain`, `ControlSequenceVo.IsDetachKey` (attach) | ctrl+g, ctrl+] | Key that leaves Typing (ctrl+g or ctrl+]) or ends `cajex attach` (ctrl+], byte `0x1d`) and leaves the agent running; recognised as the plain control character, the kitty keyboard form and the xterm modifyOtherKeys form. | Confirmed |
| Finished Tile | tile of an exited agent | EXIT n | The dimmed tile an ended agent keeps, with its last screen, until the Developer closes it with `x`. An agent that somebody other than this window's Developer stopped has none. | Confirmed |
| Key Hints | `KeyHintVo` | bottom line / `?` | The keys that work where focus is, plus the global keys; the bottom line shows them, `?` the full list. | Confirmed |
| Text Selection | `TextSelectionDomain` | copied N characters | A drag with the left button inside one agent tile, Terminal or the Review changes; released, the text is copied with OSC 52. Over a program that asked for mouse reports the drag goes to it; Shift+drag selects anyway. | Confirmed |
| Attached Client | `attach.AttachUseCase` / `cajex attach` | — | A terminal connected to an agent in raw mode: Scrollback replay then live output, keystrokes and window size forwarded. Many per agent; leaving never stops the agent. | Confirmed |

### Review

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Changes | `change.ChangeUseCase` (`ChangeService`) | Changes | What a worktree changed: its changed files (kind, counts, flags) and, per file, its Changed Sections. Read-only; reflects the worktree folder at the moment of asking. | Confirmed |
| Split-off Point | merge-base of the branch and the Base Branch | — | The latest change a worktree's branch and its Base Branch share; computed on every read so later Base Branch work never shows. | Confirmed |
| Range (of Changes) | `ChangeRange` | range All / Committed / Uncommitted | Which part of a worktree's work is shown (values in §4). | Confirmed |
| Kind of Change | `ChangeKind` + binary flag | A / M / D / R / B | How a file changed. A renamed file keeps old and new path and may also have content changes (one entry). Binary files carry old/new size and no lines. | Confirmed |
| Changed Section | `FileDiffDomain` hunk → `ChangedSectionDto` | — | A run of removed / added lines with up to 3 unchanged lines before and after; changes ≤ 6 unchanged lines apart share one section. Removed lines have an old number, added lines a new number, unchanged lines both. | Confirmed |
| Changed Words | `ChangedRunDomain.MarkChangedWords` / `ChangedWordsDomain` | strong band | Byte ranges inside a removed / added line that differ from its paired version. Lines pair when shared visible characters are ≥ half of both lines' visible characters. | Confirmed |
| Whitespace Only | `whitespace_only` | whitespace only | A changed text file all of whose changes are spaces, tabs or carriage returns. Still listed (0/0) when whitespace is ignored (`i`). | Confirmed |
| Large File | `large` | large · confirm to open | A text file with more than 5000 added + removed lines; its lines are returned only when asked for explicitly. | Confirmed |
| Unchanged Lines | `GetUnchangedLines` | ⋯ N unchanged lines | Lines of the new version fetched on demand by number range, each with its new and old line number. | Confirmed |
| Viewed Mark | `change.ViewedMark` / `ViewedMarkDomain` | ✓ viewed (v) / viewed by <agent> | A tick on one file of one worktree, stored with a fingerprint of the file's content; survives restarts. Set by the Developer, or by an agent on its Agent Subtree's worktrees and then shown with its name; the Developer's mark wins; only the Developer's marks count toward the viewed count and Lines Left. | Confirmed |
| Changed Since Viewed | `changed_since_viewed` | changed since viewed | A marked file whose content fingerprint changed: it counts as not viewed until marked again. | Confirmed |
| Lines Left | `lines_left` | L lines left | Added + removed lines of listed files that are not viewed. | Confirmed |
| Review Page | `ReviewPage` | 3 Review | Read-only page showing one worktree's Changes: file list with Viewed Marks, Split / Unified View, Folds, search over every line of the open file (a match inside a Fold opens it when jumped to). Opened with alt+3 or `d` on an Agent Tile. | Confirmed |
| Worktree Picker | `WorktreePickerDomain` | Pick a worktree to review | Box listing the Current Project's worktrees grouped under Repository Place headings (owner, branch, files and lines changed; no headings when every worktree is of the repository at `.`); shows by itself while nothing is reviewed; `w` opens it. Reviewing (`d`) an agent known to work in no repository says "this agent works in no repository". | Confirmed |
| Split View / Unified View | `ReviewSettingsDomain.IsSplit` | s split/unified | Split: old version left, new right, line numbers on both sides (needs ≥ 120 columns). Unified: removed lines above added lines in one column (automatic below 120 columns). | Confirmed |
| Fold | `FoldVo` | ⋯ N unchanged lines · enter to expand | One line standing for an unchanged stretch of more than 8 lines between or around changes (3 lines kept next to each change); enter expands it. | Confirmed |
| Current Line | `ReviewCursorDomain` | amber bar in the changes margin | The Developer's place in the changes: moved by j/k and n/N, kept on the same line number across live refresh. | Confirmed |

### Terminals

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Terminals Page | `TerminalsPage` | 2 Terminals | Page of the Developer's own Terminals of the Current Project, one tab each (a tab may hold a Terminal Split). Opens in navigation; `[ ]` switch tabs as on the Agents Page. | Confirmed |
| Terminal | `shell.ShellDomain` / `ShellDto` (Daemon), tab (window) | terminal / tab | A shell the Developer opened for an open Project, in its Project Folder, a Project Repository's folder, or one of its worktrees. Owned by the Daemon: survives the window; ends when its tab is closed, when it exits, when its Project closes or the Daemon stops. Never an agent, never guarded, always a Developer's Call. | Confirmed |
| Remembered Terminal | `shell.Shell` record (`IShellRepository`) | — | A Terminal kept in the record store while it is open. Forgotten when its tab is closed, its shell exits by itself, its Project is closed or forgotten, or its place is gone; a Daemon stop or crash keeps it. The next open of its Project after a restart reopens it (Terminal Restore): same identity, name and place, fresh shell, oldest first. | Archeology |
| Shell | `SHELL` | shell | The program a Terminal runs: the Daemon's `SHELL`, else `/bin/sh`. | Confirmed |
| Terminal Place | `ShellPlaceVo` (`worktree_id` or `repository_place`, neither = project folder) | project folder / `<repository place>` / `<owner>` | Where a Terminal starts: the Project Folder, a Project Repository's folder (named after its Repository Place; the one at `.` is the Project Folder), or one worktree of the same Project. The place chooser lists the Project Folder, then each repository's folder with its worktrees under it. | Confirmed |
| Terminal Name | `ShellNamingDomain` | `main`, `auth-worker`, `main (2)` | `main` for the project folder, the Worktree Owner otherwise; the lowest free number from 2 among the Project's Terminals in the same place. | Confirmed |
| Developer's Terminal Name | rename of a Terminal (`n` on the Terminals Page) | Rename terminal | A Terminal Name the Developer gave: trimmed, never blank, at most 64 characters, may repeat another name, kept across Terminal Restore. A renamed Terminal holds no number, so the next new Terminal in its place may take it. | Archeology |
| Terminal Split | split layout of a tab (`v` side by side, `s` stacked) | — | One tab showing several Terminals, each in a half of the area it was split from; kept by the Daemon with the Remembered Terminals so it survives the window and a Daemon restart. A Terminal of a split that ends by itself gives its half back; ctrl+w closes the whole tab. | Archeology |
| Focused Terminal | focus inside a tab | amber name line | The Terminal of a tab that `enter`, `n`, `v`, `s` act on and that the tab is named after; moved with `hjkl` / arrows or a click. | Archeology |
| Exited Terminal | `ShellStatus` `exited` | `<name> · exited` | A Terminal whose shell ended by itself; keeps its tab and last screen until closed. | Confirmed |

### Remote access

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Remote Listener | `tailscale.ListenerProxy` / `remote.RemoteSettingsDomain` / `remote.IRemoteRuntimeController` (`--tailscale on\|off`, `EnableRemote`, `DisableRemote`) | tailscale remote receiver | Opt-in embedded Tailscale (`tsnet`) listener serving Connect-RPC only inside the private tailnet; disabled by default and toggleable at runtime without affecting local UDS or running agents/terminals. Persists node state in an owner-only folder (`<home>/tailscale`) so restarts and toggles keep the same node identity. | Confirmed |
| Pairing Code | `remote.PairingCodeDomain` / `PendingPairingCodesDomain` / `RemoteService.CreatePairingCode` / `cajex remote pair` | pairing_code / pairing_uri | Short-lived (default 300 s, clamped 30–900 s), single-use 6-digit numeric code (`NNN-NNN`) and `cajex://pair?...` QR URI minted only by the local Developer over UDS; locks out after 5 wrong attempts. | Confirmed |
| Paired Device | `remote.PairedDevice` / `PairedDeviceDomain` / `PairedDeviceDto` (`cajex remote devices`) | paired device | A remote client (such as the Swift iPhone App) authorized to act over the Remote Listener. Persisted via GORM `AutoMigrate` storing only SHA-256 digests of its credentials. | Confirmed |
| Device Token | `AccessToken` / `RefreshToken` (`cjx_at_*`, `cjx_rt_*`) | access_token / refresh_token | Device-scoped bearer credential issued by `PairDevice` and rotated atomically by `RefreshDeviceToken`. Stored in iOS Keychain on the client and as SHA-256 hashes on the Daemon; immediately invalidated on revocation (`cajex remote revoke`). | Confirmed |
| Remote Caller Guard | `remote.RemoteCallerGuard` + `RemoteAccessPolicyDomain` | — | Authentication gate wrapping the Connect-RPC mux on the Remote Listener: never trusts OS peer PIDs, allows only `HealthService.Check`, `PairDevice` and `RefreshDeviceToken` unauthenticated, forbids `CreatePairingCode`, `EnableRemote`, `DisableRemote` and `OrchestratorService` remotely, and requires a valid non-revoked Device Token for every protected RPC. | Confirmed |
| Remote Settings Pop-up | `tui.RemoteSettingsPopUp` / `tui.RemoteSettingsDomain` (`R`, Command Palette `ctrl+k`) | Remote access (Tailscale) | Dedicated Terminal UI pop-up for toggling Tailscale remote access ON/OFF at runtime, viewing live endpoint or sanitized login URL, showing an auto-minted 6-digit Pairing Code with live countdown, and navigating/revoking Paired Devices (`d`/`x`/`D`). | Confirmed |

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
| Register a project | `ProjectService.RegisterProject` / `cajex project add` | Developer | New closed Project on any existing folder | No repository needed; the folder is kept as chosen; no Project Folder is, holds or lies inside another ("folder lies inside the Project <name>", "folder holds the Project <name>", "folder already registered"); name unique |
| List a project's repositories | `ProjectService.ListProjectRepositories` / `cajex project repos` | Developer (window on a slow cadence, CLI) | Read-only Project Repositories, ordered by Repository Place | Searched on every call |
| Take over a branch | `WorktreeUseCase.Create` with a `branch` that exists | Developer (`cajex worktree create --branch`), or a `new_worktree` spawn naming an existing branch | Worktree on the existing branch; nothing new started | Refused while the branch is in use elsewhere ("<branch> is in use in <folder>"); a branch only on the shared remote becomes a local branch following it |
| Open / close a project | `OpenProject` / `CloseProject` / `cajex project open\|close` | Developer (Project Switcher, CLI) | Project Context created / dropped; Terminals end on close | |
| Unregister a project | `UnregisterProject` / `cajex project remove` / `ctrl+d` in the Project Switcher ("Delete project", typed-name confirmation) | Developer | Cajex closes the Project if open (its Terminals end) and forgets it with its agents, messages and agent-worktree links; the folder, repositories, worktrees and branches are untouched | Refused while the Project has an agent starting, running, frozen or queued ("stop them first"); since 2026-12-13 no longer refused for being open |
| Resume a Project | `ResumeProject` / `cajex project resume <project>` / `ctrl+r` in the Project Switcher, and the offer when a Project with Resumable Agents is opened in the TUI | Developer | Every Resumable Agent of the Project runs again on its Program Session, parents before Sub-agents; beyond the Concurrency Cap they wait in the Spawn Queue; others are reported `not resumable` with a reason | Refused when the Project is closed; Developer only; never automatic |
| Start an agent | `AgentService.StartAgent` / `cajex agent start` / `s` | Developer | Root Agent in a PTY with its Agent Token and Launch Files | Any folder (`--directory`); never queued |
| Spawn a sub-agent | `cajex_spawn_agent` / `cajex orchestrator spawn` | An agent | Sub-agent in the chosen Agent Workspace, or queued, or refused (Max Spawn Depth, frozen Project) | Task passed after `--` |
| Open a Board | `AgentUseCase.OpenBoard` / `cajex board open` / Command Palette "Open board"; or naming a new Board in `board` on `cajex_spawn_agent`, `cajex agent start --board` | Developer; an agent only by naming it when starting a teammate | A new open Board after the others | Refused when the name is blank, not usable as a folder name or taken |
| Close a Board | `AgentUseCase.CloseBoard` / `cajex board close` / Command Palette "Close board" | Developer, or an agent whose Agent Subtree holds every agent ever on the Board | Every not-ended agent on it stopped (queued ones never start), Board closed; a closer on the Board is stopped last, after it is answered | Any Board, even the last; window asks to confirm |
| Send a message | `cajex_send_message` / `cajex orchestrator send` | An agent | Message in the target's Inbox | Same Project only; rate-limited |
| Read inbox | `cajex_read_inbox` / `cajex inbox` | An agent, its Turn Reminder or its polling loop | Messages marked read | |
| List agents | `cajex_list_agents` / `cajex orchestrator list` | An agent | Read-only list of the caller's Project | |
| Report result | `cajex_report_result` / `cajex orchestrator report` | A finished Sub-agent | Result Report with Change Counts in the Parent Agent's Inbox | Always reaches the parent; unavailable counts are said so |
| Look at the Agent Programs | `LookAtPrograms` / `cajex_list_programs` / `cajex orchestrator programs` | An agent | Read-only: installed, Reported Models, Permission Levels, defaults, Allowance | |
| Look at an agent | `LookAtAgent` / `cajex_get_agent` / `cajex orchestrator look` | An agent | Read-only: Task, state, last Result Report, how long Quiet; recent output only on its own Agent Subtree | Same Project only |
| Give a Quiet Notice | `QuietNoticeUseCase` (`QuietNoticeJob`, `IAgentEndListener`) | Quiet Time passed, or the agent ended by itself, with a Result Report owed | Quiet Notice in the Parent Agent's Inbox | The parent decides what to do |
| Wake an agent | `AgentWakeUseCase.Deliver`, `HandOut`, `FollowUpTries` (`AgentWakeJob`, `IAgentActivityListener`) | Something that wakes is unread in an idle agent's Inbox | The agent begins a turn and is handed it | Three failed tries: `cannot be woken`, and a wake failure notice to the Parent Agent |
| Authenticate an agent tool call | `OrchestratorUseCase.Authenticate` | Every agent-tool request | Token claims, or "missing or invalid" | Signature, expiry, same agent as the caller, agent not exited |
| Decide the caller | `CallerGuard` / `CallerPolicyDomain.Classify` | Every request | Developer's Call or Agent's Call; Developer Actions refused for agents except Subtree Actions on their own Agent Subtree | Before any feature runs; the handler checks the Subtree Action's target |
| Attach to an agent | `AttachUseCase.Attach` / `cajex attach` | Developer, or an agent on its Agent Subtree | Live raw terminal of the agent | ctrl+] leaves; agent keeps running |
| Type into an agent | `AgentService.SendInput` via `AgentsPage` | Developer presses enter on a tile | Keys reach the agent until a Leave Key | Running agents only |
| Resize an agent's terminal | `ResizeAgent` | Tile Layout, Zoom or window size changes | The agent redraws for its tile | Last resize wins |
| Watch an agent | `StreamOutput` / `cajex agent logs` | Client | Scrollback replay then live output | Read-only |
| Stop an agent | `StopAgent` / `cajex agent stop [--with-team]` / `cajex_stop_agent` / `x` | Developer, or an agent on its Agent Subtree | Process group terminated, Agent Token dead | Polite request, forced after 5 s; no-op on an exited agent; never removes a worktree |
| Freeze / thaw | `FreezeProjects` / `ThawProjects` / `cajex freeze\|thaw` / `f`, `F` | Developer | Kill Switch on / off | |
| Create a worktree | `WorktreeService.CreateWorktree` / `cajex worktree create [--branch]` | Developer (any folder inside a Project), or a `new_worktree` spawn (`place`, `branch`) | Worktree of the Project Repository at the place, under the Worktree Home, on the named branch (started or taken over) or a made-up `cajex/<slug>` | A made-up branch that exists is refused; an invalid branch name is refused |
| List worktrees | `ListWorktrees` / `cajex worktree list` | Developer | Read-only, per Project (`project`) or per repository, oldest first | |
| Diff a worktree | `DiffWorktree` / `cajex worktree diff` | Developer, or an agent on its Agent Subtree | Read-only Diff Summary | Committed work only |
| Merge a worktree | `MergeWorktree` / `cajex worktree merge` / `cajex_merge_worktree` / Command Palette | Developer, or an agent on its Agent Subtree | Dry run first; clean → one Merged Change on the Base Branch; conflict → nothing changes, Conflicting Files listed | `--remove` removes it after success (refused up front for a Worktree In Use); for an agent the removal is a Removal Request made after the merge |
| Remove a worktree | `RemoveWorktree` / `cajex worktree remove` / `cajex_remove_worktree` | Developer, or an agent for a worktree of its Project once the Developer approved the Removal Request | Folder, branch (only a Started Branch) and record deleted; worktrees cut from it re-pointed | Unsaved edits block it, naming the files, unless forced; a Worktree In Use is refused even forced |
| Clean up worktrees | `WorktreeGarbageCollectionJob` | Background job | Vanished worktrees forgotten: a Started Branch whose work is on the Base Branch deleted with it, a Taken-over Branch always kept; `git worktree prune` | Unreachable repositories and unmerged work on a Started Branch are kept; no branch without a worktree is ever deleted |
| Adopt legacy worktrees | `WorktreeUseCase.AdoptLegacy` | Daemon start (before the background jobs), and every Project registration | A worktree record whose Project is unknown (made before Folder Projects, or of a Project removed since) gets the Project whose folder now holds its repository, at that repository's Repository Place | Idempotent; a record no Project holds waits for the next round; nested Projects left from before are logged at start |
| Read a worktree's changes | `ChangeService.ListChanges` / `GetFileChange` / `cajex worktree changes` | Developer (Review Page, CLI) | Read-only list or one file's Changed Sections | Project-scoped |
| Fetch unchanged lines | `ChangeService.GetUnchangedLines` / `cajex worktree changes --lines` | Developer expands a Fold | Read-only | New-version numbering |
| Mark / unmark viewed | `MarkViewed` / `UnmarkViewed` / `cajex worktree viewed` / `cajex_mark_viewed` / `v` | Developer, or an agent on its Agent Subtree | Viewed Mark stored / deleted | Withdrawn automatically when content changes |
| Review a worktree | `ReviewPage` | Developer presses `d` on a tile or picks a worktree | Its Changes shown, nothing altered | Current Project's worktrees only |
| Open a terminal | `ShellService.OpenShell` | ctrl+t on the Terminals Page | New Terminal in the chosen place, new current tab, Typing | Open Projects only |
| Close a terminal | `ShellService.CloseShell` | ctrl+w or a click on a tab's × (every Terminal of the tab) | Shell hung up (forced after 2 s), tab removed | Also when the Project closes or the Daemon stops. Whenever a Terminal's shell ends (closed or by itself), whatever its session still holds is hung up at that moment, as when a terminal goes away; a nohup job keeps running |
| Type into a terminal | `SendShellInput` via `TerminalsPage` | enter, or opening / splitting a Terminal (arriving on the page navigates) | Keys reach the shell until a Leave Key | Running Terminals only |
| Split a terminal | Terminals Page `v` / `s` | Developer in navigation | New Terminal in the Focused Terminal's place, in its right / bottom half, focused and Typing | Refused under 20 × 5 per Terminal |
| Rename a terminal | Terminals Page `n` | Developer in navigation | Developer's Terminal Name stored, its number freed | Not blank, at most 64 characters; running Terminals only |
| Select and copy text | `TextSelectionDomain` | Developer drags with the mouse | Text copied on release (OSC 52) | One pane per drag |
| Show messages | `MessageService.ListMessages` / `cajex messages` / `v` | Developer | Read-only Messages View | Never marks read |
| Toggle remote access | `RemoteService.EnableRemote` / `DisableRemote` / `cajex remote enable\|disable` / TUI `R` | Local Developer only | Starts or stops the embedded Tailscale Remote Listener at runtime without affecting local UDS or running Agents/Terminals | Refused over remote and for UDS agents; reuses `<home>/tailscale` |

---

## 3. Ambiguities & Conflicts

| Ambiguous Term | Meaning in Context A | Meaning in Context B | Resolution |
| :--- | :--- | :--- | :--- |
| Worker | Spec UI: any non-root agent | Spec roles: no `worker` role exists | Use **Sub-agent** for the relationship and **Agent Role** for its purpose; never "worker" in code |
| Session | Claude Code session inside an agent | Terminal multiplexer session | Not a domain term; say **Agent** for the process, **Terminal** for the Developer's shell |
| Merge | Git merge of branches | "Merge Ready" readiness | **Merge** = the Developer's action producing a Merged Change; readiness is a **Result Report** |
| Project | Cajex registered project | Go module / proto package | **Project** only means a registered repository in domain code |
| Workspace | The TUI's snapshot of the Daemon and Current Project (formerly `tui/workspace`) | **Agent Workspace** (where a spawned agent works) | **Agent Workspace** is the domain term. The TUI's model is package `tui/window` (`WindowDomain`, `WindowSnapshotDto`, joined from `WindowOverviewDto` and `ProjectDetailsDto`; `IWindowProxy`, `page.SnapshotChangedMsg`) (done in the TUI follow-up PR); "workspace" alone is not used |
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
| Exit Reason | `stopped` | — | The Developer (or a spawner on its Agent Subtree) stopped it |
| Exit Reason | `interrupted_by_restart` | — | The Daemon that owned it went away without stopping it (found on the next start) |
| Exit Reason | `daemon_stopped` | — | The Daemon stopped it because the Daemon itself was stopping (since 2026-12-13; before, `stopped`) |
| Exit Reason | `start_failed` | — | A queued Sub-agent whose program could not be started |
| Agent Role | `architect` / `coder` / `reviewer` / `tester` / `researcher` | Role | Recorded purpose of a Sub-agent |
| Agent Workspace | `new_worktree` | new worktree | A worktree of its own, of the repository at `place` (default: where the spawner works), on `branch` (started from `base_branch`, taken over, or made up under `cajex/`). Default |
| Agent Workspace | `shared_worktree` | shared worktree | The worktree of `share_with_agent_id`, an agent of the same Project (the spawner may name itself) |
| Agent Workspace | `project_folder` | project folder | The Project Folder; no worktree, no branch of its own; reports zero Change Counts. The only workspace in a Project with no repository |
| Agent Program | `claude-code` / `codex` / `opencode` / `junie` / `antigravity` | Claude Code / Codex / OpenCode / Junie / Antigravity | Usual names `claude`, `codex`, `opencode` or `opencode-cli`, `junie`, `agy`. Junie runs without Turn Reminders (Degraded Agent) and is not woken |
| Permission Level | `ask_every_time` < `approve_edits` < `auto` < `approve_everything` | ask every time / approve edits / auto / approve everything | Default `auto`. Junie offers approve edits and approve everything only; OpenCode offers all but auto |
| Message Kind | `request` / `reply` / `note` / `result_report` / `quiet_notice` / `wake_failure_notice` | request / reply / note / report / quiet / cannot be woken | What an Inbox entry is |
| Caller Kind | `developer` / `agent` | — | Who a request comes from |
| Change Range | `all` / `committed` / `uncommitted` | a / c / u | All = Split-off Point → folder; Committed = Split-off Point → branch tip; Uncommitted = branch tip → folder (staged, unstaged, never-added; ignored files excluded) |
| Change Kind | `added` / `modified` / `deleted` / `renamed` (+ binary) | A / M / D / R / B | How a file changed |
| Terminal Status | `running` / `exited` | — / exited | Whether a Terminal's shell is alive |
| Guardrail default | `max_spawn_depth = 2` | — | Root → Sub-agent → helper |
| Guardrail default | `project_concurrency = 24` | — | Live Agents per Project |
| Guardrail default | `message_rate = 20` per 60 s | — | Messages per Project |
| Env var | `CAJEX_AGENT_TOKEN` | — | Injected into every agent program |
| Env var | `CAJEX_HOME`, `CAJEX_DATABASE` | — | Cajex Home and record store location |
| Env var | `CAJEX_DEFAULT_PROGRAM`, `CAJEX_PROGRAM_PATH_<PROGRAM>`, `CAJEX_PROGRAM_ARGUMENTS_<PROGRAM>`, `CAJEX_PROGRAM_MODELS_<PROGRAM>`, `CAJEX_HIGHEST_PERMISSION_LEVEL`, `CAJEX_FOLDER_TRUST` | — | Agent Program settings (`<PROGRAM>`: `CLAUDE_CODE`, `CODEX`, `OPENCODE`, `JUNIE`, `ANTIGRAVITY`) |
| Env var | `CAJEX_MAX_SPAWN_DEPTH`, `CAJEX_PROJECT_CONCURRENCY`, `CAJEX_MESSAGE_RATE` | — | Guardrails |
| Env var | `CAJEX_BACKGROUND_JOBS`, `CAJEX_WORKTREE_CLEANUP_INTERVAL` | — | Background job switch and Worktree Clean-up interval |
| Env var | `CAJEX_AGENT_WAKE`, `CAJEX_WAKE_WAIT` | — | Whether idle agents are woken, and the Wake Wait (default `30s`) |
| Env var | `CAJEX_WORKTREE_HOME` | — | Worktree Home (`--worktree-home` wins) |
| Path | `<Worktree Home>/<Project>/<Repository Place>/<branch>` | — | Worktree folder; place `.` adds nothing |
| Path | `.worktrees/<worktree_id>` | — | Folder of a worktree made before Folder Projects (kept where it is) |
| Path | `<home>/agents/<agent_id>/` | — | Launch Files |
| Branch | `cajex/<owner slug>` | — | Made up for a worktree when no branch is named; like any branch, never deleted by Cajex once taken over |
| Branch Origin | `started` / `taken_over` | — | Which branches Cajex may delete |
| Connect code | `permission_denied` | this action is for the Developer only | Developer Only refusal |
| Connect code | `permission_denied` | this action is for the Developer only, or for an agent on itself and the agents it started | Outside Reach refusal |
| Connect code | `unauthenticated` | missing or invalid | Agent Token refused |
