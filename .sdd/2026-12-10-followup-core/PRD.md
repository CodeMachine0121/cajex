# Product Requirements Document (PRD) — Follow-up core

**Status:** Finalized (approved by main-agent, autonomous run; see `BRIEF.md` Assumptions)
**Version:** v1.0
**Owner:** main-agent (followup-core)
**Stakeholders:** the Developer (owner), the Cajex agent teams

---

## 1. Background & Goal

- **Problem Statement:**
  1. Every Terminal the Developer had open is gone after the Daemon restarts; they must be opened again by hand.
  2. Every spawned agent runs on the same model, so the Tier 2 "review by a different model" rule needs a manual
     sub-session.
  3. When the Daemon starts Claude Code in a folder Claude Code has never seen, the agent stops at "do you trust this
     folder?" until someone types the answer into it; an autonomous team stalls.
- **Expected Outcome:**
  1. After a restart, opening a Project brings back the Terminals that were open, by name and place.
  2. An agent spawns its reviewer on another allowed model in one call.
  3. No Daemon-started Claude Code agent waits on the trust question.
- **Out of Scope:** keeping a Terminal's programs or screen across a restart; reopening Projects automatically;
  choosing a model for a Root Agent; choosing a program per spawn; removing trust marks Cajex added.

---

## 2. User Personas

- **Developer:** opens and closes Projects and Terminals, starts Root Agents, starts the Daemon with its settings.
- **Agent (spawner):** a Cajex agent that spawns Sub-agents through the agent tools.

---

## 3. User Stories & Acceptance Criteria

### US-01 — Terminals come back after a Daemon restart [P0]
**As a** Developer, **I want** the Terminals I left open to come back when I open their Project after a Daemon restart,
**so that** I do not rebuild my shells by hand.

```gherkin
Scenario: Terminals left open come back when the Project is next opened
  Given Project "shop" is open with Terminals "main" (project folder) and "auth-worker" (worktree of agent auth-worker), opened in that order
  When the Daemon stops, starts again and the Developer opens "shop"
  Then "shop" lists the Terminals "main" and "auth-worker", in that order, both running
  And "main" works in the project folder and "auth-worker" works in the auth-worker worktree
  And neither shows output from before the restart

Scenario: Numbered Terminals keep their names
  Given Project "shop" is open with Terminals "main" and "main (2)"
  When the Daemon restarts and the Developer opens "shop"
  Then "shop" lists "main" and "main (2)"

Scenario: Nothing comes back before the Project is opened
  Given Project "shop" had Terminal "main" open when the Daemon stopped
  When the Daemon starts again
  Then "shop" is closed and has no Terminals
  And opening a Terminal in "shop" is refused because the Project is not open

Scenario: Terminals come back after the Daemon ended unexpectedly
  Given Project "shop" is open with Terminal "main"
  When the Daemon is killed, started again and the Developer opens "shop"
  Then "shop" lists "main", running

Scenario: A restored Terminal comes back again after another restart
  Given Terminal "main" of "shop" came back after a restart
  When the Daemon restarts again and the Developer opens "shop"
  Then "shop" lists "main", running

Scenario: A closed tab does not come back
  Given Project "shop" is open with Terminals "main" and "main (2)"
  And the Developer closed "main (2)"
  When the Daemon restarts and the Developer opens "shop"
  Then "shop" lists only "main"

Scenario: A Terminal whose shell ended by itself does not come back
  Given Project "shop" is open with Terminal "main" whose shell has exited
  When the Daemon restarts and the Developer opens "shop"
  Then "shop" has no Terminals

Scenario: Terminals of a closed Project do not come back
  Given Project "shop" had Terminal "main" and the Developer closed "shop"
  When the Daemon restarts and the Developer opens "shop"
  Then "shop" has no Terminals

Scenario: A Terminal whose worktree is gone is forgotten
  Given Project "shop" had Terminals "main" and "auth-worker" (in the auth-worker worktree) when the Daemon stopped
  And the auth-worker worktree was deleted while the Daemon was down
  When the Daemon starts and the Developer opens "shop"
  Then "shop" lists only "main"
  And after closing "shop", one more restart without Terminals changing, and opening "shop" again, "auth-worker" still does not come back

Scenario: Forgetting a Project forgets its Terminals
  Given Project "shop" had Terminal "main" when the Daemon stopped
  And after the restart the Developer removes "shop" from Cajex and registers the same repository again
  When the Developer opens the newly registered Project
  Then it has no Terminals
```

### US-02 — A Sub-agent on a chosen model [P0]
**As an** agent spawning a Sub-agent, **I want** to name the model it runs on, within the models the Developer allows,
**so that** a review runs on a different model than the code it reviews.

```gherkin
Scenario: An allowed model is used for the Sub-agent
  Given the Developer allows the models "opus" and "sonnet"
  When an agent spawns Sub-agent "reviewer" with model "sonnet"
  Then "reviewer" starts on model "sonnet"
  And the team list shows "reviewer" with model "sonnet"

Scenario: A model not on the list is refused
  Given the Developer allows the models "opus" and "sonnet"
  When an agent spawns Sub-agent "reviewer" with model "haiku"
  Then the spawn is refused with "model not allowed" naming "opus" and "sonnet"
  And no agent named "reviewer" exists

Scenario: No model may be chosen when the Developer allows none
  Given the Developer allows no models
  When an agent spawns Sub-agent "reviewer" with model "sonnet"
  Then the spawn is refused with "model not allowed" saying no model may be chosen
  And no agent named "reviewer" exists

Scenario: No model named, none allowed: unchanged spawn
  Given the Developer allows no models
  When an agent spawns Sub-agent "coder" without a model
  Then "coder" starts with exactly the Developer's spawn options
  And the team list shows "coder" without a model

Scenario: No model named, some allowed: unchanged spawn
  Given the Developer allows the model "opus"
  When an agent spawns Sub-agent "coder" without a model
  Then "coder" starts with exactly the Developer's spawn options
  And the team list shows "coder" without a model

Scenario: Blanks around the model are ignored
  Given the Developer allows the model "opus"
  When an agent spawns Sub-agent "reviewer" with model " opus "
  Then "reviewer" starts on model "opus"

Scenario: A chosen model replaces the spawn options' model only
  Given the Developer's spawn options name model "sonnet" and permission mode "acceptEdits"
  And the Developer allows the model "opus"
  When an agent spawns Sub-agent "reviewer" with model "opus"
  Then "reviewer" starts on model "opus", named once, with permission mode "acceptEdits"
  And its task still comes last, after the end of the options

Scenario: The next spawn without a model uses the spawn options again
  Given the Developer's spawn options name model "sonnet" and "opus" is allowed
  And Sub-agent "reviewer" was spawned with model "opus"
  When an agent spawns Sub-agent "coder" without a model
  Then "coder" starts on model "sonnet"

Scenario: The Daemon refuses an unusable allow-list
  Given the Developer starts the Daemon allowing the model "--dangerous"
  Then the Daemon does not start and says the allowed model is not a model name
```

### US-03 — No trust question for Daemon-started Claude Code [P0]
**As a** Developer, **I want** Claude Code agents the Daemon starts not to stop at the folder trust question,
**so that** agent teams run without me typing into them.

```gherkin
Scenario: A new folder is trusted before Claude Code starts in it
  Given Claude Code's settings do not trust folder "blog" nor any folder above it
  And the settings hold other folders and preferences
  When the Developer starts a Claude Code Root Agent in "blog"
  Then Claude Code's settings trust "blog"
  And a copy of the settings as they were before is kept next to them
  And every other folder and preference in the settings is unchanged
  And the agent starts

Scenario: A folder inside a trusted folder is left alone
  Given Claude Code's settings trust folder "shop"
  When a Claude Code agent starts in a folder inside "shop"
  Then Claude Code's settings are unchanged
  And no copy is made

Scenario: An already trusted folder is left alone
  Given Claude Code's settings trust folder "blog"
  When a Claude Code agent starts in "blog"
  Then Claude Code's settings are unchanged

Scenario: Missing settings stay missing
  Given Claude Code has no settings file
  When a Claude Code agent starts in "blog"
  Then still no settings file exists
  And the agent starts

Scenario: Unreadable settings are left alone
  Given Claude Code's settings file is not valid
  When a Claude Code agent starts in "blog"
  Then the settings file is unchanged
  And the agent starts

Scenario: The Developer turned the behaviour off
  Given the Developer started the Daemon with folder trust off
  And Claude Code's settings do not trust "blog"
  When a Claude Code agent starts in "blog"
  Then Claude Code's settings are unchanged

Scenario: Programs other than Claude Code are not affected
  Given Claude Code's settings do not trust "blog"
  When an agent running another program starts in "blog"
  Then Claude Code's settings are unchanged

Scenario: Sub-agents are covered too
  Given Claude Code's settings do not trust the project folder of "blog" nor any folder above it
  When an agent spawns a Claude Code Sub-agent in the project folder of "blog"
  Then Claude Code's settings trust that folder
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - A Terminal is remembered while it is open. It is forgotten when its tab is closed, when its shell exits by itself,
    when its Project is closed, when its Project is forgotten, or when its place is gone at restore. A Daemon stop or
    crash does not forget it.
    A shell that ends while the Daemon is stopping counts as a Daemon stop. A Project closed and reopened while its
    Terminals are being restored still ends with every running Terminal remembered.
  - Restore happens once per Project open, only for remembered Terminals the Daemon does not hold, in their original
    order, with their original identity, name and place.
  - A model choice is valid only when, with blanks trimmed, it is exactly one of the Allowed Models. The Allowed Models
    are model names: no blanks, not starting with "-".
  - Folder trust is added only for Claude Code, only for the exact starting folder, only when neither it nor a folder
    above it is trusted, only when the settings exist and can be read, and only after a copy is kept.
- **Edge Cases:** a Terminal that cannot start at restore (folder gone) is forgotten and the others still come back;
  a settings write that fails leaves the agent starting anyway; two agents starting at once never lose each other's
  trust mark.

---

## 5. UI/UX Design & Interaction

N/A — no window change. The team list (agent tools and `orchestrator list`) gains the agent's model.

---

## 6. Non-Functional Requirements

- **Security:** an agent can only choose among the Developer's Allowed Models, and a model can never be read as an
  option. Folder trust touches nothing but the one folder's trust mark; the copy and the settings stay readable by the
  owner only. Names, branches and folders that agents print through `cajex orchestrator` are shown
  without terminal control sequences.
- **Performance:** opening a Project with remembered Terminals is not noticeably slower than opening them by hand.

---

## 7. Dependencies & Risks

- Claude Code's settings file layout is Claude Code's own and may change; Cajex reads it defensively and leaves it
  alone when it does not understand it. Claude Code rewrites the file itself, without a lock Cajex could share: when
  both write in the same instant one change can be lost (the trust mark, then the question appears as before; or
  Claude Code's own change). The window is a read and an immediate replace, done only when a folder is not yet
  trusted, and the copy kept beforehand allows recovery.
- Changes the agent-tool protocol (a new spawn option, a new team-list field): Tier 2.
