# Test Plan — Agent Switcher

**Mode:** code-first
**Oracle:** expected outcomes are taken from `PRD.md` and `ARCH.md`, written before the code, and not changed to fit it.

Common ground as in the PRD: `search` with lead → core, api → api-test, web, docs; `release` with pack → notes, and audit
(started by lead). Tiles: lead, core, api; lead is focused.

| ID | Story | Case | Expected outcome | Status |
|---|---|---|---|---|
| T01 | US-01 | alt+0 while navigating, on each page | Pop-up "Agents"; the highlight is on lead, marked `current` | done |
| T02 | US-01 | `º` while navigating, on a Mac and elsewhere | Opens on a Mac; an ordinary key elsewhere | done |
| T03 | US-01 | alt+0 and `º` while typing | No pop-up; the agent receives the key | done |
| T04 | US-01 | ctrl+g, then alt+0 | The pop-up opens | done |
| T05 | US-01 | alt+0 while another pop-up is open | That pop-up stays; no agent list | done |
| T06 | US-01 | Choose core from the Review page | The Agents Page is shown, core is focused | done |
| T07 | US-01 | "Switch agent" in the Command Palette | The pop-up opens | done |
| T08 | US-01 | esc with web highlighted | The pop-up closes; lead is still focused in its tile | done |
| T09 | US-01 | No agents | "No agents"; enter keeps it open | done |
| T10 | US-02 | Order and branches | lead, core, api, api-test, web, docs; `├ ` core, `├ ` api, `│ └ ` api-test, `├ ` web, `└ ` docs; none at the top level | done |
| T11 | US-02 | `release` was opened first, `search` is shown | `search` is listed above `release` | done |
| T12 | US-02 | The starter is on another Board, itself or through an agent no longer listed | Top level, `by lead` | done |
| T13 | US-02 | Marks and status words | lead `current`, core `on screen`, web none; the word of the tile title | done |
| T14 | US-02 | api was stopped by lead, api-test runs | api-test is a branch of lead; api is not listed | done |
| T15 | US-02 | 80 × 24, 25 agents, highlight to the last; 60 × 15 likewise | The highlighted agent is visible, the pop-up fits the page | done |
| T16 | US-02 | bench starts while web is highlighted | bench is listed at once; the highlight stays on web | done |
| T17 | US-02 | The highlighted agent leaves, in the middle and at the end | The highlight goes to the agent now at its place, or to the last one | done |
| T18 | US-02 | A Board without listed agents | It is not named | done |
| T19 | US-03 | Type "test" | api-test highlighted; lead and api visible, muted; web not listed | done |
| T20 | US-03 | up and down with one match | The highlight stays on api-test | done |
| T21 | US-03 | Type "release"; "RELEASE pa" | pack, notes, audit; only pack | done |
| T22 | US-03 | Type "zzz", enter | "No matching agents"; stays open | done |
| T23 | US-03 | Paste a name | Filters as typing does | done |
| T24 | US-04 | Choose web (no tile), lead focused; core focused | web has the tile of the focused one and the focus; the other one waits, nothing is stopped | done |
| T25 | US-04 | Choose core (has a tile) | core is focused; no tile moved | done |
| T26 | US-04 | lead is zoomed, choose web | web is zoomed; after z it has the tile lead had | done |
| T27 | US-04 | Choose audit, also while lead is zoomed | `release` is shown, audit is focused; zoomed when lead was | done |
| T28 | US-04 | Type z after choosing web, z again, enter | web does not receive z; then typing goes to web | done |
| T29 | US-04 | Go to web from the messages with core focused | web has the tile of core and the focus | done |
| T30 | US-04 | Go from the messages to an agent that is not listed | Its Board is shown; the focus does not change | done |
| T31 | US-05 | Agents without a tile | The tiles end above the bottom line; the waiting ones are not named | done |
| T32 | US-05 | tab, then enter | Tiles unchanged; typing goes to lead | done |
| T33 | US-05 | Bottom line and key list | `alt+0 agents` / `opt+0 agents`, also at 80 columns; no "strip" | done |
| T34 | US-06 | Another agent stops core | The tile closes; core is not listed | done |
| T35 | US-06 | x, and "Stop agent", on core | The tile stays with its last screen, listed with the same word; x again closes it and it is not listed | done |
| T36 | US-06 | The stop fails, then another agent stops core | The reason is said; later the tile closes by itself | done |
| T37 | US-06 | The refresh with the stopped agent arrives before the answer to x | The tile stays | done |
| T38 | US-06 | core ends by itself with 3, fails to start, is cut off by a restart | The tile stays; `EXIT 3` | done |
| T39 | US-06 | Typing into core, lead stops it, "x" at once, also before anything else is handled | The tile closes, typing ends, "core ended"; nobody is stopped | done |
| T40 | US-06 | ctrl+c, q, alt+0 less than a second after the last key | Nothing happens; each key starts the second again | done |
| T41 | US-06 | One second without a key, then alt+0 | The pop-up opens | done |
| T42 | US-06 | core ends by itself while typed into | Typing ends; keys work at once | done |
| T43 | US-06 | core is zoomed and stopped by lead | The other tiles are shown again | done |
| T44 | US-06 | The last agent is stopped by somebody else | "No agents" on the page | done |
| T45 | US-04 | The agent brought in is stopped | The layout is the one without it | done |
| T46 | NFR | A name with control characters | Drawn without them | done |
| T47 | US-06 | core is focused, also zoomed, nothing is typed; lead stops core, "x" at once | Nobody is stopped; x works again after one second without a key | done |
| T48 | US-06 | A tile without the focus closes; the Developer closes a tile with x; another Board or page is on screen | No key is held back | done |
| T49 | US-01 | alt+0 while Review or Terminals shows a pop-up of its own; `º` on a Mac | That pop-up stays, no agent list; the bottom line does not offer the key | done |
| T50 | US-04 | web was chosen into the tile of core, lead stops core; navigating and typing | web keeps a tile and the focus; x stops web only; the typing goes on | done |
| T51 | US-04 | api is focused: core starts core-test; the window gets smaller | api keeps a tile and the focus | done |
| T52 | US-06 | audit ended by itself and is focused, its Board is closed from elsewhere, "x" at once | search is shown, nobody is stopped; x works after one second without a key | done |
| T53 | US-06 | The Developer closes a finished tile, zooms or changes the project | No key is held back | done |
| T54 | US-06 | The project shown is deleted from elsewhere | Keys are held back | done |
| T55 | US-04 | Going back and forth between two agents many times | The layout remembers no more than after one step | done |
