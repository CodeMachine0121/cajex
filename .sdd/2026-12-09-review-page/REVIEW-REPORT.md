# Review Report — review-page

Rules: .sdd/REVIEW.md (last updated 2026-12-09)
Design: ARCH.md
Base branch: main (origin/main)

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — BLOCKED

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes for the code (this session wrote none of it); the same
  session ran `/contract` just before, so it had read PRD.md / BRIEF.md
- Reviewed: `52a5b53..3dc1a02` · working tree clean
- Files reviewed: 43 (ignored: 6 — `.sdd/**`, `go.sum`)
- Scanners: none installed (built-in secret checks only, 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner ran (no `govulncheck` / `gosec`); 0 outside-diff candidates. New dependency
  `github.com/alecthomas/chroma/v2 v2.27.0` (+ `dlclark/regexp2/v2`) was not checked against an advisory database.
- Actively exploited (KEV), anywhere in the repo: none reported (no dependency scanner ran)

Every Fail condition in REVIEW.md was checked against the diff: no listener, socket, home-folder, agent-token, worktree
path, shell/SQL, GORM, money, secret or subprocess change; the diff stays in `tui/` + acceptance tests as ARCH §2 says
(`internal/`, `proto/`, `cmd/` untouched); `MockChangeProxy` embeds `mock.Mock` and only calls `m.Called`; no hand-written
fake. Terminal-text safety holds: line texts go through `ReviewLineDomain.cells` (every control rune → `�`), every name,
path, query and error message through `TerminalTextSanitizer.SanitizeLine`.

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Important | | `tui/review_file_list.go:56-66`, used by `tui/review_page_keys.go:169-172` (`]` / `[`), `tui/review_page_keys.go:224-237` (`v`), `tui/review_page.go:332-340` | List `a.go, b.go, c.go, d.go`; the Developer reads `b.go`; the agent deletes the untracked `b.go`, so it leaves the Changes. `Apply` puts the selection on the file now at b's index (`c.go`) while `b.go` stays on screen with "deleted while you were reading · ] next file". Then: (1) `]` steps from `c.go` and opens `d.go` — `c.go` is skipped; with `a, b, c` instead, `]` does nothing at all, contradicting the note. (2) `v` calls `MarkViewed(c.go)` — a Viewed Mark (persisted in the Daemon) on a file the Developer never opened, while the file bar still shows `b.go`. (3) The list highlights `c.go` as selected though `b.go` is shown. Fix direction: key `]`/`[`/`v` off the open file (`openPath`), not the list selection, or keep the selection on the vanished path's slot so `Next` lands on its successor. | open |
| R1-2 | Important | | `tui/review_page.go:254-256` (live reload only when `p.document != nil`); stale screens from `tui/review_page.go:408-417` | Whitespace hidden (`i`); open file `a.go` shows "only whitespace changed · press i to show it". The agent adds a real line to `a.go`. The list reload shows `a.go +1 −0` and drops its "whitespace only" note, and the file bar (which reads the list) shows `+1 −0`, but the changes area keeps saying "only whitespace changed" until the Developer leaves the file — the open file is never re-read because there is no document. Same for every screen without a document: "renamed, content unchanged" after the agent then edits the renamed file, binary sizes, "No changes", the large-file screen, and a Daemon refusal (an error is never retried). | open |
| R1-3 | Important | | `tui/review_page.go:254-256` + `tui/review_page.go:420`, `tui/review_page.go:426-427` → `tui/review_document.go:71-74` → `tui/syntax.go:48` | While the Review page is visible, every refresh (~1 s) re-reads the open file and, in `Update` (the UI goroutine), rebuilds `FileDocumentDomain`, which tokenises **both full versions** with chroma — even when nothing changed. Measured with chroma v2.27.0 here: ~108 ms per rebuild for a 4.3k-line Go file (`net/http/server.go`), ~3.2 s for a 110k-line one. Reading a 4k-line file with an idle agent, held-down `j` stalls ~0.1 s every second; on a 20k-line generated file the window is frozen most of each second. ARCH §6 accepted the polling *fetch*, not CPU work on the event loop; PRD §6 asks that scrolling never wait and live refresh not jump. Fix direction: build the document (or at least the syntax spans) inside the load `tea.Cmd`, and/or skip the rebuild when the answer equals the previous one. | open |
| R1-4 | Nit | | `tui/review_cursor.go:162-187` | The Current Line is on a removed-only row (unified view, or a split row with a blank right side); a live reload no longer has that removed line (the agent restored it). `Restore` looks for a nearest row only by new number, so `nearest` stays 0 and the cursor jumps to the top of the file instead of to the neighbouring line. | open |
| R1-5 | Nit | | `tui/review_file_list.go:69-73`, `:144-150` | Folders are ordered by `path.Dir` bytes with `"."` for the top folder, so a folder whose name starts with a byte below `.` (`-docs/`, `+tools/`, `(old)/`) sorts before the top-level files; `Rows` then emits a heading `▾ ./` for the top-level files instead of listing them first without a heading. | open |
| R1-6 | Nit | | `tui/review_file_list.go:166`, `tui/review_page_view.go:202`, `:344` | `fileLabel(file)`, `statusOf(file)` and `binaryText(file)` are free functions whose only input is a `ChangedFileDto` — the Feature Envy shape `.claude/rules/architecture.md` asks to move onto the DTO (`file.Label()`, `file.Status()`, `file.BinaryText()`). Not a REVIEW.md Fail condition. | open |

### Spec gaps

- What `]`, `[` and `v` act on while the open file is no longer listed (R1-1): the PRD's note says "] next file", which
  implies "the file after the one I was reading"; `v` on a vanished file is unspecified (refuse, or do nothing).
- The PRD says the page "stays correct while the agent keeps writing" but its live scenarios only cover files shown as
  lines; a scenario for a special screen (whitespace-only, renamed, binary) changing under the reader would pin R1-2.

---

## Round 2 — BLOCKED

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes for the code (this session wrote none of it)
- Reviewed: `4d7e18d..e41b6ea` (`tui/` only, as asked) · working tree clean
- Files reviewed: 11 (ignored: 1 — `.sdd/**`)
- Scanners: none installed (built-in secret checks only) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner; no new dependency in this round. `go test -race ./tui/` run once: ok (30 s).
- Actively exploited (KEV), anywhere in the repo: none reported (no dependency scanner ran)

Off-loop build checked for races and stale answers: the load command captures only values (`query`, `colourer`,
`ignoreWhitespace`, `openedKind`) and `lastAnswer`, a pointer to an answer that is never mutated after it is stored; the
document it builds is handed to the update loop through the message and not touched by the command afterwards; the
shared `ChangedWords` / `newVersion` slices are only read on both sides. chroma's `RegexLexer` compiles under
`sync.Once`, so two load commands tokenising at once is safe. Every answer is still dropped unless its generation and path
are the latest, and any newer load bumps the generation, so an `unchanged` answer always compares against the document
that is still on screen — with the one exception in R2-1.

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R2-1 | Important | | `tui/review_page.go:351-360` (dims the document, keeps `lastAnswer`), `tui/review_page.go:342-344` (file listed again: only `deletedNote = false`), `tui/review_page.go:414-416` + `:450-453` (equal answer → nothing swapped) | The Developer reads the untracked `login.go`. The agent removes it and writes it back with the same content (`git stash -u` / `git stash pop`, `rm` + regenerate, `git clean` + rebuild) across a refresh. Removal: `listLoaded` dims the document and adds "deleted while you were reading · ] next file", `lastAnswer` keeps the pre-removal answer. Return: the list lists it again, `deletedNote` is cleared, and the next reload is `DeepEqual` to `lastAnswer` → `unchanged` → `fileLoaded` keeps the dimmed document. The file stays muted, without bands or +/− markers, under a note saying it was deleted, for as long as its content does not change — although it is listed, readable and tickable. New in this round (round 1 rebuilt the document on every reload). Fix direction: drop `lastAnswer` when the document is dimmed (or when the file is listed again). | open |

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R1-1 | open | fixed | `]` / `[` / `n` / `N` go through `ReviewPage.neighbour` (`tui/review_page.go:528-556`), which uses the open file's place, or the list as it was before the open file vanished (`vanishedOrder`, `:353`); `v` uses `Lookup(openPath)` and refuses on a vanished file with "deleted while you were reading" (`tui/review_page_keys.go:227-245`); the list highlights nothing while the open file is missing (`FileListDomain.Deselect`, `tui/review_page_view.go:178`). Matches BRIEF Assumption 16. |
| R1-2 | open | fixed | Live refresh and `reload` re-read the open file whenever it is not loading (`tui/review_page.go:268`, `:304`), so special screens and errors follow the agent. |
| R1-3 | open | fixed | The document (chroma included) is built inside the load command (`tui/review_page.go:418-428`); an answer equal to the one on screen swaps nothing (`:414-416`, `:450-453`). On the loop only `Restore` / `place` / row building remain. |
| R1-4 | open | fixed | A removed-line anchor carries `NeighbourNew` (`tui/review_cursor.go:151`, `:195-207`); `Restore` falls back to the row nearest that number. |
| R1-5 | open | fixed | `displayOrder` keys the top folder `"0"` and every other folder `"1"+dir` (`tui/review_file_list.go:72-79`), so top-level files always come first without a heading. |
| R1-6 | open | fixed | `Label()`, `StatusLetter()`, `BinaryText()` are now methods of `ChangedFileDto` (`tui/change_dto.go:119-158`). |

### Spec gaps

- What the page shows when the open file leaves the Changes and comes back (R2-1): presumably the file as a normal
  document again, without the "deleted" note.

---

## Round 3 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes for the code (this session wrote none of it)
- Reviewed: `3c3baff..a19a8d0` (`tui/` only, as asked) · working tree clean
- Files reviewed: 2 (ignored: 1 — `.sdd/**`)
- Scanners: none installed (built-in secret checks only) · KEV data: 2026-12-09
- Ceiling: one-line production change plus one unit test; no dependency change. `go test -race ./tui/` run once: ok (31 s).
- Actively exploited (KEV), anywhere in the repo: none reported (no dependency scanner ran)

### Findings

None.

Checked for new bugs: `lastAnswer` is now cleared when the open file leaves the Changes
(`tui/review_page.go:353`), so the first reload after it returns has no answer to compare with and builds a fresh,
undimmed document (`:393`, `:414-418`); `fileLoaded` restores the open folds and the reader's line from the dimmed
document as for any reload. A load asked *before* the file vanished whose equal answer lands *after* it came back would
still keep the dimmed document, but only until the next refresh (~1 s): that load clears `loadingFile`, and the next one
runs with `lastAnswer` nil and rebuilds. Not reported.

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R2-1 | open | fixed | `p.vanishedOrder, p.lastAnswer = before, nil` when the document is dimmed (`tui/review_page.go:353`); a file that comes back is rebuilt as a normal document. Covered by `TestReviewPage_AFileThatComesBackShowsAsADocumentAgain` (`tui/review_page_round_test.go:312-334`), which asserts the note is gone, the bands and markers are back and the screen equals the one before the removal. |

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 3 of max 3)
- Open Important: none
- Fixed: R1-1, R1-2, R1-3 (Important), R1-4, R1-5, R1-6 (Nit) in round 2; R2-1 (Important) in round 3
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed
- Pre-existing recorded: 0
