# Product Requirements Document (PRD) — Project Context

> **Superseded in part (2026-12-10, Folder Projects — `.sdd/2026-12-10-folder-project/`):** a Project is any folder
> (kept as chosen, no repository needed; no Project Folder holds another); its repositories are found by themselves;
> worktrees are cut at a place on a branch (started, taken over or followed from the remote) and kept under the
> Worktree Home, not in `<repository>/.worktrees/` (nothing is written to `.git/info/exclude` any more); only branches
> Cajex started are deleted. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Status:** Finalized (autonomous run; see Assumptions in `BRIEF.md`)
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (worktrees, agents, orchestration and the terminal UI all hang off a Project)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** The Daemon runs but knows no repositories. Every later capability (agents, worktrees,
  messages, merges) belongs to exactly one Project and must stay inside that Project's context, so Cajex first needs
  to know which repositories are Projects and which Projects are currently open.
- **Expected Outcome:**
  - The Developer can register, list, look up, open, close and remove Projects, from any client of the Daemon and by
    hand from the command line.
  - Each open Project has its own Project Context; closing one never affects another.
  - Registered Projects survive a Daemon restart.
- **Out of Scope:** the contents of a Project Context (agents, worktrees, messages); renaming a Project or moving its
  top folder; freezing; watching or changing the repository; closing automatically when a repository disappears.

---

## 2. User Personas

- **Primary Role(s):** The Developer (single user, owner of the machine). Later Cajex clients (terminal UI, agent
  bridge) use the same capabilities.
- **Usage Context:** A terminal on the Developer's machine, with the Daemon running on the same Cajex Home.

---

## 3. User Stories & Acceptance Criteria

Unless a scenario says otherwise, the Daemon is running and the Developer acts through a client of the Daemon.
`/w/shop` stands for a throwaway repository whose top folder is named `shop`.

### US-01 — Register a repository as a Project [P0]
**As a** Developer, **I want** to register a repository from any folder inside it, **so that** Cajex knows the
repository as a Project.

```gherkin
Scenario: Registering a repository's top folder creates a closed Project named after it
  Given a repository whose top folder is "/w/shop"
  When the Developer registers "/w/shop"
  Then a Project named "shop" with top folder "/w/shop" exists
  And the Project has an identifier
  And the Project is closed

Scenario: Registering a folder inside a repository registers the repository's top folder
  Given a repository whose top folder is "/w/shop" with a folder "src/api" inside it
  When the Developer registers "/w/shop/src/api"
  Then a Project named "shop" with top folder "/w/shop" exists

Scenario: A plain folder cannot be registered
  Given a folder "/w/notes" that is not inside any repository
  When the Developer registers "/w/notes"
  Then the registration is refused with "is not a repository"
  And no Project exists

Scenario: A folder that does not exist cannot be registered
  When the Developer registers a folder that does not exist
  Then the registration is refused with "is not a repository"

Scenario: A folder is required to register
  When the Developer registers without giving a folder
  Then the registration is refused with "folder is required"
```

### US-02 — One Project per repository, one name per Project [P0]
**As a** Developer, **I want** each repository registered only once under a unique name, **so that** a name always
points at exactly one Project.

```gherkin
Scenario: A repository already registered is refused from a folder inside it
  Given "/w/shop" is registered
  When the Developer registers "/w/shop/src"
  Then the registration is refused with "already registered"
  And exactly one Project exists

Scenario: A repository reached through a link is still the same repository
  Given "/w/shop" is registered
  And "/links/shop" is a link leading to "/w/shop"
  When the Developer registers "/links/shop"
  Then the registration is refused with "already registered"

Scenario: The Developer can choose the display name
  Given a repository whose top folder is "/w/shop"
  When the Developer registers "/w/shop" with the name "storefront"
  Then a Project named "storefront" with top folder "/w/shop" exists

Scenario: A default name that is already taken is refused
  Given a Project named "shop" exists
  And another repository whose top folder is "/x/shop"
  When the Developer registers "/x/shop" without a name
  Then the registration is refused with "name already taken"

Scenario: A different name resolves a name clash
  Given a Project named "shop" exists
  And another repository whose top folder is "/x/shop"
  When the Developer registers "/x/shop" with the name "shop-x"
  Then a Project named "shop-x" with top folder "/x/shop" exists

Scenario: A blank name is refused
  Given a repository whose top folder is "/w/shop"
  When the Developer registers "/w/shop" with the name "   "
  Then the registration is refused with "name must not be blank"
```

### US-03 — Find Projects [P0]
**As a** Developer, **I want** to list Projects and look one up, **so that** I can see what Cajex knows and what is open.

```gherkin
Scenario: Listing shows every Project with its open state, ordered by name
  Given Projects "shop" (open) and "blog" (closed)
  When the Developer lists Projects
  Then the list is "blog" then "shop"
  And each entry shows its name, top folder and whether it is open
  And "shop" is shown open and "blog" closed

Scenario: Listing with no Projects is empty
  Given no Projects
  When the Developer lists Projects
  Then the list is empty

Scenario: A Project can be looked up by its identifier
  Given a Project "shop"
  When the Developer looks up the Project by its identifier
  Then the Project "shop" with top folder "/w/shop" is shown

Scenario: Looking up an unknown identifier is refused
  When the Developer looks up the identifier "no-such-project"
  Then the lookup is refused with "project not found"

Scenario: A Project can be referred to by its name
  Given a closed Project "shop"
  When the Developer opens "shop" by name
  Then the Project "shop" is open
```

### US-04 — Open and close a Project [P0]
**As a** Developer, **I want** to open and close Projects, **so that** each Project I work on has its own isolated
Project Context.

```gherkin
Scenario: Opening a closed Project gives it a Project Context
  Given a closed Project "shop"
  When the Developer opens "shop"
  Then "shop" is open
  And "shop" shows the moment it was opened

Scenario: Opening an open Project again changes nothing
  Given "shop" was opened
  When the Developer opens "shop" again
  Then the request succeeds
  And "shop" is still open with the same moment it was opened

Scenario: Closing an open Project drops its Project Context
  Given an open Project "shop"
  When the Developer closes "shop"
  Then "shop" is closed

Scenario: Closing a closed Project changes nothing
  Given a closed Project "shop"
  When the Developer closes "shop"
  Then the request succeeds
  And "shop" is still closed

Scenario: Opening an unknown Project is refused
  When the Developer opens "ghost"
  Then the request is refused with "project not found"

Scenario: A Project whose repository is gone cannot be opened
  Given a Project "shop" whose top folder was deleted after registration
  When the Developer opens "shop"
  Then the request is refused with "repository is missing"
  And "shop" is still closed

Scenario: Closing one Project leaves other Projects open
  Given open Projects "shop" and "blog"
  When the Developer closes "shop"
  Then "blog" is still open
```

### US-05 — Remove a Project [P0]
**As a** Developer, **I want** to remove Projects I no longer use, **so that** Cajex forgets them without touching
my repository.

```gherkin
Scenario: Removing a closed Project forgets it and leaves the repository alone
  Given a closed Project "shop"
  When the Developer removes "shop"
  Then "shop" is no longer listed
  And the folder "/w/shop" and its history are unchanged

Scenario: An open Project cannot be removed
  Given an open Project "shop"
  When the Developer removes "shop"
  Then the request is refused with "close the project first"
  And "shop" is still listed and open

Scenario: Removing an unknown Project is refused
  When the Developer removes "ghost"
  Then the request is refused with "project not found"

Scenario: A removed repository can be registered again
  Given "shop" was registered and then removed
  When the Developer registers "/w/shop"
  Then a Project named "shop" exists
  And its identifier differs from the removed one
```

### US-06 — Projects survive a restart [P0]
**As a** Developer, **I want** my Projects remembered across Daemon restarts, **so that** I register each repository once.

```gherkin
Scenario: After a restart every Project is still registered and closed
  Given a Daemon that keeps its records in its home folder
  And a Project "shop" that is open
  When the Daemon is stopped and started again on the same home folder
  Then "shop" is listed with the same identifier and top folder
  And "shop" is closed
```

### US-07 — Manage Projects from the command line [P0]
**As a** Developer, **I want** project commands in the Cajex program, **so that** I can try Projects by hand before the
terminal UI exists.

```gherkin
Scenario: The command line adds a Project
  Given a repository whose top folder is "/w/shop"
  When the Developer runs "cajex project add /w/shop"
  Then the output shows the Project "shop", its identifier and its top folder
  And the program ends successfully

Scenario: The command line adds a Project with a chosen name
  Given a repository whose top folder is "/w/shop"
  When the Developer runs "cajex project add /w/shop --name storefront"
  Then the output shows the Project "storefront"

Scenario: The command line takes a relative folder from where the Developer stands
  Given the Developer stands in "/w/shop/src"
  When the Developer runs "cajex project add ."
  Then a Project named "shop" with top folder "/w/shop" exists

Scenario: The command line lists Projects with their open state
  Given an open Project "shop"
  When the Developer runs "cajex project list"
  Then the output has a line with "shop", its top folder and "open"
  And the program ends successfully

Scenario: The command line opens, closes and removes a Project by name or identifier
  Given a Project "shop"
  When the Developer runs "cajex project open shop"
  Then "shop" is open
  When the Developer runs "cajex project close <identifier of shop>"
  Then "shop" is closed
  When the Developer runs "cajex project remove shop"
  Then "shop" is no longer listed
  And every command ends successfully

Scenario: The command line reports a refusal and ends unsuccessfully
  Given an open Project "shop"
  When the Developer runs "cajex project remove shop"
  Then the Developer is told "close the project first"
  And the program ends unsuccessfully

Scenario: The command line says when the Daemon cannot be reached
  Given no Daemon is running on the home folder
  When the Developer runs "cajex project list"
  Then the Developer is told "cannot reach the cajex daemon"
  And the program ends unsuccessfully

Scenario: An unknown project action shows the project command list
  When the Developer runs "cajex project frobnicate"
  Then the Developer is shown the project command list naming add, list, open, close and remove
  And the program ends unsuccessfully

Scenario: No project action shows the project command list
  When the Developer runs "cajex project"
  Then the Developer is shown the project command list naming add, list, open, close and remove
  And the program ends unsuccessfully
```

---

## 4. Business Flow & Logic

- **States:** a Project is either *closed* (registered, no context) or *open* (has a Project Context with the moment
  it was opened). `register → closed`; `open: closed → open` (needs the repository present); `close: open → closed`;
  `remove: closed → gone` (refused while open). Open and close are idempotent.
- **Core Business Rules:**
  - The top folder is the repository's top folder of the folder given, after following links.
  - Top folders are unique; display names are unique (exact match).
  - Default display name = last part of the top folder.
  - Referring to a Project: identifier first, then display name.
  - Open state is not remembered across restarts: every Project starts closed.
  - The list is ordered by display name.
- **Edge Cases:**
  - Repository deleted after registration: listing and lookup still work; opening is refused; removing works.
  - Two clients register the same repository at the same moment: exactly one succeeds, the other gets "already registered".
  - The record store fails: the request fails without leaking internal details; nothing half-registered remains.

---

## 5. UI/UX Design & Interaction

- **Command line:** `cajex project add <folder> [--name <name>]`, `cajex project list`,
  `cajex project open|close|remove <identifier-or-name>`. Success → exit 0 and a short human-readable line (list: one
  line per Project, `open`/`closed`). Refusal → the refusal message on the error output, exit 1. Unknown or missing
  action / bad flag → project command list, exit 2. The home folder follows the Daemon's rule (start-up choice >
  environment > default).
- **Empty state:** `cajex project list` with no Projects prints nothing and exits 0.

---

## 6. Non-Functional Requirements

- **Performance:** each request answers in well under a second for tens of Projects.
- **Security:** only reachable through the Daemon's owner-only private address (F0). Cajex never writes to a
  registered repository in this feature.
- **Compatibility:** macOS first; Linux best-effort.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** the developer's installed `git` program, to find a repository's top folder.
- **Other features:** none (worktree-lifecycle and agent-runtime are built in parallel and do not depend on this yet).
- **Known Risks:** the open state lives only in the running Daemon; a crash loses it, which is the intended
  "closed after restart" behavior.

---

## 8. Appendix

- `BRIEF.md` (same folder) — examples and Assumptions.
- `docs/mvp-plan.md` — F1.
- `.sdd/2026-12-09-skeleton/ARCH.md` §6 — cross-feature conventions.
