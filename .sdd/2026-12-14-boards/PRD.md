# Product Requirements Document (PRD) — Boards

**Status:** Finalized (approved by main-agent, autonomous run; judgement calls under **Assumptions** in `BRIEF.md`)
**Version:** v1.1 — 2026-12-14: Boards are flat; there is no Main Board (owner's decision, see `BRIEF.md` Amendments)
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (agent runtime, orchestrator, Terminal UI, command line)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** The Developer runs each feature as a team of agents. When several features run in parallel in
  one Project, the Agents Page shows every team side by side and flattens the teams that do not fit into the Overflow
  Strip, so the Developer cannot tell which agent belongs to which piece of work.
- **Expected Outcome:**
  - A **Board** groups the agents of one piece of work inside a Project. Every agent is on exactly one Board. Boards
    are flat: the Developer opens them, a Board may hold no agent, a Project may have none, and any Board can be closed.
  - An agent starting a teammate names the Board, or the teammate joins the starter's Board.
  - The Agents Page shows one tab per Board; a tab shows only its Board's agents, arranged as today, and summarises
    them (live count, warning, all ended).
  - Boards survive closing the window and restarting the Daemon, and are the same for every client.
  - A team's lead closes its own Board when the work is done; the Developer can close any Board.
- **Out of Scope:**
  - Showing Boards in the phone app (the information is available to every client, but the phone shows nothing new).
  - Moving an agent from one Board to another; renaming a Board.
  - An "awaiting your answer" signal on a tab.
  - A per-Board Concurrency Cap or Spawn Queue (both stay per Project).

---

## 2. User Personas

- **Primary Role(s):**
  - The **Developer**, who watches agents on the Agents Page and uses the command line.
  - An **Agent** acting through the Agent Tools: typically the agent the Developer talks to, which starts a lead per
    feature, and each lead, which starts its own team.
- **Usage Context:** the Developer's own machine with the Daemon running; several teams of one Project at work at
  once; the Developer switches between the Terminal UI and the command line, and closes and reopens the window.

---

## 3. User Stories & Acceptance Criteria

Unless a scenario says otherwise, the Project is "shop"; an agent the scenario names without placing it, such as
"concierge", was started by the Developer on the Board "lobby"; and the starting agent is allowed to start agents.
Refusal messages are quoted exactly; a refused action changes nothing.

### US-01 — Every agent is on exactly one Board, and Boards are flat [P0]
**As the** Developer, **I want** every agent I can see to be on one Board, and every Board to be one I opened,
**so that** nothing is unplaced and no Board is special.

```gherkin
Scenario: A Project starts with no Board
  Given the Project "shop" has just been registered
  When the Developer lists the Boards of "shop"
  Then the list is empty

Scenario: Agents started on the former Main Board are on no Board
  Given "shop" has an agent "api-lead" started on the former Main Board
  When the Developer lists the agents of "shop"
  Then "api-lead" is on no Board
  And "api-lead" is shown on no tab and is not offered for resuming

Scenario: A Root Agent must name a Board
  When the Developer starts an agent in "shop" without naming a Board
  Then the start is refused with "name a board for the agent (open one first)"
  And no agent and no Board is created

Scenario: The command line asks for the Board
  When the Developer runs "cajex agent start" in "shop" without "--board"
  Then it is refused with "--project, --dir and --board are required"

Scenario: Boards belong to one Project
  Given the Project "blog" has a Board "search"
  When the Developer lists the Boards of "shop"
  Then the list does not hold "search"
```

### US-02 — An agent starts its teammates on a Board [P0]
**As an** Agent, **I want** to name the Board when I start a teammate, or have it join my own Board,
**so that** a feature's whole team lands on one Board without extra steps.

```gherkin
Scenario: Naming a Board that does not exist opens it
  Given the agent "concierge" is on the Board "lobby"
  When "concierge" starts the agent "boards-lead" naming the Board "boards"
  Then "shop" has a Board "boards", opened after "lobby"
  And "boards-lead" is on the Board "boards"

Scenario: A teammate started without a Board joins the starter's Board
  Given the agent "boards-lead" is on the Board "boards"
  When "boards-lead" starts the agent "boards-imple" without naming a Board
  Then "boards-imple" is on the Board "boards"

Scenario: Naming an existing Board joins it, whatever the letter case
  Given "shop" has a Board "boards"
  When an agent starts a teammate naming the Board "  BOARDS "
  Then the teammate is on the Board "boards"
  And "shop" still has exactly one Board called "boards"

Scenario: "main" is an ordinary Board name
  Given the agent "boards-lead" is on the Board "boards"
  When "boards-lead" starts a teammate naming the Board "main"
  Then "shop" has a Board "main"
  And the teammate is on the Board "main"

Scenario: A teammate of an agent on no Board must name one
  Given the agent "api-lead" is on no Board
  When "api-lead" starts a teammate without naming a Board
  Then the start is refused with "name a board for the agent (open one first)"
  And no agent is created

Scenario: A queued teammate is already on its Board
  Given "shop" has as many Live Agents as its Concurrency Cap
  When an agent starts a teammate naming the Board "search"
  Then the teammate waits in the Spawn Queue
  And the teammate is on the Board "search"

Scenario Outline: A Board name that cannot be used is refused
  When an agent starts a teammate naming the Board "<name>"
  Then the start is refused with "board name must be usable as a folder name (no /, \, . or ..)"
  And no agent and no Board is created

  Examples:
    | name    |
    | a/b     |
    | a\b     |
    | .       |
    | ..      |

Scenario: A blank Board name means the starter's Board
  Given the agent "boards-lead" is on the Board "boards"
  When "boards-lead" starts a teammate naming the Board "   "
  Then the teammate is on the Board "boards"

Scenario: Every agent can see each agent's Board
  Given "boards-lead" is on the Board "boards"
  When any agent of "shop" lists the agents of its Project
  Then "boards-lead" is shown on the Board "boards"
```

### US-03 — The Developer opens Boards and starts agents on them [P0]
**As the** Developer, **I want** to open a Board and start agents on it from the window or the command line,
**so that** I can organise work I start myself.

```gherkin
Scenario: The Developer opens a Board from the command line
  Given "shop" has the Board "lobby"
  When the Developer opens the Board "release" in "shop" from the command line
  Then "shop" has the Boards "lobby" and "release", in that order

Scenario: Opening a Board whose name is taken is refused
  Given "shop" has a Board "release"
  When the Developer opens the Board "Release" in "shop"
  Then it is refused with "board name already taken"

Scenario: Opening a Board with a blank name is refused
  When the Developer opens the Board "  " in "shop"
  Then it is refused with "board name must not be blank"

Scenario: The Developer starts an agent on a Board from the command line
  Given "shop" has a Board "release"
  When the Developer starts an agent in "shop" naming the Board "release"
  Then the new agent is on the Board "release"

Scenario: Starting an agent on a Board that does not exist opens it
  When the Developer starts an agent in "shop" naming the Board "hotfix"
  Then "shop" has a Board "hotfix"
  And the new agent is on the Board "hotfix"

Scenario: The Developer opens a Board from the window
  Given the Agents Page shows the Board "lobby"
  When the Developer opens the Board "release" from the window
  Then a tab "release" appears after "lobby"
  And the Agents Page shows the Board "release", with no agents

Scenario: A Project with no Board shows how to open one
  Given "shop" has no Board
  When the Developer looks at the Agents Page
  Then it shows "No boards" and "press ctrl+k and choose Open board"

Scenario: Starting an agent from the window needs a Board
  Given "shop" has no Board
  When the Developer presses "s" on the Agents Page
  Then nothing starts
  And the status bar shows "open a board first (ctrl+k, Open board)"

Scenario: An agent started from the Agents Page goes on the Board shown
  Given the Agents Page shows the Board "release"
  When the Developer starts an agent from the Agents Page
  Then the new agent is on the Board "release"

Scenario: An agent may not open a Board on its own
  When an agent asks to open a Board without starting a teammate
  Then it is refused with "this action is for the Developer only"
```

### US-04 — One tab per Board on the Agents Page [P0]
**As the** Developer, **I want** one tab per Board that shows only its agents and summarises them,
**so that** I know where to look.

```gherkin
Scenario: Tabs follow the order the Boards were opened
  Given "shop" opened the Boards "lobby", "search" and then "billing"
  When the Developer looks at the Agents Page
  Then the row of tabs under the top bar reads "lobby", "search", "billing", in that order

Scenario: A tab shows only its Board's agents, arranged as today
  Given the Board "search" has the agents "search-lead" and "search-imple"
  And the Board "billing" has the agent "billing-lead"
  When the Developer chooses the tab "search"
  Then the Agents Page shows "search-lead" and "search-imple" by the Tile Layout
  And "billing-lead" is not shown, not even in the Overflow Strip

Scenario: A tab counts its Live Agents
  Given the Board "search" has two running agents, one queued agent and one exited agent
  When the Developer looks at the tab "search"
  Then the tab reads "search 2"

Scenario Outline: A tab warns when one of its agents is frozen or failed
  Given the Board "search" has an agent that <state>
  When the Developer looks at the tab "search"
  Then the tab "search" is shown in the warning colour

  Examples:
    | state                                              |
    | is frozen                                          |
    | ended by itself with an Exit Code other than 0     |
    | could not be started                               |
    | was cut off when the Daemon crashed                |

Scenario: An agent ended by a clean Daemon stop is not a failure
  Given the only agent of the Board "search" ended because the Developer stopped the Daemon
  When the Daemon is started again and the Developer looks at the tab "search"
  Then the tab "search" is not shown in the warning colour

Scenario: A stopped agent is not a failure
  Given the only agent of the Board "search" was stopped by the Developer
  When the Developer looks at the tab "search"
  Then the tab "search" is not shown in the warning colour

Scenario: A Board whose agents have all ended is marked done and stays
  Given every agent of the Board "search" has ended
  When the Developer looks at the Agents Page
  Then the tab reads "search ✓"
  And the tab "search" is still there

Scenario: A Board with no agents is not marked done
  Given the Board "release" has no agents
  When the Developer looks at the tab "release"
  Then the tab reads "release 0" without "✓"

Scenario: The window remembers nothing it would lose
  Given "shop" has the Boards "lobby" and "search"
  When the Developer closes and reopens the window
  Then the tabs read "lobby" and "search"

Scenario: Boards survive a Daemon restart
  Given "shop" has the Board "search" holding the agent "search-lead"
  When the Daemon restarts
  Then "shop" still has the Board "search"
  And "search-lead" is still on the Board "search"
```

### US-05 — Getting around Boards [P1]
**As the** Developer, **I want** to move between Boards with keys, clicks, the Command Palette, and by going to an
agent, **so that** I always land where the work is.

```gherkin
Scenario: ] and [ go to the next and previous Board
  Given the tabs are "lobby", "search", "billing" and "search" is shown
  When the Developer presses "]"
  Then the Board "billing" is shown
  When the Developer presses "[" twice
  Then the Board "lobby" is shown

Scenario: [ and ] stop at the ends
  Given the Board "lobby" is shown
  When the Developer presses "["
  Then the Board "lobby" is still shown

Scenario: Clicking a tab chooses it
  When the Developer clicks the tab "billing"
  Then the Board "billing" is shown

Scenario: The Command Palette goes to a Board by name
  Given the Developer opens the Command Palette
  When the Developer types "bill" and chooses "Go to board: billing"
  Then the Board "billing" is shown

Scenario: Going to an agent switches to its Board
  Given the Board "lobby" is shown
  And "billing-lead" is on the Board "billing"
  When the Developer goes to "billing-lead" from a message
  Then the Board "billing" is shown with "billing-lead" focused
```

### US-06 — Closing a Board [P0]
**As the** Developer or a lead Agent, **I want** to close a Board when its work is done,
**so that** finished teams leave the Agents Page.

```gherkin
Scenario: The Developer closes a Board from the window after confirming
  Given the Board "search" has a running agent "search-lead"
  When the Developer closes the Board "search" from the window
  Then the window asks to confirm, naming the 1 live agent that will be stopped
  When the Developer confirms
  Then "search-lead" is stopped
  And the tab "search" is gone

Scenario: Declining the confirmation changes nothing
  When the Developer closes the Board "search" from the window and declines
  Then "search" and its agents are unchanged

Scenario: Closing a Board whose agents have all ended stops nothing
  Given every agent of the Board "search" has ended
  When the Developer closes the Board "search" and confirms
  Then no agent is stopped
  And the tab "search" is gone

Scenario: Closing a Board also cancels its queued agents
  Given the Board "search" has an agent waiting in the Spawn Queue
  When the Developer closes the Board "search" from the command line
  Then that agent never starts
  And the Spawn Queue no longer holds it

Scenario: Any Board can be closed, even the last one
  Given "shop" has only the Board "lobby"
  When the Developer closes the Board "lobby" and confirms
  Then "shop" has no Board
  And the Agents Page shows "No boards"

Scenario: The agents of a closed Board stay in the record
  Given the Board "search" held the agent "search-lead"
  When the Board "search" is closed
  Then the Agents Page no longer shows "search-lead"
  And listing the agents of "shop" from the command line still shows "search-lead" on the Board "search"

Scenario: When the Board shown is closed elsewhere, the page moves right, else left
  Given the tabs are "lobby", "search", "billing" and "search" is shown
  When "search" is closed from the command line
  Then the Board "billing" is shown
  Given the tabs are "lobby", "billing" and "billing" is shown
  When "billing" is closed from the command line
  Then the Board "lobby" is shown
```

### US-07 — Agents tidy up their own Board [P0]
**As a** lead Agent, **I want** to close my team's Board at wind-down,
**so that** the Developer's Agents Page stays clean without their help.

```gherkin
Scenario: An agent closes a Board holding only agents it started
  Given "concierge" started "boards-lead" on the Board "boards"
  And "boards-lead" started "boards-imple" and "boards-ac" on "boards"
  When "boards-lead" closes the Board "boards"
  Then "boards-imple" and "boards-ac" are stopped if still alive
  And "boards-lead" is told the Board is closed and is then stopped itself
  And "shop" no longer has the Board "boards"

Scenario: The agent that started the lead may close the lead's Board
  Given "concierge" is on "lobby" and started "boards-lead" on the Board "boards"
  When "concierge" closes the Board "boards"
  Then every live agent of "boards" is stopped
  And "concierge" keeps running

Scenario: An agent may not close a Board holding an agent it did not start
  Given the Board "boards" holds "boards-lead" and an agent the Developer started there
  When "boards-lead" closes the Board "boards"
  Then it is refused with "this action is for the Developer only, or for an agent on itself and the agents it started"
  And no agent is stopped

Scenario: Closing a Board that does not exist
  When an agent closes the Board "nowhere"
  Then it is refused with "board not found"

Scenario: An agent may not close an empty Board
  Given the Developer opened the Board "release", which has no agents
  When an agent closes the Board "release"
  Then it is refused with "this action is for the Developer only, or for an agent on itself and the agents it started"
  And "shop" still has the Board "release"

Scenario: An agent of a closed Board cannot be resumed
  Given "search-lead" ended when the Developer stopped the Daemon
  And the Board "search" was closed afterwards
  When the Developer resumes the agents of "shop"
  Then "search-lead" is not resumed and is not offered for resuming

Scenario: No agent joins a Board once it is closed
  Given "boards-lead" is on the Board "boards"
  And "boards-lead" has closed the Board "boards" and is waiting to be stopped
  When "boards-lead" starts a teammate without naming a Board
  Then the start is refused with "board is closed"
  And no agent is created

Scenario: An agent being started while its Board closes does not survive the close
  Given an agent is being started on the Board "boards"
  When the Board "boards" is closed at the same moment
  Then either the start is refused with "board is closed", or the new agent is stopped by the close
  And no agent stays alive or queued on the closed Board "boards"
```

### US-08 — A Board only groups [P0]
**As the** Developer, **I want** Boards to grant nothing and tie to no worktree,
**so that** the existing safety rules stay exactly as they are.

```gherkin
Scenario: Sharing a Board gives no power over another agent
  Given "search-imple" and "search-ac" are on the Board "search", each started by "search-lead"
  When "search-ac" stops "search-imple"
  Then it is refused with "this action is for the Developer only, or for an agent on itself and the agents it started"

Scenario: One Board holds agents working in different places
  Given the Board "search" holds an agent in its own worktree of "backend", one in a worktree of "frontend" and one in the Project Folder
  When the Developer chooses the tab "search"
  Then all three agents are shown
```

### US-09 — The team run book uses Boards [P1]
**As the** Developer, **I want** the run book to start each feature's team on its own Board and close it at wind-down,
**so that** every future team follows it.

```gherkin
Scenario: The run book names the Board at team start and closes it at wind-down
  When an agent reads the team run book
  Then step 2 says the lead's spawner names a Board after the feature and the teammates join it by default
  And step 8 says the lead closes its Board after stopping its teammates and removing their worktrees, as its very last action after reporting its result
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - A Board belongs to one Project; its name is unique within that Project, compared without surrounding spaces and
    without letter case. Names follow the Project Display Name rules (not blank; no `/` or `\`; not `.` or `..`).
  - Boards are flat: there is no Main Board. A Project may have no Board; every Board is opened by the Developer (or by
    an agent naming it for a teammate) and any Board can be closed. "main" is an ordinary name.
  - Boards are ordered by when they were opened.
  - The Board of a new agent: the Board named by its starter if any (opened when missing); otherwise the starter's
    own Board for a Sub-agent. A Root Agent must name a Board (the Agents Page names the Board shown); a Root Agent
    naming none, or a Sub-agent naming none whose starter is on no Board, is refused.
  - An agent started on the former Main Board is on no Board: it stays in the record, is shown on no tab, never
    starts from the Spawn Queue and is never resumed.
  - An agent's Board never changes.
  - Tab summary: count = the Board's Live Agents (starting, running, frozen); warning = any agent frozen, or ended by
    itself with an Exit Code other than 0, or could not be started, or cut off when the Daemon crashed (an agent ended by a clean Daemon stop is not a failure:
    it can be resumed); done (✓) = the
    Board has at least one agent and every one has ended.
  - Closing a Board: for an agent, refused unless every agent ever on the Board is in its Agent
    Subtree; otherwise every agent not yet ended (queued ones included) is stopped, the Board is removed, and — when
    the closer is itself on that Board — the closer is stopped last, after it has been answered. An agent may not
    close an empty Board. Once closed, a Board accepts no agent: a start that would join it is refused with
    "board is closed", and an agent started at the same moment as the close is stopped by it. Every stop of a close
    is carried out even when the caller stops waiting.
  - A refused start opens no Board: naming a new Board in a start that is refused (for any reason) leaves the Boards
    unchanged.
  - Only the Developer opens a Board directly; an agent opens one only by naming it when starting a teammate.
  - Boards grant nothing: who may stop, message or watch whom is unchanged.
- **Edge Cases:**
  - The Board shown in the window is closed elsewhere → the page shows the Board to its right, else to its left.
  - The Daemon restarts → Boards and every agent's Board are kept.
  - A queued agent on a Board being closed is taken out of the Spawn Queue and never starts.

---

## 5. UI/UX Design & Interaction

- **Prototype Link:** none; the Agents Page layout below the tab row is unchanged.
- **Key Interactions:**
  - A one-line row of tabs under the top bar of the Agents Page: `lobby 2   search 3   billing ✓`; the shown tab is
    highlighted; a warning tab uses the warning colour. When the tabs do not fit, the row scrolls to keep the shown
    tab visible.
  - `[` / `]` previous / next Board; click a tab; Command Palette "Go to board: <name>", "Open board", "Close board".
  - Opening a Board from the window asks for its name in a small form; closing asks to confirm and names how many
    live agents will be stopped.
  - Empty state: a Board with no agents shows the Agents Page's usual empty message; a Project with no Board shows
    "No boards" and "press ctrl+k and choose Open board", and `s` and "Close board" say there is no Board.

---

## 6. Non-Functional Requirements

- **Performance:** switching tabs is immediate (no wait on the Daemon); the tab row redraws with each snapshot.
- **Security:** no new power for agents; closing a Board by an agent uses the existing Agent Subtree reach rule.
- **Compatibility:** Boards and each agent's Board are available to every client of the Daemon, including remote
  ones, so the phone app can follow later.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** none.
- **Known Risks:**
  - An agent closing its own Board stops itself; the run book must make that the last action.
  - Agents started on the former Main Board are kept in the record but are shown on no Board and never resumed; a
    team still running on it is reached through the command line until it ends.

---

## 8. Appendix

- Brief: `BRIEF.md` (same folder).
- Related: `.sdd/2026-12-09-tui/ARCH.md` (Tile Layout), PRs #21 / #25 (Caller, Agent Subtree).
