# Product Requirements Document (PRD) — Hook-reported Program Sessions

**Status:** Finalized (approved by main-agent in an autonomous run; judgement calls in `BRIEF.md` → Assumptions)
**Version:** v1.0
**Owner:** the Developer
**Stakeholders:** main-agent, imple-agent, ac-agent, review-agent

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** Cajex remembers an agent's Program Session so the Developer can resume it after a restart
  (parent feature `.sdd/2026-12-13-agent-session-resume/`). The session is fixed at launch (Claude Code, OpenCode) or
  guessed from Antigravity's conversation list afterwards. A Claude Code agent that clears its conversation moves to a
  new session (checked: `BRIEF.md` → Context), so Cajex resumes the old one; Antigravity agents sharing a folder
  cannot be told apart and cannot be resumed; Codex cannot be resumed at all.
- **Expected Outcome:**
  - Each agent's program reports its current Program Session from inside the agent, as the agent itself (its Agent
    Token); the Daemon keeps the newest report.
  - Resume continues the last reported session (fallback: the one fixed at launch).
  - Antigravity's conversation-list guess and its "cannot tell apart" rule are gone; Codex is Resumable.
- **Out of Scope:** Junie (done right after, see US-03's amendment); Turn Reminders for OpenCode; showing the session in the Terminal UI; any change to how or
  when a Project is resumed.

---

## 2. User Personas

- **Primary Role(s):** the Developer (resumes Projects, as before). Agents report their own session through hooks
  Cajex installs; they can report nothing about another agent.
- **Usage Context:** agents running Claude Code, Antigravity, Codex or OpenCode in a Project; later a Daemon stop,
  crash or reboot and a Project resume.

---

## 3. User Stories & Acceptance Criteria

Background for every scenario: Claude Code, OpenCode, Antigravity and Codex are Resumable Agent Programs; Junie is
not (amended: Junie is Resumable too since the Junie session resume change, see US-03). "Reports session X" means the agent's program runs the hook Cajex installed for it, which tells the Daemon X with
the agent's own Agent Token (public entry point: `cajex agent report-session --hook <program>` with the program's hook
input on stdin, or the `OrchestratorService.ReportProgramSession` call it makes).

### US-01 — The last reported session is the one resumed [P0]
**As the** Developer, **I want** a resumed agent to continue the conversation it was last in, **so that** clearing or
switching a conversation inside the agent does not send it back to an old one.

```gherkin
Scenario: A Claude Code agent that cleared its conversation is resumed into the new one
  Given agent "lead" of Project "shop" runs Claude Code and started on session A
  And "lead" reports session B
  When the Daemon is stopped and started again
  And the Developer resumes Project "shop"
  Then Claude Code is told to continue session B
  And its first task is not given to it again

Scenario: A Claude Code agent that never reported is resumed into its launch session
  Given agent "lead" of Project "shop" runs Claude Code and started on session A
  And "lead" never reported a session
  When the Daemon is stopped and started again
  And the Developer resumes Project "shop"
  Then Claude Code is told to continue session A

Scenario: An OpenCode agent is resumed into the session it reported
  Given agent "oc" of Project "shop" runs OpenCode and started on session "ses_A"
  And "oc" reports session "ses_B"
  When the Daemon is stopped and started again
  And the Developer resumes Project "shop"
  Then OpenCode is told to continue session "ses_B"

Scenario: A reported session survives a Daemon that went away without stopping
  Given agent "lead" of Project "shop" runs Claude Code and reports session B
  When the Daemon ends without stopping its agents and is started again
  And the Developer resumes Project "shop"
  Then Claude Code is told to continue session B

Scenario: A resumed agent keeps reporting
  Given agent "lead" of Project "shop" was resumed into session B
  And "lead" reports session C
  When the Daemon is stopped and started again
  And the Developer resumes Project "shop"
  Then Claude Code is told to continue session C
```

### US-02 — Antigravity agents report their conversation [P0]
**As the** Developer, **I want** every Antigravity agent to be resumable once it is in a conversation, even when
several share a folder, **so that** an Antigravity team survives a restart.

```gherkin
Scenario: An Antigravity agent that reported its conversation is resumed into it
  Given agent "ag" of Project "shop" runs Antigravity and reports conversation C
  When the Daemon is stopped and started again
  And the Developer resumes Project "shop"
  Then "ag" is running
  And Antigravity is told to continue conversation C
  And its first task is not given to it again

Scenario: Two Antigravity agents in one folder are each resumed into their own conversation
  Given agents "ag1" and "ag2" of Project "shop" run Antigravity in the same folder
  And "ag1" reports conversation C1 and "ag2" reports conversation C2
  When the Daemon is stopped and started again
  And the Developer resumes Project "shop"
  Then Antigravity is told to continue C1 for "ag1" and C2 for "ag2"

Scenario: An Antigravity agent that never reported cannot be resumed
  Given agent "ag" of Project "shop" runs Antigravity and never reported a conversation
  When the Daemon is stopped and started again
  Then "ag" is listed as exited and not resumable
  And resuming Project "shop" reports "ag" as not resumable

Scenario: Antigravity's own conversation list is not used
  Given agent "ag" of Project "shop" runs Antigravity and never reported a conversation
  And Antigravity's conversation list holds a new conversation for the folder of "ag"
  When the Daemon is stopped and started again
  Then "ag" is listed as not resumable

Scenario: The Antigravity hook always answers with an empty object
  Given agent "ag" runs Antigravity
  When its session hook runs, whether or not the Daemon could take the report
  Then the hook prints "{}" and exits successfully
```

### US-03 — Codex agents are resumable [P0]
**As the** Developer, **I want** Codex agents to come back like the others, **so that** a mixed team survives a
restart.

```gherkin
Scenario: A Codex agent that reported its session is resumed into it
  Given agent "cx" of Project "shop" runs Codex and reports session X
  When the Daemon is stopped and started again
  And the Developer resumes Project "shop"
  Then "cx" is running
  And Codex is told to resume session X
  And its first task is not given to it again

Scenario: A Codex agent that never reported cannot be resumed
  Given agent "cx" of Project "shop" runs Codex and never reported a session
  When the Daemon is stopped and started again
  Then "cx" is listed as exited and not resumable

Scenario: A Junie agent that reported its session is resumed into it
  Given agent "jn" of Project "shop" runs Junie and reports session X
  When the Daemon is stopped and started again
  And the Developer resumes Project "shop"
  Then "jn" is running
  And Junie is told to resume session X
  And its first task is not given to it again

Scenario: A Junie agent that never reported cannot be resumed
  Given agent "jn" of Project "shop" runs Junie and never reported a session
  When the Daemon is stopped and started again
  Then "jn" is listed as exited and not resumable
```

**Amendment (Junie session resume, branch `feat/junie-session-resume`):** the scenario "Junie stays not resumable" is
replaced by the two Junie scenarios above, which follow the owner's rule that every supported Agent Program is
Resumable.

### US-04 — Reports are the agent's own, newest wins [P0]
**As the** Developer, **I want** only an agent itself to set its session, and never with an older report, **so that**
an agent is never resumed into a wrong conversation.

```gherkin
Scenario: An older report never replaces a newer one
  Given agent "lead" runs Claude Code
  And "lead" reported session B with sequence 7
  When "lead" reports session A with sequence 5
  Then the report is not recorded
  And after a restart and resume, Claude Code is told to continue session B

Scenario: Repeating the same session changes nothing
  Given agent "lead" reported session B
  When "lead" reports session B again with a newer sequence
  Then "lead" still has session B

Scenario: A report without an Agent Token is refused
  Given no Agent Token is given
  When a session report is made
  Then it is refused as unauthenticated
  And no agent's session changes

Scenario: A session that does not look like a conversation id is refused
  Given agent "lead" runs Claude Code and started on session A
  When "lead" reports session "--dangerously-skip-permissions"
  Then the report is refused as an invalid argument
  And after a restart and resume, Claude Code is told to continue session A

Scenario Outline: Session ids of every program are accepted
  Given agent "lead" is running
  When "lead" reports session "<id>"
  Then the report is recorded

  Examples:
    | id                                   |
    | 0f8fad5b-d9cb-469f-a165-70867728950e |
    | ses_01JABCDEFGHJKMNPQRSTVWXYZ0       |

Scenario: A report for an agent that has ended is refused
  Given agent "lead" has exited
  When a report is made with the Agent Token "lead" had
  Then the report is refused
  And the session of "lead" does not change
```

### US-05 — Reporting never disturbs the agent [P0]
**As the** Developer, **I want** session reporting to be invisible to the agent, **so that** a hook problem never
breaks an agent's work.

```gherkin
Scenario: The Daemon cannot be reached
  Given an agent's session hook runs while the Daemon is not reachable
  When the hook ends
  Then it exits successfully
  And for Claude Code and Codex it prints nothing on stdout
  And for Antigravity it prints "{}"

Scenario: A Claude Code sub-agent's session is ignored
  Given agent "lead" runs Claude Code on session A
  When Claude Code runs the session hook for one of its own sub-agents (the input carries an agent id) with session S
  Then "lead" keeps session A

Scenario: A nested Codex session is ignored
  Given agent "cx" runs Codex
  When the session hook input names session S but the hook's environment names another Codex thread T
  Then the session of "cx" does not change

Scenario: A report from another program run beneath the agent is refused
  Given agent "lead" runs Claude Code on session A
  When a program run beneath "lead" reports session S through the Antigravity hook, with the token of "lead"
  Then the report is refused
  And after a restart and resume, Claude Code is told to continue session A

Scenario: A report from a second copy of the agent's own program run beneath it is refused
  Given agent "ag" runs Antigravity on conversation C
  When another Antigravity run beneath "ag" reports conversation N with the token of "ag"
  Then the report is refused
  And "ag" keeps conversation C

Scenario: The first report made as the program starts is not lost
  Given agent "cx" runs Codex and reports session X while the Daemon is still registering it
  When the Daemon is stopped and started again
  And the Developer resumes the Project
  Then Codex is told to resume session X

Scenario: An outer Codex thread in the Daemon's environment does not hide a Codex agent's reports
  Given the Daemon was started with CODEX_THREAD_ID set to T
  And agent "cx" runs Codex
  When "cx" reports session X
  Then the report is recorded

Scenario: Hooks are installed only where Cajex installs launch files today
  Given agent "lead" runs Claude Code
  When it starts
  Then the session hook is in the agent's own launch settings
  And the Developer's own Claude Code settings are not changed
```

---

## 4. Non-functional

- A session hook finishes within 2 seconds even when the Daemon does not answer (the report has a short timeout).
- A repeated report of the same session does not write the agent record.
- Session ids are handed back to the program as one separate argument on resume.
- A report made while the Daemon is still registering a just-started agent is retried by the hook for up to 5 seconds.

## 5. Wording

- CLI: `cajex agent report-session --hook <claude-code|codex|antigravity|opencode>` — hook use only; usage line on a
  wrong protocol (exit 2). Problems go to stderr and the exit code stays 0 (as `cajex inbox --hook`).
- Errors: `program session id is not valid` (invalid argument); an agent that is not live: `agent <id> is not running`
  (failed precondition).
