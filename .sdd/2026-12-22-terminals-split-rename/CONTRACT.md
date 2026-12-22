# Contract Traceability Matrix — Terminals Split & Rename

Contract: PRD.md (v1.0)
Design map: ARCH.md (section 7 Traceability used as a map only)
Implementation: `internal/shell`, `internal/infrastructure/sqlite`, `tui/terminals`, `tui/client`, `tui/canvas`
Oracle: Acceptance Criteria (33 scenarios) + 8 business rules + 3 edge cases + NFRs
Reviewed HEAD: 0c487a8 (branch feat/terminals-split-rename, base main)

Ceiling: this is a static conformance audit. The verdict comes from comparing each Then-outcome (derived from the PRD
before reading code) with the test's assertions and the production code path. Corroboration only: `go build ./...`,
`go vet ./...`, `go test ./internal/shell/... ./internal/infrastructure/sqlite/... ./tui/...` and
`go test -tags acceptance ./test/acceptance/... -run Terminal` all pass; no invented scenario was executed.

Jev: ran on the 33 AC clauses (jev-latest). Jev saw only the line ranges passed. For 5 clauses that first came back
"disagree" the references were corrected and re-run (AC-1.2, AC-2.1, AC-2.5, AC-3.6, AC-4.6); the table shows the
re-run result. Status and Route are copied as the script returned them.

Test files: TUI = `tui/terminals_split_rename_test.go` (TS) and `tui/terminals_page_test.go` (TP); Daemon use case =
`internal/shell/tabs_usecase_test.go`; acceptance = `test/acceptance/terminals_split_rename_test.go` (AT).

## Clauses

| ID | Clause (scenario) | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|-------------------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-1.1 | US-01 Arriving on the page does not type | After alt+2 "main" is the current tab, no "TYPING", the next key never reaches main's shell | terminals_page.go:98 (Show), keys.go:62 | TP:310 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.49 | ✅ conforms | escalate (low confidence) |
| AC-1.2 | US-01 Enter starts typing into the Focused Terminal | Tab row reads "TYPING · ctrl+g to leave" and the next letter appears in main's shell | keys.go:92, terminals_page.go:283 | TP:319 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | unclear 0.24 | ❔ unclear | escalate (disagree) |
| AC-1.3 | US-01 ctrl+g leaves typing | "TYPING" gone, page in navigation | terminals_page.go:301 (StopTyping) | TP:342 | asserts-oracle | produces-oracle | asserts-oracle 0.77 | produces-oracle 0.72 | ✅ conforms | recheck |
| AC-1.4 | US-01 A new Terminal is typed into at once | Tab "main" opens and the tab row shows the typing reminder | keys.go:171, terminals_page.go:247 | TP:123 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.61 | ✅ conforms | recheck |
| AC-1.5 | US-01 An Exited Terminal cannot be typed into | enter keeps navigation; bottom line warns "main has exited" | keys.go:109 | TP:406 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.29 | ✅ conforms | escalate (low confidence) |
| AC-2.1 | US-02 ] moves to the next tab | "auth-worker" becomes current and its screen is shown | keys.go:84, terminal_tabs.go:139 | TP:214 | asserts-oracle (screen shown is only implied by the folder suffix) | produces-oracle | shallow 0.28 | not-implemented 0.33 | ❌ gap | escalate (disagree) |
| AC-2.2 | US-02 ] stops at the last tab | Last tab stays current | terminal_tabs.go:139 | TP:214 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.63 | ✅ conforms | recheck |
| AC-2.3 | US-02 [ stops at the first tab | First tab stays current | terminal_tabs.go:139 | TP:214 | asserts-oracle | produces-oracle | asserts-oracle 0.83 | produces-oracle 0.43 | ✅ conforms | escalate (low confidence) |
| AC-2.4 | US-02 While typing, ] goes to the shell | "]" appears in main's shell, main stays current | keys.go:62-69 | TP:228 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.87 | ✅ conforms | accept |
| AC-2.5 | US-02 The old tab keys no longer switch tabs | ctrl+→ then alt+→ leave main current | keys.go:62-106 (no case; tabSteps removed) | TP:237 (5 encodings) | asserts-oracle | produces-oracle | asserts-oracle 0.67 | not-implemented 0.41 | ❌ gap | escalate (disagree) |
| AC-2.6 | US-02 A click on a tab makes it current | auth-worker current, page in navigation | mouse.go:104 | TS:197 | asserts-oracle | produces-oracle | asserts-oracle 0.28 | produces-oracle 0.93 | ✅ conforms | escalate (low confidence) |
| AC-2.7 | US-02 A click on a tab's × closes that tab | Tab "main" gone with every Terminal it held; auth-worker is the only tab | mouse.go:104, keys.go:202 | TS:206 | asserts-oracle | produces-oracle | asserts-oracle 0.81 | produces-oracle 0.76 | ✅ conforms | recheck |
| AC-2.8 | US-02 A click on + new terminal opens the place chooser | "New terminal" chooser opens, project folder first | mouse.go:104, keys.go:122 | TS:216 | asserts-oracle | produces-oracle | asserts-oracle 0.35 | produces-oracle 0.40 | ✅ conforms | escalate (low confidence) |
| AC-3.1 | US-03 v splits side by side | main left, "main (2)" right in the project folder, focused and typed into | keys.go:133, usecase.go:99/402, terminals_page.go:247 | TS:69, AT:90 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.73 | ✅ conforms | recheck |
| AC-3.2 | US-03 s splits stacked | auth-worker on top, "auth-worker (2)" below, same worktree, focused and typed into | keys.go:133, usecase.go:99 | TS:82, AT:102 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.84 | ✅ conforms | recheck |
| AC-3.3 | US-03 h and ← move the focus left | Left Terminal focused; → or l focuses the right one again | keys.go:74, terminal_tabs.go:181, canvas/geometry.go:64 | TS:97 | asserts-oracle | produces-oracle | asserts-oracle 0.83 | produces-oracle 0.52 | ✅ conforms | escalate (low confidence) |
| AC-3.4 | US-03 The focus stops at the edge | Left Terminal stays focused | terminal_tabs.go:181, canvas/geometry.go:64 | TS:97 | asserts-oracle | produces-oracle | asserts-oracle 0.81 | produces-oracle 0.49 | ✅ conforms | escalate (low confidence) |
| AC-3.5 | US-03 Splits nest | Three Terminals: one left, two stacked on the right | tabs_domain.go:44-64,127; split_layout.go:58 | TS:111, AT:114 | asserts-oracle | produces-oracle | asserts-oracle 0.81 | produces-oracle 0.41 | ✅ conforms | escalate (low confidence) |
| AC-3.6 | US-03 A split with no room is refused | Terminals unchanged, warning "no room to split this terminal" when narrower than 41 columns | split_layout.go:88, keys.go:133 | TS:126 (width 40 refused) | asserts-oracle | produces-oracle | asserts-oracle 0.29 | produces-oracle 0.73 | ✅ conforms | escalate (low confidence) |
| AC-3.7 | US-03 A click on a Terminal focuses it without typing | Left Terminal focused, page in navigation | mouse.go:80 | TS:232 | asserts-oracle | produces-oracle | asserts-oracle 0.48 | produces-oracle 0.79 | ✅ conforms | escalate (low confidence) |
| AC-3.8 | US-03 ctrl+w closes the whole tab | Tab gone, all three shells end | keys.go:202, usecase.go:556 | TS:176, AT:159 | asserts-oracle | produces-oracle | asserts-oracle 0.47 | produces-oracle 0.73 | ✅ conforms | escalate (low confidence) |
| AC-3.9 | US-03 A Terminal of a split that ends goes away | Tab shows only "main", filling the tab | usecase.go:466-492, terminal_tabs.go:57 | TS:165, AT:137, tabs_usecase_test.go:186 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.55 | ✅ conforms | escalate (low confidence) |
| AC-3.10 | US-03 The last Terminal of a tab that ends stays as exited | Tab stays reading "main · exited" with its last screen | usecase.go:466-492, dto.go:51 | AT:149, TP:406 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.92 | ✅ conforms | accept |
| AC-3.11 | US-03 The layout comes back after the window is reopened | Same three Terminals in the same places | terminal_tabs.go:57, delivery.go:84 | TS:146, AT:296 | asserts-oracle | produces-oracle | asserts-oracle 0.31 | produces-oracle 0.27 | ✅ conforms | escalate (low confidence) |
| AC-3.12 | US-03 The layout comes back after a Daemon restart | Three Terminals, same names, same places | usecase.go:239 (restoreTabs), tabs_domain.go:144 | AT:177, tabs_usecase_test.go:379 | asserts-oracle | produces-oracle | asserts-oracle 0.80 | produces-oracle 0.37 | ✅ conforms | escalate (low confidence) |
| AC-3.13 | US-03 Names on a split tab | Tab reads "main (2)"; each Terminal shows its own name on its top line | terminal_tabs.go:238, view.go:214 | TS:69, TS:263 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.32 | ✅ conforms | escalate (low confidence) |
| AC-4.1 | US-04 n renames the Focused Terminal | Terminal reads "tests" in its tab and on its top line | keys.go:98/148, terminals_page.go:264 | TS:248, TS:263 | asserts-oracle | produces-oracle | asserts-oracle 0.77 | produces-oracle 0.77 | ✅ conforms | recheck |
| AC-4.2 | US-04 A renamed Terminal gives its number back | New project-folder Terminal is "main (2)" | domain.go:84,155 | AT:228 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.48 | ✅ conforms | escalate (low confidence) |
| AC-4.3 | US-04 Two Terminals may share a name | Both read "tests" | domain.go:155, usecase.go:512 | AT:240 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.89 | ✅ conforms | accept |
| AC-4.4 | US-04 A blank name is refused | Warning "a terminal name may not be blank"; Terminal still "main" | rename_prompt.go:56, keys.go:148 | TS:278, AT:253 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.96 | ✅ conforms | accept |
| AC-4.5 | US-04 esc cancels the rename | Terminal still reads "main" | keys.go:148 | TS:290 | asserts-oracle | produces-oracle | asserts-oracle 0.64 | produces-oracle 0.72 | ✅ conforms | recheck |
| AC-4.6 | US-04 A Terminal Name is kept across a Daemon restart | Terminal reads "tests" after restart | usecase.go:512, domain.go:100 | AT:278 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.83 | ✅ conforms | recheck |
| AC-4.7 | US-04 An Exited Terminal cannot be renamed | No name asked for; warning "main has exited" | keys.go:98/109, domain.go:155 | TP:406, AT:265 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.48 | ✅ conforms | escalate (low confidence) |

### Business rules, edge cases, NFRs (shadow verdict only; Jev not run)

| ID | Clause | Impl | Test | Test audit | Code audit | Status |
|----|--------|------|------|------------|------------|--------|
| BR-1 | Focus: one Focused Terminal per tab, kept when switching tabs | terminal_tabs.go:34 (settle), :86 | terminal_tabs_test.go:109 | asserts-oracle | produces-oracle | ✅ conforms |
| BR-2 | Split: halves the Focused Terminal; new one takes right/bottom, starts in the same place, named by the Terminal Name rule | tabs_domain.go:44, usecase.go:99 | AT:90, AT:102 | asserts-oracle | produces-oracle | ✅ conforms |
| BR-3 | Minimum size 20 x 5 of screen, otherwise refused | split_layout.go:88 | split_layout_test.go, TS:126 | asserts-oracle | produces-oracle | ✅ conforms |
| BR-4 | Neighbour: nearest Terminal in the direction, none means no change | terminal_tabs.go:181, canvas/geometry.go:64 | geometry_test.go, TS:97 | asserts-oracle | produces-oracle | ✅ conforms |
| BR-5 | A Terminal of a split that ends gives its half to its sibling; the last stays exited | usecase.go:466 | AT:137, AT:149 | asserts-oracle | produces-oracle | ✅ conforms |
| BR-6 | Closing a tab ends every Terminal in it | keys.go:202 | TS:176, AT:159 | asserts-oracle | produces-oracle | ✅ conforms |
| BR-7 | Terminal Name: lowest free number, renamed holds none, trimmed, not blank, may repeat, drawn made safe | domain.go:84,155; dto.go:45 | AT:228-264, dto_test.go:18, rename_prompt_test.go:57 | asserts-oracle | produces-oracle | ✅ conforms |
| BR-8 | Lasting: layout and names kept with Remembered Terminals; window and Daemon restart bring them back | usecase.go:239, sqlite/shell_tab_repository.go | AT:177, AT:278 | asserts-oracle | produces-oracle | ✅ conforms |
| EDGE-1 | A Terminal that cannot come back is left out; sibling fills its half; empty tab gone | usecase.go:239, tabs_domain.go:144 | AT:196 | asserts-oracle | produces-oracle | ✅ conforms |
| EDGE-2 | A split refused by the Daemon leaves the tab unchanged and shows the reason | terminals_page.go:247 | TS:136, AT:124 | asserts-oracle | produces-oracle | ✅ conforms |
| EDGE-3 | A rename that fails at the Daemon keeps the old name and shows the reason | terminals_page.go:264 | TS:313 | asserts-oracle | produces-oracle | ✅ conforms |
| NFR-sec | A Developer's name never repaints the window; Terminals stay Developer's Calls only | dto.go:45, rename_prompt.go:49; RenameShell is in neither `agentServices` nor `subtreeProcedures` (daemon.go:141,189) | dto_test.go:18, rename_prompt_test.go:57 | asserts-oracle | produces-oracle | ✅ conforms |
| NFR-perf | Split shows the new Terminal within 1 second | usecase.go:99 | none measures time (acceptance `window` test waits up to the suite's timeout) | shallow | produces-oracle | 🟠 not measured (accepted, no timing contract is testable here) |
| NFR-compat | macOS and Linux, any terminal size | tui/terminals (size guards `max(...,0)`, `max(...,1)`) | TS:126 (small window) | asserts-oracle | produces-oracle | ✅ conforms |

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| tui/terminals/terminals_page_mouse.go:80-100 | A press inside a Terminal also starts a text selection there and the wheel goes to the pane under the pointer | ARCH.md section 4 asks for it; PRD silent; undocumented, benign (no out-of-scope item) |
| internal/shell/usecase.go:99-110 | `ErrSplitAmbiguous` / `ErrSplitDirectionUnknown` validations | defensive Daemon input checks named in ARCH; undocumented in PRD, benign |
| terminals_page.go:204-221 | "<name> ended" warning when the typed Terminal leaves the list (also shown in the split-ends scenario) | pre-existing behaviour, benign |

No code implements an Out-of-Scope item (no resizing/dragging, no moving between tabs, no tab names, no close-one-Terminal key, Agents and Review pages untouched).

## Summary

- Conforms: 30/33 AC clauses by Jev's status (91%); by my independent shadow audit 33/33 conform. All 8 BR, 3 edge cases and 2 of 3 NFRs conform.
- Violations: none
- Mis-asserted: none
- Partial: none
- Gaps (Jev status): AC-2.1, AC-2.5. My recheck: both implemented. `]` is `case "]"` in `HandleKey` calling `TerminalTabsDomain.Move(1)`; the old tab keys have no case and the test sends the real ctrl+→, alt+→ encodings. Jev cannot prove an absence from a snippet. AC-2.1's test only implies "its screen is shown" through the folder suffix of the tab row (Nit).
- Unclear (Jev status): AC-1.2. My recheck: `enter` calls `runningFocused` then `beginTyping`; the badge is drawn by `tabRows`. Conforms.
- Orphans: 3, all benign
- Jev: ran on 33 clauses; 5 re-run after correcting line references
- Needs James: AC-1.2, AC-2.1, AC-2.5 (disagree between Jev and shadow; shadow says conforms). 17 further clauses were routed `escalate (low confidence)` and 9 `recheck` (4 were `accept`); each was re-read by me against the code and conforms. NFR-perf is not measurable by a test.
