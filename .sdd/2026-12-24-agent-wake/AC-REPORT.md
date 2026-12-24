# AC Report — Agent Wake

- **Result: FAIL.** 27 of 34 scenarios pass. All failures have one cause, a bug in the implementation (below).
- **Verified commit:** `f85bc29` (implementation `487e3e2` and the tests on top), 2026-12-24, macOS.
- **Commands:** `go test -tags acceptance ./test/acceptance/...`, split into 6 independent parts side by side (3 min).
- **`TestAgentWake_`:** 5 of 11 test functions pass; 27 of 34 scenarios, 5 of 6 further cases.
- **Existing suite:** 172 of 174 test functions pass (174 of 174 before the feature); 5 subtests fail, one of them new.
- **Flaky:** none. The same wake tests failed in two full runs.
- Codex, like every program here, is a stand-in: this says nothing about a real Codex.

## The bug: a Codex agent can never be woken

| | |
|---|---|
| Expected | Below `cajex codex-host`, `codex app-server --listen unix://<agent's files>/codex.sock` runs, and the screen gets `--remote` (ARCH 4.6). A Request wakes the idle agent (PRD, "Every program wakes every program"). |
| Actual | The agent runs `codex --no-daemon …`, the way out for a server that does not start. No socket exists, every try fails, and the agent ends as `cannot be woken`. |

**Cause.** The agent's files folder `<Cajex Home>/agents/<agent id>/` is not there when a Codex agent starts. The folder
of a Claude Code agent is there, with its launch files. The host cannot open `codex-server.log` in it and gives up on the
server. Run by hand with a socket in a missing folder, the host says so; with an existing folder it starts both programs
correctly:

```
cajex: this agent cannot be woken: open <folder>/codex-server.log: no such file or directory
```

Log of the Daemon, three times per agent:

```
WARN wake an agent program=codex error="exit status 1: dial unix <home>/agents/<id>/codex.sock: connect: no such file or directory"
```

**Nothing else was found behind it.** In a throw-away copy where only this folder was made before the host ran, all of
`TestAgentWake_`, `TestSessionReport_`, `TestAgentProgram_` and `TestAgentTeam_US02` passed. That copy is not the verified
commit; the suite has to be run again after the fix.

## Scenario → result

| Story | Scenario | Result |
|---|---|---|
| US-01 | A Request wakes an idle agent | PASS |
| US-01 | A Result Report wakes the Parent Agent | PASS |
| US-01 | A Quiet Notice wakes the Parent Agent | PASS |
| US-01 | A Request arrives at the moment an agent finishes | PASS |
| US-01 | The Developer has half typed a text | **FAIL** — codex |
| US-02 | A Request arrives while the agent works | **FAIL** — codex |
| US-02 | Several Requests arrive while the agent works | PASS |
| US-02 | The agent waits for the Developer's permission | **FAIL** — codex |
| US-03 | A Reply wakes the one who asked | PASS |
| US-03 | A second Reply to the same Request wakes again | PASS |
| US-03 | A Reply to a Reply wakes nobody | PASS |
| US-03 | A Note wakes nobody | PASS |
| US-03 | A Reply to a Result Report wakes nobody and asks for nothing | PASS |
| US-03 | A new Request makes a Sub-agent owe a Result Report again | PASS |
| US-03 | A Reply must answer something the sender received | PASS |
| US-04 | Antigravity reports to Claude Code | PASS |
| US-04 | Sub-agents on different programs work together directly | **FAIL** — receiver on Codex |
| US-04 | Every program wakes every program (16 pairs) | **FAIL** — 4 of 16 pairs: receiver Codex |
| US-04 | The receiver runs a program that cannot be woken | PASS |
| US-04 | The team list says who can be woken | PASS |
| US-05 | A Request counts as read once the agent works on it | **FAIL** — codex |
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
| US-08 | Waking Codex does not work | **FAIL** — no try reaches Codex |
| Edge | The Developer interrupts a working agent (PRD §4), on each of the 4 programs | **FAIL** — codex |
| Edge | The agent reads its Inbox before it finishes (PRD §4) | PASS |
| Edge | The agent reads its Inbox while it is being woken (PRD §4) | PASS |
| Edge | The agent ends while it is being woken (PRD §4) | PASS |
| Edge | `--agent-wake`, `--wake-wait` (ARCH 7.3) | PASS |
| Edge | The Messages View shows the kind (PRD §5) | PASS |

Failure output, the same for every waking case:

```
timed out waiting for tester to start working (turn 2)
tester: {Working:false Turns:[{Cause:task Seen:[] Ended:true}] Wakes:[] Disturbed:[] Typed: Problems:[]}
```

"Waking Codex does not work": `"[]" should have 3 item(s), but has 0` — the tries fail before they reach Codex.

## Existing tests that fail

All with `Codex is told to resume`: expected first argument `resume`, actual `--no-daemon` — the same bug.

- `TestSessionReport_US03` › A Codex agent that reported its session is resumed into it
- `TestSessionReport_US05` › A nested Codex session is ignored
- `TestSessionReport_US05` › A report from a second copy of Codex run beneath the agent is refused (new; the refusal works,
  the resume after it fails)
- `TestSessionReport_US05` › The first report made as the program starts is not lost
- `TestSessionReport_US05` › An outer Codex thread in the Daemon's environment does not hide a Codex agent's reports

## Tests changed since prepared

Three corrections and one added test; each with the sentence it rests on in `AC-PLAN.md`, "Changes since prepared".
