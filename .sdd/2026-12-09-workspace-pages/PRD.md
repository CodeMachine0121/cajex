# Product Requirements Document (PRD) — Workspace Pages and the Agents Page

**Status:** Finalized (autonomous run; decisions in `BRIEF.md`, assumptions under its **Assumptions** heading)

> **Superseded in part (2026-12-10):** later changes: real text cursor, Option+1-3 and tab clicks (PR #13), Shift+Enter newline (PR #14), mouse wheel (PR #16), text selection (PR #19). The terminal emulator module is renamed from `charmbracelet/x/vt` to `charm.land/cvt` (PR #22, same API). Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (the Terminals page and the Review page will be added into this window later)
**Approved look:** `design/p1-normal.png`, `design/p2-zoom-typing.png`, `design/p3-overflow.png`,
`design/p4-two-roots.png`, `design/p6-exited.png` — layout, wording and colours of every screen below follow them.

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** The three-column window made the Developer pick an agent from a list to see one small preview,
  a key meant for one column worked in another (adding a project fired while the agent list had focus), and after
  attaching to an agent the Developer got stuck: the leave key stopped working once the agent switched the terminal into
  its enhanced keyboard mode. Agents' screens also rendered badly because their terminal size never matched what the
  window showed.
- **Expected Outcome:**
  - The window opens on the Agents page, where every agent of the current project is live in its own tile, arranged by
    who started whom, without the Developer arranging anything.
  - The Developer types into any agent from its tile and always gets back with ctrl+g or ctrl+], whatever keyboard mode
    the agent chose. `cajex attach` leaves reliably the same way.
  - Every key acts only where the focus is; the bottom line always lists exactly the keys that work right now.
  - Every agent's screen is drawn at the size of its tile, so it renders correctly.
  - A page frame (Agents · Terminals · Review) that later features fill without touching the Agents page.
- **Out of Scope:** the content of the Terminals page and of the Review page; mouse support; changing what agents can
  do (spawning, messages, guardrails); remembering closed tiles or layouts across window restarts; scrolling back through an agent's
  earlier screens.

---

## 2. User Personas

- **Primary Role(s):** The Developer (single user, owner of the machine).
- **Usage Context:** A terminal on the Developer's macOS machine (Linux best-effort), typically 160 columns × 46 rows,
  at least 80 × 24, with Claude Code agents that switch the terminal's keyboard mode.

---

## 3. User Stories & Acceptance Criteria

All scenarios observe what the window shows in a 160-column × 46-row terminal unless stated. "Shows" means visible
within 5 seconds. The top bar is the first line, the bottom line is the last line, the page is everything between.

### US-01 — The window frame: top bar, pages and bottom line [P0]
**As a** Developer, **I want** one top bar telling me the project, the page and the Daemon's state, and pages I can
switch with one key, **so that** I always know where I am.

```gherkin
Scenario: The window opens on the Agents page
  Given project "alpha" is open with 1 running agent
  When the Developer opens the window
  Then the top bar shows "cajex", "alpha ▾", "1 Agents", "2 Terminals", "3 Review" with "1 Agents" highlighted
  And the top bar shows "● daemon · 1 live"

Scenario: alt+2 and alt+3 show pages that are not available yet
  Given the window shows the Agents page
  When the Developer presses alt+2
  Then the page says "Terminals is not available yet" and "2 Terminals" is highlighted
  When the Developer presses alt+3
  Then the page says "Review is not available yet" and "3 Review" is highlighted
  When the Developer presses alt+1
  Then the Agents page shows again with its tiles

Scenario: The running count counts only the current project's live agents
  Given project "alpha" has 2 running agents and 1 agent that ended while the window was open
  When the window shows project "alpha"
  Then the top bar shows "2 live"
```

### US-02 — Keys act only on what has focus [P0]
**As a** Developer, **I want** a key to act only on the place that has focus, **so that** nothing happens behind my back.

```gherkin
Scenario: A key that belongs elsewhere does nothing on the Agents page
  Given the Agents page with a tile focused, not typing
  When the Developer presses "a"
  Then no add-project form opens and nothing else changes

Scenario: Adding a project is offered from the command palette
  Given any page, not typing
  When the Developer presses ctrl+k and chooses "Add project"
  Then the add-project form opens with the fields "Folder" and "Name"

Scenario: While typing, the window's keys go to the agent
  Given the Developer is typing into agent "x"
  When the Developer types "q" and "a"
  Then agent "x" receives "q" and "a"
  And the window is still open and no form opened

Scenario: Page keys still work while typing
  Given the Developer is typing into agent "x"
  When the Developer presses alt+2
  Then the Terminals page shows
  And agent "x" is still running

Scenario: The full key list of the current page
  Given the Agents page, not typing
  When the Developer presses "?"
  Then a key list shows the Agents page keys (enter type, z zoom, x stop, s start, d review changes, f freeze project,
       F freeze all, v messages, move keys) and the global keys (ctrl+k, ctrl+p, alt+1-3, ?, q)

Scenario: The bottom line follows the focus
  Given the Agents page with a running agent's tile focused
  Then the bottom line shows "enter type · z zoom · d review changes · x stop · ←↑↓→ move · ctrl+p projects ·
       ctrl+k commands · alt+1-3 pages"
  When the Developer presses ctrl+p
  Then the bottom line shows the project switcher's keys ("enter choose", "esc close") and no Agents page key
```

### US-03 — Everything is scoped to the current project [P0]
**As a** Developer, **I want** the window to show one project at a time and switch projects from the top bar, **so that**
projects never mix.

```gherkin
Scenario: Only the current project's agents have tiles
  Given project "alpha" has 3 running agents and project "beta" has 1 running agent
  When the current project is "alpha"
  Then the Agents page shows exactly 3 tiles, all of "alpha"'s agents, and no agent of "beta"

Scenario: Switching project from the project switcher
  Given the current project is "alpha" and "beta" has 1 running agent "b1"
  When the Developer presses ctrl+p, types "be" and presses enter
  Then the top bar shows "beta ▾" and the Agents page shows the tile of "b1" only

Scenario: Choosing a closed project opens it
  Given project "gamma" is registered and closed
  When the Developer chooses "gamma" in the project switcher
  Then "gamma" is open and the top bar shows "gamma ▾"

Scenario: A project without agents
  Given project "beta" is open and has no agents
  When "beta" becomes the current project
  Then the Agents page says "No agents" and "press s to start one"

Scenario: Adding a project from the project switcher
  Given the project switcher is open
  When the Developer chooses "Add project"
  Then the add-project form opens
```

### US-04 — Tiles arrange themselves by who started whom [P0]
**As a** Developer, **I want** every agent of the project shown live and arranged by hierarchy, **so that** I see the
whole team working without arranging anything.

```gherkin
Scenario: A single root agent fills the page
  Given the current project has one running root agent "r" and no other agent
  Then the tile of "r" fills the page, labelled "root"

Scenario: A root agent and the two agents it started
  Given root agent "r" started agents "a" and then "b"
  Then the tile of "r" takes the left half of the page
  And the tile of "a" is above the tile of "b" in the right half

Scenario: A newly started agent appears by itself
  Given the tiles of root agent "r" and of agent "a" it started are shown
  When "r" starts agent "c"
  Then the tile of "c" appears without any key press
  And "a" and "c" share the right half, "a" above "c"

Scenario: Agents that do not fit wait in the strip
  Given the page is 160 columns wide and root agent "r" started 4 agents "a1", "a2", "a3", "a4" in that order
  Then "a1", "a2" and "a3" have tiles stacked in the right half, each at least 12 rows tall
  And the line above the bottom line shows "+1 more" followed by a card with "a4" and its status

Scenario: A wide right half uses two columns
  Given the window is 260 columns × 46 rows and root agent "r" started 4 agents
  Then the right half shows the 4 agents in two columns and the strip is not shown

Scenario: Two root agents form two groups side by side
  Given root agent "r1" started "a" and root agent "r2" started "b"
  Then the page is split into a left group and a right group
  And the left group shows "r1" on top and "a" below, the right group "r2" on top and "b" below
  And both "r1" and "r2" are labelled "root"

Scenario: Swapping an agent in from the strip
  Given the strip holds agent "a4" and the tile of "a1" is focused
  When the Developer presses tab until the "a4" card is highlighted and presses enter
  Then "a4" has the tile where "a1" was and is focused
  And the strip shows a card for "a1" instead of "a4"
```

### US-05 — Zoom one agent [P1]
**As a** Developer, **I want** to make one agent's tile fill the page and restore the layout with the same key, **so
that** I can read a busy agent comfortably.

```gherkin
Scenario: Zooming the focused tile
  Given 3 agents have tiles and the tile of "a" is focused
  When the Developer presses "z"
  Then the tile of "a" fills the page and no other tile is shown
  And its border says "ZOOMED · 2 more agents · z to restore"

Scenario: Restoring the layout
  Given the tile of "a" is zoomed
  When the Developer presses "z"
  Then the 3 tiles show again and the tile of "a" is focused
```

### US-06 — Type into an agent and always be able to leave [P0]
**As a** Developer, **I want** to type into an agent right in its tile and leave with one key whatever the agent did to
the keyboard mode, **so that** I never get stuck.

```gherkin
Scenario: Starting to type into an agent
  Given the tile of running agent "x" is focused
  When the Developer presses enter
  Then the title of "x" shows "TYPING · ctrl+g to leave"
  And the bottom line shows "Every key goes to x. ctrl+g back to Cajex"
  When the Developer types "hello" and presses enter
  Then agent "x" receives "hello" followed by enter and its tile shows what it printed in answer

Scenario: Leaving with ctrl+g
  Given the Developer is typing into agent "x"
  When the Developer presses ctrl+g
  Then the title of "x" no longer shows "TYPING" and the Agents page keys work again
  And agent "x" is still running

Scenario Outline: Leaving works in every keyboard encoding
  Given the Developer is typing into agent "x"
  And agent "x" has switched its terminal into its enhanced keyboard mode
  When the Developer's terminal sends <key> as <encoding>
  Then the window is back to navigating and agent "x" is still running
  And agent "x" did not receive the leave key

  Examples:
    | key    | encoding                              |
    | ctrl+g | the plain control character           |
    | ctrl+g | the kitty keyboard protocol form      |
    | ctrl+g | the xterm modifyOtherKeys form        |
    | ctrl+] | the plain control character           |
    | ctrl+] | the kitty keyboard protocol form      |
    | ctrl+] | the xterm modifyOtherKeys form        |

Scenario: The agent ends while the Developer is typing
  Given the Developer is typing into agent "x"
  When agent "x" ends
  Then the window is back to navigating
  And the bottom line says "x ended"

Scenario: Typing into an agent that has ended is refused
  Given the tile of agent "u" that ended is focused
  When the Developer presses enter
  Then the bottom line says "u has ended" and the title shows no "TYPING"
```

### US-07 — An agent's screen has the size of its tile [P0]
**As a** Developer, **I want** each agent to draw for exactly the space its tile has, **so that** its screen renders
correctly.

```gherkin
Scenario: A single agent gets the whole page's size
  Given the window is 160 × 46 and the current project has one running root agent "r"
  Then agent "r"'s terminal is 158 columns × 42 rows

Scenario: Agents side by side get half the width
  Given the window is 160 × 46 and root agent "r" started agent "a"
  Then agent "r"'s terminal is 78 columns × 42 rows
  And agent "a"'s terminal is 77 columns × 42 rows
  And one blank column separates the two tiles

Scenario: A zoomed agent gets the zoomed size and gets its tile size back
  Given the window is 160 × 46 and root agent "r" started agents "a" and "b"
  When the Developer focuses "a" and presses "z"
  Then agent "a"'s terminal is 158 columns × 42 rows
  When the Developer presses "z" again
  Then agent "a"'s terminal is 77 columns × 20 rows

Scenario: Resizing the window resizes the agents
  Given the current project has one running root agent "r"
  When the window becomes 120 × 40
  Then agent "r"'s terminal is 118 columns × 36 rows
```

### US-08 — Finished agents stay until closed [P0]
**As a** Developer, **I want** an ended agent's last screen to stay until I close it, **so that** I can read how it
finished.

```gherkin
Scenario: An agent that ends with code 0 keeps its tile
  Given agent "u" has a tile and prints "all done"
  When "u" ends with code 0
  Then the tile of "u" is still shown, dimmed, with "○ u EXIT 0" in its title and "all done" on its screen

Scenario: A failing exit code is shown in rose
  Given agent "u" has a tile
  When "u" ends with code 1
  Then the title of "u" shows "EXIT 1" in rose

Scenario: Closing a finished tile
  Given the tile of ended agent "u" is focused next to the tile of root agent "r"
  When the Developer presses "x"
  Then the tile of "u" is gone and the tile of "r" fills the page

Scenario: Stopping a running agent first
  Given the tile of running agent "a" is focused
  When the Developer presses "x"
  Then agent "a" ends and its tile stays with "EXIT" in its title
```

### US-09 — Tile titles tell the work at a glance [P1]
**As a** Developer, **I want** each tile's title to say who the agent is, its state, its branch and how much it changed,
**so that** I can judge the work without opening it.

```gherkin
Scenario: An agent working in a worktree
  Given agent "auth-worker" works in a worktree on branch "cajex/auth-worker" whose work added 42 lines and
        removed none
  Then its title shows "● auth-worker RUN · cajex/auth-worker +42 −0"

Scenario: The counts include work that is not committed yet
  Given agent "auth-worker" committed a 3-line file "auth.txt" in its worktree
  And then changed its second line and added a fourth line without committing
  And created a 2-line file "notes.txt" without adding it
  Then its title shows "+6 −0": the same totals the Review page shows for range All

Scenario: A root agent working in the project folder
  Given root agent "r" works in the project folder, whose current branch is "main"
  Then its title shows "● r RUN · main" and the label "root", and no line counts
```

### US-10 — Start, stop and control agents from the Agents page [P1]
**As a** Developer, **I want** the agent actions I used before on the Agents page, **so that** nothing is lost.

```gherkin
Scenario: Starting a new root agent
  Given the current project "alpha" is open
  When the Developer presses "s", sets Program to a program that prints "ready" and presses enter
  Then a new tile labelled "root" appears showing "ready"

Scenario: Starting an agent in a closed project is refused
  Given the current project "gamma" is closed
  When the Developer presses "s"
  Then the bottom line says "open the project first" and no form opens

Scenario: Reviewing an agent's worktree
  Given the tile of agent "a" working in a worktree is focused
  When the Developer presses "d"
  Then the Review page shows, saying "Review is not available yet"

Scenario: Reviewing an agent without a worktree
  Given the tile of root agent "r" working in the project folder is focused
  When the Developer presses "d"
  Then the bottom line says "r has no worktree to review" and the Agents page stays
```

### US-11 — Daemon-away screen and guardrail views keep working [P0]
**As a** Developer, **I want** the Daemon-away screen, the kill switch, messages and the rate-limit warning in the new
window, **so that** nothing I relied on is lost.

```gherkin
Scenario: Opening the window without a Daemon
  Given no Daemon is running
  When the Developer opens the window
  Then the window shows "Cannot reach the Cajex daemon", where it looked for the Daemon, and "start it with:  cajex daemon"

Scenario: The window recovers when the Daemon starts
  Given the window shows "Cannot reach the Cajex daemon"
  When the Daemon starts
  Then the Agents page shows with the top bar

Scenario: The Daemon stops while the window is in use
  Given the window shows the Agents page
  When the Daemon stops
  Then the window shows "Cannot reach the Cajex daemon"

Scenario: Freezing the current project
  Given the current project "alpha" has running agent "a"
  When the Developer presses "f"
  Then the top bar shows "‖ frozen" after "alpha" and the title of "a" shows "FROZEN"
  When the Developer presses "f" again
  Then "‖ frozen" is gone and the title of "a" shows "RUN"

Scenario: Freezing all projects
  Given projects "alpha" and "beta" each have a running agent
  When the Developer presses "F"
  Then the bottom line says "✓ froze all projects" and both projects are frozen

Scenario: Viewing the project's messages
  Given agent "a" of the current project sent "use JWT" to agent "b"
  When the Developer presses "v"
  Then a messages panel titled "Messages · alpha · 1" shows "a → b" and "use JWT"
  When the Developer presses esc
  Then the panel closes and the tiles show again

Scenario: A rate-limit warning shows and can be cleared
  Given the current project's agents hit the message rate limit with 2 messages refused
  Then the top bar shows "! rate limit hit (2 refused) · c clear"
  When the Developer presses "c"
  Then the warning is gone from the top bar

Scenario: A queued agent
  Given agent "q" of the current project waits first in the spawn queue
  Then the tile or strip card of "q" shows "QUEUE #1"
```

### US-12 — Leaving `cajex attach` always works [P0]
**As a** Developer, **I want** ctrl+] to leave `cajex attach` even after the agent changed the keyboard mode, **so that**
I never get stuck in the full-screen attach either.

```gherkin
Scenario Outline: ctrl+] leaves attach in every keyboard encoding
  Given the Developer is attached to running agent "x" with "cajex attach"
  And agent "x" has switched the terminal into its enhanced keyboard mode
  When the Developer's terminal sends ctrl+] as <encoding>
  Then attach ends saying agent "x" keeps running
  And agent "x" is still running and did not receive the leave key

  Examples:
    | encoding                          |
    | the plain control character       |
    | the kitty keyboard protocol form  |
    | the xterm modifyOtherKeys form    |

Scenario: The leave key arriving in two parts still leaves
  Given the Developer is attached to running agent "x"
  When the Developer presses ctrl+] and the terminal delivers its kitty keyboard protocol form in two parts
  Then attach ends saying agent "x" keeps running

Scenario: The terminal's keyboard mode is reset on leaving
  Given the Developer is attached to agent "x" and "x" switched the terminal into its enhanced keyboard mode
  When the Developer leaves with ctrl+]
  Then the terminal is told to return to its plain keyboard mode

Scenario: Other keys still reach the agent
  Given the Developer is attached to running agent "x"
  When the Developer types "hi" and the kitty form of shift+a
  Then agent "x" receives "hi" and the kitty form of shift+a unchanged
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - **Focus decides who gets a key.** Exactly one place has focus: the Agents page (navigating), an agent (typing), the
    strip, the command palette, the project switcher, a form, the key list or the messages panel. A key is handled by the
    place with focus; global keys (ctrl+k, ctrl+p, `?`, `q`, alt+1-3) only when no text field or agent has focus, except
    alt+1-3, which works everywhere, and the leave keys, which work while typing.
  - **Leave keys:** ctrl+g and ctrl+] leave typing in every encoding a terminal may send them in; they never reach the
    agent. Every other key while typing goes to the agent in the plain (legacy) key encoding, honouring the agent's own cursor-key and bracketed-paste modes; enhanced keyboard encodings toward the agent are not provided.
  - **Names are shown as plain text:** an agent or project name containing control characters is shown with them removed, so a name can never act on the Developer's terminal.
  - **Layout:** groups = root agents in start order, side by side, equal width, with one blank column between any two
    tiles side by side (tiles above one another touch). One group: root on the left half,
    the agents it (or its agents) started in the right half, stacked in start order, in two columns when the right half
    is at least 120 columns wide and they do not all fit stacked. Several groups: root on the top half of its group, its
    agents share the bottom half the same way. A tile is at least 60 columns × 12 rows (except a lone first root);
    agents without room wait in the strip, in start order. An agent whose tile was closed is not shown; agents it
    started attach to the closest ancestor still shown, else form their own group.
  - **Swaps** survive refreshes until one of the two agents is gone.
  - **Focus stays on the same agent** across refreshes and re-layouts; if it is gone, focus goes to the first tile.
  - **Terminal size:** each agent in a tile is resized to the inside of its tile when the layout, zoom or window size
    changes; never resized when the size did not change.
  - **Finished tiles:** see BRIEF Assumption 1; a tile never disappears unless the Developer closes it.
  - **Counts** refresh every 5 s, agents and states every 1 s; screens are live.
- **Edge Cases:**
  - Daemon goes away → Daemon-away screen, retries every 2 s, everything back on recovery (typing ends).
  - An agent's screen stream breaks while it still runs → the window reconnects to it on the next refresh.
  - The current project is removed → the first project becomes current.
  - A refused action (Daemon's reason) → `✗ <reason>` in rose on the bottom line for 5 s.
  - Feedback messages are shown as plain text on one line: control characters and escape sequences in them (for
    example a conflicting file name from git, or an error text from the Daemon, carrying a clipboard write) are
    removed, so feedback can never act on the Developer's terminal.

---

## 5. UI/UX Design & Interaction

- **Prototype:** the five approved mock-ups in `design/`. Colours: amber focus/attention, emerald running, rose errors,
  cyan information, slate structure.
- **Top bar:** `cajex  <project> ▾ [‖ frozen]   1 Agents  2 Terminals  3 Review   [! rate limit hit (n refused) · c clear]
  ● daemon · N live`.
- **Tile:** rounded-free single-line border; focused tile amber, others slate; title left `● name STATUS · branch +a −r`,
  right `root` for roots; typing → amber `TYPING · ctrl+g to leave` badge at the right of the title; zoomed → bottom
  border `ZOOMED · N more agents · z to restore`; finished → dimmed screen, `○` dot, `EXIT n`, bottom border `x close`
  when focused.
- **Strip:** one line above the bottom line: amber `+N more`, then `[ ● name STATUS ]` cards, right-aligned muted
  `tab to cycle · enter to swap in`; the highlighted card in amber.
- **Bottom line:** key hints of the focused place + global ones; feedback message first when present.
- **Overlays:** command palette (as before), project switcher (title `Projects`, filter input, `●`/`○` open marker,
  current project marked, last row `+ Add project`), key list (`?`), messages panel, forms.
- **Empty states:** `No agents` / `press s to start one`; closed project: `alpha is closed` / `press ctrl+p and choose it to
  open it`; no projects: `No projects` / `press ctrl+p to add one`; pages not built yet: `<Page> is not available yet`.

---

## 6. Non-Functional Requirements

- **Performance:** keys answer at once; the Daemon is asked for agents at most once a second and for counts at most
  once every 5 s; 6 live agents plus ended tiles stay smooth.
- **Security:** the window stays a client of the Daemon over its owner-only socket; text an agent prints can never
  repaint anything outside its tile.
- **Compatibility:** terminals with and without the kitty keyboard protocol or modifyOtherKeys; 80 × 24 minimum.

---

## 7. Dependencies & Risks

- **Dependencies:** existing Daemon services (projects, agents incl. input, resize and output, worktrees incl. Diff
  Summary, messages, freeze). The Daemon additionally tells each project folder's current branch.
- **Risks:** two windows on one agent fight over its size (last wins); counts show saved work only until the Review
  feature lands (BRIEF Assumption 2).

---

## 8. Appendix

- `BRIEF.md` (requirements, examples, assumptions), `design/*.png`.
- Previous window: `.sdd/2026-12-09-tui/` (PRD, DESIGN), guardrail views: `.sdd/2026-12-09-guardrails/PRD.md`.
