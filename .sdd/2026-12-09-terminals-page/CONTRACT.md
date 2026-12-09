# Contract Traceability Matrix — terminals-page

Contract: `.sdd/2026-12-09-terminals-page/PRD.md`
Design map: `.sdd/2026-12-09-terminals-page/ARCH.md`
Evidence: `.sdd/2026-12-09-terminals-page/AC-REPORT.md` (HEAD 28173b9, all scenarios PASS; round 1 used d36b70a)
Implementation: `internal/shell/`, `internal/project/usecase.go`, `cmd/cajex/daemon.go`, `tui/terminals_page*.go`, `tui/terminal_tabs.go`, `tui/place_chooser.go`, `tui/shell_proxy.go`
HEAD audited: a696223 (round 1, all clauses) · 1e78204 (round 2, BR-6 only; code identical to 28173b9 + test additions)
Oracle: Acceptance Criteria (27 scenarios) + Core Business Rules (7) + Edge Cases (2 with observable effect) + Security NFR (1) = 37 clauses

> **Ceiling.** Static conformance audit. Each oracle was derived from the PRD before reading code; test and code were
> judged against it independently. Not re-run per clause: AC-REPORT (same HEAD) is the pass/fail signal. One
> clause (BR-6) was corroborated by a standalone reproduction outside the repo (see the BR-6 note); no project
> file was changed.

## Clauses

`Test audit` / `Code audit` = Claude's shadow verdict (recorded before Jev ran). `Jev test` / `Jev code` = Jev's pick
with confidence. `Status` and `Route` are as returned by `jev_audit.py`.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-1 | US-01 A project without terminals | "2 Terminals" highlighted; page says "No terminals" and "ctrl+t opens one"; bottom line has "ctrl+t new", no "ctrl+w close" | tui/terminals_page_view.go:93, tui/terminals_page_keys.go:10, tui/key_hints.go:16 | test/acceptance/terminals_test.go:331 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | diverges 0.24 | 🔴 violation | escalate (violation) |
| AC-2 | US-01 Opening a terminal in the project folder | chooser lists "project folder" first, highlighted; enter → current tab "main", folder at the right end, typing; `pwd` prints the project folder | tui/place_chooser.go:29, tui/terminals_page_keys.go:61, tui/terminals_page.go:236, internal/shell/usecase.go:56 | terminals_test.go:349 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.56 | ✅ conforms | escalate (low confidence) |
| AC-3 | US-01 A second terminal in the same place gets a number | tabs "main", "main (2)", "main (2)" current | internal/shell/domain.go:58, tui/terminal_tabs.go:44 | terminals_test.go:375 | asserts-oracle | produces-oracle | asserts-oracle 0.55 | produces-oracle 0.69 | ✅ conforms | escalate (low confidence) |
| AC-4 | US-01 Opening a terminal in a worktree | current tab "auth-worker"; `pwd` prints the worktree folder | tui/place_chooser.go:37, internal/shell/usecase.go:65 | terminals_test.go:392 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.21 | ✅ conforms | escalate (low confidence) |
| AC-5 | US-01 A project without worktrees offers only the project folder | chooser has exactly one row, "project folder" | tui/place_chooser.go:43 | terminals_test.go:414 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.76 | ✅ conforms | recheck |
| AC-6 | US-01 Cancelling the chooser | esc closes the chooser; no terminal exists | tui/terminals_page_keys.go:67 | terminals_test.go:431 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.99 | ✅ conforms | accept |
| AC-7 | US-01 A closed project has no terminals to open | bottom line "open the project first"; no chooser | tui/terminals_page_keys.go:35 | terminals_test.go:450 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.97 | ✅ conforms | accept |
| AC-8 | US-02 Moving to the next tab | "auth-worker" current; right end shows the worktree folder | tui/terminal_tabs.go:66, tui/terminals_page_view.go:55 | terminals_test.go:495 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.25 | ✅ conforms | escalate (low confidence) |
| AC-9 | US-02 Moving past the last tab stays on it | ctrl+→ on last keeps "auth-worker"; ctrl+← → "main" | tui/terminal_tabs.go:66 | terminals_test.go:506 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.48 | ✅ conforms | escalate (low confidence) |
| AC-10 | US-02 Closing one of two terminals | tab "main" gone, its shell ended, "auth-worker" current | tui/terminals_page_keys.go:42, tui/terminal_tabs.go:54, internal/shell/usecase.go:162 | terminals_test.go:521 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.85 | ✅ conforms | accept |
| AC-11 | US-02 Closing the last terminal | no tab; "No terminals" and "ctrl+t opens one" | tui/terminal_tabs.go:54, tui/terminals_page_view.go:99 | terminals_test.go:535 | asserts-oracle | produces-oracle | asserts-oracle 0.84 | produces-oracle 0.40 | ✅ conforms | escalate (low confidence) |
| AC-12 | US-03 Keys reach the shell while typing | "q", "echo hi", enter reach the shell; "hi" shows; window open | tui/terminals_page_keys.go:25, tui/terminals_page.go:335 | terminals_test.go:571 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.60 | ✅ conforms | recheck |
| AC-13 | US-03 The tab row says how to leave while typing | tab row "TYPING · ctrl+g to leave"; bottom line "ctrl+g back to Cajex" | tui/terminals_page_view.go:59, tui/terminals_page.go:360 | terminals_test.go:583 | asserts-oracle | produces-oracle | asserts-oracle 0.67 | produces-oracle 0.07 | ✅ conforms | escalate (low confidence) |
| AC-14 | US-03 Leaving with ctrl+g | TYPING gone; bottom line "ctrl+t new · ctrl+w close · ctrl+←→ switch tab"; ctrl+t opens the chooser | tui/terminals_page.go:362, tui/key_hints.go:15 | terminals_test.go:590 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.25 | ✅ conforms | escalate (low confidence) |
| AC-15 | US-03 enter resumes typing | typing into "main" again | tui/terminals_page_keys.go:50 | terminals_test.go:601 | asserts-oracle | produces-oracle | asserts-oracle 0.76 | produces-oracle 0.65 | ✅ conforms | recheck |
| AC-16 | US-03 Leaving works in every keyboard encoding | ctrl+g / ctrl+] in plain, kitty, modifyOtherKeys stop typing; shell never receives the key | tui/key_scope.go:63 (frame, unchanged), tui/terminals_page_keys.go:25 | terminals_test.go:613 | asserts-oracle | produces-oracle | asserts-oracle 0.60 | not-implemented 0.05 | ❌ gap | escalate (disagree) |
| AC-17 | US-03 Switching page while typing keeps the shell running | Agents page shows; back on alt+2 tab "main" not exited, `sleep 600` alive | tui/terminals_page.go:110 | terminals_test.go:638 | asserts-oracle | produces-oracle | asserts-oracle 0.72 | produces-oracle 0.33 | ✅ conforms | escalate (low confidence) |
| AC-18 | US-03 Coming back to the page types into the current shell | typing into "main" on arrival | tui/terminals_page.go:98, tui/terminals_page.go:208 | terminals_test.go:660 | asserts-oracle | produces-oracle | asserts-oracle 0.60 | produces-oracle 0.99 | ✅ conforms | recheck |
| AC-19 | US-04 Only the current project's terminals have tabs | beta: exactly 1 tab (beta's); alpha: exactly its 2 tabs | tui/terminals_page.go:170, internal/shell/usecase.go:143 | terminals_test.go:678 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.56 | ✅ conforms | escalate (low confidence) |
| AC-20 | US-04 Terminals survive closing and reopening the window | after reopen, tab "main" and `sleep 600` alive | tui/terminals_page.go:118, internal/shell/usecase.go:143 | terminals_test.go:709 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.49 | ✅ conforms | escalate (low confidence) |
| AC-21 | US-04 A shell that exits keeps its tab | "main · exited", "bye" still shown, typing stopped; ctrl+w removes it | internal/shell/usecase.go:109, tui/terminals_page.go:214, tui/dto.go:218 | terminals_test.go:725 | asserts-oracle | produces-oracle | asserts-oracle 0.72 | produces-oracle 0.56 | ✅ conforms | escalate (low confidence) |
| AC-22 | US-04 Typing into an exited shell is refused | bottom line "main has exited"; typing does not start | tui/terminals_page_keys.go:52 | terminals_test.go:740 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.96 | ✅ conforms | accept |
| AC-23 | US-04 Closing the project ends its terminals | both shells ended; reopened alpha shows "No terminals" | internal/project/usecase.go:112, internal/shell/usecase.go:247 | terminals_test.go:753 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.69 | ✅ conforms | recheck |
| AC-24 | US-05 Terminals never appear as agents | exactly 1 tile; top bar "1 running" | cmd/cajex/daemon.go:112, internal/shell/usecase.go:30 | terminals_test.go:779 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.41 | ❔ unclear | escalate (disagree) |
| AC-25 | US-05 Terminals do not use up the concurrency cap | with cap 1 and 2 terminals, the agent starts and runs | cmd/cajex/daemon.go:112 | terminals_test.go:797 | asserts-oracle | produces-oracle | asserts-oracle 0.79 | unclear 0.51 | ❔ unclear | escalate (disagree) |
| AC-26 | US-06 A shell gets the page's size | `stty size` → "41 158" | tui/terminals_page.go:93, tui/terminals_page_keys.go:78 | terminals_test.go:812 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.20 | ❔ unclear | escalate (disagree) |
| AC-27 | US-06 Resizing the window resizes the shell | after 120×40, `stty size` → "35 118" | tui/terminals_page.go:136, tui/terminals_page.go:315 | terminals_test.go:818 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | diverges 0.19 | 🔴 violation | escalate (violation) |
| BR-1 | Place: project folder or one of the current project's worktrees; nowhere else | a terminal only starts in those folders | internal/shell/usecase.go:64 | internal/shell/usecase_test.go:76 | asserts-oracle | produces-oracle | asserts-oracle 0.73 | produces-oracle 0.81 | ✅ conforms | recheck |
| BR-2 | Tab name: `main` / Worktree Owner; lowest free number in the same place (exited included) from 2 | main, main (2), main (3); freed numbers reused; exited ones hold theirs | internal/shell/domain.go:58, internal/shell/usecase.go:88 | internal/shell/domain_test.go:15 | asserts-oracle | produces-oracle | mis-asserted 0.48 | diverges 0.53 | 🔴 violation | escalate (violation) |
| BR-3 | Order: opening order; a new terminal is current and typing | appended last, current, typing | tui/terminal_tabs.go:44, tui/terminals_page.go:243 | tui/terminal_tabs_test.go:70, tui/terminals_page_test.go:108 | asserts-oracle | produces-oracle | asserts-oracle 0.77 | produces-oracle 0.64 | ✅ conforms | recheck |
| BR-4 | Current tab after closing: right, else left, else none | right neighbour / left neighbour / none | tui/terminal_tabs.go:23 | tui/terminal_tabs_test.go:91 | asserts-oracle | produces-oracle | asserts-oracle 0.83 | produces-oracle 0.41 | ✅ conforms | escalate (low confidence) |
| BR-5 | Arriving on the page: running → typing; exited or none → not typing | as stated | tui/terminals_page.go:98 | tui/terminals_page_test.go:256, :308 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.79 | ✅ conforms | recheck |
| BR-6 | Lifetime: closing the tab hangs up its programs; anything alive after 2 s is ended by force; also ends on project close and Daemon stop | **every** program of the terminal ends on close / project close / Daemon stop | internal/shell/usecase.go:201, internal/shell/usecase.go:146-156, internal/shell/usecase.go:279, internal/infrastructure/pty/process_proxy.go:108 | test/acceptance/terminals_test.go:529, :764; internal/shell/hangup_test.go:21; internal/shell/usecase_test.go:327 | asserts-oracle | produces-oracle | asserts-oracle 0.77 | produces-oracle 0.87 | ✅ conforms | recheck |
| BR-7 | Not an agent: never listed, counted, queued, frozen or limited | shells invisible to agent machinery | internal/shell/usecase.go:30, cmd/cajex/daemon.go:112 | terminals_test.go:778–808 | asserts-oracle | produces-oracle | asserts-oracle 0.61 | produces-oracle 0.61 | ✅ conforms | recheck |
| EC-1 | A terminal closed elsewhere disappears at the next refresh | tab gone; typing into it stops | tui/terminals_page.go:199, tui/terminal_tabs.go:37 | tui/terminals_page_test.go:353 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.88 | ✅ conforms | accept |
| EC-2 | A project switch while typing stops typing; the other project's tabs show | typing off, other tabs | tui/terminals_page.go:170, :122 | terminals_test.go:678 (leaves before switching) | shallow | produces-oracle | no-test 0.12 | produces-oracle 0.83 | 🟡 partial | escalate (disagree) |
| NFR-SEC | No Agent Token in shells; output through emulation; names / folders inert | token empty; no raw bytes; sanitized labels | internal/shell/usecase.go:91, tui/dto.go:212, tui/place_chooser.go:43, tui/terminals_page_view.go:78 | internal/shell/usecase_test.go:72, tui/dto_test.go:44 | asserts-oracle | produces-oracle | asserts-oracle 0.63 | produces-oracle 0.64 | ✅ conforms | recheck |

### Notes on recheck / escalate rows

- **BR-6, round 2 (conforms, Jev and Claude agree; recheck done).** Since a3cae14, `Close` sends an explicit hang-up
  (`ProcessSignalHangUp` → SIGHUP to the shell's process group, `usecase.go:201`); interactive shells pass it on to
  their jobs. The terminal is released by the shell's own waiter once the shell has ended (`usecase.go:146-156`), so a
  blocked reader no longer delays anything. Project close and Daemon stop reach the same `Close` through `closeAll`.
  Tests now assert the oracle: AC-10 and AC-23 check a `sleep … &` job is gone (AC-REPORT, HEAD 28173b9, green), and
  `hangup_test.go` checks the same with real sh/bash/zsh. Recheck: that test re-run 3× green (≈0.5 s per close, not the
  2 s grace period); an extra probe through a `go test -overlay` file outside the repo (no project file changed), with a
  foreground `sleep 602` running and `sleep 601 &` in the background, ended both in sh, bash and zsh, 2/2 runs, no
  leftover process. Daemon stop with a background job has no acceptance scenario of its own; it shares `closeAll` →
  `Close` with project close.
- **BR-6, round 1 (violation, Jev and Claude agree; superseded).** `ShellUseCase.Close` relies on `process.Close()` (PTY master close) to hang
  the shell up. On macOS creack/pty v1.1.24 calls `f.Fd()` on the master, which puts it in **blocking** mode; while
  the pump goroutine (`usecase.go:115`) is blocked in `Read`, which is the normal state of an idle shell, Go defers the
  real `close(2)` until that `Read` returns. No SIGHUP is sent. After 2 s, `Signal(Kill)` reaches only the shell's own
  process group, and job-control shells put `cmd &` jobs in their own groups. Reproduced outside the repo with the same
  library calls: with the reader idle, `/bin/zsh`, `/bin/bash` and `/bin/sh` all failed to end within 2 s (3/3 runs
  each), and a `sleep 600 &` job **survived** every run. The same path runs for project close (`ProjectClosed`) and
  Daemon stop (`StopAll`). The unit test `usecase_test.go:172` "hung up without a kill" passes only because the mock's
  `Close` ends the process, so it is shallow against the oracle. AC-10/AC-23 stay green because they only check the
  shell's own pid, which the forced kill does end.
- **AC-1, AC-27, BR-2 (Jev: diverges, low/mid confidence).** Re-read: AC-1's top-bar highlight is frame code outside
  the refs given to Jev, and the empty hints come from `hintsTerminalsEmpty`. AC-27's `syncSizes` sends `ResizeShell`
  for every running tab whose sent size differs. BR-2's `Choose` keys on the place name, counts exited shells (they
  stay in `order` until closed) and reuses freed numbers (`domain_test.go:28-29`). AC-REPORT shows AC-1/AC-27 green on
  this HEAD. Claude finds no divergence. The Status stays as returned.
- **AC-16 (Jev: not-implemented 0.05).** The leave-key handling is the frame's (`key_scope.go:63`, `frame.go:271`),
  unchanged by this branch. The page never gets the key while typing. Six encodings are green in AC-REPORT.
- **AC-24/25/26 (Jev: unclear).** These need cross-package knowledge (agent list / spawn queue never see `ShellUseCase`;
  page height = window − chrome). The code has no reference from `internal/shell` to `AgentUseCase`, and AC-REPORT is
  green.
- **EC-2 (partial).** The acceptance test leaves typing (`w.leave()`) before switching project, so "switch while
  typing stops typing" is not exercised. `followProject → forgetShells` clears `typingID`.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| tui/terminals_page.go:216 | A shell that exits (or disappears) while typed into puts "<name> ended" on the status line | undocumented (PRD only says typing stops) |
| tui/place_chooser.go:37 (`Refresh`) | An open chooser re-lists places on every workspace refresh and keeps the highlight | undocumented (supports AC-4, harmless) |
| tui/terminals_page.go:161 | A refused resize is retried at the next size sync | undocumented |
| cmd/cajex/daemon.go:153 | `$SHELL` of the Daemon, `/bin/sh` when empty, is the shell program | in ARCH, not in PRD; not out-of-scope (no per-terminal choice) |

No orphan implements an Out-of-Scope item (no split panes, no shell choice, no cross-project sharing, no restart
survival, no mouse, no scroll-back UI).

## Summary

- Conforms: 29/37 clauses ✅ (78%) — round 2: BR-6 moved from violation to conforms
- Violations: 🔴 AC-1, AC-27, BR-2 (Jev, low/mid confidence. Claude's recheck finds no divergence; see notes)
- Mis-asserted: none
- Partial: 🟡 EC-2
- Gaps: ❌ AC-16 (Jev 0.05; frame-owned behaviour, green in AC-REPORT)
- Unclear: ❔ AC-24, AC-25, AC-26 (Jev; cross-package)
- Orphans: 4 (none out-of-scope)
- Jev: ran on 37 clauses (round 1); re-ran on BR-6 (round 2)
- Needs James: AC-1 / AC-27 / BR-2 (violation by Jev only), AC-16 / AC-24 / AC-25 / AC-26 / EC-2
  (disagree), plus the low-confidence rows marked `escalate` above
