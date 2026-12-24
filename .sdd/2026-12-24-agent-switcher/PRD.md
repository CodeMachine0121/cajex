# Product Requirements Document (PRD) — Agent Switcher

**Status:** Finalized (approved by the owner 2026-12-24)
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** When more agents run than fit on the Agents Page, the rest shrink to one line of names at the
  bottom. That line is hard to read, does not say who started whom, and stepping through it with `tab` is slow. Besides,
  a Sub-agent that another agent stopped keeps a tile that says `EXIT 143`, which the Developer has to close by hand.
- **Expected Outcome:**
  - The Developer reaches any agent of the Current Project through one pop-up that shows the team as a tree.
  - The Agents Page shows tiles only; the line of names and its `tab` key are gone.
  - A tile of an agent that somebody else stopped closes by itself.
- **Out of Scope:**
  - A new sign on the Agents Page that some agents have no tile (the Board Tab's live count stays as it is).
  - Opening the pop-up while typing.
  - Starting, stopping or renaming agents from the pop-up.
  - Remembering across windows which agents the Developer stopped.

### Changes to Earlier Behavior

| Earlier feature | Previously | Now | Why |
| :--- | :--- | :--- | :--- |
| 2026-12-09-workspace-pages, US-04 | Agents without room are listed in the Overflow Strip; `tab` steps through it and `enter` swaps one in | No strip; `opt+0` / `alt+0` opens the Agent Switcher | One readable way to switch |
| 2026-12-09-workspace-pages, US-08 | Every ended agent keeps a Finished Tile | An agent stopped by anyone but this window's Developer has none | Nothing is left to look at; the closing was a chore |
| 2026-12-14-boards, going to an agent from the messages | The agent takes the first tile; nothing visible happens while a tile is zoomed | It takes the focused tile, and a zoomed page shows it zoomed | One rule for every way to go to an agent |

---

## 2. User Personas

- **Primary Role(s):** the Developer, who follows a team of agents in the Terminal UI.
- **Usage Context:** a terminal from 80 × 24 upwards, on macOS, Linux or Windows; often in the middle of typing to one agent.

---

## 3. User Stories & Acceptance Criteria

Common ground: Board `search` is shown. `lead` was started by the Developer and started `core`, `api`, `web` and `docs`;
`api` started `api-test`. Only `lead`, `core` and `api` have tiles; `lead` is focused. Board `release` holds `pack`
(started by the Developer), `notes` (started by `pack`) and `audit` (started by `lead`).

### US-01 — Open the Agent Switcher [priority: P0]
**As a** Developer, **I want** to open a list of my agents with one key, **so that** I can reach those without a tile.

```gherkin
Scenario: Open while navigating
  Given no key goes to an agent
  When the Developer presses alt+0
  Then a pop-up titled "Agents" opens
  And the highlight is on "lead", which is marked "current"

Scenario: What a Mac terminal types for Option+0
  Given the window runs on a Mac whose terminal types "º" for Option+0
  When the Developer presses Option+0 while navigating
  Then the pop-up titled "Agents" opens

Scenario: Typing goes on
  Given the Developer is typing into "lead"
  When they press alt+0
  Then no pop-up opens
  And "lead" receives the key

Scenario: Open after leaving the typing
  Given the Developer is typing into "lead"
  When they press ctrl+g and then alt+0
  Then the pop-up titled "Agents" opens

Scenario: Another pop-up is open
  Given the Command Palette is open
  When the Developer presses alt+0
  Then the Command Palette stays open and no agent list appears

Scenario: A pop-up of the page is open
  Given the Review page shows its list of worktrees to choose from
  When the Developer presses alt+0
  Then that list stays open and no agent list appears

Scenario: Open from another page
  Given the Review page is shown and nothing is being typed there
  When the Developer opens the Agent Switcher and chooses "core"
  Then the Agents Page is shown with "core" focused

Scenario: Open from the Command Palette
  When the Developer runs "Switch agent" in the Command Palette
  Then the pop-up titled "Agents" opens

Scenario: Close without choosing
  Given the Agent Switcher is open with "web" highlighted
  When the Developer presses esc
  Then the pop-up closes and "lead" is still focused in its tile

Scenario: No agents
  Given the Current Project has no agents to show
  When the Developer opens the Agent Switcher
  Then it says "No agents"
```

### US-02 — See the team as a tree [priority: P0]
**As a** Developer, **I want** to see who started whom, **so that** I find the agent I mean.

```gherkin
Scenario: Agents are listed under the agent that started them
  When the Developer opens the Agent Switcher
  Then under "search" it lists lead, core, api, api-test, web, docs in this order
  And core, api, web and docs are drawn as branches of "lead"
  And "api-test" is drawn as a branch of "api"

Scenario: The shown Board comes first
  Given Board "release" was opened before Board "search"
  When the Developer opens the Agent Switcher while "search" is shown
  Then the agents of "search" are listed above those of "release"

Scenario: The starter works on another Board
  When the Developer opens the Agent Switcher
  Then "audit" is listed under "release" at the top level with "by lead" next to its name

Scenario: Where an agent is now
  When the Developer opens the Agent Switcher
  Then "lead" is marked "current", "core" is marked "on screen" and "web" has no such mark
  And every agent shows the same status word as its tile title would

Scenario: The starter is no longer listed
  Given "api" was stopped by "lead" and "api-test" still runs
  When the Developer opens the Agent Switcher
  Then "api-test" is drawn as a branch of "lead"

Scenario: More agents than rows
  Given a window of 80 × 24 and 25 agents
  When the Developer moves the highlight down to the last agent
  Then that agent is visible in the pop-up

Scenario: The team changes while the list is open
  Given the Agent Switcher is open with "web" highlighted
  When "lead" starts another agent "bench"
  Then "bench" appears in the list and the highlight stays on "web"
```

### US-03 — Find an agent by typing [priority: P1]
**As a** Developer, **I want** to type part of a name, **so that** I need not step through a long list.

```gherkin
Scenario: Filter by name
  Given the Agent Switcher is open
  When the Developer types "test"
  Then "api-test" is listed and highlighted
  And "lead" and "api", which it hangs from, stay visible in the muted colour
  And "web" is not listed

Scenario: The highlight skips agents that are only there for context
  Given the Developer typed "test" and only "api-test" matches
  When they press up
  Then "api-test" is still highlighted

Scenario: Filter by Board
  When the Developer types "release"
  Then pack, notes and audit are listed and no agent of "search" is

Scenario: Nothing matches
  When the Developer types "zzz" and presses enter
  Then the pop-up says "No matching agents" and stays open
```

### US-04 — Switch the focused tile to the chosen agent [priority: P0]
**As a** Developer, **I want** the chosen agent in the tile I am looking at, **so that** I decide what I see.

```gherkin
Scenario: The agent has no tile
  Given "lead" is focused
  When the Developer chooses "web"
  Then "web" fills the tile "lead" had and is focused
  And "lead" has no tile and goes on running

Scenario: The agent has a tile
  When the Developer chooses "core"
  Then "core" is focused and no tile changed its place

Scenario: A tile is zoomed
  Given "lead" is zoomed
  When the Developer chooses "web"
  Then "web" fills the whole page zoomed
  And after pressing z "web" has the tile "lead" had

Scenario: The agent is on another Board
  When the Developer chooses "audit"
  Then Board "release" is shown and "audit" is focused

Scenario: Typing starts only when asked
  When the Developer chooses "web" and then types "z"
  Then "web" does not receive the "z"
  And after pressing z again to restore, enter starts typing into "web"

Scenario: Going to an agent from the messages follows the same rule
  Given "core" is focused and a message was sent by "web"
  When the Developer goes to "web" from the messages
  Then "web" fills the tile "core" had and is focused

Scenario: The agent that was replaced is stopped
  Given the Developer chose "web" into the tile of "core"
  When "lead" stops "core"
  Then "web" still has a tile and is focused
  And pressing x stops "web" and no other agent

Scenario: A new agent starts while there is no room
  Given "api" is focused and every tile is taken
  When "core" starts "core-test"
  Then "api" still has a tile and is focused
```

### US-05 — Only tiles on the Agents Page [priority: P0]
**As a** Developer, **I want** the line of agent names gone, **so that** the page shows only what I can work with.

```gherkin
Scenario: Agents without a tile are not listed below the tiles
  Given "api-test", "web" and "docs" have no tile
  Then the tiles reach down to the bottom line
  And neither "web" nor "docs" is named on the Agents Page

Scenario: tab does not switch any more
  When the Developer presses tab and then enter while navigating
  Then the tiles stay as they are and typing goes to "lead"

Scenario: The key is shown
  When the Developer navigates on the Agents Page
  Then the bottom line shows "alt+0 agents", or "opt+0 agents" on a Mac
  And the list of all keys names it and no longer names "strip"
```

### US-06 — Tiles of stopped agents close by themselves [priority: P0]
**As a** Developer, **I want** tiles of agents that were stopped on purpose to go away, **so that** I need not clean up.

```gherkin
Scenario: An agent stops its Sub-agent
  Given "core" has a tile
  When "lead" stops "core"
  Then the tile of "core" closes without a key press
  And "core" is not listed in the Agent Switcher

Scenario: The Developer stops an agent with x
  Given "core" is focused
  When the Developer presses x
  Then "core" keeps its tile with its last screen, showing that it ended
  And the Agent Switcher lists it with the same status word

Scenario: Closing the tile of an agent the Developer stopped
  Given the Developer stopped "core" with x
  When they press x on its tile again
  Then the tile closes and "core" is no longer listed

Scenario: An agent ends by itself
  Given "core" is running
  When its program ends with code 3
  Then "core" keeps its tile showing "EXIT 3"

Scenario: The agent being typed into is stopped by another agent
  Given the Developer is typing into "core"
  When "lead" stops "core" and the Developer goes on typing "x" without a pause
  Then the tile of "core" closes, the typing ends and a message says so
  And no other agent is stopped

Scenario: Keys work again after a pause
  Given the agent the Developer was typing into was stopped by another agent
  When the Developer presses no key for one second and then presses alt+0
  Then the pop-up titled "Agents" opens

Scenario: The focused agent is stopped by another agent while the Developer navigates
  Given "core" is focused and nothing is being typed
  When "lead" stops "core" and the Developer presses x right after its tile closed
  Then no other agent is stopped
  And x works again once no key was pressed for one second

Scenario: The Board of a focused finished agent is closed from elsewhere
  Given "audit" on Board "release" ended by itself and its tile is focused
  When another agent closes Board "release" and the Developer presses x right after
  Then Board "search" is shown and no agent is stopped
  And x works again once no key was pressed for one second

Scenario: The stopped agent was zoomed
  Given "core" is zoomed
  When "lead" stops "core"
  Then the page shows the tiles of the other agents again
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - **Listed agents:** those the window would give a tile if there were room: every Board of the Current Project, without
    agents that had ended before the window opened, whose tile was closed, or that somebody else stopped.
  - **Tree:** an agent hangs from the closest agent above it that is listed on the same Board. When there is none, but one
    is listed on another Board, "by <name>" names the closest of those.
  - **Order:** the shown Board, then the others in the order of their tabs; within a Board the tree from top to bottom,
    agents started by the same agent in start order. A Board without listed agents is not named.
  - **Filter:** every typed word has to occur in the agent's name or its Board's name; upper and lower case are equal.
  - **Stopped by somebody else:** stopped by another agent, by closing its Board, from another window, the command line or
    a remote device. Agents that failed to start, ended by themselves or were cut off by a restart keep their tile.
  - **Stopped by the Developer in this window:** with `x` or "Stop agent" in the Command Palette. When the stop fails, the
    agent does not count as stopped by the Developer.
  - **The focused agent keeps its tile:** as long as it is listed on the shown Board, nothing but the Developer's own keys
    takes its tile away: not a new agent, not the end of the agent it replaced, not a smaller window. Another agent waits.
  - **Pause after the focused tile closed by itself:** whenever the focused tile closes and no key of the Developer in this
    window closed it, for whatever reason. The focus goes to another agent then, so no key does anything until one second
    passed without a key, whether the Developer was typing into the tile or navigating. A tile without the focus
    that closes holds nothing back. ctrl+c is held back too, because it may have been meant for the agent.
- **Edge Cases:**
  - The highlighted agent leaves the list: the highlight goes to the agent now at its place, or the last one.
  - The last agent of the page is stopped: the page says that there are no agents, as today.
  - An agent that gave its tile to a chosen one is stopped: the chosen one keeps a tile while it is focused.
  - A pop-up of a page (the worktrees of Review, the choice of Terminals) counts as an open pop-up for alt+0.

---

## 5. UI/UX Design & Interaction

- **Prototype:** `design/agent-switcher.html` (approved by the owner; open it in a browser, keys work).
- **Row, left to right:** highlight mark, branch lines, status dot, name, "by <name>" (muted); right: `current` / `on screen`, status word.
- **Keys in the pop-up:** `↑` `↓` select, `enter` go to agent, `esc` close; everything else is typed into the filter.
- **Empty states:** "No agents"; "No matching agents".

---

## 6. Non-Functional Requirements

- **Compatibility:** macOS (`opt+0`, also when the terminal types `º`), Linux and Windows (`alt+0`); windows from 60 × 15.
- **Security:** names from agents are shown without control characters, as everywhere else.
- **Analytics / Tracking:** none.

---

## 7. Dependencies & Risks

- **Known Risks:** the last screen of an agent that somebody else stopped can no longer be read in the window; accepted by
  the owner.

---

## 8. Appendix

- `BRIEF.md`, `design/agent-switcher.html`
