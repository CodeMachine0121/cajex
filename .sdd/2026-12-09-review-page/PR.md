<!-- Title:
feat: review a worktree's changes side by side on the Review page
-->

## Risk: High

- More than 800 changed lines — 46 files, +8154 / −16 outside `.sdd/` (about 60 % of it unit tests: `tui/*_test.go`)
- Dependency manifest changed — `go.mod`, `go.sum` (new: `github.com/alecthomas/chroma/v2` v2.27.0, pure Go, syntax tokens only)
- No Sensitive path touched (`internal/infrastructure/uds/**`, `cmd/cajex/daemon.go`, `internal/utilities/rpcerror/**` unchanged); no proto, schema or Daemon change
- Owners required: none found (no code-owners file)
- Override (main-agent, autonomous run): the contract lists three 🟠 mis-asserted clauses — the toolbar test does not
  check that `branch → base` is muted, the bottom-line test's wording was judged ambiguous by the auditor, and the
  "state kept across pages" test checks only the open file. The code conforms on all three; they are test-depth notes,
  accepted as non-blocking. The one 🔴 (AC-36, viewed tick) was a low-confidence auditor call overruled after checking it
  in the real window; recorded in the contract.

## Summary

The Review page (alt+3) now shows one worktree of the current project the way a good code-review tool does. `d` on an
agent tile opens that agent's worktree; otherwise a picker lists the project's worktrees with what each changed. The
Developer sees a file list grouped by folder with status letters, counts and viewed ticks ("N/M viewed · L lines left"),
and each file side by side with line numbers on both sides (split at 120 columns or more, unified below), syntax colours
that stay readable on the red / green bands, the exact changed words marked, quiet stretches folded ("⋯ N unchanged
lines · enter to expand"), long lines cut with an amber `›` and sideways scrolling. n/N jump between changes across
files, `/` searches, `v` ticks a file (withdrawn by the Daemon when the agent edits it again), large files ask first, and
the page follows the agent live while keeping the reader on the same line. It never changes the worktree.

## Changes

| Area | What changed | Lines |
|---|---|---|
| Review Page (`tui/review_page*.go`) | page state, loads off the update loop, keys, toolbar / panes / screens / picker drawing | +1329 |
| Document, Current Line, search (`tui/review_document.go`, `review_cursor.go`, `review_search.go`, `review_line.go`) | rows for split / unified with folds; cursor with anchor restore; search; the cell renderer (bands, Changed Words, syntax, `›`/`‹`) | +921 |
| File list, Worktree Picker, settings (`tui/review_file_list.go`, `review_picker.go`, `review_settings.go`) | folder groups, notes, title; picker rows; Range / view / whitespace | +329 |
| Changes proxy (`tui/daemon_change_proxy.go`, `change_dto.go`, `repository.go`, `repository_mock.go`) | `IChangeProxy` on the existing Daemon proxy, using `ChangeService` as is | +362 |
| Syntax colours (`tui/syntax.go`, `styles.go`) | chroma lexers by file name, tuned token colours, review colour tokens | +107 |
| Frame (`tui/frame*.go`, `key_scope.go`, `config.go`, `dto.go`, `domain.go`, `daemon_proxy.go`) | Review page replaces the placeholder; a page can own a text input (`FocusPageInput`); global hints only when they fit; worktree owner / base branch | +88 / −16 |
| Unit tests (`tui/*_test.go`) | domain tables, page tests with mocks | +3600 approx. |
| Acceptance (`test/acceptance/review_test.go`, `testdata/review/*.golden`) | one subtest per scenario, golden split (160) and unified (112) screens | see diff |
| Dependencies | chroma v2.27.0 | `go.mod`, `go.sum` |

## Testing

- `go build ./... && go vet ./...` on `d75a484`: ok
- `go test ./...` on `d75a484`: every package ok (incl. `tui`)
- `go test -count=1 -tags acceptance ./test/acceptance/...` on `d75a484`: ok (156 s) — whole suite, no regression; the
  Review tests (43 scenarios + 2 golden views) were also run three more times by the acceptance agent with no flakiness
- Spec conformance: 46/57 clauses ✅ before the ruling, AC-36 then ruled conforming → 47/57; the rest are 3 mis-asserted
  (code conforms, see Risk), 1 partial (no automated responsiveness measurement), 6 unclear (code re-read, conforming),
  no gaps, no orphans outside the brief's assumptions
- Independent review: 3 rounds, reviewer Claude Opus 5.5 (different model from the implementer); 4 Important found,
  4 fixed, 0 dismissed; 0 security findings
- Manual: ran the real window against a throw-away repository with 8 changed files (modified, added, deleted, renamed,
  binary, whitespace-only, a 5300-line `go.sum`) at 160 × 46 and 112 × 46, rendered to images and compared with the
  approved mock-ups; differences found (bottom-line "…", bold status letters, binary wording, language capitalisation)
  were fixed in round 1

## How to revert

No schema, proto or Daemon change: reverting the merge commit restores the Review placeholder and removes the chroma
dependency. Viewed Marks written from the page are ordinary Daemon rows (they already existed through the CLI) and stay
harmless.

## Where to look first

1. `tui/review_page.go:388-505` (~120 lines) — the file load built inside the `tea.Cmd`, the stale-answer checks
   (generation + path), the "unchanged answer" shortcut and anchor restore: check no state is shared with the update loop
   and that a returning / vanished file shows correctly (review findings R1-3, R2-1).
2. `tui/review_page.go:326-367` and `:528-560` (~75 lines) — what the list reload does when the open file leaves the
   Changes, and how `]` / `[` / `v` pick their file (R1-1; must never mark a file the Developer is not looking at).
3. `tui/review_line.go:100-261` (~160 lines) — the cell renderer: byte ranges → cells across tabs and wide characters,
   band precedence, control runes → `�` (file contents must never reach the terminal as escape sequences).

## Known issues (not introduced here)

- Live refresh re-reads the open file every second while the page is visible (accepted in the design; local socket).
- Search does not look inside folds; no automated responsiveness measurement for very large files.
- The contract's three mis-asserted clauses are test-depth notes (toolbar muted colour, bottom-line wording, state kept
  across pages) — worth tightening in a later test pass.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
