# Product Requirements Document (PRD) — Worktree Changes and Viewed Marks

> **Superseded in part (2026-12-10, Folder Projects — `.sdd/2026-12-10-folder-project/`):** a Project is any folder
> (kept as chosen, no repository needed; no Project Folder holds another); its repositories are found by themselves;
> worktrees are cut at a place on a branch (started, taken over or followed from the remote) and kept under the
> Worktree Home, not in `<repository>/.worktrees/` (nothing is written to `.git/info/exclude` any more); only branches
> Cajex started are deleted. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Status:** Finalized (autonomous run; see Assumptions in `BRIEF.md`)
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (the Review page of the terminal UI is built on top of this)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** The Daemon can only say how many lines a Worktree's saved work changed. To read an agent's work
  properly, the Developer needs the changes themselves — every changed file with its kind of change and, line by line,
  what was removed and added, down to the exact words — and a way to tick files off as read that withdraws itself when
  the agent touches the file again.
- **Expected Outcome:**
  - For any Worktree of a Project, the Daemon answers its Changes in one of three Ranges (All, Committed, Uncommitted),
    with exact line numbers, Changed Words, renames, binary sizes, Whitespace-only and Large flags.
  - Unchanged lines around and between Changed Sections can be fetched on demand.
  - Viewed Marks survive a Daemon restart and are withdrawn automatically when the file's content changes.
  - Reading Changes never alters the Worktree.
  - The same answers can be read from the command line.
- **Out of Scope:** showing the Changes on screen (Review page feature); changing, staging, discarding or commenting on
  files; merging from here; syntax colouring; folding (the reader folds stretches of unchanged lines itself).

---

## 2. User Personas

- **Primary Role(s):** the Developer, reading an agent's work through the terminal UI or the command line, on their own
  machine with a running Daemon.
- **Usage Context:** while agents are still writing — the Changes are read again and again, so each answer reflects the
  Worktree folder as it is at that moment.

---

## 3. User Stories & Acceptance Criteria

Terms (see UL-MAP): **Changes** = what a Worktree changed, as a list of changed files and, per file, its Changed
Sections; **Split-off Point** = the latest change the Worktree's branch and its Base Branch have in common; **Range** =
All (default), Committed or Uncommitted; **Changed Section** = a run of removed / added lines with up to 3 unchanged lines
before and after it; **Changed Words** = the parts of a line that differ from its other version; **Viewed Mark** = the
Developer's tick on one file of one Worktree; **saved work** = the Worktree branch's commits; **uncommitted work** =
everything in the Worktree folder not yet committed, including files never added to git (files git is told to ignore
excluded). Line numbers start at 1. Every scenario runs against a Worktree of Project "alpha" unless it says otherwise.

### US-01 — Choose the Range of Changes [P0]
**As a** Developer, **I want** to see all of a Worktree's changes, or only its committed or only its uncommitted part,
**so that** I can review what the merge would bring in, or just the newest edits.

```gherkin
Scenario: All changes hold committed and uncommitted work
  Given a Worktree whose saved work changed "a.txt"
  And whose folder holds a new file "b.txt" that was never committed
  When the Developer asks for the Worktree's Changes without naming a Range
  Then the list holds exactly "a.txt" (modified) and "b.txt" (added)

Scenario: Committed only
  Given the same Worktree
  When the Developer asks for its Changes in Range Committed
  Then the list holds exactly "a.txt"

Scenario: Uncommitted only
  Given the same Worktree
  When the Developer asks for its Changes in Range Uncommitted
  Then the list holds exactly "b.txt" (added)

Scenario: An edit to a committed file that is not yet committed counts as uncommitted
  Given a Worktree with no saved work whose folder changed line 2 of the committed file "c.txt"
  When the Developer asks for its Changes in Range Uncommitted
  Then the list holds exactly "c.txt" (modified) with 1 added and 1 removed line

Scenario: A staged but uncommitted file counts as uncommitted
  Given a Worktree with no saved work where "d.txt" was created and staged but not committed
  When the Developer asks for its Changes in Range Uncommitted and in Range All
  Then both lists hold exactly "d.txt" (added)
  And Range Committed lists no files

Scenario: Work added to the Base Branch after the split-off is never shown
  Given a Worktree whose saved work changed "a.txt"
  And the Base Branch gained "c.txt" after the Worktree split off
  When the Developer asks for the Worktree's Changes in each of the three Ranges
  Then "c.txt" is in none of the lists

Scenario: A file changed in both a commit and the folder shows once with its final content
  Given a Worktree whose saved work changed line 1 of "a.txt" from "one" to "two"
  And whose folder then changed that line again to "three" without committing
  When the Developer opens "a.txt" in Range All
  Then "a.txt" is listed once
  And its only Changed Section removes "one" and adds "three"

Scenario: A Worktree without changes answers an empty list
  Given a Worktree with no saved work and an unchanged folder
  When the Developer asks for its Changes
  Then the list is empty and every total is 0
  And the command line prints "no changes"

Scenario: Files git is told to ignore are not shown
  Given a Worktree whose folder holds "debug.log", which the repository's ignore rules exclude
  When the Developer asks for its Changes
  Then "debug.log" is not listed
```

### US-02 — Read a file's changes line by line [P0]
**As a** Developer, **I want** each changed file's sections with old and new line numbers and exactly which words
changed, **so that** I can read the change like in the best code-review tools.

```gherkin
Scenario: One changed line with its changed word marked
  Given a committed 100-line file "config.txt" whose line 15 is "timeout = 30"
  And the Worktree changed that line to "timeout = 60"
  When the Developer opens "config.txt"
  Then there is one Changed Section
  And it shows unchanged lines 12, 13, 14 (old and new numbers equal), removed line 15 "timeout = 30",
    added line 15 "timeout = 60", and unchanged lines 16, 17, 18
  And in the removed line only "30" is marked as changed, and in the added line only "60"

Scenario: Changed words are found anywhere in the line, not only at its ends
  Given a committed line "a := compute(x, y)" that the Worktree changed to "b := compute(x, z)"
  When the Developer opens the file
  Then the removed line has exactly two Changed Words: "a" and "y"
  And the added line has exactly two Changed Words: "b" and "z"

Scenario: Words inserted into a line are marked only on the added side
  Given a committed line "sessions.Clear(ctx)" that the Worktree changed to "sessions.Clear(ctx, sessions.All)"
  When the Developer opens the file
  Then the added line has exactly one Changed Word stretch: ", sessions.All"
  And the removed line has no Changed Words

Scenario: Lines that share nothing are banded without Changed Words
  Given a committed line "return errors.New(\"login failed\")" that the Worktree replaced by "attempts.Record(ctx, email)"
  When the Developer opens the file
  Then the first is a removed line and the second an added line
  And neither has any Changed Words

Scenario: Two changes far apart make two sections with their own line numbers
  Given a committed 100-line file whose lines 15 and 60 the Worktree changed
  When the Developer opens the file
  Then there are two Changed Sections: the first covers lines 12 to 18, the second lines 57 to 63, on both sides

Scenario: Line numbers follow inserted lines
  Given a committed 100-line file where the Worktree inserted 2 new lines after line 5 and changed line 60
  When the Developer opens the file
  Then the first Changed Section shows old lines 3 to 8 and new lines 3 to 10, the 2 new lines numbered 6 and 7
  And the second Changed Section shows removed old line 60 and added new line 62, with unchanged old lines 57 to 59
    numbered 59 to 61 on the new side

Scenario: Changes close together share one section
  Given a committed 100-line file whose lines 15 and 22 the Worktree changed (6 unchanged lines between them)
  When the Developer opens the file
  Then there is one Changed Section covering lines 12 to 25

Scenario: Changes 7 unchanged lines apart make two sections
  Given a committed 100-line file whose lines 15 and 23 the Worktree changed (7 unchanged lines between them)
  When the Developer opens the file
  Then there are two Changed Sections: lines 12 to 18 and lines 20 to 26

Scenario: A change near the top has fewer lines before it
  Given a committed 100-line file whose line 2 the Worktree changed
  When the Developer opens the file
  Then the Changed Section starts at line 1 with 1 unchanged line before the change

Scenario: The last line lost its final line break
  Given a committed file "notes.txt" whose last line "end" ends with a line break
  And the Worktree removed that final line break and nothing else
  When the Developer opens "notes.txt"
  Then the removed line "end" and the added line "end" are shown
  And the added line carries the note that it has no line break at the end, and the removed line does not

Scenario: The last line gained a final line break
  Given a committed file whose last line "end" has no line break at the end
  And the Worktree added the line break and nothing else
  When the Developer opens the file
  Then the removed line "end" carries the note that it has no line break at the end, and the added line does not

Scenario: Opening a file the Range did not change is refused
  Given a Worktree that did not change "other.txt"
  When the Developer opens "other.txt"
  Then the request is refused as "file not changed"
```

### US-03 — Fetch unchanged lines on demand [P1]
**As a** Developer, **I want** to expand the unchanged lines between and around sections, **so that** I can read the
surroundings of a change.

```gherkin
Scenario: The unchanged lines between two sections
  Given a committed 100-line file whose lines 15 and 60 the Worktree changed
  When the Developer asks for the unchanged lines 19 to 56 of the new version
  Then lines 19 to 56 are returned in order with their text, each with the same old and new line number

Scenario: Unchanged lines below an insertion carry both numbers
  Given a committed 100-line file where the Worktree inserted 2 new lines after line 5 and changed line 60
  When the Developer asks for lines 20 to 22 of the new version
  Then the lines returned are new lines 20, 21, 22 with old line numbers 18, 19, 20 and the old file's text of those lines

Scenario: A range beyond the end of the file stops at the last line
  Given a committed 100-line file whose line 60 the Worktree changed
  When the Developer asks for lines 95 to 120 of the new version
  Then lines 95 to 100 are returned

Scenario: An unusable range is refused
  Given any changed file
  When the Developer asks for lines 10 to 5, or for a range starting before line 1
  Then the request is refused as "line range is not valid"
```

### US-04 — Know each file's kind of change [P0]
**As a** Developer, **I want** each file listed with how it changed, **so that** I know what to expect before opening it.

```gherkin
Scenario: A renamed file with unchanged content
  Given the Worktree renamed "old.css" to "card.css" without changing its content
  When the Developer asks for the Worktree's Changes
  Then there is one entry: renamed from "old.css" to "card.css", 0 added, 0 removed

Scenario: A renamed file whose content also changed is one entry
  Given the Worktree renamed the 20-line "util.go" to "helpers.go" and changed line 3
  When the Developer asks for the Changes and opens "helpers.go"
  Then there is one entry: renamed from "util.go" to "helpers.go", 1 added, 1 removed
  And its Changed Section removes old line 3 and adds new line 3

Scenario: A renamed file still in the folder only
  Given the Worktree renamed the committed "old.css" to "card.css" in its folder without committing
  When the Developer asks for the Changes in Range Uncommitted
  Then there is one entry: renamed from "old.css" to "card.css"

Scenario: A deleted file
  Given the Worktree deleted the committed 88-line "legacy.go"
  When the Developer asks for the Changes
  Then there is one entry: "legacy.go" deleted, 0 added, 88 removed
  And opening it shows one Changed Section removing old lines 1 to 88

Scenario: An added file
  Given the Worktree added the 31-line "attempts.go"
  When the Developer asks for the Changes
  Then there is one entry: "attempts.go" added, 31 added, 0 removed
  And opening it shows one Changed Section adding new lines 1 to 31

Scenario: A changed binary file shows its sizes and no lines
  Given the committed binary file "logo.png" of 12,400 bytes that the Worktree replaced by one of 13,100 bytes
  When the Developer asks for the Changes and opens "logo.png"
  Then the entry is binary with old size 12,400 bytes and new size 13,100 bytes, 0 added, 0 removed
  And opening it shows no Changed Sections

Scenario: An added binary file has only a new size
  Given the Worktree added the binary file "icon.png" of 512 bytes
  When the Developer asks for the Changes
  Then the entry is binary and added, with new size 512 bytes and no old size
```

### US-05 — Hide whitespace changes [P0]
**As a** Developer, **I want** to ignore changes that only add or remove spaces and tabs, **so that** re-indentation does
not hide the real changes.

```gherkin
Scenario: A re-indented file is flagged whitespace only
  Given the Worktree only re-indented 4 lines of the committed "card.tsx"
  When the Developer asks for the Changes with whitespace shown
  Then "card.tsx" is modified with 4 added and 4 removed lines, flagged "whitespace only"

Scenario: With whitespace ignored a re-indented file shows no line changes
  Given the same Worktree
  When the Developer asks for the Changes with whitespace ignored, and opens "card.tsx"
  Then "card.tsx" is still listed, flagged "whitespace only", with 0 added and 0 removed
  And opening it shows no Changed Sections

Scenario: Ignoring whitespace keeps the real changes of a mixed file
  Given the Worktree re-indented line 3 and changed the word on line 10 of the committed "main.go"
  When the Developer opens "main.go" with whitespace ignored
  Then only line 10 is shown as removed and added
  And "main.go" is not flagged "whitespace only"

Scenario: A file that only lost its final line break is whitespace only
  Given the Worktree removed only the final line break of the committed "notes.txt"
  When the Developer asks for the Changes with whitespace shown, and again with whitespace ignored
  Then with whitespace shown "notes.txt" has 1 added and 1 removed line, flagged "whitespace only"
  And with whitespace ignored it is listed with 0 added and 0 removed, flagged "whitespace only"

Scenario: With whitespace shown a changed indentation is marked
  Given a committed line "→x = 1" (one tab) that the Worktree changed to "→→x = 1" (two tabs)
  When the Developer opens the file with whitespace shown
  Then the line is shown removed and added
  And the removed line's tab and the added line's two tabs are its only Changed Words
```

### US-06 — Large files need asking [P1]
**As a** Developer, **I want** files with more than 5000 changed lines held back until I ask, **so that** generated
files do not flood the reading.

```gherkin
Scenario: Exactly 5000 changed lines is not large
  Given the Worktree changed a file by exactly 5000 added and removed lines in total
  When the Developer opens it
  Then its lines are returned and it is not flagged large

Scenario: 5001 changed lines is large and held back
  Given the Worktree changed "go.sum" by 5001 added and removed lines in total
  When the Developer asks for the Changes and opens "go.sum"
  Then "go.sum" is flagged large in the list
  And opening it returns its added and removed counts, flagged large, without any lines

Scenario: Asking explicitly returns a large file's lines
  Given the same "go.sum"
  When the Developer opens it asking for large files too
  Then its Changed Sections are returned in full
```

### US-07 — Viewed Marks [P0]
**As a** Developer, **I want** to tick a file off as read and have the tick withdrawn when the agent changes it, **so
that** I know exactly what is left to read.

```gherkin
Scenario: Marking a file viewed updates the counts
  Given a Worktree with 4 changed files, "login.go" (+3 −1) among them, none viewed, 20 changed lines in total
  When the Developer marks "login.go" viewed
  Then "login.go" is listed as viewed
  And the list says 1 of 4 files viewed and 16 changed lines left

Scenario: A Viewed Mark survives a Daemon restart
  Given "login.go" is marked viewed
  When the Daemon stops and starts again on the same record store
  Then "login.go" is still listed as viewed

Scenario: An edit by the agent withdraws the mark
  Given "login.go" is marked viewed
  When its content in the Worktree folder changes
  Then "login.go" is listed as not viewed and flagged "changed since viewed"

Scenario: Deleting a viewed file withdraws the mark
  Given "legacy.go" is marked viewed
  When it is deleted from the Worktree folder
  Then "legacy.go" is listed as deleted, not viewed, and flagged "changed since viewed"

Scenario: Marking again clears the flag
  Given "login.go" is flagged "changed since viewed"
  When the Developer marks it viewed
  Then it is listed as viewed and the flag is gone

Scenario: Unmarking
  Given "login.go" is marked viewed
  When the Developer unmarks it
  Then it is listed as not viewed and not flagged "changed since viewed"

Scenario: The mark belongs to the file, not to the Range
  Given "login.go" is marked viewed and changed both in a commit and in the folder
  When the Developer asks for the Changes in Range Committed and in Range Uncommitted
  Then "login.go" is listed as viewed in both

Scenario: Marks are kept per Worktree
  Given two Worktrees of Project "alpha" that both changed "login.go"
  When the Developer marks "login.go" viewed in the first
  Then "login.go" is not viewed in the second

Scenario: A path outside the Worktree cannot be marked
  When the Developer marks "../secret.txt" or "/etc/hosts" viewed
  Then the request is refused as "path is not inside the worktree"
```

### US-08 — Project scope and safety [P0]
**As a** Developer, **I want** Changes answered only for a Worktree of the Project I name, and never to disturb it,
**so that** projects stay isolated and reading is always safe.

```gherkin
Scenario: A Worktree of another Project is refused as unknown
  Given Worktree "w" belongs to Project "beta"
  When the Developer asks for the Changes of "w" as part of Project "alpha", opens one of its files, or marks one viewed
  Then each request is refused as "worktree not found"

Scenario: A removed Worktree is refused
  Given a Worktree that was removed
  When the Developer asks for its Changes
  Then the request is refused as "worktree not found"

Scenario: A Worktree whose folder was deleted by hand is refused
  Given a Worktree whose folder no longer exists
  When the Developer asks for its Changes
  Then the request is refused as "worktree not found"

Scenario: An unknown Project is refused
  When the Developer asks for Changes as part of a Project nobody registered
  Then the request is refused as "project not found"

Scenario: Reading changes leaves the Worktree untouched
  Given a Worktree with saved work, a staged file, an unstaged edit and a never-added file
  When the Developer lists its Changes in every Range, opens each file and fetches unchanged lines
  Then the Worktree's files, what is staged, its branch and its commits are exactly as before
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - **Ranges.** All = Split-off Point → Worktree folder (saved and uncommitted work together, one entry per file with its
    final state). Committed = Split-off Point → the branch's latest commit. Uncommitted = the branch's latest commit →
    Worktree folder, staged or not, including files never added (ignored files excluded). The Split-off Point is computed
    afresh on every request, so later work on the Base Branch never shows.
  - **Kinds of change:** added, modified, deleted, renamed (old and new path; content may also have changed; counts as
    one entry). A file is binary when git treats it as binary; binary entries carry old and new sizes in bytes (no old
    size when added, no new size when deleted) and no lines. A file is identified by its new path (its old path when
    deleted). Renames are found the way git finds them by default (at least half of the content kept).
  - **Changed Sections:** 3 unchanged lines before and after each change; changes 6 or fewer unchanged lines apart share
    one section. Removed lines carry only an old line number, added lines only a new one, unchanged lines both.
  - **Changed Words:** inside a section, each run of removed lines followed by added lines is examined; a removed line
    and an added line count as two versions of the same line when the visible characters they share (spaces and tabs
    not counted), counted on both sides, make up at least half of all visible characters of the two lines together;
    lines are matched in order (a later removed line never pairs with an earlier added line than a previous pair). For each such pair, the words that differ are
    marked on each side; a "word" is a run of letters, digits and underscores, or any single other character; spaces
    between two marked words on the same side are marked with them. A line without a matching other version has no
    Changed Words.
  - **Final line break:** a line that is the last line of its file version and has no line break after it carries the
    note "no line break at end"; adding or removing only that line break is a change.
  - **Whitespace:** when ignored, a line that differs from its other version only in spaces and tabs (amount, position,
    at the end, or a carriage return before the line break) is not a change, nor is adding or removing only the line
    break at the end of the file; such differences are never Changed Words. A changed text file whose every change is of that kind is flagged "whitespace only" in both settings; with
    whitespace ignored it is still listed, with 0 added and 0 removed lines. Empty lines added or removed are real changes.
  - **Large:** a text file whose added plus removed lines exceed 5000 (in the chosen Range and whitespace setting) is
    flagged large; opening it returns no lines unless large files are asked for explicitly.
  - **Unchanged lines on demand:** a request names the new version's lines from–to (inclusive); it is clipped to the
    file's length and returns each line's text with its new and old number (an added line in the range has no old
    number).
  - **Viewed Marks:** one per Worktree and file path, kept in the record store. A mark remembers a fingerprint of the
    file's content in the Worktree folder (or that the file was absent). On every answer, a file is viewed when its
    current fingerprint equals the remembered one; otherwise it is not viewed and flagged "changed since viewed".
    Marking again replaces the fingerprint; unmarking deletes the mark. Marks are independent of the Range and of the
    whitespace setting.
  - **Totals:** every list carries the number of files, lines added, lines removed, files viewed and changed lines left
    (added plus removed lines of listed files that are not viewed).
  - **Scope:** every request names a Project (identifier or Display Name) and a Worktree identifier; the Worktree must
    belong to that Project (its repository's Top Folder is the Project's), else it is "worktree not found".
- **Edge Cases:**
  - The Base Branch no longer exists → the Worktree falls back to the branch the deleted one was cut from (up the
    recorded Worktrees), else to the repository's default branch, and keeps that as its Base Branch. Only when no
    such branch exists is it refused as "base branch not found".
  - The Worktree changes while it is being read → the answer reflects some moment during the read; the next read is
    fresh. No locking against the agent.
  - A file whose text is not valid UTF-8 is still shown; bytes that are not valid UTF-8 are replaced by the Unicode
    replacement character.

---

## 5. UI/UX Design & Interaction

- Screens: none in this feature. The Review page (`.sdd/2026-12-09-review-page/design/*.png`) consumes these answers:
  status letter, `old → new`, counts, "binary", "whitespace only", "changed since viewed", "large · confirm to open",
  "N/M viewed · L lines left", sections with both line numbers, Changed Words and "no line break at end".
- **Command line** (for humans and tests):
  - list the Changes of a Worktree, optionally per Range and with whitespace ignored; prints "no changes" when empty;
  - open one file (optionally asking for large files) or fetch a range of its unchanged lines;
  - mark / unmark a file viewed.

---

## 6. Non-Functional Requirements

- **Performance:** listing the Changes of a typical Worktree (≤ 200 changed files) answers in under 1 s; opening a
  file with ≤ 5000 changed lines answers in under 1 s.
- **Security:** answers only for the named Project's Worktrees; paths never escape the Worktree folder; reading never
  writes to the Worktree folder, its staging area, its branch or its commits.
- **Compatibility:** git ≥ 2.38 (as already required by merge).
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** the git command line; existing Projects and Worktrees in the Daemon.
- **Known Risks:**
  - Changed Words matching is a heuristic; its threshold is fixed here so the tests can check it exactly.
  - Very large change runs make pairing lines expensive; matching may fall back to pairing lines in order for them.

---

## 8. Appendix

- `.sdd/2026-12-09-diff-content/BRIEF.md` (agreed with the owner), `.sdd/2026-12-09-review-page/BRIEF.md` + `design/`.
- `.sdd/2026-12-09-worktree-lifecycle/`, `.sdd/2026-12-09-merge-attach/` (Worktree records, Diff Summary).
