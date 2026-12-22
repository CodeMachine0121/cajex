# Review Report — Terminals Split & Rename

Branch: feat/terminals-split-rename, HEAD 0c487a8, diff `git diff main...HEAD` (52 files, about 4,958 additions, 471
deletions; `gen/**` and `.sdd/**` excluded from judgement per `.sdd/REVIEW.md`).
Inputs read: CLAUDE.md, `.sdd/REVIEW.md`, PRD.md, ARCH.md, the diff of `internal/shell`, `internal/infrastructure/sqlite`,
`cmd/cajex/daemon.go`, `proto/`, `tui/terminals`, `tui/client`, `tui/canvas`, `tui/agents`, and the new tests.
Round: 1 of at most 3.

**Verdict: PASS.** No Important finding, no security finding, no contract violation.

## Evidence run (read-only)

| Command | Result |
|---|---|
| `go build ./...` and `go vet ./...` | clean |
| `go test ./internal/shell/... ./internal/infrastructure/sqlite/... ./tui/...` | all ok |
| `go test -tags acceptance ./test/acceptance/... -run Terminal -count=1` | ok (47.7 s) |
| `golangci-lint run ./internal/shell/... ./tui/... ./internal/infrastructure/sqlite/...` | 0 issues |
| `gosec -quiet` on the same packages | no findings |

The full acceptance suite was not run (another process owns it).

## Pass 1 — Integration and bug pass

### Important

None.

What was checked and held:

- **One writer for a tab's tree.** Every change (Place, Split, Remove, Keep) goes through `ShellTabsDomain` and happens
  under `ShellUseCase.mutex`, in the same critical section as the shell map (`usecase.go:239-256`, `:366-374`, `:466-490`,
  `:556-566`). A list never names a shell the Daemon does not hold.
- **Exit in a split.** `run` removes a non-alone shell from its tab and drops it in one decision (`usecase.go:473-486`); the
  alone shell stays exited. While the Daemon stops, `remember` and the removal are skipped (`:262`, `:479`), so a system
  shutdown keeps every tab.
- **Restore.** `restoreTabs` runs after all shells came back, drops leaves that did not, dedupes a shell named twice, and
  gives an untabbed shell its own tab (`usecase.go:239-256`, `tabs_domain.go:144-152`). The remembered Developer's name
  survives through `ShellNamingDomain.Keep(…, 0, name, …)` (`domain.go:100-104`).
- **Project isolation.** A split of a shell from another project is refused as not found (`usecase.go:118-125`).
- **Rename.** Exited refused, blank refused, trimmed, number freed, saved under the lock (`domain.go:155-165`,
  `usecase.go:512-526`); the next Terminal takes the freed number (acceptance AT:228).
- **Geometry.** Minimum 20 x 5 per half with the name line counted (`split_layout.go:88-101`); 41 columns is the exact
  threshold; `Nearest` excludes the source rectangle by `GapTo`, so the Agents behaviour is unchanged (its tests pass).
- **View and mouse share one geometry.** `Panes` feeds drawing, cursor, wheel, click focus and sizes; tab-row hits are made
  by the code that draws the row (`terminals_page_view.go:91-134`).

### Nit (7, plus 1 informational under Pass 2)

1. `tui/terminals_page_test.go:214-227` (AC "] moves to the next tab"): the test proves the current tab only through the
   folder suffix of the tab row; it never asserts that the other Terminal's screen is the one drawn. A bug that switched
   the label but kept drawing the old screen would pass. Assert a line of the second shell's output.
2. `internal/shell/usecase.go:239` `restoreTabs`, `:402` `placeInTab`, and `tui/terminals/terminal_tabs.go:104`
   `splitIndex` are private methods with a single caller; `architecture.md` asks to inline them below two callers.
3. `internal/shell/usecase.go:662-664` `ProjectUnregistered` deletes the tab records but not the in-memory
   `u.tabs[projectID]` entry, which ARCH section 4 asks for. Harmless today (a Project is closed first and `ProjectClosed`
   drops it), but the two paths differ.
4. `internal/shell/usecase.go:650-658` `ProjectClosed` deletes the tab records, then the in-memory tabs under a separate
   lock acquisition. A shell ending by itself in that gap can `remember` a tab record again; the next `restoreTabs` `Keep`
   deletes it. Self-healing, but an orphan row can sit until the project is next opened.
5. `internal/shell/usecase.go:202-222` (pre-existing "kept for next open" branches) plus the new `restoreTabs` `Keep`: when
   the worktree or repository listing fails transiently, the affected Terminals are not started, `Keep` then removes them
   from their tab and saves it, so a split is permanently flattened into separate tabs although the Terminals' records
   survive. Scenario: `worktreeLister.ListByProject` errors during `ProjectOpened` of a project with a split of two worktree
   Terminals; after the next open they are two tabs, not one split. Rare; the PRD edge case only covers a place that is gone.
6. `tui/terminals/terminals_page_keys.go:202-219` `closeTab` followed by a Terminal of that tab ending by itself first:
   `CloseShell` for a sibling the Daemon already dropped returns "shell not found", shown as a red status although the tab
   is closed. Needs a stale list and an exit inside the same moment.
7. The Daemon does not enforce the 20 x 5 minimum; only the TUI does (`split_layout.go:88`). A second client could split
   below the minimum. The PRD states the rule as a window rule, so this is by design, noted for a future client.

### Pre-existing

- `tui/terminals/terminals_page.go:204-221` (`handleShells`): a `ListShells` request issued before an open completes can
  return after `handleOpened` and drop the new Terminal (and end typing with "<name> ended") until the next list. The same
  pattern existed on main (`git show main:tui/terminals/terminals_page.go`, `handleShells`) for ctrl+t; splits inherit it.

## Pass 2 — Security pass

Fail conditions of `.sdd/REVIEW.md` checked one by one against the diff.

| Fail condition | Result |
|---|---|
| Listener, home folder or socket exposure | Not touched. |
| Agent request takes its project from the caller / agent reach | `RenameShell` and the new `split_of` field sit on `ShellService`, which is in neither `agentServices` nor `subtreeProcedures` (`cmd/cajex/daemon.go:141`, `:189`); the Caller policy denies every procedure not listed, so they are Developer-only. `Open` with `split_of` additionally refuses a shell of another project (`usecase.go:121-125`). |
| Subtree action / Agent Token / worktree escape | Not touched. |
| Shell or git command built from external input, SQL built by concatenation | None. The new repository uses GORM with `Where("id = ?", …)` and `AutoMigrate(&shell.ShellTab{})`; no hand-written SQL or DDL. No process arguments are built from a name. |
| Dependency direction, entity logic, hand-written fakes | `internal/shell` does not import infrastructure; `ShellTab` and `ShellLayoutRecord` carry only shape conversions (`ToVo`, `ToRecord`); new mock `repository_mock.go` embeds `mock.Mock` and only calls `m.Called`. |
| Secrets, tokens or personal data in logs or responses | New logs carry project, tab and shell ids and errors only. |
| Terminal control sequences printed without `terminaltext` | A Developer's name is drawn only through `ShellDto.DisplayName()` / `TabLabel()` (tab row, name lines, warnings, rename prefill; `dto.go:45`, `view.go:214`, `rename_prompt.go:34`). The rename prompt's input is a `textinput`, which sanitizes typed and pasted runes (`rename_prompt_test.go:57` asserts no ESC in the view). A raw name from another client is stored as sent but is drawn sanitized (`dto_test.go:18`). |
| Spawned program arguments readable as options | No new spawn arguments (split reuses the shell program and the split shell's place). |
| Subprocess, worktree or socket left behind | Closing a tab closes every shell (acceptance AT:159 waits for the processes to be gone); a shell that exits inside a split is waited and released by `run` as before. |

Security findings: none. Informational: `RenameShellRequest.name` has no length cap (Developer-only call, stored in SQLite
and returned on every list); a cap would be cheap defence in depth (counted among Nits below).

Informational Nit (8): `proto/cajex/shell/v1/shell.proto` `RenameShellRequest.name` is unbounded.

## Totals

- Important: 0
- Nit: 8
- Pre-existing: 1
- Contract violations: 0 (see CONTRACT.md; Jev disagreed on AC-1.2, AC-2.1, AC-2.5, each re-checked by hand and found conforming)

## Round 2

Scope: `git diff 0cc45f5..HEAD` (commits ecc2b40, ce1c73a, b9ac231, 7176dd7, 82dda29; 19 files). Evidence: `go build`,
`go vet`, `go test ./internal/shell/... ./internal/infrastructure/sqlite/... ./tui/...`, `golangci-lint` on the changed
packages and `go test -tags acceptance ./test/acceptance/... -run Terminal` (48.8 s) all pass. Full suite not run.

**Verdict: PASS.** No Important finding; no PRD scenario regressed.

| Round-1 finding | Status | Check |
|---|---|---|
| Nit 1 (test did not prove the next screen is drawn after `]`) | Resolved | 7176dd7 adds the assertion in `tui/terminals_page_test.go`. |
| Nit 2 (single-caller private methods) | Resolved | `restoreTabs` and `placeInTab` inlined into `ProjectOpened` / `start`; `splitIndex` replaced by `indexOfSplit` (`terminal_tabs.go:27`), which now has two uses in spirit but one caller; trivial, not raised again. |
| Nit 3 (unregister left in-memory tabs) | Resolved | `forgetProject` now drops `u.tabs[projectID]` first (`usecase.go:682-685`), covering both `ProjectClosed` and `ProjectUnregistered`. |
| Nit 4 (a shell could write a tab back after the records were deleted) | Resolved | The in-memory tabs go before `DeleteByProject`, so `run` / `Close` find no tabs to write. |
| Nit 5 (transient look-up failure flattened a split) | Resolved | `waiting` ids stay in `Keep` (`usecase.go:243-247`); `ToDtos(shownIDs)` hides unheld leaves, and a tab showing none is left out (`tabs_domain.go:192-201`), so the TUI never names a shell the Daemon does not hold. |
| Nit 6 (red "shell not found" on closing a tab whose sibling just ended) | Resolved | `handleClosed` treats `domainerror.NotFound` as closed (`terminals_page.go:284-290`); `rpcerror.FromClient` yields `*domainerror.Error` with that kind. |
| Nit 7 (Daemon does not enforce the minimum size) | Accepted as a partial fix | `Open` refuses a split whose requested size is under 20 x 5 with `ErrSplitNoRoom` (`usecase.go:109-111`; `MinSplitColumns` / `MinSplitRows` in `domain.go`). The TUI always sends the new half's screen, which `CanSplit` already guarantees to be at least 20 x 5, so the PRD "no room" scenario is unchanged. The sibling half is not checked by the Daemon; it cannot know the window area, so leaving it a window rule is acceptable. A request with no size skips the check (the Daemon default applies), which is harmless. |
| Nit 8 (rename name unbounded) | Resolved | 64-character cap (`domain.go:170-175`, proto comment, UL-MAP), counted in runes after trimming; the prompt refuses the same names with the Daemon's wording (`rename_prompt.go:66-72`). |
| Pre-existing (stale list dropped a new Terminal) | Resolved | `answered` counts answered opens and renames; a list asked for before the latest one is asked for again instead of applied (`terminals_page.go:216-219`). The retry carries the new count, so it cannot loop unless another open or rename keeps arriving; `p.listing` is cleared first. |

New-code check: no new bug found. `ToDtos` filtering is consistent with `List` (same held set, same lock). Splitting with a
`split_of` and a size under 20 x 5 is rejected before any state changes. The 64-character rule counts runes, so a name of
wide characters cannot overflow the tab row differently than before (the row is already cut by `canvas.Fit`).

Totals after round 2: Important 0, Nit 0 open, Pre-existing 0 open. Contract: no verdict changes (CONTRACT.md unchanged).
