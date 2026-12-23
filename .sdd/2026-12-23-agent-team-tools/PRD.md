# Product Requirements Document (PRD) — Agent Team Tools

**Status:** Finalized (approved by the owner on 2026-12-23)
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (agent runtime, orchestrator, agent programs, review, Terminal UI, command line)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** An agent can start teammates, but it leads them half blind. It cannot find out which Agent
  Programs, models and how much Allowance it has to work with; it cannot see what a teammate was asked to do or how it
  is doing; and nobody is told when a teammate stops making progress. What it is already allowed to do to its own
  Agent Subtree (stop, type, review, merge, remove, close a Board) is out of reach of its Agent Tools.
- **Expected Outcome:**
  - With its Agent Tools alone, an agent takes a piece of work from choosing who does it to merging and cleaning up.
  - When the Developer asks for the best quality at the lowest spend, the agent has the facts to choose: installed
    programs, Reported Models and remaining Allowance.
  - A Sub-agent that goes Quiet or ends without a Result Report is known to its Parent Agent, which can hand the work
    to another agent without losing it.
- **Out of Scope:**
  - Freezing and thawing, starting and stopping the Daemon, registering and unregistering Projects, pairing devices,
    clearing Rate-limit Warnings: these stay with the Developer.
  - Choosing how hard a model thinks.
  - Recommending a model, a built-in list of popular models, or a built-in preference for value for money.
  - Deciding why an agent is stuck, or replacing it automatically.
  - Waking an idle Parent Agent; it sees a Quiet Notice as it sees any Message.
  - Telling the Developer about a Quiet Root Agent.
  - The phone app.

### Changes to Earlier Behavior

| Earlier feature | Previously | Now | Why |
| :--- | :--- | :--- | :--- |
| 2026-12-11-multi-agent-program, US-03 | With no Allowed Models, every model choice is refused | With no Allowed Models, any model may be named; a list the Developer sets still limits the choice | Choosing the model is the agent's job; Cajex does not curate models |
| 2026-12-09-review-page, US-07 | A Viewed Mark does not say who set it, and every mark counts as progress | A mark set by an agent shows its name; only the Developer's marks count as progress | The Developer must not mistake an agent's reading for their own |
| 2026-12-09-agent-authorization, US-05 | An agent may type to itself and to the agents below it | An agent may type only to the agents below it | Typing to itself serves no purpose |
| 2026-12-09-orchestrator-mcp | Nobody is told when a Sub-agent goes quiet | Its Parent Agent gets a Quiet Notice | Stuck work can be handed over |

---

## 2. User Personas

- **Primary Role(s):**
  - An **Agent** leading others: the agent the Developer talks to, or a Sub-agent that started its own.
  - The **Developer**, who says what they want in conversation, may limit the models, and reviews the result.
- **Usage Context:** the Developer's own machine with the Daemon running; several agents on different Agent Programs at
  work at once, often while the Developer is away.

---

## 3. User Stories & Acceptance Criteria

Unless a scenario says otherwise: the agent "lead" started "coder", and "coder" started "tester", so both are in
lead's Agent Subtree. The agent "other" works in the same Project outside it. The Developer has set no Allowed Models.
"coder" is running and has sent no Result Report. A refused action changes nothing. Quoted messages are exact.

### US-01 — See programs, models and Allowance [P0]
**As an** Agent, **I want** to see which Agent Programs I can use, their models and what is left of their Allowance,
**so that** I can choose who does the work.

```gherkin
Scenario: A program reports its models and Allowance
  Given Antigravity is installed and has 22% of its weekly Allowance left
  When "lead" looks at the Agent Programs
  Then Antigravity is shown as installed with the models it reports
  And its weekly Allowance is shown as 22% left with the time it resets
  And its Permission Levels are shown, and which program is the default

Scenario: An older figure says how old it is
  Given Claude Code's Allowance was last learned 40 minutes ago
  When "lead" looks at the Agent Programs
  Then Claude Code's Allowance is shown as learned 40 minutes ago

Scenario: An Allowance that was never learned is unknown
  Given Claude Code is installed and its Allowance was never learned
  When "lead" looks at the Agent Programs
  Then Claude Code's Allowance is shown as unknown
  And Claude Code's Permission Levels are still shown

Scenario: A program that cannot list its models says so
  Given Claude Code cannot list its models
  When "lead" looks at the Agent Programs
  Then Claude Code's models are shown as not listed by the program

Scenario: The Developer's limit is shown
  Given the Developer allows only "opus" on Claude Code
  When "lead" looks at the Agent Programs
  Then "opus" is shown as the only model that may be chosen for Claude Code

Scenario: A program that is not installed
  Given Codex is not installed
  When "lead" looks at the Agent Programs
  Then Codex is shown as not installed

Scenario: One program failing does not hide the others
  Given Junie fails to list its models
  When "lead" looks at the Agent Programs
  Then Junie's models are shown as failed, with the reason
  And Antigravity is shown with the models it reports

Scenario: A recent Allowance is reused
  Given Antigravity's Allowance was learned 59 seconds ago
  When "lead" looks at the Agent Programs
  Then that figure is shown and Antigravity is not asked again

Scenario: An old Allowance is learned again
  Given Antigravity's Allowance was learned more than 1 minute ago
  When "lead" looks at the Agent Programs
  Then Antigravity is asked again and the new figure is shown

Scenario: A fresh look can be asked for
  Given Antigravity's Allowance was learned 10 seconds ago
  When "lead" looks at the Agent Programs asking for fresh figures
  Then Antigravity is asked again and the new figure is shown
```

### US-02 — Choose any model within the Developer's limit [P0]
**As an** Agent, **I want** to name the model a teammate runs on, **so that** each piece of work gets the model that
fits it.

```gherkin
Scenario: Any model may be named when the Developer set no limit
  Given Claude Code cannot list its models
  When "lead" starts a Claude Code agent on the model "sonnet"
  Then the agent starts on the model "sonnet"

Scenario: The Developer's limit is kept
  Given the Developer allows only "opus" on Claude Code
  When "lead" starts a Claude Code agent on the model "sonnet"
  Then the start is refused with "model sonnet is not allowed for Claude Code; allowed: opus"
  And no agent is created

Scenario: A model the program did not report
  Given Junie reports its models and "nova-9" is not among them
  When "lead" starts a Junie agent on the model "nova-9"
  Then the agent starts on the model "nova-9"
  And the answer carries the reminder that Junie did not report "nova-9"

Scenario: The program's models cannot be learned
  Given Junie fails to list its models
  When "lead" starts a Junie agent on the model "nova-9"
  Then the agent starts on the model "nova-9"

Scenario: A name that cannot be a model name
  When "lead" starts a Claude Code agent on the model "--help"
  Then the start is refused with "--help is not a model name"
  And no agent is created

Scenario: The program's Allowance is used up
  Given Antigravity's known Allowance is 0% and resets at 18:00
  When "lead" starts an Antigravity agent
  Then the agent starts
  And the answer carries the reminder that Antigravity's Allowance is used up until 18:00

Scenario: A misspelled model name comes to light
  Given "lead" started "coder" on the misspelled model "sonet"
  When "coder" ends by itself because its program does not know the model
  Then "lead" receives a Quiet Notice holding the last output of "coder"
```

### US-03 — See how another agent is doing [P0]
**As an** Agent, **I want** to look at another agent, **so that** I know what it was asked to do and whether it is
getting anywhere.

```gherkin
Scenario: Looking at an agent of its own Agent Subtree
  Given "coder" has printed 250 lines
  When "lead" looks at "coder"
  Then "lead" sees the Task, state and last Result Report of "coder" and how long it has been Quiet
  And "lead" sees the last 100 lines "coder" printed, as plain text

Scenario: Looking at an agent outside its Agent Subtree
  When "lead" looks at "other"
  Then "lead" sees the Task, state and last Result Report of "other" and how long it has been Quiet
  And the output is shown as withheld

Scenario: The output is no longer kept
  Given "coder" has ended and its output is no longer kept
  When "lead" looks at "coder"
  Then "lead" sees the Task, state and last Result Report of "coder"
  And the output is shown as no longer kept

Scenario: An agent of another Project
  Given the agent "stranger" belongs to another Project
  When "lead" looks at "stranger"
  Then it is refused with "agent not found"
```

### US-04 — Learn that a teammate went Quiet [P0]
**As a** Parent Agent, **I want** to be told when a Sub-agent stops making progress, **so that** I can judge why and
hand the work over.

```gherkin
Scenario: A Sub-agent stays Quiet for the Quiet Time
  When the screen of "coder" has not changed for 2 minutes
  Then "lead" receives one Quiet Notice in its Inbox
  And the notice names "coder", how long it has been Quiet and its recent output
  And the notice gives no cause

Scenario: Just under the Quiet Time
  When the screen of "coder" has not changed for 1 minute 59 seconds
  Then "lead" has received no Quiet Notice

Scenario: A moving timer is activity
  Given only a running timer changes on the screen of "coder"
  When 2 minutes pass
  Then "lead" has received no Quiet Notice

Scenario: Drawing the same content again is not activity
  Given "coder" keeps drawing the same content again
  When 2 minutes pass
  Then "lead" receives one Quiet Notice

Scenario: One notice per quiet spell
  Given "lead" received a Quiet Notice about "coder"
  When "coder" stays Quiet for another 10 minutes
  Then "lead" has received no second Quiet Notice

Scenario: A new quiet spell
  Given "lead" received a Quiet Notice about "coder"
  And the screen of "coder" has changed since
  When the screen of "coder" has then not changed for 2 minutes
  Then "lead" receives a second Quiet Notice

Scenario: A Sub-agent ends without a Result Report
  When "coder" ends by itself
  Then "lead" receives a Quiet Notice saying that "coder" ended, with its last output

Scenario Outline: No Quiet Notice is due
  Given "coder" <situation>
  When 2 minutes pass
  Then "lead" has received no Quiet Notice

  Examples:
    | situation                                              |
    | has sent its Result Report and was given nothing since |
    | was stopped by "lead"                                  |
    | is frozen by the Developer                             |
    | is waiting in the Spawn Queue                          |

Scenario: Work given after a Result Report is watched again
  Given "coder" sent its Result Report
  And "lead" then sent "coder" a Message
  When the screen of "coder" has not changed for 2 minutes since that Message
  Then "lead" receives one Quiet Notice

Scenario: The Developer changes the Quiet Time
  Given the Developer set the Quiet Time to 5 minutes
  When the screen of "coder" has not changed for 2 minutes
  Then "lead" has received no Quiet Notice

Scenario: The Developer turns Quiet Notices off
  Given the Developer turned Quiet Notices off
  When the screen of "coder" has not changed for 10 minutes
  Then "lead" has received no Quiet Notice
  And looking at "coder" still shows it has been Quiet for 10 minutes

Scenario: A Root Agent goes Quiet
  Given "lead" was started by the Developer
  When the screen of "lead" has not changed for 2 minutes
  Then no Quiet Notice is sent

Scenario: Handing the work over
  Given "coder" is Quiet and its worktree holds uncommitted changes
  When "lead" stops "coder" and starts "coder-2" sharing the worktree of "coder"
  Then "coder-2" works in that worktree and the uncommitted changes are still there
```

### US-05 — Stop its own teammates [P0]
**As an** Agent, **I want** to stop agents of my Agent Subtree, **so that** finished or stuck agents do not linger.

```gherkin
Scenario: Stopping an agent with nobody running below it
  Given "tester" has ended
  When "lead" stops "coder"
  Then "coder" has ended
  And the answer names no agent as still running

Scenario: Agents below it keep running
  Given "tester" is running
  When "lead" stops "coder"
  Then "coder" has ended and "tester" is still running
  And the answer names "tester" as still running

Scenario: Stopping an agent and everyone below it
  Given "tester" is running
  When "lead" stops "coder" and everyone below it
  Then "coder" and "tester" have ended

Scenario: The agent has already ended
  Given "coder" has ended
  When "lead" stops "coder"
  Then "lead" is told that "coder" has ended, without an error

Scenario: Outside its Agent Subtree
  When "lead" stops "other"
  Then it is refused with "this action is for the Developer only, or for an agent on itself and the agents it started"
  And "other" is still running
```

### US-06 — Type to its own teammates [P1]
**As an** Agent, **I want** to type to an agent below me, **so that** I can wake it or answer a question it is waiting
on.

```gherkin
Scenario Outline: The agent below receives the text
  Given "coder" is <situation>
  When "lead" types "continue" to "coder" and submits it
  Then "coder" receives "continue" as if it had been typed at its screen

  Examples:
    | situation                       |
    | idle                            |
    | waiting for a permission answer |

Scenario: Typing to itself
  When "lead" types "continue" to "lead"
  Then it is refused with "an agent cannot type to itself"

Scenario: Outside its Agent Subtree
  When "lead" types "continue" to "other"
  Then it is refused with "this action is for the Developer only, or for an agent on itself and the agents it started"

Scenario Outline: The agent cannot receive text
  Given "coder" <situation>
  When "lead" types "continue" to "coder"
  Then it is refused with "<message>"

  Examples:
    | situation                     | message                             |
    | has ended                     | agent is not running                |
    | is waiting in the Spawn Queue | agent is waiting in the Spawn Queue |
    | is frozen                     | agent is frozen                     |
```

### US-07 — Review, merge and remove its team's worktrees [P0]
**As an** Agent, **I want** to review, merge and remove the worktrees cut for my Agent Subtree, **so that** I can
finish the work I handed out.

```gherkin
Scenario: Reviewing a worktree
  Given "coder" changed 3 files in its worktree
  When "lead" reviews that worktree
  Then "lead" sees the 3 files, each with its lines added and removed

Scenario: Reading one file's changes
  Given "coder" changed the file "login.go"
  When "lead" reads the changes of "login.go"
  Then "lead" sees the added and removed lines of "login.go"

Scenario: A Large File is shown only when asked for
  Given "coder" changed 5001 lines of the file "data.txt"
  When "lead" reads the changes of "data.txt"
  Then "lead" is told that "data.txt" is a Large File, without its lines
  And reading it again while accepting its size shows its lines

Scenario: Merging into the main line
  Given the work of "coder" is committed and its Base Branch is the Project's main line
  When "lead" merges the worktree
  Then the main line gains one Merged Change

Scenario: The work conflicts
  Given "coder" and the Base Branch changed the same line of "login.go"
  When "lead" merges the worktree
  Then nothing is merged and "login.go" is named as a Conflicting File

Scenario: Merging with uncommitted changes
  Given the worktree of "coder" has uncommitted changes
  When "lead" merges the worktree
  Then it is refused with "worktree has uncommitted changes"

Scenario: Removing a clean worktree
  Given "coder" has ended and its worktree has no uncommitted changes
  When "lead" removes the worktree
  Then the worktree is gone

Scenario: Removing would lose work
  Given "coder" has ended and its worktree has uncommitted changes in "a.go" and "b.go"
  When "lead" removes the worktree
  Then it is refused, naming "a.go" and "b.go"
  And the worktree is still there

Scenario: Accepting the loss
  Given "coder" has ended and its worktree has uncommitted changes in "a.go" and "b.go"
  When "lead" removes the worktree, accepting the loss
  Then the worktree is gone

Scenario: An agent still works there
  Given "coder" is running in its worktree
  When "lead" removes the worktree, accepting the loss
  Then it is refused with "worktree is in use by an agent: coder"

Scenario Outline: A worktree outside its Agent Subtree
  Given a worktree was cut for "other"
  When "lead" <action> it
  Then it is refused with "this action is for the Developer only, or for an agent on itself and the agents it started"

  Examples:
    | action  |
    | reviews |
    | merges  |
    | removes |
```

### US-08 — Know who viewed a file [P1]
**As the** Developer, **I want** to see whether I or an agent marked a file viewed, **so that** I know what I have
read myself.

```gherkin
Scenario: An agent marks a file
  Given "lead" marked "a.go" as viewed
  When the Developer opens the Review Page
  Then "a.go" is shown as viewed by "lead"

Scenario: An agent's mark is not the Developer's progress
  Given 3 files changed and "lead" marked "a.go", with 10 changed lines, as viewed
  When the Developer opens the Review Page
  Then the list title says "0/3 viewed"
  And the 10 lines of "a.go" still count as Lines Left

Scenario: The content changed after an agent's mark
  Given "lead" marked "a.go" as viewed
  And the content of "a.go" changed since
  When the Developer opens the Review Page
  Then "a.go" is not shown as viewed by "lead"

Scenario: The Developer's mark wins
  Given the Developer marked "a.go" as viewed
  When "lead" marks "a.go" as viewed
  Then the Review Page shows "a.go" as viewed by the Developer

Scenario: The Developer takes over an agent's mark
  Given "lead" marked "a.go" as viewed
  When the Developer marks "a.go" as viewed
  Then the Review Page shows "a.go" as viewed by the Developer
  And "a.go" counts as viewed in the list title

Scenario: An agent cannot withdraw the Developer's mark
  Given the Developer marked "a.go" as viewed
  When "lead" withdraws the mark of "a.go"
  Then it is refused with "a.go was marked by the Developer"
  And "a.go" is still shown as viewed by the Developer
```

### US-09 — See Boards and close its own [P1]
**As an** Agent, **I want** to list the Boards and close the one my team worked on, **so that** a finished piece of
work leaves nothing behind.

```gherkin
Scenario: Listing the Boards
  Given the Project has the open Boards "login" and "search"
  When "lead" lists the Boards
  Then "lead" sees "login" and "search"

Scenario: Closing its team's Board
  Given the Board "login" has only ever held "coder" and "tester"
  When "lead" closes the Board "login"
  Then the Board "login" is closed and "coder" and "tester" have ended

Scenario: Closing the Board it is on
  Given the Board "login" has only ever held "lead" and "coder"
  When "lead" closes the Board "login"
  Then "lead" is answered that the Board "login" is closed
  And "coder" has ended, and "lead" ends last

Scenario Outline: A Board it may not close
  Given the Board "search" <situation>
  When "lead" closes the Board "search"
  Then it is refused with "this action is for the Developer only, or for an agent on itself and the agents it started"
  And the Board "search" is still open

  Examples:
    | situation               |
    | holds "other"           |
    | has never held an agent |
```

### US-10 — Developer Actions stay with the Developer [P0]
**As the** Developer, **I want** agents to have no tool for the actions that are mine, **so that** I keep control.

```gherkin
Scenario Outline: No such Agent Tool
  When "lead" looks through its Agent Tools
  Then there is none to <action>

  Examples:
    | action                                |
    | freeze or thaw a Project              |
    | start or stop the Daemon              |
    | register or unregister a Project      |
    | pair or revoke a device               |
    | turn remote access on or off          |
    | clear a Rate-limit Warning            |

Scenario: A program run without an Agent Token
  Given a program the Developer started outside Cajex
  When it looks through the Agent Tools
  Then it finds none
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - **Programs and models.** Cajex passes on what each Agent Program reports and adds nothing. Reported Models are
    reused for at most 1 hour and Allowance for at most 1 minute, unless a fresh look is asked for. Claude Code's
    Allowance is the last figure learned from a running Claude Code agent, however old, always with its age.
  - **Choosing a model.** Only the Developer's Allowed Models can refuse a model; otherwise any name is passed on. The
    one exception is a name that could be taken for something other than a model, which is refused. Reminders never
    stop a start. A start that names no model is unchanged.
  - **Looking at an agent.** Any agent of the same Project may be looked at. Output is shown for the caller and its
    Agent Subtree only; control sequences are removed. 100 lines are shown unless fewer are asked for.
  - **Quiet.** Measured on what the screen shows, not on what the program sends. Applies to every Agent Program alike;
    Cajex does not recognise particular screens or name a cause.
  - **Quiet Notice.** Due only for a Sub-agent that owes a Result Report: from its start until it reports, and again
    once its Parent Agent sends it a Message or types to it. Sent once per quiet spell to the Parent Agent, never
    counted toward the Message Rate Limit. Not sent when the Parent Agent has ended, when the agent was stopped, or when
    the Daemon is stopping. Quiet Time is chosen by the Developer at Daemon start; 0 turns the notices off.
  - **Stopping.** Stops the named agent only, unless everyone below it is asked for; those waiting in the Spawn Queue
    are then taken out of it.
  - **Typing.** Follows the Agent Subtree without the caller itself. The answer an agent types to a permission question
    has the same effect as the Developer's. For ordinary messages agents are told to prefer a Message.
  - **Worktrees and Boards.** Every existing rule holds: who may act, Base Branch, conflicts, Worktree In Use, Large
    Files, closing a Board. Reviewing covers committed and uncommitted changes.
  - **Viewed Marks.** A file shows one mark. The Developer's mark replaces an agent's and an agent can neither replace
    nor withdraw it. An agent's mark replaces another agent's. Marks made before this feature count as the Developer's.
    An agent's mark stays under its name after the agent has ended.
  - **One set of rules.** The Agent Tools and the command line obey the same rules.
- **Edge Cases:**
  - An Agent Program does not answer when asked for its models or Allowance → it is given up on after a short wait and
    shown as failed; the others are still shown.
  - An agent ends between being looked at and being stopped → stopping it is not an error.
  - The Daemon restarts → Quiet is measured afresh; no notice is sent for agents the restart cut off.
  - The Daemon cannot be reached → every Agent Tool says "cannot reach the cajex daemon".

---

## 5. UI/UX Design & Interaction

- **Prototype Link:** none.
- **Key Interactions:**
  - Review Page: a file marked by an agent shows `viewed by <agent name>` in a muted colour in the file list and on the
    file's bar; the Developer's own mark looks as it does today. `v` on a file marked by an agent makes the mark the
    Developer's; `v` on the Developer's own mark withdraws it, as today.
  - The command line shows who set a mark, and offers looking at the Agent Programs and at one agent.
  - The Agents Page is unchanged.

---

## 6. Non-Functional Requirements

- **Performance:** a look at the Agent Programs is not held up by a program that does not answer. No timing is tested
  beyond the waits and limits stated as behavior above.
- **Security:**
  - Agents gain no reach beyond their Agent Subtree, except seeing the Task and last Result Report of agents of the
    same Project.
  - Recent output may hold secrets, so it never leaves the Agent Subtree; a Quiet Notice goes only to the Parent Agent.
  - Learning Allowance never reads or stores sign-in details and never uses up Allowance.
  - Learning Claude Code's Allowance leaves the Developer's own Claude Code setup as it was.
- **Compatibility:** all five Agent Programs. What a program cannot report is shown as unknown. A Degraded Agent finds a
  Quiet Notice when it reads its Inbox.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** what the five Agent Programs report about their models and Allowance. Seen on the
  Developer's machine on 2026-12-23: Antigravity reports both; Junie and OpenCode report models only; Claude Code
  reports no models, and Allowance only from a running session; Codex is not installed.
- **Known Risks:**
  - **Unproven:** that each program's screen stands still when it is idle, waiting for an answer or out of Allowance.
    To be tried on each program before the design is settled; a program whose idle screen keeps moving would never be
    noticed.
  - A program that hangs while its animation moves is not noticed as Quiet.
  - A Sub-agent waiting for its own teammates may look Quiet and cause a notice that needs no action.
  - What a program reports may change with its next version; it is then shown as failed or unknown.
  - A lead may answer a permission question for a Sub-agent. This is allowed today and stays so.

---

## 8. Appendix

- Brief: `BRIEF.md` (same folder).
- Added beyond the brief's examples, for the owner to confirm: a name that cannot be a model name is refused (US-02);
  an agent is watched again when it is given work after its Result Report (US-04); an agent cannot withdraw the
  Developer's mark (US-08); marks made before this feature count as the Developer's (§4).
- Related: `.sdd/2026-12-09-agent-authorization/`, `.sdd/2026-12-11-multi-agent-program/`,
  `.sdd/2026-12-09-review-page/`, `.sdd/2026-12-14-boards/`.
