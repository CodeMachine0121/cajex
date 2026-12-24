# Agent Wake — Requirements Brief

## Goal
Work between agents goes on by itself. An idle agent that is asked something, answered, or told that its Sub-agent has
finished or stands still is woken by Cajex and takes it from there, without the Developer stepping in and without one
agent passing messages on for the others. This holds between any two agents of a Project, also when they run different
Agent Programs: Claude Code, Antigravity, Codex and OpenCode.

## Current State
**Foundation exists** — agents of one Project can already start Sub-agents on a chosen Agent Program, write to any
teammate directly, and report their result to their parent. What arrives while an agent is idle waits until something
else makes that agent work again, so the Developer has to step in, or the agent has to keep checking by itself.

## Changes to Earlier Behavior
| Earlier feature | Previously | Now | Why |
|---|---|---|---|
| 2026-12-09-orchestrator-mcp | An idle agent is never woken by a message | It is woken by a Request, a Reply, a Result Report or a Quiet Notice | Finished work must not wait for the Developer |
| 2026-12-23-agent-team-tools | Waking an idle Parent Agent was left out; it sees a Quiet Notice when it works again | A Quiet Notice wakes it | A stuck Sub-agent is dealt with at once |
| 2026-12-23-agent-team-tools | Any message from its Parent Agent makes a Sub-agent owe a Result Report again | Only a Request does | A "thank you" would otherwise lead to a Quiet Notice and wake the parent for nothing |

## Requirements
- An idle agent is woken when it receives a Request, a Reply to its Request, a Result Report or a Quiet Notice.
- An agent that is working, or waits for the Developer's answer, is not disturbed; it gets what arrived once it is done.
- What the Developer has begun to type to an agent is neither sent nor lost when that agent is woken.
- Conversations end by themselves: answering an answer, and a note marked "for information", wake nobody. There is no
  new limit on how often an agent may be woken.
- Any two agents of the same Project can wake each other, whatever their role and whichever of the four Agent Programs
  they run.
- Nothing is lost and nothing is shown twice. An agent that cannot be woken is made known.
- Frozen, waiting and resumed agents get what arrived as soon as they can work.
- Waking is on by default; the Developer can turn it off.
- Waking Codex is released on the strength of its documentation and shown as "not yet tried".

## Examples (Specification by Example)

### Rule 1: an idle agent is woken when something needs it
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | tester is idle | coder asks tester to test | tester starts on it without the Developer |
| 2 (happy) | lead is idle, waiting for its Sub-agent coder | coder reports its result | lead starts working and sees the report |
| 3 (happy) | lead is idle; its Sub-agent coder stands still without a report | lead receives the Quiet Notice | lead starts working and sees the notice |
| 4 (boundary) | tester is just finishing | coder's Request arrives at that moment | tester still handles it |
| 5 (exception) | the Developer has half typed a text to the idle tester | coder asks tester to test | tester starts on it; the half-typed text is still there and was not sent |

### Rule 2: a busy agent is not disturbed
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 6 (happy) | tester is working | coder's Request arrives | tester finishes what it does, then handles the Request |
| 7 (boundary) | tester is working and 3 Requests have arrived | tester finishes | tester is woken once and sees all 3, oldest first |
| 8 (exception) | tester waits for the Developer's permission | coder's Request arrives | the question stays unanswered; tester handles the Request after the Developer has answered and it is done |

### Rule 3: conversations end by themselves
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 9 (happy) | tester asked coder something and is idle | coder replies | tester is woken |
| 10 (boundary) | tester asked coder something; coder already replied "started" and tester is idle again | coder replies "done" to the same Request | tester is woken again |
| 11 (exception) | coder replied to tester's Request and is idle | tester replies "thank you" to that Reply | coder is not woken; the message waits for it |
| 12 (exception) | reviewer is idle | coder sends reviewer a note for information | reviewer is not woken; it sees the note when it works next |
| 13 (exception) | coder reported its result to lead and is idle | lead replies "thank you" to the report | coder is not woken and owes no new Result Report |

### Rule 4: Agent Programs can be mixed
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 14 (happy) | lead runs Claude Code and is idle; its Sub-agent coder runs Antigravity | coder reports its result | lead is woken |
| 15 (happy) | coder runs Antigravity; tester runs Codex and is idle; both are Sub-agents of lead | coder asks tester to test | tester is woken; lead is not |
| 16 (boundary) | any two of the four programs, also twice the same; the receiver is idle | one asks the other | the receiver is woken |
| 17 (exception) | the receiver runs Junie | an agent sends it a Request | the message is kept; the sender is told at once that the receiver is not woken by itself |

### Rule 5: nothing is lost
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 18 (happy) | tester was woken for a Request | tester starts on it | only now the Request counts as read; tester does not get it a second time |
| 19 (boundary) | waking tester failed twice | the third try works | tester handles the Request; nobody is warned |
| 20 (exception) | waking tester, a Sub-agent of lead, failed three times in a row | — | the Request stays unread, tester is shown as "cannot be woken", and lead is told |
| 21 (exception) | tester has ended | coder sends it a Request | coder is told at once that tester has ended |

### Rule 6: freezing, waiting and resuming
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 22 (exception) | the Project is frozen; idle tester has an unread Request | the Developer thaws it | tester is woken then, not before |
| 23 (exception) | tester still waits for a free place | coder sends it a Request | tester handles it once it has started |
| 24 (boundary) | Cajex was restarted; tester has an unread Request, coder has none | the Developer resumes the Project | tester is woken; coder is not |

### Rule 7: reach and switch
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 25 (exception) | two agents of different Projects | one writes to the other | refused, as today |
| 26 (exception) | the Developer turned waking off; tester is idle | coder asks tester to test | tester is not woken; the message waits, as today |
| 27 (happy) | the Developer chose nothing | — | waking is on |

### Rule 8: Codex is marked until it has been tried
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 28 (happy) | waking Codex has never been tried on a real installation | someone looks at the Agent Programs | waking Codex is shown as "not yet tried" |
| 29 (exception) | waking a Codex agent fails three times in a row | — | it is treated as in example 20; other agents are not affected |

## Out of Scope
- Waking Junie agents.
- Waking agents of another Project.
- A new limit on how often agents wake each other. The Message Rate Limit and freezing stay as they are.
- Sending one message to several agents at once, and a shared task list.
- Handing work over by itself when an Agent Program's Allowance is used up.
- Telling the Developer about an idle agent that nobody has written to.

## Open Decisions
None. Smaller choices made without asking are listed as assumptions in the PRD.

## Context / Background
- Decisions of the owner (2026-12-24): no limit on waking, conversations end by rule instead; a message wakes unless
  its sender marks it as for information; Codex, which is not installed on the owner's machine, is built from its
  documentation and shown as not yet tried; Junie is left out.
- Tried on the owner's machine on 2026-12-24: idle Claude Code and Antigravity agents were woken and answered; an idle
  OpenCode agent was woken, but its small local model could not finish an answer. Half-typed text survived in all three.
  A team of mixed programs has not been tried from end to end.
- Picture of the whole: `works/agent-wake/index.html` in the folder that holds this repository.
- Example 13 was added after the owner confirmed the other 28; see the third change to earlier behavior.
- Process: Tier 2.
