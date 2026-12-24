# AC Report — Agent Wake

- **Result: PASS.** 34 of 34 scenarios and 6 of 6 further cases pass.
- **Verified commit:** `ea27d69`, 2026-12-24, macOS.
- **Commands:** `go test -tags acceptance ./test/acceptance/...`, split into 6 independent parts side by side (3 min).
- **`TestAgentWake_`:** 11 of 11 test functions pass.
- **Existing suite:** 174 of 174 test functions pass, as before the feature. None was skipped.
- **Flaky:** none seen. `TestAgentWake_` and `TestSessionReport_` passed two more times each.
- **Not shown by this run:** every Agent Program is a stand-in, so it says nothing about a real Codex, which is still
  `not yet tried`. The OpenCode plugin and the hook entries written for Codex and Antigravity are left to unit tests, also
  the plugin giving a refused text again.

## Scenario → result

| Story | Scenario | Result |
|---|---|---|
| US-01 | A Request wakes an idle agent | PASS |
| US-01 | A Result Report wakes the Parent Agent | PASS |
| US-01 | A Quiet Notice wakes the Parent Agent | PASS |
| US-01 | A Request arrives at the moment an agent finishes | PASS |
| US-01 | The Developer has half typed a text | PASS |
| US-02 | A Request arrives while the agent works | PASS |
| US-02 | Several Requests arrive while the agent works | PASS |
| US-02 | The agent waits for the Developer's permission | PASS |
| US-03 | A Reply wakes the one who asked | PASS |
| US-03 | A second Reply to the same Request wakes again | PASS |
| US-03 | A Reply to a Reply wakes nobody | PASS |
| US-03 | A Note wakes nobody | PASS |
| US-03 | A Reply to a Result Report wakes nobody and asks for nothing | PASS |
| US-03 | A new Request makes a Sub-agent owe a Result Report again | PASS |
| US-03 | A Reply must answer something the sender received | PASS |
| US-04 | Antigravity reports to Claude Code | PASS |
| US-04 | Sub-agents on different programs work together directly | PASS |
| US-04 | Every program wakes every program (16 pairs) | PASS |
| US-04 | The receiver runs a program that cannot be woken | PASS |
| US-04 | The team list says who can be woken | PASS |
| US-05 | A Request counts as read once the agent works on it | PASS |
| US-05 | The third try works | PASS |
| US-05 | Three tries in a row fail | PASS |
| US-05 | A Root Agent cannot be woken | PASS |
| US-05 | The agent works again | PASS |
| US-05 | The receiver has ended | PASS |
| US-06 | A frozen Project | PASS |
| US-06 | The receiver waits in the Spawn Queue | PASS |
| US-06 | A resumed Project | PASS |
| US-07 | Agent Wake is on by default | PASS |
| US-07 | The Developer turned Agent Wake off | PASS |
| US-07 | Agents of different Projects | PASS |
| US-08 | Waking Codex is marked | PASS |
| US-08 | Waking Codex does not work | PASS |
| Edge | The Developer interrupts a working agent (PRD §4), on each of the 4 programs | PASS |
| Edge | The agent reads its Inbox before it finishes (PRD §4) | PASS |
| Edge | The agent reads its Inbox while it is being woken (PRD §4) | PASS |
| Edge | The agent ends while it is being woken (PRD §4) | PASS |
| Edge | `--agent-wake`, `--wake-wait` (ARCH 7.3) | PASS |
| Edge | The Messages View shows the kind (PRD §5) | PASS |

## Rounds

| Round | Commit | Result |
|---|---|---|
| 1 | `f85bc29` | FAIL: 27 of 34 scenarios, 5 of 6 further cases, 172 of 174 existing test functions |
| 2 | `ea27d69` | PASS |

**Round 1, one bug.** A Codex agent could never be woken: its files folder `<Cajex Home>/agents/<agent id>/` did not exist
when it started, so the Codex host could not open `codex-server.log` there, gave up on the private server and ran Codex
with `--no-daemon`. For the same reason 5 Codex subtests of `TestSessionReport_US03` and `_US05` found `--no-daemon` in
front of `resume`. Fixed in `ea27d69`.

## Tests changed since prepared

Three corrections and one added test, all before round 1's final run; each with the sentence it rests on in `AC-PLAN.md`,
"Changes since prepared". The fix changed no test (`git diff ad6a9f9 ea27d69 -- test` is empty).
