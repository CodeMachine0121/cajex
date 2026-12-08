# Product Requirements Document (PRD) — Skeleton

**Status:** Finalized (autonomous run; see Assumptions in `BRIEF.md`)
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (every later Cajex feature builds on this)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** Cajex has no program yet. Every later feature (projects, worktrees, agents, tokens, the
  terminal UI) needs the same body: one installable program, a Daemon that runs on the developer's machine, a private
  way for clients to reach it, a place to keep records, and a repeatable way to prove behavior end to end.
- **Expected Outcome:**
  - The developer can start the Daemon, ask it whether it is alive, and stop it cleanly.
  - Later features can each add their own capability without editing each other's parts.
  - Every later feature's acceptance scenarios run against a real, throwaway Daemon with one line of set-up.
- **Out of Scope:** projects, agents, worktrees, tokens, messages, merges; a working terminal UI, attach or agent
  bridge; starting the Daemon automatically on login; any access from another machine or another user; a stop command.

---

## 2. User Personas

- **Primary Role(s):** The Developer (owner of the machine, single user). The Cajex team writing later features.
- **Usage Context:** A terminal on the developer's own macOS (Linux best-effort) machine.

---

## 3. User Stories & Acceptance Criteria

### US-01 — One program, several commands [P0]
**As a** Developer, **I want** one Cajex program whose commands name every future entry point, **so that** I learn a
single tool and nothing pretends to work before it does.

```gherkin
Scenario: The terminal UI command is not available yet
  When the Developer runs the terminal UI command
  Then the Developer is told "tui: not implemented yet"
  And the program ends unsuccessfully

Scenario: The attach command is not available yet
  When the Developer runs the attach command
  Then the Developer is told "attach: not implemented yet"
  And the program ends unsuccessfully

Scenario: The agent bridge command is not available yet
  When the Developer runs the agent bridge command
  Then the Developer is told "mcp: not implemented yet"
  And the program ends unsuccessfully

Scenario: An unknown command shows the command list
  When the Developer runs the command "frobnicate"
  Then the Developer is shown the command list naming daemon, tui, attach and mcp
  And the program ends unsuccessfully

Scenario: No command shows the command list
  When the Developer runs the program with no command
  Then the Developer is shown the command list naming daemon, tui, attach and mcp
  And the program ends unsuccessfully
```

### US-02 — Start the Daemon in a chosen home folder [P0]
**As a** Developer, **I want** the Daemon to keep everything in one Cajex home folder that I can choose, **so that**
my records stay in one known place and tests can use a throwaway one.

```gherkin
Scenario: The default home folder is the hidden Cajex folder in the user's home
  Given no home folder is chosen at start-up or in the environment
  When the Developer starts the Daemon
  Then the Daemon's private address is inside the hidden Cajex folder in the user's home

Scenario: The environment chooses the home folder
  Given the environment chooses home folder A
  When the Developer starts the Daemon
  Then the Daemon's private address is inside folder A

Scenario: A start-up choice wins over the environment
  Given the environment chooses home folder A
  When the Developer starts the Daemon choosing home folder B
  Then the Daemon's private address is inside folder B
  And nothing is created in folder A

Scenario: A missing home folder is created for the owner only
  Given home folder A does not exist
  When the Developer starts the Daemon with home folder A
  Then folder A exists
  And only its owner may read, write or enter it
```

### US-03 — Ask the Daemon whether it is alive [P0]
**As a** Developer (or a client acting for them), **I want** to ask the Daemon whether it is alive, **so that** a
client knows it can rely on it and which version it is talking to.

```gherkin
Scenario: A running Daemon answers that it is serving
  Given the Daemon is running
  When the owner's client asks whether the Daemon is alive
  Then the answer is "serving"
  And the answer carries the same version the program reports for itself

Scenario: No Daemon, no answer
  Given no Daemon is running for home folder A
  When a client asks the Daemon of home folder A whether it is alive
  Then the client is told it cannot reach the Daemon
```

### US-04 — Only the owner, only on this machine [P0]
**As a** Developer, **I want** the Daemon reachable only by me and only from this machine, **so that** no other user
or remote machine can drive my agents.

```gherkin
Scenario: The private address is owner-only
  Given the Daemon is running
  When the Developer inspects the Daemon's private address
  Then only its owner may use it

Scenario: The Daemon opens no network address
  Given the Daemon is running
  When the Developer lists the addresses the Daemon listens on
  Then the only one is its private address inside the home folder
```

### US-05 — One Daemon per home folder [P0]
**As a** Developer, **I want** at most one Daemon per home folder, **so that** two Daemons never fight over the same
records.

```gherkin
Scenario: A second Daemon on the same home folder is refused
  Given a Daemon is running with home folder A
  When the Developer starts a second Daemon with home folder A
  Then the second Daemon says "a cajex daemon is already running"
  And the second Daemon ends unsuccessfully
  And the first Daemon still answers that it is serving

Scenario: A leftover address from a crashed Daemon does not block a start
  Given a Daemon with home folder A was killed without a chance to clean up
  When the Developer starts a Daemon with home folder A
  Then the new Daemon answers that it is serving

Scenario: Daemons on different home folders run side by side
  Given a Daemon is running with home folder A
  When the Developer starts a Daemon with home folder B
  Then both Daemons answer that they are serving

Scenario: A Daemon that is still stopping keeps its home folder
  Given a Daemon with home folder A was asked to stop while a client's question is still unfinished
  When the Developer starts a second Daemon with home folder A before the first has ended
  Then the second Daemon says "a cajex daemon is already running"
  And the second Daemon ends unsuccessfully
  And once the first Daemon has ended, a new Daemon with home folder A answers that it is serving
```

### US-06 — Stop the Daemon cleanly [P0]
**As a** Developer, **I want** the Daemon to stop cleanly when asked, **so that** nothing is left half-written and the
next start just works.

```gherkin
Scenario: Asked to stop, the Daemon exits successfully and removes its address
  Given the Daemon is running with home folder A
  When the Developer asks the Daemon to stop
  Then the Daemon ends successfully
  And its private address no longer exists in folder A

Scenario: Records survive a clean restart
  Given a Daemon ran with home folder A and was stopped cleanly
  When the Developer starts a Daemon with home folder A again
  Then the new Daemon answers that it is serving
  And the record store in folder A is the same one as before
```

### US-07 — Records are ready on start-up [P0]
**As a** later Cajex feature, **I want** the record store opened and prepared when the Daemon starts, **so that** I can
add my own kinds of records with no manual set-up step.

```gherkin
Scenario: A fresh home folder gets a record store
  Given home folder A is empty
  When the Developer starts the Daemon with home folder A
  Then a record store exists inside folder A

Scenario: A throwaway Daemon keeps records only in memory
  Given the Daemon is started with records kept in memory
  When the Daemon is running
  Then it answers that it is serving
  And no record store is created inside its home folder
```

### US-08 — A throwaway Daemon for every test [P0]
**As a** Cajex team member writing acceptance scenarios, **I want** a test kit that starts a real throwaway Daemon,
**so that** each scenario runs end to end in isolation.

```gherkin
Scenario: Two throwaway Daemons in parallel tests reach only themselves
  Given two tests each started their own throwaway Daemon at the same time
  When each test asks its Daemon whether it is alive
  Then each test gets "serving" from its own Daemon
  And the two Daemons have different home folders

Scenario: A throwaway repository is ready to use
  Given a test asked the test kit for a throwaway repository
  When the test looks at the repository
  Then it is a repository with one commit on its main line
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - Home folder choice: start-up choice > environment > hidden Cajex folder in the user's home.
  - The home folder is owner-only; the private address is owner-only; there is no network address.
  - One Daemon per home folder. A running Daemon blocks a second; a leftover address with nobody behind it does not.
  - Stop request → finish in-flight questions, close the record store, remove the private address, end successfully.
  - Unavailable commands and unknown commands always end unsuccessfully.
- **Edge Cases:**
  - Crash without cleanup → leftover address is reclaimed on next start.
  - Home folder cannot be created (e.g. no permission) → the Daemon says why and ends unsuccessfully.
  - Record store cannot be opened → the Daemon says why and ends unsuccessfully, leaving no address behind.

---

## 5. UI/UX Design & Interaction

- Command-line only. Messages are one line on the error output, prefixed by the command name.
- The Daemon prints one line when it is ready, naming its private address.

---

## 6. Non-Functional Requirements

- **Performance:** The Daemon is ready to answer within 2 seconds of start; a health answer comes back in under 50 ms.
- **Security:** owner-only home folder and private address; no network listener.
- **Compatibility:** macOS first; Linux best-effort.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** none at run time beyond the operating system; the test kit needs the version-control tool installed.
- **Known Risks:** long home-folder paths can exceed the operating system's limit for private addresses; the test kit
  must keep throwaway home folders short.

---

## 8. Appendix

- `docs/mvp-plan.md` (F0), `docs/tech-stack.md`, `BRIEF.md` in this folder (Assumptions).
