# Product Requirements Document (PRD) — Terminal UI

> **Superseded in part (2026-12-10, Folder Projects — `.sdd/2026-12-10-folder-project/`):** a Project is any folder
> (kept as chosen, no repository needed; no Project Folder holds another); its repositories are found by themselves;
> worktrees are cut at a place on a branch (started, taken over or followed from the remote) and kept under the
> Worktree Home, not in `<repository>/.worktrees/` (nothing is written to `.git/info/exclude` any more); only branches
> Cajex started are deleted. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Status:** Finalized (autonomous run; see Assumptions in `BRIEF.md`, design in `DESIGN.md`)

> **Superseded in part (2026-12-10):** the three-column window described here (Project Rail, agent list, Preview) was replaced by the page-based window in PR #9 (`.sdd/2026-12-09-workspace-pages/`). Command palette, forms and status logic were kept. Current terms: `.sdd/UL-MAP.md`. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (guardrails and message views will extend this window)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** Every Daemon capability (projects, worktrees, agents) is reachable only through separate
  commands. Driving several projects and agents means typing identifiers again and again and never seeing the whole
  picture at once.
- **Expected Outcome:**
  - One window shows every project, the selected project's agents and worktrees, and a live view of one agent.
  - Every action is reachable by a key and by name in a command palette.
  - The window is honest about the Daemon being away and recovers by itself.
  - The window stays quick with 5 projects and 15 agents.
- **Out of Scope:** messages and inbox, freezing, spawn-relationship graph, identicons, mouse, typing into an agent from
  the preview, removing projects, creating / removing worktrees, a desktop app.

---

## 2. User Personas

- **Primary Role(s):** The Developer (single user, owner of the machine).
- **Usage Context:** A terminal on the Developer's macOS (Linux best-effort) machine, at least 80 columns × 24 rows,
  with or without the Daemon running.

---

## 3. User Stories & Acceptance Criteria

All scenarios observe what the window shows. "Shows" means the text is visible in the window within 5 seconds.

### US-01 — See every project at a glance [P0]
**As a** Developer, **I want** a rail listing every project with its open state and live agent count, **so that** I know
where work is happening.

```gherkin
Scenario: An open project shows its live agent count
  Given project "alpha" is open with 2 running agents and 1 exited agent
  When the Developer opens the window
  Then the rail shows "alpha" marked open with a live agent count of 2

Scenario: A closed project without agents shows zero
  Given project "beta" is registered and closed and has no agents
  When the Developer opens the window
  Then the rail shows "beta" marked closed with a live agent count of 0

Scenario: No projects registered
  Given no project is registered
  When the Developer opens the window
  Then the rail shows "No projects" and the hint to press "a" to add one
```

### US-02 — Add, open and close projects [P0]
**As a** Developer, **I want** to manage projects from the window, **so that** I don't leave it for routine changes.

```gherkin
Scenario: Adding a repository folder registers it
  Given a repository folder "gamma" that is not registered
  When the Developer adds a project with that folder
  Then the rail shows "gamma" marked closed

Scenario: Opening a closed project
  Given project "alpha" is closed and selected
  When the Developer opens the project
  Then the rail shows "alpha" marked open

Scenario: Closing an open project
  Given project "alpha" is open and selected
  When the Developer closes the project
  Then the rail shows "alpha" marked closed

Scenario: Adding a folder that is not a repository is refused
  Given a folder that is not a repository
  When the Developer adds a project with that folder
  Then no new project appears in the rail
  And the status bar shows the Daemon's reason "folder is not a repository"
```

### US-03 — See the selected project's agents and worktrees [P0]
**As a** Developer, **I want** the agents and worktrees of the project I selected, **so that** I can act on them.

```gherkin
Scenario: Only the selected project's agents are listed
  Given project "alpha" has agent "a1" running and agent "a2" exited
  And project "beta" has agent "b1"
  When the Developer selects "alpha"
  Then the agent list shows "a1" as running and "a2" as exited
  And the agent list does not show "b1"

Scenario: A project without agents
  Given project "alpha" is open and has no agents
  When the Developer selects "alpha"
  Then the agent list shows "No agents" and the hint to press "s" to start one

Scenario: Agents that record who started them are shown as a tree
  Given agent "c1" was started by agent "p1" in the selected project
  When the agent list is shown
  Then "c1" is shown directly below "p1" and indented further than "p1"

Scenario: Agents without a recorded starter are listed flat, oldest first
  Given agents "first" then "second" were started in the selected project, neither by another agent
  When the agent list is shown
  Then "first" is shown above "second" at the same indentation

Scenario: The selected project's worktrees are listed
  Given the selected project has a worktree for owner "feature-x"
  When the Developer selects the project
  Then the worktree section shows the branch "cajex/feature-x"
```

### US-04 — Start and stop agents [P0]
**As a** Developer, **I want** to start and stop agents from the window, **so that** I control work without commands.

```gherkin
Scenario: Starting an agent in an open project
  Given project "alpha" is open and selected
  When the Developer starts an agent with program "sleep 30" and leaves the folder as suggested
  Then the agent list shows a new agent named "sleep" as running
  And that agent works in "alpha"'s folder

Scenario: Leaving the program empty starts the Claude Code agent
  Given project "alpha" is open and selected
  When the Developer opens the start form
  Then the program field suggests "claude"

Scenario: Starting an agent in a closed project is refused by the window
  Given project "alpha" is closed and selected
  When the Developer asks to start an agent
  Then no start form opens
  And the status bar shows "open the project first"

Scenario: Starting an agent in a missing folder is refused
  Given project "alpha" is open and selected
  When the Developer starts an agent in a folder that does not exist
  Then no new agent appears
  And the status bar shows the Daemon's reason "working directory does not exist"

Scenario: Stopping a running agent
  Given agent "a1" is running and selected
  When the Developer stops the agent
  Then the agent list shows "a1" as exited
```

### US-05 — Preview the selected agent [P0]
**As a** Developer, **I want** a live simplified view of the selected agent's output, **so that** I can follow it
without attaching.

```gherkin
Scenario: The preview shows live output
  Given agent "ticker" prints "tick 1", then "tick 2" a second later
  When the Developer selects "ticker"
  Then the preview shows "tick 1"
  And then the preview shows "tick 2"

Scenario: Switching agents switches the preview
  Given agent "a1" printed "AAA" and agent "a2" printed "BBB"
  And "a1" is selected and its preview shows "AAA"
  When the Developer selects "a2"
  Then the preview shows "BBB"
  And the preview does not show "AAA"

Scenario: An exited agent's output stays visible
  Given agent "short" printed "done" and exited
  When the Developer selects "short"
  Then the preview shows "done"

Scenario: Nothing selected
  Given the selected project has no agents
  When the window is shown
  Then the preview shows "Select an agent to preview its output"
```

### US-06 — Attach and merge [P0]
> **Updated 2026-12-10:** merge is always available and goes through the Daemon's merge call; the scenarios below
> replace the earlier text-output ones and "not available yet".
**As a** Developer, **I want** to jump into an agent's full terminal and to merge a worktree from the window, **so
that** I can interact and integrate without leaving it.

```gherkin
Scenario: Attaching hands the terminal to the agent and comes back
  Given agent "a1" is selected and attaching is available
  When the Developer attaches
  Then the agent's full terminal is opened for "a1"
  And after the Developer detaches the window shows the normal layout again with "a1" selected

Scenario: Merging a worktree reports its outcome
  Given agent "a" works in a worktree on branch "cajex/a" with a committed change
  When the Developer merges the agent's worktree
  Then the Daemon merges it into its base branch as one change
  And the status bar shows "merged cajex/a into main as" and the first 12 characters of the change's id

Scenario: A conflicting merge lists the conflicting files
  Given the worktree and its base branch both changed "shared.txt"
  When the Developer merges the agent's worktree
  Then nothing is merged
  And the status bar shows "conflict merging cajex/a into main, nothing was merged: shared.txt"

Scenario: A refused merge shows the Daemon's reason
  Given the Daemon refuses the merge with "nothing to merge"
  When the Developer merges the agent's worktree
  Then the status bar shows "cannot merge cajex/a: nothing to merge"
```

### US-07 — Command palette [P0]
**As a** Developer, **I want** every action listed by name, **so that** I need not memorise keys.

```gherkin
Scenario: The palette filters as the Developer types
  Given the palette is open
  When the Developer types "stop"
  Then the palette lists "Stop agent"
  And the palette does not list "Open project"

Scenario: Choosing an action runs it and closes the palette
  Given project "beta" is closed and selected
  And the palette is open
  When the Developer types "open project" and confirms
  Then the palette is closed
  And the rail shows "beta" marked open

Scenario: A refresh does not move the highlighted action
  Given the palette is open
  And the Developer types "new"
  And the Developer moves the highlight down to the second match
  When the window refreshes
  Then the second match is still highlighted

Scenario: Typing highlights the first match again
  Given the palette is open
  And the Developer has moved the highlight down to the fourth action
  When the Developer types "agent"
  Then the first match is highlighted

Scenario: Text matching nothing
  Given the palette is open
  When the Developer types "zzzz"
  Then the palette shows "No matching actions"

Scenario: An action that cannot run explains why
  Given the selected project has no agents
  And the palette is open
  When the Developer chooses "Stop agent"
  Then nothing runs
  And the status bar shows "select an agent first"
```

### US-08 — The Daemon may be away [P0]
**As a** Developer, **I want** to be told plainly when the Daemon is away, **so that** I know what to do.

```gherkin
Scenario: Opening the window without a Daemon
  Given no Daemon is running
  When the Developer opens the window
  Then the window shows "Cannot reach the Cajex daemon"
  And the window shows where it looked for the Daemon
  And the window shows the hint "cajex daemon"

Scenario: The window recovers when the Daemon starts
  Given the window shows "Cannot reach the Cajex daemon"
  When the Daemon starts
  Then the window shows the normal layout with the project rail

Scenario: The Daemon stops while the window is in use
  Given the window shows the normal layout
  When the Daemon stops
  Then the window shows "Cannot reach the Cajex daemon"
```

### US-09 — Quick with a full workspace [P1]
**As a** Developer, **I want** the window to stay quick when busy, **so that** it remains my daily cockpit.

```gherkin
Scenario: Five projects and fifteen agents
  Given 5 open projects with 3 running agents each
  When the Developer opens the window
  Then the rail shows all 5 projects within 5 seconds
  When the Developer moves to the last project
  Then the agent list shows that project's 3 agents within 2 seconds
```

### US-10 — Open and leave the window [P0]
**As a** Developer, **I want** one command to open the window and one key to leave it.

```gherkin
Scenario: Leaving the window
  Given the window shows the normal layout
  When the Developer presses "q"
  Then the window closes and the Developer is back at the command line
```

---

## 4. Business Flow & Logic

- **Happy path:** open window → rail lists projects (first selected) → middle lists its agents and worktrees → first
  agent's preview runs → Developer acts by key or palette → the window refreshes about once a second.
- **Selection:** changing the selected project resets the agent selection to its first agent; the preview follows the
  selected agent; when the selected agent disappears the first remaining one is selected.
- **Edge cases:** Daemon away → dedicated screen, retry every 2 seconds; any refused action → status bar shows the
  Daemon's reason; an action needing a selection without one → status bar says what to select; a closed project cannot
  start agents.

---

## 5. UI/UX Design & Interaction

See `DESIGN.md` (layout, keys, states, colours, Mobbin references).

---

## 6. Non-Functional Requirements

- **Performance:** a key press is answered without waiting for the Daemon; refreshes never block input. 5 projects and
  15 agents render within the US-09 bounds.
- **Security:** the window talks only to the local Daemon; it never reaches a project or agent outside what the Daemon
  lists.
- **Compatibility:** macOS first, Linux best-effort; terminal at least 80 × 24; true-colour preferred, degrades on 256 / 16 colours.

---

## 7. Dependencies & Risks

- Depends on project-context, worktree-lifecycle and agent-runtime (merged).
- Attach (F9) and merge (F7) are built in parallel; until they land those actions show "not available yet".
- The agent tree needs agents to record who started them (F5); until then the list is flat.

---

## 8. Appendix

- Product spec section 02; `docs/tech-stack.md` (TUI row, spec amendment 4).
