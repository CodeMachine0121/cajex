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
  right three labelled groups, separated by `│`: `scope` All / Committed / Uncommitted, `view` Split / Unified,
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
  s split/unified, a/c/u scope, i whitespace, / search, tab moves focus between list and changes, w worktree.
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
| 1 (happy) | worktree has committed file a and uncommitted file b | open the page | a and b listed; scope All |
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
