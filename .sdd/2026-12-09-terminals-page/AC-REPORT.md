# AC Report — Terminals Page

**Command:** `go test -tags acceptance ./test/acceptance/...` (whole suite, workspace tests included)
**HEAD under test:** 28173b9 (`fix(tui): remove a terminal's tab as soon as it is closed`, after a3cae14)
**Result:** ALL PASS — 439 passing tests, 0 failing, whole suite (workspace tests included).

Strengthened since the previous green run (d36b70a), per PRD section 4 ("its programs are hung up"):
- US-02 "Closing one of two terminals": a background job (`sleep 600.13662 &`, pid recorded with `echo $!`) must be gone
  within 5 s after ctrl+w, in addition to the shell.
- US-04 "Closing the project ends its terminals": a background job in each of the two shells must be gone within 5 s
  after the project is closed, in addition to the shells.
Against the code before a3cae14 both failed (jobs survived); both pass now.

History: ee90275 had 4 failures (worktrees missing from the chooser), fixed by d36b70a.

## Scenario → result

| Scenario | Result |
| :--- | :--- |
| US-01 A project without terminals | PASS |
| US-01 Opening a terminal in the project folder | PASS |
| US-01 A second terminal in the same place gets a number | PASS |
| US-01 Opening a terminal in a worktree | PASS |
| US-01 A project without worktrees offers only the project folder | PASS |
| US-01 Cancelling the chooser | PASS |
| US-01 A closed project has no terminals to open | PASS |
| US-02 Moving to the next tab | PASS |
| US-02 Moving past the last tab stays on it | PASS |
| US-02 Closing one of two terminals | PASS |
| US-02 Closing the last terminal | PASS |
| US-03 Keys reach the shell while typing | PASS |
| US-03 The tab row says how to leave while typing | PASS |
| US-03 Leaving with ctrl+g | PASS |
| US-03 enter resumes typing | PASS |
| US-03 Leaving works in every keyboard encoding (6 encodings) | PASS ×6 |
| US-03 Switching page while typing keeps the shell running | PASS |
| US-03 Coming back to the page types into the current shell | PASS |
| US-04 Only the current project's terminals have tabs | PASS |
| US-04 Terminals survive closing and reopening the window | PASS |
| US-04 A shell that exits keeps its tab | PASS |
| US-04 Typing into an exited shell is refused | PASS |
| US-04 Closing the project ends its terminals | PASS |
| US-05 Terminals never appear as agents | PASS |
| US-05 Terminals do not use up the concurrency cap | PASS |
| US-06 A shell gets the page's size | PASS |
| US-06 Resizing the window resizes the shell | PASS |
| workspace-pages: alt+2 shows the Terminals page, alt+3 not available yet (updated assertion) | PASS |

## Test fixes made in this run (genuine test mistakes)

- The chooser's selection marker `▌` was read as part of the row text; it is now stripped when parsing rows.
- "Keys reach the shell while typing" typed `q` and `echo hi` back to back (`qecho`); `q` is now sent as its own line.
