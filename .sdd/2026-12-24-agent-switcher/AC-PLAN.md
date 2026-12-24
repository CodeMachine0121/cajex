# Acceptance Plan — Agent Switcher

- **Tests:** `test/acceptance/agent_switcher_test.go` (scenarios), `agent_switcher_rules_test.go` (rules of the PRD no scenario shows), `agent_switcher_harness_test.go` (team, stand-in program, reading the pop-up)
- **Run:** `go test -tags acceptance ./test/acceptance/ -run TestAgentSwitcher_ -timeout 15m`
- **Prepared at:** 69ad70e
- **Last verify:** 2026-12-25 at 0821dc2 — PASS, 37/37 scenarios and 19/19 further cases green, and the whole suite green twice; see `AC-REPORT.md`. The tests added after e8ce563 are not verified yet
- **In default test run:** no (build tag `acceptance`; `go test ./...` leaves them out. CI's acceptance job runs the whole tag, so this branch is not pushed before the feature is in)

First run on 2026-12-24 (macOS): 36 scenarios, all `e2e`: **36 red, 0 already green, 0 broken**. 18 further cases:
17 red, 1 already green. One changed older test is red as well.

| Scenario (from PRD) | Level | Expected outcome | Data (from Given) | Test | First run | Verify |
|---|---|---|---|---|---|---|
| Open while navigating | e2e | pop-up titled `Agents` (`find an agent`); highlight on lead, marked `current`; for ESC `0` and for kitty `CSI 48;3u` | lead focused | `agent_switcher_test.go` › `TestAgentSwitcher_US01_Open` | red | green |
| What a Mac terminal types for Option+0 | e2e | macOS: the pop-up opens. Linux: it does not, the next key still acts on the page, and alt+0 does open it | `º`; the real program `cajex tui` in a PTY | `agent_switcher_test.go` › `TestAgentSwitcher_US01_Open` | red | green |
| Typing goes on | e2e | lead receives bytes 1b 30 and what is typed next; no pop-up; companion: the key opens it after ctrl+g | typing into lead | `agent_switcher_test.go` › `TestAgentSwitcher_US01_Open` | red | green |
| Open after leaving the typing | e2e | the pop-up opens | typing into lead, ctrl+g | `agent_switcher_test.go` › `TestAgentSwitcher_US01_Open` | red | green |
| Another pop-up is open | e2e | the Command Palette stays and takes what is typed next; no agent list; companion: it opens once the palette is closed | Command Palette open | `agent_switcher_test.go` › `TestAgentSwitcher_US01_Open` | red | green |
| Open from another page | e2e | Agents Page shown, core focused | Review page | `agent_switcher_test.go` › `TestAgentSwitcher_US01_Open` | red | green |
| Open from the Command Palette | e2e | `Switch agent` opens the pop-up | — | `agent_switcher_test.go` › `TestAgentSwitcher_US01_Open` | red | green |
| Close without choosing | e2e | pop-up gone, lead focused, every tile where it was | web highlighted | `agent_switcher_test.go` › `TestAgentSwitcher_US01_Open` | red | green |
| No agents | e2e | `No agents` inside the pop-up | empty Board | `agent_switcher_test.go` › `TestAgentSwitcher_US01_Open` | red | green |
| Agents are listed under the agent that started them | e2e | lead, core, api, api-test, web, docs; branches none, `├`, `├`, `│ └`, `├`, `└` | the team | `agent_switcher_test.go` › `TestAgentSwitcher_US02_Tree` | red | green |
| The shown Board comes first | e2e | Boards search, release; lead above pack | release opened first | `agent_switcher_test.go` › `TestAgentSwitcher_US02_Tree` | red | green |
| The starter works on another Board | e2e | audit under release, no branch, `by lead`; notes is a branch of pack | Board release | `agent_switcher_test.go` › `TestAgentSwitcher_US02_Tree` | red | green |
| Where an agent is now | e2e | lead `current`, core and api `on screen`, the others nothing; status word as in the tile title (`EXIT 3` for api), `RUN` for the others | api ended with code 3 | `agent_switcher_test.go` › `TestAgentSwitcher_US02_Tree` | red | green |
| The starter is no longer listed | e2e | api not listed; api-test a branch, without `by`, below lead | lead stopped api | `agent_switcher_test.go` › `TestAgentSwitcher_US02_Tree` | red | green |
| More agents than rows | e2e | the last of 25 agents is highlighted and visible | 80 × 24, 25 agents | `agent_switcher_test.go` › `TestAgentSwitcher_US02_Tree` | red | green |
| The team changes while the list is open | e2e | bench is listed, web stays highlighted | lead starts bench | `agent_switcher_test.go` › `TestAgentSwitcher_US02_Tree` | red | green |
| Filter by name | e2e | lead, api (muted colour), api-test (highlighted, not muted), nothing else | `test` | `agent_switcher_test.go` › `TestAgentSwitcher_US03_Filter` | red | green |
| The highlight skips agents that are only there for context | e2e | after up, enter goes to api-test; companion: up does move the highlight without a filter | `test` | `agent_switcher_test.go` › `TestAgentSwitcher_US03_Filter` | red | green |
| Filter by Board | e2e | pack, notes, audit; only the Board release is named | `release` | `agent_switcher_test.go` › `TestAgentSwitcher_US03_Filter` | red | green |
| Nothing matches | e2e | `No matching agents`; still open and taking keys after enter | `zzz` | `agent_switcher_test.go` › `TestAgentSwitcher_US03_Filter` | red | green |
| The agent has no tile | e2e | web has exactly the place lead had and is focused; lead has no tile and runs | choose web | `agent_switcher_test.go` › `TestAgentSwitcher_US04_GoToAnAgent` | red | green |
| The agent has a tile | e2e | core focused, all three tiles where they were | choose core | `agent_switcher_test.go` › `TestAgentSwitcher_US04_GoToAnAgent` | red | green |
| A tile is zoomed | e2e | web fills the page, `ZOOMED`; after z it has the place lead had | lead zoomed | `agent_switcher_test.go` › `TestAgentSwitcher_US04_GoToAnAgent` | red | green |
| The agent is on another Board | e2e | audit focused, pack shown, lead not | Board release | `agent_switcher_test.go` › `TestAgentSwitcher_US04_GoToAnAgent` | red | green |
| Typing starts only when asked | e2e | z zooms the page; after z and enter web receives `k` and never received `z` | choose web | `agent_switcher_test.go` › `TestAgentSwitcher_US04_GoToAnAgent` | red | green |
| Going to an agent from the messages follows the same rule | e2e | web has the place core had and is focused; lead and api unmoved | core focused, message sent by web | `agent_switcher_test.go` › `TestAgentSwitcher_US04_GoToAnAgent` | red | green |
| Agents without a tile are not listed below the tiles | e2e | tiles end directly above the bottom line; web and docs are not named; no `+N more` | only lead, core, api have tiles | `agent_switcher_test.go` › `TestAgentSwitcher_US05_OnlyTiles` | red | green |
| tab does not switch any more | e2e | tiles unmoved, lead is typed into | tab, enter | `agent_switcher_test.go` › `TestAgentSwitcher_US05_OnlyTiles` | red | green |
| The key is shown | e2e | bottom line and key list show `opt+0 agents` on macOS, `alt+0 agents` elsewhere; no `strip`; at 160 and at 80 columns | the real program in a PTY | `agent_switcher_test.go` › `TestAgentSwitcher_US05_OnlyTiles` | red | green |
| An agent stops its Sub-agent | e2e | the tile closes without a key; core not listed | `cajex_stop_agent` by lead | `agent_switcher_test.go` › `TestAgentSwitcher_US06_StoppedAgents` | red | green |
| The Developer stops an agent with x | e2e | `○ core EXIT …`, same place, last screen; listed with the same status word; companion: the tile of api, stopped by lead, closes | core focused | `agent_switcher_test.go` › `TestAgentSwitcher_US06_StoppedAgents` | red | green |
| Closing the tile of an agent the Developer stopped | e2e | the tile closes, core not listed, nobody else stopped | x twice | `agent_switcher_test.go` › `TestAgentSwitcher_US06_StoppedAgents` | red | green |
| An agent ends by itself | e2e | `○ core EXIT 3` with its last screen; companion: as above | code 3 | `agent_switcher_test.go` › `TestAgentSwitcher_US06_StoppedAgents` | red | green |
| The agent being typed into is stopped by another agent | e2e | the tile closes, no `TYPING`, bottom line says `core ended`, all others run after 2 s more of typing | x every 50 ms | `agent_switcher_test.go` › `TestAgentSwitcher_US06_StoppedAgents` | red | green |
| Keys work again after a pause | e2e | the pop-up opens | 1.5 s without a key | `agent_switcher_test.go` › `TestAgentSwitcher_US06_StoppedAgents` | red | green |
| The stopped agent was zoomed | e2e | lead and api have tiles, no `ZOOMED` | core zoomed | `agent_switcher_test.go` › `TestAgentSwitcher_US06_StoppedAgents` | red | green |

**Why red.** The setup succeeds in every test (Daemon, team, window, tiles, focus); then the pop-up does not open, the
tile of a stopped agent stays, or the strip and its `tab` are still there. A test stops at its first missing outcome, so
later steps have not run yet. The code that reads the pop-up was tried on the approved prototype's own picture instead.

## Beyond the scenarios

| Case | Source in the PRD | Test | First run | Verify |
|---|---|---|---|---|
| Open from the Terminals page | US-01 (any page, ARCH §7) | `TestAgentSwitcher_US01_Open` | red | green |
| An agent that had ended before the window opened is not listed | §4 Listed agents | `TestAgentSwitcher_Rules_List` | red | green |
| The other Boards follow in the order of their tabs, and one without agents is not named | §4 Order | `TestAgentSwitcher_Rules_List` | red | green |
| An agent hangs from the closest listed agent above it on its own Board | §4 Tree | `TestAgentSwitcher_Rules_List` | red | green |
| by names the closest agent above that is still listed | §4 Tree | `TestAgentSwitcher_Rules_List` | red | green |
| Every typed word has to occur in the name or the Board, in upper or lower case | §4 Filter | `TestAgentSwitcher_Rules_List` | red | green |
| The highlighted agent leaves the list | §4 Edge Cases | `TestAgentSwitcher_Rules_List` | red | green |
| The smallest window | §6, 60 × 15 | `TestAgentSwitcher_Rules_List` | red | green |
| A name with control characters is shown as plain text | §6 Security | `TestAgentSwitcher_Rules_List` | red | green |
| Going to an agent from the messages keeps the page zoomed | §1 Changes | `TestAgentSwitcher_Rules_GoToAnAgent` | red | green |
| The layout forgets a swap when the agent brought in is stopped | §4 Edge Cases | `TestAgentSwitcher_Rules_GoToAnAgent` | red | green |
| Stopped on the command line | §4 Stopped by somebody else | `TestAgentSwitcher_Rules_StoppedAgents` | red | green |
| Stopped in another window | §4 Stopped by somebody else | `TestAgentSwitcher_Rules_StoppedAgents` | red | green |
| Stop agent in the Command Palette keeps the tile | §4 Stopped by the Developer | `TestAgentSwitcher_Rules_StoppedAgents` | red | green |
| An agent that failed to start keeps its tile | §4 Stopped by somebody else | `TestAgentSwitcher_Rules_StoppedAgents` | red | green |
| An agent cut off by a restart keeps its tile | §4 Stopped by somebody else | `TestAgentSwitcher_Rules_StoppedAgents` | already green — existing behavior | green |
| The last agent of the page is stopped | §4 Edge Cases | `TestAgentSwitcher_Rules_StoppedAgents` | red | green |
| No key does anything before the pause, not even ctrl+c | §4 Pause | `TestAgentSwitcher_Rules_StoppedAgents` | red | green |

**Already green.** An agent cut off by a restart keeps its tile today and has to go on doing so; kept as a guard.

## Not tested from outside

- *When the stop fails, the agent does not count as stopped by the Developer*: nothing outside the Daemon can make a stop
  fail; left to a unit test.
- *Stopped from a remote device*: the same request as from the command line; not tested a second time.
- *Stopped by closing its Board*: the tab goes with its tiles; covered by `TestBoards_US06_ClosingABoard`.

## Changed older tests

Only what the PRD's "Changes to Earlier Behavior" covers.

| Test | Change | Reason |
|---|---|---|
| `TestWorkspace_US04_TileLayout` › Swapping an agent in from the strip | removed | no strip, no `tab`; replaced by "The agent has no tile" |
| `TestWorkspace_US04_TileLayout` › A wide right half uses two columns | "more" is looked for on the whole page instead of in the strip's line | no strip; stricter than before |
| `TestWorkspace_US06_Typing` › The agent ends while the Developer is typing | the agent now ends by itself instead of being stopped by another client; the expectations are the same | an agent somebody else stopped has no tile any more |
| `TestBoards_US04_OneTabPerBoard` › A tab shows only its Board's agents, arranged as today | only the message naming the strip | no strip |
| `TestBoards_US08_ABoardOnlyGroups` › One Board holds agents working in different places | the 3 agents are looked for in the Agent Switcher under the Board; red until the feature is in | the third has no tile and was found in the strip |
| `strip()` in `workspace_test.go`, used by `review_test.go` | renamed `aboveBottom()` | there it reads the search line of the Review page |

## Decisions

The owner was not available; each is the recommended option.

- The existing suite is extended; every scenario is `e2e`, none is left to unit tests.
- The window is 160 × 36: there exactly lead, core and api have tiles, as in the PRD's common ground.
- What only a Mac shows is tested with the real program `cajex tui` in a PTY: the window the other tests open inside the
  test process does not know that it runs on a Mac (it shows `alt+1-3` there too).
- lead stops agents with the Agent Tool `cajex_stop_agent`, as a real agent does.
- That something stays or does not open is shown after a later, visible event, not after a fixed time. Fixed times are
  used only for the pause of one second.
- The hint is expected at 80 columns too (ARCH §10), not below.
- The order of an agent among its new siblings, once its starter is no longer listed, is not asserted.
- After the pause ctrl+c is expected to quit the window (`docs/tui.md`).

## Shared seed

- None: every test starts its own Daemon with an in-memory record store, a temporary home and a throw-away repository.

## Stand-ins

- Claude Code → a shell script that shows every byte it receives and ends with code 3 on request.

## Temporary connection change

- none

## Changes since prepared

Added on 2026-12-25 after a change of the PRD, approved by the lead. First run: both red, because the tile does not close.

| Scenario or rule (from PRD) | Level | Expected outcome | Data (from Given) | Test | First run | Verify |
|---|---|---|---|---|---|---|
| The focused agent is stopped by another agent while the Developer navigates | e2e | x right after the tile closed stops nobody; companion: after 1.5 s without a key x stops the agent that is focused now, and only that one | core focused, lead stops it | `agent_switcher_test.go` › `TestAgentSwitcher_US06_StoppedAgents` | red | green |
| A tile without the focus that closes holds no key back (§4 Pause) | e2e | z right after the tile of core closed zooms lead | lead focused, lead stops core | `agent_switcher_rules_test.go` › `TestAgentSwitcher_Rules_StoppedAgents` | red | green |

Changed on 2026-12-25 in 0821dc2, approved by the lead: each stand-in program is written once per test process and linked
into the folder of each test, because macOS checks every new program file at its first start. No expected outcome and no
time limit changed.

Added on 2026-12-25 after e8ce563 extended the PRD, requested by the lead: four scenarios (41 in all) and two further
cases (21 in all). First run at e8ce563: **6 red, 0 already green, 0 broken**.

| Scenario or rule (from PRD) | Level | Expected outcome | Data (from Given) | Test | First run | Verify |
|---|---|---|---|---|---|---|
| A pop-up of the page is open | e2e | alt+0 leaves the list open and it takes the next key (j moves its selection); no agent list; companion: alt+0 opens it once a worktree is chosen | Review page, nothing chosen yet | `agent_switcher_test.go` › `TestAgentSwitcher_US01_Open` | red | — |
| The agent that was replaced is stopped | e2e | web is `current` in the pop-up and focused in its tile after core left the list; x stops web and nobody else | web chosen into the tile of core, lead stops core | `agent_switcher_test.go` › `TestAgentSwitcher_US04_GoToAnAgent` | red | — |
| A new agent starts while there is no room | e2e | once core-test is listed, api is `current` and focused in its tile; still three tiles | api focused, three tiles, core starts core-test | `agent_switcher_test.go` › `TestAgentSwitcher_US04_GoToAnAgent` | red | — |
| The Board of a focused finished agent is closed from elsewhere | e2e | x right after the tile closed stops nobody; the tab of release is gone and lead has a tile; companion: after 1.5 s without a key x stops the focused agent, and only that one | audit alone on release ended with code 3, lead closes release | `agent_switcher_test.go` › `TestAgentSwitcher_US06_StoppedAgents` | red | — |
| The focused agent keeps its tile in a smaller window (§4) | e2e | fewer than three tiles, api focused; x stops api and nobody else | api focused, window from 160 to 100 columns | `agent_switcher_rules_test.go` › `TestAgentSwitcher_Rules_GoToAnAgent` | red | — |
| The choice of a new Terminal is open (§4 Edge Cases) | e2e | after alt+0, enter still belongs to the choice and opens a Terminal; no agent list; companion: alt+0 opens it after ctrl+g | Terminals page, ctrl+t | `agent_switcher_rules_test.go` › `TestAgentSwitcher_Rules_Open` | red | — |

Why they are red: alt+0 opens the Agent Switcher over the list of worktrees and over the choice of a Terminal; web and api
lose their tile, in the smaller window too; x stops lead right after the Board closed.

The setup of "Open from another page" changed with them: it chooses the worktree of core on the Review page first. That
page shows its list of worktrees as long as none is chosen, and alt+0 does nothing there now. Its expected outcome is the
same, and it is green.
