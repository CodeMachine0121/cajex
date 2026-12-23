# Agent Team Tools — Architecture Design

**Status:** Confirmed (owner, 2026-12-23)
**Source PRD:** `.sdd/2026-12-23-agent-team-tools/PRD.md` (approved by the owner on 2026-12-23)
**Tech context:** Go · package by feature · Connect-RPC over a Unix Domain Socket · MCP over stdio · GORM / SQLite · Bubble Tea

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** an agent can choose, start, observe, relieve, review, merge and clean up its Agent Subtree through
  MCP tools alone.
- **Guiding principle:** every rule lives in the Daemon; the Bridge only translates. What varies on its own gets its own
  unit: how each Agent Program reports (one proxy per program) and when an agent is Quiet (one domain model). MCP and
  command line call the same procedures, so they cannot drift apart.

---

## 2. Approach Decision

| | Lowest cost | Best practice |
| :--- | :--- | :--- |
| **Approach** | Grow the existing classes: per-program branches in `AgentProgramUseCase`, quiet rules inside `AgentUseCase` and `OrchestratorUseCase` | One `IProgramReportProxy` per program, a `QuietDomain`, a notice use case driven by a background job, MCP tools split by subject |
| **Touches** | `agentprogram`, `agent`, `orchestrator`, `change`, `worktree`, Claude Code launch, CLI, Review Page | The same, plus five report proxies, the quiet units, one job and split MCP delivery files |
| **Costs** | Five output formats parsed in the core, against the rule that external resources go through a Proxy; due when the first program changes its format or a sixth is added | More new files; the same risk to existing behavior (output pump, Claude Code launch) |

- **Chosen:** Best practice — the programs' formats change independently, and the project's rules already ask for this
  shape.
- **Not chosen because:** lowest cost breaks the Proxy rule and saves only files, not behavior or risk.

### Evidence gathered on 2026-12-23

Programs were run in an 80 × 24 terminal for 45–60 s without typing.

| Question | Result |
| :--- | :--- |
| Does an idle screen stand still? | Yes for Claude Code 2.1.357, Antigravity 1.6.3, Junie 26.12.x and OpenCode 2.3.2: no byte after the first ~11 s |
| While asking to trust a folder? | Yes for Claude Code, Antigravity and Junie |
| After finishing a turn? | Yes for Claude Code; the others were not tried |
| Out of Allowance? | Not tried |
| Codex | Not installed; nothing tried |
| Claude Code Allowance | The status line command's input holds `rate_limits.five_hour` and `rate_limits.seven_day`, each `used_percentage` and `resets_at` (Unix seconds), after the first answer of a session |
| Antigravity | `agy models` (id, tab, name per line, after a "Fetching available models..." line); `agy usage [--json]` |
| Junie | `junie list-models`: a log line, then JSON `{"models":[{"id","displayName",...}]}`; no usage command seen |
| OpenCode | `opencode models`: one id per line; only past spending is reported |

---

## 3. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `internal/agentprogram` | **Modify** | No Allowed Models now means any model name; adds the report use case |
| `internal/infrastructure/agentprogram/<program>` | **Add** | `report_proxy.go` in each of the five: the only code that knows a program's report commands and formats |
| `internal/infrastructure/agentprogram/claudecode` | **Modify** | `Prepare` puts Cajex's status line command in the launch settings |
| `internal/agent` | **Modify** | Each live agent keeps a screen and a `QuietDomain`; looking, stopping with everyone below, typing |
| `internal/infrastructure/terminal` | **Add** | `screen_proxy.go`: the emulator (`charm.land/cvt`) behind `IScreenProxy` |
| `internal/utilities/terminaltext` | **Modify** | Receives `ControlStringDomain` from `tui/screen`; Daemon and window need the same cleaning, and the Daemon cannot import `tui` |
| `internal/orchestrator` | **Modify** | Looking at agents and programs, typing, allowance reports, quiet notices, reminders; MCP delivery split by subject |
| `internal/change` | **Modify** | A Viewed Mark records who set it |
| `internal/worktree` | **Modify** | Refusing a removal names the files with uncommitted changes |
| `internal/job` | **Add** | `quiet_notice_job.go` |
| `internal/daemon` | **Modify** | `--quiet-time` setting |
| `proto/`, `gen/` | **Modify** | Additive fields and procedures only |
| `cmd/cajex` | **Modify** | Wiring, new sub-commands, the status line command |
| `tui/review`, `tui/client` | **Modify** | Show an agent's mark |
| `docs/`, `.sdd/UL-MAP.md`, `AGENTS.md`, `CLAUDE.md`, `.sdd/PLAYBOOK.md` | **Modify** | Tools, settings, and the model rule they describe |
| `internal/authorization` | **Not touched** | The Agent Subtree and Caller rules already cover every action. Only `subtreeProcedures` / `agentServices` wiring is read |
| Kill Switch, remote access, phone app, Agents Page, merge rules | **Not touched** | Out of scope. New procedures stay out of `remoteAllowedProcedures` |

---

## 4. New Classes / Modules

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies (PRD) |
| :--- | :--- | :--- | :--- | :--- |
| `agentprogram.IProgramReportProxy` | Interface | `Models(ctx, executable)` and `Allowance(ctx, executable)` of one program; `ErrNotReported` when the program has no way to tell | — | US-01 |
| `ReportProxy` × 5 (`claudecode`, `codex`, `opencode`, `junie`, `antigravity`) | Proxy | Run one program's report commands and turn their output into VOs | the installed program | US-01 |
| `agentprogram.ProgramReportDomain` | Domain Model | One program's last known models and Allowance: age, whether still fresh (1 h / 1 min), failure reason, and the reminders they give for a choice | — | US-01, US-02 |
| `agentprogram.ProgramReportUseCase` | UseCase | `Look(ctx, fresh)`: ask the programs due in parallel, give up on each after 10 s, merge with settings. `Reminders(ctx, kind, model)`. `RecordAllowance(kind, allowance)` | `IProgramReportProxy`, `AgentProgramCatalogDomain` | US-01, US-02 |
| `agent.IScreenProxy` / `agent.IScreen` | Interface | Open a screen of a size; write output, resize, read its text lines, encode typed text for the program | — | US-03, US-04, US-06 |
| `terminal.ScreenProxy` | Proxy | The emulator behind `IScreen`; discards the emulator's own answers | `charm.land/cvt`, `terminaltext` | US-03, US-04, US-06 |
| `agent.QuietDomain` | Domain Model | Since when the screen content has not changed; ignores redraws of the same content and changes caused by a resize | — | US-03, US-04 |
| `orchestrator.QuietNoticeDomain` | Domain Model | Whether a notice is due (owes a Result Report, Quiet Time reached, not yet told in this spell) and its text | — | US-04 |
| `orchestrator.QuietNoticeUseCase` | UseCase | `GiveDueNotices(ctx)` for Quiet agents and `AgentEnded(ctx, agent)` for those that ended by themselves | `IAgentRunner`, `IMessageRepository` | US-04 |
| `job.QuietNoticeJob` | Background job | Call `GiveDueNotices` every second; interval 0 when Quiet Time is 0 | `IQuietNoticeGiver` | US-04 |
| `orchestrator.LookUseCase` | UseCase | One answer about one agent: Task, state, last Result Report, quiet time, and output when in the caller's reach | `IAgentRunner`, `IMessageRepository`, `ReachUseCase` | US-03 |

### Behavior that lives inside these units

- **Fresh or not.** `Look` asks only programs whose data is too old, or all of them with `fresh`. Concurrent looks share
  one question per program. Claude Code is never asked: its Allowance arrives through `RecordAllowance`.
- **Reminders.** `Reminders` uses the held Allowance only, and gives none once its reset time has passed. A program with
  several limit groups counts as used up only when no group is usable (a group is not usable when any of its limits is
  used up); the time told is the earliest at which a group is usable again. When a model is
  named and no list is held, it asks that one program first. A failure gives no reminder and never stops the start.
- **Running report commands.** Fixed arguments, no shell, the Cajex Home as working folder, no Agent Token in the
  environment, output capped at 1 MiB.
- **Screen.** Output goes to the scrollback as today, and also to the screen: size as the terminal, 1000 lines of
  history. The last 100 lines of history and screen, without trailing blank lines, are the recent output. When an agent
  ends, its text replaces the emulator and is kept or dropped together with its scrollback (`EndedOutputsDomain`).
- **Quiet without polling.** A write arms a one-second timer when none is armed; when it fires, the text is compared with
  the last one. A silent agent therefore costs nothing. The time noted is the comparison's, so an agent is never
  called Quiet too early. A difference seen within 2 s after a resize becomes the new content without counting as
  activity. Time spent frozen does not count.
- **Owing a Result Report.** A Sub-agent owes one when it has never reported, or when its Parent Agent has sent it a
  Message or typed to it since. Messages are read from the store; typing is remembered in memory. The store is asked only
  for agents past the Quiet Time and not yet told about. For notices the Quiet Time counts from the later of the last
  screen change and that Message or typing, so new work given to a long-quiet agent never causes a notice at once; it also
  starts a new quiet spell. Looking at the agent still shows how long its screen has not changed.
- **Who ended by itself.** Exit Reason `process_exited` only.
- **Turned off.** A Quiet Time of 0 turns every Quiet Notice off, also the one for a Sub-agent that ended by itself.

---

## 5. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `AgentProgramCatalogDomain.Choose` | Refuses every model without Allowed Models | Refuses only a model outside a set list (message unchanged) or text that is no model name (`<text> is not a model name`: leading `-`, a `=`, or a blank inside), the rule `AgentProgramSettingsDomain` already applies |
| `AgentUseCase` / `runningAgent` | Pumps output into the scrollback | Also feeds the screen; `Look(id)`, `StopWithTeam(id)`, `Type(id, text, submit)`; tells an `IAgentEndListener` once an exit is recorded |
| `AgentService.StopAgent` | Stops one agent | Request gains `with_team`; answer gains `stopped` and `still_running`. With the team: queued ones first, then the rest in parallel, the caller itself last |
| `AgentService.SendInput` | Raw keys | Refuses an agent caller naming itself with `an agent cannot type to itself` |
| `OrchestratorService` | Agent Tools | New `LookAtPrograms`, `LookAtAgent`, `TypeToAgent`, `ReportAllowance`; `SpawnAgentResponse` gains `reminders`; `MessageKind` gains `QUIET_NOTICE` |
| `orchestrator/mcp_delivery.go` | All tools in one file | Keeps `NewToolServer`; tools move to `team_`, `program_`, `agent_`, `worktree_` and `board_mcp_delivery.go` |
| `cmd/cajex/mcp.go` | Creates one client | Gives the tool server clients of the orchestrator, agent, worktree and change services, all with the Agent Token |
| `ViewedMark`, `ViewedMarkDomain` | The Developer's tick | `AgentID` and `AgentName` (empty = Developer, so old rows read as the Developer's); `CanBeReplacedBy`, `CanBeWithdrawnBy` |
| `ChangeUseCase` | Marks and totals | Takes who is marking from the Caller. `viewed`, the viewed count and Lines Left stay the Developer's; new `viewed_by_agent` carries the name while the mark holds |
| `ChangeService` | Needs a Project | An agent caller may leave the Project empty: the worktree, already checked against its reach, names it |
| `WorktreeUseCase.Remove` | Refuses unsaved edits without naming them | `worktree has uncommitted changes: a.go, b.go` (sorted, at most 20 names, then `and N more`). Merging keeps its message |
| `claudecode.AgentProgramProxy.Prepare` | Writes hooks and Bridge | Adds the status line command, see below |
| `ReviewPage` | Shows the Developer's marks | Shows `viewed by <agent>`; `v` on such a file marks it for the Developer |

### Claude Code's Allowance

1. `Prepare` finds the status line the agent would have shown: the folder's `.claude/settings.local.json`, then
   `.claude/settings.json`, then the user's `settings.json` in the Claude Code config folder. The files are only read.
   The folder's own two files count only when folder trust is on: with it off, Cajex runs nothing a repository asks for,
   and the user's setting is used. Only a regular file of at most 1 MiB is read, and opening one never blocks; anything
   else counts as no setting.
2. It writes that command to the agent's own files folder and sets, in the launch settings, a status line with the same
   other fields and the command `cajex agent status-line --hook claude-code`.
3. For each update that command runs the Developer's command with the same input, prints its output unchanged, and then
   reports `rate_limits` through `ReportAllowance`. Without a command of the Developer's it prints nothing. A failure to
   report is silent.
4. The Daemon accepts the report only from the agent's own program (`VerifyHookOrigin`, as for a Session Report), and
   only for a program whose Allowance is learned this way: Claude Code. Any other agent's report is refused and changes
   nothing.

---

## 6. Component Relationships

```mermaid
flowchart TD
    MCP[cajex mcp tools] --> OS[OrchestratorService]
    MCP --> AS[AgentService]
    MCP --> WS[WorktreeService]
    MCP --> CS[ChangeService]
    CLI[cajex command line] --> OS
    CLI --> AS
    SL[status line command] -->|ReportAllowance| OS

    OS --> LOOK[LookUseCase]
    OS --> PR[ProgramReportUseCase]
    PR --> RP[IProgramReportProxy x5]
    LOOK --> AU[AgentUseCase]
    AS --> AU
    AU --> SCR[IScreen]
    AU --> QD[QuietDomain]

    JOB[QuietNoticeJob] --> QN[QuietNoticeUseCase]
    AU -->|agent ended| QN
    QN --> AU
    QN --> MSG[(Messages)]
    LOOK --> MSG
```

---

## 7. External Interface

MCP answers are structured JSON with the fields named here. A refusal is a tool error whose text is the message shown.
`OUTSIDE` stands for `this action is for the Developer only, or for an agent on itself and the agents it started`.

### Tools

| Tool | Input | Answer |
| :--- | :--- | :--- |
| `cajex_list_programs` | `fresh?` (bool) | `programs[]`: `id`, `name`, `installed`, `default`, `permission_levels[]`, `models`, `allowance`; and `highest_permission_level` |
| `cajex_get_agent` | `agent_id`, `lines?` (1–100, default 100) | `agent_id`, `name`, `status`, `exit_reason`, `task`, `last_report`, `last_report_at`, `quiet_seconds`, `output_state`, `output` |
| `cajex_stop_agent` | `agent_id`, `with_team?` (bool) | `agent_id`, `status`, `stopped[]`, `still_running[]` (each `agent_id`, `name`) |
| `cajex_type_to_agent` | `agent_id`, `text`, `submit?` (default true) | `typed: true` |
| `cajex_diff_worktree` | `worktree_id`, `path?`, `include_large?` | Without `path`: `files[]` (`path`, `kind`, `added_lines`, `removed_lines`, `binary`, `large`, `viewed`, `viewed_by_agent`). With `path`: `path`, `large`, `withheld`, `diff` (unified text) |
| `cajex_mark_viewed` | `worktree_id`, `path`, `viewed?` (default true) | `path`, `viewed` |
| `cajex_merge_worktree` | `worktree_id`, `message?`, `remove?` | `outcome` (`merged` / `conflict`), `base_branch`, `merged_commit`, `conflicting_paths[]`, `removed` |
| `cajex_remove_worktree` | `worktree_id`, `discard_uncommitted?` | `removed: true` |
| `cajex_list_boards` | — | `boards[]`: `name`, `opened_at` |
| `cajex_close_board` | `name` | `name`, `stopped_agent_ids[]` |
| `cajex_spawn_agent` (changed) | as today | as today, plus `reminders[]` (text) |
| `cajex_read_inbox` (changed) | as today | `kind` may be `quiet_notice` |

- `models`: `state` is `listed`, `not_listed` (the program cannot list them), `failed` (with `reason`) or `limited` (the
  Developer's Allowed Models); `names[]`.
- `allowance`: `state` is `known`, `unknown` or `failed` (with `reason`); `limits[]` (`name`, `percent_left`,
  `resets_at`); `learned_seconds_ago`.
- `output_state` is `shown`, `withheld` or `not_kept`.
- Times are RFC 3339, also the `<time>` inside a reminder.

### Command line and settings

| Entry point | Meaning |
| :--- | :--- |
| `cajex orchestrator programs [--fresh]` | As `cajex_list_programs` |
| `cajex orchestrator look <agent-id> [--lines <n>]` | As `cajex_get_agent` |
| `cajex orchestrator type <agent-id> <text> [--no-submit]` | As `cajex_type_to_agent` |
| `cajex agent stop [--with-team] <id>` | As `cajex_stop_agent` |
| `cajex worktree changes` | Shows `viewed by <agent>` |
| `cajex daemon start --quiet-time <duration>` / `CAJEX_QUIET_TIME` | Quiet Time, default `2m`, `0` turns notices off; a value that is no duration, or negative, is refused |
| `cajex agent status-line --hook claude-code` | Internal: Claude Code's status line command |

### Outcomes by scenario

| Scenario | Entry point | Input | Visible outcome |
| :--- | :--- | :--- | :--- |
| A program reports its models and Allowance | `cajex_list_programs` | — | `antigravity`: `installed` true, `models.state` `listed`, a limit with `percent_left` 22 and `resets_at`; `permission_levels`; one program has `default` true |
| Older figure / never learned | same | — | `known` with `learned_seconds_ago` about 2400 / `unknown` |
| Cannot list / limited / failed | same | — | `not_listed` / `limited` with `names` `["opus"]` / `failed` with `reason`, others unaffected |
| Not installed | same | — | `installed` false |
| Recent, old, fresh | same | `fresh` true for the last | The program's report command is not run / run / run |
| Any model | `cajex_spawn_agent` | `program` `claude-code`, `model` `sonnet` | Answer `model` `sonnet` |
| Developer's limit | same | same | `model sonnet is not allowed for Claude Code; allowed: opus` |
| Unreported model | same | `junie`, `nova-9` | Starts; reminder `Junie did not report the model nova-9` |
| Models cannot be learned | same | `junie`, `nova-9` | Starts; no reminder about the model |
| Not a model name | same | `--help` | `--help is not a model name` |
| Allowance used up | same | `antigravity` | Starts; reminder `Antigravity's allowance is used up until <time>` |
| Look, inside / outside / not kept | `cajex_get_agent` | `agent_id` | `output_state` `shown` with at most 100 lines / `withheld` / `not_kept`; other fields present |
| Look, other Project | same | `agent_id` | `agent not found` |
| Quiet Notice | parent's `cajex_read_inbox` | — | One `quiet_notice` from `coder`; body starts `coder (<id>) has been quiet for <duration>` and holds the recent output |
| Ended without a report | same | — | One `quiet_notice`; body starts `coder (<id>) ended without a result report` |
| Stop | `cajex_stop_agent` | `agent_id` | `status` `exited`; `still_running` empty or naming `tester` |
| Stop with everyone below | same | `with_team` true | `stopped` names `coder` and `tester` |
| Stop outside | same | `other` | `OUTSIDE` |
| Type | `cajex_type_to_agent` | `text` `continue` | The program reads `continue` and Enter |
| Type to itself / outside | same | own id / `other` | `an agent cannot type to itself` / `OUTSIDE` |
| Type to ended / queued / frozen | same | — | `agent is not running` / `agent is waiting in the Spawn Queue` / `agent is frozen` |
| Review | `cajex_diff_worktree` | `worktree_id` | 3 `files` |
| Read a file / Large File | same | `path` | `diff` / `large` and `withheld` true, `diff` empty; with `include_large` true the `diff` |
| Merge | `cajex_merge_worktree` | `worktree_id` | `merged` with `merged_commit` / `conflict` with `conflicting_paths` / `worktree has uncommitted changes` |
| Remove | `cajex_remove_worktree` | `worktree_id` | `removed` true / `worktree has uncommitted changes: a.go, b.go` / with `discard_uncommitted` true `removed` true / `worktree is in use by an agent: coder` |
| Any worktree action outside | each worktree tool | `worktree_id` | `OUTSIDE` |
| Agent's mark | Review Page, `cajex worktree changes` | — | `viewed by lead`; `0/3 viewed`; its lines stay in Lines Left |
| Withdraw the Developer's mark | `cajex_mark_viewed` | `viewed` false | `a.go was marked by the Developer` |
| Marking a file the Developer marked | same | `viewed` true | `viewed` true; the mark stays the Developer's |
| Boards | `cajex_list_boards`, `cajex_close_board` | `name` | Both Boards / `stopped_agent_ids` / `OUTSIDE` |
| Developer Actions | MCP tool list | — | Exactly 15 tools: the five of today and the ten above |
| No Agent Token | MCP tool list | — | No tools |
| Daemon not reachable | any tool | — | `cannot reach the cajex daemon` |

---

## 8. Extensibility & Handoff Notes

- **Most likely next requirement:** a sixth Agent Program, or a program that starts reporting its Allowance.
- **Where it lands:** `IProgramReportProxy`.
- **How to add it:** implement the proxy in the program's package and register it in the map beside its launch proxy in
  `cmd/cajex/daemon.go`. Nothing else knows a program's format.
- **Then likely:** showing Quiet on the Agents Page. `AgentUseCase.Look` already knows it; add it to the `Agent` message.
- **Patterns applied & why:** Strategy (one report proxy per program) because formats change separately; Observer
  (`IAgentEndListener`) so the agent runtime does not know about messages.
- **Do not hardcode:** model names anywhere; the Quiet Time; a program's screen texts.
- **Known debt / deferred:**
  - Claude Code's Allowance is kept in memory and is unknown after a Daemon restart until an agent reports it. Store it if
    that proves annoying.
  - A queued agent whose program cannot be started gives no notice. The PRD does not ask for it; raise it there first.
  - `--background-jobs off` also stops Quiet Notices; looking at an agent still shows how long it has been Quiet.

---

## 9. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 A program reports its models and Allowance | `ProgramReportUseCase.Look`, `antigravity.ReportProxy` |
| US-01 An older figure says how old it is | `ProgramReportDomain`, `RecordAllowance` |
| US-01 An Allowance that was never learned is unknown | `ProgramReportDomain` |
| US-01 A program that cannot list its models says so | `claudecode.ReportProxy` (`ErrNotReported`) |
| US-01 The Developer's limit is shown | `ProgramReportUseCase.Look` + `AgentProgramSettingsDomain` |
| US-01 A program that is not installed | `AgentProgramCatalogDomain` |
| US-01 One program failing does not hide the others | `ProgramReportUseCase.Look` |
| US-01 A recent Allowance is reused | `ProgramReportDomain` |
| US-01 An old Allowance is learned again | `ProgramReportDomain` |
| US-01 A fresh look can be asked for | `ProgramReportUseCase.Look` |
| US-02 Any model may be named when the Developer set no limit | `AgentProgramCatalogDomain.Choose` |
| US-02 The Developer's limit is kept | `AgentProgramCatalogDomain.Choose` |
| US-02 A model the program did not report | `ProgramReportUseCase.Reminders` |
| US-02 The program's models cannot be learned | `ProgramReportUseCase.Reminders` |
| US-02 A name that cannot be a model name | `AgentProgramCatalogDomain.Choose` |
| US-02 The program's Allowance is used up | `ProgramReportUseCase.Reminders` |
| US-02 A misspelled model name comes to light | `QuietNoticeUseCase.AgentEnded` |
| US-03 Looking at an agent of its own Agent Subtree | `LookUseCase`, `IScreen` |
| US-03 Looking at an agent outside its Agent Subtree | `LookUseCase` + `ReachUseCase` |
| US-03 The output is no longer kept | `LookUseCase` + `EndedOutputsDomain` |
| US-03 An agent of another Project | `LookUseCase` |
| US-04 A Sub-agent stays Quiet for the Quiet Time | `QuietNoticeJob`, `QuietNoticeUseCase`, `QuietNoticeDomain` |
| US-04 Just under the Quiet Time | `QuietNoticeDomain` |
| US-04 A moving timer is activity | `QuietDomain` |
| US-04 Drawing the same content again is not activity | `QuietDomain`, `terminal.ScreenProxy` |
| US-04 One notice per quiet spell | `QuietNoticeDomain` |
| US-04 A new quiet spell | `QuietNoticeDomain`, `QuietDomain` |
| US-04 A Sub-agent ends without a Result Report | `QuietNoticeUseCase.AgentEnded` |
| US-04 No Quiet Notice is due | `QuietNoticeDomain` |
| US-04 Work given after a Result Report is watched again | `QuietNoticeDomain` |
| US-04 The Developer changes the Quiet Time | `--quiet-time`, `QuietNoticeDomain` |
| US-04 The Developer turns Quiet Notices off | `QuietNoticeJob`, `LookUseCase` |
| US-04 A Root Agent goes Quiet | `QuietNoticeDomain` |
| US-04 Handing the work over | `StopAgent` + existing `shared_worktree` spawn |
| US-05 Stopping an agent with nobody running below it | `AgentService.StopAgent` |
| US-05 Agents below it keep running | `AgentService.StopAgent` (`still_running`) |
| US-05 Stopping an agent and everyone below it | `AgentUseCase.StopWithTeam` |
| US-05 The agent has already ended | `AgentUseCase.Stop` (existing) |
| US-05 Outside its Agent Subtree | `RequireAgentInReach` (existing) |
| US-06 The agent below receives the text | `AgentUseCase.Type`, `IScreen` |
| US-06 Typing to itself | `TypeToAgent`, `SendInput` handlers |
| US-06 Outside its Agent Subtree | `ReachUseCase` (existing) |
| US-06 The agent cannot receive text | `AgentUseCase.Type` |
| US-07 Reviewing a worktree | `cajex_diff_worktree` → `ChangeUseCase.ListChanges` |
| US-07 Reading one file's changes | `cajex_diff_worktree` → `ChangeUseCase.GetFileChange` |
| US-07 A Large File is shown only when asked for | `ChangeUseCase.GetFileChange` (existing) |
| US-07 Merging into the main line | `cajex_merge_worktree` → `WorktreeUseCase` (existing) |
| US-07 The work conflicts | `WorktreeUseCase` (existing) |
| US-07 Merging with uncommitted changes | `WorktreeUseCase` (existing) |
| US-07 Removing a clean worktree | `cajex_remove_worktree` → `WorktreeUseCase.Remove` |
| US-07 Removing would lose work | `WorktreeUseCase.Remove` (names the files) |
| US-07 Accepting the loss | `WorktreeUseCase.Remove` (existing force) |
| US-07 An agent still works there | `WorktreeUseCase.Remove` (existing) |
| US-07 A worktree outside its Agent Subtree | `RequireWorktreeInReach` (existing) |
| US-08 An agent marks a file | `ViewedMarkDomain`, `ReviewPage` |
| US-08 An agent's mark is not the Developer's progress | `ChangeListDomain` |
| US-08 The content changed after an agent's mark | `ViewedMarkDomain.State` |
| US-08 The Developer's mark wins | `ViewedMarkDomain.CanBeReplacedBy` |
| US-08 The Developer takes over an agent's mark | `ViewedMarkDomain.CanBeReplacedBy`, `ReviewPage` |
| US-08 An agent cannot withdraw the Developer's mark | `ViewedMarkDomain.CanBeWithdrawnBy` |
| US-09 Listing the Boards | `cajex_list_boards` → `AgentUseCase.ListBoards` (existing) |
| US-09 Closing its team's Board | `cajex_close_board` → `AgentUseCase.CloseBoard` (existing) |
| US-09 Closing the Board it is on | `AgentUseCase.CloseBoard` (existing) |
| US-09 A Board it may not close | `AgentUseCase.CloseBoard` (existing) |
| US-10 No such Agent Tool | `NewToolServer` |
| US-10 A program run without an Agent Token | `NewToolServer` (existing) |

---

## 10. Risks & Open Decisions

- **Risks / trade-offs:**
  - Every live agent's output now also runs through an emulator in the Daemon. A fault there must not end the agent or
    stop its output: the screen is written after the scrollback, a panic is caught, and that agent's quiet time and
    output are then shown as unavailable.
  - The emulator answers terminal queries; those answers must be drained and discarded, or its writes block.
  - The status line command runs often. It must print the Developer's line before it reports, and report at most once
    every 10 s per agent.
  - A status line that shows a clock changes the screen and hides quietness for that agent.
  - A Sub-agent that waits for its own teammates may cause a notice that needs no action.
- **Open decisions (for implementation):**
  - Codex: `codex debug models` and any Allowance query follow its documentation only. Try them on an installed Codex;
    until then a format that is not understood is shown as `failed`.
  - Typing several lines: use the program's paste mode when it asked for one, then Enter. Confirm on each program that
    Enter submits.
  - Screens after a finished turn (Antigravity, Junie, OpenCode) and when out of Allowance: confirm they stand still.
