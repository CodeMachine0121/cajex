# Review Page — Architecture Design

> **Superseded in part (2026-12-10, Folder Projects — `.sdd/2026-12-10-folder-project/`):** a Project is any folder
> (kept as chosen, no repository needed; no Project Folder holds another); its repositories are found by themselves;
> worktrees are cut at a place on a branch (started, taken over or followed from the remote) and kept under the
> Worktree Home, not in `<repository>/.worktrees/` (nothing is written to `.git/info/exclude` any more); only branches
> Cajex started are deleted. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Status:** Confirmed (autonomous run)
**Source PRD:** `.sdd/2026-12-09-review-page/PRD.md` · **Look:** `design/*.png` (binding; `r1-split.png` is the
reference for toolbar and split view) · **Assumptions:** `BRIEF.md` §Assumptions
**Tech context:** Go 1.27 · package `tui` (Bubble Tea v2, Lip Gloss v2, `github.com/charmbracelet/x/ansi`) ·
Connect-RPC over UDS · new dependency `github.com/alecthomas/chroma/v2` **v2.27.0** (syntax tokens only).
**Builds on:** `.sdd/2026-12-09-workspace-pages/ARCH.md` (frame, `IPage`, `KeyScopeDomain`, key hints, `pane`,
`pageSwitchMsg`, `d` on a tile already sends `pageSwitchMsg{3, PageTargetVo{WorktreeID, AgentID}}`) and
`.sdd/2026-12-09-diff-content/ARCH.md` (`ChangeService`: `ListChanges`, `GetFileChange`, `GetUnchangedLines`,
`MarkViewed`, `UnmarkViewed` — used **as is**, no Daemon change).


> **Layout update (2026-12-10):** `tui/` was split into subpackages and merge now uses the `MergeWorktree` RPC. File
> names below refer to the old flat package; see `.sdd/2026-12-09-tui/ARCH.md` §11 for where each part lives now.

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** replace the Review placeholder with a `ReviewPage` that reads a chosen Worktree's Changes from
  `ChangeService` and renders them through pure domain models — a *document* of rows (split / unified, folds), a
  *cursor* over those rows, a *search* over them, a *file list* and a *picker* — with one stateless line renderer that
  merges syntax colours, bands, Changed Words and search marks into exactly-sized cells.
- **Guiding principle:** **the Daemon owns meaning, the document owns shape, the renderer owns cells.** The page never
  diffs: it asks for the file's Changed Sections plus the whole new version (one `GetUnchangedLines(1, ∞)`), from which
  the `FileDocumentDomain` derives every fold, every gap and both full versions (for syntax colours) without further
  calls. Everything the owner is picky about (fold thresholds, pairing in split rows, cut marks, colours on bands,
  cursor anchoring on refresh) is a pure function of data, table-tested without a terminal. `ReviewPage` only routes
  keys and messages and draws the answers.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `tui/review_*.go`, `tui/change_*.go`, `tui/syntax.go` | **Add** | the page, its domains, change DTOs, the change proxy methods, syntax colouring (§3) |
| `tui/config.go` | **Modify** | `New`: third page = `NewReviewPage(cfg, workspace)`; `Config.ChangeProxy IChangeProxy` optional override (nil → the `DaemonProxy`) |
| `tui/repository.go` | **Modify** | add `IChangeProxy` (§3.2) and the optional `IInputCapture` page capability (§3.9) |
| `tui/repository_mock.go` | **Modify** | add `MockChangeProxy` (`m.Called` only) |
| `tui/dto.go` + `tui/daemon_proxy.go` | **Modify** | `WorktreeDto` gains `OwnerName`, `BaseBranch` (mapped from `ListWorktrees`, fields already in the proto) |
| `tui/key_scope.go` | **Modify** | new focus `FocusPageInput`: alt+1-3 → Page, ctrl+c → Global quit, everything else → PageKey |
| `tui/frame.go` / `tui/frame_view.go` | **Modify** | `focus()` returns `FocusPageInput` when the page captures input; bottom line for it = page hints only; default bottom line appends the global hints **only when they fit completely** (BRIEF Assumption 7) |
| `tui/styles.go` | **Modify** | review colour tokens (§3.8) — the only place colours live |
| `go.mod` / `go.sum` | **Modify** | `github.com/alecthomas/chroma/v2 v2.27.0` |
| `.sdd/UL-MAP.md` | **Modified in the PRD commit** | Review Page, Worktree Picker, Split / Unified View, Fold, Current Line |
| `test/acceptance/review_test.go` (+ `test/acceptance/testdata/review/*.golden`) | **Add (ac-agent)** | one subtest per PRD scenario; golden screens (§7) |
| `internal/…`, `proto/…`, `cmd/cajex/…` | **Not touched** | the Daemon's Changes are complete for this page (diff-content §6 "only a client"). `cmd/cajex/tui.go` keeps calling `tui.New` unchanged |
| `tui/agents_page*.go` | **Not touched** | `d` already switches to page 3 with the worktree target |
| `DaemonProxy.ChangeCounts` (tile counts) | **Not touched** | not in this PRD (the TUI follow-up PR later moved it onto `ListChanges`, range All) |
| Terminals page | **Not touched** | parallel feature; only the `pages` slice in `New` and possibly `repository.go` / `repository_mock.go` meet (merge: keep both) |

---

## 3. New Classes / Modules (`tui/`)

### 3.1 Files

| File | Contents |
| :--- | :--- |
| `change_dto.go` | change DTOs / VOs (§3.3) |
| `daemon_change_proxy.go` | `DaemonProxy` methods implementing `IChangeProxy` (Connect `changev1connect.ChangeServiceClient`, created in `NewDaemonProxy`) |
| `review_document.go` | `FileDocumentDomain`, `ReviewRowVo`, `ReviewLineDomain` (§3.4) |
| `review_line.go` | `ReviewLineDomain.Render` — the line renderer (§3.5) |
| `review_cursor.go` | `ReviewCursorDomain` (§3.6) |
| `review_search.go` | `ReviewSearchDomain` (§3.6) |
| `review_file_list.go` | `FileListDomain` (§3.7) |
| `review_picker.go` | `WorktreePickerDomain` (§3.7) |
| `review_settings.go` | `ReviewSettingsDomain` (range, chosen view, whitespace; effective view per width) |
| `syntax.go` | `SyntaxColourer` — stateless, wraps chroma (§3.8) |
| `review_page.go` | `ReviewPage` (implements `IPage`, `IInputCapture`): state, loads, messages (§3.9) |
| `review_page_keys.go` | key handling |
| `review_page_view.go` | toolbar, panes, file bar, large / special screens, search line, picker box (§4) |
| `*_test.go` | unit tests per file (§7) |

### 3.2 Proxy — `IChangeProxy` (`repository.go`)

One external resource (the Daemon) keeps one proxy struct (`DaemonProxy`); the change capability is a second
consumer-side interface on it so the frame's `IDaemonProxy` (and its mock, shared with the parallel Terminals page) is
not widened.

```go
// IChangeProxy reads a Worktree's Changes and stores Viewed Marks.
type IChangeProxy interface {
	ListChanges(ctx context.Context, query ChangeQueryDto) (ChangeListDto, error)
	// GetFileChange returns the file's Changed Sections; Lines are withheld for a Large File unless IncludeLarge.
	GetFileChange(ctx context.Context, query FileChangeQueryDto) (FileChangeDto, error)
	// GetNewVersion returns every line of the file's new version (GetUnchangedLines from 1 to the last line), each
	// with its new number and, for unchanged lines, its old number.
	GetNewVersion(ctx context.Context, query FileChangeQueryDto) ([]DiffLineDto, error)
	MarkViewed(ctx context.Context, query ViewedQueryDto) error
	UnmarkViewed(ctx context.Context, query ViewedQueryDto) error
}
```

- `GetNewVersion` calls `GetUnchangedLines{from_line: 1, to_line: math.MaxInt32}` (the Daemon clips to the last line).
  A deleted file → returns empty without calling (no new version).
- The project reference sent is the Current Project's `ProjectID`. Errors map like the other proxy methods
  (`ErrDaemonUnreachable` when the socket is down; otherwise the Connect message text, e.g. "worktree not found").
- Timeouts: list / mark 5 s, file + new version 10 s (one context for both).

### 3.3 DTOs (`change_dto.go`)

```go
type ChangeRangeVo int        // ChangeRangeAll (zero) / ChangeRangeCommitted / ChangeRangeUncommitted
type ChangeKindVo int         // ChangeKindAdded / Modified / Deleted / Renamed
type LineKindVo int           // LineUnchanged / LineRemoved / LineAdded
type ChangeQueryDto struct { ProjectID, WorktreeID string; Range ChangeRangeVo; IgnoreWhitespace bool }
type FileChangeQueryDto struct { ChangeQueryDto; Path string; IncludeLarge bool }
type ViewedQueryDto struct { ProjectID, WorktreeID, Path string }
type ChangedFileDto struct {
	Path, OldPath string; Kind ChangeKindVo; Binary bool; OldSize, NewSize *int64
	AddedLines, RemovedLines int; WhitespaceOnly, Large, Viewed, ChangedSinceViewed bool
}
type ChangeListDto struct { Files []ChangedFileDto; FileCount, AddedLines, RemovedLines, ViewedCount, LinesLeft int }
type WordRangeDto struct { Start, End int }           // byte offsets into Text, end exclusive
type DiffLineDto struct { Kind LineKindVo; OldNumber, NewNumber int; Text string; ChangedWords []WordRangeDto; NoFinalNewline bool }
type ChangedSectionDto struct { OldStart, OldCount, NewStart, NewCount int; Lines []DiffLineDto }
type FileChangeDto struct { File ChangedFileDto; Sections []ChangedSectionDto; LinesWithheld bool }
```

Proto → DTO mapping is `toXxxDto` functions inside `daemon_change_proxy.go` (wire format stays in the proxy).

### 3.4 `FileDocumentDomain` (`review_document.go`) — the shape of one file

```go
type RowKindVo int // RowLine, RowFold, RowNote
type FoldVo struct { FromNew, ToNew int; Count int }       // new-version numbers of the hidden unchanged lines
type ReviewRowVo struct {
	Kind  RowKindVo
	Left  *ReviewLineDomain // split: old side (nil = blank); unified: the line
	Right *ReviewLineDomain // split: new side (nil = blank); unified: nil
	Fold  FoldVo            // RowFold
	Note  string            // RowNote (amber text)
	ChangeIndex int         // index of the change this row belongs to, -1 for unchanged / fold / note rows
}
type ReviewLineDomain struct { Kind LineKindVo; Number int; Text string; ChangedWords []WordRangeDto; Spans []SyntaxSpanVo }

func NewFileDocumentDomain(change FileChangeDto, newVersion []DiffLineDto, colourer SyntaxColourer) *FileDocumentDomain
func (d *FileDocumentDomain) Expand(fold FoldVo)                 // remembered by FromNew
func (d *FileDocumentDomain) Expanded() []int                    // FromNew of expanded folds (kept across reloads)
func (d *FileDocumentDomain) Restore(expanded []int)
func (d *FileDocumentDomain) Rows(split bool) []ReviewRowVo      // cached per (split, expanded) state
func (d *FileDocumentDomain) ChangeCount() int
func (d *FileDocumentDomain) Language() string                   // "Go", "TypeScript", … or "text"
func (d *FileDocumentDomain) MaxNumber() int                     // widest line number shown (sets the number column)
```

Rules (constants `foldContext = 3` — git's context, informative only — and `foldThreshold = 8`, one place each):

1. **Segments.** Walk the sections in order. Between the previous shown new number `p` (0 at the start) and the next
   section's first new number `s`, the **gap** is new lines `p+1 … s-1` taken from `newVersion` (they are unchanged
   lines, carrying both numbers). After the last section the gap runs to the last line of `newVersion`. For a deleted
   file (`newVersion` empty) there are no gaps.
2. **Fold.** A gap of more than `foldThreshold` lines that is not expanded becomes one `RowFold{FromNew, ToNew,
   Count}`; a gap of `foldThreshold` or fewer lines is shown as unchanged rows. (40 unchanged lines between two changes
   → sections carry 3 + 3 context → gap 34 → fold "34". First change on line 15 → context 12–14 → gap 1–11 → fold
   "11". Git already merges changes ≤ 6 lines apart into one section, so 6 unchanged lines never fold.)
3. **Changes.** Inside a section, a *change* is a maximal run of removed lines followed by added lines (either may be
   empty); changes are numbered in file order (`ChangeIndex`).
   - **Split:** unchanged line → `Left` = old (old number), `Right` = new (new number). In a change of `m` removed and
     `n` added lines, row `i < min(m,n)` pairs the i-th removed with the i-th added; the remaining rows have the other
     side `nil` (blank).
   - **Unified:** unchanged → one row (new number); a change → its removed rows (old numbers) then its added rows (new
     numbers).
4. **Notes** (rows of kind `RowNote` at the top): `File.WhitespaceOnly && !ignoreWhitespace` → "only whitespace changed
   · press i to hide it". The page adds the "deleted while you were reading · ] next file" note (§3.9) through
   `WithNote(text)`.
5. **Syntax spans.** Both full versions are reconstructed: new = `newVersion` texts in order (or, for a deleted file,
   nothing); old = unchanged lines of `newVersion` placed at their old numbers plus the removed lines of the sections at
   their old numbers (gaps in old numbering only occur inside folds of a file the Daemon fully covers, so the old file is
   complete). `colourer.Colour(path, oldText)` / `Colour(path, newText)` give spans per line; each `ReviewLineDomain`
   gets the spans of its number on its side. Lines never seen in a full version (withheld large files) get none.
6. **Text safety.** Line texts are kept as received; the renderer (§3.5) turns every control rune into `�`, so no file
   content ever reaches the terminal as a control sequence.

### 3.5 `ReviewLineDomain.Render` (`review_line.go`) — one side of one row → exact cells

```go
type CellMarkVo struct { Start, End int }  // byte range of a search match on this line
func (l *ReviewLineDomain) Render(textWidth, offset int, matches []CellMarkVo, current *CellMarkVo) string
```

- Text → cells: graphemes with display width (`ansi` / uniseg); tab → spaces to the next multiple of 4; control runes
  (C0 except tab, DEL, C1) → `�`. Each cell keeps the byte range it came from, so Changed Words, search matches and
  syntax spans (all byte ranges) colour exactly the right cells after tab expansion and wide characters.
- **Background per cell:** search current match > search match > Changed Word (strong band) > line band (soft) > none.
  Unchanged lines have no band. A removed line's band is soft red, an added line's soft green; the band fills the whole
  side from the number column to the side's last column (the page renders the number prefix with the same background).
- **Foreground per cell:** syntax colour of the span covering it, else `colourText`. On a strong band (Changed Word)
  and on a search mark the foreground is always `colourText` (no syntax colour reaches 4.5:1 on those backgrounds). Syntax colours are the tuned set of
  §3.8, chosen to keep ≥ 4.5:1 contrast on the soft and strong bands.
- **Sideways:** visible cells are `[offset, offset+textWidth)`. If `offset > 0` and the line has cells left of
  `offset`, the first visible column is an amber `‹`. If the line has cells beyond the last visible column, the last
  visible column is an amber `›`. The result is padded with the band background to exactly `textWidth` columns.
- A line with no Changed Words keeps only its soft band (diff-content: unpaired lines carry no Changed Words).

### 3.6 Cursor and search

```go
// ReviewCursorDomain is the Current Line and the scroll position of the changes area.
func NewReviewCursorDomain() *ReviewCursorDomain
func (c *ReviewCursorDomain) Index() int; Top() int; Offset() int
func (c *ReviewCursorDomain) Move(rows []ReviewRowVo, delta, viewHeight int)     // j/k, keeps the cursor inside the view
func (c *ReviewCursorDomain) Page(rows, delta, viewHeight int)                    // ctrl+d / ctrl+u (half view)
func (c *ReviewCursorDomain) NextChange(rows) bool; PrevChange(rows) bool        // first row of the next/prev ChangeIndex
func (c *ReviewCursorDomain) FirstChange(rows) bool; LastChange(rows) bool
func (c *ReviewCursorDomain) Goto(rows, index, viewHeight int)                    // puts index at ⅓ of the view when it was outside
func (c *ReviewCursorDomain) Sideways(delta int)                                  // ±8, never below 0
func (c *ReviewCursorDomain) Anchor(rows) LineAnchorVo                            // {Side, Number, ScreenRow}
func (c *ReviewCursorDomain) Restore(rows, anchor LineAnchorVo, viewHeight int)   // same number, same screen row
```

- `LineAnchorVo{OldNumber, NewNumber int; FoldFromNew int; ScreenRow int}`: the cursor row's new number (or old number
  for a removed-only row, or the fold's `FromNew`). `Restore` finds the row carrying that number (same kind first, then
  the nearest row by new number) and sets `Top = index − ScreenRow` (clamped). Expanded folds survive reloads through
  `FileDocumentDomain.Restore(expanded)`.
- `ReviewSearchDomain`: `Set(query)`, `Matches(rows) []SearchMatchVo{Row int; Side int; Range CellMarkVo}` (case-
  sensitive substring over every shown line's text, both sides in split, **and the lines a fold hides** — a fold row
  carries them as `ReviewRowVo.Hidden` and their matches are `InFold` on the fold's row; note rows excluded),
  `Current()`, `Next()` / `Prev()` (wrap, like every search), `Status() string` → `match i of N` / `no matches`. Matches
  are recomputed when rows change; the current match is kept by (line kind, line number, range, side) when it still
  exists — the kind keeps a removed and an unchanged line with the same number apart in unified view — and a folded
  match is kept on the unchanged line it becomes, on whichever side the view shows it. Jumping to an `InFold` match
  (`enter`, `n`, `N`) opens that fold first (`ReviewPage.showCurrentMatch`); typing the query never opens a fold.

### 3.7 File list and picker

```go
// FileListDomain is the file list: folder groups, selection kept by path, viewed counts.
func NewFileListDomain() *FileListDomain
func (f *FileListDomain) Apply(list ChangeListDto)          // keeps the selected path; selection gone → same index, clamped
func (f *FileListDomain) Rows() []FileListRowVo             // {Kind: Folder|File|Note; Folder; File *ChangedFileDto; Note string; NoteAmber bool}
func (f *FileListDomain) Selected() (ChangedFileDto, bool)
func (f *FileListDomain) Select(path string) bool; Next() bool; Prev() bool; SelectedIndex() int
func (f *FileListDomain) Title() string                     // "Files · 1/7 viewed · 312 lines left"
func (f *FileListDomain) Has(path string) bool
```

- Groups: files whose folder (`path.Dir`) is `.` first without heading; then one `Folder` row `▾ <dir>/` per folder in
  byte order with its files (files keep the Daemon's path order). Rename label: same folder → `old → new` base names;
  else `<old path> → <new base>`.
- Notes under a file, in this order: `whitespace only` (muted) when `WhitespaceOnly`; `changed since viewed` (amber);
  `large · confirm to open` (amber) when `Large` and not yet confirmed by the page.

```go
// WorktreePickerDomain lists the Current Project's worktrees with what each changed.
func NewWorktreePickerDomain() *WorktreePickerDomain
func (p *WorktreePickerDomain) Apply(worktrees []WorktreeDto, counts map[string]ChangeListDto)  // order of the snapshot
func (p *WorktreePickerDomain) Rows() []PickerRowVo     // {WorktreeID, Owner, Branch, Summary: "3 files" | "no changes" | "…"; Added, Removed int; HasCounts bool}
func (p *WorktreePickerDomain) Select(worktreeID string); Move(delta int); Selected() (WorktreeDto, bool)
```

Counts come from `ListChanges(All, whitespace shown)` per worktree, fetched when the picker opens (one command, one
call per worktree, failures leave that row with `…`).

### 3.8 Syntax colours and tokens (`syntax.go`, `styles.go`)

```go
type SyntaxSpanVo struct { Start, End int; Colour color.Color }   // byte range within one line
type SyntaxColourer struct{}                                        // stateless; injected by value
func (SyntaxColourer) Language(path string) string                  // chroma lexer name for the file name, "text" when none
func (SyntaxColourer) Colour(path string, lines []string) [][]SyntaxSpanVo
```

- Lexer: `lexers.Match(path)` (by file name only; no content analysis), then `chroma.Coalesce`; no lexer → no spans.
  Tokenises the whole version at once (multi-line strings and comments colour correctly) and splits tokens at line
  breaks into per-line byte spans. Lexer errors → no spans (plain text), never an error to the Developer.
- Token → colour (tokens in `styles.go`): keyword / keyword constant / builtin `#38bdf8` (cyan, as in the mock-ups);
  string `#86efac`; number `#fda4af`; comment `#94a3b8` (`#8b9bb4` measured 4.48:1 on the soft green band); type / class `#c4b5fd`; function name `#f1f5f9`; operator /
  punctuation / other `#e2e8f0`. Bands: removed soft `#3a1621`, removed strong `#7a1f35`; added soft `#0f3a2c`, added strong
  `#17694a`; search match `#6b4e0e`, current match `#a16207`; fold row background `#172033`; file bar / toolbar chip
  background `colourBar` (`#1e293b`). Buttons: range filled amber `#f59e0b` / view filled cyan `#38bdf8` / whitespace
  filled `#94a3b8`, all with dark text `#0b1220`; unfilled `#94a3b8` text on `#1e293b`. A unit test asserts every
  syntax colour has contrast ≥ 4.5:1 against the four band colours and the page background.

### 3.9 `ReviewPage` (`review_page.go`) — state and flow

State: `cfg`, `window *WindowDomain`, `changes IChangeProxy`, `settings *ReviewSettingsDomain`, `projectID`,
`worktree WorktreeDto` (zero = nothing chosen), `files *FileListDomain`, `document *FileDocumentDomain`,
`openPath`, `fileState` (loading / lines / withheld / binary / renamed-unchanged / whitespace-hidden / error / none),
`deletedNote bool`, `confirmedLarge map[path]bool`, `cursor`, `search`, `searchTyping bool`, `focusList bool`,
`picker *WorktreePickerDomain`, `pickerOpen bool`, `pendingJump` (none / first change / last change), generation
counters `listGen`, `fileGen`, `pickerGen`, `loadingList`, `loadingFile`, `visible bool`, size.

- **Show(target):** `visible = true`. Target with a worktree id → `choose(worktree from workspace snapshot)` (if the
  snapshot does not know it yet, remember the id and choose on the next `page.SnapshotChangedMsg`). No target and nothing
  chosen → open the picker. Otherwise reload list + open file.
- **Hide():** `visible = false`; search typing ends. State is kept.
- **page.SnapshotChangedMsg** (every refresh, ~1 s): current project id changed → `clear()` (forget worktree, files,
  document, confirmations, search) and, when visible, open the picker; chosen worktree no longer in the snapshot →
  `clear()` + picker; else when visible and no list load in flight → reload list (live refresh) and, when the open file
  is still listed and no file load in flight, reload the open file.
- **Loads** (each a `tea.Cmd`; answers carry the generation; stale answers are dropped):
  - `reviewListMsg{gen, list, err}` → `files.Apply`; first list after choosing → open the selected (first) file; open
    file no longer listed → `deletedNote = true`, document kept (dimmed rendering); listed again → note cleared. Lines
    that arrive only after the list said the file left are dimmed under the note too.
  - `reviewFileMsg{gen, path, change, newVersion, err}` → new `FileDocumentDomain`; when it is a reload of the same
    path: `document.Restore(old.Expanded())` and `cursor.Restore(rows, anchorTakenBeforeReload)`; otherwise cursor to
    top (or `pendingJump`). `change.LinesWithheld` → withheld screen. File kind Deleted while it was listed as non-deleted
    when opened → note "deleted while you were reading · ] next file" on top of its lines.
  - Opening a file runs `GetFileChange` then, unless binary / withheld / no sections, `GetNewVersion` — both in one Cmd.
- **Choose worktree:** `worktree = w`, files reset, focus changes area, list load.
- **Settings keys** `a`/`c`/`u` (range), `i` (whitespace) → reload list and the open file (cursor restored by anchor);
  `s` → toggle the chosen view when width ≥ 120, else status `split needs 120 columns` (`statusMsg`, warning).
- **v:** `MarkViewed` / `UnmarkViewed` for the open file (uses the listed `Viewed`), then reload list.
- **n/N:** search kept → `search.Next/Prev` + `cursor.Goto`; else `cursor.NextChange`; none left → next file in list
  order that is not the open one: open it with `pendingJump = first` (a file without changes is shown and the next `n`
  continues past it); no file left → status `no later changes` (`no earlier changes` for `N`, `pendingJump = last`).
- **]/[** open next / previous file (list selection follows); on the withheld screen `enter` → `confirmedLarge[path] =
  true` and reload with `IncludeLarge`.
- **enter** on a fold row → `document.Expand(fold)`; rows rebuilt; cursor stays on the first expanded line.
- **tab** toggles `focusList`. List focused: `j/k/↑/↓` move the selection and open the selected file at once; `enter`
  focuses the changes area. Changes focused: `j/k/↑/↓` cursor, `ctrl+d/ctrl+u` half page, `g/G` top / bottom, `←/→`
  sideways.
- **/** starts `searchTyping`; while typing: printable runes append, backspace deletes, `enter` ends typing (keeps marks,
  goes to the first match), `esc` closes search. Search kept: `esc` closes it.
- **w** opens the picker (selection on the current worktree); picker keys: `↑/↓/j/k` move, `enter` choose, `esc` close
  (nothing chosen → page says "Reviewing nothing yet · w pick a worktree").
- **Every other key** (including `m`, `x`, `d`, `f`) → no-op, no status (read-only page).
- `RunAction` → `(nil, false)` for every id (merge / stop / review stay on the Agents page; the frame's existing refusal
  "select an agent first" applies). `Typing()` → `("", false)`. `HandlePaste` → appends to the search while typing.
- **`IInputCapture`** (optional capability, `repository.go`):

  ```go
  // IInputCapture is implemented by a page that sometimes owns a text input; while it does, every key except
  // alt+1-3 and ctrl+c goes to the page.
  type IInputCapture interface { CapturesInput() bool }
  ```

  `ReviewPage.CapturesInput()` = `searchTyping`. The frame type-asserts it; pages without it behave as today.
- **KeyHints** (exact strings, PRD §5): picker / changes focused / list focused / search typing / search kept / withheld
  (`enter open anyway` first) — strings in `key_hints.go` style constants inside `review_page_keys.go`'s catalogue.
  `HelpKeys` = the changes-focused list plus `g/G top/bottom · ctrl+d/u half page · ←/→ sideways · enter expand`.

---

## 4. Screen geometry (binding — the golden views follow it)

Page area `W × H` (the frame gives `height − 2`). Colours per §3.8.

1. **Row 0 — toolbar.**
   - Nothing chosen: ` Reviewing` (muted) + ` nothing yet` (text).
   - Chosen, `W ≥ 120`: left = ` ` + chip `<owner> ▾` (bold text on `colourBar`, one space padding each side) + ` ` +
     `<branch> → <base>` (muted). Right = `range ` (muted) + buttons ` All `, ` Committed `, ` Uncommitted ` separated by
     one space + `  │  ` (muted) + `view ` + ` Split ` ` Unified ` + `  │  ` + `whitespace ` + ` Show ` ` Hide ` + one
     trailing space. Filled button per §3.8; the right block is right-aligned; the gap is spaces.
   - `W < 120`: the view group is `view ` + filled ` Unified ` + ` auto: terminal is <W> cols` (muted) — `W` is the
     window width (the frame gives the page the full width). If left + right
     does not fit, drop `<branch> → <base>`; if still not, drop the group labels `range ` / `view ` / `whitespace `.
     Owner `""` (worktree without an owner) → the chip shows the branch.
2. **Rows 1 … H−1 (or H−2 when the search line shows) — panes**, side by side, both drawn with the frame's `pane()`
   helper (normal border, amber when focused):
   - File list width `F = 40` when `W ≥ 110`, else `max(26, W/3)`; changes pane width `W − F` (40 so the title
     "Files · N/M viewed · L lines left" fits whole up to 35 characters; longer titles end with "…").
   - File list title = `FileListDomain.Title()`; changes pane title empty (top border is plain `┌───┐`).
3. **File list row** (inner width `F−2`): column 0 gutter (`▌` amber on the selected row whether or not the list is
   focused, as in the mock-ups), column 1 space, column 2 tick (`✓` emerald or space), column 3 space, column 4 status
   letter (M amber, A emerald, D rose, R cyan, B secondary), column 5 space, name from column 6; counts right-aligned
   ending one column before the inner edge: `+a` emerald, space, `−r` rose, or `binary` (secondary). Viewed rows: name
   and counts muted. The selected row has background `colourBar` across the inner width. Folder row: column 2 `▾`,
   column 4 `<dir>/` (secondary). Note row: text from column 6. The list scrolls to keep the selection visible.
4. **Changes pane inner** (width `C = W − F − 2`):
   - Row 0 — **file bar** (background `colourBar`): ` <letter> <path>` (path bold; rename `old → new`) ` +a −r`; right:
     `<Language> · □ viewed (v) ` or `<Language> · ✓ viewed (v) ` (✓ emerald). Language `text` for plain / binary.
   - Rows 1… — the document rows from the cursor's `Top`, or a screen (below).
   - **Number column width** `N = max(2, digits(document.MaxNumber()))`. **Prefix** of a line side = 1 column (cursor
     bar `▌` amber on the Current Line in the leftmost side, else space) + number right-aligned in `N` + space + marker
     (`−` rose on removed, `+` emerald on added, space) + space → `N + 4` columns, rendered on the line's band.
   - **Split:** left side width `L = (C − 1) / 2`, divider `│` (border colour) one column, right side `C − 1 − L`.
     Text width per side = side − (N + 4). A blank side (`nil`) is spaces without band.
   - **Unified:** one side of width `C`; number = old number for removed, new number otherwise.
   - **Fold row:** full width `C`, background `#172033`: cursor column + `⋯ <Count> unchanged lines · enter to expand`
     (secondary), padded.
   - **Note row:** full width, amber text after the cursor column.
   - Deleted-while-reading document: every line rendered muted without bands, note row first.
   - **Screens** instead of rows (centred in rows 1…): withheld → `This file changed <a+r> lines.` (bold), `Opening it
     may take a moment.` (secondary), blank, ` enter  open anyway ` (amber background, dark bold) + 3 spaces + ` ]  next
     file ` (`colourBar` background, secondary); binary → `binary file changed (<old> → <new>), no line view` with sizes
     as `12.4 KB` (1 decimal, KB = 1024 bytes; `<1 KB` → `<n> B`; MB likewise); one side missing → `binary file added
     (<new>), no line view` / `binary file deleted (<old>), no line view`; status letters bold; language name with its first
     letter upper-case; the bottom line drops whole trailing hints that do not fit (never ends with `…`); renamed without changes → `renamed, content unchanged`; whitespace-only with whitespace hidden → `only
     whitespace changed · press i to show it`; empty list → `No changes`; loading → `loading…` (muted); error → the
     message (rose).
5. **Search line** (row H−1 of the page area, full width, background `colourBar`): ` /<query>` amber (+ `▏` while typing)
   then two spaces and the status `match i of N · n next · N previous · esc close` / `no matches` (secondary).
6. **Picker box:** centred horizontally in the page area, top at row `max(1, (H − boxHeight)/3)`; width
   `min(W − 4, max(58, content + 6))`; normal border amber, title ` Pick a worktree to review ` amber bold drawn into the
   top border after `─`. Inner: blank row; per worktree one row then one blank row: gutter `▌` amber on the selected row
   (row background `colourBar`), space, owner (bold on selected, text otherwise) padded to the widest owner + 3, branch
   (muted) padded to the widest branch + 3, summary `3 files` (text) + `  ` + `+71` emerald + ` ` + `−2` rose, or
   `no changes` (muted); then a blank row and `Only worktrees of <project> are listed.` (muted), or for no worktrees the
   single row `No worktrees in <project> yet.`. The rest of the page area stays empty (no panes) while nothing is chosen;
   when opened over a review (w), the box is drawn over the panes.

All names (owner, branch, project, paths) go through `TerminalTextSanitizer.SanitizeLine` before drawing; line texts go
through the renderer's control-rune rule.

---

## 5. Component Relationships

```mermaid
flowchart TD
    New[tui.New] --> Frame[Model frame]
    Frame -->|IPage / IInputCapture| RP[ReviewPage]
    Frame --> Scope[KeyScopeDomain + FocusPageInput]
    Agents[AgentsPage d] -->|pageSwitchMsg 3 + worktree| Frame
    RP --> WS[WindowDomain snapshot: worktrees, current project]
    RP --> CP[IChangeProxy = DaemonProxy]
    CP -->|Connect over UDS| CS[(ChangeService)]
    RP --> Set[ReviewSettingsDomain]
    RP --> FL[FileListDomain]
    RP --> PK[WorktreePickerDomain]
    RP --> Doc[FileDocumentDomain]
    Doc --> Syn[SyntaxColourer chroma]
    Doc --> Line[ReviewLineDomain.Render]
    RP --> Cur[ReviewCursorDomain]
    RP --> Srch[ReviewSearchDomain]
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirements:** (1) comments / notes to the agent on a line; (2) review the project folder or
  another base; (3) a push-based change feed instead of polling; (4) word-wrap instead of sideways scrolling;
  (5) more syntax languages / themes.
- **Where they land:** (1) the cursor already names a line (`LineAnchorVo`) — a note action reads it and calls a new
  proxy method; rows can carry inline note rows (`RowNote` exists). (2) a new `ChangeRangeVo` value → one toolbar button
  in `ReviewSettingsDomain` + the Daemon range. (3) replace the `page.SnapshotChangedMsg` trigger in `ReviewPage` with the
  feed's message; reload + anchor restore stay. (4) `ReviewLineDomain.Render` is the only place that cuts lines.
  (5) `SyntaxColourer` + the token table in `styles.go` only.
- **Do not hardcode:** `foldThreshold`, the split width `120`, sideways step `8`, tab width `4`, file-list width rule —
  named constants in `review_settings.go` / `review_document.go`; colours only in `styles.go`; hint strings only in the
  page's hint catalogue.
- **Known debt:** polling reload of the open file every refresh while the page is visible (one `GetFileChange` +
  `GetNewVersion` per second — fine locally); search does not look inside folds; whole new version fetched per load
  (bounded by the Daemon's 5000-line large rule for changed lines, not for file length).

---

## 7. Testing Notes

- **Unit (imple-agent):** `FileDocumentDomain` table (fold 34 / 11 / 9 at the end, gap of 8 shown, 9 folded, expand,
  split pairing m≠n with blank sides, unified order, deleted / added files, whitespace note, syntax spans placed on the
  right numbers on both sides); `ReviewLineDomain.Render` (tab expansion + Changed Words offsets, wide characters,
  control runes → `�`, `›` / `‹` cut marks, padding to width, band precedence); `ReviewCursorDomain` (move / page /
  next-prev change / anchor restore after lines inserted above and below); `ReviewSearchDomain`; `FileListDomain`
  (grouping, rename labels, notes order, selection kept by path, title); `WorktreePickerDomain`; `ReviewSettingsDomain`
  (119 / 120, remembered split); `SyntaxColourer` (Go keywords / strings / comments, multi-line comment, unknown file →
  none, contrast test); `KeyScopeDomain` `FocusPageInput` rows; `ReviewPage` with `MockChangeProxy` + workspace
  snapshots asserting `View()` text and mock calls (live reload keeps the anchor, stale generation dropped, project
  switch clears, `m` does nothing, `s` refused below 120); frame bottom line (globals omitted when they do not fit).
- **Acceptance (ac-agent), `test/acceptance/review_test.go`:**
  - Real daemon (harness), project registered through `ProjectService`, worktrees created through `WorktreeService`
    (owner name = the "agent" name, e.g. `auth-worker`), files written / committed with plain git in the worktree
    folder (see `changes_test.go` helpers). For `d` from the Agents page use the workspace rig's sub-agent (its worktree
    is the agent's working directory; see `workspace_test.go` / `orchestrator_test.go`).
  - Drive `tui.New(tui.Config{HTTPClient, BaseURL, SocketPath, Home, ExecutablePath, MergeEnabled: true,
    RefreshInterval: 200ms, RetryInterval: 200ms, CountsInterval: 300ms})` in a real `tea.Program` with raw-byte input
    (`io.Pipe`) and output into a `vt.NewEmulator` exactly as `openWindowSized` in `workspace_test.go` (reuse it; teatest
    is not used). Keys as raw bytes: `"\x1b3"` alt+3, `"n"`, `"/"`, `"\r"`, `"\t"`, `"\x1b[C"` →, escape through
    `prog.Send(tea.KeyPressMsg{Code: tea.KeyEscape})` like the workspace tests.
  - Colours are asserted on emulator cells (`CellAt(x, y).Style` fg / bg) against the §3.8 tokens (e.g. a Changed Word
    cell has the strong band background, a neighbouring cell the soft one).
  - **Golden views:** a fixed sample worktree (one Go file with a `timeout = 30 → 60` change, a 2-for-1 change, a long
    line, and 40 unchanged lines between changes) rendered at 160 × 46 (split) and 112 × 46 (unified); the screen text
    (`window.lines()`, trailing spaces trimmed) is compared with `test/acceptance/testdata/review/split-160.golden` and
    `unified-112.golden`. The expected files are written by hand from §4's geometry; `-update` (flag in the test) only
    rewrites them deliberately after a reviewed spec change.
  - Live scenarios edit files in the worktree folder while the window runs and poll the screen up to 5 s.

---

## 8. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 The picker shows by itself when nothing is chosen | `ReviewPage.Show` → picker · `WorktreePickerDomain` + `ListChanges` counts · §4.1, §4.6 · hints |
| US-01 Choosing a Worktree in the picker | picker `enter` → `choose` → list → first file · toolbar §4.1 |
| US-01 w opens the picker again | `w` → picker (selection = current) · `esc` closes |
| US-01 d on an agent tile opens that agent's Worktree | existing `AgentsPage.review` `pageSwitchMsg{3, target}` → `ReviewPage.Show(target)` |
| US-01 A Worktree without Changes | `FileListDomain.Title` · "No changes" screen §4.4 |
| US-01 Switching project clears the page | `page.SnapshotChangedMsg` project id change → `clear()` + picker |
| US-01 A project without Worktrees | `WorktreePickerDomain` empty → "No worktrees in <project> yet." |
| US-02 The toolbar of a wide terminal | `review_page_view` toolbar §4.1 · `ReviewSettingsDomain` · §3.8 buttons |
| US-02 All Changes hold committed and uncommitted files | `ReviewSettingsDomain` default All · `ListChanges` |
| US-02 c shows committed Changes only, u uncommitted only | keys a/c/u → settings → reload |
| US-03 Split view at 160 columns | `ReviewSettingsDomain.EffectiveView` · `FileDocumentDomain.Rows(split)` · §4.4 |
| US-03 s switches to the unified view | `s` → settings toggle |
| US-03 119 columns is unified automatically | `EffectiveView(119)` · toolbar `auto: terminal is 119 cols` · `s` refusal status |
| US-03 120 columns is split | `EffectiveView(120)` |
| US-03 The view follows a resize | `tea.WindowSizeMsg` → effective view recomputed, chosen view remembered |
| US-04 Only the changed word carries the strong band | Daemon Changed Words · `ReviewLineDomain.Render` band precedence |
| US-04 A Go file is coloured and the bands stay distinct | `SyntaxColourer` · §3.8 tokens + contrast test · `Render` (fg syntax, bg band) |
| US-04 Line numbers on both sides and a blank side for an added line | `FileDocumentDomain` split pairing rule 3 · §4.4 prefix |
| US-04 A long unchanged stretch is folded | `FileDocumentDomain` rules 1–2 · fold row §4.4 |
| US-04 Enter expands a fold | `enter` on fold row → `Expand` · new-version lines carry both numbers |
| US-04 A short unchanged stretch is not folded | Daemon section merge (≤ 6) · rule 2 (gap ≤ 8 shown) |
| US-04 Unchanged lines before the first change are folded | rule 1 (gap from line 1) |
| US-04 A long line is cut and can be scrolled sideways | `Render` `›` / `‹` · `cursor.Sideways(±8)` |
| US-04 Whitespace hidden turns a re-indented line into no change | `i` → `IgnoreWhitespace` · whitespace-hidden screen · list note `whitespace only` |
| US-05 n continues into the next file | `cursor.NextChange` → next file with `pendingJump = first`; `N` → `pendingJump = last` |
| US-05 n after the last change of the last file | status `no later changes` |
| US-05 ] and [ move between files | `FileListDomain.Next/Prev` → open file |
| US-05 tab moves the focus between the file list and the changes | `focusList` · `pane(focused)` amber border · list j/k opens at once |
| US-05 The bottom line lists the keys of the focused part | page hint catalogue · frame bottom line (globals only when they fit) |
| US-06 Searching marks every match | `ReviewSearchDomain` · `Render` match background · search line §4.5 |
| US-06 n and N move between matches | search kept → `Next/Prev` · `Status` |
| US-06 Keys type into the search line | `IInputCapture` → `FocusPageInput` → PageKey (q not quit) |
| US-06 esc closes the search | `esc` → search cleared, n back to changes |
| US-06 A search without matches | `Status` → `no matches` |
| US-07 Each kind of change has its letter | `FileListDomain` rows · §4.3 letters / counts / rename label / folder rows |
| US-07 v ticks the open file | `v` → `MarkViewed` → reload list · title · file bar `✓ viewed (v)` · `UnmarkViewed` |
| US-07 An edit by the agent withdraws the tick | live list reload · `ChangedSinceViewed` note (amber) |
| US-07 A large file needs confirming | `LinesWithheld` → withheld screen · `enter` → `IncludeLarge` · `]` next file · list note |
| US-07 Special files explain themselves | screens §4.4 (renamed unchanged, binary sizes) |
| US-08 Lines added further down keep the reader's place | live reload · `cursor.Anchor/Restore` |
| US-08 The open file is deleted by the agent | list reload → `deletedNote` · deleted rendering + note §4.4 |
| US-08 A new file appears unviewed | live list reload · `FileListDomain.Apply` keeps selection by path |
| US-08 The page changes nothing | `HandleKey` default no-op · `RunAction` false · proxy has no writing method besides Viewed Marks |

---

## 9. Risks & Open Decisions

- **Mock-up vs Daemon on unpaired lines:** the mock-ups draw some wholly new lines with the strong band; the Daemon gives
  unpaired lines no Changed Words, so they keep the soft band only (BRIEF rule "the exact changed words"). Recorded in
  BRIEF Assumptions.
- **Global hints rule** changes the frame's bottom line for every page when the page hints are long (they are dropped
  instead of cut with "…"); the Agents page's hints fit at 160 columns, so its tests are unaffected.
- **Parallel Terminals page:** expected merge points `tui/config.go` (`pages` slice — keep both pages),
  `tui/repository.go` / `repository_mock.go` / `key_scope.go` (additive). No shared new types.
- **chroma lexers** are matched by file name only; `go.sum` gets the chroma module (pure Go, no cgo).
