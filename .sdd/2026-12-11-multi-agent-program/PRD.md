# Product Requirements Document (PRD) — Multi Agent Program

**Status:** In Review
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (agent runtime, orchestrator, Terminal UI)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** Only Claude Code is a full member of a Cajex team. Any other coding-agent program can be
  started, but it cannot use the Agent Tools, gets no Turn Reminders and is stopped by its own folder-trust question.
  The Developer wants to mix programs in one team — for example a lead on Claude Code and a reviewer on Codex, so the
  review is not anchored on the author's reasoning — and to let the lead decide how freely each Sub-agent may act.
- **Expected Outcome:**
  - Five Agent Programs are supported: Claude Code, Codex, OpenCode, Junie and Antigravity. Each installed one can be a
    Root Agent or a Sub-agent and spawn, list, message, read its Inbox and report a result.
  - A spawner chooses its Sub-agent's Agent Program, model and Permission Level, within what the Developer allows.
  - An Agent Program that cannot receive Turn Reminders still works in the team and is visibly marked degraded.
  - The Developer picks the Agent Program of a Root Agent from a picker that shows which programs are installed.
  - Adding a sixth Agent Program later means adding that one program, without changing how the others behave.
- **Out of Scope:**
  - Passing each permission question a running Sub-agent meets to its Parent Agent, one by one.
  - A read-only planning level.
  - Agent Programs other than the five named.
  - Installing, updating or signing in to any Agent Program for the Developer.

---

## 2. User Personas

- **Primary Role(s):**
  - The **Developer**, who starts the Daemon with its Agent Program settings and starts Root Agents.
  - An **Agent** (any supported Agent Program) acting through the Agent Tools — typically a lead the Developer has told
    which Agent Program and Permission Level to use for each teammate.
- **Usage Context:** the Developer's own machine (macOS first, Linux best-effort) with the Daemon running; agents run
  inside the Daemon; the Developer works in the Terminal UI or the command line.

---

## 3. User Stories & Acceptance Criteria

The Permission Levels, lowest to highest: **ask every time**, **approve edits**, **auto**, **approve everything**.
Unless a scenario says otherwise: the Default Agent Program is Claude Code, the Highest Permission Level is auto, and
the spawning agent runs at auto. Refusal messages are quoted exactly; a refused spawn creates nothing (no agent, no
worktree, no queue place).

### US-01 — The Developer sets up the Agent Programs [P0]
**As the** Developer, **I want** to say which Agent Program is the default and how each one is found and started,
**so that** agents run the programs I have, the way I want.

```gherkin
Scenario: A program found under its usual name is installed
  Given Codex is found under its usual name
  When the Daemon starts
  Then Codex is listed as installed

Scenario: A program the Developer pointed to is installed
  Given OpenCode is only a shortcut in the Developer's personal shell settings
  And the Developer pointed the Daemon to where OpenCode's program is
  When the Daemon starts
  Then OpenCode is listed as installed

Scenario: A program that is only a personal shell shortcut is not installed
  Given OpenCode is only a shortcut in the Developer's personal shell settings
  And the Developer gave no place for OpenCode
  When the Daemon starts
  Then OpenCode is listed as not installed

Scenario: A place that does not exist leaves the program not installed and is warned about
  Given the Developer pointed Junie to a place that does not exist
  When the Daemon starts
  Then the Daemon starts
  And Junie is listed as not installed
  And the Daemon warns "junie: no program at the place given"

Scenario: The Developer chooses the Default Agent Program
  Given Codex is installed
  And the Developer chose Codex as the Default Agent Program
  When a Sub-agent is spawned naming no Agent Program
  Then the Sub-agent runs Codex

Scenario: Each Agent Program starts with its own extra options
  Given the Developer gave Codex the extra option "search on"
  And the Developer gave Claude Code no extra option
  When one Sub-agent is spawned on Codex and one on Claude Code
  Then only the Codex Sub-agent starts with "search on"
```

### US-02 — A spawner chooses the Agent Program of its Sub-agent [P0]
**As an** Agent, **I want** to name the Agent Program my Sub-agent runs, **so that** a team can mix programs.

```gherkin
Scenario: The named Agent Program runs
  Given Codex is installed
  When a Sub-agent is spawned naming Codex
  Then the Sub-agent runs Codex
  And the team list shows its Agent Program as Codex

Scenario: No Agent Program named runs the default
  When a Sub-agent is spawned naming no Agent Program
  Then the Sub-agent runs Claude Code

Scenario: A program that is not installed is refused
  Given OpenCode is not installed
  When a Sub-agent is spawned naming OpenCode
  Then the spawn is refused with "OpenCode is not installed"
  And nothing is created

Scenario: A program that is not supported is refused
  When a Sub-agent is spawned naming Aider
  Then the spawn is refused with "Aider is not a supported agent program; use one of: Claude Code, Codex, OpenCode, Junie, Antigravity"
  And nothing is created

Scenario: A default that is not installed is refused
  Given the Default Agent Program is not installed
  When a Sub-agent is spawned naming no Agent Program
  Then the spawn is refused with "the default agent program Claude Code is not installed"
  And nothing is created
```

### US-03 — Models are allowed per Agent Program [P0]
**As the** Developer, **I want** each Agent Program to have its own Allowed Models, **so that** a spawner can only
choose a model that program actually offers.

```gherkin
Scenario: An Allowed Model of the chosen program is accepted
  Given Codex's Allowed Models are "gpt-5.5"
  When a Sub-agent is spawned on Codex with model "gpt-5.5"
  Then the Sub-agent runs Codex on model "gpt-5.5"
  And the team list shows its model as "gpt-5.5"

Scenario: A model allowed only for another program is refused
  Given Codex's Allowed Models are "gpt-5.5"
  And Claude Code's Allowed Models are "opus"
  When a Sub-agent is spawned on Codex with model "opus"
  Then the spawn is refused with "model opus is not allowed for Codex; allowed: gpt-5.5"
  And nothing is created

Scenario: No model named keeps the Developer's options
  Given the Developer gave Codex the extra option "model gpt-5.5-mini"
  When a Sub-agent is spawned on Codex naming no model
  Then the Sub-agent runs Codex on model "gpt-5.5-mini"

Scenario: A program without Allowed Models refuses every model
  Given OpenCode has no Allowed Models
  When a Sub-agent is spawned on OpenCode with model "sonnet"
  Then the spawn is refused with "no model may be chosen for OpenCode"
  And nothing is created
```

### US-04 — A spawner chooses the Permission Level of its Sub-agent [P0]
**As an** Agent acting for the Developer, **I want** to choose how freely my Sub-agent may act, **so that** a coder can
edit without asking while I stay within what the Developer allows.

```gherkin
Scenario: The chosen level is applied in the program's own terms
  When a Sub-agent is spawned on Codex at approve edits
  Then the Sub-agent changes files without asking
  And it still asks before running a command
  And the team list shows its Permission Level as approve edits

Scenario: The same level applies whichever program runs
  When one Sub-agent is spawned on Claude Code at approve edits and one on Antigravity at approve edits
  Then both change files without asking
  And both still ask before running a command

Scenario: No level named runs at auto
  When a Sub-agent is spawned naming no Permission Level
  Then the Sub-agent runs at auto

Scenario: Exactly the Highest Permission Level is allowed
  When a Sub-agent is spawned at auto
  Then the Sub-agent runs at auto

Scenario: A level above the Highest Permission Level is refused
  When a Sub-agent is spawned at approve everything
  Then the spawn is refused with "permission level approve everything is above the highest allowed: auto"
  And nothing is created

Scenario: A spawner cannot give more than its own level
  Given the spawning agent runs at ask every time
  When it spawns a Sub-agent at approve edits
  Then the spawn is refused with "permission level approve edits is above your own: ask every time"
  And nothing is created

Scenario: With no level named, a spawner below auto passes on its own level
  Given the spawning agent runs at approve edits
  When it spawns a Sub-agent naming no Permission Level
  Then the Sub-agent runs at approve edits

Scenario: A level the program does not offer is refused
  Given Junie offers approve edits and approve everything only
  When a Sub-agent is spawned on Junie at ask every time
  Then the spawn is refused with "Junie does not offer ask every time; it offers: approve edits, approve everything"
  And nothing is created

Scenario: With no level named, a program without auto runs at its highest level below auto
  Given OpenCode offers ask every time, approve edits and approve everything
  When a Sub-agent is spawned on OpenCode naming no Permission Level
  Then the Sub-agent runs at approve edits
  And the team list shows its Permission Level as approve edits
```

### US-05 — Every supported Agent Program works in the team [P0]
**As an** Agent on any supported program, **I want** the same Agent Tools as a Claude Code agent, **so that** I am a
full member of my team.

```gherkin
Scenario Outline: An agent on any supported program uses the Agent Tools
  Given a Sub-agent runs <program>
  When it spawns a helper, lists its team, sends its Parent Agent a message and reports its result
  Then the helper is listed in the team with this agent as its Parent Agent
  And the team list it receives names every agent of its Project
  And its Parent Agent's Inbox holds the message and the Result Report

  Examples:
    | program     |
    | Claude Code |
    | Codex       |
    | OpenCode    |
    | Junie       |
    | Antigravity |

Scenario: A program without Turn Reminders is degraded and marked
  Given a Sub-agent runs an Agent Program that cannot receive Turn Reminders
  When the team is listed
  Then that agent is marked "no turn reminder"
  And its tile title shows "no turn reminder"

Scenario: A degraded agent sees a message only when it reads its Inbox
  Given a degraded agent has an unread message
  When it starts a new turn without reading its Inbox
  Then the message stays unread
  And it is shown the message when it reads its Inbox

Scenario: A Claude Code agent is not marked degraded
  Given a Sub-agent runs Claude Code
  When the team is listed
  Then that agent carries no "no turn reminder" mark
```

### US-06 — Only supported programs run as agents [P0]
**As the** Developer, **I want** agents to be one of the supported Agent Programs only, **so that** every agent can
work in its team.

```gherkin
Scenario: A plain command shell is refused as an agent
  When the Developer starts a plain command shell as an agent
  Then the start is refused with "not a supported agent program; open a Terminal for that"
  And no agent is created

Scenario: A supported program started by its exact place is accepted
  When the Developer starts an agent naming exactly where OpenCode's program is
  Then the agent runs OpenCode
  And the team list shows its Agent Program as OpenCode

Scenario: The Developer chooses the Permission Level of a Root Agent
  When the Developer starts a Root Agent at approve everything
  Then the Root Agent runs at approve everything

Scenario: A Root Agent with no level named runs at auto
  When the Developer starts a Root Agent naming no Permission Level
  Then the Root Agent runs at auto

Scenario: An earlier agent on an unsupported program stays as history
  Given an ended agent recorded before this change ran "bash"
  When the Developer lists the Project's agents
  Then that agent is listed with program "bash" and marked "unsupported program"
```

### US-07 — The Developer picks the Agent Program in the Terminal UI [P1]
**As the** Developer, **I want** a picker that shows which Agent Programs are installed, **so that** I start a Root
Agent on the program I want without guessing.

```gherkin
Scenario: The picker shows installed and not-installed programs apart
  Given Claude Code and Codex are installed
  When the Developer starts an agent in the Terminal UI
  Then a picker lists Claude Code, Codex, OpenCode, Junie and Antigravity
  And Claude Code and Codex are shown in normal colour
  And OpenCode, Junie and Antigravity are dimmed and marked "not installed"
  And Claude Code is chosen beforehand
  And the Permission Level auto is chosen beforehand

Scenario: A not-installed program cannot be confirmed
  Given Junie is not installed
  When the Developer picks Junie and confirms
  Then nothing starts
  And the picker says "Junie is not installed"

Scenario: The first installed program is chosen when the default is not installed
  Given Claude Code is not installed
  And Codex is the first installed program in the list
  When the picker opens
  Then Codex is chosen beforehand

Scenario: No installed program means nothing can start
  Given no Agent Program is installed
  When the picker opens
  Then it says "no agent program is installed"
  And nothing can be confirmed
```

### US-08 — Folder Trust covers every program that asks [P1]
**As the** Developer, **I want** no agent to stop at its program's folder-trust question, **so that** a new Sub-agent
starts working without me.

```gherkin
Scenario: A program that asks about folder trust has its folder trusted first
  Given Folder Trust is on
  And Codex asks whether to trust a folder it has not seen
  When a Sub-agent on Codex starts in a new worktree
  Then that worktree is marked trusted for Codex before Codex starts
  And Codex starts without asking

Scenario: A program that never asks is left alone
  Given an Agent Program that never asks about folder trust
  When an agent on it starts
  Then nothing is marked trusted for it

Scenario: Folder Trust off marks nothing
  Given Folder Trust is off
  When a Sub-agent on Codex starts in a new worktree
  Then nothing is marked trusted
```

---

## 4. Business Flow & Logic

- **Spawn flow:** pick the Agent Program (named, else default) → refuse if unsupported or not installed → pick the
  model (must be in that program's Allowed Models) → pick the Permission Level (named, else the highest level the
  program offers that is neither above auto nor above the spawner's own level; must not exceed the Highest Permission Level, the spawner's own level, or what the program
  offers) → the existing checks (Spawn Depth, Concurrency Cap, Agent Workspace) → start. All choice checks happen before
  anything is created.
- **Core Business Rules:**
  - Permission Levels are ordered: ask every time < approve edits < auto < approve everything.
  - A Sub-agent's level ≤ the Highest Permission Level and ≤ its spawner's level. A Root Agent's level is the
    Developer's choice, not limited by the Highest Permission Level.
  - An agent's Agent Program, model and Permission Level are recorded for its whole life and shown in the team list.
  - Whether an Agent Program is installed is decided when the Daemon starts; a program installed later needs a Daemon
    restart.
- **Edge Cases:**
  - An Agent Program that disappears while the Daemon runs: its next start fails as a program that could not start,
    exactly as today.
  - Folder Trust that cannot be written: only warned about; the agent still starts and the Developer answers the
    question, as today for Claude Code.
  - An agent whose program cannot receive Turn Reminders is never refused for that reason.

---

## 5. UI/UX Design & Interaction

- **Prototype Link:** N/A
- **Key Interactions:**
  - Agents Page, start an agent: the picker shows the five Agent Programs (installed in normal colour; not installed
    dimmed with "not installed"), then the Permission Level (default auto). Confirming a not-installed program does
    nothing and says so.
  - Agent Tile title: shows "no turn reminder" for a Degraded Agent.
  - Team list (agents and the command line): each agent's Agent Program, model and Permission Level.
- **Empty state:** "no agent program is installed" in the picker.

---

## 6. Non-Functional Requirements

- **Performance:** a spawn is not noticeably slower than today; whether programs are installed is not re-checked on
  every spawn.
- **Security:** a spawner can never raise a Sub-agent above its own Permission Level or the Highest Permission Level;
  everything an agent is given at start that holds its Agent Token stays readable by the owner only and is removed
  when the agent ends, as today.
- **Compatibility:** macOS first, Linux best-effort; the Developer's existing Claude Code set-up keeps working with no
  new settings.
- **Analytics / Tracking:** N/A — the Daemon log names each agent's Agent Program and Permission Level at start, and
  every not-installed program at Daemon start.

---

## 7. Dependencies & Risks

- **External Dependencies:** the five Agent Programs themselves, each with its own way to be given the Agent Tools,
  Turn Reminders, permission modes, model choice and folder trust.
- **Known Risks:**
  - How Codex, OpenCode and Junie take the Agent Tools, which Permission Levels each offers, and whether each can
    receive Turn Reminders must be checked against each program's current documentation before the architecture is
    fixed. Codex is not installed on the Developer's machine yet.
  - Acceptance checks cannot install the real programs; they use a stand-in program placed where a supported program
    is expected, so they verify what Cajex gives each program, not the program itself.
  - Program behaviour changes with their releases; a mapping that is right today may drift.

---

## 8. Appendix

- Requirements brief: `BRIEF.md` (same folder).
- Decisions taken after the brief (2026-12-11):
  - The default Permission Level is auto, for Root Agents and Sub-agents alike; the Highest Permission Level defaults to
    auto as well (raised from approve edits so the default can be reached). With no level named, a spawner below auto
    passes on its own level.
  - A spawner can never give more than its own level.
  - A program without auto (Junie, OpenCode) runs, when no level is named, at the highest level it offers below auto.
  - Junie and OpenCode are degraded (no Turn Reminder) in this release; Claude Code, Codex and Antigravity are not.
  - A Root Agent's level is chosen at start and is not limited by the Highest Permission Level.
  - Ended agents that ran an unsupported program stay listed as history, marked "unsupported program".
  - A read-only planning level is not part of this release.
- Related: `.sdd/2026-12-09-orchestrator-mcp/PRD.md` (Agent Tools), `.sdd/2026-12-09-guardrails/` (spawn checks),
  `docs/tech-stack.md` amendment 8 (Folder Trust).
