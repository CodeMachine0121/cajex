# Review Report — Agent Switcher

Rules: .sdd/REVIEW.md (last updated 2026-12-10)
Design: ARCH.md
Base branch: main

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — BLOCKED

- Date: 2026-12-25
- Reviewer: Claude Opus 5.5 (Anthropic) — fresh context: yes; the code was written by Claude Opus 5.6
- Reviewed: `8c6082a..906350a` · working tree clean
- Files reviewed: 77 (ignored: 10 under `.sdd/`); production code: 25 files under `tui/`; no Sensitive path touched
- Scanners: `sec_scan.py` default set (no SARIF scanner configured or found, 0 candidates) · `gosec` ran but could not
  type-check the changed files (its export-data reader is older than the Go toolchain); its 3 hits are in
  `tui/tuitest/golden.go`, a test helper this diff does not change · KEV data: 2026-12-24
- Checks run: `go build ./...`, `go vet ./tui/...`, `golangci-lint run ./tui/...` (0 issues), `go run ./tools/singleuse`
  (clean), `go test -count=1 ./tui/...` (all green). The acceptance suite was not run (another agent ran it on this
  machine). Four temporary probe tests in `tui/` were run to prove or refute findings and removed again.
- Ceiling: no dependency scanner installed; gosec gave no usable result for the diff; outside-diff candidates: 0
- Actively exploited (KEV), anywhere in the repo: none

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Important | | `tui/agents/agents_page.go:147` (with `tui/agents/tile_layout.go:154-156`, `tui/agents/tile_focus.go:18-26`) | Window 122 × 32, team of the PRD (tiles for lead, core, api). The Developer focuses core and chooses web in the Agent Switcher: web takes core's tile, core waits. lead stops core, which has no tile and no focus. The refresh forgets the swap (core is gone), web goes back to waiting, `KeepIn` moves the focus to lead — and no pause begins, because the agent that lost its tile (web) was not stopped. An `x` the Developer presses at that moment, meant for web, **stops lead**. Proven with a temporary unit probe (`newSwitcherHarness`, `choose("core")`, `choose("web")`, `show(stoppedAgent(…, "core"))`, `press("x")` → `StopAgent(lead)`). While typing into web instead, the typing goes on into web, which has no tile any more ("Every key goes to web" with nothing to see). Same root cause, also proven by probes: (a) the focused agent had ended by itself on Board release and another agent closes release: the page shows search, `x` meant to close the finished tile stops lead; (b) a newly started agent that sorts earlier in the tree (core starts core-test while api is focused) pushes the focused agent off its tile, `x` stops lead — (b) and the jump of (a) predate this diff, but the rule "Pause after the focused tile closed by itself" (PRD §4) is the one this feature introduces. The pause is begun only for `IsStoppedByOthers(focus)`; it should begin whenever a refresh moves the focus off an agent that the Developer's own key did not remove (for instance: the focused agent before the refresh has no tile after it, and no key of this window closed it) | open |
| R1-2 | Nit | | `tui/key_scope.go:150-161` | The Review page with its worktree picker open (or the Terminals page with its chooser open) still counts as navigating, so `alt+0` (and `º` on a Mac) opens the Agent Switcher on top of that pop-up, while the PRD says "Another pop-up is open → no agent list appears". Proven with a probe: `press("alt+3")` → picker open, `press("alt+0")` → switcher open and picker still open. Choosing an agent then leaves the Review page, so nothing reaches a wrong agent; `ctrl+k` and `ctrl+p` already behave the same way, which is why this is a Nit | open |
| R1-3 | Nit | | `tui/agents/tile_layout.go:128` | Every `BringIn` of a waiting agent appends a swap; none is replaced or collapsed, and a swap is dropped only when one of its agents is gone. Going back and forth between web and docs 200 times with the Agent Switcher leaves 200 swaps that every refresh applies in turn. The result is still right (each swap renames the tile the previous one produced), but the list grows for the life of the window | open |

No security finding. The security pass checked: every name the pop-up draws (agent, Board, "by <name>") goes through
`DisplayName` (`terminaltext`); a name with `ESC[2J` and BEL and wide characters was drawn at 60 × 15, 30 × 8, 12 × 6,
4 × 3 and 1 × 1 without a panic and without control characters; the query is the Developer's own input through the
`textinput` sanitizer; no Daemon, protocol, store or Sensitive path is touched; no new dependency.

Checked without a finding (bugs and integration):

- Who counts as having stopped an agent: `x` and "Stop agent" remember the stop before the answer and forget it on
  `stopFailedMsg` (also after the 15 s timeout); another window, the command line, another agent and closing a Board
  count as somebody else; a Daemon restart (`interrupted_by_restart`, `daemon_stopped`), a failed start and an exit by
  itself keep the tile; a stopped agent cannot be resumed, so the remembered stop never applies to a later run.
- The pause: it begins inside the same refresh that closes the tile (`Broadcast` is synchronous), so a key queued right
  behind the snapshot is held; a held key restarts it; a pause begun while the page is hidden does not happen
  (`visible`), and a focus already moved by a hidden refresh does not begin a late one when the page is shown again.
- The pop-up while agents and Boards come and go: the highlight follows its agent by id, else takes the row now at its
  place, else the last one; an empty list shows "No agents" / "No matching agents"; `enter` with nothing highlighted
  stays open; going to an agent that is gone by then shows the page and changes nothing.
- The tree: an unknown parent ends the walk at the top level; a parent that left the list is skipped to the closest
  listed one, also across Boards for "by"; a parent cycle cannot come from the Daemon (an agent's starter exists before
  it), so the unbounded walk in `ClosestAmong` (moved, not new) is not reachable.
- Narrow and low windows: no panic down to 1 × 1; at 60 × 15 the rows and notes fit; the highlighted row stays visible
  when the list scrolls.
- Owner's code rules on the changed production code: `tools/singleuse` is clean and `exceptions.go` is unchanged; no
  function was found with more than five named steps beyond the existing shape of `AgentsPage.Show`; behaviour sits with
  its data (`parentsVo.ClosestAmong`, `AgentTreeDomain.Branches`, `branchLinesVo.Next`, `KeyPauseDomain`); names follow
  `naming.md` (`IsStoppedByOthers`, `RememberStop` / `ForgetStop`, `BringIn`, `ShownFirst`); comments are English, say
  what the code does not, and carry no history or requirement numbers.

### Spec gaps

- PRD §4 "Pause after the focused tile closed by itself" names no cause. The code reads it as "stopped by somebody else";
  R1-1 shows three other ways the focused tile goes without the Developer's key (a forgotten swap, a closed Board under
  a finished tile, a new agent that takes the place). State which of them hold keys back, as scenarios.
- US-01 "Another pop-up is open" names the Command Palette only; say whether a page's own pop-up (the Review page's
  worktree picker, the Terminals page's chooser) counts (R1-2).

## Round 2 — PASS

- Date: 2026-12-25
- Reviewer: Claude Opus 5.5 (Anthropic) — fresh context: yes; the fixes were written by Claude Opus 5.6
- Reviewed: `cc021f3..eb11cf0` · working tree clean
- Files reviewed: 31 (ignored: 6 under `.sdd/`): production code in `tui/agents/agents_page.go`, `shown_agents.go`,
  `tile_layout.go`, `tui/frame.go`, `tui/key_scope.go`, `tui/window/domain.go`; their unit tests; the stand-in harness in
  `test/acceptance/main_test.go` and the acceptance tests that use it
- Scanners: as in round 1 (no SARIF scanner; gosec unusable with this Go toolchain) · KEV data: 2026-12-24
- Checks run: `go build ./...`, `go vet` (also with `-tags acceptance`), `golangci-lint run` on `tui/` and on
  `test/acceptance` with the acceptance tag (0 issues), `go run ./tools/singleuse` (clean), `go test -count=1 ./tui/...`
  (all green). The acceptance suite was not run (ac-agent runs it at eb11cf0 elsewhere). A temporary property test in
  `tui/agents` was run and removed.
- Ceiling: as in round 1
- Actively exploited (KEV), anywhere in the repo: none

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R2-1 | Nit | | `tui/agents/tile_layout.go:166-193` | Owner's rule "at most five steps per function": `Arrange` now orders the agents, forgets a gone zoom, draws the zoomed page, places by tree, forgets chosen places that are gone or no longer needed, seats the chosen agents, keeps the focused agent, and remembers the tiles. That is eight named steps; the round-1 version had six. No wrong output. The choices (`chosen`, `lastTiles`, `chosenWith`) have their own state and could become a small object of their own that seats a tree layout, which would leave `Arrange` with the zoom and the tree | open |

No Important finding and no security finding. The diff adds no dependency and touches no Sensitive path. The stand-in
programs are shared read-only files linked into each test's folder, run once with `--version` (every stand-in script
answers that first) and written under `syscall.ForkLock`. A test that needs a broken program removes its own link
first (`breakStandIn`), so it cannot change the shared file.

What was tried and held:

- **The tile model** (`LayoutVo.Seat`, `TileLayoutDomain.Arrange` / `BringIn`). A temporary property test ran 3,000
  random sequences of 40 steps: agents added and removed with random starters, window sizes from 40 × 10 to 240 × 70,
  going to random agents, zoom on and off in between, and the focus moved to random tiles. After every `Arrange`, every
  agent was in exactly one place, a tile or the waiting list, with none lost and none twice. No tile was empty, the
  focused agent always had a tile, and a second `Arrange` with the same inputs gave the same layout. Reasoned through as
  well:
  - Two chosen agents keep their places.
  - A chosen agent that is gone frees its place for the tree's agent.
  - A chosen place beyond the tiles of a smaller window is kept and applies again when the window grows.
  - When the focused agent waits and another chosen agent holds its last place, the focus wins and the other one takes a
    free tile or waits.
  - With no tiles there is nothing waiting either, so `min(lastPlace, len-1)` is never reached with -1.
  - `chosenWith` keeps one place per agent, so the map is bounded by the number of agents (R1-3).
- **The pause** (`agents_page.go:110-119`). It begins when a refresh, while the page is visible, moves the focus off an
  agent. The lead's cases:
  - Switching the project: no pause, because the old project still exists, and `WindowDomain.Apply` changes the current
    project by itself only when it is gone.
  - The first refresh: no focus before, so no pause.
  - A hidden page: no pause, and none when it is shown again.
  - Going to an agent of another Board: this happens in `Show`, not in a refresh, so no pause.
  - Closing a finished tile with `x`, zooming and `[` `]`: these change the focus outside a refresh.
  - A resize: it can no longer take the focused tile.
  - The project deleted elsewhere: it holds keys, as it should.
  - The Developer's own "Close board" or "Close project" in this window: it holds keys for a second. Same class as
    the accepted Board case, not reported.
- **A page's own pop-up** (`FocusPagePopUp`). Typing still wins over it, the same order as before. The removal question
  still waits for it. A paste is not sent to the page, as before. `alt+0` and `º` go to the page's pop-up, and the
  bottom line leaves `alt+0 agents` out there.
- **The two older unit tests.** "When the focused agent is gone the first tile has focus" and "Closing a Board asks to
  confirm …" now let one second pass before the next key. In both, a refresh closes the focused tile (b is gone; the
  shown Board is replaced), so the new rule holds keys back there. The expected results are unchanged, so the tests were
  not bent.

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R1-1 | open | fixed in round 2 | The focused agent keeps its tile (`tile_layout.go:187-190`), and any refresh that moves the focus begins the pause (`agents_page.go:110-119`). All three round-1 scenarios are unit tests now: `TestAgentsPage_FocusedAgentKeepsItsTile` ("when the agent it replaced is stopped, and x stops it", "when an agent that belongs before it starts") and `TestAgentsPage_FocusedTileCloses` ("The Board of a focused finished agent is closed from elsewhere"). All are green; the acceptance tests AC-39 to AC-41 are written |
| R1-2 | open | fixed in round 2 | `FocusPagePopUp` (`frame.go:409-421`, `key_scope.go:158-162`); unit test "A pop-up of the page stays, and the bottom line does not offer the key"; acceptance "A pop-up of the page is open" and "The choice of a new Terminal is open" |
| R1-3 | open | fixed in round 2 | Swaps replaced by `chosen`, one place per agent (`tile_layout.go:195-201`) |

### Spec gaps

- None new. Both round-1 gaps are now in the PRD (four scenarios, the rule "The focused agent keeps its tile", the
  rewritten pause rule, and the edge case for a page's own pop-up).

## Round 3 — PASS

- Date: 2026-12-25
- Reviewer: Claude Opus 5.5 (Anthropic) — fresh context: yes; the refactor was written by Claude Opus 5.6
- Reviewed: `eb11cf0..52f80f5`; production change only in `52f80f5` (`ad1c250` is the acceptance report) · working tree
  clean
- Files reviewed: 3 (`tui/agents/tile_layout.go`, `tui/agents/tile_seating.go`, `tui/agents/tile_layout_random_test.go`;
  ignored: `ARCH.md`)
- Scanners: as in round 1 · KEV data: 2026-12-24
- Checks run: `go build ./...`, `go vet ./tui/...`, `golangci-lint run ./tui/...` (0 issues), `go run ./tools/singleuse`
  (clean), `go test -count=1 ./tui/ ./tui/agents/` (green). The round-2 property test was run again on the new code
  (3,000 random sequences, same invariants and the same-inputs-same-layout check) and removed.
- Ceiling: as in round 1
- Actively exploited (KEV), anywhere in the repo: none

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R3-1 | Nit | | `tui/agents/tile_layout_random_test.go:14-66` | `.claude/rules/testing.md` says tests are always table-driven, one case per set of inputs and outputs. This test is one seeded random walk of 5,000 steps, with no table. It drives only public methods, uses no mock, and runs the same steps every time, which the rule does not object to. But the rule makes no room for this kind of test. Either the owner adds a line to `testing.md` that allows a seeded random-walk test for invariants, or the test is rewritten. Nothing fails | open |

Same behaviour as before, checked line by line:

- "Is there anyway": `byTree.IndexOf(agentID) == place` is the old `place < len(Tiles) && Tiles[place].AgentID == agentID`,
  because an agent stands in at most one tile.
- "Gone": `byTree.AgentIDs()` is every agent the tree placed, which is every agent to arrange (the tree drops none: a
  starter always exists before what it starts).
- `BringIn` now arranges without zoom, which records that layout as `seating.last`, and `Choose` reads the waiting list
  and the focused place from that same layout. That is what the old code read from the layout `Arrange` returned.
- The zoomed path still returns before the seating runs, so the seating neither forgets choices nor remembers a zoomed
  layout, as before.

Owner's rules:

- **A real responsibility.** `TileSeatingDomain` owns the state that belongs together: the chosen places and the last
  seated layout, with what is done with them (choose, seat, keep the focused agent).
- **Steps.** `Arrange` now orders the agents, forgets a gone zoom, draws the zoomed page, and has the tree layout
  seated: four steps. `Seat` forgets stale choices, seats them, keeps the focused agent, and remembers: four.
- **Private methods.** `chosenWith` is used twice. `LayoutVo.AgentIDs` reads only its own data and is used twice.
- **Names.** These follow `naming.md`: `Choose` and `Seat` are verbs, `AgentIDs` is a noun, and the `Domain` suffix
  marks a stateful model. The comments say what the code does not.
- **The random test** drives only public methods, uses no mock, and asserts business outcomes: nobody lost or twice,
  the focused agent in a tile, the zoomed page showing the focused agent. Its seed is fixed, so it is not flaky; see
  R3-1 for its form.

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R2-1 | open | fixed in round 3 | `Arrange` has four steps (`tile_layout.go:165-182`); the seating has its own object (`tile_seating.go`) |

### Spec gaps

- None.

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 3 of max 3)
- Open Important: none (R1-1 fixed in round 2)
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed
- Pre-existing recorded: 0 (the older parts of R1-1 are listed with it, one finding per root cause)
- Open Nit: R3-1 (R2-1 fixed in round 3)
