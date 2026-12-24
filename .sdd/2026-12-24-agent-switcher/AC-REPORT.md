# Acceptance Report — Agent Switcher

- **Verified commit:** 52f80f5 on `feat/agent-switcher`, 2026-12-25, macOS (arm64)
- **This feature:** PASS — 41/41 scenarios, 21/21 further cases, 0 skipped
- **Whole acceptance suite:** PASS — one run, 199 of 199 test functions. An earlier run had one failure; its cause is
  repaired, see below.
- **Tests changed since prepared (69ad70e), all approved by the lead:** 5bc58fe (two tests added), 0821dc2 (how stand-in
  programs are written) and eb11cf0 (six tests added; "Open from another page" chooses a worktree first). No expected
  outcome and no time limit was changed or removed.
- **Not run:** Linux; `go vet` with GOOS=linux is clean. There, "What a Mac terminal types for Option+0" expects the other
  outcome.

## This feature

`go test -count=1 -v -tags acceptance ./test/acceptance/ -run TestAgentSwitcher_ -timeout 5m`

Run on its own at eb11cf0. At 52f80f5, which changes no test, the same tests passed as part of the whole suite.

| Scenario | Test | Result |
|---|---|---|
| Open while navigating | `TestAgentSwitcher_US01_Open` | pass |
| What a Mac terminal types for Option+0 | `TestAgentSwitcher_US01_Open` | pass |
| Typing goes on | `TestAgentSwitcher_US01_Open` | pass |
| Open after leaving the typing | `TestAgentSwitcher_US01_Open` | pass |
| Another pop-up is open | `TestAgentSwitcher_US01_Open` | pass |
| Open from another page | `TestAgentSwitcher_US01_Open` | pass |
| Open from the Command Palette | `TestAgentSwitcher_US01_Open` | pass |
| Close without choosing | `TestAgentSwitcher_US01_Open` | pass |
| No agents | `TestAgentSwitcher_US01_Open` | pass |
| Agents are listed under the agent that started them | `TestAgentSwitcher_US02_Tree` | pass |
| The shown Board comes first | `TestAgentSwitcher_US02_Tree` | pass |
| The starter works on another Board | `TestAgentSwitcher_US02_Tree` | pass |
| Where an agent is now | `TestAgentSwitcher_US02_Tree` | pass |
| The starter is no longer listed | `TestAgentSwitcher_US02_Tree` | pass |
| More agents than rows | `TestAgentSwitcher_US02_Tree` | pass |
| The team changes while the list is open | `TestAgentSwitcher_US02_Tree` | pass |
| Filter by name | `TestAgentSwitcher_US03_Filter` | pass |
| The highlight skips agents that are only there for context | `TestAgentSwitcher_US03_Filter` | pass |
| Filter by Board | `TestAgentSwitcher_US03_Filter` | pass |
| Nothing matches | `TestAgentSwitcher_US03_Filter` | pass |
| The agent has no tile | `TestAgentSwitcher_US04_GoToAnAgent` | pass |
| The agent has a tile | `TestAgentSwitcher_US04_GoToAnAgent` | pass |
| A tile is zoomed | `TestAgentSwitcher_US04_GoToAnAgent` | pass |
| The agent is on another Board | `TestAgentSwitcher_US04_GoToAnAgent` | pass |
| Typing starts only when asked | `TestAgentSwitcher_US04_GoToAnAgent` | pass |
| Going to an agent from the messages follows the same rule | `TestAgentSwitcher_US04_GoToAnAgent` | pass |
| Agents without a tile are not listed below the tiles | `TestAgentSwitcher_US05_OnlyTiles` | pass |
| tab does not switch any more | `TestAgentSwitcher_US05_OnlyTiles` | pass |
| The key is shown | `TestAgentSwitcher_US05_OnlyTiles` | pass |
| An agent stops its Sub-agent | `TestAgentSwitcher_US06_StoppedAgents` | pass |
| The Developer stops an agent with x | `TestAgentSwitcher_US06_StoppedAgents` | pass |
| Closing the tile of an agent the Developer stopped | `TestAgentSwitcher_US06_StoppedAgents` | pass |
| An agent ends by itself | `TestAgentSwitcher_US06_StoppedAgents` | pass |
| The agent being typed into is stopped by another agent | `TestAgentSwitcher_US06_StoppedAgents` | pass |
| Keys work again after a pause | `TestAgentSwitcher_US06_StoppedAgents` | pass |
| The stopped agent was zoomed | `TestAgentSwitcher_US06_StoppedAgents` | pass |
| The focused agent is stopped by another agent while the Developer navigates | `TestAgentSwitcher_US06_StoppedAgents` | pass |
| A pop-up of the page is open | `TestAgentSwitcher_US01_Open` | pass |
| The agent that was replaced is stopped | `TestAgentSwitcher_US04_GoToAnAgent` | pass |
| A new agent starts while there is no room | `TestAgentSwitcher_US04_GoToAnAgent` | pass |
| The Board of a focused finished agent is closed from elsewhere | `TestAgentSwitcher_US06_StoppedAgents` | pass |

| Further case | Test | Result |
|---|---|---|
| Open from the Terminals page | `TestAgentSwitcher_US01_Open` | pass |
| An agent that had ended before the window opened is not listed | `TestAgentSwitcher_Rules_List` | pass |
| The other Boards follow in the order of their tabs, and one without agents is not named | `TestAgentSwitcher_Rules_List` | pass |
| An agent hangs from the closest listed agent above it on its own Board | `TestAgentSwitcher_Rules_List` | pass |
| by names the closest agent above that is still listed | `TestAgentSwitcher_Rules_List` | pass |
| Every typed word has to occur in the name or the Board, in upper or lower case | `TestAgentSwitcher_Rules_List` | pass |
| The highlighted agent leaves the list | `TestAgentSwitcher_Rules_List` | pass |
| The smallest window | `TestAgentSwitcher_Rules_List` | pass |
| A name with control characters is shown as plain text | `TestAgentSwitcher_Rules_List` | pass |
| Going to an agent from the messages keeps the page zoomed | `TestAgentSwitcher_Rules_GoToAnAgent` | pass |
| The layout forgets a swap when the agent brought in is stopped | `TestAgentSwitcher_Rules_GoToAnAgent` | pass |
| Stopped on the command line | `TestAgentSwitcher_Rules_StoppedAgents` | pass |
| Stopped in another window | `TestAgentSwitcher_Rules_StoppedAgents` | pass |
| Stop agent in the Command Palette keeps the tile | `TestAgentSwitcher_Rules_StoppedAgents` | pass |
| An agent that failed to start keeps its tile | `TestAgentSwitcher_Rules_StoppedAgents` | pass |
| An agent cut off by a restart keeps its tile | `TestAgentSwitcher_Rules_StoppedAgents` | pass |
| The last agent of the page is stopped | `TestAgentSwitcher_Rules_StoppedAgents` | pass |
| No key does anything before the pause, not even ctrl+c | `TestAgentSwitcher_Rules_StoppedAgents` | pass |
| A tile without the focus that closes holds no key back | `TestAgentSwitcher_Rules_StoppedAgents` | pass |
| The focused agent keeps its tile in a smaller window | `TestAgentSwitcher_Rules_GoToAnAgent` | pass |
| The choice of a new Terminal is open | `TestAgentSwitcher_Rules_Open` | pass |

## Whole suite

`go run ./tools/testshards -tags acceptance ./test/acceptance`: six processes, each test function in exactly one
of them. The numbers add up to those in `test/acceptance`: 198, and 199 since eb11cf0.

| Run | Commit | Result | Slowest shard |
|---|---|---|---|
| Before the repair of the stand-ins | 5bc58fe | 197 passed, 1 failed | 3 min 42 s |
| First after that repair | 0821dc2 | 198 passed | 3 min 9 s |
| Second after that repair | 0821dc2 | 198 passed | 3 min 11 s |
| After the repair of the tiles | eb11cf0 | 199 passed | 2 min 41 s |
| **This verification** | 52f80f5 | **199 passed** | 2 min 41 s |

## The earlier failure

```
--- FAIL: TestWorkspace_US08_FinishedAgents (15.15s)
    --- FAIL: TestWorkspace_US08_FinishedAgents/An_agent_that_ends_with_code_0_keeps_its_tile (5.56s)
        workspace_test.go:1050: timed out after 5s waiting for the screen to show "all done"
```

The screen showed the tile of `u` as `RUN` with nothing in it. The step that failed is setup: the agent had not ended yet.

### Cause

The stand-in program had not begun to run. macOS checks a new program file at its first start, one after the other for the
whole machine. `newWsRig` wrote a new `claude` for every test, and six processes did so at once, so the start waited in a
queue, here for more than the 5 s the test allows.

Measured with a temporary test of the same steps (not in the repository), which notes when the agent printed the text and
when the window showed it:

| Situation | Agent printed after | Window showed it |
|---|---|---|
| 48 agents, 16 at a time, a new program file each | 0.3 to 1.5 s, many of them about 90 ms apart | at most 21 ms later, 48 of 48 |
| Many other new programs starting, new program file | not within 25 s, 6 of 6 | — |
| Many other new programs starting, program file started once before | 0.3 s, 6 of 6 | at most 11 ms later, 6 of 6 |

The window lost no output in any of the 54 runs in which the agent printed.

### Repair

0821dc2 writes each stand-in script to one file per test process and starts it once with `--version`, before a test waits
for it. Every test gets a hard link to that file in a folder of its own. Measured while many other new programs started:

| Program file | Start to end |
|---|---|
| New copy | 2.8 to 3.9 s, 6 of 6 |
| Hard link to a file that was started before | 12 to 15 ms, 6 of 6 |

In the first run after the repair the six processes wrote 17 to 43 such files each, 154 in all. 105
of them come from the agent team tests, whose script contains the folder of the test. The stand-in for Codex stays a new file per
test, because it is a compiled program that is told from others by its executable.
