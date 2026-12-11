# Product Requirements Document (PRD) — Agent Runtime

**Status:** Finalized (autonomous run; see Assumptions in `BRIEF.md`)

> **Superseded in part (2026-12-10):** later changes: after an agent ends only the 20 most recently ended agents keep their output (an older one replays empty) — PR #23; agent actions are Developer-only — PR #21, except an agent's own Agent Subtree (stop, watch, type into, resize its Sub-agents) — PR #25; agents started by Cajex run without Claude Code prompt suggestions — PR #13. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (orchestrator, attach and terminal UI features build on this)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** The Daemon can answer health questions but cannot run anything. Every later capability —
  spawning sub-agents, attaching to an agent, the terminal UI — needs the Daemon to own agent processes: start them in
  their own terminal, keep them alive without a viewer, remember their recent output, and stop them cleanly.
- **Expected Outcome:**
  - The Developer starts a program as an agent of a project and sees it listed with its status.
  - Anyone watching an agent sees its recent output, then live output; several watchers at once; nobody watching is fine.
  - Stopping an agent ends it and everything it started.
  - The agent list survives Daemon restarts and never shows a stale "running".
  - All of this can be tried by hand from the command line.
- **Out of Scope:** checking the project is registered; worktrees; agent tokens; sub-agents; messages; guardrails and
  freezing; idle / queued / frozen detection; interactive attach; keeping output across restarts; restarting an agent.

---

## 2. User Personas

- **Primary Role(s):** The Developer (single user, owner of the machine). Later Cajex features (orchestrator, attach,
  terminal UI) as clients of the Daemon.
- **Usage Context:** A terminal on the Developer's own macOS (Linux best-effort) machine, with the Daemon running.

---

## 3. User Stories & Acceptance Criteria

### US-01 — Start an agent [P0]
**As a** Developer, **I want** the Daemon to start a program as an agent of a project, **so that** it runs under the
Daemon's care in its own terminal.

```gherkin
Scenario: An agent starts with the given details
  Given an existing folder
  When the Developer starts "echo hello" for project "p1" named "greeter" in that folder
  Then the Developer receives a new agent identity
  And the agent belongs to project "p1", is named "greeter", works in that folder and runs "echo" with argument "hello"
  And the agent is running or has exited

Scenario: Without a name the agent is named after its program
  Given an existing folder
  When the Developer starts "sleep 30" for project "p1" without a name
  Then the agent is named "sleep"

Scenario: Without a program the agent runs the Claude Code agent
  Given an existing folder
  When the Developer asks to start an agent for project "p1" without naming a program
  Then the agent's program is "claude"

Scenario: Without a terminal size the agent gets 80 by 24
  Given an existing folder
  When the Developer starts a program that prints its terminal size, without a size
  Then the agent's output shows 24 rows and 80 columns

Scenario: The chosen terminal size is used
  Given an existing folder
  When the Developer starts a program that prints its terminal size, with 120 columns and 40 rows
  Then the agent's output shows 40 rows and 120 columns

Scenario: Extra settings reach the agent
  Given an existing folder
  When the Developer starts a program that prints the setting "GREETING", with extra setting "GREETING=hi"
  Then the agent's output contains "hi"

Scenario: A project is required
  When the Developer starts an agent without a project
  Then the start is refused with "project is required"
  And no agent is listed

Scenario: The working folder must exist
  When the Developer starts an agent for project "p1" in a folder that does not exist
  Then the start is refused with "working directory does not exist"
  And no agent is listed

Scenario: A program that cannot be found is refused
  Given an existing folder
  When the Developer starts the program "no-such-program-xyz" for project "p1"
  Then the start is refused with "cannot start"
  And no agent is listed

Scenario: A zero terminal size is refused
  Given an existing folder
  When the Developer starts an agent for project "p1" with 0 columns and 24 rows
  Then the start is refused with "invalid terminal size"
  And no agent is listed
```

### US-02 — Know how an agent ended [P0]
**As a** Developer, **I want** to see when and how an agent ended, **so that** I know whether it succeeded.

```gherkin
Scenario: A program that finishes successfully
  Given an agent running "sh -c 'exit 0'"
  When the program finishes
  Then the agent is exited with exit code 0

Scenario: A program that finishes with a failure code
  Given an agent running "sh -c 'exit 3'"
  When the program finishes
  Then the agent is exited with exit code 3
```

### US-03 — Stop an agent and everything it started [P0]
**As a** Developer, **I want** to stop an agent, **so that** it and every process it started are gone.

```gherkin
Scenario: Stopping a running agent
  Given an agent running "sleep 30"
  When the Developer stops the agent
  Then the agent is exited with exit code 143

Scenario: Stopping also ends the agent's helper processes
  Given an agent that started a background helper process and keeps running
  When the Developer stops the agent
  Then the agent is exited
  And the helper process no longer exists

Scenario: An agent that ignores the polite request is forced to end
  Given an agent that ignores the polite request to end
  When the Developer stops the agent
  Then within 10 seconds the agent is exited with exit code 137

Scenario: Stopping an exited agent changes nothing
  Given an agent that exited with exit code 3
  When the Developer stops the agent
  Then the stop succeeds
  And the agent is still exited with exit code 3

Scenario: Stopping an unknown agent
  When the Developer stops agent "no-such-agent"
  Then the stop is refused with "agent not found"
```

### US-04 — Watch an agent [P0]
**As a** Developer (or a later client), **I want** to watch an agent's output from any moment, **so that** I see what
already happened and what happens next.

```gherkin
Scenario: A watcher first sees the recent output, then new output
  Given an agent that printed "ready" and keeps running
  When a watcher starts watching the agent
  Then the watcher first receives "ready"
  And when the agent then prints "next", the watcher receives "next"

Scenario: Two watchers see the same output
  Given two watchers watching the same running agent
  When the agent prints "ping"
  Then both watchers receive "ping"

Scenario: Watching an exited agent replays its output and ends
  Given an agent that printed "bye" and exited
  When a watcher starts watching the agent
  Then the watcher receives "bye"
  And the watch ends

Scenario: A watch ends when the agent exits
  Given a watcher watching a running agent
  When the agent exits
  Then the watch ends

Scenario: The agent keeps running after its last watcher leaves
  Given the only watcher of a running agent
  When the watcher stops watching
  Then the agent is still running

Scenario: Only the most recent output is kept
  Given an agent that printed 3 MiB of output ending with "the-end"
  When a watcher starts watching the agent
  Then the watcher receives at most 2 MiB of replayed output
  And the replay ends with "the-end"
  And the first output the agent printed is not in the replay

Scenario: Watching an unknown agent
  When a watcher starts watching agent "no-such-agent"
  Then the watch is refused with "agent not found"
```

### US-05 — Type into and resize an agent [P0]
**As a** Developer (or a later client), **I want** to send keystrokes and terminal size changes to an agent, **so that**
I can drive it like a terminal.

```gherkin
Scenario: Keystrokes reach the agent
  Given an agent running "cat"
  When the Developer sends "hello" followed by a new line
  Then the agent's output shows "hello"

Scenario: Resizing a running agent
  Given a running agent
  When the Developer resizes it to 100 columns and 30 rows
  Then the program in the agent sees 30 rows and 100 columns

Scenario: Keystrokes to an exited agent are refused
  Given an agent that has exited
  When the Developer sends keystrokes to it
  Then the input is refused with "agent is not running"

Scenario: Resizing an exited agent is refused
  Given an agent that has exited
  When the Developer resizes it to 100 columns and 30 rows
  Then the resize is refused with "agent is not running"

Scenario: A zero terminal size is refused on resize
  Given a running agent
  When the Developer resizes it to 100 columns and 0 rows
  Then the resize is refused with "invalid terminal size"

Scenario: Keystrokes to an unknown agent
  When the Developer sends keystrokes to agent "no-such-agent"
  Then the input is refused with "agent not found"

Scenario: Resizing an unknown agent
  When the Developer resizes agent "no-such-agent"
  Then the resize is refused with "agent not found"
```

### US-06 — List and look at agents [P0]
**As a** Developer, **I want** to list agents, all or one project's, and look at one, **so that** I know what is running.

```gherkin
Scenario: Listing all agents
  Given agent A of project "p1" started before agent B of project "p2"
  When the Developer lists all agents
  Then the list is A then B

Scenario: Listing one project's agents
  Given agent A of project "p1" and agent B of project "p2"
  When the Developer lists the agents of project "p1"
  Then the list contains only A

Scenario: Listing a project with no agents
  Given agent A of project "p1" and a registered project "p9" without agents
  When the Developer lists the agents of project "p9"
  Then the list is empty

Scenario: Listing an unknown project is refused
  Given no project is registered as "ghost"
  When the Developer lists the agents of project "ghost"
  Then the listing is refused with "project not found"

Scenario: Looking at one agent
  Given agent A of project "p1" named "greeter" running "sleep 30" in a folder
  When the Developer looks at agent A
  Then the Developer sees project "p1", name "greeter", the folder, program "sleep", argument "30" and status running

Scenario: Looking at an unknown agent
  When the Developer looks at agent "no-such-agent"
  Then the request is refused with "agent not found"
```

### US-07 — Agent records survive the Daemon [P0]
**As a** Developer, **I want** the agent list to survive Daemon restarts and never lie, **so that** I can trust it.

```gherkin
Scenario: An exited agent is remembered after a restart
  Given a Daemon whose agent exited with exit code 0
  When the Daemon is stopped and started again on the same home folder and record store
  Then the agent is listed as exited with exit code 0

Scenario: A running agent of a crashed Daemon is shown as interrupted
  Given a Daemon with a running agent
  When the Daemon crashes and a new Daemon starts on the same home folder and record store
  Then the agent is listed as exited, interrupted by restart

Scenario: A Daemon that is asked to stop stops its agents first
  Given a Daemon with an agent running "sleep 30"
  When the Daemon is asked to stop
  Then the agent's program is no longer running
  And after the Daemon starts again the agent is listed as exited

Scenario: A Daemon that is stopping refuses new agents
  Given a Daemon with an agent that ignores the polite request to end
  And the Daemon has been asked to stop and is still stopping that agent
  When the Developer starts another agent
  Then the start is refused with "daemon is stopping"
  And no program is left running after the Daemon has exited
```

### US-08 — Try agents by hand from the command line [P1]
**As a** Developer, **I want** command-line commands for agents, **so that** I can use this feature before the terminal UI exists.

```gherkin
Scenario: Starting an agent from the command line
  Given a running Daemon and an existing folder
  When the Developer runs "cajex agent start --project p1 --dir <folder> -- sleep 30"
  Then the command prints the new agent identity
  And the command ends successfully

Scenario: Listing agents from the command line
  Given an agent of project "p1" running "sleep 30" and an agent of project "p2"
  When the Developer runs "cajex agent list --project p1"
  Then the output shows the first agent's identity with status "running"
  And the output does not show the second agent's identity

Scenario: Following an agent's output from the command line
  Given an agent running "sh -c 'echo hello; sleep 1; echo world'"
  When the Developer runs "cajex agent logs <id>"
  Then the output contains "hello" then "world"
  And the command ends successfully once the agent has exited

Scenario: Stopping an agent from the command line
  Given an agent running "sleep 30"
  When the Developer runs "cajex agent stop <id>"
  Then the command ends successfully
  And the agent is exited

Scenario: Agent commands without a Daemon
  Given no Daemon is running on the chosen home folder
  When the Developer runs "cajex agent list"
  Then the Developer is told the Daemon cannot be reached
  And the command ends unsuccessfully

Scenario: Starting without a project or folder is a usage error
  When the Developer runs "cajex agent start -- sleep 30"
  Then the Developer is told the project and folder are required
  And the command ends unsuccessfully
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - Life of an agent: starting → running → exited. Exited is final.
  - Exit code: the program's own code; ended by a signal → 128 + signal number (polite request 143, forced 137).
    Interrupted by a Daemon restart → no exit code, reason "interrupted by restart".
  - Stop: polite request to the agent's whole process group; forced after 5 seconds. Stopping an exited agent is a no-op.
  - An agent counts as **stopped** only when the Developer's (or the Daemon's) stop reached it while its program was
    still running; a program that already ended on its own keeps "ended by itself" even if a stop arrives just after.
  - Once the Daemon is asked to stop, it refuses new agents ("daemon is stopping") and stops every agent it owns,
    including one whose start was in progress.
  - Recent output: at most 2 MiB per agent, newest kept; in memory only.
  - Watchers: replay recent output, then live output, until the agent exits or the watcher leaves. A watcher that cannot
    keep up is disconnected. Watchers never keep an agent alive and their leaving never stops it.
  - Defaults: program `claude`, name = program name, size 80 × 24. Sizes must be 1–1000 on both sides.
  - Environment: the Daemon's environment + terminal type + extra settings (extra settings win).
  - Daemon stop: stop every running agent, then stop. Daemon start: any agent recorded as starting or running becomes
    exited, interrupted by restart.
- **Edge Cases:**
  - Failed start (missing folder, program not found, invalid size, missing project) → refused, nothing recorded.
  - Record store error while an agent ends → logged; the agent still ends.

---

## 5. UI/UX Design & Interaction

- Command line: `cajex agent start --project <project> --dir <path> [--name <name>] [--home <dir>] -- <program> [args]`,
  `cajex agent list [--project <project>]`, `cajex agent stop <id>`, `cajex agent logs <id>`. `<project>` is a project
  id or name; an unknown project is refused with "project not found", never listed empty.
- `start` prints the agent identity alone on one line; `list` prints one agent per line (identity, project, name, status,
  exit code); `logs` writes the raw output as it arrives; errors are one line on the error output prefixed `cajex agent`.

---

## 6. Non-Functional Requirements

- **Performance:** live output reaches a watcher with no perceptible delay (< 100 ms locally).
- **Security:** reachable only through the Daemon's owner-only private address (inherited); agents run as the Developer.
- **Compatibility:** macOS first; Linux best-effort.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** the operating system's terminal and process-group facilities.
- **Known Risks:** a watcher on a slow connection could fall behind; it is disconnected rather than slowing others.
  Programs that start their own process groups escape the stop (accepted for now).

---

## 8. Appendix

- `docs/mvp-plan.md` (F3), `docs/tech-stack.md`, `BRIEF.md` in this folder (Assumptions), `.sdd/2026-12-09-skeleton/ARCH.md` §6.
