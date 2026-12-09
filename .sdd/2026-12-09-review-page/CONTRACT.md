# Contract Traceability Matrix — review-page

Contract: PRD.md (v1.0; decisions and gap-fillers in BRIEF.md §Assumptions)
Design map: ARCH.md (§8 Traceability)
Implementation: `tui/review_*.go`, `tui/change_dto.go`, `tui/daemon_change_proxy.go`, `tui/syntax.go`, frame changes in `tui/frame*.go`, `tui/key_scope.go`
Evidence: AC-REPORT.md (HEAD 0efdd5e; HEAD 3dc1a02 adds only the report) — all 46 acceptance subtests green
Audited HEAD: 3dc1a02 (round 1); AC-27, AC-36, AC-41, NFR-1 re-audited on e41b6ea (round 2)
Oracle: Acceptance Criteria — 57 clauses (43 AC scenarios, 11 business rules / edge cases / flow, 3 NFR; Analytics N/A skipped)

> **Ceiling.** Static conformance audit: each clause's oracle was derived from the PRD text before reading code; the test
> and the code path were then judged separately against it. No new probes were written or run; the verdicts come from
> the oracle comparison, not from the green suite. Jev (jev-latest) audited every clause; its `Status` and `Route` stand
> as returned, even where they differ from the shadow verdict.

## Clauses

`Test audit` / `Code audit` are Claude's shadow verdict. `Jev test` / `Jev code` are Jev's pick with its confidence.
`Status` and `Route` come from `jev_audit.py`. Test and Impl cite the first range given to Jev; the full ranges are in the
per-clause notes below when they matter.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-01 | US-01 The picker shows by itself when nothing is chosen | Picker box titled "Pick a worktree to review" lists auth-worker with branch and "3 files +71 −2" and docs-writer "no changes", ends with "Only worktrees of <project> are listed.", toolbar says "Reviewing nothing yet", bottom line "↑↓ choose · enter review · esc back" | `tui/review_page.go:124-139` | `test/acceptance/review_test.go:506-518` | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.44 | ✅ conforms | escalate (low confidence) |
| AC-02 | US-01 Choosing a Worktree in the picker | After choosing auth-worker, toolbar shows "auth-worker ▾" then "cajex/auth-worker → main" and the first changed file is open | `tui/review_page_keys.go:100-116` | `test/acceptance/review_test.go:520-535` | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.76 | ✅ conforms | recheck (mid confidence) |
| AC-03 | US-01 w opens the picker again | w opens the picker with auth-worker selected; esc closes it and the review of auth-worker is unchanged | `tui/review_page_keys.go:100-116` | `test/acceptance/review_test.go:537-550` | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.84 | ✅ conforms | recheck (mid confidence) |
| AC-04 | US-01 d on an agent tile opens that agent's Worktree | d on the focused auth-worker tile shows the Review page with "3 Review" highlighted, "auth-worker ▾" in the toolbar and no picker | `tui/review_page.go:124-139` | `test/acceptance/review_test.go:552-572` | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.85 | ✅ conforms | accept |
| AC-05 | US-01 A Worktree without Changes | Reviewing a Worktree without Changes shows "No changes" and file list title "Files · 0/0 viewed · 0 lines left" | `tui/review_page_view.go:318-341` | `test/acceptance/review_test.go:574-582` | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.65 | ✅ conforms | recheck (mid confidence) |
| AC-06 | US-01 Switching project clears the page | After switching Current Project from alpha to beta nothing of alpha is shown; picker lists only beta's worktrees and ends with "Only worktrees of beta are listed." | `tui/review_page.go:214-271` | `test/acceptance/review_test.go:584-605` | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.92 | ✅ conforms | accept |
| AC-07 | US-01 A project without Worktrees | Opening Review page for a project with no worktrees shows picker text "No worktrees in <project> yet." | `tui/review_page_view.go:420-427` | `test/acceptance/review_test.go:607-616` | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.93 | ✅ conforms | accept |
| AC-08 | US-02 The toolbar of a wide terminal | At 160 columns toolbar left: chip "auth-worker ▾" and muted "cajex/auth-worker → main"; right: "scope All Committed Uncommitted", "view Split Unified", "whitespace Show Hide" separated by "│"; All, Split, Show filled; others grey | `tui/review_page_view.go:94-146` | `test/acceptance/review_test.go:620-636` | asserts-oracle | produces-oracle | mis-asserted 0.53 | produces-oracle 0.32 | 🟠 mis-asserted | escalate (disagree) |
| AC-09 | US-02 All Changes hold committed and uncommitted files | Worktree with committed a.go and uncommitted b.go lists both files and scope All is filled | `tui/review_settings.go:22-31` | `test/acceptance/review_test.go:648-656` | asserts-oracle | produces-oracle | asserts-oracle 0.95 | unclear 0.36 | ❔ unclear | escalate (disagree) |
| AC-10 | US-02 c shows committed Changes only, u uncommitted only | c lists only a.go with Committed filled; u lists only b.go with Uncommitted filled; a lists both again | `tui/review_page_keys.go:181-209` | `test/acceptance/review_test.go:658-687` | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.33 | ✅ conforms | escalate (low confidence) |
| AC-11 | US-03 Split view at 160 columns | Split at 160: old on left, new on right, each line with its own number; Split filled | `tui/review_settings.go:39-51` | `test/acceptance/review_test.go:691-700` | asserts-oracle | produces-oracle | asserts-oracle 0.75 | produces-oracle 0.76 | ✅ conforms | recheck (mid confidence) |
| AC-12 | US-03 s switches to the unified view | s in split view at 160 shows removed lines above added lines in one column with numbers, Unified filled; s again returns to split | `tui/review_page_keys.go:211-222` | `test/acceptance/review_test.go:702-719` | asserts-oracle | produces-oracle | asserts-oracle 0.92 | unclear 0.32 | ❔ unclear | escalate (disagree) |
| AC-13 | US-03 119 columns is unified automatically | At 119 columns unified view shown, toolbar says "auto: terminal is 119 cols"; s keeps unified and bottom line says "split needs 120 columns" | `tui/review_settings.go:39-51` | `test/acceptance/review_test.go:721-734` | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.92 | ✅ conforms | accept |
| AC-14 | US-03 120 columns is split | At 120 columns the split view is shown | `tui/review_settings.go:39-51` | `test/acceptance/review_test.go:736-744` | asserts-oracle | produces-oracle | asserts-oracle 0.97 | unclear 0.68 | ❔ unclear | escalate (disagree) |
| AC-15 | US-03 The view follows a resize | Shrinking from 160 to 100 shows unified; growing back to 160 shows split again | `tui/review_page.go:179-187` | `test/acceptance/review_test.go:746-763` | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.76 | ✅ conforms | recheck (mid confidence) |
| AC-16 | US-04 Only the changed word carries the strong band | timeout = 30 -> 60: old line soft red band, new line soft green band; only "30" strong red and only "60" strong green | `tui/review_line.go:46-65` | `test/acceptance/review_test.go:767-786` | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.41 | ✅ conforms | escalate (low confidence) |
| AC-17 | US-04 A Go file is coloured and the bands stay distinct | Changed Go file: keywords, strings, comments each own colour; removed lines keep red background, added green under coloured text | `tui/syntax.go:40-86` | `test/acceptance/review_test.go:788-831` | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.32 | ✅ conforms | escalate (low confidence) |
| AC-18 | US-04 Line numbers on both sides and a blank side for an added line | Change adding 2 lines where 1 removed, split: removed and first added side by side with own numbers; left side of second added line blank | `tui/review_document.go:266-294` | `test/acceptance/review_test.go:833-859` | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.73 | ✅ conforms | recheck (mid confidence) |
| AC-19 | US-04 A long unchanged stretch is folded | 40 unchanged lines between two changes: 3 shown after first change and 3 before the second; one line "⋯ 34 unchanged lines · enter to expand" between | `tui/review_document.go:88-112` | `test/acceptance/review_test.go:861-874` | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.76 | ✅ conforms | recheck (mid confidence) |
| AC-20 | US-04 Enter expands a fold | Enter on the fold line shows the 34 lines with old and new numbers and the fold line is gone | `tui/review_page_keys.go:146-160` | `test/acceptance/review_test.go:876-889` | asserts-oracle | produces-oracle | asserts-oracle 0.49 | unclear 0.12 | ❔ unclear | escalate (disagree) |
| AC-21 | US-04 A short unchanged stretch is not folded | 6 unchanged lines between two changes: all 6 shown, no fold | `tui/review_document.go:230-240` | `test/acceptance/review_test.go:891-902` | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.83 | ✅ conforms | recheck (mid confidence) |
| AC-22 | US-04 Unchanged lines before the first change are folded | First change on line 15: first line of changes area says "⋯ 11 unchanged lines · enter to expand"; lines 12-14 shown before the change | `tui/review_document.go:88-112` | `test/acceptance/review_test.go:904-917` | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.39 | ✅ conforms | escalate (low confidence) |
| AC-23 | US-04 A long line is cut and can be scrolled sideways | 200-char added line in split at 160 ends at side edge with amber "›"; after → view moves right, line starts with amber "‹" and its end visible; back with ← the "‹" is gone | `tui/review_line.go:100-168` | `test/acceptance/review_test.go:919-964` | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.55 | ✅ conforms | escalate (low confidence) |
| AC-24 | US-04 Whitespace hidden turns a re-indented line into no change | Only change a re-indent: after i, Hide filled, file shows "only whitespace changed · press i to show it" instead of lines, list row keeps "whitespace only" | `tui/review_page_keys.go:187-189` | `test/acceptance/review_test.go:966-977` | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.89 | ✅ conforms | accept |
| AC-25 | US-05 n continues into the next file | On last change of file 1, n opens file 2 with current line on its first change; N returns to last change of file 1 | `tui/review_page_keys.go:239-279` | `test/acceptance/review_test.go:995-1014` | asserts-oracle | produces-oracle | asserts-oracle 0.57 | produces-oracle 0.63 | ✅ conforms | escalate (low confidence) |
| AC-26 | US-05 n after the last change of the last file | n on last change of last file: nothing moves, bottom line "no more changes" | `tui/review_page_keys.go:239-279` | `test/acceptance/review_test.go:1016-1034` | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.81 | ✅ conforms | recheck (mid confidence) |
| AC-27 | US-05 ] and [ move between files | ] opens file 2 and selects it in the list; [ opens file 1 again | `tui/review_page.go:528-556` | `test/acceptance/review_test.go:1036-1051` | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.31 | ✅ conforms | escalate (low confidence) · re-audited HEAD e41b6ea |
| AC-28 | US-05 tab moves the focus between the file list and the changes | tab moves amber border to file list; j selects next file and shows it at once | `tui/review_page_keys.go:63-98` | `test/acceptance/review_test.go:1053-1071` | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.88 | ✅ conforms | accept |
| AC-29 | US-05 The bottom line lists the keys of the focused part | Changes focused at 160: bottom line shows exact changes-focused key list | `tui/review_page_keys.go:10-61` | `test/acceptance/review_test.go:1073-1081` | asserts-oracle | produces-oracle | mis-asserted 0.11 | produces-oracle 0.80 | 🟠 mis-asserted | escalate (disagree) |
| AC-30 | US-06 Searching marks every match | "/token" enter: every token carries search mark; search line "/token  match 1 of 3 · n next · N previous · esc close"; current line first match | `tui/review_search.go:36-140` | `test/acceptance/review_test.go:1102-1126` | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.53 | ✅ conforms | escalate (low confidence) |
| AC-31 | US-06 n and N move between matches | 3 matches on match 1, n twice then N: search line "match 2 of 3" | `tui/review_page_keys.go:239-265` | `test/acceptance/review_test.go:1128-1144` | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.60 | ✅ conforms | recheck (mid confidence) |
| AC-32 | US-06 Keys type into the search line | While typing the search, q does not quit, search line shows "/q" | `tui/review_page.go:115-116` | `test/acceptance/review_test.go:1146-1158` | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.81 | ✅ conforms | recheck (mid confidence) |
| AC-33 | US-06 esc closes the search | esc removes search line and marks; n moves between changes again | `tui/review_page_keys.go:194-196` | `test/acceptance/review_test.go:1160-1184` | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.65 | ✅ conforms | recheck (mid confidence) |
| AC-34 | US-06 A search without matches | Searching "/zzz" with no occurrences: search line says "no matches" | `tui/review_search.go:117-123` | `test/acceptance/review_test.go:1186-1194` | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.91 | ✅ conforms | accept |
| AC-35 | US-07 Each kind of change has its letter | List shows "A" with "+n −0", "D" with "+0 −n", "R old.css → card.css", "B logo.png binary", grouped under "▾ web/forecast/" | `tui/review_page_view.go:193-260` | `test/acceptance/review_test.go:1200-1219` | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.69 | ✅ conforms | recheck (mid confidence) |
| AC-36 | US-07 v ticks the open file | v on open login.go (+40 −2) of 7: row shows ✓ and dimmed; title "Files · 1/7 viewed · L lines left" L 42 lower; file bar "✓ viewed (v)"; v again removes | `tui/review_page_keys.go:227-245` | `test/acceptance/review_test.go:1239-1265` | asserts-oracle | produces-oracle | asserts-oracle 0.93 | diverges 0.23 | ✅ conforms (ruling: main-agent, Jev overruled) | ruled · re-audited HEAD e41b6ea; verified on a19a8d0 |
| AC-37 | US-07 An edit by the agent withdraws the tick | Agent edit of viewed login.go: tick gone, amber "changed since viewed" under row, viewed count down by 1 | `tui/review_page.go:214-258` | `test/acceptance/review_test.go:1267-1284` | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.27 | ✅ conforms | escalate (low confidence) |
| AC-38 | US-07 A large file needs confirming | go.sum with 5001 changed lines: area says "This file changed 5001 lines." with "enter open anyway" and "] next file"; row "large · confirm to open" amber; enter shows lines; ] opens next file | `tui/review_page.go:407-411` | `test/acceptance/review_test.go:1286-1320` | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.79 | ✅ conforms | recheck (mid confidence) |
| AC-39 | US-07 Special files explain themselves | Renamed without content change says "renamed, content unchanged"; binary 12.4 KB -> 13.1 KB says "binary file changed (12.4 KB → 13.1 KB), no line view" | `tui/review_page.go:407-417` | `test/acceptance/review_test.go:1322-1342` | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.92 | ✅ conforms | accept |
| AC-40 | US-08 Lines added further down keep the reader's place | Reading login.go on new line 120, agent adds lines at 300: counts grow within seconds; current line still new line 120 at same screen place | `tui/review_page.go:214-258` | `test/acceptance/review_test.go:1346-1366` | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.55 | ✅ conforms | escalate (low confidence) |
| AC-41 | US-08 The open file is deleted by the agent | Agent deletes open login.go: file stays on screen with note "deleted while you were reading · ] next file" | `tui/review_page.go:326-367` | `test/acceptance/review_test.go:1368-1389` | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.85 | ✅ conforms | accept · re-audited HEAD e41b6ea |
| AC-42 | US-08 A new file appears unviewed | Agent creates d.go: appears in list without tick and file count grows by 1 | `tui/review_file_list.go:54-66` | `test/acceptance/review_test.go:1391-1403` | asserts-oracle | produces-oracle | asserts-oracle 0.72 | produces-oracle 0.35 | ✅ conforms | escalate (low confidence) |
| AC-43 | US-08 The page changes nothing | Pressing m, x, d or any unlisted key: nothing happens, worktree files, branch and commits unchanged | `tui/review_page_keys.go:63-90` | `test/acceptance/review_test.go:1405-1424` | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.71 | ✅ conforms | recheck (mid confidence) |
| BR-1 | Everything shown comes from the Daemon's Changes of the chosen Worktree and Range; the page never computes Changes. | Everything shown comes from the Daemon's Changes of the chosen Worktree and Range; the page never computes Changes | `tui/review_document.go:69-112` | `test/acceptance/review_test.go:767-786` | asserts-oracle | produces-oracle | asserts-oracle 0.63 | produces-oracle 0.91 | ✅ conforms | recheck (mid confidence) |
| BR-2 | Only Worktrees of the Current Project can be chosen; switching the Current Project clears the page. | Only Worktrees of the Current Project can be chosen; switching the Current Project clears the page | `tui/review_page.go:214-271` | `test/acceptance/review_test.go:584-605` | asserts-oracle | produces-oracle | asserts-oracle 0.77 | produces-oracle 0.87 | ✅ conforms | recheck (mid confidence) |
| BR-3 | Split view needs at least 120 columns; below that the view is unified whatever was chosen; the choice returns when the terminal is wide enough again. | Split needs >=120 columns; below that unified whatever chosen; choice returns when wide enough again | `tui/review_settings.go:39-51` | `tui/review_page_reading_test.go:69-103` | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.92 | ✅ conforms | accept |
| BR-4 | Folding: each change keeps 3 unchanged lines before and after; an unchanged stretch longer than 8 lines becomes one line "⋯ N unchanged lines · enter to expand"; stretches of 8 lines or fewer are shown. | Each change keeps 3 unchanged lines before/after; unchanged stretch longer than 8 becomes one fold line with N hidden; 8 or fewer shown | `tui/review_document.go:7-12` | `tui/review_document_test.go:57-100` | asserts-oracle | produces-oracle | asserts-oracle 0.52 | produces-oracle 0.63 | ✅ conforms | escalate (low confidence) |
| BR-5 | Large: more than 5000 changed lines → confirmation before the lines are shown. | More than 5000 changed lines (Daemon Large File) -> confirmation before lines shown | `tui/review_page.go:407-411` | `test/acceptance/review_test.go:1286-1320` | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.36 | ✅ conforms | escalate (low confidence) |
| BR-6 | Lines left = added + removed lines of files not viewed (the Daemon's Lines Left). | Lines left = added+removed of not-viewed files (Daemon's Lines Left) | `tui/review_file_list.go:136-139` | `test/acceptance/review_test.go:1239-1265` | asserts-oracle | produces-oracle | asserts-oracle 0.68 | produces-oracle 0.79 | ✅ conforms | recheck (mid confidence) |
| BR-7 | n/N follow the order of the file list, then the order of changes in a file; a change is one run of removed and/or added lines. | n/N follow file list order then order of changes in a file; a change is one run of removed and/or added lines | `tui/review_cursor.go:61-120` | `test/acceptance/review_test.go:995-1034` | asserts-oracle | produces-oracle | asserts-oracle 0.73 | produces-oracle 0.76 | ✅ conforms | recheck (mid confidence) |
| BR-8 | Edge: the chosen Worktree is removed → the page clears and the picker shows. | The chosen Worktree is removed -> the page clears and the picker shows | `tui/review_page.go:233-241` | `tui/review_page_test.go:335-355` | asserts-oracle | produces-oracle | asserts-oracle 0.52 | produces-oracle 0.91 | ✅ conforms | escalate (low confidence) |
| BR-9 | Edge: the Daemon becomes unreachable → the frame's daemon-away screen; on return the page reloads. | Daemon unreachable -> frame daemon-away screen unchanged; on return the page reloads | `tui/review_page.go:214-258` | `tui/review_page_test.go:366-396` | no-test | produces-oracle | no-test 0.33 | unclear 0.11 | ❔ unclear | escalate (disagree) |
| BR-10 | Edge: a file that cannot be read by the Daemon → the changes area shows the Daemon's refusal in rose; the list keeps working. | A file that cannot be read by the Daemon -> changes area shows the Daemon's refusal in rose; list keeps working | `tui/review_page.go:381-398` | `tui/review_page_reading_test.go:710-735` | asserts-oracle | produces-oracle | asserts-oracle 0.45 | produces-oracle 0.80 | ✅ conforms | escalate (low confidence) |
| BR-11 | Flow: the chosen Worktree, Range, view, whitespace setting and ticks stay while the window runs. | Chosen Worktree, Range, view, whitespace setting and ticks stay while the window runs when leaving with alt+1/alt+2 | `tui/review_page.go:124-146` | `tui/review_frame_test.go:116-121` | asserts-oracle | produces-oracle | shallow 0.44 | produces-oracle 0.43 | 🟠 mis-asserted | escalate (disagree) |
| NFR-1 | Performance: switching files or Range answers within 1 s for files up to 5000 changed lines; scrolling and moving the current line never wait for the Daemon; live refresh does not flicker or jump. | Switching files or Range answers within 1 s for files up to 5000 changed lines; scrolling and moving the current line never wait for the Daemon; live refresh does not flicker or jump | `tui/review_page.go:388-431` | `—` | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.72 | 🟡 partial | recheck (mid confidence) · re-audited HEAD e41b6ea |
| NFR-2 | Security: read-only; names and file contents drawn on screen are inert. | Names and file contents drawn on screen are inert: no terminal control sequences from contents or names reach the terminal | `tui/review_line.go:67-95` | `tui/review_line_test.go:70-100` | asserts-oracle | produces-oracle | asserts-oracle 0.76 | produces-oracle 0.91 | ✅ conforms | recheck (mid confidence) |
| NFR-3 | Compatibility: 80 × 24 minimum; true-colour terminals get the exact colours, others the nearest. | Works at 80 x 24 minimum; true-colour terminals get exact colours, others nearest | `tui/review_page_view.go:57-90` | `tui/review_page_reading_test.go:1020-1030` | shallow | produces-oracle | shallow 0.89 | unclear 0.16 | ❔ unclear | escalate (disagree) |

### Recheck / escalation notes (re-read after Jev; Status left as Jev set it)

- **AC-27 (🔴 per Jev, low confidence 0.17).** Re-read `tui/review_page_keys.go:169-172` → `FileListDomain.Next/Prev`
  (`tui/review_file_list.go:121-134`) → `openSelected` (`tui/review_page.go:346-359`): on the scenario's Given (file 1 of 3
  open, list in step with the open file) `]` opens and selects file 2 and `[` file 1 — the shadow verdict stands at
  produces-oracle. The divergence that does exist is outside this scenario's Given: once the open file leaves the
  Changes, `Apply` moves the selection onto its neighbour, so `]` skips a file (REVIEW-REPORT R1-1). Escalated.
- **NFR-1 (🔴 per Jev, shadow was unclear).** Agrees with REVIEW-REPORT R1-3: every ~1 s live refresh re-reads the open
  file and rebuilds `FileDocumentDomain` — chroma tokenising both full versions — inside `Update`
  (`tui/review_page.go:254-256`, `:420`, `tui/review_document.go:71-74`). Measured with chroma v2.27.0 on this machine:
  ~108 ms per rebuild for a 4.3k-line Go file, ~3.2 s for 110k lines; keys wait behind it. No test covers it.
- **AC-08 (🟠).** The test asserts the toolbar text and every button's fill, but not that `cajex/auth-worker → main` is
  muted (the oracle's "muted"). Code paints it `colourTextMuted` (`tui/review_page_view.go:104`). Shallow on one detail.
- **AC-29 (🟠, Jev confidence 0.11).** `waitBottom` waits for the exact hint string the PRD gives
  (`test/acceptance/review_test.go:1073-1081`); shadow verdict asserts-oracle. Escalated as a disagreement only.
- **BR-11 (🟠).** `tui/review_frame_test.go:116-121` checks only that the open file survives alt+1 / alt+3; Range, view,
  whitespace and the cursor are not asserted. Code keeps all state on `Hide` (`tui/review_page.go:142-146`).
- **AC-09, AC-12, AC-14, AC-20 (❔, Jev code confidence ≤ 0.68).** Re-read: default Range is the zero value
  `ChangeRangeAll` (`tui/review_settings.go:22-25`); `toggleView` flips `splitChosen` and `Rows(false)` lists removed then
  added (`tui/review_document.go:274-281`); `IsSplit(120)` is `width >= 120`; `enter` on a fold → `Expand` + rows rebuilt
  with both numbers (`tui/review_document.go:296-302`). Each mapped acceptance test is green (AC-REPORT). Shadow verdict
  produces-oracle for all four; escalated because Jev saw too little of the path.
- **BR-9 (❔).** Return from daemon-away relies on the frame's `workspaceChangedMsg` broadcast (`tui/frame.go:133`,
  `:410`) reaching `workspaceChanged` (list + open-file reload). No test drives away → back on the Review page.
- **NFR-3 (❔).** `tui/review_page_reading_test.go:1020-1030` only checks that 80 × 24 does not panic; nothing asserts the
  layout at 80 × 24 (file list `max(26, W/3)` = 26 columns, unified view) or the colour downsampling.
- Low-confidence `conforms` routed `escalate` (AC-01, AC-10, AC-16, AC-17, AC-22, AC-23, AC-25, AC-30, AC-37, AC-40,
  AC-42, BR-4, BR-5, BR-8, BR-10): re-read each path; shadow verdict produces-oracle, and each mapped test is green.

## Orphans (code with no PRD clause)

| Code | Description | Verdict |
|------|-------------|---------|
| `tui/review_page_keys.go:275-278` | `N` before the first change of the first file says "no earlier changes" | undocumented in PRD; recorded in BRIEF Assumption 5 |
| `tui/frame_view.go` (`renderBottomLine`, `IHintPolicy`) | bottom line drops whole trailing hints and appends global hints only when they fit, for this page | undocumented in PRD; BRIEF Assumption 7 / ARCH §2 |
| `tui/review_page_keys.go:126-137` | `ctrl+d/ctrl+u`, `g/G`, `←/→` keys of the changes area | PRD names ←/→ only; others BRIEF Assumption 2 / ARCH §3.9 |
| `tui/review_page_view.go:354-360` | binary added / deleted wordings ("binary file added (…)") | undocumented in PRD; BRIEF Assumption 8 |

None matches a PRD Out-of-Scope item (comments, notes to agents, merging, discarding, staging, the project folder, mouse,
computing Changes). The only writes are Viewed Marks, which the PRD asks for.

## Round 2 re-audit (HEAD e41b6ea)

Only the clauses whose code path the fix round changed were re-audited (shadow first, then Jev); every other row keeps
its round-1 verdict.

- **AC-27** → ✅ conforms (Jev code 0.31, escalated for low confidence). `]` / `[` now go through
  `ReviewPage.neighbour` (`tui/review_page.go:528-556`): the open file's neighbour in the list, or — when it left the
  Changes — the file next to it in the list as it was before. R1-1 resolved.
- **AC-36** → 🔴 violation per Jev (code `diverges 0.23`, low confidence; shadow `produces-oracle`). Re-read
  `tui/review_page_keys.go:227-245`: `v` now looks up the open file (`Lookup(openPath)`), marks / unmarks it and reloads the
  list; the row tick, dimming, title and file bar come from that list as before, and the acceptance test stays green.
  Status left as Jev set it; escalated.
- **AC-41** → ✅ conforms (accept).
- **NFR-1** → 🟡 partial: the document (chroma included) is now built inside the load command and an answer equal to
  the one on screen swaps nothing, so the update loop no longer tokenises every second (R1-3 resolved); no test
  measures responsiveness.

## Rulings (main-agent, HEAD a19a8d0)

- **AC-36 → ✅ conforms.** main-agent verified it in the real window on HEAD a19a8d0: pressing `v` on
  `tui/placeholder_page.go` (+4 −1, one of 8 files) showed an emerald ✓ and a muted name on its row, the title went from
  `0/8 viewed` to `1/8 viewed`, lines left from 5408 to 5403, and the file bar from `□ viewed (v)` to `✓ viewed (v)`;
  `v` again restored all of it. Jev's low-confidence `diverges 0.23` is overruled; this matches the shadow verdict
  (`produces-oracle`).
- **AC-08, AC-29, BR-11 (🟠 mis-asserted)** — accepted as non-blocking: the code conforms; the notes are about test
  depth (AC-08 does not assert the muted branch text, BR-11 checks only the open file across a page switch, AC-29 was a
  low-confidence disagreement).

## Summary

- Conforms: 47/57 clauses ✅ (82.5%) — round 2: AC-27 in; ruling: AC-36 conforms (main-agent)
- Violations: none (AC-36 ruled conforms by main-agent)
- Mis-asserted: AC-08, AC-29, BR-11 (accepted as non-blocking by main-agent)
- Partial: NFR-1
- Gaps: none
- Unclear: AC-09, AC-12, AC-14, AC-20, BR-9, NFR-3
- Orphans: 4 (all backed by BRIEF Assumptions; no out-of-scope behaviour)
- Jev: ran on 57 clauses (round 1) + 4 re-audits (round 2)
- Needs James: AC-36 resolved by main-agent ruling; low confidence AC-27 (round 2); disagreements AC-08, AC-09, AC-12, AC-14, AC-20, AC-29, BR-9, BR-11,
  NFR-3; low confidence AC-01, AC-10, AC-16, AC-17, AC-22, AC-23, AC-25, AC-30, AC-37, AC-40, AC-42, BR-4, BR-5, BR-8,
  BR-10
