# Product Requirements Document (PRD) — Folder Projects

**Status:** In Review (awaiting the owner's approval)
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (Projects, worktrees, Changes, Terminals, agent tools and the terminal UI all hang off a
Project)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** A Project is one repository today: a plain folder cannot be registered, a folder inside a
  repository is widened to the repository's top folder, and work that spans several repositories (a back end and a
  front end built together toward one goal) has to be split across several Projects. Agents of different Projects
  cannot spawn, list or message one another, and the Developer has to switch Projects to follow one piece of work.
  Worktrees are also kept inside the user's repository and always start a new `cajex/` branch, so an agent cannot pick
  up a branch that already exists.
- **Expected Outcome:**
  - Any folder can be a Project; its repositories (none, one or many, at any depth) are found by themselves.
  - One open Project shows, on one screen, every agent, worktree and Terminal across its repositories, each marked with
    its repository.
  - Agents of one Project spawn, list and message one another whichever repository each works in.
  - A worktree is asked for by branch at a place in the Project: a new branch is started, an existing one is taken
    over; worktrees are kept together outside the user's repositories.
  - No branch Cajex did not start is ever deleted by Cajex.
  - Every Project and worktree that exists before this change keeps working.
- **Out of Scope:** merging, rebasing, resolving conflicts or proposing changes for review across repositories (the
  user decides these through their agents; the existing single-worktree merge stays as it is); one agent holding
  protected copies of several repositories at once; moving worktrees made before this change; renaming a Project or
  moving its folder; one branch in use in two places at once.

---

## 2. User Personas

- **Primary Role(s):**
  - **The Developer** (single user, owner of the machine): registers Projects, chooses where worktrees are kept, starts
    Root Agents, cuts and removes worktrees, reviews Changes, opens Terminals.
  - **An agent** (a lead or any Sub-agent) acting for the Developer inside one Project: spawns agents into worktrees,
    lists and messages its teammates.
- **Usage Context:** the Developer's machine, through the terminal UI or the command line; agents through the agent
  tools. Typical layout: a folder such as `~/workspace` holding the repositories `backend` and `frontend`.

---

## 3. User Stories & Acceptance Criteria

Unless a scenario says otherwise, the Daemon is running, the Developer acts through a client of the Daemon, and
`~/workspace` is a folder that is not a repository and holds two repositories, `backend` and `frontend`. "The lead" is
an agent of the Project that spawns another agent. Quoted refusal texts give the meaning the Developer or agent must
see; their exact wording is settled in `ARCH.md`.

### US-01 — Register any folder as a Project [P0]
**As a** Developer, **I want** to register any folder as a Project, **so that** work that is not exactly one repository
has a home in Cajex.

```gherkin
Scenario: A folder with no repository becomes a Project
  Given a folder "~/notes" with no repository in it
  When the Developer registers "~/notes"
  Then a Project named "notes" with folder "~/notes" exists
  And the Project has no repositories

Scenario: A folder holding several repositories becomes one Project
  When the Developer registers "~/workspace"
  Then a Project named "workspace" with folder "~/workspace" exists
  And its repositories are "backend" and "frontend"

Scenario: A folder inside a repository is kept as chosen
  Given a repository whose top folder is "~/work/shop" with a folder "src" inside it
  When the Developer registers "~/work/shop/src"
  Then a Project with folder "~/work/shop/src" exists
  And no Project with folder "~/work/shop" exists

Scenario: A repository's top folder is registered as before
  Given a repository whose top folder is "~/work/shop"
  When the Developer registers "~/work/shop"
  Then a Project named "shop" with folder "~/work/shop" exists
  And its one repository is the Project's folder itself

Scenario: A folder that does not exist cannot be registered
  When the Developer registers "~/missing", which does not exist
  Then the registration is refused with "folder does not exist"
  And no Project exists

Scenario Outline: A Project name that cannot name a folder is refused
  When the Developer registers "~/workspace" with the name "<name>"
  Then the registration is refused with "project name must be usable as a folder name"
  And no Project exists

  Examples:
    | name    |
    | api/web |
    | api\web |
    | .       |
    | ..      |
```

### US-02 — Projects' folders never contain one another [P0]
**As a** Developer, **I want** no Project's folder to lie inside another's, **so that** every file belongs to at most
one Project and agents of one Project never work in another Project's files.

```gherkin
Scenario: A folder inside an existing Project is refused
  Given a Project with folder "~/workspace"
  When the Developer registers "~/workspace/backend"
  Then the registration is refused with "lies inside the Project workspace"
  And only the Project "workspace" exists

Scenario: A folder holding an existing Project is refused
  Given a Project with folder "~/workspace/backend"
  When the Developer registers "~/workspace"
  Then the registration is refused with "holds the Project backend"
  And only the Project "backend" exists

Scenario: The same folder cannot be registered twice
  Given a Project with folder "~/workspace"
  When the Developer registers "~/workspace" again
  Then the registration is refused with "already registered"

Scenario: Folders sharing the start of their name do not contain one another
  Given a Project with folder "~/workspace"
  When the Developer registers "~/workspace-v2"
  Then a Project with folder "~/workspace-v2" exists
```

### US-03 — A Project's repositories are found by themselves [P0]
**As a** Developer, **I want** Cajex to find the repositories in my Project's folder, **so that** I never keep a list of
them by hand.

```gherkin
Scenario: A repository deep inside the folder is found
  Given the Project "workspace" with a repository at "services/api"
  When the Developer looks at the Project
  Then "services/api" is one of its repositories

Scenario: A repository created after registration is found
  Given the Project "workspace" is registered
  And a new repository is then created at "~/workspace/docs-site"
  When the Developer next looks at the Project
  Then "docs-site" is one of its repositories
  And the Project was not registered again

Scenario: Worktrees are never taken for repositories
  Given the Developer chose to keep worktrees in "~/workspace/.trees"
  And a worktree of "backend" is kept there
  When the Developer looks at the Project "workspace"
  Then its repositories are "backend" and "frontend" only

Scenario: Hidden folders and installed-dependency folders are not searched
  Given the Project "workspace" with a repository inside "frontend/node_modules/some-package"
  And a repository inside the hidden folder ".cache/tool"
  When the Developer looks at the Project
  Then neither of them is one of its repositories

Scenario: No search goes inside a repository already found
  Given the repository "backend" holds another repository at "backend/vendor/lib"
  When the Developer looks at the Project "workspace"
  Then "backend" is one of its repositories
  And "backend/vendor/lib" is not

Scenario: The repository holding a Project's folder belongs to the Project
  Given the Project "src" with folder "~/work/shop/src", inside the repository "~/work/shop"
  When the Developer looks at the Project
  Then its one repository is at the Project's folder itself
```

### US-04 — A worktree is cut from the repository at the place asked for [P0]
**As a** lead agent (or the Developer), **I want** to cut a worktree from whichever repository of the Project I name,
**so that** I can give a teammate a protected copy of the back end or of the front end from wherever I work.

```gherkin
Scenario: With no place named, the worktree is of the lead's own repository
  Given the lead works in "backend"
  When the lead spawns an agent into a new worktree, naming no place
  Then the new agent works in a worktree of "backend"

Scenario: The lead names another repository of the Project
  Given the lead works in "backend"
  When the lead spawns an agent into a new worktree, naming "frontend"
  Then the new agent works in a worktree of "frontend"

Scenario: A lead in no repository names a repository
  Given the lead works in "~/workspace", in no repository
  When the lead spawns an agent into a new worktree, naming "backend"
  Then the new agent works in a worktree of "backend"

Scenario: Naming a folder inside a repository starts the agent in that folder
  Given the lead works in "~/workspace"
  When the lead spawns an agent into a new worktree, naming "backend/src"
  Then the new worktree holds the whole of "backend"
  And the new agent starts in the "src" folder of that worktree

Scenario: A lead in no Project Repository must name one
  Given the lead's Working Directory is the Project Folder "~/workspace", in no Project Repository
  When the lead spawns an agent into a new worktree, naming no place
  Then the spawn is refused with "this place is not in a repository; name one"
  And no agent is started and no worktree is cut

Scenario: A Project with no repository has no worktrees
  Given the lead works in the Project "notes", which has no repositories
  When the lead spawns an agent into a new worktree
  Then the spawn is refused with "this Project has no repository"
  And no agent is started

Scenario: An agent in a Project with no repository can still work in its folder
  Given the lead works in the Project "notes", which has no repositories
  When the lead spawns an agent into the Project's folder
  Then the new agent works in "~/notes"

Scenario: A place outside the Project is refused
  When the lead spawns an agent into a new worktree, naming "~/elsewhere"
  Then the spawn is refused with "outside the Project"
  And no agent is started and no worktree is cut

Scenario: A place that leads outside the Project through a link is refused
  Given "~/workspace/ext" is a link to "~/elsewhere/repo"
  When the lead spawns an agent into a new worktree, naming "ext"
  Then the spawn is refused with "outside the Project"

Scenario: The Developer cuts a worktree at a place the same way
  When the Developer creates a worktree of the Project "workspace", naming "frontend" and the branch "feature/login"
  Then a worktree of "frontend" on "feature/login" exists
```

### US-05 — A worktree is asked for by branch [P0]
**As a** lead agent (or the Developer), **I want** to name the branch a worktree should be on, **so that** a teammate
can start new work or pick up a branch that already exists, following the team's own branch names.

```gherkin
Scenario: A branch that does not exist is started from the base
  Given "backend" has no branch "feature/login"
  And the lead is on "develop" in "backend"
  When the lead spawns an agent into a new worktree of "backend" on "feature/login"
  Then "backend" has a new branch "feature/login" starting at the latest change of "develop"
  And the new agent's worktree is on "feature/login"
  And "feature/login" is a branch Cajex started

Scenario: A branch that exists on this machine is taken over as it is
  Given "backend" has a branch "feature/login" whose latest change is C
  When the lead spawns an agent into a new worktree of "backend" on "feature/login"
  Then the new agent's worktree is on "feature/login" at change C
  And no new branch is started
  And "feature/login" is a branch that was taken over

Scenario: A branch only on the shared remote becomes a local branch following it
  Given "backend" has no local branch "feature/login"
  And its shared remote has "feature/login" at change R
  When the lead spawns an agent into a new worktree of "backend" on "feature/login"
  Then "backend" has a local branch "feature/login" at change R following the remote one
  And the new agent's worktree is on it
  And "feature/login" is a branch that was taken over

Scenario: A branch in use in the repository's own folder is refused
  Given "feature/login" is the branch checked out in "~/workspace/backend"
  When the lead spawns an agent into a new worktree of "backend" on "feature/login"
  Then the spawn is refused with "feature/login is in use in ~/workspace/backend"
  And no agent is started and no worktree is cut

Scenario: A branch in use in another worktree is refused
  Given another agent's worktree of "backend" is on "feature/login"
  When the lead spawns an agent into a new worktree of "backend" on "feature/login"
  Then the spawn is refused, naming the folder of that worktree

Scenario: Joining the worktree that already has the branch
  Given the agent "api-dev" works in a worktree of "backend" on "feature/login"
  When the lead spawns an agent into the worktree shared with "api-dev"
  Then the new agent works in the same worktree as "api-dev"

Scenario: With no branch named, Cajex makes up a new branch
  When the lead spawns an agent named "api-dev" into a new worktree of "backend", naming no branch
  Then the new agent's worktree is on a new branch whose name starts with "cajex/"
  And that branch is a branch Cajex started

Scenario: A branch name that is not valid is refused
  When the lead spawns an agent into a new worktree of "backend" on "feature..login"
  Then the spawn is refused with "not a valid branch name"
  And no agent is started and no worktree is cut

Scenario: A branch name that would lead outside the Worktree Home is refused
  When the lead spawns an agent into a new worktree of "backend" on a branch name that climbs out of its folder
  Then the spawn is refused with "not a valid branch name"
  And nothing is created outside the Worktree Home

Scenario: A lead on no branch starts from the branch the repository is on
  Given the lead works in "~/workspace", on no branch
  And "backend" is on "develop"
  When the lead spawns an agent into a new worktree of "backend" on "feature/login", naming no base
  Then "feature/login" starts at the latest change of "develop"
  And its base is "develop"

Scenario: A named base wins
  When the lead spawns an agent into a new worktree of "backend" on "feature/login" with base "main"
  Then "feature/login" starts at the latest change of "main"

Scenario: A taken-over branch shows its Changes against its base
  Given "feature/login" was taken over in a worktree of "backend" whose base is "develop"
  When the Developer reviews that worktree
  Then its Changes are the work on "feature/login" since it left "develop"
```

### US-06 — Worktrees are kept together, outside the user's repositories [P1]
**As a** Developer, **I want** every new worktree kept in one place I can choose, sorted by Project, repository and
branch, **so that** my repositories stay untouched and I can find any worktree.

```gherkin
Scenario: By default worktrees are kept under the Cajex Home
  Given the Developer chose no Worktree Home
  When a worktree of "backend" of the Project "workspace" is cut on "feature/login"
  Then it is kept at "workspace/backend/feature/login" under the Cajex Home's worktree folder
  And nothing is added inside "~/workspace/backend", including its private ignore list

Scenario: A repository deeper in the Project keeps its place in the path
  When a worktree of "services/api" of the Project "workspace" is cut on "fix-1"
  Then it is kept at "workspace/services/api/fix-1" under the Worktree Home

Scenario: The Developer chooses the Worktree Home
  Given the Developer started the Daemon choosing "~/trees" as the Worktree Home
  When a worktree of "backend" of the Project "workspace" is cut on "feature/login"
  Then it is kept at "~/trees/workspace/backend/feature/login"

Scenario: Worktrees made before the Worktree Home changed stay where they are
  Given a worktree was cut while the Worktree Home was "~/trees"
  And the Daemon was restarted choosing "~/other-trees"
  When the Developer opens the Worktree Picker
  Then that worktree is listed with its folder under "~/trees"
  And reviewing it shows its Changes
  And a Terminal opened in it starts in its folder under "~/trees"
```

### US-07 — Cajex never deletes a branch it did not start [P0]
**As a** Developer, **I want** Cajex to delete only branches it started itself, **so that** taking over my own branch
never costs me that branch.

```gherkin
Scenario: Clean-up deletes a started branch whose work is on its base
  Given a worktree whose folder is gone
  And its branch was started by Cajex
  And its work is already on its base
  When Worktree Clean-up runs
  Then the worktree is forgotten
  And its branch is deleted

Scenario: Clean-up keeps a taken-over branch
  Given a worktree whose folder is gone
  And its branch "feature/login" was taken over
  And its work is already on its base
  When Worktree Clean-up runs
  Then the worktree is forgotten
  And "feature/login" still exists

Scenario: Removing a worktree on a taken-over branch keeps the branch
  Given a worktree on the taken-over branch "feature/login" with no agent working in it
  When the Developer removes the worktree
  Then the worktree's folder is gone
  And "feature/login" still exists with all its changes

Scenario: Clean-up never reclaims a taken-over branch, even under the Cajex branch prefix
  Given the user's own branch "cajex/spike" was taken over in a worktree of "backend"
  And the Developer removed that worktree
  And the work of "cajex/spike" is already on the Default Branch
  When Worktree Clean-up runs
  Then "cajex/spike" still exists

Scenario: Removing a worktree on a started branch deletes the branch as before
  Given a worktree on a branch Cajex started, with no agent working in it
  When the Developer removes the worktree
  Then the worktree's folder and its branch are gone
```

### US-08 — Agents of one Project work together across repositories [P0]
**As a** lead agent, **I want** to spawn, list and message the agents of my Project whatever repository they work in,
**so that** a back-end agent and a front-end agent can agree on the work they share.

```gherkin
Scenario: A message reaches an agent working in another repository
  Given the agent "api-dev" works in "backend" and "ui-dev" works in "frontend", both of the Project "workspace"
  When "api-dev" sends "the login response now has a token field" to "ui-dev"
  Then "ui-dev" reads that message in its Inbox

Scenario: The team list shows every agent of the Project with its repository
  Given "api-dev" works in "backend", "ui-dev" in "frontend" and the lead in "~/workspace"
  When the lead lists the agents
  Then the list holds "api-dev" with repository "backend", "ui-dev" with repository "frontend" and the lead with no repository

Scenario: Agents of another Project stay unknown
  Given the agent "other" belongs to the Project "notes"
  When "api-dev" of the Project "workspace" sends a message to "other"
  Then the message is refused as to an unknown agent, as today
```

### US-09 — The Developer sees which repository everything belongs to [P1]
**As a** Developer, **I want** every agent, worktree and Terminal marked with its repository on one screen, **so that**
I follow back end and front end together without switching Projects.

```gherkin
Scenario: An Agent Tile names its Project Repository
  Given "ui-dev" works in a worktree of the Project Repository "frontend" on "feature/login"
  When the Developer looks at the Agents Page
  Then the Agent Tile of "ui-dev" shows "frontend" before "feature/login" in its title
  And the Tile Layout still groups tiles by Root Agent

Scenario: An agent in no repository shows no repository
  Given the lead works in "~/workspace", in no repository
  When the Developer looks at the Agents Page
  Then the lead's tile shows no repository and no branch

Scenario: The Worktree Picker groups worktrees by repository
  Given worktrees of "backend" on "feature/login" and of "frontend" on "feature/login"
  When the Developer opens the Worktree Picker
  Then the worktrees are listed under the headings "backend" and "frontend"

Scenario: A Terminal can be opened in the Project Folder, a Project Repository's folder or a worktree
  When the Developer opens a new Terminal in the Project "workspace"
  Then the Terminal Places offered are the Project Folder "~/workspace", the folders of "backend" and "frontend", and every worktree grouped under its Project Repository

Scenario: A Project with no repository offers only its folder
  When the Developer opens a new Terminal in the Project "notes"
  Then the only place offered is "~/notes"

Scenario: Review is not offered where there is no repository
  Given the lead works in "~/workspace", in no repository
  When the Developer asks to review the lead's tile
  Then the Developer is told "this agent works in no repository"
```

### US-10 — Existing Projects and worktrees keep working [P0]
**As a** Developer, **I want** everything registered before this change to keep working, **so that** upgrading Cajex
costs me nothing.

```gherkin
Scenario: An existing Project keeps its folder and name
  Given the Project "shop" was registered before this change with folder "~/work/shop"
  When the Developer opens it after the change
  Then it opens with folder "~/work/shop" and name "shop"
  And its one repository is the Project's folder itself

Scenario: An existing worktree inside its repository keeps working
  Given a worktree cut before this change, kept inside its repository
  And its agent "api-dev" has committed one changed file in it
  When the Developer reviews it
  Then its Changes list that one file
  And a Terminal opened in it starts in its folder inside the repository
  And an agent spawned to share it with "api-dev" works in that same folder

Scenario: Clean-up still handles worktrees kept inside repositories
  Given a worktree cut before this change, kept inside its repository, whose folder is gone
  And its branch was started by Cajex and its work is on its base
  When Worktree Clean-up runs
  Then the worktree is forgotten and its branch deleted

Scenario: New worktrees of an existing Project go to the Worktree Home
  Given the Project "shop" registered before this change
  When a new worktree of it is cut on "fix-2"
  Then it is kept at "shop/fix-2" under the Worktree Home's folder for the repository at the Project's folder

Scenario: Removing a Project leaves its worktrees
  Given the Project "workspace" with worktrees in the Worktree Home
  When the Developer removes the Project
  Then the Project is gone
  And its worktrees' folders still exist
```

---

## 4. Business Flow & Logic

- **Flow:**
  1. The Developer registers a folder → it becomes a closed Project (no repository needed).
  2. Opening the Project needs only its folder to exist; its repositories are found whenever they are needed (listing,
     cutting a worktree, Terminal places, the team list).
  3. A lead spawns an agent: Agent Workspace as today (new worktree, shared worktree, project folder). For a new
     worktree it may name a place (default: where it works) and a branch (default: one Cajex makes up) and a base
     (default: its own branch, else the branch the target repository is on).
  4. Cajex decides the repository from the place, then: branch missing → start it; branch on this machine → take it
     over; branch only on the remote → make a local branch following it; branch in use → refuse.
  5. The worktree is kept in the Worktree Home as `<Project>/<Repository Place>/<branch>`.
- **Core Business Rules:**
  - **Display Name:** names the Project's folder in the Worktree Home, so it may not hold `/` or `\` and may not be
    `.` or `..`; such a name (chosen, or taken from the folder) is refused.
  - **Project Folder:** any existing folder, kept as chosen; unique; no Project Folder contains another (by folder
    boundaries, after following links).
  - **Project Repositories:** the Project Folder itself when it is (or lies inside) a repository, plus every repository
    below it; hidden folders and installed-dependency folders are skipped; no search goes inside a repository already
    found; the Worktree Home is never searched.
  - **Place:** must lie inside the Project Folder after following links; must belong to a repository to cut a worktree.
  - **Branch:** a valid branch name that keeps the worktree inside the Worktree Home; one branch is in use in at most
    one place.
  - **Deletion:** only a Started Branch is ever deleted (worktree removal, Worktree Clean-up). A Taken-over Branch is
    never deleted.
  - **Collaboration boundary:** unchanged — the Project. Spawn, team list, messages, Spawn Queue, Concurrency Cap,
    Message Rate Limit, Kill Switch, Agent Subtree and Developer Only all keep their Project scope.
  - **Worktree Home:** chosen by the Developer at Daemon start only; agents cannot choose or change it.
- **Edge Cases:**
  - The Project Folder disappears → opening the Project is refused with "the Project's folder is missing"; nothing is
    deleted.
  - A repository disappears from the Project while a worktree of it exists → the worktree is shown as unreachable and
    kept, as Worktree Clean-up does today for an unreachable repository.
  - Two repositories in a Project would give the same branch folder → impossible: the path holds the Repository Place.
  - A spawn that fails after the worktree was cut → the worktree (and a Started Branch) is removed; a Taken-over Branch
    is kept.
  - The Daemon restarts with another Worktree Home → old worktrees stay at their recorded place.

---

## 5. UI/UX Design & Interaction

- **Prototype Link:** N/A (terminal UI; follows `.sdd/2026-12-09-workspace-pages` and the TUI design).
- **Key Interactions:**
  - **Agents Page:** the tile title shows the repository before the branch (`frontend · feature/login`); an agent in
    no repository shows neither. The Tile Layout stays by who started whom.
  - **Worktree Picker (Review Page):** one list grouped under repository headings; each row as today (owner, branch,
    files and lines changed).
  - **Terminal place choice:** one list: the Project's folder, each repository's folder, then each repository's
    worktrees under its heading. A Project with no repository offers only its folder.
  - **Review from a tile** of an agent in no repository: a short notice, no empty Review Page.
  - **Project Switcher / Add project:** accepts any folder; refusals (missing, inside or holding another Project,
    already registered) are shown in the box.
  - **Empty state:** a Project with no repository shows the Worktree Picker's existing empty state.

---

## 6. Non-Functional Requirements

- **Performance:** finding a Project's repositories must not make the screens stall: target ≤ 1 s for a Project Folder
  with 10,000 folders outside the skipped ones; screens refresh with the last known list while a search runs.
  Measured during review on the author's machine: 0.15–0.21 s for 10,000 searched folders.
- **Security:**
  - Registering a Project and choosing the Worktree Home stay Developer Only.
  - An agent can name only places inside its own Project, after following links; nothing is created outside the
    Worktree Home from a branch name.
  - The Worktree Home under the Cajex Home is owner-only, like the rest of the Cajex Home.
  - Isolation between Projects is unchanged; a wider Project Folder means wider reach for its agents, which is the
    Developer's choice.
- **Compatibility:** macOS and Linux, as today. Existing records, Projects and worktrees upgrade without action from
  the Developer.
- **Analytics / Tracking:** N/A (local tool).

---

## 7. Dependencies & Risks

- **External Dependencies:** git (worktrees, branches, remote-tracking branches). No new service.
- **Known Risks:**
  - **Relative paths break inside worktrees:** a path that reaches a neighbouring repository by relative position does
    not reach it from the Worktree Home. Accepted; the Developer may choose a Worktree Home that suits their layout.
  - **Guidance above the repositories is not seen** by agents working in worktrees kept elsewhere. Accepted.
  - **No undo where there is no repository:** edits by agents in a Project without repositories cannot be rolled back.
    Accepted; the Developer chose the folder.
  - **Telling started from taken-over branches** must survive restarts and must default to "taken over" whenever in
    doubt, so a user's branch is never deleted.
  - **Wide change:** Projects, worktrees and Clean-up, Changes, Terminals, agent tools, authorization and the terminal
    UI all assume one folder per Project today.

---

## 8. Appendix

- Brief: [BRIEF.md](BRIEF.md) (36 examples; every one is a scenario above, plus scenarios for the Developer's own
  worktree creation and removal, links, invalid folders, the team list and the screens).
- Related: `.sdd/2026-12-09-project-context`, `.sdd/2026-12-09-worktree-lifecycle`, `.sdd/2026-12-09-orchestrator-mcp`,
  `.sdd/2026-12-09-workspace-pages`, `.sdd/2026-12-09-terminals-page`, `.sdd/2026-12-09-review-page`.
- Language map: new terms Project Folder, Project Repository, Repository Place, Worktree Home, Started Branch,
  Taken-over Branch (all `Archeology` until shipped).
