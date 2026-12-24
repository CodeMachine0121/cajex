# Review Page — Requirements Brief

## Goal
Give the Developer a review screen for a worktree's work that is as good as the best code-review tools: a file list they
can tick off, side-by-side changes with line numbers on both sides, syntax colours, the exact changed words marked,
quiet stretches folded away, fast keyboard navigation and search — and it stays correct while the agent keeps writing.
The page only reads; merging stays on the Agents page / command palette.

Approved mock-ups (sample data): `design/r1-split.png` (160 columns), `design/r2-unified-search.png` (112 columns),
`design/r3-special.png`, `design/r4-picker.png`. The page lives in the frame from `.sdd/2026-12-09-workspace-pages/`
and reads its content from `.sdd/2026-12-09-diff-content/`.

## Requirements
- **Choosing what to review:** the page reviews one worktree of the current project at a time. `w` opens a picker
  listing only the current project's worktrees, each with its agent, branch, number of files and lines added/removed
  ("no changes" when empty). `d` on an agent tile of the Agents page opens this page on that agent's worktree. With
  nothing chosen yet, the picker shows by itself.
- **Toolbar (one line):** on the left the worktree as a chip `auth-worker ▾` followed, muted, by `branch → base`. On the
  right three labelled groups, separated by `│`: `range` All / Committed / Uncommitted, `view` Split / Unified,
  `whitespace` Show / Hide. The chosen option is filled, the others are grey buttons.
- **File list (left):** files grouped by folder. Each row: a viewed tick, a status letter (M modified, A added,
  D deleted, R renamed `old → new`, B binary), the name, and added/removed counts (binary shows "binary"). Viewed rows are
  dimmed. Under a row, when it applies: "whitespace only", "changed since viewed" (amber), "large · confirm to open"
  (amber). The list's title shows "N/M viewed · L lines left" (changed lines in files not yet viewed).
- **Changes (right):** a bar with the file's status, path, counts, language and its viewed box (`v`). Then:
  - **Split** (default when the terminal is at least 120 columns): old on the left, new on the right, line numbers on
    both sides; a removed line has a soft red band, an added line a soft green band; inside a changed line the exact
    changed words carry a stronger band; a line added with no old counterpart leaves the left side blank.
  - **Unified** (automatic below 120 columns, or by choice): removed lines above added lines, one column.
  - Syntax colours that stay readable on both bands.
  - **Folding:** each changed section keeps 3 unchanged lines before and after; an unchanged stretch longer than 8 lines
    becomes one line "⋯ N unchanged lines · enter to expand".
  - **Long lines** are cut at the edge with an amber `›`; ← → scroll sideways.
- **Keys:** j/k scroll, n/N next/previous change (continuing into the next file), ]/[ next/previous file, v viewed,
  s split/unified, a/c/u range, i whitespace, / search, tab moves focus between list and changes, w worktree.
  Only the keys of the focused part and the global ones are listed on the bottom line.
- **Search:** `/` opens a search line at the bottom; all matches are marked; n/N jump; "match i of N"; esc closes.
- **Large files:** a file over 5000 changed lines shows "This file changed N lines" with "enter open anyway" and
  "] next file" instead of its lines.
- **Live:** while the agent writes, the list and the open file refresh by themselves; the reader's place stays on the
  same line; a deleted open file shows as deleted in place with a note; new files appear unviewed.
- **Read-only:** no merge, discard, stage or comment on this page.
- **Project scope:** switching project clears the page and offers that project's worktrees.

## Examples (Specification by Example)

### Rule: what is shown
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | worktree has committed file a and uncommitted file b | open the page | a and b listed; range All |
| 2 (happy) | same | `c` | only a; `u` → only b |
| 3 (exception) | worktree without changes | open it | "No changes" |
| 4 (happy) | Agents page, tile of auth-worker focused | `d` | Review page on auth-worker's worktree |
| 5 (happy) | reviewing a worktree of project A | ctrl+p, choose B | page cleared; picker lists B's worktrees only |

### Rule: layout follows the width
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | 160 columns | open a file | split, line numbers both sides |
| 2 (happy) | 160 columns, split | `s` | unified |
| 3 (boundary) | 119 columns | open | unified, the toolbar says it is automatic |
| 4 (boundary) | 120 columns | open | split |
| 5 (happy) | split, window shrinks to 100 then grows to 160 | — | unified while narrow, split again after |

### Rule: reading quality
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | `timeout = 30` → `timeout = 60` | view | both lines banded; only `30` and `60` strongly marked |
| 2 (happy) | a Go file | view | keywords, strings, comments coloured; red and green bands still distinct |
| 3 (happy) | 40 unchanged lines between two changes | view | 3 lines kept each side, "⋯ 34 unchanged lines" between; enter expands |
| 4 (boundary) | 6 unchanged lines between two changes | view | no fold |
| 5 (happy) | 3 files × 2 changes, at the last change of file 1 | `n` | first change of file 2 |
| 6 (happy) | `/token` | search | all matches marked, n/N move, "match 1 of N" |
| 7 (boundary) | a line only re-indented | whitespace Hide | not a change; a file with only such lines says "whitespace only" |
| 8 (boundary) | a 200-character line, split view | view | cut with `›`; → scrolls to the rest |

### Rule: files and viewed marks
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | added, deleted, renamed, binary file | list | each with its letter and counts; rename "old → new"; binary "binary" |
| 2 (happy) | login.go not viewed, 7 files | `v` | ticked, dimmed, "1/7 viewed", lines left goes down |
| 3 (exception) | login.go viewed | agent edits it | tick removed, "changed since viewed" |
| 4 (boundary) | go.sum has 5001 changed lines | open | "This file changed 5001 lines", enter opens anyway |

### Rule: live and read-only
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | reading login.go at line 120 | agent adds lines at 300 | refreshed; still at line 120 |
| 2 (exception) | reading login.go | agent deletes it | it shows as deleted in place, with a note |
| 3 (happy) | agent creates d.go | — | d.go appears, not viewed |
| 4 (happy) | any | `m` or any change key | nothing happens |

## Out of Scope
- Comments, sending notes to agents, merging, discarding, staging.
- Reviewing the project folder itself (only worktrees).
- Mouse support.

## Open Decisions
- Syntax colouring: which languages at first (recommended: whatever a standard highlighter covers, with a plain fallback).
- Whether the viewed counter excludes whitespace-only files (recommended: no, keep it simple).

## Context / Background
Decided with the owner on 2026-12-09; the owner is "very, very picky" about this screen. They asked for a cleaner toolbar
(grouped, labelled toggles) after the first mock-up — the approved one is `design/r1-split.png`. Long lines: cut with `›`
and sideways scrolling (recommended and accepted). References (Mobbin): Devin (file tree with counts, "0/4 viewed · lines
left", mark as viewed, split view, expand bars, changed-word marking), Graphite (viewed boxes), GitLab (whitespace and
inline / side-by-side toggles), Mintlify and v0 ("N unchanged lines" folds), ChatGPT Codex (split / unified), Cursor
(file status labels).

## Assumptions
Recorded by main-agent during the autonomous run (owner away). None changes a decision above; each fills a gap the brief
and mock-ups leave open. Owner review welcome.

1. **Open decisions taken as recommended:** syntax colours for every language a standard highlighter knows, plain text
   otherwise (the bar names the language, `text` for plain); the viewed counter counts whitespace-only files like any other.
2. **Reading cursor.** The changes area has one current line (a thin amber bar in its left margin, like the file list's
   selection bar). j/k move it and scroll when it reaches an edge; enter on a fold line expands that fold; n/N put the
   cursor on the first line of the next/previous change. "The reader's place" in live refresh is this line.
3. **Focus.** Opening a file focuses the changes area (as in `r1-split.png`). With the file list focused, j/k (and ↑/↓)
   move the selection and the changes area shows the selected file at once; enter focuses the changes area.
4. **Search** covers the open file's shown lines (folded lines are not searched). While the search line is being typed,
   every key types into it (so `q`, `?`, `s` are letters); enter stops typing and keeps the marks; n/N then jump between
   matches instead of changes; esc closes the search and removes the marks. No match: "no matches".
5. **n/N at the ends** do not wrap: after the last change of the last file `n` stays and the bottom line says
   "no later changes" (and "no earlier changes" for `N` at the very first one).
6. **Below 120 columns** `s` is refused with "split needs 120 columns" and the Split choice is remembered: when the
   terminal grows back to ≥ 120 the chosen view returns. The toolbar's view group then reads `Unified` filled followed by
   muted `auto: terminal is N cols`, and `branch → base` is dropped when the line has no room for it.
7. **Bottom line.** On this page the global hints (`ctrl+p projects · …`) are added only when they fit completely;
   otherwise the line ends after the page's own hints, as in the mock-ups (no trailing "…").
8. **Special files' changes area** (texts taken from `r3-special.png`): renamed without content change → "renamed,
   content unchanged"; binary → "binary file changed (12.4 KB → 13.1 KB), no line view", or "binary file added (93.2 KB), no line
   view" / "binary file deleted (12.4 KB), no line view" when one side is missing; whitespace-only with whitespace hidden → "only whitespace changed · press i to
   show it"; with whitespace shown its lines show under a note "only whitespace changed · press i to hide it". The
   "Other files in this list" block of `r3-special.png` is read as the designer's catalogue of these texts, not as part of
   the large-file screen; the large-file screen is its top part only ("This file changed N lines.", "Opening it may take
   a moment.", `enter open anyway`, `] next file`).
9. **Long lines.** ← → move the view sideways by 8 columns for every line of the changes area at once; while moved, a
   line that continues to the left starts with an amber `‹`. Tabs show as 4 columns.
10. **Live refresh** follows the window's refresh (about once a second) while the Review page is visible; the list and
    the open file are re-read; the cursor stays on the line with the same number (new number, or old number for a
    removed line); expanded folds stay expanded. A file deleted while open stays on screen dimmed with the note
    "deleted while you were reading · ] next file"; when it is still listed (as deleted) the note is shown above its lines.
11. **Picker.** Rows show the worktree owner (agent) name, its branch, "N files +a −r" (All, whitespace shown) or
    "no changes"; a project without worktrees says "No worktrees in <project> yet." esc closes the picker; with nothing
    chosen the page then says "Reviewing nothing yet · w pick a worktree".
12. **File list layout.** Files are grouped under their folder path (`internal/auth/`), folders in path order; files in
    the project's top folder come first without a heading. A rename within one folder shows `old → new` base names;
    across folders the old name is shown with its folder.
13. **Golden views** in the acceptance suite compare the screen's text (characters, not colours) of the split and the
    unified rendering of a fixed sample change; colours are asserted separately on specific cells.
14. Domain vocabulary (worktree, branch, terminal, columns, Daemon, key names) is kept even where a language checker
    calls it technical: it is Cajex's domain (see UL-MAP).
15. **Unpaired changed lines** (a removed or added line the Daemon did not pair with a partner) keep only the soft band:
    the Daemon gives them no Changed Words, and the rule above is "the exact changed words carry a stronger band". Some
    mock-up rows draw such lines with the strong band; that is read as sample artwork.
16. **Keys on a file that left the Changes** (ruling after review round 1): `]` / `[` / `v` always act on the open file.
    When it is no longer listed, `]` opens the file that followed it in the list as it was before it vanished (`[` the
    one before), and `v` does nothing (no Viewed Mark is written; the bottom line says "deleted while you were
    reading"). Live refresh re-reads the open file whatever it shows (lines, a special screen, the large-file screen or
    an error), so every screen follows the agent.
