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

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: BLOCKED (round 1 of max 3)
- Open Important: R1-1
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed
- Pre-existing recorded: 0 (the older parts of R1-1 are listed with it, one finding per root cause)
