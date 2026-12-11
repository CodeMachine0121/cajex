# Product Requirements Document (PRD) — Daemon Runs in the Background

**Status:** Approved (autonomous run: approved by main-agent, decisions in `BRIEF.md` → Assumptions)
**Version:** v1.0
**Owner:** CodeMachine0121
**Source brief:** `.sdd/2026-12-11-daemon-background/BRIEF.md`

---

## 1. Background & Goal

- **Problem Statement:** the Daemon runs in the foreground of a terminal (`cajex daemon`). The Developer must keep that
  terminal open, closing it stops every agent, and `cajex tui` fails when the Developer forgot to start the Daemon.
- **Expected Outcome:**
  - `cajex tui` just works: it starts the Daemon when none runs, and leaving the TUI leaves the Daemon running.
  - `cajex daemon start` starts the Daemon detached from the terminal and returns once it answers.
  - `cajex daemon stop` stops it gracefully; only the Developer may.
  - The foreground `cajex daemon [flags]` command is gone.
- **Out of Scope:** start at login, restart after a crash, a `status` command, other clients starting the Daemon,
  changing settings of a running Daemon.

## 2. User Personas

- **The Developer:** starts and stops the Daemon, opens the TUI.
- **An agent:** a program the Daemon runs; may not stop the Daemon.

## 3. User Stories & Acceptance Criteria

Unless a scenario says otherwise, "a home" is a Cajex Home folder chosen with `--home` (or `CAJEX_HOME`), and every
command runs with that home. Exact message texts are settled in `ARCH.md` §5.

### US-01 — Start the Daemon in the background [P0]
**As a** Developer, **I want** `cajex daemon start` to start the Daemon and give my terminal back, **so that** I do not
need a terminal kept open for it.

```gherkin
Scenario: Start returns once the Daemon answers
  Given no Daemon runs for the home
  When the Developer runs "cajex daemon start" for the home
  Then the command ends with exit code 0
  And it prints that the Daemon started, with its process id, the home and the log file
  And the Daemon answers a Health Check on the home's socket

Scenario: The Daemon keeps running after the starting command and its terminal are gone
  Given the Developer ran "cajex daemon start" for the home
  When the process group and session that ran the command are gone (the terminal closed, hung up)
  Then the Daemon still answers a Health Check

Scenario: The Daemon is detached from the terminal
  When the Developer runs "cajex daemon start" for the home
  Then the Daemon process leads its own session
  And its standard input is not the terminal
  And what it logs is written to "daemon.log" in the home, readable and writable by the owner only

Scenario: Start accepts every setting the old daemon command accepted
  When the Developer runs "cajex daemon start" with "--database", "--background-jobs", "--worktree-gc-interval",
       "--spawn-program", "--spawn-args", "--spawn-models", "--claude-folder-trust", "--max-spawn-depth",
       "--project-concurrency", "--message-rate" and "--worktree-home"
  Then the Daemon runs with those settings (for example a spawned agent may choose a model named in "--spawn-models")

Scenario: Settings come from the environment as before
  Given "CAJEX_HOME" names the home and "CAJEX_PROJECT_CONCURRENCY" is "1"
  When the Developer runs "cajex daemon start" with no flags
  Then the Daemon runs for that home with a project concurrency of 1

Scenario: A bad setting is refused before anything starts
  When the Developer runs "cajex daemon start" with "--project-concurrency=-1"
  Then the command ends with exit code 2 and names the bad setting
  And no Daemon runs for the home

Scenario: A Daemon already running is not started twice
  Given a Daemon runs for the home
  When the Developer runs "cajex daemon start" for the home
  Then the command ends with exit code 0 and says a Daemon is already running for the home
  And the running Daemon is the same process as before and keeps serving

Scenario: A Daemon that cannot come up is reported
  Given the record store given with "--database" cannot be opened
  When the Developer runs "cajex daemon start" for the home
  Then the command ends with exit code 1
  And it shows the Daemon's own error and names the log file
  And no Daemon runs for the home

Scenario: A Daemon still stopping keeps its home
  Given a Daemon for the home has stopped accepting connections but has not ended yet
  When the Developer runs "cajex daemon start" for the home
  Then the command ends with exit code 1 and says a Daemon is already running for the home

Scenario: A leftover socket from a crashed Daemon does not block a start
  Given a Daemon for the home was killed and left its socket file
  When the Developer runs "cajex daemon start" for the home
  Then the command ends with exit code 0 and the new Daemon answers a Health Check

Scenario: The log is kept from growing without bound
  Given "daemon.log" in the home is 10 MiB or larger
  When the Developer runs "cajex daemon start" for the home
  Then the old log is kept as "daemon.log.1" and the Daemon writes to a new "daemon.log"
```

### US-02 — Stop the Daemon [P0]
**As a** Developer, **I want** `cajex daemon stop`, **so that** I can stop the background Daemon gracefully.

```gherkin
Scenario: Stop ends the Daemon gracefully
  Given a Daemon runs for the home with a running agent and an open Terminal
  When the Developer runs "cajex daemon stop" for the home
  Then the agent and the Terminal are stopped and their ends recorded
  And the Daemon process has ended when the command returns
  And the command ends with exit code 0 and says the Daemon stopped

Scenario: Stopping when nothing runs says so
  Given no Daemon runs for the home
  When the Developer runs "cajex daemon stop" for the home
  Then the command ends with exit code 0 and says no Daemon is running for the home

Scenario: An agent may not stop the Daemon
  Given an agent runs under the Daemon
  When the agent runs "cajex daemon stop" (or calls the stop request) for the home
  Then it is refused with "this action is for the Developer only"
  And the Daemon keeps serving

Scenario: The Daemon can be started again after a stop
  Given the Developer stopped the Daemon for the home
  When the Developer runs "cajex daemon start" for the home
  Then a new Daemon answers and the records kept in a file record store are still there
```

### US-03 — The TUI starts the Daemon [P0]
**As a** Developer, **I want** `cajex tui` to start the Daemon when it is not running, **so that** opening Cajex is
one command.

```gherkin
Scenario: The TUI starts a missing Daemon
  Given no Daemon runs for the home
  When the Developer runs "cajex tui" for the home
  Then a Daemon for the home starts in the background and answers a Health Check
  And the UI opens

Scenario: The Daemon keeps running after the TUI ends
  Given the Developer opened "cajex tui" and it started the Daemon
  When the Developer leaves the TUI
  Then the Daemon still answers a Health Check

Scenario: The TUI uses a running Daemon
  Given a Daemon runs for the home
  When the Developer runs "cajex tui" for the home
  Then no second Daemon is started

Scenario: The TUI reports a Daemon that cannot come up
  Given the Daemon for the home cannot come up (its record store from "CAJEX_DATABASE" cannot be opened)
  When the Developer runs "cajex tui" for the home
  Then the command ends with exit code 1 without opening the UI
  And it shows the Daemon's own error and names the log file
```

### US-04 — Only `start` and `stop` remain [P0]
```gherkin
Scenario: The old foreground form is gone
  When the Developer runs "cajex daemon" with no action, or "cajex daemon --home <home>"
  Then the command ends with exit code 2 and its usage names "start" and "stop"
  And no Daemon runs for the home

Scenario: The command list names the new actions
  When the Developer runs "cajex" with no command
  Then the "daemon" line describes starting and stopping the Daemon
```

### US-05 — Programs the Daemon runs are never the Developer [P0, kept]
```gherkin
Scenario: An agent of a background Daemon is not the Developer
  Given the Developer started the Daemon with "cajex daemon start"
  When an agent the Daemon runs calls a Developer action
  Then it is refused with "this action is for the Developer only"
```

## 4. Non-functional

- `start` returns within 15 s at most; `stop` within 30 s at most.
- Everything still works on macOS and Linux.
- Every existing acceptance scenario keeps passing with the Daemon started by `cajex daemon start` and stopped by
  `cajex daemon stop`. Scenarios that only made sense for the foreground form (the Supervisor passing Ctrl-C on, the
  Daemon ending with the command that started it) are replaced by US-01 and US-05.
