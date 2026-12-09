# Worktree Change Content and Viewed Marks — Requirements Brief

## Goal
Today the Daemon can only say which files a worktree changed and how many lines. To read a worktree's work properly the
Developer needs the changes themselves: every changed file with its kind of change and, line by line, what was removed
and what was added, including exactly which words changed inside a line. The Developer also needs to tick files off as
read, and have a tick withdrawn automatically when the agent changes that file again. This feature gives the Daemon those
answers; the Review page (a later feature) shows them.

## Requirements
- For a worktree of a project, the Daemon returns its **changes**: the list of changed files, and for one chosen file its
  changed sections with surrounding unchanged lines, old and new line numbers, and which lines were removed, added or kept.
- **Three ranges of change:**
  - **All changes** (default): everything the worktree would bring in when merged — from the point it split off its base,
    committed and not yet committed together. A file changed in both shows once, with its final state.
  - **Committed only:** what its commits hold compared with the split-off point.
  - **Uncommitted only:** what is in the folder but not committed.
- Changes made to the base after the worktree split off are never shown.
- **Changed words:** when a removed line and an added line are two versions of the same line, the parts that differ are
  marked, so a reader sees the exact words that changed.
- **Kinds of file change:** added, modified, deleted, renamed (old and new name; content may also have changed), binary
  (old and new size, no lines).
- **Whitespace:** on request, changes that only add or remove spaces, tabs or blank space are ignored. A file whose only
  changes are whitespace is flagged "whitespace only".
- **Large files:** a file with more than 5000 changed lines is flagged as large; its lines are only returned when asked
  for explicitly.
- **Full context on demand:** the unchanged lines between and around changed sections can be fetched, so a reader can
  expand them.
- **Viewed marks:** the Developer can mark a file of a worktree as viewed and unmark it. A mark survives the Daemon
  restarting. When the file's content changes after it was marked, the mark is withdrawn and the file is flagged
  "changed since viewed" until it is marked again.
- Each file entry carries its added and removed line counts and whether it is viewed / changed since viewed, and the
  whole list carries how many files are viewed and how many changed lines are in files not yet viewed.
- A worktree that no longer exists, or that belongs to another project than the one asked about, is refused.
- Reading changes never alters the worktree.

## Examples (Specification by Example)

### Rule: the range of changes
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | worktree has one committed change (file a) and one uncommitted change (file b) | ask for all changes | a and b |
| 2 (happy) | same | committed only | only a |
| 3 (happy) | same | uncommitted only | only b |
| 4 (boundary) | the base gained file c after the worktree split off | ask for all changes | c is not listed |
| 5 (boundary) | file a committed, then changed again without committing | all changes | a listed once, showing its final content against the split-off point |
| 6 (exception) | nothing changed in the worktree | all changes | an empty list, saying there are no changes |

### Rule: line-level content
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | `timeout = 30` became `timeout = 60` on line 15 | open the file | line 15 removed and added; in each, only `30` / `60` is marked as changed |
| 2 (happy) | changes on lines 15 and 60 of a 100-line file | open the file | two changed sections, each with 3 unchanged lines before and after, with old and new line numbers |
| 3 (happy) | same | ask for the unchanged lines between the sections | lines 19 to 56 are returned |
| 4 (boundary) | the only change is on line 2 | open the file | the section starts at line 1 (only 1 unchanged line before it exists) |
| 5 (boundary) | the last line lost its final line break | open the file | that line is shown as changed, with a note that the line break was removed |
| 6 (exception) | a removed line and an added line share no words | open the file | both are banded as removed / added; no words are marked as changed inside them |

### Rule: kinds of change
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | old.css renamed to card.css, content unchanged | list | one entry "renamed old.css → card.css", 0 added, 0 removed |
| 2 (happy) | legacy.go deleted (88 lines) | list | "deleted", 0 added, 88 removed |
| 3 (happy) | logo.png changed from 12.4 KB to 13.1 KB | list | "binary", both sizes, no lines |
| 4 (boundary) | card.tsx only re-indented | list with whitespace shown | "modified", flagged "whitespace only" |
| 5 (boundary) | same | list with whitespace ignored | card.tsx shows no line changes |

### Rule: large files
| # | Given | When | Then |
|---|---|---|---|
| 1 (boundary) | go.sum has 5000 changed lines | open it | lines returned, not flagged large |
| 2 (boundary) | go.sum has 5001 changed lines | open it | flagged large, lines not returned |
| 3 (happy) | same | open it explicitly asking for large files | lines returned |

### Rule: viewed marks
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | login.go not viewed, 4 files changed | mark login.go viewed | login.go viewed; "1 of 4 viewed" |
| 2 (happy) | login.go viewed | the Daemon restarts | login.go still viewed |
| 3 (exception) | login.go viewed | the agent edits login.go | login.go no longer viewed, flagged "changed since viewed" |
| 4 (happy) | login.go flagged "changed since viewed" | mark it viewed | viewed again, flag cleared |
| 5 (happy) | login.go viewed | unmark it | not viewed, no flag |

### Rule: scope and safety
| # | Given | When | Then |
|---|---|---|---|
| 1 (exception) | worktree w belongs to project B | asked for as part of project A | refused, as if it did not exist |
| 2 (exception) | worktree was removed | ask for its changes | refused: no such worktree |
| 3 (happy) | any worktree | read its changes | the worktree's files and commits are unchanged |

## Out of Scope
- Showing the changes (Review page feature).
- Changing files, staging, discarding, comments, merging from here.
- Syntax colouring (the Review page decides how to colour).

## Open Decisions
- Whether a rename with content changes counts as renamed + modified in one entry (recommended) or two.
- How a viewed mark recognises "the same content" (recommended: a fingerprint of the file's content in the worktree).

## Context / Background
Decided with the owner on 2026-12-09 together with the Review page design (see `.sdd/2026-12-09-review-page/`). The owner
is "very, very picky" about diff quality: exact changed-word marking, correct line numbers, renames, binaries and
whitespace-only changes must all be right. Thresholds confirmed: 3 unchanged lines of context, gaps longer than 8 lines
are folded by the reader, files over 5000 changed lines need confirmation. A command-line way to read the same content is
welcome for testing (e.g. extending `cajex worktree diff`).

## Assumptions
Recorded by main-agent during the autonomous `/prd` + `/architecture` run (2026-12-09). None changes a decision above.
- **Open decisions taken as recommended:** a rename with content changes is one entry (renamed, with its counts); a
  Viewed Mark recognises "the same content" by a fingerprint of the file's content in the Worktree folder ("absent" for a
  deleted file). The check is made on every answer, so content that returns to the exact viewed version is viewed again.
- **Whitespace** means spaces, tabs and carriage returns inside or at the end of a line (git's "ignore all whitespace",
  as in the usual "hide whitespace" toggle of code-review tools). Adding or removing only the
  file's final line break is also whitespace (git hides it under "ignore all whitespace"). Empty lines added or
  removed stay real changes.
  A whitespace-only file stays listed when whitespace is ignored, with 0 added / 0 removed, still flagged.
- **Changed Words pairing threshold:** two lines are versions of each other when shared visible characters, counted on
  both sides, are at least half of both lines' visible characters (2·common ÷ total ≥ 0.5). Words are runs of letters,
  digits and `_`, or any single other character; spaces between two marked words are marked with them.
- **Large** = added + removed lines > 5000, measured in the chosen Range and whitespace setting.
- **Unchanged lines on demand** are addressed by the new version's line numbers (from–to, inclusive, clipped to the
  file's end).
- **Marks** may be set on any path inside the Worktree; paths that escape it are refused. Marks of a removed Worktree are never
  shown again (its identifier is never reused); deleting their rows is left to a later clean-up.
- **Scope:** every request names the Project (identifier or Display Name) and the Worktree; a Worktree of another
  Project, a removed one, or one whose folder is gone, all answer "worktree not found". A missing Base Branch answers
  "base branch not found" (as the Diff Summary already does).
- **Command line:** a new `cajex worktree changes …` and `cajex worktree viewed …` (the existing `cajex worktree diff`
  summary keeps its exact output, which merge tests rely on).
- **Jev "technical language" flags kept:** the PRD quotes lines of code (`timeout = 30`, `sessions.Clear(ctx)`,
  `return errors.New(...)`) because they are the example data being diffed, and uses Daemon, record store, agent,
  Worktree folder, commit, staged — all Cajex domain vocabulary (UL-MAP). Kept as is per the playbook.
