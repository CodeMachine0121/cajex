# Product Requirements Document (PRD) — Guardrails

**Status:** Finalized (autonomous run; see Assumptions in `BRIEF.md`)

> **Superseded in part (2026-12-10):** the Project Rail marks described here moved to the top bar of the page-based window (PR #9: `‖ frozen`, `! rate limit hit`); the Daemon-side rules are unchanged. Freeze and thaw are Developer-only since PR #21. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (last MVP feature; dogfooding starts after it)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** Agents can spawn Sub-agents, message each other and run without bound. A chain of spawns, a
  message storm between two agents or too many agents at once can burn the Developer's machine and budget before
  anyone notices, and there is no way to stop a whole project's agents on the spot while keeping their state.
- **Expected Outcome:**
  - A spawn deeper than the max spawn depth (default 2) is refused before anything is created, telling the agent to
    finish the task itself.
  - A project never runs more spawned work than its concurrency cap (default 24 live agents); extra Sub-agents wait in
    the project's Spawn Queue and start by themselves, first come first served, when a place frees up.
  - Agents of a project send at most the message rate limit (default 20 messages per minute); beyond it messages are
    refused and the Developer sees a rate-limit warning for the project.
  - The Developer freezes one project or every project in one action (agents paused with everything they started,
    output kept) and thaws them again.
  - All three limits are chosen when the Daemon starts; 0 means no limit.
  - The Terminal UI shows queued and frozen agents, the queue position, the project's messages and result reports, the
    warning, and offers freeze / thaw keys; the command line offers the same.
  - An agent's launch files are removed when it ends.
- **Out of Scope:** automatic pause on the rate limit; queuing or refusing the Developer's own agents; freezing a
  single agent; per-project limit values; keeping queue, frozen marks or warnings across a Daemon restart; removing a
  Sub-agent's Worktree when it ends; stopping agents when a project closes (closing keeps them running — documented).

---

## 2. User Personas

- **Primary Role(s):** the **Developer**, who sets the limits, watches the Terminal UI or the command line, freezes and
  thaws projects and clears warnings; an **Agent** acting through the bridge, which meets the limits.
- **Usage Context:** the Developer's own machine with the Daemon running, several projects open, agents spawning
  Sub-agents on their own.

---

## 3. User Stories & Acceptance Criteria

Refusal messages are quoted exactly. Refusal kinds a caller can tell apart: "refused as over a limit", "refused as not
allowed now", "refused as not found". Where a scenario needs a small limit, the Daemon is started with it.

### US-01 — Max spawn depth [P0]
**As the** Developer, **I want** spawning to stop at a fixed depth, **so that** agents cannot delegate endlessly.

```gherkin
Scenario: A root agent spawns a Sub-agent at depth 1
  Given the max spawn depth is 2
  And root agent R1 of open project "shop"
  When R1 spawns Sub-agent "h1"
  Then "h1" is running at Spawn Depth 1

Scenario: A depth-1 agent spawns a Sub-agent at depth 2
  Given the max spawn depth is 2
  And Sub-agent H1 at Spawn Depth 1
  When H1 spawns Sub-agent "h2"
  Then "h2" is running at Spawn Depth 2

Scenario: A depth-2 agent is told to finish the task itself
  Given the max spawn depth is 2
  And Sub-agent H2 at Spawn Depth 2
  When H2 spawns Sub-agent "h3"
  Then it is refused as over a limit, with "spawn depth limit reached: max 2, finish the task yourself instead of spawning another agent"
  And no Worktree and no agent named "h3" exist

Scenario: The depth check comes before the spawn details are checked
  Given the max spawn depth is 2
  And Sub-agent H2 at Spawn Depth 2
  When H2 spawns with an unknown role
  Then it is refused as over a limit, with the spawn depth limit message

Scenario: A max spawn depth of 1 stops depth-1 agents
  Given the max spawn depth is 1
  And Sub-agent H1 at Spawn Depth 1
  When H1 spawns Sub-agent "h2"
  Then it is refused as over a limit

Scenario: A max spawn depth of 0 means no limit
  Given the max spawn depth is 0
  And Sub-agent H2 at Spawn Depth 2
  When H2 spawns Sub-agent "h3"
  Then "h3" is running at Spawn Depth 3
```

### US-02 — Concurrency cap and Spawn Queue [P0]
**As the** Developer, **I want** a project to run a bounded number of agents with extra Sub-agents waiting their turn,
**so that** spawning cannot overload the machine yet no requested work is lost.

```gherkin
Scenario: A spawn below the concurrency cap starts at once
  Given the concurrency cap is 2
  And project "shop" has 1 live agent R1
  When R1 spawns Sub-agent "h1"
  Then "h1" is running

Scenario: A spawn at the concurrency cap waits in the Spawn Queue
  Given the concurrency cap is 2
  And project "shop" has 2 live agents, one of them R1
  When R1 spawns Sub-agent "h2"
  Then the spawn is accepted and "h2" is queued at queue position 1
  And R1 is told "h2" is queued at position 1
  And the Worktree and branch of "h2" already exist
  And the program of "h2" has not started

Scenario: Queued Sub-agents start in spawn order when places free up
  Given the concurrency cap is 2 and project "shop" is full
  And "h2" is queued at position 1 and "h3" at position 2
  When one live agent of "shop" ends
  Then "h2" starts running by itself
  And "h3" is queued at position 1

Scenario: One project's full Spawn Queue does not delay another project
  Given the concurrency cap is 2
  And project "shop" has 2 live agents and a queued Sub-agent
  And project "blog" has 1 live agent B1
  When B1 spawns Sub-agent "b2"
  Then "b2" is running

Scenario: Stopping a queued Sub-agent removes it from the Spawn Queue
  Given "h2" is queued at position 1 and "h3" at position 2
  When the Developer stops "h2"
  Then "h2" is exited, stopped, and never ran
  And "h3" is queued at position 1

Scenario: The Developer's own agent is never queued
  Given the concurrency cap is 2
  And project "shop" has 2 live agents
  When the Developer starts an agent in "shop"
  Then it is running and "shop" has 3 live agents

Scenario: Frozen agents count as live
  Given the concurrency cap is 2
  And project "shop" has 2 frozen agents
  When "shop" is thawed and R1 spawns Sub-agent "h3"
  Then "h3" is queued

Scenario: A concurrency cap of 0 means no limit
  Given the concurrency cap is 0
  And project "shop" has 3 live agents, one of them R1
  When R1 spawns Sub-agent "h4"
  Then "h4" is running
```

### US-03 — Message rate limit [P0]
**As the** Developer, **I want** messages between agents capped per project and to be warned when the cap is hit,
**so that** two agents cannot talk in circles unnoticed.

```gherkin
Scenario: A message under the rate limit is delivered
  Given the message rate limit is 3
  And agents of "shop" sent 2 messages in the last minute
  When R1 sends a message to H1
  Then H1's Inbox receives it

Scenario: A message over the rate limit is refused and the project is flagged
  Given the message rate limit is 3
  And agents of "shop" sent 3 messages in the last minute
  When R1 sends a message to H1
  Then it is refused as over a limit, with "message rate limit reached: 3 per minute in this project, stop sending messages and wait for the developer"
  And H1's Inbox does not receive it
  And "shop" shows a rate-limit warning with 1 refused message

Scenario: Messages older than one minute no longer count
  Given the message rate limit is 3
  And agents of "shop" sent 3 messages, the oldest more than 60 seconds ago
  When R1 sends a message
  Then it is delivered

Scenario: The message rate limit is per project
  Given the message rate limit is 3
  And agents of "shop" sent 3 messages in the last minute
  When an agent of "blog" sends a message
  Then it is delivered and "blog" shows no warning

Scenario: Result reports are never refused or counted
  Given the message rate limit is 3
  And agents of "shop" sent 3 messages in the last minute
  When Sub-agent H1 reports its result
  Then the Parent Agent's Inbox receives the result report

Scenario: The Developer clears the rate-limit warning
  Given "shop" shows a rate-limit warning
  When the Developer clears it
  Then "shop" shows no warning
  And the messages of "shop" are unchanged

Scenario: A message rate limit of 0 means no limit
  Given the message rate limit is 0
  When agents of "shop" send 30 messages in a minute
  Then all 30 are delivered
```

### US-04 — Kill switch: freeze and thaw [P0]
**As the** Developer, **I want** to pause every agent of a project, or of all projects, in one action and resume them
later, **so that** I can stop a runaway team and inspect it without losing anything.

```gherkin
Scenario: Freezing a project pauses all its agents
  Given project "shop" has running agents R1 and H1
  When the Developer freezes "shop"
  Then R1 and H1 are frozen and their programs make no progress
  And their output so far can still be watched

Scenario: Freezing all projects pauses every project with agents
  Given projects "shop" and "blog" each have a running agent
  When the Developer freezes all projects
  Then every agent of "shop" and "blog" is frozen

Scenario: Thawing a project resumes its agents
  Given project "shop" is frozen with R1 and H1
  When the Developer thaws "shop"
  Then R1 and H1 are running and their programs make progress again

Scenario: A frozen project accepts no new agent
  Given project "shop" is frozen
  When the Developer starts an agent in "shop"
  Then it is refused as not allowed now, with "project is frozen"

Scenario: A frozen project accepts no spawn
  Given project "shop" is frozen
  When an agent of "shop" spawns a Sub-agent
  Then it is refused as not allowed now, with "project is frozen"

Scenario: A frozen project holds its Spawn Queue
  Given the concurrency cap is 1 and project "shop" is frozen
  And "h2" is queued
  When the live agent of "shop" is stopped
  Then "h2" is still queued
  And when the Developer thaws "shop", "h2" starts running

Scenario: A frozen agent can be stopped
  Given agent H1 is frozen
  When the Developer stops H1
  Then H1 is exited, stopped

Scenario: Freezing a project without agents marks it frozen
  Given project "shop" has no live agent
  When the Developer freezes "shop"
  Then "shop" is shown as frozen
  And when the Developer thaws "shop", it is no longer shown as frozen

Scenario: Freezing an unknown project is refused
  When the Developer freezes "ghost"
  Then it is refused as not found, with "project not found"

Scenario: Thawing all when nothing is frozen changes nothing
  Given no project is frozen
  When the Developer thaws all projects
  Then it succeeds and no project is frozen
```

### US-05 — Limits are configurable [P1]
**As the** Developer, **I want** to choose the limits when the Daemon starts, **so that** I can loosen or tighten them.

```gherkin
Scenario: Defaults apply when nothing is chosen
  When the Daemon starts without guardrail settings
  Then the max spawn depth is 2, the concurrency cap 24 and the message rate limit 20

Scenario: A start option wins over the environment setting
  Given the environment sets the max spawn depth to 1
  When the Daemon starts with the option max spawn depth 3
  Then the max spawn depth is 3

Scenario: A setting of 0 removes that limit
  When the Daemon starts with a concurrency cap of 0
  Then spawns are never queued

Scenario: A setting that is not a whole number of zero or more stops the Daemon
  When the Daemon starts with a concurrency cap of "-1" or "many"
  Then it does not start, exits unsuccessfully and names the concurrency cap setting
```

### US-06 — Terminal UI shows and drives the guardrails [P1]
**As the** Developer, **I want** the Terminal UI to show queued and frozen agents, the project's messages and the
warning, and to freeze and thaw from the keyboard, **so that** I can watch and brake my agents in one place.

```gherkin
Scenario: A queued agent shows its queue position
  Given Sub-agent "h2" is queued at position 1 in the selected project
  When the Terminal UI refreshes
  Then the agent row of "h2" shows "QUEUE" and "#1"

Scenario: A frozen agent and its project are marked
  Given project "shop" is frozen with agent R1
  When the Terminal UI refreshes
  Then the agent row of R1 shows "FROZEN"
  And the Project Rail row of "shop" carries the frozen mark

Scenario: The freeze key toggles the selected project
  Given project "shop" with a running agent is selected
  When the Developer presses "f"
  Then "shop" is frozen
  And pressing "f" again thaws it

Scenario: The kill switch key freezes all projects
  Given projects "shop" and "blog" have running agents
  When the Developer presses "F"
  Then every agent of both projects is frozen

Scenario: The messages view shows the project's messages and result reports
  Given R1 sent "use JWT" to H1 and H1 reported "login done" in project "shop"
  When the Developer selects "shop" and presses "v"
  Then the right-hand pane lists "use JWT" from R1 to H1 and the result report "login done" from H1 to R1, oldest first
  And reading this view does not mark them read

Scenario: The rate-limit warning stays visible until cleared
  Given project "shop" shows a rate-limit warning
  When the Terminal UI refreshes
  Then the status bar shows the warning naming "shop" and the Project Rail row of "shop" carries the warning mark
  And after the Developer presses "c" with "shop" selected, the warning is gone
```

### US-07 — Command line [P1]
**As the** Developer, **I want** command-line commands for the guardrails, **so that** I can try them without the
Terminal UI.

```gherkin
Scenario: Freeze and thaw one project from the command line
  Given project "shop" has a running agent
  When the Developer runs the freeze command for "shop"
  Then "shop" is frozen and the command reports how many agents were frozen
  And the thaw command for "shop" makes it running again

Scenario: Freeze and thaw all projects from the command line
  Given projects "shop" and "blog" have running agents
  When the Developer runs the freeze command for all projects
  Then every agent of both is frozen
  And the thaw command for all projects resumes them

Scenario: The freeze command needs exactly one target
  When the Developer runs the freeze command with neither a project nor "all", or with both
  Then it shows how to use it and exits unsuccessfully

Scenario: Listing a project's messages shows the warning
  Given project "shop" has messages and a rate-limit warning
  When the Developer lists the messages of "shop"
  Then each message is shown with time, sender, recipient, kind and text, oldest first
  And a warning line names the number of refused messages

Scenario: Clearing the warning from the command line
  Given project "shop" shows a rate-limit warning
  When the Developer clears the warning of "shop"
  Then "shop" shows no warning

Scenario: The agent list shows queued and frozen agents
  Given "h2" is queued at position 1 and R1 is frozen
  When the Developer lists agents
  Then "h2" shows as queued with position 1 and R1 as frozen
```

### US-08 — Tidy endings [P2]
**As the** Developer, **I want** an agent's launch files removed when it ends, **so that** the Cajex Home does not fill up.

```gherkin
Scenario: Launch files are removed when an agent ends
  Given a Claude Code agent whose launch files exist in the Cajex Home
  When it ends
  Then its launch files no longer exist

Scenario: Launch files of agents interrupted by a restart are removed
  Given a Claude Code agent was running when the Daemon was killed
  When the Daemon starts again
  Then that agent's launch files no longer exist
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - Spawn order of checks: max spawn depth → spawn details (name, role, task) → project open → project not frozen →
    Worktree created → start now or queue.
  - Live agents of a project = agents that are starting, running or frozen. Queued agents are not live.
  - The Spawn Queue is per project, first in first out. Each time a live agent of a project ends, or the project is
    thawed, queued Sub-agents of that project start in order while the project has room and is not frozen.
  - A queued Sub-agent's Agent Token and launch files are made when it actually starts.
  - Agent Status flow: `queued → running → (frozen ⇄ running) → exited`; `queued → exited` (stopped, or could not start).
  - Message rate: sliding 60-second window per project over delivered messages; a refusal increments the project's
    refused count and records its time; clearing resets both.
  - Freeze pauses the agent's whole process group (everything it started); thaw resumes it.
- **Edge Cases:**
  - A queued Sub-agent whose program cannot start ends as exited with the reason "could not start"; the next one is tried.
  - An agent that is starting while its project is frozen is frozen as soon as it is running.
  - The Daemon stopping: queued agents end as stopped; frozen agents are resumed so they can end.
  - After a Daemon restart, agents recorded as queued or frozen are recorded as interrupted by restart.
  - Closing a project keeps its agents running and its queue working (documented, unchanged).

---

## 5. UI/UX Design & Interaction

Follows `.sdd/2026-12-09-tui/DESIGN.md`; additions are recorded in its section 6.

- Agent badges: `QUEUE` (amber) with `#<position>` on the right; `FROZEN` (cyan).
- Project Rail: frozen mark `‖` (cyan) and warning mark `!` (rose) before the live count.
- Status bar: a persistent rose warning `! rate limit hit in <project> (<n> refused) · c clear` while any project is
  flagged; with several flagged projects it reads `! rate limit hit in <first project> and <k> more`.
- Right pane: `v` switches between Preview and Messages; Messages shows `HH:MM:SS sender → recipient` (`report` tag for
  result reports) then the text, newest at the bottom; empty: `No messages`.
- Keys: `f` freeze / thaw selected project, `F` freeze all projects, `v` messages view, `c` clear warning of the
  selected project. Palette actions: Freeze project, Thaw project, Freeze all projects, Thaw all projects, Show
  messages, Clear rate-limit warning.

---

## 6. Non-Functional Requirements

- **Performance:** freeze of a project takes effect within one second; a queued Sub-agent starts within one second of
  a place freeing up.
- **Security:** the user-facing message listing is reachable only through the owner-only Daemon socket; nothing lets an
  agent read another project's messages.
- **Compatibility:** every key must be sendable by ordinary terminals (macOS Terminal, iTerm2, Linux terminals).

---

## 7. Dependencies & Risks

- **External Dependencies:** orchestrator-mcp (spawn, messages), agent-runtime (agents, stop), project-context, the
  Terminal UI.
- **Known Risks:** a program that handles pause/resume signals oddly; Claude Code's own timers may notice the pause.
  Mitigated by a real end-to-end run with Claude Code before the pull request.

---

## 8. Appendix

- `docs/spec.html` section 06; `.sdd/UL-MAP.md` section 4 (guardrail values); `BRIEF.md` Assumptions.
