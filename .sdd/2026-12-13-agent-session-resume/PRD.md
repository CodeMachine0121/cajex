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
- **Out of Scope:** automatic resume on Daemon start; keeping Scrollback across a restart; resuming agents of Codex,
  OpenCode, Junie and Antigravity; resuming an agent the Developer stopped or one that ended on its own; deleting a
  Project's folder or worktrees.

---

## 2. User Personas

- **Primary Role(s):** the Developer (the only one who may resume an agent or delete a Project). Agents are affected
  (a resumed agent's team tools work again) but cannot resume anything.
- **Usage Context:** the Developer's own machine, after stopping the Daemon (`cajex daemon stop`), after a crash, or
  after a reboot; working from the Terminal UI or the command line.

---

## 3. User Stories & Acceptance Criteria

Background for every scenario: Claude Code is a Resumable Agent Program; Junie is not.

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

Scenario: An agent of a program that cannot resume stays interrupted
  Given agent "rev" runs Junie and is running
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

### US-02 — Resume an agent into the same conversation [P0]
**As the** Developer, **I want** to resume one resumable agent, **so that** it continues the same conversation as the
same member of its team.

```gherkin
Scenario: Resuming an agent returns to the same conversation in the same folder
  Given agent "lead" is resumable
  And its Project is open
  When the Developer resumes "lead"
  Then "lead" is running with the same agent identifier, name and folder
  And its Agent Program is told to continue the conversation "lead" had before the restart
  And its first task is not given to it again

Scenario: A resumed Sub-agent keeps its place in the team
  Given Sub-agent "coder" of "lead" is resumable
  And "lead" is running
  When the Developer resumes "coder"
  Then "coder" is running with "lead" as its Parent Agent, the same role and the same Spawn Depth
  And "coder" can send a message to "lead" and report its result to "lead"
  And "lead" can stop "coder"

Scenario: An agent that cannot be resumed is refused
  Given agent "rev" is not resumable
  When the Developer resumes "rev"
  Then the resume is refused with "agent rev cannot be resumed"
  And "rev" stays exited

Scenario: A running agent is refused
  Given agent "lead" is running
  When the Developer resumes "lead"
  Then the resume is refused with "agent lead cannot be resumed"

Scenario: A closed Project is refused
  Given agent "lead" is resumable
  And its Project is closed
  When the Developer resumes "lead"
  Then the resume is refused with "the project is not open"
  And "lead" stays resumable

Scenario: A folder that is gone is refused
  Given Sub-agent "coder" is resumable
  And its folder no longer exists
  When the Developer resumes "coder"
  Then the resume is refused with "the agent's folder is gone"
  And "coder" stays resumable

Scenario: A full Project is refused
  Given agent "lead" is resumable
  And its Project already has as many live agents as the Concurrency Cap allows
  When the Developer resumes "lead"
  Then the resume is refused because the Project is full
  And "lead" stays resumable

Scenario: An agent may not resume an agent
  Given agent "lead" is resumable
  When an agent asks to resume "lead"
  Then the resume is refused with "this action is for the Developer only"

Scenario: A resumed agent is resumable again after the next restart
  Given agent "lead" was resumed and is running
  When the Daemon is stopped and started again
  Then "lead" is resumable
  And resuming it continues the same conversation as before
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

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - **Program Session:** when an agent of a Resumable Agent Program starts, Cajex fixes which conversation of that
    program it has and records it with the agent for its whole life. A resume always continues that conversation.
  - **Resumable Agent:** an exited agent whose Exit Reason is *interrupted by the restart* or *ended by the Daemon
    stop*, whose Agent Program is Resumable and which has a recorded Program Session. Nothing else is resumable.
  - **Daemon stop:** agents the Daemon stops because it is stopping end with Exit Reason *ended by the Daemon stop*
    (no longer *stopped*, which now means only the Developer's or a spawner's stop). Agents waiting in the Spawn Queue
    stay waiting.
  - **Daemon start:** every agent still recorded as starting, running or frozen becomes exited, *interrupted by the
    restart* (as today); every agent recorded as waiting goes back into its Project's Spawn Queue in its original
    order and starts when its Project is open and has room.
  - **Resume:** Developer only. Refused unless the agent is resumable, its Project is open, its folder exists and its
    Project has room. A resumed agent keeps its identifier, name, folder, role, Parent Agent, Spawn Depth, Agent
    Program, model and Permission Level; it gets new Launch Files and a new Agent Token, so its team tools and its
    place in its parent's Agent Subtree work again. Its first task is not given again. Its Exit Code and Exit Reason
    are cleared.
  - **Delete Project:** Developer only. Refused while the Project has any agent starting, running, frozen or waiting.
    An open Project is closed first (its Terminals end). The Project's agents, messages and agent-to-worktree links are
    forgotten; its folder, repositories, worktrees and branches are never touched. The command line's
    `project remove` follows the same rules.
- **Edge Cases:**
  - The Developer resumes the same agent twice at once: one resume succeeds, the other is refused as not resumable.
  - The program cannot be started on resume (e.g. it was uninstalled): the resume is refused with the start error and
    the agent stays resumable.
  - The Daemon is stopped while a resumed agent runs: it is resumable again.

---

## 5. UI/UX Design & Interaction

- **Agents Page:** an exited, resumable agent's tile and strip card say "resumable"; an agent interrupted by the
  restart (or ended by the Daemon stop) that cannot be resumed says "cannot be resumed". Key `r` on a resumable agent
  resumes it; on any other agent the page shows a short notice why it cannot be resumed. `r` appears in the key hints
  when the chosen agent is resumable and in the help.
- **Project Switcher:** `ctrl+d` on the highlighted Project opens a confirmation form: "Delete project <name>? Its
  agents and messages are forgotten; its folder and worktrees stay. Type the name to confirm." `enter` is accepted
  only when the typed text equals the name exactly; `esc` cancels. A refusal is shown as the error notice; on success
  the Project leaves the list (and, when it was the Current Project, the window switches to no Project / the next one).
- **Command line:** `cajex agent resume <agent-id>` prints the resumed agent as `cajex agent start` does.

---

## 6. Non-Functional Requirements

- **Security:** resume and delete are Developer-only actions (refused for an Agent's Call with "this action is for
  the Developer only"); the Agent Token of a resumed agent is newly issued and the old one stays refused; the
  conversation identifier is not a secret but is never shown in the Terminal UI.
- **Compatibility:** a store created before this change keeps working; its agents simply have no Program Session.
- **Performance:** Daemon start time is not noticeably changed by re-queueing waiting agents.

---

## 7. Dependencies & Risks

- **External Dependencies:** Claude Code's ability to start with a chosen conversation identifier and to resume it
  (checked on 2026-12-13).
- **Known Risks:** a conversation Claude Code no longer has (deleted by the Developer) makes the resumed program start
  with an error inside its own screen; Cajex cannot detect this beforehand. Accepted.

---

## 8. Appendix

- `BRIEF.md` (Assumptions 1–9), `.sdd/2026-12-11-multi-agent-program/` (Agent Programs, capability table).
