# Worktree Changes and Viewed Marks — Architecture Design

**Status:** Confirmed (autonomous run)
**Source PRD:** `.sdd/2026-12-09-diff-content/PRD.md`
**Tech context:** Go 1.27 · package-by-feature · Connect-RPC over UDS · GORM + SQLite (`AutoMigrate`) · git CLI.
Binding conventions: `.sdd/2026-12-09-skeleton/ARCH.md` §6 (proto layout, `Register(mux, Deps)`, domain errors,
harness), `.sdd/2026-12-09-worktree-lifecycle/ARCH.md` (Worktree records, `git.WorktreeProxy`),
`.sdd/2026-12-09-merge-attach/ARCH.md` (Diff Summary, throw-away index in `DiffStats`).

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** a new `change` feature that answers a Worktree's Changes (file list, one file's Changed Sections
  with Changed Words, unchanged lines on demand) for a named Project in three Ranges, and stores Viewed Marks with a
  content fingerprint — exposed as `ChangeService` and `cajex worktree changes|viewed`, with every git touch behind a
  consumer-side `change.IWorktreeProxy` implemented by the existing `git.WorktreeProxy`.
- **Guiding principle:** **git produces raw facts; the domain produces meaning.** The proxy only runs git and
  normalises its output (paths, kinds, counts in both whitespace modes, hunks with raw line texts, blob sizes, folder
  fingerprints). Every rule the owner is picky about — line numbering, section bounds, line pairing, Changed Words,
  whitespace-only, large, viewed state, totals, range validation — lives in pure domain models that are unit-tested
  table-by-table without git. A future reader (the Review page, an MCP tool for agents) only adds a delivery.

### Why a new feature package (not more of `internal/worktree`)
The worktree feature owns lifecycle (create / remove / merge / GC); its `IWorktreeProxy` already has 20 methods and its
use case is shared by the orchestrator. Changes have a different reason to change (reading quality), their own aggregate
(Viewed Mark) and a large pure domain (diff numbering, word diff). Putting them in `internal/change` keeps both packages
deep and keeps the worktree mocks stable for features running in parallel. Git access still goes through **one git
proxy for worktrees** (`git.WorktreeProxy`), which simply also implements the consumer-side `change.IWorktreeProxy`.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `proto/cajex/change/v1/change.proto` + `gen/cajex/change/v1/...` | **Add** | `ChangeService` contract (§3.1); regenerate with `go generate ./...` |
| `internal/change/` | **Add** | entity, domain, dto, repository (interfaces), mocks, usecase, delivery (§3.2) |
| `internal/infrastructure/git/worktree_change_proxy.go` | **Add** | `WorktreeProxy` methods implementing `change.IWorktreeProxy` (§3.3) — same struct, second file to keep each file readable |
| `internal/infrastructure/git/worktree_proxy.go` | **Modify** | extract the throw-away-index routine of `DiffStats` into a private helper shared with the change methods; `DiffStats` behaviour unchanged |
| `internal/infrastructure/sqlite/viewed_mark_repository.go` | **Add** | `ViewedMarkRepository`; constructor AutoMigrates `change.ViewedMark` |
| `internal/worktree/usecase.go` | **Modify** | add `Get(ctx, worktreeID) (WorktreeDto, error)` — the change feature's `IWorktreeReader` |
| `cmd/cajex/daemon.go` | **Modify** | `registerFeatures`: one block wiring `change.Register` (after project and worktree) |
| `cmd/cajex/changes.go` | **Add** | `runWorktreeChanges`, `runWorktreeViewed` CLI clients (§3.4) |
| `cmd/cajex/worktree.go` | **Modify** | dispatch `changes` / `viewed` to the new file; usage text gains two lines |
| `test/acceptance/changes_test.go` | **Add** (ac-agent) | one subtest per PRD scenario |
| `proto/cajex/worktree/v1`, `DiffWorktree`, `cajex worktree diff` | **Not touched** | existing Diff Summary keeps its exact contract and output (merge tests use it) |
| `tui/` | **Not touched** | Review page is a later feature (R2) |
| Worktree removal / GC | **Not touched** | marks of a removed Worktree are never shown again (identifiers are never reused); deleting their rows is deferred (§6) |

---

## 3. New Classes / Modules

### 3.1 Proto — `proto/cajex/change/v1/change.proto` (package `cajex.change.v1`)

```proto
service ChangeService {
  rpc ListChanges(ListChangesRequest) returns (ListChangesResponse);
  rpc GetFileChange(GetFileChangeRequest) returns (GetFileChangeResponse);
  rpc GetUnchangedLines(GetUnchangedLinesRequest) returns (GetUnchangedLinesResponse);
  rpc MarkViewed(MarkViewedRequest) returns (MarkViewedResponse);
  rpc UnmarkViewed(UnmarkViewedRequest) returns (UnmarkViewedResponse);
}

enum ChangeRange {
  CHANGE_RANGE_UNSPECIFIED = 0;   // treated as ALL
  CHANGE_RANGE_ALL = 1;
  CHANGE_RANGE_COMMITTED = 2;
  CHANGE_RANGE_UNCOMMITTED = 3;
}

enum ChangeKind {
  CHANGE_KIND_UNSPECIFIED = 0;
  CHANGE_KIND_ADDED = 1;
  CHANGE_KIND_MODIFIED = 2;
  CHANGE_KIND_DELETED = 3;
  CHANGE_KIND_RENAMED = 4;
}

enum LineKind {
  LINE_KIND_UNSPECIFIED = 0;
  LINE_KIND_UNCHANGED = 1;
  LINE_KIND_REMOVED = 2;
  LINE_KIND_ADDED = 3;
}

message ChangedFile {
  string path = 1;                 // new path; the old path when deleted
  string old_path = 2;             // set only when renamed
  ChangeKind kind = 3;
  bool binary = 4;
  optional int64 old_size = 5;     // bytes; binary only; absent when added
  optional int64 new_size = 6;     // bytes; binary only; absent when deleted
  int32 added_lines = 7;           // in the requested whitespace mode; 0 for binary
  int32 removed_lines = 8;
  bool whitespace_only = 9;        // same value in both whitespace modes
  bool large = 10;                 // added + removed > 5000
  bool viewed = 11;
  bool changed_since_viewed = 12;
}

message ListChangesRequest {
  string project = 1;              // identifier or Display Name
  string worktree_id = 2;
  ChangeRange range = 3;
  bool ignore_whitespace = 4;
}
message ListChangesResponse {
  repeated ChangedFile files = 1;  // sorted by path (byte order)
  int32 file_count = 2;
  int32 added_lines = 3;
  int32 removed_lines = 4;
  int32 viewed_count = 5;
  int32 lines_left = 6;            // added + removed of files not viewed
}

message WordRange {                // byte offsets into DiffLine.text, end exclusive
  int32 start = 1;
  int32 end = 2;
}
message DiffLine {
  LineKind kind = 1;
  int32 old_number = 2;            // 0 = none (added line)
  int32 new_number = 3;            // 0 = none (removed line)
  string text = 4;                 // without the line break; invalid UTF-8 replaced by U+FFFD
  repeated WordRange changed_words = 5;  // sorted, non-overlapping
  bool no_final_newline = 6;
}
message ChangedSection {
  int32 old_start = 1;             // git hunk header numbers; 0 when old_count is 0
  int32 old_count = 2;
  int32 new_start = 3;
  int32 new_count = 4;
  repeated DiffLine lines = 5;
}

message GetFileChangeRequest {
  string project = 1;
  string worktree_id = 2;
  string path = 3;                 // the path as listed
  ChangeRange range = 4;
  bool ignore_whitespace = 5;
  bool include_large = 6;
}
message GetFileChangeResponse {
  ChangedFile file = 1;
  repeated ChangedSection sections = 2;   // empty for binary, withheld large, whitespace-only with whitespace ignored
  bool lines_withheld = 3;                // true when large and include_large is false
}

message GetUnchangedLinesRequest {
  string project = 1;
  string worktree_id = 2;
  string path = 3;
  ChangeRange range = 4;
  bool ignore_whitespace = 5;
  int32 from_line = 6;             // new-version numbers, inclusive
  int32 to_line = 7;
}
message GetUnchangedLinesResponse {
  repeated DiffLine lines = 1;     // kind UNCHANGED, or ADDED (old_number 0) for an added line inside the range
}

message MarkViewedRequest { string project = 1; string worktree_id = 2; string path = 3; }
message MarkViewedResponse {}
message UnmarkViewedRequest { string project = 1; string worktree_id = 2; string path = 3; }
message UnmarkViewedResponse {}
```

Errors (domain errors mapped by `rpcerror`): `project.ErrProjectNotFound` (NotFound "project not found"),
`worktree.ErrWorktreeNotFound` (NotFound "worktree not found"), `worktree.ErrBaseBranchNotFound`,
`change.ErrFileNotChanged` (NotFound "file not changed"), `change.ErrLineRangeNotValid` (InvalidArgument "line range is
not valid"), `change.ErrPathOutsideWorktree` (InvalidArgument "path is not inside the worktree").

### 3.2 `internal/change/`

| Name | File | Kind | Responsibility | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `ViewedMark` | `entity.go` | Entity | `WorktreeID` + `Path` (composite primary key), `Fingerprint`, `MarkedAt`. `ToDomain()` | — | US-07 |
| `ChangeRange`, `ChangeKind`, `LineKind` | `domain.go` | enums | `ChangeRangeAll` (zero value = All), `Committed`, `Uncommitted`; kinds; line kinds | — | US-01, US-04 |
| `FilePathVo` | `domain.go` | VO | `NewFilePathVo(raw)` refuses "", absolute paths, and any path whose `path.Clean` differs or starts with `../` / is `..` (`ErrPathOutsideWorktree`); slash-separated | — | US-07 outside-path |
| `ViewedMarkDomain` | `domain.go` | Domain | `State(currentFingerprint) (viewed, changedSinceViewed bool)`; `ToEntity()` | — | US-07 |
| `ChangedFileDomain` | `domain.go` | Domain | `NewChangedFileDomain(file ChangedFileDto, ignoreWhitespace bool, mark *ViewedMarkDomain, currentFingerprint string)`. Picks the counts of the mode; `IsWhitespaceOnly()` = text ∧ (added+removed shown) > 0 ∧ (added+removed ignoring) = 0; `IsLarge()` = text ∧ added+removed (chosen mode) > 5000 (`largeFileThreshold` const); viewed state; `ChangedLines()`; `ToDto()` | `ViewedMarkDomain` | US-04, US-05, US-06, US-07 |
| `ChangeListDomain` | `domain.go` | Domain | holds `[]ChangedFileDomain` sorted by path; totals: files, added, removed, viewed, lines left; `ToDto()` | `ChangedFileDomain` | US-01, US-07 counts |
| `FileDiffDomain` | `domain.go` | Domain | `NewFileDiffDomain(hunks []DiffHunkDto, ignoreWhitespace bool)`. `Sections() []ChangedSectionDto`: numbers every line from the hunk headers (unchanged: both; removed: old; added: new), carries `NoFinalNewline`, and for each run of removed lines followed by added lines **pairs lines** (below) and attaches Changed Words. `UnchangedLines(newContent []byte, from, to int) ([]DiffLineDto, error)`: validates `from ≥ 1 ∧ to ≥ from` (`ErrLineRangeNotValid`), clips to the last line, and maps each new number to its old number (inside a hunk: from the hunk's lines; outside: `old = new − Σ(newCount − oldCount)` of the hunks before it) | `ChangedWordsDomain` | US-02, US-03 |
| `ChangedWordsDomain` | `domain.go` | Domain | `NewChangedWordsDomain(oldText, newText string, ignoreWhitespace bool)`: tokenises, runs LCS on tokens, exposes `Similarity() float64`, `OldRanges()`, `NewRanges() []WordRangeDto` | — | US-02 words, US-05 indentation |
| DTOs | `dto.go` | DTO | request DTOs (`ChangeQueryDto{Project, WorktreeID, Range, IgnoreWhitespace}`, `FileChangeQueryDto{ChangeQueryDto, Path, IncludeLarge}`, `UnchangedLinesQueryDto{ChangeQueryDto, Path, FromLine, ToLine}`, `ViewedMarkQueryDto{Project, WorktreeID, Path}`), proxy DTOs (`GitChangeQueryDto{CheckoutPath, BaseBranch, Range, IgnoreWhitespace}`, `GitFileQueryDto{GitChangeQueryDto, Path, WithNewContent}`, `ChangedFileDto`, `DiffHunkDto`, `DiffHunkLineDto`, `FileDiffDto`), answer DTOs (`ChangeListDto`, `ChangedFileViewDto`, `FileChangeDto`, `ChangedSectionDto`, `DiffLineDto`, `WordRangeDto`) | — | all |
| `IWorktreeProxy`, `IViewedMarkRepository`, `IWorktreeReader`, `IProjectReader` | `repository.go` | interfaces | consumer-side (below) | — | — |
| mocks | `repository_mock.go` | testify mocks | one per interface | — | unit tests |
| `ChangeUseCase` | `usecase.go` | UseCase | `ListChanges`, `GetFileChange`, `GetUnchangedLines`, `MarkViewed`, `UnmarkViewed`; one private `resolve` shared by all five | all four interfaces | all |
| `Handler`, `Register`, `Deps` | `delivery.go` | Delivery | proto ↔ DTO, `rpcerror` interceptor | `ChangeUseCase` | all |

**Consumer-side interfaces (`repository.go`):**

```go
// IWorktreeProxy is every touch of git and of a Worktree folder the change feature needs.
type IWorktreeProxy interface {
	PathExists(ctx context.Context, path string) bool
	// ListChangedFiles lists the Range's changed files, sorted by path, each with counts in both whitespace modes.
	// A missing base branch (Ranges All and Committed) returns worktree.ErrBaseBranchNotFound.
	ListChangedFiles(ctx context.Context, query GitChangeQueryDto) ([]ChangedFileDto, error)
	// ReadFileDiff returns one listed file (matched by its listed path) with its hunks, and the new version's content
	// when asked. A path the Range did not change returns ErrFileNotChanged.
	ReadFileDiff(ctx context.Context, query GitFileQueryDto) (FileDiffDto, error)
	// Fingerprints returns, per relative path, a fingerprint of the file in the folder ("absent" when missing).
	// Links are never followed.
	Fingerprints(ctx context.Context, checkoutPath string, paths []string) (map[string]string, error)
}

type IViewedMarkRepository interface {
	Save(ctx context.Context, mark *ViewedMark) error            // insert or replace (worktree, path)
	Delete(ctx context.Context, worktreeID, path string) error   // nothing to delete is fine
	ListByWorktree(ctx context.Context, worktreeID string) ([]ViewedMark, error)
}

type IWorktreeReader interface {
	Get(ctx context.Context, worktreeID string) (worktree.WorktreeDto, error)  // worktree.ErrWorktreeNotFound
}

type IProjectReader interface {
	Get(ctx context.Context, reference string) (project.ProjectDto, error)     // project.ErrProjectNotFound
}
```

**Proxy DTO shapes:**

```go
type ChangedFileDto struct {
	Kind                      ChangeKind
	Path, OldPath             string   // OldPath only for renamed
	Binary                    bool
	OldSize, NewSize          *int64   // binary only
	AddedLines, RemovedLines  int      // whitespace shown
	AddedLinesIgnoringWhitespace, RemovedLinesIgnoringWhitespace int
}
type DiffHunkLineDto struct { Kind LineKind; Text string; NoFinalNewline bool }
type DiffHunkDto struct { OldStart, OldCount, NewStart, NewCount int; Lines []DiffHunkLineDto }
type FileDiffDto struct { File ChangedFileDto; Hunks []DiffHunkDto; NewContent []byte }
```

**`ChangeUseCase` flow:**

```
resolve(project, worktreeID):
  project := projects.Get(project)                         → ErrProjectNotFound
  wt := worktrees.Get(worktreeID)                          → ErrWorktreeNotFound
  wt.RepositoryPath != project.RootPath                    → ErrWorktreeNotFound  (never reveal the other project)
  !proxy.PathExists(wt.CheckoutPath)                       → ErrWorktreeNotFound
ListChanges:   files := proxy.ListChangedFiles; marks := repo.ListByWorktree;
               fingerprints := proxy.Fingerprints(only paths that have a mark);
               ChangeListDomain(...).ToDto()
GetFileChange: path := NewFilePathVo; diff := proxy.ReadFileDiff; mark/fingerprint for that path;
               file := ChangedFileDomain; sections := FileDiffDomain.Sections() unless binary,
               or large ∧ !IncludeLarge (→ lines_withheld)
GetUnchangedLines: path; diff := proxy.ReadFileDiff(WithNewContent); FileDiffDomain.UnchangedLines(...)
MarkViewed:    path; fp := proxy.Fingerprints([path]); repo.Save(ViewedMarkDomain{…, fp, now}.ToEntity())
UnmarkViewed:  path; repo.Delete
```

Both `RepositoryPath` (git `--show-toplevel`) and `RootPath` (`TopLevel`, symlinks resolved) are resolved paths; the
imple adds a unit test of the mismatch case and the acceptance suite covers the match through real temp folders
(macOS `/var` → `/private/var`). If they ever differ only by symlinks, compare after `filepath.EvalSymlinks` inside
the proxy, never by loosening the rule.

#### Line pairing and Changed Words (the picky part — exact rules)

- **Tokens:** a maximal run of letters / digits / `_` (Unicode `IsLetter` / `IsDigit`); a maximal run of whitespace
  (space, tab, `\r`) is **one** token; every other rune is its own token.
- **LCS** on the token sequences, **weighted by the rune length of each matched non-whitespace token** (so the
  alignment keeps the most shared visible characters, not the most tokens; matched whitespace tokens weigh 0 but still
  align). When `ignoreWhitespace`, whitespace tokens are removed from both sequences before LCS, so a whitespace
  difference is never a Changed Word. Unmatched tokens are changed. A whitespace token lying between two changed tokens
  on the same side is marked with them — **in both whitespace settings** (PRD §4; ruling on CONTRACT BR-04) — and
  adjacent changed tokens merge into one range; whitespace at the start or end of a range is never marked on its own
  when whitespace is ignored. Ranges are UTF-8 byte offsets into the (sanitised) text.
- **Similarity** = 2 × (runes of matched non-whitespace tokens, from the weighted LCS) ÷ (non-whitespace runes of old +
  of new). Both lines without visible runes → 1. One without → 0. Example: `longidentifier x y z` →
  `x y z longidentifier` shares 14 of 17 visible runes per side → 0.82, paired.
- **Pairing a run** (m removed lines followed by n added lines in one hunk): order-preserving alignment maximising the
  sum of similarities over pairs with similarity ≥ 0.5 (DP over m×n). The matrix computes **only the similarity**
  (visible-token weighted LCS); full Changed Word ranges are computed only for the chosen pairs. When m×n > 10 000, or
  when the matrix would cost more than 20 000 000 token comparisons (Σ over cells of visible tokens old × new), the run
  falls back to pairing the i-th removed with the i-th added line, still requiring ≥ 0.5. **One comparison budget of
  20 000 000 token comparisons covers the whole file** (matrix, fallback similarities and Changed Word ranges alike);
  once it is spent, every remaining pair is judged and marked by common prefix/suffix trimming only (linear), so the
  total work of opening a file is bounded. Target (PRD NFR): opening any
  file with ≤ 5000 changed lines answers in under 1 s, including runs of 100 × 100 lines of 900 tokens and one run of
  2500 + 2500 rows of ~300 comma-separated fields with 80 % of each row unchanged (unit test). Unpaired lines get no ranges. A paired line whose
  text is identical to its partner gets no ranges (e.g. only the final line break differs).
- **Performance guard:** when a line pair has more than 1 000 tokens on either side, LCS is replaced by common
  prefix/suffix trimming for that pair (documented trade-off; never hit by normal code lines).

Worked examples the unit tests must hold (PRD US-02/US-05):
`timeout = 30`→`timeout = 60`: old `[10,12)`, new `[10,12)`. `a := compute(x, y)`→`b := compute(x, z)`: old
`[0,1)`,`[16,17)`; new the same. `sessions.Clear(ctx)`→`sessions.Clear(ctx, sessions.All)`: old none; new `[18,32)`
(`, sessions.All`). `\tx = 1`→`\t\tx = 1` (whitespace shown): old `[0,1)`, new `[0,2)`.
`return errors.New("login failed")`→`attempts.Record(ctx, email)`: similarity ≈ 0.1 → unpaired, no ranges.
`result = foo bar + compute(value)`→`result = baz qux + compute(value)`: old `[9,16)`, new `[9,16)` in **both**
whitespace settings.

### 3.3 `git.WorktreeProxy` change methods (`internal/infrastructure/git/worktree_change_proxy.go`)

All commands: `exec` without shell, `LC_ALL=C`, `GIT_OPTIONAL_LOCKS=0`, `GIT_LITERAL_PATHSPECS=1`, paths after `--`,
`-c core.quotepath=off`, `--no-ext-diff --no-textconv --no-color`. Every diff uses the same fixed options so user
config never changes the answer: `-M` (git's default 50 % similarity), `--histogram`, `-U3`, `--inter-hunk-context=0`.

- **Range → git sides** (in the Worktree folder):
  - Split-off Point = `git merge-base HEAD <baseBranch>` (failure → `worktree.ErrBaseBranchNotFound`, as `DiffStats`).
  - All: throw-away index (copy of the folder's index, `git add -A` into it via `GIT_INDEX_FILE`), then
    `git diff --cached <split-off>`. Uncommitted: same throw-away index, `git diff --cached HEAD`.
    Committed: `git diff <split-off> HEAD`. The folder's own index, files, branch and commits are never written; the
    throw-away index file is removed in a `defer`.
- **ListChangedFiles:** one `git diff --raw --no-abbrev -z` (kinds, old/new path, old/new blob id) + `--numstat -z`
  (counts; `-`/`-` = binary) without `-w`, and one `--numstat -z -w` run. A file absent from the `-w` numstat has
  ignoring-whitespace counts 0/0 (git drops whitespace-only and final-line-break-only files under `-w`). Binary sizes:
  `git cat-file --batch-check` on the non-zero blob ids. Status letters: `A`/`M`/`D`/`R` (`T` type change → modified;
  `C` never requested).
- **Robustness of the patch reader:** `diff.suppressBlankEmpty=false` is forced through `GIT_CONFIG_COUNT`, and an
  empty line inside a hunk is still read as an empty unchanged line. A type change (symlink ↔ file, raw `T`) is
  printed by git as two diff blocks (deletion then addition); the reader merges them into one file whose hunks remove
  the old version's lines and add the new version's lines, so a listed type change always opens.
- **ReadFileDiff:** finds the file in the listing (by `Path`; `ErrFileNotChanged` when absent), then for text files runs
  the patch for that file only (`-- <old> <new>` for renames so detection still pairs them; `-w` when
  `IgnoreWhitespace`) and parses `@@ -a,b +c,d @@` headers (count defaults to 1), ` `/`-`/`+` lines and
  `\ No newline at end of file` (sets `NoFinalNewline` on the line before it). Texts go through
  `strings.ToValidUTF8(…, "�")`. `WithNewContent` reads the new blob (`git cat-file blob <id>`; the throw-away
  index already wrote the folder's blobs) — empty for deleted files.
- **Fingerprints:** all access goes through one `os.Root` opened on the Worktree folder (`os.OpenRoot`), so no path
  component — not only the last — can lead outside it, even when the agent swaps a folder for a link meanwhile.
  **A fingerprint is total: resolving one path never fails the request.** Outcomes per validated relative path:

  | Situation | Fingerprint |
  | :--- | :--- |
  | nothing at the path (`root.Lstat` not-exist) | `"absent"` |
  | regular file | `sha256(content)` hex — opened with `root.OpenFile(O_RDONLY\|O_NONBLOCK)`, `Fstat` must be a regular file |
  | symlink (seen by `root.Lstat`) | `"link:" + sha256(target)` (`root.Readlink`) |
  | directory | `"directory"` |
  | FIFO / device / socket (by `Lstat` or by `Fstat` of the opened file) | `"special"` |
  | the path would leave the folder (an escape error from `os.Root`) | `"outside"` |
  | any other error resolving or reading this one path — a looping link (`ELOOP`), `EINVAL` from a `Readlink` raced by a swap back to a file, permission denied, a read error | `"unreadable"` |

  Marking a file in one of these states stores that fingerprint like any other. A file in any of these states reads as
  "changed since viewed" against a mark taken while it was readable. Only failing to open the root itself (the
  Worktree folder vanished) fails the request. Note on `os.Root`: `OpenFile` follows a link **inside** the root by
  itself (it adds `O_NOFOLLOW` internally and resolves the link within the root), so a regular file swapped for an
  inside link between `Lstat` and `OpenFile` hashes the link's target inside the folder; it can never leave the folder
  and never blocks (`O_NONBLOCK`). The escape is recognised with `errors.Is` where Go exposes it, otherwise by its
  message; a unit test builds an escaping link and asserts `"outside"`, so a reworded Go error fails the build's tests
  instead of silently changing the answer (it would only turn `"outside"` into `"unreadable"`, never a failure).
- **Throw-away index:** the deferred clean-up removes both the index copy and its `.lock` file (a cancelled request
  kills git and may leave the lock).

### 3.4 CLI — `cmd/cajex/changes.go`

```
cajex worktree changes <project> <worktree-id> [--scope all|committed|uncommitted] [--ignore-whitespace]
                       [--file <path> [--large] [--lines FROM-TO]] [--home <folder>]
cajex worktree viewed <project> <worktree-id> <path> [--unmark] [--home <folder>]
```

Output (tab-separated, one record per line, stable for tests):

- **List** (no `--file`): per file `<kind>\t<added>\t<removed>\t<path>[\t<flag>…]` — kind `added|modified|deleted|renamed`;
  path `old -> new` for renamed; counts `-` for binary; flags in this order when they apply: `binary`,
  `old-size=<bytes>`, `new-size=<bytes>`, `whitespace-only`, `large`, `viewed`, `changed-since-viewed`. Then the totals
  line `<n> files, +<added> -<removed>, <viewed>/<n> viewed, <left> lines left` (one is singular: `1 file`, `1 line`). Empty list: the single line `no changes`.
- **File** (`--file`): the file's record line as above; then, when withheld, `large: <n> changed lines, pass --large to
  show them`; otherwise each section as `@@ -<oldStart>,<oldCount> +<newStart>,<newCount> @@` followed by its lines
  `<old>\t<new>\t<marker><text>` (number empty when absent; marker space, `-` or `+`). Changed Words are wrapped as
  `[-…-]` on removed and `{+…+}` on added lines. A line with no final line break is followed by `\ No newline at end of file`.
- **Lines** (`--file … --lines 19-56`): `<old>\t<new>\t <text>` per line.
- **viewed:** `viewed <path>` / `unmarked <path>`.
- Bad usage → usage text on stderr, exit 2. Refusals → `cajex worktree: <message>` on stderr, exit 1. Daemon not
  reachable → the existing message.

### 3.5 Persistence — `sqlite.ViewedMarkRepository`
`NewViewedMarkRepository(db)` AutoMigrates `change.ViewedMark`. `Save` uses GORM `clause.OnConflict{UpdateAll: true}`;
`Delete` / `ListByWorktree` through the typed query API. No SQL strings.

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `worktree.WorktreeUseCase` | lifecycle use case | add `Get(ctx, worktreeID)` returning `record.ToDto()` (+ unit test) |
| `git.WorktreeProxy` | git for worktree lifecycle and merge | implements `change.IWorktreeProxy` too; the throw-away-index routine becomes a private helper used by `DiffStats` and the change methods (behaviour of `DiffStats` unchanged; its tests stay green) |
| `cmd/cajex/daemon.go` `registerFeatures` | wires every feature | one block: `viewedMarks, err := sqlite.NewViewedMarkRepository(store)` then `change.Register(mux, change.Deps{ProjectReader: projectUseCase, WorktreeReader: worktreeUseCase, WorktreeProxy: git.NewWorktreeProxy(), ViewedMarkRepository: viewedMarks})` |
| `cmd/cajex/worktree.go` | `cajex worktree` client | `changes` / `viewed` dispatched to `changes.go` before flag parsing; usage text gains two lines |

---

## 5. Component Relationships

```mermaid
flowchart TD
    CLI[cajex worktree changes / viewed] -->|Connect over UDS| H[change.Handler]
    TUI[Review page, later] -->|Connect over UDS| H
    H --> UC[change.ChangeUseCase]
    UC --> PR[IProjectReader = project.ProjectUseCase]
    UC --> WR[IWorktreeReader = worktree.WorktreeUseCase]
    UC --> PX[change.IWorktreeProxy = git.WorktreeProxy]
    UC --> VR[(IViewedMarkRepository = sqlite.ViewedMarkRepository)]
    UC --> D[ChangeListDomain / ChangedFileDomain / FileDiffDomain / ChangedWordsDomain / ViewedMarkDomain]
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirements:** (1) the Review page (R2) consuming `ChangeService`; (2) a "changes since my last
  look" range or comparing against another branch; (3) agents reading Changes through MCP; (4) live refresh.
- **Where they land:** (1) only a client — every flag the mock-ups show is already in `ChangedFile`. (2) a new
  `ChangeRange` value: one enum value + one case in the proxy's range → git-sides switch; domain untouched.
  (3) an MCP tool calling `ChangeUseCase` with the project taken from the agent token (never from the caller).
  (4) the client polls `ListChanges` (cheap) — or a later streaming RPC that re-runs the same use case.
- **Do not hardcode elsewhere:** `largeFileThreshold = 5000`, pairing threshold `0.5`, fallback limits (`10 000`
  cells, `1 000` tokens) and git's 3 context lines are named constants in one place each.
- **Patterns applied:** consumer-side interfaces (package-by-feature); pure domain models for all rules; proxy as the
  only wire-format normaliser.
- **Known debt / deferred:** rows of Viewed Marks of removed Worktrees are not deleted (harmless; revisit with a GC job
  if the table grows); listing runs `git add -A` into a throw-away index per request — fine for typical worktrees,
  revisit with caching if a repository with very many files feels slow; line pairing falls back to in-order pairing
  for runs bigger than 100×100.

---

## 7. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 All changes hold committed and uncommitted work | proxy Range All (throw-away index + split-off) · `ChangeListDomain` |
| US-01 Committed only | proxy Range Committed |
| US-01 Uncommitted only | proxy Range Uncommitted |
| US-01 An edit to a committed file that is not yet committed counts as uncommitted | proxy Range Uncommitted |
| US-01 A staged but uncommitted file counts as uncommitted | proxy Range Uncommitted / All / Committed |
| US-01 Work added to the Base Branch after the split-off is never shown | proxy split-off (`merge-base`) |
| US-01 A file changed in both a commit and the folder shows once with its final content | proxy Range All · `FileDiffDomain` |
| US-01 A Worktree without changes answers an empty list | `ChangeListDomain` totals · CLI `no changes` |
| US-01 Files git is told to ignore are not shown | proxy (`git add -A` honours ignore rules) |
| US-02 One changed line with its changed word marked | `FileDiffDomain` numbering · `ChangedWordsDomain` |
| US-02 Changed words are found anywhere in the line, not only at its ends | `ChangedWordsDomain` (token LCS) |
| US-02 Words inserted into a line are marked only on the added side | `ChangedWordsDomain` |
| US-02 Lines that share nothing are banded without Changed Words | `FileDiffDomain` pairing threshold |
| US-02 Two changes far apart make two sections with their own line numbers | proxy `-U3 --inter-hunk-context=0` · `FileDiffDomain` |
| US-02 Line numbers follow inserted lines | `FileDiffDomain` numbering |
| US-02 Changes close together share one section | proxy hunks (git merges ≤ 6-line gaps) |
| US-02 Changes 7 unchanged lines apart make two sections | proxy hunks |
| US-02 A change near the top has fewer lines before it | proxy hunks · `FileDiffDomain` |
| US-02 The last line lost its final line break | proxy `\ No newline` parsing · `DiffLine.no_final_newline` |
| US-02 The last line gained a final line break | same |
| US-02 Opening a file the Range did not change is refused | proxy `ErrFileNotChanged` |
| US-03 The unchanged lines between two sections | `FileDiffDomain.UnchangedLines` · proxy `WithNewContent` |
| US-03 Unchanged lines below an insertion carry both numbers | `FileDiffDomain.UnchangedLines` offset mapping |
| US-03 A range beyond the end of the file stops at the last line | `FileDiffDomain.UnchangedLines` clipping |
| US-03 An unusable range is refused | `FileDiffDomain.UnchangedLines` → `ErrLineRangeNotValid` |
| US-04 A renamed file with unchanged content | proxy `-M` raw `R` · `ChangedFileDomain` |
| US-04 A renamed file whose content also changed is one entry | proxy `-M` + `-- old new` patch |
| US-04 A renamed file still in the folder only | proxy throw-away index (untracked rename detection) |
| US-04 A deleted file | proxy raw `D` · `FileDiffDomain` |
| US-04 An added file | proxy raw `A` · `FileDiffDomain` |
| US-04 A changed binary file shows its sizes and no lines | proxy numstat `-` + `cat-file --batch-check` · use case skips sections |
| US-04 An added binary file has only a new size | proxy (zero old blob → no size) |
| US-05 A re-indented file is flagged whitespace only | proxy two numstats · `ChangedFileDomain.IsWhitespaceOnly` |
| US-05 With whitespace ignored a re-indented file shows no line changes | `ChangedFileDomain` (counts of mode) · proxy `-w` patch |
| US-05 Ignoring whitespace keeps the real changes of a mixed file | proxy `-w` patch |
| US-05 A file that only lost its final line break is whitespace only | proxy `-w` numstat drop · `ChangedFileDomain` |
| US-05 With whitespace shown a changed indentation is marked | `ChangedWordsDomain` (whitespace run = one token) |
| US-06 Exactly 5000 changed lines is not large | `ChangedFileDomain.IsLarge` |
| US-06 5001 changed lines is large and held back | `ChangedFileDomain.IsLarge` · use case `lines_withheld` |
| US-06 Asking explicitly returns a large file's lines | use case `IncludeLarge` |
| US-07 Marking a file viewed updates the counts | use case `MarkViewed` · `ChangeListDomain` totals |
| US-07 A Viewed Mark survives a Daemon restart | `sqlite.ViewedMarkRepository` (AutoMigrate, file store) |
| US-07 An edit by the agent withdraws the mark | proxy `Fingerprints` · `ViewedMarkDomain.State` |
| US-07 Deleting a viewed file withdraws the mark | `Fingerprints` `"absent"` · `ViewedMarkDomain.State` |
| US-07 Marking again clears the flag | `MarkViewed` replaces the fingerprint |
| US-07 Unmarking | `UnmarkViewed` |
| US-07 The mark belongs to the file, not to the Range | fingerprint of the folder content, independent of Range |
| US-07 Marks are kept per Worktree | `ViewedMark` key (worktree, path) |
| US-07 A path outside the Worktree cannot be marked | `FilePathVo` → `ErrPathOutsideWorktree` |
| US-08 A Worktree of another Project is refused as unknown | `ChangeUseCase.resolve` |
| US-08 A removed Worktree is refused | `resolve` (`IWorktreeReader`) |
| US-08 A Worktree whose folder was deleted by hand is refused | `resolve` (`PathExists`) |
| US-08 An unknown Project is refused | `resolve` (`IProjectReader`) |
| US-08 Reading changes leaves the Worktree untouched | proxy throw-away index, `GIT_OPTIONAL_LOCKS=0`, read-only commands |

---

## 8. Risks & Open Decisions

- **Risks / trade-offs:** git decides hunks, renames and binary detection (consistent with every git tool the owner
  uses); the domain decides everything shown on top. Running `git add -A` into a throw-away index writes blob objects
  into the repository's object store — not the Worktree's files, staging, branch or commits, and git's own garbage
  collection reclaims them; the same approach already ships in `DiffStats`. A file changing between the listing and the
  patch inside one `ReadFileDiff` cannot happen: both come from the same throw-away index.
- **Open decisions (for implementation):** none blocking. Acceptance tests drive `ChangeService` over the socket for
  exact checks (ranges, numbers, words) and the CLI for the human output; setup uses `ProjectService.RegisterProject`
  and `WorktreeService.CreateWorktree`, then plain git in the Worktree folder; the restart scenario uses the harness's
  file database with the same home.
