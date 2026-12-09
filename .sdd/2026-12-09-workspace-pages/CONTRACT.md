# Contract Traceability Matrix — workspace-pages

Contract: PRD.md (v1.0) — §3 Acceptance Criteria, §4 Business Rules and Edge Cases, §6 Non-Functional Requirements
Design map: ARCH.md (§8 Traceability)
Implementation: `tui/`, `internal/attach/`, `internal/project/`, `internal/infrastructure/git/`, `internal/infrastructure/terminal/`
Evidence: AC-REPORT.md (acceptance suite green, every PRD scenario has a passing subtest)
Oracle: Acceptance Criteria (69 clauses: 54 AC, 12 BR, 3 NFR)
Reviewed head: f59cbb9 · Auditor: Claude Opus 5.5 (review-agent) · Jev: `jev-latest`

**Ceiling.** Static conformance audit: each clause's oracle was written from the PRD before any code was opened, then
the mapped test and the code path were judged against it independently. No new probes were written. Corroboration:
`go test -race` on `tui`, `internal/attach`, `internal/project`, `internal/infrastructure/terminal` green; the
acceptance results come from AC-REPORT.md. A Scenario Outline counts as one clause (AC-26: 6 examples, AC-51: 3).

## Clauses

`Test audit` / `Code audit` are Claude's shadow verdict, recorded before Jev ran. `Jev test` / `Jev code`, `Status` and
`Route` are copied from `jev_audit.py` as returned.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-1 | US-01 The window opens on the Agents page | Top bar shows cajex, 'alpha ▾', the three page tabs with '1 Agents' highlighted, and '● daemon · 1 running' | tui/frame_view.go:50-78<br>tui/domain.go:107-116<br>tui/config.go:44-48 | test/acceptance/workspace_test.go:562-576 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.41 | ✅ conforms | escalate (low confidence) |
| AC-2 | US-01 alt+2 and alt+3 show pages that are not available yet | alt+2 shows 'Terminals is not available yet' with tab 2 highlighted; alt+3 the same for Review; alt+1 brings the tiles back | tui/key_scope.go:67-72<br>tui/frame.go:309-318<br>tui/placeholder_page.go:32-44 | test/acceptance/workspace_test.go:578-605 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | unclear 0.44 | ❔ unclear | escalate (disagree) |
| AC-3 | US-01 The running count counts only the current project's live agents | With 2 running and 1 ended agent of alpha, top bar shows '2 running' | tui/domain.go:107-129 | test/acceptance/workspace_test.go:607-622 | asserts-oracle | produces-oracle | asserts-oracle 0.84 | produces-oracle 0.89 | ✅ conforms | recheck (mid confidence) |
| AC-4 | US-02 A key that belongs elsewhere does nothing on the Agents page | Pressing 'a' while navigating opens no form and changes nothing | tui/key_scope.go:98-103<br>tui/agents_page_keys.go:30-72 | test/acceptance/workspace_test.go:626-643 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.92 | ✅ conforms | accept |
| AC-5 | US-02 Adding a project is offered from the command palette | ctrl+k then 'Add project' opens a form with fields Folder and Name | tui/frame.go:339-359<br>tui/frame.go:440-446 | test/acceptance/workspace_test.go:645-658 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | unclear 0.19 | ❔ unclear | escalate (disagree) |
| AC-6 | US-02 While typing, the window's keys go to the agent | While typing into x, 'q' and 'a' reach x; window stays open, no form | tui/key_scope.go:83-87<br>tui/agents_page_keys.go:30-36<br>tui/screen.go:47-53 | test/acceptance/workspace_test.go:660-679 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.60 | ✅ conforms | recheck (mid confidence) |
| AC-7 | US-02 Page keys still work while typing | alt+2 while typing shows the Terminals page; agent x still running | tui/key_scope.go:67-72<br>tui/frame.go:309-318<br>tui/agents_page.go:96-100 | test/acceptance/workspace_test.go:681-696 | asserts-oracle | produces-oracle | asserts-oracle 0.41 | diverges 0.43 | 🔴 violation | escalate (violation) |
| AC-8 | US-02 The full key list of the current page | '?' shows a key list with the Agents page keys (enter type, z zoom, x stop, s start, d review changes, f freeze project, F freeze all, v messages, move) and global keys (ctrl+k, ctrl+p, alt+1-3, ?, q) | tui/frame_view.go:208-219<br>tui/agents_page_keys.go:13-16<br>tui/key_hints.go:20 | test/acceptance/workspace_test.go:698-715 | shallow | produces-oracle | asserts-oracle 0.16 | produces-oracle 0.39 | ✅ conforms | escalate (disagree) |
| AC-9 | US-02 The bottom line follows the focus | Focused running tile: bottom line exactly 'enter type · z zoom · d review changes · x stop · ←↑↓→ move · ctrl+p projects · ctrl+k commands · alt+1-3 pages'; after ctrl+p it shows 'enter choose', 'esc close' and no Agents page key | tui/frame_view.go:80-106<br>tui/agents_page_keys.go:186-205 | test/acceptance/workspace_test.go:717-736 | asserts-oracle | produces-oracle | asserts-oracle 0.29 | produces-oracle 0.43 | ✅ conforms | escalate (low confidence) |
| AC-10 | US-03 Only the current project's agents have tiles | alpha current: exactly 3 tiles (alpha's), none for beta's agent | tui/domain.go:118-129<br>tui/agents_page.go:162-176 | test/acceptance/workspace_test.go:740-758 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.40 | ❔ unclear | escalate (disagree) |
| AC-11 | US-03 Switching project from the project switcher | ctrl+p, 'be', enter: top bar 'beta ▾' and only b1's tile | tui/project_switcher.go:32-48<br>tui/frame.go:399-413<br>tui/agents_page.go:186-191 | test/acceptance/workspace_test.go:760-778 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.35 | ✅ conforms | escalate (low confidence) |
| AC-12 | US-03 Choosing a closed project opens it | Choosing closed gamma makes it open and top bar shows 'gamma ▾' | tui/frame.go:399-413 | test/acceptance/workspace_test.go:780-794 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.52 | ✅ conforms | escalate (low confidence) |
| AC-13 | US-03 A project without agents | Agents page says 'No agents' and 'press s to start one' | tui/agents_page_view.go:47-66 | test/acceptance/workspace_test.go:796-812 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.75 | ✅ conforms | recheck (mid confidence) |
| AC-14 | US-03 Adding a project from the project switcher | Choosing '+ Add project' opens the add-project form | tui/frame.go:399-404<br>tui/project_switcher.go:47 | test/acceptance/workspace_test.go:814-829 | asserts-oracle | produces-oracle | asserts-oracle 0.81 | produces-oracle 0.73 | ✅ conforms | recheck (mid confidence) |
| AC-15 | US-04 A single root agent fills the page | Lone root's tile fills the whole page area, labelled 'root' | tui/layout.go:243-248<br>tui/agents_page_view.go:96-102 | test/acceptance/workspace_test.go:833-844 | asserts-oracle | produces-oracle | mis-asserted 0.37 | produces-oracle 0.20 | 🟠 mis-asserted | escalate (disagree) |
| AC-16 | US-04 A root agent and the two agents it started | r takes the left half; a above b in the right half | tui/layout.go:243-287 | test/acceptance/workspace_test.go:846-862 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.85 | ✅ conforms | accept |
| AC-17 | US-04 A newly started agent appears by itself | After r starts c, c's tile appears without a key; a and c share the right half, a above c | tui/frame.go:129-133<br>tui/agents_page.go:186-205 | test/acceptance/workspace_test.go:864-879 | asserts-oracle | produces-oracle | no-test 0.17 | unclear 0.61 | ❔ unclear | escalate (disagree) |
| AC-18 | US-04 Agents that do not fit wait in the strip | At 160 wide, a1..a3 stacked in right half each >=12 rows; strip line shows '+1 more' and a card with a4 and its status | tui/layout.go:158-162<br>tui/layout.go:257-286<br>tui/agents_page_view.go:144-161 | test/acceptance/workspace_test.go:881-901 | asserts-oracle | produces-oracle | asserts-oracle 0.56 | produces-oracle 0.52 | ✅ conforms | escalate (low confidence) |
| AC-19 | US-04 A wide right half uses two columns | At 260x46 the 4 children show in two columns and no strip | tui/layout.go:261-286 | test/acceptance/workspace_test.go:903-920 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) |
| AC-20 | US-04 Two root agents form two groups side by side | Left group r1 over a, right group r2 over b, both labelled root | tui/layout.go:219-256<br>tui/agents_page_view.go:96-102 | test/acceptance/workspace_test.go:922-944 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.65 | ✅ conforms | recheck (mid confidence) |
| AC-21 | US-04 Swapping an agent in from the strip | tab to a4 card + enter: a4 takes a1's tile and is focused; strip shows a1 instead of a4 | tui/agents_page_keys.go:100-110<br>tui/layout.go:174-185 | test/acceptance/workspace_test.go:946-975 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.57 | ✅ conforms | escalate (low confidence) |
| AC-22 | US-05 Zooming the focused tile | z: focused tile fills the page, no other tile, border 'ZOOMED · 2 more agents · z to restore' | tui/agents_page_keys.go:129-137<br>tui/layout.go:125-127<br>tui/agents_page_view.go:107-116 | test/acceptance/workspace_test.go:978-1002 | asserts-oracle | produces-oracle | asserts-oracle 0.77 | produces-oracle 0.44 | ✅ conforms | escalate (low confidence) |
| AC-23 | US-05 Restoring the layout | z again: the 3 tiles show again and a keeps focus | tui/layout.go:96-103<br>tui/agents_page.go:280-291 | test/acceptance/workspace_test.go:1004-1016 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.45 | ✅ conforms | escalate (low confidence) |
| AC-24 | US-06 Starting to type into an agent | enter: title shows 'TYPING · ctrl+g to leave', bottom line 'Every key goes to x. ctrl+g back to Cajex'; 'hello'+enter reach x and its answer shows in the tile | tui/agents_page_keys.go:111-127<br>tui/agents_page_view.go:96-99<br>tui/key_hints.go:23-26 | test/acceptance/workspace_test.go:1032-1046 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.33 | ✅ conforms | escalate (low confidence) |
| AC-25 | US-06 Leaving with ctrl+g | ctrl+g: no TYPING in title, Agents page keys work again, x still running | tui/key_scope.go:61-65<br>tui/frame.go:276-277<br>tui/agents_page.go:374-384 | test/acceptance/workspace_test.go:1048-1059 | asserts-oracle | produces-oracle | shallow 0.23 | produces-oracle 0.79 | 🟠 mis-asserted | escalate (disagree) |
| AC-26 | US-06 Leaving works in every keyboard encoding (6 examples) | For ctrl+g and ctrl+] in plain, kitty and modifyOtherKeys form: back to navigating, x running, x did not receive the leave key | tui/key_scope.go:61-87 | test/acceptance/workspace_test.go:1061-1091 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.71 | ✅ conforms | recheck (mid confidence) |
| AC-27 | US-06 The agent ends while the Developer is typing | x ends: back to navigating and bottom line says 'x ended' | tui/agents_page.go:280-305<br>tui/frame.go:156-157 | test/acceptance/workspace_test.go:1093-1104 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.68 | ✅ conforms | recheck (mid confidence) |
| AC-28 | US-06 Typing into an agent that has ended is refused | enter on ended u: bottom line 'u has ended', no TYPING | tui/agents_page_keys.go:111-114 | test/acceptance/workspace_test.go:1106-1123 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.71 | ✅ conforms | recheck (mid confidence) |
| AC-29 | US-07 A single agent gets the whole page's size | Lone root r's terminal is 158x42 in a 160x46 window | tui/agents_page.go:255-278<br>tui/frame.go:119-121 | test/acceptance/workspace_test.go:1127-1135 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.60 | ✅ conforms | recheck (mid confidence) |
| AC-30 | US-07 Agents side by side get half the width | r and a are each 78x42 | tui/agents_page.go:255-278<br>tui/layout.go:249-256 | test/acceptance/workspace_test.go:1137-1148 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | unclear 0.24 | ❔ unclear | escalate (disagree) |
| AC-31 | US-07 A zoomed agent gets the zoomed size and gets its tile size back | a becomes 158x42 when zoomed and 78x20 after restoring | tui/agents_page_keys.go:129-137<br>tui/agents_page.go:255-278 | test/acceptance/workspace_test.go:1150-1170 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.37 | ❔ unclear | escalate (disagree) |
| AC-32 | US-07 Resizing the window resizes the agents | Window 120x40 -> r's terminal 118x36 | tui/frame.go:119-121<br>tui/agents_page.go:107-111 | test/acceptance/workspace_test.go:1172-1185 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.33 | ❔ unclear | escalate (disagree) |
| AC-33 | US-08 An agent that ends with code 0 keeps its tile | u's tile stays, dimmed, title '○ u EXIT 0', 'all done' still on screen | tui/agents_page.go:162-176<br>tui/screen.go:94-113<br>tui/dto.go:53-68 | test/acceptance/workspace_test.go:1189-1204 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.44 | ✅ conforms | escalate (low confidence) |
| AC-34 | US-08 A failing exit code is shown in rose | 'EXIT 1' in rose | tui/dto.go:71-86 | test/acceptance/workspace_test.go:1206-1220 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.83 | ✅ conforms | recheck (mid confidence) |
| AC-35 | US-08 Closing a finished tile | x on focused ended u: u's tile gone, r fills the page | tui/agents_page_keys.go:139-148 | test/acceptance/workspace_test.go:1222-1240 | asserts-oracle | produces-oracle | asserts-oracle 0.84 | produces-oracle 0.71 | ✅ conforms | recheck (mid confidence) |
| AC-36 | US-08 Stopping a running agent first | x on running a: a ends and its tile stays with EXIT | tui/agents_page_keys.go:139-158 | test/acceptance/workspace_test.go:1242-1257 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | unclear 0.39 | ❔ unclear | escalate (disagree) |
| AC-37 | US-09 An agent working in a worktree | Title '● auth-worker RUN · cajex/auth-worker +42 −0' | tui/agents_page_view.go:68-83<br>tui/domain.go:150-165<br>tui/daemon_proxy.go:196-216 | test/acceptance/workspace_test.go:1272-1288 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.61 | ✅ conforms | recheck (mid confidence) |
| AC-38 | US-09 A root agent working in the project folder | Title '● r RUN · main', label root, no line counts | tui/domain.go:150-165<br>internal/project/usecase.go:126-144<br>internal/infrastructure/git/repository_proxy.go:38-50 | test/acceptance/workspace_test.go:1290-1305 | asserts-oracle | produces-oracle | asserts-oracle 0.67 | produces-oracle 0.72 | ✅ conforms | recheck (mid confidence) |
| AC-39 | US-10 Starting a new root agent | s, Program set, enter: new tile labelled root showing 'ready' | tui/frame.go:415-431<br>tui/frame.go:462-471 | test/acceptance/workspace_test.go:1309-1329 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.43 | ✅ conforms | escalate (low confidence) |
| AC-40 | US-10 Starting an agent in a closed project is refused | s in closed gamma: bottom line 'open the project first', no form | tui/frame.go:462-465<br>tui/domain.go:167-177 | test/acceptance/workspace_test.go:1331-1341 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.88 | ✅ conforms | accept |
| AC-41 | US-10 Reviewing an agent's worktree | d on agent with worktree: Review page shows 'Review is not available yet' | tui/agents_page_keys.go:160-172<br>tui/frame.go:158-159 | test/acceptance/workspace_test.go:1343-1362 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.25 | ✅ conforms | escalate (low confidence) |
| AC-42 | US-10 Reviewing an agent without a worktree | d on root r: bottom line 'r has no worktree to review', Agents page stays | tui/agents_page_keys.go:160-169 | test/acceptance/workspace_test.go:1364-1380 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.92 | ✅ conforms | accept |
| AC-43 | US-11 Opening the window without a Daemon | Shows 'Cannot reach the Cajex daemon', the socket path, and 'start it with:  cajex daemon' | tui/frame_view.go:108-132 | test/acceptance/workspace_test.go:1384-1392 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.83 | ✅ conforms | recheck (mid confidence) |
| AC-44 | US-11 The window recovers when the Daemon starts | When the Daemon starts, the Agents page with top bar shows | tui/frame.go:129-140<br>tui/frame.go:225-240 | test/acceptance/workspace_test.go:1394-1403 | asserts-oracle | produces-oracle | asserts-oracle 0.55 | unclear 0.25 | ❔ unclear | escalate (disagree) |
| AC-45 | US-11 The Daemon stops while the window is in use | Window shows 'Cannot reach the Cajex daemon' | tui/frame.go:134-140 | test/acceptance/workspace_test.go:1405-1415 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | unclear 0.16 | ❔ unclear | escalate (disagree) |
| AC-46 | US-11 Freezing the current project | f: top bar '‖ frozen' after alpha and a's title FROZEN; f again: marker gone and title RUN | tui/frame.go:478-488<br>tui/frame_view.go:58-60 | test/acceptance/workspace_test.go:1417-1436 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.41 | ✅ conforms | escalate (low confidence) |
| AC-47 | US-11 Freezing all projects | F: bottom line '✓ froze all projects' and both projects frozen | tui/frame.go:489-490<br>tui/agents_page_keys.go:64-65 | test/acceptance/workspace_test.go:1438-1452 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.75 | ✅ conforms | recheck (mid confidence) |
| AC-48 | US-11 Viewing the project's messages | v: panel 'Messages · alpha · 1' with 'a → b' and 'use JWT'; esc closes and tiles show again | tui/frame.go:493-503<br>tui/frame_view.go:221-242<br>tui/frame.go:391-394 | test/acceptance/workspace_test.go:1454-1474 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | diverges 0.12 | 🔴 violation | escalate (violation) |
| AC-49 | US-11 A rate-limit warning shows and can be cleared | Top bar '! rate limit hit (2 refused) · c clear'; c clears it | tui/frame_view.go:72-75<br>tui/frame.go:478-488 | test/acceptance/workspace_test.go:1476-1493 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.21 | ✅ conforms | escalate (low confidence) |
| AC-50 | US-11 A queued agent | q's tile or strip card shows 'QUEUE #1' | tui/dto.go:53-62<br>tui/agents_page_view.go:68-83 | test/acceptance/workspace_test.go:1495-1504 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.64 | ✅ conforms | recheck (mid confidence) |
| AC-51 | US-12 ctrl+] leaves attach in every keyboard encoding (3 examples) | Each encoding ends attach saying x keeps running; x still running and did not receive the leave key | internal/attach/domain.go:55-152 | test/acceptance/attach_test.go:297-317 | asserts-oracle | produces-oracle | asserts-oracle 0.75 | produces-oracle 0.23 | ✅ conforms | escalate (low confidence) |
| AC-52 | US-12 The leave key arriving in two parts still leaves | Kitty form split over two reads still ends attach saying x keeps running | internal/attach/domain.go:55-85<br>internal/attach/usecase.go:100-115 | test/acceptance/attach_test.go:319-332 | asserts-oracle | produces-oracle | asserts-oracle 0.63 | produces-oracle 0.45 | ✅ conforms | escalate (low confidence) |
| AC-53 | US-12 The terminal's keyboard mode is reset on leaving | On leaving, the terminal is told to return to its plain keyboard mode | internal/infrastructure/terminal/terminal_proxy.go:32-52 | test/acceptance/attach_test.go:334-344 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.96 | ✅ conforms | accept |
| AC-54 | US-12 Other keys still reach the agent | 'hi' and kitty shift+a reach the agent unchanged | internal/attach/domain.go:55-85 | test/acceptance/attach_test.go:346-358 | asserts-oracle | produces-oracle | asserts-oracle 0.36 | produces-oracle 0.61 | ✅ conforms | escalate (low confidence) |
| BR-1 | Focus decides who gets a key | Exactly one place has focus; a key is handled only there; globals only without text field/agent focus, alt+1-3 everywhere, leave keys while typing | tui/key_scope.go:67-104<br>tui/frame.go:249-286 | tui/key_scope_test.go:18-88 | asserts-oracle | produces-oracle | asserts-oracle 0.84 | produces-oracle 0.68 | ✅ conforms | recheck (mid confidence) |
| BR-2 | Leave keys | ctrl+g and ctrl+] leave typing in every encoding and never reach the agent; every other key goes to the agent encoded the way its terminal expects | tui/key_scope.go:61-65<br>tui/screen.go:82-85 | tui/agents_page_test.go:471-508<br>tui/screen_test.go:132-142 | asserts-oracle | unclear | asserts-oracle 0.56 | not-implemented 0.31 | ❌ gap | escalate (disagree) |
| BR-3 | Layout rules incl. closed tiles | Groups by root in start order; children right/bottom; 2 columns rule; tile min 60x12; extra agents in the strip; an agent whose tile was closed is not shown; its children attach to the closest shown ancestor | tui/layout.go:116-164<br>tui/agents_page.go:143-176 | tui/layout_test.go:26-138<br>tui/agents_page_test.go:942-960 | mis-asserted | diverges | asserts-oracle 0.81 | diverges 0.27 | 🔴 violation | escalate (violation) |
| BR-4 | Swaps survive refreshes until one of the two agents is gone | A swap stays applied across refreshes and is dropped when either agent is gone | tui/layout.go:90-94<br>tui/layout.go:166-185 | tui/layout_test.go:193-246<br>tui/agents_page_test.go:385-393 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.91 | ✅ conforms | accept |
| BR-5 | Focus stays on the same agent across refreshes and re-layouts; if gone, first tile | Focus kept by agent id; when gone the first tile has focus | tui/agents_page.go:280-291 | tui/agents_page_test.go:268-290 | asserts-oracle | produces-oracle | asserts-oracle 0.80 | produces-oracle 0.85 | ✅ conforms | recheck (mid confidence) |
| BR-6 | Terminal size follows the tile; never resized when unchanged | Each tiled agent resized to tile inner size on layout/zoom/window change; no resize when unchanged | tui/agents_page.go:255-278 | tui/agents_page_test.go:655-673 | asserts-oracle | produces-oracle | asserts-oracle 0.68 | produces-oracle 0.81 | ✅ conforms | recheck (mid confidence) |
| BR-7 | Finished tiles never disappear unless closed (BRIEF Assumption 1) | Agents live at open or ending while open keep a tile until the Developer closes it; agents ended before opening get none | tui/agents_page.go:162-176 | tui/agents_page_test.go:800-819 | asserts-oracle | produces-oracle | asserts-oracle 0.81 | produces-oracle 0.51 | ✅ conforms | escalate (low confidence) |
| BR-8 | Counts refresh every 5 s, agents and states every 1 s, screens live | Counts every 5 s, snapshot every 1 s, screens streamed | tui/config.go:27-39<br>tui/agents_page.go:307-310<br>tui/frame.go:225-240 | tui/agents_page_test.go:187-242<br>tui/frame_test.go:658-709 | asserts-oracle | produces-oracle | asserts-oracle 0.24 | produces-oracle 0.31 | ✅ conforms | escalate (low confidence) |
| BR-9 | Edge: Daemon goes away -> away screen, retry every 2 s, recovery, typing ends | Away screen, retries every 2 s, everything back on recovery, typing ends | tui/frame.go:134-140<br>tui/frame.go:225-240 | tui/frame_test.go:583-657 | asserts-oracle | produces-oracle | no-test 0.24 | produces-oracle 0.80 | 🟡 partial | escalate (disagree) |
| BR-10 | Edge: a broken screen stream of a running agent reconnects on next refresh | Window reconnects to the agent's screen on next refresh | tui/agents_page.go:207-233 | tui/agents_page_test.go:961-985 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.95 | ✅ conforms | accept |
| BR-11 | Edge: current project removed -> first project becomes current | First project becomes current | tui/domain.go:39-63 | tui/domain_test.go:21-62 | asserts-oracle | produces-oracle | asserts-oracle 0.53 | produces-oracle 0.80 | ✅ conforms | escalate (low confidence) |
| BR-12 | Edge: refused action -> '✗ <reason>' in rose on the bottom line for 5 s | Refusal reason in rose with ✗ for 5 s | tui/frame.go:143-148<br>tui/frame.go:61-70<br>tui/frame.go:242-247 | tui/agents_page_test.go:780-788 | asserts-oracle | produces-oracle | asserts-oracle 0.27 | produces-oracle 0.67 | ✅ conforms | escalate (low confidence) |
| NFR-1 | Performance: keys answer at once; agents asked at most once a second; counts at most once every 5 s; 6 live agents smooth | Snapshot at most 1/s, counts at most 1/5 s, keys handled immediately | tui/frame.go:191-240<br>tui/agents_page.go:307-353 | tui/frame_test.go:658-709<br>tui/agents_page_test.go:187-242 | shallow | produces-oracle | asserts-oracle 0.23 | produces-oracle 0.28 | ✅ conforms | escalate (disagree) |
| NFR-2 | Security: owner-only socket client; agent text can never repaint outside its tile | Agent output confined to its tile | tui/screen.go:92-113<br>tui/agents_page_view.go:121-127 | tui/agents_page_test.go:125-137<br>tui/screen_test.go:75-84 | asserts-oracle | produces-oracle | asserts-oracle 0.84 | produces-oracle 0.64 | ✅ conforms | recheck (mid confidence) |
| NFR-3 | Compatibility: terminals with/without kitty or modifyOtherKeys; 80x24 minimum | Works in all three keyboard encodings and at 80x24 | tui/key_scope.go:61-65<br>tui/layout.go:243-260 | tui/layout_test.go:110-127<br>tui/key_scope_test.go:18-88 | shallow | produces-oracle | no-test 0.63 | produces-oracle 0.43 | 🟡 partial | escalate (disagree) |
### Notes on rechecked and escalated clauses

- **BR-3 (confirmed divergence, Claude and Jev agree).** PRD §4 "An agent whose tile was closed is not shown" and BRIEF
  Assumption 1 ("Closing a finished tile is remembered by this window") are window-lifetime rules; PRD §1 puts only
  *across window restarts* out of scope. `AgentsPage.resetForProject` (`tui/agents_page.go:143-160`, called from
  `sync` at `:188-191`) empties `closed` and `seenLive` whenever the current project changes. Scenario: alpha has ended
  agent `u` (ended while the window was open) → Developer presses `x` on it → tile gone → ctrl+p beta → ctrl+p alpha →
  `u`'s finished tile is back (its `ExitedAtUnixMilli` is after `openedAt`, so `visibleAgents` keeps it). The unit test
  `tui/agents_page_test.go:942` ("…clears closed tiles and zoom") asserts the divergent behavior, so it is
  `mis-asserted` against the oracle. ARCH §3.11 prescribes this clearing, so the conflict is PRD/BRIEF vs ARCH: main-agent
  must decide; by default the PRD wins and the fix is to keep `closed` across project switches (keyed by agent id).
- **AC-7, AC-48 (Jev `violation` at 0.43 / 0.12, Claude `produces-oracle`).** Rechecked: alt+2 resolves to
  `TargetPage` in every non-away focus (`tui/key_scope.go:70-72`), `switchPage` calls `Hide` → `StopTyping` and nothing
  stops the agent (`tui/frame.go:309-318`); esc closes the messages overlay (`tui/frame.go:391-394`) and the page view is
  drawn again. Both acceptance subtests pass (AC-REPORT). No divergence found — listed under Needs James for the record.
- **BR-2 (Jev `not-implemented` 0.31, Claude `unclear`).** Leave keys conform (AC-26). The second half, "every other
  key goes to the agent encoded the way the agent's terminal expects", is met for legacy modes only: x/vt v0.1.2
  `keySequence` has `TODO: Support Kitty, CSI u, and XTerm modifyOtherKeys`, so an agent that enabled kitty mode gets
  legacy encodings. ARCH §9 accepts this risk (Claude Code accepts legacy keys). Not a behavior bug today.
- **AC-15, AC-25 (Jev `mis-asserted`/`shallow` at 0.37 / 0.23).** Rechecked: AC-15 asserts the exact page rect, one
  tile and "root"; AC-25 asserts TYPING gone, `enter type` back on the bottom line and the agent running. Claude keeps
  `asserts-oracle`; the low-confidence Jev pick stands as the status.
- **AC-8 (Claude `shallow`).** The test checks the page keys and `ctrl+k`, `ctrl+p`, `alt+1-3` but not `?` and `q`
  from the oracle; single-letter checks (`x`, `z`, `s`) match anywhere on screen. Code produces the full list
  (`tui/key_hints.go:20`). Jev's pick (asserts-oracle 0.16) set the status.
- **Unclear rows (AC-2, AC-5, AC-10, AC-17, AC-30, AC-31, AC-32, AC-36, AC-44, AC-45).** Jev `unclear` at ≤ 0.44;
  Claude traced each path to the oracle and each has a passing acceptance subtest. Low-confidence disagreements only.
- **BR-9, NFR-3 (Jev `no-test`).** BR-9 is covered by `TestModel_DaemonAway` (`tui/frame_test.go:583-657`) and AC-44/45;
  NFR-3's 80 × 24 minimum has only layout table cases (`tui/layout_test.go:110-127`), no window-level test.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| `tui/agents_page_keys.go:115-120` | enter on a queued / frozen / starting agent refuses with `<name> is waiting in the spawn queue` / `is frozen` / `is still starting` | undocumented in PRD (BRIEF Assumption 5 covers queued/frozen; "still starting" is new) |
| `tui/agents_page_keys.go:38-45` | `hjkl` move focus like the arrows | undocumented |
| `tui/frame.go:530-551`, `tui/agents_page_keys.go:174-184` | "Merge worktree" palette entry acts on the focused tile's worktree | undocumented (carried over from the previous window) |
| `tui/frame.go:454-461` | "Close project" palette entry | undocumented (carried over) |
| `tui/frame_view.go:185-189` | project switcher marks the current project `current` | matches PRD §5 "current project marked"; wording not pinned |

None matches a PRD Out-of-Scope item (Terminals/Review content, mouse, agent capabilities, remembering layouts across
restarts, scrollback).

## Round 2 (d66eca9..d7d7e5d, head 848dee9 for code)

Changes: PRD §4 amended (BR-2 wording; new rule "Names are shown as plain text" → BR-13), ARCH §3.11 amended (closed
tiles kept for the window's lifetime; names inert). Only the clauses touched by the changed code or the amended PRD were
re-audited; oracles re-derived from the amended PRD text before reading the diff. Corroboration: `go vet ./...` clean,
`go test -race` green on `tui` and `internal/attach`; AC-REPORT at 848dee9: 401 pass, 0 fail.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| BR-3 | Layout rules incl. closed tiles | Layout rules hold, and an agent whose tile was closed is not shown again for the window's lifetime, including after switching to another project and back | tui/agents_page.go:76-82<br>tui/agents_page.go:143-176<br>tui/layout.go:116-164 | test/acceptance/workspace_test.go:1242-1278<br>tui/agents_page_test.go:961-977<br>tui/layout_test.go:26-138 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.53 | ✅ conforms | escalate (low confidence) |
| BR-2 | Leave keys (amended) | ctrl+g and ctrl+] leave typing in every encoding and never reach the agent; every other key reaches the agent in the plain legacy encoding, honouring the agent's cursor-key and bracketed-paste modes | tui/key_scope.go:61-87<br>tui/screen.go:82-90 | tui/agents_page_test.go:471-508<br>tui/screen_test.go:132-153 | asserts-oracle | produces-oracle | asserts-oracle 0.76 | produces-oracle 0.72 | ✅ conforms | recheck (mid confidence) |
| BR-13 | Names are shown as plain text (new) | An agent or project name containing control characters is shown with them removed everywhere, so it never acts on the Developer's terminal | tui/dto.go:164-188<br>tui/agents_page_view.go:68-83, 144-152<br>tui/frame_view.go:50-60, 180-190, 221-236 | tui/agents_page_test.go:978-993<br>test/acceptance/workspace_test.go:1343-1363 | asserts-oracle | produces-oracle | asserts-oracle 0.80 | produces-oracle 0.88 | ✅ conforms | recheck (mid confidence) |

Recheck notes:

- **BR-3:** `closed` and `seenLive` are now created once in `NewAgentsPage` and no longer cleared in `resetForProject`;
  `visibleAgents` still filters `closed` by agent id, so `u` stays hidden after alpha → beta → alpha. The round-1 unit
  test that asserted the clearing was renamed to cover zoom only; the new unit and acceptance tests assert the oracle
  (tile absent after the round trip, one tile left). Jev's code pick is low confidence but agrees.
- **BR-2:** the amended clause matches what x/vt does (legacy keys, DECCKM cursor keys, bracketed paste only when the
  agent asked); `screen_test.go:132-153` asserts both modes. The round-1 `gap` is closed by the PRD amendment, not by
  code.
- **BR-13:** every renderer that draws a name was checked: tile title, strip card, top bar, switcher rows and filter,
  closed-project empty state, messages title and header, and every status line built from a name (`frame.go`,
  `agents_page.go`, `agents_page_keys.go`). The only remaining raw `.Name` / `SenderName` / `RecipientName` reads in
  `tui/` are the proxy mapping and the DTO fields themselves. Branch names are drawn raw but git refuses control
  characters in ref names. The unit test asserts the raw `View().Content` has no `ESC[2J` / OSC; the acceptance test
  ran (the daemon accepts such a root-agent name) and checks the screen is not cleared.
- AC-26/BR-1 (leave keys) and AC-51..54 (attach) are unaffected by the round-2 attach change except to strengthen them:
  a C0 byte now ends an unfinished CSI so a following ctrl+] detaches (`internal/attach/domain.go:106-110`, new table
  and split-read cases).

## Summary

Round 2 (848dee9):

- Conforms: 54/70 clauses ✅ (77%)
- Violations: AC-7, AC-48 (round-1 Jev picks at 0.43 / 0.12; code unchanged; Claude rechecked both as producing the
  oracle, acceptance subtests pass) — no confirmed divergence
- Mis-asserted: AC-15, AC-25 (Jev low confidence; Claude: asserts-oracle)
- Partial: BR-9, NFR-3
- Gaps: none (BR-2 closed by the PRD amendment)
- Unclear: AC-2, AC-5, AC-10, AC-17, AC-30, AC-31, AC-32, AC-36, AC-44, AC-45 (Jev low confidence; Claude: produces-oracle)
- Orphans: 5 (none out of scope)
- Jev: ran on 69 clauses in round 1, on 3 clauses (BR-2, BR-3, BR-13) in round 2 (`jev-latest`)
- Needs James: AC-7, AC-48 (Jev `violation` at low confidence vs Claude `produces-oracle` — confirm or dismiss); the
  other `escalate` rows are low-confidence agreements
- Round 1 confirmed divergence BR-3: fixed in 848dee9

Round 1 (f59cbb9): 51/69 conforms; confirmed violation BR-3; Jev low-confidence violations AC-7, AC-48; gap BR-2.
