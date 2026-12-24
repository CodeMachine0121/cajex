# Product Requirements Document (PRD) — Agent Wake

**Status:** Finalized (approved by the owner 2026-12-24)
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** Agents of one Project can already write to each other directly, but an idle agent does not
  notice what arrives. A finished Sub-agent reports to a Parent Agent that is not looking, the team stands still, and
  the Developer has to wake agents by hand, or every agent has to keep checking its Inbox by itself.
- **Expected Outcome:**
  - From handing out the work to the last Result Report, a team goes on without the Developer waking anyone.
  - Agents running Claude Code, Antigravity, Codex and OpenCode wake each other in any combination.
  - No agent has to keep checking its Inbox while it waits.
- **Out of Scope:**
  - Waking Junie agents; waking agents of another Project.
  - A new limit on how often agents wake each other. The Message Rate Limit and the Kill Switch stay as they are.
  - One message to several agents at once; a shared task list.
  - Handing work over by itself when an Agent Program's Allowance is used up.
  - Telling the Developer about an idle agent that nobody has written to.

### Changes to Earlier Behavior

| Earlier feature | Previously | Now | Why |
| :--- | :--- | :--- | :--- |
| 2026-12-09-orchestrator-mcp | An idle agent is never woken by a Message | It is woken by a Request, a Reply to its Request, a Result Report or a Quiet Notice | Finished work must not wait for the Developer |
| 2026-12-09-orchestrator-mcp | A Message counts as read once it has been handed out | It counts as read once the agent has started working on it | A Message must not be lost when waking fails half-way |
| 2026-12-23-agent-team-tools, Out of Scope and US-04 | An idle Parent Agent is not woken by a Quiet Notice | It is woken | A stuck Sub-agent is dealt with at once |
| 2026-12-23-agent-team-tools, §4 Quiet Notice | Any Message from its Parent Agent makes a Sub-agent owe a Result Report again | Only a Request does; typing to it still does too | A "thank you" would lead to a Quiet Notice and wake the parent for nothing |

---

## 2. User Personas

- **Primary Role(s):**
  - The **Agent**, as Parent Agent or Sub-agent, which hands work to teammates and waits for them.
  - The **Developer**, who starts the work, is often away, and wants to find it finished.
- **Usage Context:** the Developer's own machine with the Daemon running; one Project with several agents, often on
  different Agent Programs, working for hours without anyone watching.

---

## 3. User Stories & Acceptance Criteria

In every scenario the agents belong to the same Project, Agent Wake is on, and "tester", "coder", "reviewer" and "lead"
run one of the four Agent Programs that can be woken, unless said otherwise. "tester" and "coder" are Sub-agents of
"lead". A Message is a Request unless its sender says otherwise.

### US-01 — Go on when something arrives [P0]
**As an** Agent, **I want** to be woken when a teammate needs me or has finished, **so that** work goes on without the
Developer.

```gherkin
Scenario: A Request wakes an idle agent
  Given "tester" is idle
  When "coder" sends "tester" the Request "please test the login"
  Then "tester" starts working without the Developer doing anything
  And "tester" sees the Request "please test the login" and that it came from "coder"

Scenario: A Result Report wakes the Parent Agent
  Given "lead" is idle
  When "coder" sends its Result Report
  Then "lead" starts working
  And "lead" sees the Result Report of "coder"

Scenario: A Quiet Notice wakes the Parent Agent
  Given "lead" is idle
  And "coder" owes a Result Report
  When "lead" receives a Quiet Notice about "coder"
  Then "lead" starts working
  And "lead" sees the Quiet Notice

Scenario: A Request arrives at the moment an agent finishes
  Given "tester" is just finishing its work
  When the Request of "coder" arrives at that moment
  Then "tester" sees the Request without the Developer doing anything
  And "tester" sees it once

Scenario: The Developer has half typed a text
  Given "tester" is idle
  And the Developer has typed "check the" to "tester" without sending it
  When "coder" sends "tester" a Request
  Then "tester" starts working on the Request
  And "check the" still stands where the Developer typed it
  And "check the" has not been sent to "tester"
```

### US-02 — Not be disturbed while working [P0]
**As an** Agent, **I want** what arrives to wait until I am done, **so that** my work and the Developer's answers are
not mixed up with it.

```gherkin
Scenario: A Request arrives while the agent works
  Given "tester" is working
  When "coder" sends "tester" a Request
  Then the work of "tester" is not interrupted
  And "tester" sees the Request once it has finished that work

Scenario: Several Requests arrive while the agent works
  Given "tester" is working
  And 3 Requests for "tester" have arrived since it started
  When "tester" finishes that work
  Then "tester" is woken once
  And "tester" sees the 3 Requests, oldest first

Scenario: The agent waits for the Developer's permission
  Given "tester" waits for the Developer to allow an action
  When "coder" sends "tester" a Request
  Then the question to the Developer is still open and unanswered
  And "tester" sees the Request after the Developer has answered and "tester" has finished
```

### US-03 — Let conversations end by themselves [P0]
**As the** Developer, **I want** agents not to wake each other out of politeness, **so that** they do not use up
Allowance for nothing.

```gherkin
Scenario: A Reply wakes the one who asked
  Given "tester" sent "coder" a Request
  And "tester" is idle
  When "coder" sends a Reply to that Request
  Then "tester" starts working
  And "tester" sees the Reply and which Request it answers

Scenario: A second Reply to the same Request wakes again
  Given "tester" sent "coder" a Request
  And "coder" already sent the Reply "started"
  And "tester" is idle again
  When "coder" sends the Reply "done" to the same Request
  Then "tester" starts working
  And "tester" sees the Reply "done"

Scenario: A Reply to a Reply wakes nobody
  Given "coder" sent a Reply to a Request of "tester"
  And "coder" is idle
  When "tester" sends the Reply "thank you" to that Reply
  Then "coder" stays idle
  And "thank you" waits unread in the Inbox of "coder"

Scenario: A Note wakes nobody
  Given "reviewer" is idle
  When "coder" sends "reviewer" the Note "the names have changed"
  Then "reviewer" stays idle
  And "reviewer" sees the Note the next time it works

Scenario: A Reply to a Result Report wakes nobody and asks for nothing
  Given "coder" sent "lead" its Result Report
  And "coder" is idle
  When "lead" sends the Reply "thank you" to that Result Report
  Then "coder" stays idle
  And "coder" owes no new Result Report
  And "lead" receives no Quiet Notice about "coder"

Scenario: A new Request makes a Sub-agent owe a Result Report again
  Given "coder" sent "lead" its Result Report
  And "coder" is idle
  When "lead" sends "coder" a Request
  Then "coder" starts working
  And "coder" owes a new Result Report

Scenario: A Reply must answer something the sender received
  Given "coder" sent "tester" a Request
  When "reviewer" sends a Reply to that Request
  Then the Reply is refused, saying that "reviewer" did not receive that Message
  And "coder" stays as it was
```

### US-04 — Work in a team of different Agent Programs [P0]
**As the** Developer, **I want** agents on different Agent Programs to wake each other, **so that** I can give each task
to the program that suits it.

```gherkin
Scenario: Antigravity reports to Claude Code
  Given "lead" runs Claude Code and is idle
  And "coder" runs Antigravity
  When "coder" sends its Result Report
  Then "lead" starts working
  And "lead" sees the Result Report of "coder"

Scenario: Sub-agents on different programs work together directly
  Given "coder" runs Antigravity
  And "tester" runs Codex and is idle
  And "lead" is idle
  When "coder" sends "tester" a Request
  Then "tester" starts working
  And "lead" stays idle

Scenario Outline: Every program wakes every program
  Given "sender" runs <sender program>
  And "receiver" runs <receiver program> and is idle
  When "sender" sends "receiver" a Request
  Then "receiver" starts working
  And "receiver" sees the Request

  Examples:
    | sender program | receiver program |
    | Claude Code    | Claude Code      |
    | Claude Code    | Antigravity      |
    | Claude Code    | Codex            |
    | Claude Code    | OpenCode         |
    | Antigravity    | Claude Code      |
    | Antigravity    | Antigravity      |
    | Antigravity    | Codex            |
    | Antigravity    | OpenCode         |
    | Codex          | Claude Code      |
    | Codex          | Antigravity      |
    | Codex          | Codex            |
    | Codex          | OpenCode         |
    | OpenCode       | Claude Code      |
    | OpenCode       | Antigravity      |
    | OpenCode       | Codex            |
    | OpenCode       | OpenCode         |

Scenario: The receiver runs a program that cannot be woken
  Given "helper" runs Junie
  When "coder" sends "helper" a Request
  Then the Request waits unread in the Inbox of "helper"
  And "coder" is told "helper is not woken by itself; it sees the message when it reads its inbox"

Scenario: The team list says who can be woken
  Given "tester" runs OpenCode
  And "helper" runs Junie
  When "coder" lists the agents of its Project
  Then "tester" is listed as woken by messages
  And "helper" is listed as not woken by messages
```

### US-05 — Lose nothing [P0]
**As an** Agent, **I want** to know that what I sent arrives, or be told when it cannot, **so that** I do not wait for
nothing.

```gherkin
Scenario: A Request counts as read once the agent works on it
  Given "tester" is being woken for a Request
  And "tester" has not started working yet
  Then the Request still counts as unread
  When "tester" starts working on it
  Then the Request counts as read
  And "tester" does not see it a second time

Scenario: The third try works
  Given waking "tester" for a Request failed 2 times in a row
  When the third try works
  Then "tester" sees the Request
  And "tester" is not shown as "cannot be woken"
  And "lead" is told nothing

Scenario: Three tries in a row fail
  Given waking "tester" for a Request failed 2 times in a row
  When the third try fails
  Then the Request still counts as unread
  And "tester" is shown as "cannot be woken" to the Developer and in the team list
  And "lead" receives one notice saying that "tester" cannot be woken

Scenario: A Root Agent cannot be woken
  Given "lead" was started by the Developer
  When waking "lead" fails 3 times in a row
  Then "lead" is shown as "cannot be woken" to the Developer
  And no agent receives a notice about it

Scenario: The agent works again
  Given "tester" is shown as "cannot be woken"
  And a Request for "tester" is unread
  When the Developer types to "tester" and it starts working
  Then "tester" sees the Request
  And "tester" is no longer shown as "cannot be woken"

Scenario: The receiver has ended
  Given "tester" has ended
  When "coder" sends "tester" a Request
  Then "coder" is told that "tester" has ended and will not answer
```

### US-06 — Get it as soon as I can work [P0]
**As an** Agent that cannot work right now, **I want** what arrived to reach me once I can, **so that** nothing has to
be sent again.

```gherkin
Scenario: A frozen Project
  Given the Project is frozen
  And "tester" was idle and has an unread Request
  Then "tester" is not woken
  When the Developer thaws the Project
  Then "tester" starts working and sees the Request

Scenario: The receiver waits in the Spawn Queue
  Given "tester" waits in the Spawn Queue
  When "coder" sends "tester" a Request
  And "tester" starts when a place frees up
  Then "tester" sees its Task and the Request without the Developer doing anything

Scenario: A resumed Project
  Given the Daemon was restarted
  And "tester" has an unread Request
  And "coder" has nothing unread
  When the Developer resumes the Project
  Then "tester" starts working and sees the Request
  And "coder" stays idle
```

### US-07 — Stay in charge of waking [P1]
**As the** Developer, **I want** to turn waking off and keep Projects apart, **so that** agents never work when or where
I do not want it.

```gherkin
Scenario: Agent Wake is on by default
  Given the Developer chose nothing about Agent Wake when starting the Daemon
  And "tester" is idle
  When "coder" sends "tester" a Request
  Then "tester" starts working

Scenario: The Developer turned Agent Wake off
  Given the Developer turned Agent Wake off when starting the Daemon
  And "tester" is idle
  When "coder" sends "tester" a Request
  Then "tester" stays idle
  And the Request waits unread in the Inbox of "tester"
  And "coder" is told that "tester" is not woken by itself

Scenario: Agents of different Projects
  Given "coder" belongs to the Project "shop"
  And "writer" belongs to the Project "blog" and is idle
  When "coder" sends "writer" a Request
  Then it is refused, saying that there is no such agent
  And "writer" stays idle
```

### US-08 — Know what has not been tried [P1]
**As the** Developer, **I want** to see that waking Codex has never been tried on a real installation, **so that** I know
what I rely on.

```gherkin
Scenario: Waking Codex is marked
  Given waking Codex has never been tried on a real installation
  When the Developer or an agent looks at the Agent Programs
  Then waking agents on Codex is shown as "not yet tried"
  And waking agents on Claude Code, Antigravity and OpenCode is shown without that mark

Scenario: Waking Codex does not work
  Given "tester" runs Codex
  And "reviewer" runs Claude Code and is idle
  When waking "tester" fails 3 times in a row
  Then "tester" is shown as "cannot be woken"
  And "lead" receives one notice saying that "tester" cannot be woken
  And a Request to "reviewer" still wakes "reviewer"
```

---

## 4. Business Flow & Logic

- **Flow:** a Message, Result Report or Quiet Notice arrives → it is kept unread in the receiver's Inbox → does it wake?
  → is the receiver idle? → the receiver is woken and sees everything unread → once it works, that counts as read.
- **What wakes:**

  | What arrives | Wakes an idle receiver |
  | :--- | :--- |
  | Request (also a Message whose sender said nothing about it) | yes |
  | Reply to a Request | yes, every one |
  | Reply to a Reply, a Note, a Result Report or a Quiet Notice | no |
  | Note | no |
  | Result Report | yes |
  | Quiet Notice, and the notice that a Sub-agent cannot be woken | yes |

- **Core Business Rules:**
  - **Who.** Any agent of a Project may wake any other agent of that Project by writing to it, whatever their places in
    the team. Cajex passes on what was written and never judges or changes it; no agent stands in between.
  - **Idle.** An agent is idle when it has finished what it was doing and would wait for the next input. Working and
    waiting for the Developer's answer or permission are not idle.
  - **Seeing.** A woken agent sees everything unread, oldest first, also what would not have woken it. For each it sees
    the sender, whether it is a Request, a Reply or a Note, and what a Reply answers.
  - **A Reply** may only answer something its sender received. A question back is a new Request.
  - **Guidance.** Agents are told to use a Request only when the receiver has to do something, not to send thanks or bare
    confirmations, to write a Message so that it can be understood without their own conversation (what to do, which
    files or changes), to settle details among themselves, and to ask their Parent Agent before changing the scope.
  - **No waiting loops.** Agents are told to end their turn when they wait for a teammate, instead of checking their Inbox
    again and again. Where waking is off or not possible, the earlier way of waiting still holds.
  - **Trying again.** Three tries for the same wake; then the agent is shown as "cannot be woken" until it works again.
    A later Request is tried anew. The Parent Agent is told once each time the mark appears.
  - **Limits.** The Message Rate Limit counts Requests, Replies and Notes as it counts Messages today. Being woken counts
    toward no limit.
- **Edge Cases:**
  - The agent reads its Inbox by itself just before it would be woken → it is not woken for what it has read.
  - The Developer interrupts a working agent → it is idle; whatever is unread and wakes, wakes it.
  - The agent ends while it is being woken → what it had not started on stays unread; this is no failed try.
  - The Daemon stops while an agent is being woken → what the agent had not started on is still unread afterwards.
  - The Agent Program's Allowance is used up → waking fails like any other failure and ends in "cannot be woken".

---

## 5. UI/UX Design & Interaction

- **Prototype Link:** none. The mechanism is pictured in `works/agent-wake/index.html`, outside this repository.
- **Key Interactions:**
  - An agent that could not be woken shows `cannot be woken` on its tile, where `no turn reminder` stands today, and in
    the list of agents on the command line.
  - The Messages View shows whether a Message is a Request, a Reply or a Note.
  - Looking at the Agent Programs shows for each whether its agents can be woken, and `not yet tried` for Codex.
  - An agent that is woken shows what arrived in its own conversation, so the Developer can follow why it works.

---

## 6. Non-Functional Requirements

- **Performance:** an idle agent is woken as soon as something arrives, not at a fixed interval. No time is promised or
  tested. An idle agent that waits uses no Allowance.
- **Security:**
  - Waking never answers a question or a permission request in the Developer's place.
  - Waking gives no agent more reach: it cannot see, type to or stop agents it could not before.
  - Only Cajex can wake an agent this way; whatever it needs for that is readable by the Developer's own account only
    and is gone once the agent has ended.
  - A woken agent keeps its Permission Level.
- **Compatibility:** Claude Code, Antigravity, Codex and OpenCode. A version of an Agent Program that cannot be woken is
  treated like Junie: its agents are listed as not woken by messages. The Developer's own sessions, which Cajex did not
  start, behave as before.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** each Agent Program's own way of being woken from outside.
- **What is known (2026-12-24, on the owner's machine):**

  | Agent Program | Tried | Still open |
  | :--- | :--- | :--- |
  | Claude Code | Woken several times in a row, also after being interrupted in its very first turn; half-typed text survived | Staying wakeable for hours: watched for about a minute only |
  | Antigravity | Woken and answered, also after being interrupted; Cajex can learn by itself how to reach the agent; half-typed text survived | The maker does not promise this way of waking |
  | OpenCode | Woken; half-typed text survived | A complete answer: the small local model failed |
  | Codex | Nothing, not installed; its maker documents a way to send a text to a running agent | Everything, including whether the Developer sees the work Cajex started |

- **Known Risks:**
  - A team of mixed programs has never run from end to end.
  - An update of an Agent Program may break waking. The agent is then shown as "cannot be woken" and nothing is lost.
  - Two agents that keep sending each other new Requests are not stopped. The Developer sees it in the Messages View and
    can freeze the Project.
  - A Sub-agent that idles while it waits for a teammate looks Quiet; its Parent Agent is woken once per quiet spell to
    look at it, even when nothing is wrong.
  - Agents may choose the wrong kind of Message. A Request sent as a Note is not acted on until the receiver works again.

---

## 8. Appendix

- Brief: `BRIEF.md` (same folder), with 29 examples; every one has a scenario above.
- **Assumptions** (made without asking, for the owner to confirm with this document):
  1. A Reply to a Result Report wakes nobody, and only a Request or typing makes a Sub-agent owe a new Result Report.
  2. Waking is tried three times; "cannot be woken" disappears as soon as the agent works again.
  3. A Message to an agent that has ended is still kept, because the agent may be resumed; the sender is told.
  4. A Reply to something one did not receive is refused.
  5. Agent Wake is switched on or off for the whole Daemon when it starts, like the Quiet Time.
- Related: `.sdd/2026-12-09-orchestrator-mcp/`, `.sdd/2026-12-11-multi-agent-program/`,
  `.sdd/2026-12-13-agent-session-resume/`, `.sdd/2026-12-23-agent-team-tools/`.
