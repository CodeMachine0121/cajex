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

---

## Round 2 — Board close races and empty Boards

- **Implementation HEAD:** `a2be941` (after `1e05923` fix(agent): serialize Board start and close and harden Board
  closing; `a2be941` fix(tui): close Boards by identifier in confirmation overlay).
- **Spec change:** PRD commit `6c8186d` added three US-07 scenarios; their tests are new in `boards_test.go`.
- **Commands:**
  - `go test -tags acceptance ./test/acceptance/ -run 'TestBoards_' -count=1 -v`
  - `go test -tags acceptance ./test/acceptance/ -run 'TestBoards_US07_AgentsTidyUpTheirBoard/An_agent_being_started_while_its_Board_closes' -count=5 -v`
- **Result:** Boards **53/53 scenarios pass** (69 test results); the race scenario passed **5/5** runs.

| Story | Scenario | Result |
| :--- | :--- | :--- |
| US-07 | An agent may not close an empty Board | PASS |
| US-07 | No agent joins a Board once it is closed | PASS |
| US-07 | An agent being started while its Board closes does not survive the close | PASS (5/5) |
| US-01 .. US-09 | Every Round 1 scenario, re-run | PASS (50/50) |

How the new scenarios are driven:

- **Empty Board:** the Developer opens "release"; an agent's own program runs `cajex board close release` and is refused
  with the Agent Subtree refusal; "release" is still listed.
- **Closed Board:** boards-lead's program runs `cajex board close boards && cajex orchestrator spawn …` in one script,
  so the start comes after the close but before the lead is stopped; the start is refused with "board is closed" and
  no agent is recorded besides concierge and boards-lead.
- **Race:** four starts (two teammates of boards-lead without a Board, two of concierge naming "boards") are released at
  the same moment as a Developer `CloseBoard`. Each start must succeed, or be refused with "board is closed", or be
  refused because boards-lead's Agent Token ended with it. Afterwards no agent whose `board_id` is the closed Board's
  stays starting, running, frozen or queued (checked again 2 s later). A start naming "boards" after the close
  legitimately opens a new Board of that name, so the check is by Board identifier, not name.

Failures: none.

---

## Round 3 — full suite after the start-path fix

- **Implementation HEAD:** `9f7cd25` (fix(agent): roll back newly created Boards on failed start and register starting
  pid early). No test changed in this round.
- **Command:** `go test -tags acceptance ./test/acceptance/... -count=1 -v`
- **Result:** full acceptance suite **922/922 pass** (448 s, macOS); Boards **53/53 scenarios pass** (69 test results).

Failures: none.

---

## Round 4 — warnings and closed Boards after session resume

- **Implementation HEAD:** `43f2c57` (fix(agent): prevent resuming agents whose Board is closed).
- **Spec change:** PRD commit `844c489` renamed a US-04 warning row and added two scenarios; tests updated / added in
  `boards_test.go`.
- **Command:** `go test -tags acceptance ./test/acceptance/ -run 'TestBoards_' -count=1 -v`
- **Result:** Boards **54/55 scenarios pass**; **1 FAIL**.

| Story | Scenario | Result |
| :--- | :--- | :--- |
| US-04 | A tab warns … — row "was cut off when the Daemon crashed" (Daemon SIGKILL, then started again) | PASS |
| US-04 | An agent ended by a clean Daemon stop is not a failure | **FAIL** |
| US-07 | An agent of a closed Board cannot be resumed | PASS |
| US-01 .. US-09 | Every other scenario, re-run | PASS |

### Failure: US-04 "An agent ended by a clean Daemon stop is not a failure"

Setup: file record store; "search-lead" is the only agent of the Board "search"; the Developer runs
`cajex daemon stop`, then the Daemon is started again. Precondition holds: the agent's exit reason is
`EXIT_REASON_DAEMON_STOPPED`. The window then shows the tab "search" in the warning colour (rose), unlike an idle tab
"calm" (muted):

```
boards_test.go:770:
    Error:    Not equal:
              expected: "#94a3b8"   (colour of the idle tab "calm")
              actual  : "#f43f5e"   (colour of the tab "search": rose, the warning colour)
    Messages: search is not in the warning colour
```

PRD §4 says an agent ended by a clean Daemon stop is resumable and not a failure, so the tab summary must not count
exit reason `daemon_stopped` as a warning (only frozen, process exited with a non-zero code, `start_failed`, and a
crash cut-off).

How the other two are driven:

- **Cut off when the Daemon crashed:** the Daemon is killed (SIGKILL) and started again on the same database; the agent
  ends `interrupted_by_restart`; the tab "search" is in the warning colour.
- **Closed Board not resumable:** the session-resume rig (stand-in program that records each launch); "search-lead",
  spawned onto "search", ends by a clean Daemon stop and is resumable (precondition); the Developer closes "search";
  then `Agent.resumable` is false, `ResumeProject("shop")` lists it as `NOT_RESUMABLE` or not at all, and its program
  is not launched a second time.

### Round 4 re-run after the fix

- **Implementation HEAD:** `9323730` (fix(tui): do not warn on Board tabs for cleanly daemon-stopped agents).
- **Command:** `go test -tags acceptance ./test/acceptance/ -run 'TestBoards_US04_OneTabPerBoard/(An_agent_ended_by_a_clean_Daemon_stop_is_not_a_failure|A_tab_warns_when_one_of_its_agents_is_frozen_or_failed)' -count=1 -v`
- **Result:** both pass — "An agent ended by a clean Daemon stop is not a failure" PASS; the warning outline PASS 4/4
  (frozen, exit code ≠ 0, could not be started, cut off when the Daemon crashed). Boards now **55/55 scenarios pass**
  (the other 53 passed on `43f2c57`; this fix touches only the tab summary).
