# AC Report — Boards

- **Implementation HEAD:** `6ed64c1` (docs: document Boards CLI commands and TUI key bindings)
- **Suite:** `test/acceptance/boards_test.go` (`TestBoards_US01` .. `TestBoards_US09`), one subtest per PRD scenario;
  Scenario Outlines run one nested subtest per Examples row.
- **Commands:**
  - `go test -tags acceptance ./test/acceptance/ -run 'TestBoards_' -count=1 -v`
  - `go test -tags acceptance ./test/acceptance/... -count=1 -v` (full suite)
- **Result:** Boards **50/50 scenarios pass** (66 test results counting the per-story parents and outline rows).
  Full acceptance suite **919/919 pass** (429 s, macOS).

The suite is black-box: it drives only the entry points in `ARCH.md` ("Public entry points for acceptance tests" and
§8 wire names) — `AgentService` Board RPCs, `OrchestratorService.SpawnAgent` / `ListAgents` with an Agent Token, the MCP
bridge (`cajex_spawn_agent`, `cajex_list_agents`), the CLI run by the Developer or by an agent's own program (so the
Daemon sees the agent as caller), and the window via `tui.New` in a `tea.Program`.

## Scenario → result

| Story | Scenario | Result |
| :--- | :--- | :--- |
| US-01 | A Project always has a Main Board | PASS |
| US-01 | Agents that existed before Boards are on Main | PASS |
| US-01 | A Root Agent started from the command line without a Board is on Main | PASS |
| US-01 | Boards belong to one Project | PASS |
| US-02 | Naming a Board that does not exist opens it (MCP `cajex_spawn_agent`) | PASS |
| US-02 | A teammate started without a Board joins the starter's Board | PASS |
| US-02 | Naming an existing Board joins it, whatever the letter case | PASS |
| US-02 | Naming Main puts the teammate on Main | PASS |
| US-02 | A queued teammate is already on its Board | PASS |
| US-02 | A Board name that cannot be used is refused — `a/b`, `a\b`, `.`, `..` | PASS (4/4) |
| US-02 | A blank Board name means the starter's Board | PASS |
| US-02 | Every agent can see each agent's Board (RPC + MCP `cajex_list_agents`) | PASS |
| US-03 | The Developer opens a Board from the command line | PASS |
| US-03 | Opening a Board whose name is taken is refused | PASS |
| US-03 | Opening a Board with a blank name is refused | PASS |
| US-03 | The Developer starts an agent on a Board from the command line | PASS |
| US-03 | Starting an agent on a Board that does not exist opens it | PASS |
| US-03 | The Developer opens a Board from the window | PASS |
| US-03 | An agent started from the Agents Page goes on the Board shown | PASS |
| US-03 | An agent may not open a Board on its own | PASS |
| US-04 | Tabs follow the order the Boards were opened, Main first | PASS |
| US-04 | A tab shows only its Board's agents, arranged as today | PASS |
| US-04 | A tab counts its Live Agents | PASS |
| US-04 | A tab warns when one of its agents is frozen or failed — frozen, exit ≠ 0, could not be started, interrupted by restart | PASS (4/4) |
| US-04 | A stopped agent is not a failure | PASS |
| US-04 | A Board whose agents have all ended is marked done and stays | PASS |
| US-04 | A Board with no agents is not marked done | PASS |
| US-04 | The window remembers nothing it would lose | PASS |
| US-04 | Boards survive a Daemon restart | PASS |
| US-05 | ] and [ go to the next and previous Board | PASS |
| US-05 | [ and ] stop at the ends | PASS |
| US-05 | Clicking a tab chooses it | PASS |
| US-05 | The Command Palette goes to a Board by name | PASS |
| US-05 | Going to an agent switches to its Board (Messages View `v`, `enter`) | PASS |
| US-06 | The Developer closes a Board from the window after confirming | PASS |
| US-06 | Declining the confirmation changes nothing | PASS |
| US-06 | Closing a Board whose agents have all ended stops nothing | PASS |
| US-06 | Closing a Board also cancels its queued agents | PASS |
| US-06 | Main cannot be closed | PASS |
| US-06 | The agents of a closed Board stay in the record | PASS |
| US-06 | When the Board shown is closed elsewhere, the page moves right, else left | PASS |
| US-07 | An agent closes a Board holding only agents it started | PASS |
| US-07 | The agent that started the lead may close the lead's Board | PASS |
| US-07 | An agent may not close a Board holding an agent it did not start | PASS |
| US-07 | An agent may not close Main | PASS |
| US-07 | Closing a Board that does not exist | PASS |
| US-08 | Sharing a Board gives no power over another agent | PASS |
| US-08 | One Board holds agents working in different places | PASS |
| US-09 | The run book names the Board at team start and closes it at wind-down | PASS |

## How some scenarios are set up

- **Before Boards existed** (US-01): a Daemon with a file database records the Project / agent, is stopped, and the
  record store is made to look like an older version (table `boards` dropped, column `agents.board_id` and its index
  dropped); the Daemon then starts on it again.
- **Could not be started** (US-04): an agent queued on the Board behind the Concurrency Cap; its program is made
  unstartable (the fake `claude` gets a missing interpreter) before the slot frees; the agent ends `start_failed`.
- **Interrupted by a Daemon restart** (US-04): the Daemon is killed (SIGKILL) and started again on the same database.
- **Warning colour** (US-04): the tab `search` must be rose or amber and differ from the colour of an idle tab `calm`;
  "a stopped agent is not a failure" asserts the two colours are equal.
- **Shown in the Tile Layout** (US-08): an agent that does not fit a tile is shown in the Overflow Strip, as today.

## Test-side fixes during this run (no production code touched)

Round 1 against `6ed64c1`, before the green run above:

1. `boards_test.go` — genuine test mistakes: the legacy-database helper passed a bare table name to the SQLite
   migrator (panic; now passes a model naming `agents`); root agents ran in an untracked sub-folder, so Sub-agent
   worktrees lacked it (`working directory does not exist`; the first root now runs in the Project folder); the MCP
   spawn used role `lead` (not a role); US-08 required a tile for an agent the Tile Layout correctly puts in the
   Overflow Strip.
2. `workspace_test.go` — 14 subtests of the earlier workspace-pages feature hard-coded the old Agents Page geometry. The
   Board tab row (ARCH §4: "height minus one row for the tab row"; PRD §5: layout *below* the tab row unchanged) moves
   the page down one row, so: tile top `Y` 1 → 2, page height `wsHeight-2` → `wsHeight-3`, agent terminal rows 42 → 41
   (resize case 36 → 35), the blank-column check starts at row 2, and the Agents Page key hints now include
   `[ ] board`. Expectations updated to the new spec; no behaviour expectation was loosened.

## Failures

None.
