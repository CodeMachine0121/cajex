# Product Requirements Document (PRD) — Agent Session Resume and Delete Project

**Status:** Finalized (approved by main-agent in an autonomous run; judgement calls in `BRIEF.md` → Assumptions)
**Version:** v1.0
**Owner:** the Developer
**Stakeholders:** main-agent, imple-agent, ac-agent, review-agent

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** When the Daemon stops or the machine restarts, every active agent ends and its conversation
  is lost; after the restart the Developer only sees "interrupted" agents and must start the team again. Waiting agents
  are lost too. Separately, a Project can be deleted only from the command line, and deleting it leaves its agents and
  messages behind.
- **Expected Outcome:**
  - After a Daemon stop or a machine restart, every formerly active agent of a Resumable Agent Program can be resumed
    by the Developer into the same conversation, as the same agent in the same place of its team.
  - Agents that were waiting in the Spawn Queue wait again and start once their Project is open.
  - The Developer deletes a Project from the Terminal UI with a typed-name confirmation; nothing of its agents is left.
- **Out of Scope:** automatic resume on Daemon start; keeping Scrollback across a restart; resuming agents of Codex
  and Junie (amended: both resumable since, see §3 Background); resuming an agent the Developer stopped or one that ended on its own; deleting a
  Project's folder or worktrees.

---

## 2. User Personas

- **Primary Role(s):** the Developer (the only one who may resume an agent or delete a Project). Agents are affected
  (a resumed agent's team tools work again) but cannot resume anything.
- **Usage Context:** the Developer's own machine, after stopping the Daemon (`cajex daemon stop`), after a crash, or
  after a reboot; working from the Terminal UI or the command line.

---

## 3. User Stories & Acceptance Criteria

Background for every scenario: Claude Code, OpenCode and Antigravity are Resumable Agent Programs; Junie and Codex are
not (owner decision change 2, 2026-12-13). **Amended later the same day:** Codex became Resumable with
`.sdd/2026-12-13-hook-reported-sessions/` and Junie with the Junie session resume change (branch
`feat/junie-session-resume`), so every supported program is Resumable. The two "cannot be resumed" scenarios below now
use a Junie agent that never reported a conversation.

### US-01 — Formerly active agents are resumable after a restart [P0]
**As the** Developer, **I want** the agents that were active when the Daemon went away to be shown as resumable,
**so that** I can see my team again and know whom I can return to.

```gherkin
Scenario: A running agent is resumable after the Daemon is stopped and started again
  Given agent "lead" runs Claude Code and is running
  When the Daemon is stopped and started again
  Then "lead" is listed as exited and resumable

Scenario: A running agent is resumable after the Daemon went away without stopping
  Given agent "lead" runs Claude Code and is running
  When the Daemon ends without stopping its agents and is started again
  Then "lead" is listed as exited, interrupted by the restart, and resumable

Scenario: A frozen agent is resumable after a restart
  Given agent "lead" runs Claude Code and is frozen
  When the Daemon is stopped and started again
  Then "lead" is listed as resumable

Scenario: An agent that never recorded a conversation stays interrupted
  Given agent "rev" runs Junie, is running and never reported a conversation
  When the Daemon is stopped and started again
  Then "rev" is listed as exited and not resumable
  And the Terminal UI shows "cannot be resumed" on its tile

Scenario: An agent the Developer stopped is not resumable
  Given agent "lead" runs Claude Code and the Developer stopped it
  When the Daemon is stopped and started again
  Then "lead" is listed as stopped and not resumable

Scenario: An agent that ended on its own is not resumable
  Given agent "lead" runs Claude Code and its program ended by itself
  When the Daemon is stopped and started again
  Then "lead" is listed as ended and not resumable

Scenario: An agent recorded before this change is not resumable
  Given agent "old" was recorded running before conversations were remembered
  When the Daemon starts
  Then "old" is listed as interrupted by the restart and not resumable
```

### US-02 — Resume a Project's agents into their conversations [P0]
**As the** Developer, **I want** one action that resumes every resumable agent of a Project, **so that** my whole
team continues the same conversations, each member in the same place of the team.

Owner decision (2026-12-13, replaces the per-agent resume): resume is per Project and manual; there is no per-agent
resume in this feature.

```gherkin
Scenario: Resuming a Project returns each agent to the same conversation in the same folder
  Given agent "lead" of Project "shop" is resumable
  And "shop" is open
  When the Developer resumes Project "shop"
  Then "lead" is running with the same agent identifier, name and folder
  And its Agent Program is told to continue the conversation "lead" had before the restart
  And its first task is not given to it again
  And the result lists "lead" as resumed

Scenario: A resumed Sub-agent keeps its place in the team
  Given agent "lead" and its Sub-agent "coder" of Project "shop" are resumable
  When the Developer resumes Project "shop"
  Then "lead" is started before "coder"
  And "coder" is running with "lead" as its Parent Agent, the same role and the same Spawn Depth
  And "coder" can send a message to "lead" and report its result to "lead"
  And "lead" can stop "coder"

Scenario: An agent that never recorded a conversation is skipped and reported
  Given agent "lead" of Project "shop" is resumable
  And agent "rev" of "shop" was interrupted by the restart, runs Junie and never reported a conversation
  When the Developer resumes Project "shop"
  Then "lead" is running
  And "rev" stays exited, interrupted by the restart
  And the result lists "rev" as not resumable

Scenario: An agent whose folder is gone is skipped and reported
  Given agent "coder" of Project "shop" is resumable
  And its folder no longer exists
  When the Developer resumes Project "shop"
  Then "coder" stays exited and resumable
  And the result lists "coder" as not resumable because its folder is gone

Scenario: Agents beyond the Concurrency Cap wait in the Spawn Queue
  Given the Concurrency Cap of Project "shop" is 2
  And agents "a", "b" and "c" of "shop" are resumable and nothing else of "shop" is live
  When the Developer resumes Project "shop"
  Then two of them are running and the third is queued at place 1
  And when one of the running agents ends, the queued one starts and continues its own conversation

Scenario: A closed Project is refused
  Given agent "lead" of Project "shop" is resumable
  And "shop" is closed
  When the Developer resumes Project "shop"
  Then the resume is refused with "the project is not open"
  And "lead" stays resumable

Scenario: A Project with nothing to resume
  Given Project "shop" has no resumable agent
  When the Developer resumes Project "shop"
  Then nothing is started
  And the result says there was no agent to resume

Scenario: Running agents are left alone
  Given agent "lead" of Project "shop" is running
  And agent "coder" of "shop" is resumable
  When the Developer resumes Project "shop"
  Then "coder" is running
  And "lead" is the same running program as before

Scenario: An agent may not resume a Project
  Given agent "lead" of Project "shop" is resumable
  When an agent asks to resume Project "shop"
  Then the resume is refused with "this action is for the Developer only"

Scenario: The Terminal UI offers the resume when a Project with resumable agents is opened
  Given Project "shop" has 2 resumable agents and is closed
  When the Developer opens "shop" in the Terminal UI
  Then the Terminal UI asks whether to resume the 2 agents
  And nothing is resumed until the Developer confirms

Scenario: The Developer declines the offered resume
  Given the Terminal UI asks whether to resume the agents of Project "shop"
  When the Developer declines
  Then the agents stay resumable
  And the Developer can still resume "shop" later from the Terminal UI

Scenario: A resumed agent is resumable again after the next restart
  Given agent "lead" was resumed and is running
  When the Daemon is stopped and started again
  Then "lead" is resumable
  And resuming its Project continues the same conversation as before
```

### US-03 — Waiting agents survive a restart [P1]
**As the** Developer, **I want** agents waiting in the Spawn Queue to wait again after a restart, **so that** spawns
my team asked for are not lost.

```gherkin
Scenario: A waiting agent starts once its Project is opened after a restart
  Given agent "tester" waits in the Spawn Queue at place 1
  When the Daemon is stopped and started again
  And the Developer opens the Project
  Then "tester" is running

Scenario: A waiting agent still waits while its Project is closed
  Given agent "tester" waits in the Spawn Queue at place 1
  When the Daemon is stopped and started again
  Then "tester" is listed as queued at place 1

Scenario: Waiting agents keep their order
  Given agent "a" waits at place 1 and agent "b" waits at place 2 of the same Project
  When the Daemon is stopped and started again
  Then "a" is listed at place 1 and "b" at place 2
```

### US-04 — Delete a Project from the Terminal UI [P0]
**As the** Developer, **I want** to delete a Project from the Terminal UI after typing its name, **so that** I can
tidy my Projects without the command line and without leaving its agents behind.

```gherkin
Scenario: Deleting a Project forgets it and its agents
  Given Project "shop" has only exited agents and some messages
  When the Developer deletes "shop" and types "shop" to confirm
  Then "shop" is no longer listed
  And its agents and messages are no longer listed
  And its folder and its worktrees still exist on disk

Scenario: A wrong name cannot confirm
  Given the Developer is deleting Project "shop"
  When the Developer types "sho"
  Then the confirmation cannot be accepted
  And "shop" is still listed

Scenario: A Project with a running agent is not deleted
  Given Project "shop" has a running agent
  When the Developer deletes "shop" and confirms
  Then the delete is refused with "project shop still has active agents; stop them first"
  And "shop" is still listed

Scenario: A Project with a waiting agent is not deleted
  Given Project "shop" has an agent waiting in the Spawn Queue
  When the Developer deletes "shop" and confirms
  Then the delete is refused with "project shop still has active agents; stop them first"

Scenario: An open Project with no active agent is closed and deleted
  Given Project "shop" is open and has no active agent
  When the Developer deletes "shop" and confirms
  Then "shop" is no longer listed
  And its Terminals have ended

Scenario: Resumable agents are forgotten with their Project
  Given Project "shop" has resumable agents only
  When the Developer deletes "shop" and confirms
  Then "shop" and its agents are no longer listed

Scenario: Cancelling changes nothing
  Given the Developer is deleting Project "shop"
  When the Developer cancels
  Then "shop" is still listed, unchanged
```

### US-05 — OpenCode and Antigravity agents are resumable [P0]
**As the** Developer, **I want** agents running OpenCode or Antigravity to come back like Claude Code agents, **so
that** a mixed team survives a restart.

```gherkin
Scenario: An OpenCode agent continues its conversation
  Given agent "oc" of Project "shop" runs OpenCode and is running
  When the Daemon is stopped and started again
  And the Developer resumes Project "shop"
  Then "oc" is running
  And OpenCode is told to continue the same conversation "oc" started with
  And its first task is not given to it again

Scenario: An Antigravity agent whose conversation was found continues it
  Given agent "ag" of Project "shop" runs Antigravity and is running
  And Antigravity recorded a new conversation for the folder of "ag" after "ag" started
  When the Daemon is stopped and started again
  And the Developer resumes Project "shop"
  Then "ag" is running
  And Antigravity is told to continue that conversation
  And its first task is not given to it again

Scenario: An Antigravity agent whose conversation was not found cannot be resumed
  Given agent "ag" of Project "shop" runs Antigravity and is running
  And Antigravity recorded no new conversation for the folder of "ag"
  When the Daemon is stopped and started again
  Then "ag" is listed as exited and not resumable
  And resuming Project "shop" reports "ag" as not resumable

Scenario: Two Antigravity agents whose conversations cannot be told apart cannot be resumed
  Given agents "ag1" and "ag2" of Project "shop" run Antigravity in the same folder
  And Antigravity recorded two new conversations for that folder while both were starting
  When the Daemon is stopped and started again
  Then neither "ag1" nor "ag2" is resumable

Scenario: Two Antigravity agents in one folder are never handed each other's conversation
  Given agents "tester" and "coder" of Project "shop" run Antigravity in the same folder and both are running
  And Antigravity recorded one new conversation for that folder after both started
  When the Daemon is stopped and started again
  Then neither "tester" nor "coder" is resumable

Scenario: An Antigravity agent whose conversation list could not be read at the start cannot be resumed
  Given Antigravity's list of conversations cannot be read when agent "ag" of Project "shop" starts
  And Antigravity later records a new conversation for the folder of "ag"
  When the Daemon is stopped and started again
  Then "ag" is listed as exited and not resumable

Scenario: A Codex agent cannot be resumed
  Given agent "cx" of Project "shop" runs Codex and is running
  When the Daemon is stopped and started again
  Then "cx" is listed as exited and not resumable
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - **Program Session:** when an agent of a Resumable Agent Program starts, Cajex fixes which conversation of that
    program it has (Claude Code, OpenCode) or finds it out shortly after the start (Antigravity, which chooses its own)
    and records it with the agent for its whole life. An Antigravity conversation is given to an agent only when it is
    the one new conversation for the agent's folder that appeared after the agent started, and the agent is the only
    Antigravity agent still waiting for its conversation in that folder that started before it appeared; otherwise
    every such agent is left without a Program Session and cannot be resumed (a wrong conversation is worse than
    none). When Cajex cannot read Antigravity's list at the start, the agent cannot be resumed. A resume always continues that conversation.
  - **Resumable Agent:** an exited agent whose Exit Reason is *interrupted by the restart* or *ended by the Daemon
    stop*, whose Agent Program is Resumable and which has a recorded Program Session. Nothing else is resumable.
  - **Daemon stop:** agents the Daemon stops because it is stopping end with Exit Reason *ended by the Daemon stop*
    (no longer *stopped*, which now means only the Developer's or a spawner's stop). Agents waiting in the Spawn Queue
    stay waiting.
  - **Daemon start:** every agent still recorded as starting, running or frozen becomes exited, *interrupted by the
    restart* (as today); every agent recorded as waiting goes back into its Project's Spawn Queue in its original
    order and starts when its Project is open and has room.
  - **Resume a Project:** Developer only; the Project must be open. Every resumable agent of the Project is resumed,
    parents before their Sub-agents (lower Spawn Depth first, then oldest first). Guardrails apply: an agent beyond the
    Concurrency Cap waits in the Spawn Queue and resumes by itself when a place frees. An interrupted agent that cannot
    be resumed (program not Resumable, no Program Session, or its folder is gone) is skipped and reported with the
    reason; it stays as it is. Running, frozen and waiting agents are left alone. A resumed agent keeps its identifier, name, folder, role, Parent Agent, Spawn Depth, Agent
    Program, model and Permission Level; it gets new Launch Files and a new Agent Token, so its team tools and its
    place in its parent's Agent Subtree work again. Its first task is not given again. Its Exit Code and Exit Reason
    are cleared.
  - **Delete Project:** Developer only. Refused while the Project has any agent starting, running, frozen or waiting.
    An open Project is closed first (its Terminals end). The Project's agents, messages and agent-to-worktree links are
    forgotten; its folder, repositories, worktrees and branches are never touched. The command line's
    `project remove` follows the same rules.
- **Edge Cases:**
  - The Developer resumes the same Project twice at once: every agent is resumed once; the second action reports
    nothing to resume (or only what the first had not reached yet).
  - The program of one agent cannot be started on resume (e.g. it was uninstalled): that agent is reported as not
    resumed with the start error and stays resumable; the others go on.
  - The Daemon is stopped while a resumed agent runs: it is resumable again.

---

## 5. UI/UX Design & Interaction

- **Agents Page:** an exited, resumable agent's tile and strip card say "resumable"; an agent interrupted by the
  restart (or ended by the Daemon stop) that cannot be resumed says "cannot be resumed". There is no per-agent resume.
- **Resume offer:** when the Developer makes a Project with resumable agents the Current Project (opening it), the
  Terminal UI asks "Resume N agents of <name>? enter resume · esc not now". `enter` resumes the Project; `esc` leaves
  everything as it is. The result is shown as a notice: "resumed N · queued M · not resumable: <name> (<reason>), …".
- **Resume action on the Project:** `ctrl+r` on the highlighted Project in the Project Switcher (it opens the Project
  first when closed) shows the same confirmation and result. Listed in the switcher's key hints.
- **Project Switcher:** `ctrl+d` on the highlighted Project opens a confirmation form: "Delete project <name>? Its
  agents and messages are forgotten; its folder and worktrees stay. Type the name to confirm." `enter` is accepted
  only when the typed text equals the name exactly; `esc` cancels. A refusal is shown as the error notice; on success
  the Project leaves the list (and, when it was the Current Project, the window switches to no Project / the next one).
- **Command line:** `cajex project resume <project>` prints one line per agent: `resumed`, `queued #n` or
  `not resumable: <reason>`, and "no agent to resume" when there is none.

---

## 6. Non-Functional Requirements

- **Security:** resuming a Project and deleting a Project are Developer-only actions (refused for an Agent's Call with "this action is for
  the Developer only"); the Agent Token of a resumed agent is newly issued; a token issued before the restart becomes usable again only
  for the same agent while it runs again, never from another agent's process tree (a caller outside every agent, such
  as the Developer, already has more than the agent tools), so it grants nothing extra (decided in fix round 1, matching ARCH §6); the
  conversation identifier is not a secret but is never shown in the Terminal UI.
- **Compatibility:** a store created before this change keeps working; its agents simply have no Program Session.
- **Performance:** Daemon start time is not noticeably changed by re-queueing waiting agents.

---

## 7. Dependencies & Risks

- **External Dependencies:** Claude Code and OpenCode starting on a conversation identifier Cajex chooses and resuming
  it; Antigravity's own list of conversations with their folders, and resuming one by identifier (all checked on
  2026-12-13; Antigravity's list is its private store and may change between its versions — then its agents are
  simply "cannot be resumed").
- **Known Risks:** a conversation Claude Code no longer has (deleted by the Developer) makes the resumed program start
  with an error inside its own screen; Cajex cannot detect this beforehand. Accepted.

---

## 8. Appendix

- `BRIEF.md` (Assumptions 1–9), `.sdd/2026-12-11-multi-agent-program/` (Agent Programs, capability table).
