## Summary

The Terminals page now works like the Agents page, and one tab can hold several terminals.

- **Navigation first:** arriving on the page no longer types; `enter` types, `ctrl+g` leaves. `[` / `]` switch tabs (the
  old ctrl+←→, alt+←→, alt+b/f no longer do). Tabs, their `×` and `+ new terminal` are clickable.
- **Split:** `v` splits the focused terminal side by side, `s` stacked; the new terminal opens in the same place, is
  focused and typed into. `h j k l` / arrows move between terminals; a click focuses one. `ctrl+w` closes the whole tab.
  A terminal of a split that exits by itself gives its half back.
- **Rename:** `n` renames the focused terminal (not blank, at most 64 characters, names may repeat); a renamed terminal
  frees its number.
- **Lasting:** the Daemon owns tabs, splits and names, so they survive the window closing and a Daemon restart.
- **CI:** Linux only, as parallel jobs (static checks, unit, unit with `-race`, acceptance); macOS is checked locally
  before shipping. Duplicated TUI-only acceptance scenarios and wall-clock / stress-only unit tests are removed.

Spec: `.sdd/2026-12-22-terminals-split-rename/` (`BRIEF.md`, `PRD.md`, `ARCH.md` incl. §9 as built).

## Testing

- `go build ./...`, `go vet ./...` (also `-tags acceptance`), `golangci-lint run`: clean.
- `go test ./...`: pass. `go test -race ./internal/shell/`: pass.
- `go test -tags acceptance ./test/acceptance/...`: pass on macOS (full suite).
- New: `test/acceptance/terminals_split_rename_test.go` (split, rename, exit in a split, restore after a Daemon
  restart, limits), `tui/terminals_split_rename_test.go`, unit tests for `ShellTabsDomain`, `SplitLayoutVo`,
  `RenamePromptDomain`, `ShellTabRepository`, `canvas.Nearest`.
- Contract and review: `CONTRACT.md` (33/33 scenarios conform) and `REVIEW-REPORT.md` (two rounds, 0 Important; every
  round-1 Nit and the pre-existing stale-list race fixed), by a reviewer on a different model than the author.
  The two CI commits (`ci:` and `test:`) came after the review; they change only the workflow, docs and tests.

## Risk

**High** — more than 800 changed lines; proto (`ShellService`: `RenameShell`, `split_of`, `tabs`, `tab_id`) and a new
table (`shell_tabs`, via `AutoMigrate`). The only Sensitive path touched is a test file under
`internal/infrastructure/git/` (fewer repetitions). CI no longer runs on macOS.

## How to revert

Revert the merge range on `main`. The `shell_tabs` table stays but is unused; Remembered Terminals without a tab come
back one per tab, as before this change.

## Where to look first

1. `internal/shell/usecase.go` — tab changes in `Open`, `Close`, `run` (exit in a split) and `ProjectOpened` (restore),
   all under the use case's mutex.
2. `internal/shell/tabs_domain.go` — the only code that changes a tab's tree.
3. `tui/terminals/terminals_page_keys.go` and `terminals_page_mouse.go` — the new keys and clicks.
4. `.github/workflows/ci.yml` — the parallel Linux jobs.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
