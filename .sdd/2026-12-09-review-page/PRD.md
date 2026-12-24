# Product Requirements Document (PRD) — Review Page

**Status:** Finalized (autonomous run; decisions in `BRIEF.md`, gaps filled under its **Assumptions** heading)
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering
**Approved look:** `design/r1-split.png` (160 columns; reference for the toolbar and the split view),
`design/r2-unified-search.png` (112 columns), `design/r3-special.png`, `design/r4-picker.png`. Layout, wording and
colours of every screen below follow them.
**Builds on:** the page frame of `.sdd/2026-12-09-workspace-pages/` (top bar, pages, bottom line, key rules) and the
Changes of a Worktree from `.sdd/2026-12-09-diff-content/` (ranges, Changed Sections, Changed Words, Unchanged Lines,
Viewed Marks, Whitespace Only, Large File, Lines Left).

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** The Developer lets agents write code in Worktrees but has no good way to read what they wrote
  inside Cajex. The Review page is a placeholder; the only alternative is leaving Cajex for another tool, which does not
  know about Viewed Marks or keep up while the agent is still writing.
- **Expected Outcome:**
  - From any agent tile, one key (`d`) shows that agent's Worktree on the Review page.
  - Reading a Worktree's Changes is as comfortable as the best code-review tools: a file list to tick off, old and new
    side by side with line numbers on both sides, syntax colours, the exact Changed Words marked, quiet stretches
    folded, keyboard navigation across files and search.
  - The page stays correct while the agent keeps writing, without losing the Developer's place.
  - The page only reads: nothing on it changes a Worktree.
- **Out of Scope:** comments, sending notes to agents, merging, discarding, staging; reviewing the project folder itself
  (only Worktrees); mouse support; computing Changes in the window (the Daemon's Changes are shown as they are).

---

## 2. User Personas

- **Primary Role(s):** The Developer (single user, owner of the machine).
- **Usage Context:** A terminal on the Developer's machine, typically 160 columns × 46 rows (split view), often
  narrower (≈ 110 columns, unified view), while one or more agents of the Current Project are still working.

---

## 3. User Stories & Acceptance Criteria

All scenarios observe what the window shows in a 160-column × 46-row terminal unless stated. "Shows" means visible
within 5 seconds. The top bar is the first line, the toolbar the second, the bottom line the last line.
Unless stated, the reviewed Worktree belongs to agent "auth-worker" of the Current Project, on branch
"cajex/auth-worker" made from Base Branch "main".

### US-01 — Choose the Worktree to review [P0]
**As a** Developer, **I want** to pick one Worktree of the Current Project, or jump to it from an agent tile,
**so that** I review exactly the work I mean.

```gherkin
Scenario: The picker shows by itself when nothing is chosen
  Given the Current Project has Worktrees of "auth-worker" (3 changed files, 71 lines added, 2 removed)
    and of "docs-writer" (no Changes)
  When the Developer opens the Review page with alt+3
  Then a box titled "Pick a worktree to review" lists "auth-worker  cajex/auth-worker  3 files +71 −2"
    and "docs-writer  cajex/docs-writer  no changes"
  And the box ends with "Only worktrees of <project> are listed."
  And the toolbar says "Reviewing nothing yet"
  And the bottom line shows "↑↓ choose · enter review · esc close"

Scenario: Choosing a Worktree in the picker
  Given the picker is open
  When the Developer moves to "auth-worker" and presses enter
  Then the toolbar shows "auth-worker ▾" followed by "cajex/auth-worker → main"
  And the first changed file is open

Scenario: w opens the picker again
  Given the Developer is reviewing "auth-worker"
  When the Developer presses w
  Then the picker shows with "auth-worker" selected
  And esc closes it and the review of "auth-worker" is unchanged

Scenario: d on an agent tile opens that agent's Worktree
  Given the Agents page shows the tile of "auth-worker" focused
  When the Developer presses d
  Then the Review page shows with "3 Review" highlighted and "auth-worker ▾" in the toolbar
  And no picker is shown

Scenario: A Worktree without Changes
  Given the Worktree of "docs-writer" has no Changes
  When the Developer reviews it
  Then the page says "No changes" and the file list title says "Files · 0/0 viewed · 0 lines left"

Scenario: Switching project clears the page
  Given the Developer is reviewing a Worktree of project "alpha"
  When the Developer switches the Current Project to "beta" with ctrl+p
  Then nothing of "alpha" is shown any more
  And the picker lists only Worktrees of "beta" and ends with "Only worktrees of beta are listed."

Scenario: A project without Worktrees
  Given the Current Project has no Worktrees
  When the Developer opens the Review page
  Then the picker says "No worktrees in <project> yet."
```

### US-02 — What is shown: the toolbar and the Range [P0]
**As a** Developer, **I want** to choose between all, committed and uncommitted Changes from a one-line toolbar,
**so that** I can review what the agent saved separately from what it is still writing.

```gherkin
Scenario: The toolbar of a wide terminal
  Given the Developer is reviewing "auth-worker" at 160 columns
  Then the toolbar shows on the left the chip "auth-worker ▾" and, muted, "cajex/auth-worker → main"
  And on the right the groups "range All Committed Uncommitted", "view Split Unified", "whitespace Show Hide"
    separated by "│"
  And "All", "Split" and "Show" are filled, the other options are grey

Scenario: All Changes hold committed and uncommitted files
  Given the Worktree has committed file "a.go" and uncommitted file "b.go"
  When the Developer reviews it
  Then the file list shows "a.go" and "b.go" and the range "All" is filled

Scenario: c shows committed Changes only, u uncommitted only
  Given the Worktree has committed file "a.go" and uncommitted file "b.go"
  When the Developer presses c
  Then the file list shows only "a.go" and the range "Committed" is filled
  And after u the file list shows only "b.go" and "Uncommitted" is filled
  And after a both files are listed again
```

### US-03 — The layout follows the terminal's width [P0]
**As a** Developer, **I want** old and new side by side when there is room and one column when there is not,
**so that** the page is readable in any terminal.

```gherkin
Scenario: Split view at 160 columns
  Given a changed file is open at 160 columns
  Then the old version is on the left and the new version on the right, each line with its own line number
  And "Split" is filled in the toolbar

Scenario: s switches to the unified view
  Given the split view at 160 columns
  When the Developer presses s
  Then removed lines are shown above the added lines in one column, each line with its number
  And "Unified" is filled; s again returns to split

Scenario: 119 columns is unified automatically
  Given a terminal of 119 columns
  When the Developer opens a changed file
  Then the unified view is shown and the toolbar says "split needs 120 columns"
  And pressing s keeps the unified view and the bottom line says "split needs 120 columns"

Scenario: 120 columns is split
  Given a terminal of 120 columns
  When the Developer opens a changed file
  Then the split view is shown

Scenario: The view follows a resize
  Given the split view at 160 columns
  When the terminal shrinks to 100 columns and then grows back to 160
  Then the unified view is shown while it is 100 columns wide
  And the split view is shown again at 160 columns
```

### US-04 — Reading quality [P0]
**As a** Developer, **I want** syntax colours, the exact Changed Words, folded quiet stretches and long lines handled,
**so that** I see what changed at a glance.

```gherkin
Scenario: Only the changed word carries the strong band
  Given a line "timeout = 30" changed to "timeout = 60"
  When the Developer views the file in split view
  Then the old line has a soft red band and the new line a soft green band
  And only "30" carries the strong red band and only "60" the strong green band

Scenario: A Go file is coloured and the bands stay distinct
  Given a changed Go file
  When the Developer views it
  Then keywords, strings and comments each have their own colour
  And removed lines keep a red background and added lines a green background under the coloured text

Scenario: Line numbers on both sides and a blank side for an added line
  Given a change that adds 2 lines where 1 line was removed
  When the Developer views it in split view
  Then the removed line and the first added line are side by side with their own numbers
  And the left side of the second added line is blank

Scenario: A long unchanged stretch is folded
  Given 40 unchanged lines between two changes
  When the Developer views the file
  Then 3 unchanged lines are shown after the first change and 3 before the second
  And one line between them says "⋯ 34 unchanged lines · enter to expand"

Scenario: Enter expands a fold
  Given the fold "⋯ 34 unchanged lines · enter to expand" is the current line
  When the Developer presses enter
  Then the 34 lines are shown with their old and new line numbers and the fold line is gone

Scenario: A short unchanged stretch is not folded
  Given 6 unchanged lines between two changes
  When the Developer views the file
  Then all 6 lines are shown and there is no fold between the changes

Scenario: Unchanged lines before the first change are folded
  Given a file whose first change is on line 15
  When the Developer views it
  Then the first line of the changes area says "⋯ 11 unchanged lines · enter to expand"
  And lines 12 to 14 are shown before the change

Scenario: A long line is cut and can be scrolled sideways
  Given a 200-character added line in split view at 160 columns
  When the Developer views it
  Then the line ends at the edge of its side with an amber "›"
  And after → the view moves right, the line starts with an amber "‹" and its end is visible
  And after ← back to the start the "‹" is gone

Scenario: Whitespace hidden turns a re-indented line into no change
  Given a file whose only change is a line moved from 4 to 8 spaces of indentation
  When the Developer presses i
  Then "Hide" is filled in the whitespace group
  And the file shows "only whitespace changed · press i to show it" instead of lines
  And its row in the file list keeps "whitespace only" under it
```

### US-05 — Moving through the Changes [P0]
**As a** Developer, **I want** to jump from change to change across files with one key, **so that** I never scroll to
find the next thing to read.

```gherkin
Scenario: n continues into the next file
  Given 3 files with 2 changes each and the current line on the last change of file 1
  When the Developer presses n
  Then file 2 is open and the current line is on its first change
  And N returns to the last change of file 1

Scenario: n after the last change of the last file
  Given the current line is on the last change of the last file
  When the Developer presses n
  Then nothing moves and the bottom line says "no later changes"

Scenario: ] and [ move between files
  Given file 1 of 3 is open
  When the Developer presses ]
  Then file 2 is open and selected in the file list
  And [ opens file 1 again

Scenario: tab moves the focus between the file list and the changes
  Given the changes area has the focus (amber border)
  When the Developer presses tab
  Then the file list has the amber border
  And j moves the selection to the next file and that file is shown at once

Scenario: The bottom line lists the keys of the focused part
  Given the changes area has the focus at 160 columns
  Then the bottom line shows "w worktree · j/k scroll · n/N next/prev change · ]/[ next/prev file · v viewed ·
    s split/unified · a/c/u range · i whitespace · / search · tab files ⇄ changes"
```

### US-06 — Search [P1]
**As a** Developer, **I want** to search the open file, **so that** I find every place a name appears.

```gherkin
Scenario: Searching marks every match
  Given the open file contains "token" on 3 shown lines
  When the Developer types "/token" and presses enter
  Then every "token" carries the search mark
  And the search line says "/token  match 1 of 3 · n next · N previous · esc close"
  And the current line is the first match

Scenario: n and N move between matches
  Given a search for "token" with 3 matches, on match 1
  When the Developer presses n twice and then N
  Then the search line says "match 2 of 3"

Scenario: Keys type into the search line
  Given the search line is open and being typed
  When the Developer types "q"
  Then the window does not quit and the search line shows "/q"

Scenario: esc closes the search
  Given a search with marks
  When the Developer presses esc
  Then the search line and every search mark are gone and n moves between changes again

Scenario: A match inside a fold is found and its fold opens
  Given the open file has 34 unchanged lines folded and "line 20" is one of them
  When the Developer searches "/line 20"
  Then the search line says "match 1 of 1"
  And the fold is open and the Current Line is "line 20"

Scenario: A search without matches
  Given the open file does not contain "zzz"
  When the Developer searches "/zzz"
  Then the search line says "no matches"
```

### US-07 — Files and Viewed Marks [P0]
**As a** Developer, **I want** every file's kind and size of change in a list I can tick off, **so that** I know what
is left to read.

```gherkin
Scenario: Each kind of change has its letter
  Given an added, a deleted, a renamed and a binary file
  When the Developer reviews the Worktree
  Then the list shows "A" with "+n −0", "D" with "+0 −n", "R old.css → card.css" and "B logo.png binary"
  And the files are grouped under their folder, e.g. "▾ web/forecast/"

Scenario: v ticks the open file
  Given 7 files, none viewed, and "login.go" (+40 −2) open
  When the Developer presses v
  Then the row of "login.go" shows "✓" and is dimmed
  And the list title says "Files · 1/7 viewed · L lines left" with L 42 lower than before
  And the file's bar shows "✓ viewed (v)"; v again removes the tick

Scenario: An edit by the agent withdraws the tick
  Given "login.go" is viewed
  When the agent edits "login.go"
  Then its tick is gone and "changed since viewed" shows in amber under its row
  And the viewed count goes down by 1

Scenario: A large file needs confirming
  Given "go.sum" has 5001 changed lines
  When the Developer opens it
  Then the changes area says "This file changed 5001 lines." with "enter open anyway" and "] next file"
  And its row shows "large · confirm to open" in amber
  And enter shows its lines; ] opens the next file instead

Scenario: Special files explain themselves
  Given a file renamed without content change and a binary file of 12.4 KB that became 13.1 KB
  When the Developer opens each
  Then the renamed file says "renamed, content unchanged"
  And the binary file says "binary file changed (12.4 KB → 13.1 KB), no line view"
```

### US-08 — Live and read-only [P0]
**As a** Developer, **I want** the page to keep up with the agent without moving me, and never to change anything,
**so that** I can review while work continues, safely.

```gherkin
Scenario: Lines added further down keep the reader's place
  Given the Developer reads "login.go" with the current line on new line 120
  When the agent adds lines at line 300
  Then the counts of "login.go" grow within a few seconds
  And the current line is still new line 120 at the same place on screen

Scenario: The open file is deleted by the agent
  Given the Developer reads "login.go"
  When the agent deletes "login.go"
  Then the file stays on screen with the note "deleted while you were reading · ] next file"

Scenario: A new file appears unviewed
  Given the Developer is reviewing the Worktree
  When the agent creates "d.go"
  Then "d.go" appears in the file list without a tick and the file count grows by 1

Scenario: The page changes nothing
  Given the Developer is reviewing the Worktree
  When the Developer presses m, x, d or any other key the page does not list
  Then nothing happens: the Worktree's files, branch and commits are unchanged
```

---

## 4. Business Flow & Logic

- **Flow:** Agents page tile `d` → Review page on that Worktree · or alt+3 → picker (when nothing is chosen) → choose →
  first file open → read (j/k, n/N, ]/[, search) → tick (v) → next file … The Developer leaves with alt+1/alt+2; the
  chosen Worktree, Range, view, whitespace setting and ticks stay while the window runs (ticks are Viewed Marks and
  survive restarts).
- **Core Business Rules:**
  - Everything shown comes from the Daemon's Changes of the chosen Worktree and Range; the page never computes Changes.
  - Only Worktrees of the Current Project can be chosen; switching the Current Project clears the page.
  - Split view needs at least 120 columns; below that the view is unified whatever was chosen; the choice returns when
    the terminal is wide enough again.
  - Folding: each change keeps 3 unchanged lines before and after; an unchanged stretch longer than 8 lines becomes one
    line "⋯ N unchanged lines · enter to expand" (N = the lines hidden); stretches of 8 lines or fewer are shown.
  - Large: more than 5000 changed lines (the Daemon's Large File) → confirmation before the lines are shown.
  - Lines left = added + removed lines of files not viewed (the Daemon's Lines Left).
  - n/N follow the order of the file list, then the order of changes in a file; a change is one run of removed and/or
    added lines.
- **Edge Cases:**
  - The chosen Worktree is removed (merged or cleaned up) → the page clears and the picker shows.
  - The Daemon becomes unreachable → the frame's daemon-away screen (unchanged); on return the page reloads.
  - The open file disappears from the Range → kept on screen with the deleted note (US-08).
  - A file that cannot be read by the Daemon → the changes area shows the Daemon's refusal in rose; the list keeps working.

---

## 5. UI/UX Design & Interaction

- **Look:** `design/r1-split.png` (split, toolbar, file list), `design/r2-unified-search.png` (unified, narrow toolbar,
  search line), `design/r3-special.png` (large-file confirmation, special-file texts), `design/r4-picker.png` (picker).
  Colours: amber focus / attention, emerald added, rose removed and deleted, cyan renamed and the chosen view,
  muted grey for secondary text; soft red / green bands with stronger bands for Changed Words; the search mark is an
  amber-brown band.
- **File list row:** gutter selection bar · tick `✓` (emerald) · status letter (M amber, A emerald, D rose, R cyan,
  B grey) · name · counts right-aligned (`+a` emerald `−r` rose, or `binary`). Notes under a row: "whitespace only"
  (muted), "changed since viewed" and "large · confirm to open" (amber).
- **File bar:** status letter, path (bold), `+a −r`, and on the right the language name and `□ viewed (v)` /
  `✓ viewed (v)` (emerald).
- **Empty / loading:** "No changes"; while the first answer is on its way the changes area says "loading…".
- **Key hints:** changes focused (US-05 text); file list focused: "w worktree · j/k move · enter read · ]/[ next/prev
  file · v viewed · s split/unified · a/c/u range · i whitespace · / search · tab files ⇄ changes"; search typed:
  "enter done · esc close search"; search kept: "n/N next/prev match · s split/unified · esc close search" (narrow:
  "s split (needs 120 columns)"); large screen adds "enter open anyway"; picker: "↑↓ choose · enter review · esc close".

---

## 6. Non-Functional Requirements

- **Performance:** switching files or Range answers within 1 s for files up to 5000 changed lines; scrolling and
  moving the current line never wait for the Daemon; live refresh does not flicker or jump.
- **Security:** read-only; names and file contents drawn on screen are inert (no terminal control sequences from file
  contents or names reach the Developer's terminal).
- **Compatibility:** 80 × 24 minimum; true-colour terminals get the exact colours, others the nearest.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** the Daemon's Changes (merged, diff-content); the page frame (merged, workspace-pages);
  a standard syntax highlighter.
- **Known Risks:** syntax colours must stay readable on both bands (tuned colours); the Terminals page is built at the
  same time and touches the same frame (its own page slot).

---

## 8. Appendix

- `BRIEF.md` (decisions and Assumptions), `design/*.png`.
- `.sdd/2026-12-09-diff-content/PRD.md` — the meaning of Range, Changed Section, Changed Words, Whitespace Only,
  Large File, Viewed Mark, Changed Since Viewed, Lines Left.
