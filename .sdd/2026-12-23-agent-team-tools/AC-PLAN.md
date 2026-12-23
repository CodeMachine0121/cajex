# Acceptance Plan — Agent Team Tools

- **Tests:** `test/acceptance/agent_team_*_test.go` (build tag `acceptance`)
- **Run:** `go test -tags acceptance ./test/acceptance/ -run TestAgentTeam_ -timeout 15m`
- **Prepared at:** b38969f
- **Last verify:** PASS at 536eb98 on 2026-12-23 (macOS): 100 of 100 green; the other 855 acceptance results green too
- **In default test run:** no (build tag `acceptance`); CI runs the whole acceptance suite

First run on 2026-12-23, twice with the same result: 100 tests — **93 red, 7 already green, 0 broken**. Every PRD
scenario is covered end to end; the exact time boundaries noted in the table are left to unit tests as well.
Red means the setup succeeded and the tool, command, setting, model choice or Quiet Notice is missing today.

`OUTSIDE` is `this action is for the Developer only, or for an agent on itself and the agents it started`. "same name"
means the subtest carries the scenario's name.

| US | Scenario (from PRD) | Level | Expected outcome | Data (from Given) | Test | First run | Verify |
|---|---|---|---|---|---|---|---|
| 01 | A program reports its models and Allowance | e2e | installed; both reported model ids; 22% weekly left with its reset time; Permission Levels; one default | Antigravity 22% / 36% | `agent_team_programs_test.go` › same name | red | |
| 01 | An older figure says how old it is | e2e | the reported figures, `known`, with a growing age (2 s here; an age of 40 min needs clock control and is left to a unit test) | status line input with 37% and 12% used | `agent_team_programs_test.go` › same name | red | |
| 01 | An Allowance that was never learned is unknown | e2e | `unknown`; the four Permission Levels | — | `agent_team_programs_test.go` › same name | red | |
| 01 | A program that cannot list its models says so | e2e | `not_listed`, no names | — | `agent_team_programs_test.go` › same name | red | |
| 01 | The Developer's limit is shown | e2e | `limited`, `opus` only | Allowed Models `opus` | `agent_team_programs_test.go` › same name | red | |
| 01 | A program that is not installed | e2e | shown, `installed` false | no codex | `agent_team_programs_test.go` › same name | red | |
| 01 | One program failing does not hide the others | e2e | Junie `failed` with a reason; Antigravity listed | junie exits 1 | `agent_team_programs_test.go` › same name | red | |
| 01 | A recent Allowance is reused | e2e | the first figure; `agy usage` not run again (at once; exactly 59 s is left to a unit test) | 22%, then 21% | `agent_team_programs_test.go` › same name | red | |
| 01 | An old Allowance is learned again | e2e | the new figure, not before 1 minute | 22%, then 21% | `agent_team_programs_test.go` › same name | red | |
| 01 | A fresh look can be asked for | e2e | the new figure at once | 22%, then 21% | `agent_team_programs_test.go` › same name | red | |
| 02 | Any model may be named when the Developer set no limit | e2e | starts; the program is given `--model sonnet` | — | `agent_team_programs_test.go` › same name | red | |
| 02 | The Developer's limit is kept | e2e | exact refusal; nothing created | Allowed Models `opus` | `agent_team_programs_test.go` › same name | already green — existing behavior | |
| 02 | A model the program did not report | e2e | starts; reminder `Junie did not report the model nova-9` | — | `agent_team_programs_test.go` › same name | red | |
| 02 | The program's models cannot be learned | e2e | starts; no reminder | junie exits 1 | `agent_team_programs_test.go` › same name | red | |
| 02 | A name that cannot be a model name | e2e | `--help is not a model name`; nothing created | — | `agent_team_programs_test.go` › same name | red | |
| 02 | The program's Allowance is used up | e2e | starts; reminder with the reset time | every limit 0%, one reset time | `agent_team_programs_test.go` › same name | red | |
| 02 | A misspelled model name comes to light | e2e | notice that coder ended, with its last output | model `sonet` | `agent_team_programs_test.go` › same name | red | |
| 03 | Looking at an agent of its own Agent Subtree | e2e | Task, state, report, quiet time; exactly lines 151–250 without colours; 2 lines when 2 are asked for | 250 coloured lines | `agent_team_observe_test.go` › same name | red | |
| 03 | Looking at an agent outside its Agent Subtree | e2e | the same facts; output `withheld` and empty | other reported | `agent_team_observe_test.go` › same name | red | |
| 03 | The output is no longer kept | e2e | the same facts; `not_kept` | 21 agents ended after coder | `agent_team_observe_test.go` › same name | red | |
| 03 | An agent of another Project | e2e | `agent not found` | Project blog | `agent_team_observe_test.go` › same name | red | |
| 04 | A Sub-agent stays Quiet for the Quiet Time | e2e | one notice naming coder, how long, recent output | still screen | `agent_team_observe_test.go` › same name | red | |
| 04 | Just under the Quiet Time | e2e | the notice never comes before the Quiet Time (the exact boundary is left to a unit test) | still screen | `agent_team_observe_test.go` › same name | red | |
| 04 | A moving timer is activity | e2e | none for 3 Quiet Times; one once the timer stops | counter | `agent_team_observe_test.go` › same name | red | |
| 04 | Drawing the same content again is not activity | e2e | one notice | redraw 5 times a second | `agent_team_observe_test.go` › same name | red | |
| 04 | One notice per quiet spell | e2e | no second one for 3 more Quiet Times | still screen | `agent_team_observe_test.go` › same name | red | |
| 04 | A new quiet spell | e2e | a second notice with the new output | screen changed between | `agent_team_observe_test.go` › same name | red | |
| 04 | A Sub-agent ends without a Result Report | e2e | notice that coder ended, with its last output | — | `agent_team_observe_test.go` › same name | red | |
| 04 | No Quiet Notice is due: has sent its Result Report | e2e | none, while buddy's notice comes | report | `agent_team_observe_test.go` › No Quiet Notice is due when coder has sent its Result Report… | red | |
| 04 | No Quiet Notice is due: was stopped by lead | e2e | none, while buddy's notice comes | stop | `agent_team_observe_test.go` › No Quiet Notice is due when coder was stopped by lead | red | |
| 04 | No Quiet Notice is due: is frozen | e2e | none while frozen; one after thawing | freeze | `agent_team_observe_test.go` › No Quiet Notice is due when coder is frozen by the Developer | red | |
| 04 | No Quiet Notice is due: is waiting in the Spawn Queue | e2e | none, while buddy's notice comes | concurrency 2 | `agent_team_observe_test.go` › No Quiet Notice is due when coder is waiting in the Spawn Queue | red | |
| 04 | Work given after a Result Report is watched again | e2e | none before; one, not before a full Quiet Time after the Message | report, then Message | `agent_team_observe_test.go` › same name | red | |
| 04 | The Developer changes the Quiet Time | e2e | none before the chosen time; one after | `--quiet-time 8s` | `agent_team_observe_test.go` › same name | red | |
| 04 | The Developer turns Quiet Notices off | e2e | none, also when coder ends; quiet time still shown | Quiet Time 0 | `agent_team_observe_test.go` › same name | red | |
| 04 | A Root Agent goes Quiet | e2e | the Project's only notice is about coder | both still | `agent_team_observe_test.go` › same name | red | |
| 04 | Handing the work over | e2e | coder-2 works in coder's folder; the uncommitted file is there | uncommitted login.go | `agent_team_observe_test.go` › same name | red | |
| 05 | Stopping an agent with nobody running below it | e2e | `exited`; nobody still running | tester ended | `agent_team_lead_test.go` › same name | red | |
| 05 | Agents below it keep running | e2e | coder ended; tester named and running | — | `agent_team_lead_test.go` › same name | red | |
| 05 | Stopping an agent and everyone below it | e2e | both named and ended; lead runs | — | `agent_team_lead_test.go` › same name | red | |
| 05 | The agent has already ended | e2e | `exited`, no error | coder ended | `agent_team_lead_test.go` › same name | red | |
| 05 | Outside its Agent Subtree | e2e | refused with OUTSIDE; other runs | — | `agent_team_lead_test.go` › same name | red | |
| 06 | The agent below receives the text: idle | e2e | the program reads `continue` and Enter | — | `agent_team_lead_test.go` › The agent below receives the text when it is idle | red | |
| 06 | The agent below receives the text: waiting for a permission answer | e2e | the program reads `continue` and Enter | question on screen | `agent_team_lead_test.go` › The agent below receives the text when it is waiting for a permission answer | red | |
| 06 | Typing to itself | e2e | `an agent cannot type to itself`; nothing typed | — | `agent_team_lead_test.go` › same name | red | |
| 06 | Outside its Agent Subtree | e2e | refused with OUTSIDE; nothing typed | — | `agent_team_lead_test.go` › same name | red | |
| 06 | The agent cannot receive text: has ended | e2e | `agent is not running` | — | `agent_team_lead_test.go` › The agent cannot receive text because it has ended | red | |
| 06 | The agent cannot receive text: Spawn Queue | e2e | `agent is waiting in the Spawn Queue` | concurrency 1 | `agent_team_lead_test.go` › The agent cannot receive text because it is waiting in the Spawn Queue | red | |
| 06 | The agent cannot receive text: frozen | e2e | `agent is frozen` | freeze | `agent_team_lead_test.go` › The agent cannot receive text because it is frozen | red | |
| 07 | Reviewing a worktree | e2e | 3 files with lines added and removed | 1 committed, 2 uncommitted files | `agent_team_lead_test.go` › same name | red | |
| 07 | Reading one file's changes | e2e | `-two` and `+2` | login.go | `agent_team_lead_test.go` › same name | red | |
| 07 | A Large File is shown only when asked for | e2e | large and withheld; lines when accepted | 5001 lines | `agent_team_lead_test.go` › same name | red | |
| 07 | Merging into the main line | e2e | `merged`; main gains exactly one commit | 2 commits | `agent_team_lead_test.go` › same name | red | |
| 07 | The work conflicts | e2e | `conflict`, `login.go`; main unchanged | same line changed | `agent_team_lead_test.go` › same name | red | |
| 07 | Merging with uncommitted changes | e2e | `worktree has uncommitted changes`; main unchanged | — | `agent_team_lead_test.go` › same name | red | |
| 07 | Removing a clean worktree | e2e | removed; folder gone | coder ended | `agent_team_lead_test.go` › same name | red | |
| 07 | Removing would lose work | e2e | refused naming `a.go, b.go`; files there | coder ended | `agent_team_lead_test.go` › Removing would lose work, unless the loss is accepted | red | |
| 07 | Accepting the loss | e2e | removed; folder gone | coder ended | `agent_team_lead_test.go` › Removing would lose work, unless the loss is accepted | red | |
| 07 | An agent still works there | e2e | `worktree is in use by an agent: coder` | — | `agent_team_lead_test.go` › same name | red | |
| 07 | A worktree outside its Agent Subtree: reviews | e2e | refused with OUTSIDE | — | `agent_team_lead_test.go` › Refused when lead reviews / reads a file of / marks a file viewed in… | red | |
| 07 | A worktree outside its Agent Subtree: merges | e2e | refused with OUTSIDE; main unchanged | — | `agent_team_lead_test.go` › Refused when lead merges… | red | |
| 07 | A worktree outside its Agent Subtree: removes | e2e | refused with OUTSIDE; folder there | — | `agent_team_lead_test.go` › Refused when lead removes… | red | |
| 08 | An agent marks a file | e2e | `viewed by lead` in the list, on the file's bar and on the command line | a.go | `agent_team_viewed_test.go` › same name | red | |
| 08 | An agent's mark is not the Developer's progress | e2e | `0/3 viewed`, 12 lines left | 3 files, 12 lines | `agent_team_viewed_test.go` › same name | red | |
| 08 | The content changed after an agent's mark | e2e | `viewed by lead` shown, then gone | a.go rewritten | `agent_team_viewed_test.go` › same name | red | |
| 08 | The Developer's mark wins | e2e | a.go the Developer's; b.go by lead; `1/3 viewed` | both mark a.go | `agent_team_viewed_test.go` › same name | red | |
| 08 | The Developer takes over an agent's mark | e2e | `v`: lead's name gone, `1/3 viewed` | — | `agent_team_viewed_test.go` › same name | red | |
| 08 | An agent cannot withdraw the Developer's mark | e2e | `a.go was marked by the Developer`; still `1/3 viewed` | — | `agent_team_viewed_test.go` › same name | red | |
| 09 | Listing the Boards | e2e | login and search | — | `agent_team_lead_test.go` › same name | red | |
| 09 | Closing its team's Board | e2e | closed; coder and tester ended; lead runs | — | `agent_team_lead_test.go` › same name | red | |
| 09 | Closing the Board it is on | e2e | answered; coder ended, lead last | — | `agent_team_lead_test.go` › same name | red | |
| 09 | A Board it may not close: holds other | e2e | refused with OUTSIDE; still open | — | `agent_team_lead_test.go` › same name | red | |
| 09 | A Board it may not close: has never held an agent | e2e | refused with OUTSIDE; still open | — | `agent_team_lead_test.go` › same name | red | |
| 10 | No such Agent Tool (all six actions) | e2e | exactly the 15 tools of ARCH section 7 | — | `agent_team_lead_test.go` › No such Agent Tool | red | |
| 10 | A program run without an Agent Token | e2e | no tools | no token | `agent_team_lead_test.go` › same name | already green — existing behavior | |

The two rows already green: refusing a model outside the Developer's list and offering no tools without an Agent Token
exist today (BRIEF, Current State; 2026-12-11-multi-agent-program; 2026-12-09-orchestrator-mcp). They stay as guards.

## Beyond the listed scenarios

| Rule | Expected outcome | Test | First run | Verify |
|---|---|---|---|---|
| §4 a program does not answer | Junie `failed`; Antigravity listed | `agent_team_programs_test.go` › US01 › One program not answering does not hide the others | red | |
| §6 the Developer's Claude Code setup stays as it was | own status line printed; settings unchanged | `agent_team_programs_test.go` › US01 › Learning Claude Code's Allowance leaves… | red | |
| §4 reminders: a reported model | no reminder | `agent_team_programs_test.go` › US02 › A model the program reports needs no reminder | red | |
| ARCH §7 `submit` false | no Enter | `agent_team_lead_test.go` › US06 › The text is not submitted when asked not to | red | |
| ARCH §7 a Quiet Time that is none | Daemon start refused, naming the value | `agent_team_observe_test.go` › US04 › A Quiet Time that is none is refused | red | |
| §4 the Daemon cannot be reached | every tool says `cannot reach the cajex daemon` | `agent_team_lead_test.go` › TheDaemonCannotBeReached › one per tool | 10 red (new tools), 5 already green — existing behavior | |
| §4 one set of rules | programs, look, type and stop on the command line | `agent_team_lead_test.go` › TheCommandLineOffersTheSame › 4 tests | red | |

Left to unit tests: 1 minute 59 seconds against 2 minutes, an Allowance 59 seconds or 40 minutes old, the 1 hour of
Reported Models (no clock control from outside), and no notice for agents a Daemon restart cut off (their Parent
Agent is cut off with them, so nobody can look).

## Judgement calls

- The Quiet Time is 4 seconds instead of 2 minutes, given as `CAJEX_QUIET_TIME`, which today's Daemon ignores: so the
  tests are red for the missing notice, not because the Daemon does not start.
- "Nothing happens" always has a companion in the same test: another agent's notice, or coder's own later on.
- Times are only checked as "not before"; every wait has a bound. There is no performance assertion.
- "Gives no cause" cannot be proven from outside; the tests check what the notice says, not what it leaves out.
- `models.names` are the ids a spawner passes back as `model` (confirmed by the lead).
- The Quiet Time after a Result Report counts from the Message, as the PRD says (confirmed by the lead; ARCH section 4
  was corrected).
- A Quiet Time of 0 also turns off the notice for a Sub-agent that ended by itself (confirmed by the lead).

## Shared seed
- None. Each test has its own Daemon, Cajex Home, in-memory record store and throw-away repository.

## Stand-ins
- Claude Code, Antigravity, Junie, OpenCode → one shell script on a PATH without the real programs. It answers `agy models`,
  `agy usage` (text and JSON), `junie list-models` and `opencode models` in the real output shapes, and as an agent shows
  a running counter until a test settles it. Codex is not installed.

## Temporary connection change
- none

## Existing tests changed by approved behavior changes
- `agent_program_test.go` › "A program without Allowed Models refuses every model" → now "… accepts any model" (red).
- `followup_core_test.go` › "No model may be chosen when the Developer allows none" → now "Any model may be chosen when the
  Developer sets no limit" (red).
- `orchestrator_test.go` › "The bridge answers tool calls…" listed exactly five tools → now checks that those five are
  among the tools (green); the exact list is in US-10.

## Observation
- While preparing, a few `cajex mcp` processes polled some 30 times a second stopped answering for 8 seconds or longer.
  The two stack dumps read show the Go runtime "stopping the world" (go1.27.5, macOS); the cause was not
  found, and later runs of the same loop did not show it. The tests now look into an Inbox twice a second.

## Changes since prepared
- `agent_team_observe_test.go`, US-03, three tests ("Looking at an agent of its own Agent Subtree", "Looking at an agent
  outside its Agent Subtree", "The output is no longer kept"): `last_report` had to equal the summary. The PRD asks for the
  last Result Report, which UL-MAP defines as the summary with the Change Counts. The tests now require that it names the
  agent and ends with its exact summary. The test was wrong, not the code; approved by the lead on 2026-12-23.
- `agent_team_programs_test.go`, `updateStatusLine` (US-01, "An older figure says how old it is" and "Learning Claude
  Code's Allowance leaves…"): the status line command ran beneath a second shell. The stand-in is a shell script too, so
  Cajex took that shell for a nested copy of the agent's program and refused its figures. The command now replaces the
  shell. A set-up fault; no assertion changed. Decided by the lead on 2026-12-23.
- `boards_test.go` › "The run book names the Board at team start and closes it at wind-down": step 8 of the run book now
  closes the Board with `cajex_close_board`, so the test looks for that instead of `board close`. The order checks are
  unchanged. Decided by the lead on 2026-12-23.
- After these changes US-01, US-03 and the run book test were run three times, then the full suite once: all green.
