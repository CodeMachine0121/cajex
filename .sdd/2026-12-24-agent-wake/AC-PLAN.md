# Acceptance Plan — Agent Wake

- **Tests:** `test/acceptance/agent_wake_test.go`, `agent_wake_edges_test.go`, `agent_wake_harness_test.go`, stand-in programs in `test/acceptance/standin/`
- **Run:** `go test -tags acceptance ./test/acceptance/ -run TestAgentWake_ -timeout 15m`
- **Prepared at:** 291d343 (edge cases: 279229c)
- **Last verify:** 2026-12-24 at a0bf63a — PASS, 34/34 scenarios and 13/13 further cases green; see `AC-REPORT.md`
- **In default test run:** no (build tag `acceptance`; `go test ./...` leaves them out. CI's acceptance job runs the whole tag, so the branch is not pushed before the feature is in)

First run on 2026-12-24: 34 scenarios, all `e2e`: **33 red, 1 already green, 0 broken**.

| Scenario (from PRD) | Level | Expected outcome | Data (from Given) | Test | First run | Verify |
|---|---|---|---|---|---|---|
| A Request wakes an idle agent | e2e | tester begins a turn because it was woken; its hook shows the text, `coder`, that it is a Request, and the message id; nothing was typed | lead, coder working, tester idle | `agent_wake_test.go` › `TestAgentWake_US01_GoOnWhenSomethingArrives` | red | green |
| A Result Report wakes the Parent Agent | e2e | lead begins a turn and sees the report and `coder` | lead idle | `agent_wake_test.go` › `TestAgentWake_US01_GoOnWhenSomethingArrives` | red | green |
| A Quiet Notice wakes the Parent Agent | e2e | lead begins a turn and sees `coder (<id>) has been quiet for …` | Quiet Time 4 s, coder owes a report | `agent_wake_test.go` › `TestAgentWake_US01_GoOnWhenSomethingArrives` | red | green |
| A Request arrives at the moment an agent finishes | e2e | each of 8 Requests sent while tester finishes is seen, exactly once, nothing typed | tester working | `agent_wake_test.go` › `TestAgentWake_US01_GoOnWhenSomethingArrives` | red | green |
| The Developer has half typed a text | e2e | tester is woken and sees the Request; its terminal received `check the` and nothing else | typed without Enter; on each of the 4 programs | `agent_wake_test.go` › `TestAgentWake_US01_GoOnWhenSomethingArrives` | red | green |
| A Request arrives while the agent works | e2e | no wake reaches tester during the turn, Request unread; seen once it has finished | tester woken by a first Request; on each of the 4 programs | `agent_wake_test.go` › `TestAgentWake_US02_NotDisturbedWhileWorking` | red | green |
| Several Requests arrive while the agent works | e2e | the 3 are shown together, oldest first, each once, with one wake or going on | tester working, 3 Requests | `agent_wake_test.go` › `TestAgentWake_US02_NotDisturbedWhileWorking` | red | green |
| The agent waits for the Developer's permission | e2e | nothing typed, no wake, Request unread; seen after the answer and the end of the turn | question on the screen; on each of the 4 programs | `agent_wake_test.go` › `TestAgentWake_US02_NotDisturbedWhileWorking` | red | green |
| A Reply wakes the one who asked | e2e | tester begins a turn and sees the Reply, that it is one, and the Request it answers | tester asked coder | `agent_wake_test.go` › `TestAgentWake_US03_ConversationsEndByThemselves` | red | green |
| A second Reply to the same Request wakes again | e2e | the second Reply begins another turn | first Reply `started` | `agent_wake_test.go` › `TestAgentWake_US03_ConversationsEndByThemselves` | red | green |
| A Reply to a Reply wakes nobody | e2e | coder begins no turn, `thank you` unread; companion: lead is woken afterwards | coder replied, idle | `agent_wake_test.go` › `TestAgentWake_US03_ConversationsEndByThemselves` | red | green |
| A Note wakes nobody | e2e | reviewer begins no turn, Note unread; companions: lead is woken; the next Request shows the Note first | reviewer idle | `agent_wake_test.go` › `TestAgentWake_US03_ConversationsEndByThemselves` | red | green |
| A Reply to a Result Report wakes nobody and asks for nothing | e2e | coder begins no turn, no Quiet Notice about it; companion: a later one about `buddy` arrives | Quiet Time 4 s, coder reported | `agent_wake_test.go` › `TestAgentWake_US03_ConversationsEndByThemselves` | red | green |
| A new Request makes a Sub-agent owe a Result Report again | e2e | coder is woken; going idle without a report leads to a Quiet Notice | Quiet Time 4 s, coder reported | `agent_wake_test.go` › `TestAgentWake_US03_ConversationsEndByThemselves` | red | green |
| A Reply must answer something the sender received | e2e | refused with `reviewer did not receive that message`; coder untouched; companion: tester's own Reply wakes coder | coder asked tester | `agent_wake_test.go` › `TestAgentWake_US03_ConversationsEndByThemselves` | red | green |
| Antigravity reports to Claude Code | e2e | lead is woken and sees the report of coder | lead claude-code, coder antigravity | `agent_wake_test.go` › `TestAgentWake_US04_DifferentAgentPrograms` | red | green |
| Sub-agents on different programs work together directly | e2e | tester is woken, lead begins no turn; companion: the report then wakes lead | coder antigravity, tester codex | `agent_wake_test.go` › `TestAgentWake_US04_DifferentAgentPrograms` | red | green |
| Every program wakes every program (16 pairs) | e2e | receiver is woken its own program's way and sees the Request and the sender | one pair of agents per example | `agent_wake_test.go` › `TestAgentWake_US04_DifferentAgentPrograms` | red | green |
| The receiver runs a program that cannot be woken | e2e | `notice` = `helper is not woken by itself; it sees the message when it reads its inbox`; Request unread | helper junie | `agent_wake_test.go` › `TestAgentWake_US04_DifferentAgentPrograms` | red | green |
| The team list says who can be woken | e2e | `wake` = `woken` for tester, `not_woken` for helper | tester opencode, helper junie | `agent_wake_test.go` › `TestAgentWake_US04_DifferentAgentPrograms` | red | green |
| A Request counts as read once the agent works on it | e2e | unread after the wake, read after the turn began, not shown in a later turn | tester begins no turn by itself; on each of the 4 programs | `agent_wake_test.go` › `TestAgentWake_US05_LoseNothing` | red | green |
| The third try works | e2e | 3 wakes, then a turn with the Request; no mark; lead was sent nothing | antigravity, 2 wakes ignored, Wake Wait 2 s | `agent_wake_test.go` › `TestAgentWake_US05_LoseNothing` | red | green |
| Three tries in a row fail | e2e | Request unread; `cannot be woken` in `cajex agent list` and on the tile; `cannot_be_woken` in the team list; lead woken by exactly one notice with the text of ARCH 7.2 | antigravity, all wakes ignored, Wake Wait 2 s | `agent_wake_test.go` › `TestAgentWake_US05_LoseNothing` | red | green |
| A Root Agent cannot be woken | e2e | mark in `cajex agent list`; no notice about lead; companion: a Sub-agent's failure does lead to a notice | lead antigravity, wakes ignored | `agent_wake_test.go` › `TestAgentWake_US05_LoseNothing` | red | green |
| The agent works again | e2e | the typed turn shows the Request; mark gone in both lists | tester marked | `agent_wake_test.go` › `TestAgentWake_US05_LoseNothing` | red | green |
| The receiver has ended | e2e | `notice` = `tester has ended and will not answer`; message kept | tester exited | `agent_wake_test.go` › `TestAgentWake_US05_LoseNothing` | red | green |
| A frozen Project | e2e | no turn while frozen, Request unread; companion: an agent of another Project is woken; after the thaw tester is woken and sees it | shop frozen, blog not | `agent_wake_test.go` › `TestAgentWake_US06_GetItOnceItCanWork` | red | green |
| The receiver waits in the Spawn Queue | e2e | tester is started with its Task and its first turn shows the Request | concurrency 3, tester queued | `agent_wake_test.go` › `TestAgentWake_US06_GetItOnceItCanWork` | already green — existing behavior | green |
| A resumed Project | e2e | tester is woken and sees the Request, coder begins no turn; companion: a Request then wakes coder | file record store, Daemon restarted | `agent_wake_test.go` › `TestAgentWake_US06_GetItOnceItCanWork` | red | green |
| Agent Wake is on by default | e2e | tester is woken | no setting about Agent Wake | `agent_wake_test.go` › `TestAgentWake_US07_StayInCharge` | red | green |
| The Developer turned Agent Wake off | e2e | no turn, Request unread, the `notice` of a receiver that is not woken; companion: the same on a Daemon with it on | `CAJEX_AGENT_WAKE=off` and `--agent-wake off` | `agent_wake_test.go` › `TestAgentWake_US07_StayInCharge` | red | green |
| Agents of different Projects | e2e | refused with `agent not found`; writer begins no turn; companion: a teammate wakes it | writer in blog | `agent_wake_test.go` › `TestAgentWake_US07_StayInCharge` | red | green |
| Waking Codex is marked | e2e | `wake_tried` false for codex only; `not yet tried` in the TUI's program picker | all programs installed | `agent_wake_test.go` › `TestAgentWake_US08_KnowWhatHasNotBeenTried` | red | green |
| Waking Codex does not work | e2e | mark, exactly one notice to lead; a Claude Code reviewer is still woken | tester codex, wakes ignored | `agent_wake_test.go` › `TestAgentWake_US08_KnowWhatHasNotBeenTried` | red | green |

- **Why red.** Setup succeeds in every test; then nobody is woken, or `kind`, `notice`, `wake`, the mark or
  `--agent-wake` does not exist. A test stops at its first missing outcome, so the steps after it have not run yet.
- **Already green.** A queued agent's first turn has always shown what arrived meanwhile (Turn Reminder). Kept as a guard.
- The refusal between Projects also exists today; that test is red only because of its companion (nobody is woken).

## Beyond the scenarios

Asked for by the lead on 2026-12-24, after the scenarios were prepared. In `agent_wake_edges_test.go`; all red.

| Case (source) | Expected outcome | Test | First run | Verify |
|---|---|---|---|---|
| The Developer interrupts a working agent (PRD §4), on each of the 4 programs | Esc ends the turn; the unread Request wakes the agent; nothing else is typed | `TestAgentWake_EdgeCases` | red | green |
| The agent reads its Inbox before it finishes (PRD §4) | it is not kept going or woken for it; companion: a later Request wakes it | `TestAgentWake_EdgeCases` | red | green |
| The agent reads its Inbox while it is being woken (PRD §4) | no further try, no mark, no notice; companion: another agent fails three tries meanwhile | `TestAgentWake_EdgeCases` | red | green |
| The agent ends while it is being woken (PRD §4) | the Request stays unread; no mark, no notice that it cannot be woken; same companion | `TestAgentWake_EdgeCases` | red | green |
| `--agent-wake`, `--wake-wait` (ARCH 7.3) | `on`, `off` and a duration are accepted; `maybe`, `0`, `-1s`, `soon` keep the Daemon from starting, as option and in the environment | `TestAgentWake_Settings` | red | green |
| The Messages View shows the kind (PRD §5) | the heading in `cajex messages` names request, note, reply | `TestAgentWake_TheDeveloperSeesTheKindOfAMessage` | red | green |

### Asked for after the first review

Same file, prepared on 2026-12-24 at 2a1a459, before the fix. Expected outcomes are the lead's.

| Case | Expected outcome | Test | First run | Verify |
|---|---|---|---|---|
| A refused hand-out is shown at the next one (OpenCode) | exactly its messages are unread again, then shown in order; earlier ones and another agent's stay read | `TestAgentWake_ARefusedHandOutIsNotLost` | red | green |
| The agent ends before it has seen a refused hand-out | the Request is unread after the restart and shown after the resume | `TestAgentWake_ARefusedHandOutIsNotLost` | red | green |
| A hand-out is refused every time | `cannot be woken` in both lists, the Request unread, exactly one notice to the parent; companion: another agent fails three tries meanwhile | `TestAgentWake_ARefusedHandOutIsNotLost` | red | green |
| A message cannot pass for another sender's, on each of the 4 programs and in `cajex messages` | a real heading copied into a body, with both line endings, starts no line; the text is complete | `TestAgentWake_AMessageCannotPassForAnotherSenders` | red | green |
| The Daemon stops while an agent is being woken, on each of the 4 programs | the Request is unread after the restart and wakes the agent after the resume | `TestAgentWake_TheDaemonStopsWhileAnAgentIsBeingWoken` | already green, kept as a guard | green |
| A call with the agent's token from outside its work reports a beginning or an end, on each of the 4 programs | an idle agent is still woken; a working one is still not disturbed; companion: lead is woken | `TestAgentWake_ACallFromOutsideTheAgentsWork` | red | green |
| A call from outside waits in the agent's place (Claude Code, OpenCode) | the agent is woken, the caller is not called | `TestAgentWake_ACallFromOutsideTheAgentsWork` | red | green |

- What such a call from outside is *shown* is not checked: older tests expect `cajex inbox --hook` to show messages there.
- OpenCode's stand-in plays the plugin's part, "refuse" included; the plugin file itself stays with the unit tests.

## Baseline of the existing suite
Run once on 2026-12-24 before the feature was in (this branch then stood on the specification only) and without `TestAgentWake_`, in three parts side by side on
macOS (about 4 minutes): all 174 test functions passed, none failed or was skipped. So any failure in it later comes
with the feature. The parts that use the Codex stand-ins changed after that were run again and passed.

## Shared seed
- None. Each test starts its own Daemon with an in-memory record store (the resumed Project: a file), its own Cajex Home
  and user home, and a throw-away git repository, and creates its agents through the public interface.

## Stand-ins
- Claude Code, Codex, OpenCode, Junie, Antigravity → `test/acceptance/standin`, one Go program under each usual name.
  Claude Code's runs the hooks of the settings file Cajex starts it with, `asyncRewake` included; the others call
  `cajex inbox --hook <protocol>` as ARCH 7.4 says. Antigravity's writes a connection file and answers `agentapi`,
  refusing a token given as an argument; Codex's answers `app-server`, `--remote` and `queue`.
- The three ways of being woken were tried on 2026-12-24 with a script in place of `cajex`: all begin a turn.

## Temporary connection change
- None.

## Decisions made without the developer
1. The existing suite is extended; no Docker, no other database (settled by the lead).
2. Every scenario is `e2e`, none is left to unit tests.
3. "Starts working" = the stand-in begins a turn because its own program's way of waking reached it, never because the
   test told it to. "Sees" = what Cajex's hooks print in that turn. "Unread" = the Developer's message list, which marks
   nothing read.
4. "Not woken" is checked after somebody else has been woken by something sent later, instead of after a fixed time.
5. Settings are given in the environment, which today's Daemon ignores, so that tests are red and not broken. Only
   `--agent-wake off` is also given as an option, as the Developer's own way.
6. Failed tries are played by Antigravity and Codex: a Claude Code whose waiter was released has none left to try.
7. Scenarios about not being disturbed, half-typed text and counting as read run on all four programs.
8. An existing test showed "no Turn Reminder" with OpenCode, which gets them now; it uses Junie instead.

## Left to unit tests (agreed with the lead)
- The OpenCode plugin file, the hook entries written for Codex and Antigravity, and too old program versions: the
  stand-ins call the hook commands themselves. Only Claude Code's wiring is used as written.

## Older stand-ins
- `writeStandIn` installs the shell stand-ins. As `codex` it puts `./standin` there, which runs the script beneath itself,
  plays the private server and leaves `--remote <socket>` out of what the script sees. All of them answer `--version`.

## Changes since prepared
Made at f85bc29, under the lead's leave to correct a stand-in or an expectation when PRD or ARCH clearly says so. No
expected outcome of a scenario changed.

| Test | Change | Rests on |
|---|---|---|
| Codex cases of `TestSessionReport_US03`, `_US05` (stand-in) | the older `codex` stand-in is a program named codex instead of a script, which runs as `sh` | ARCH 4.6: "the hook must come from a Codex process that is the host's **direct child**" |
| "Hooks are installed only where Cajex installs launch files today" | exactly one of the `SessionStart` hooks is the session report and all run this Cajex; before: there is only one hook | ARCH 4.5: `SessionStart` → `cajex inbox --hook claude-code`, and `cajex inbox --wait …` "on `SessionStart` and `UserPromptSubmit`". The older PRD asks only that "the session hook is in the agent's own launch settings" |
| "The program's Allowance is used up" (stand-in) | the older stand-ins tell their version and end | ARCH 7.4: the version is asked "never as an agent launch" |
| "A report from a second copy of Codex run beneath the agent is refused" | **added**: the refusal of nested programs was not tested below the host | ARCH 4.6: "with no other Codex process nearer to the caller" |
| "The Developer sees the kind of a message" | the heading is the last one above the text, which may be indented; before: the line right above an unindented text. No other present test expects unindented texts | the lead's message of 2026-12-24 after the first review: a body "may be indented" |
| Every test of `newTeamRig` (harness) | each stand-in is started once with `--version` before the Daemon runs; no expectation changed | agreed with the lead on 2026-12-24; the cause is in `AC-REPORT.md` |
