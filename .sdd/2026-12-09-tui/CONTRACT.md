# Contract Traceability Matrix — Terminal UI (F8)

Contract: `.sdd/2026-12-09-tui/PRD.md` (v1.0)
Design map: `.sdd/2026-12-09-tui/ARCH.md` §9 (+ `DESIGN.md` for layout/keys)
Evidence: `.sdd/2026-12-09-tui/AC-REPORT.md` (33 pass, 1 skip)
Implementation: `tui/`, `cmd/cajex/tui.go`
Reviewed head: `76af083`
Oracle: Acceptance Criteria (34 scenarios) + Section 4 business rules (6) + Section 6 NFRs (3) = 43 clauses

**Ceiling:** static conformance audit. Oracles were written from the PRD before opening code; each test and code path
was judged against the oracle, never test-vs-code. As corroboration only, the mapped acceptance tests were re-run
(`go test -tags acceptance -run TestTUI ./test/acceptance/...` → ok) and the unit tests under `-race`
(`go test -race ./tui/... ./cmd/...` → ok). No invented scenarios were executed.

`Test audit` / `Code audit` are Claude's shadow verdict (recorded before Jev ran). `Jev test` / `Jev code` are Jev's
pick with confidence. `Status` and `Route` are as returned by `jev_audit.py` and are not overridden; where Claude's
re-check disagrees, the Notes column says so.

## Clauses

Test paths: `AT` = `test/acceptance/tui_test.go`, `DT` = `tui/delivery_test.go`, `WT` = `tui/domain_test.go`.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route | Notes |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|-------|
| AC-1 | US-01 An open project shows its live agent count | Rail shows "alpha" open with live count 2 (exited agent not counted) | tui/view.go:95-117, tui/domain.go:83-91 | AT:361 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.80 | ✅ conforms | recheck | Re-read: count excludes `exited`; AC green |
| AC-2 | US-01 A closed project without agents shows zero | Rail shows "beta" closed with count 0 | tui/view.go:103-114 | AT:373 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.75 | ✅ conforms | recheck | AC green |
| AC-3 | US-01 No projects registered | Rail shows "No projects" and the hint to press "a" | tui/view.go:97-99 | AT:382 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.97 | ✅ conforms | accept | |
| AC-4 | US-02 Adding a repository folder registers it | Rail shows "gamma" marked closed | tui/delivery.go:376-383, tui/daemon_proxy.go:93-100 | AT:395 | asserts-oracle | produces-oracle | asserts-oracle 0.11 | unclear 0.47 | ❔ unclear | escalate (disagree) | Re-read: form → `RegisterProject(Path)`; name defaults on the Daemon side to the folder name. AC re-run green |
| AC-5 | US-02 Opening a closed project | Rail shows "alpha" open | tui/delivery.go:308-313, 408-417 | AT:410 | asserts-oracle | produces-oracle | asserts-oracle 0.79 | produces-oracle 0.71 | ✅ conforms | recheck | AC green |
| AC-6 | US-02 Closing an open project | Rail shows "alpha" closed | tui/delivery.go:310-311, 419 | AT:421 | asserts-oracle | produces-oracle | asserts-oracle 0.52 | produces-oracle 0.71 | ✅ conforms | escalate (low confidence) | |
| AC-7 | US-02 Adding a folder that is not a repository is refused | No new project; status bar shows "folder is not a repository" | tui/delivery.go:132-137, tui/daemon_proxy.go:148-151 | AT:432 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.48 | ✅ conforms | escalate (low confidence) | |
| AC-8 | US-03 Only the selected project's agents are listed | Middle shows a1 running, a2 exited, not b1 | tui/domain.go:95-136, tui/view.go:132-140 | AT:454 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.71 | ✅ conforms | recheck | AC green |
| AC-9 | US-03 A project without agents | Middle shows "No agents" and hint to press "s" | tui/view.go:125-131 | AT:469 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.67 | ✅ conforms | recheck | AC green |
| AC-10 | US-03 Agents that record who started them are shown as a tree | c1 directly below p1, indented further | tui/domain.go:111-135, tui/view.go:136-139 | DT:229 (AT:479 skipped) | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.35 | ✅ conforms | escalate (low confidence) | Real data never carries a parent yet (`DaemonProxy` maps none; PRD §7 dependency on F5) — verified only at model level |
| AC-11 | US-03 Agents without a recorded starter are listed flat, oldest first | "first" above "second", same indentation | tui/domain.go:104-109, tui/daemon_proxy.go:69-74 | AT:484 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | diverges 0.61 | 🔴 violation | escalate (violation) | Re-check: holds when start times differ by ≥1 ms (AC green). **Diverges** for two agents started in the same millisecond: the proxy re-sorts by ms then random agent id, discarding the Daemon's `created_at ASC` order → "second" may appear above "first". See REVIEW-REPORT R1-1 |
| AC-12 | US-03 The selected project's worktrees are listed | Worktree section shows "cajex/feature-x" | tui/daemon_proxy.go:76-90, tui/view.go:142-151 | AT:514 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.61 | ✅ conforms | recheck | AC green |
| AC-13 | US-04 Starting an agent in an open project | New agent "sleep" running, working in alpha's folder | tui/delivery.go:385-391, 420-428 | AT:528 | asserts-oracle | produces-oracle | asserts-oracle 0.81 | produces-oracle 0.57 | ✅ conforms | escalate (low confidence) | |
| AC-14 | US-04 Leaving the program empty starts the Claude Code agent | Start form's program field suggests "claude" | tui/delivery.go:424-428 | AT:549, DT:515 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | unclear 0.39 | ❔ unclear | escalate (disagree) | Re-read: Program field value `defaultProgram`="claude"; empty program on submit also → `claude` (delivery.go:385-388). AC re-run green |
| AC-15 | US-04 Starting an agent in a closed project is refused by the window | No form; status "open the project first" | tui/domain.go:189-198, tui/delivery.go:421-423 | AT:562 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.77 | ✅ conforms | recheck | AC green |
| AC-16 | US-04 Starting an agent in a missing folder is refused | No new agent; status shows "working directory does not exist" | tui/delivery.go:132-137, 459-468 | AT:574 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.31 | ✅ conforms | escalate (low confidence) | |
| AC-17 | US-04 Stopping a running agent | Middle shows a1 exited | tui/delivery.go:429-433 | AT:591 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) | |
| AC-18 | US-05 The preview shows live output | Preview shows "tick 1", then "tick 2" | tui/delivery.go:206-274, tui/preview.go:18-41 | AT:608 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.32 | ✅ conforms | escalate (low confidence) | |
| AC-19 | US-05 Switching agents switches the preview | Preview shows "BBB", not "AAA" | tui/delivery.go:208-231, 330-337 | AT:619 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.67 | ✅ conforms | recheck | New `PreviewDomain` per agent; stale generations dropped (delivery.go:120). AC green |
| AC-20 | US-05 An exited agent's output stays visible | Preview shows "done" | tui/delivery.go:208-231 | AT:635 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | unclear 0.24 | ❔ unclear | escalate (disagree) | Re-read: stream replays scrollback (Daemon), exited agent's preview is not restarted (delivery.go:214). AC re-run green |
| AC-21 | US-05 Nothing selected | Preview shows "Select an agent to preview its output" | tui/view.go:155-161 | AT:646 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | unclear 0.11 | ❔ unclear | escalate (disagree) | Re-read: placeholder when no agent selected. AC re-run green |
| AC-22 | US-06 Attaching hands the terminal to the agent and comes back | Attach runs for a1; afterwards normal layout with a1 selected | tui/delivery.go:434-441, 143-148, tui/cajex_command_proxy.go:22-26 | AT:659, DT:630-654 | asserts-oracle | produces-oracle | asserts-oracle 0.59 | unclear 0.15 | ❔ unclear | escalate (disagree) | Re-read: `tea.ExecProcess(cajex attach <id>)`, selection unchanged, preview restarted. AC re-run green |
| AC-23 | US-06 Merging a worktree reports its outcome | Merge runs for wt; status says merge succeeded with the message | tui/delivery.go:470-488, tui/cajex_command_proxy.go:28-40 | AT:680, DT:687 | asserts-oracle | produces-oracle | asserts-oracle 0.73 | produces-oracle 0.96 | ✅ conforms | recheck | AC green |
| AC-24 | US-06 A failed merge is reported | Status says merge of wt failed with "conflict in a.txt" | tui/delivery.go:479-481 | AT:698, DT:687 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.88 | ✅ conforms | accept | |
| AC-25 | US-06 Attach or merge not available yet | Nothing runs; status "not available yet" | tui/delivery.go:438-447 | AT:713, DT:610, DT:701 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.61 | ✅ conforms | recheck | AT's second `waitStatus` can be satisfied by the attach message still on screen; DT:701 pins the merge half |
| AC-26 | US-07 The palette filters as the Developer types | Lists "Stop agent", not "Open project" | tui/palette.go:52-66 | AT:737 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.69 | ✅ conforms | recheck | AC green |
| AC-27 | US-07 Choosing an action runs it and closes the palette | Palette closed; "beta" shown open | tui/delivery.go:347-352, 408-417 | AT:752 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.53 | ✅ conforms | escalate (low confidence) | |
| AC-28 | US-07 Text matching nothing | Palette shows "No matching actions" | tui/view.go:217-220 | AT:767 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.29 | ✅ conforms | escalate (low confidence) | |
| AC-29 | US-07 An action that cannot run explains why | Nothing runs; status "select an agent first" | tui/delivery.go:429-432, tui/domain.go:200-205 | AT:780, DT:598 | asserts-oracle | produces-oracle | asserts-oracle 0.44 | produces-oracle 0.89 | ✅ conforms | escalate (low confidence) | |
| AC-30 | US-08 Opening the window without a Daemon | "Cannot reach the Cajex daemon", the socket path, hint "cajex daemon" | tui/view.go:187-211, tui/delivery.go:111-118 | AT:799 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.79 | ✅ conforms | recheck | AC green |
| AC-31 | US-08 The window recovers when the Daemon starts | Normal layout with the project rail returns | tui/delivery.go:107-110, 182-197 | AT:810 | asserts-oracle | produces-oracle | shallow 0.36 | produces-oracle 0.47 | 🟠 mis-asserted | escalate (disagree) | Claude: AT asserts "No projects" (rail empty-state text) and away text gone — adequate for an empty Daemon. Jev: does not pin the rail itself |
| AC-32 | US-08 The Daemon stops while the window is in use | "Cannot reach the Cajex daemon" | tui/delivery.go:111-115, tui/daemon_proxy.go:145-146 | AT:822 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.69 | ✅ conforms | recheck | AC green |
| AC-33 | US-09 Five projects and fifteen agents | All 5 projects ≤5 s; last project's 3 agents ≤2 s after moving | tui/delivery.go:159-197, 330-337 | AT:836 | asserts-oracle | produces-oracle | asserts-oracle 0.39 | unclear 0.71 | ❔ unclear | escalate (disagree) | Timing is dynamic; AC re-run green. Note AT applies the 5 s bound per project sequentially and 2 s per agent sequentially — slightly looser than the spec's single bound |
| AC-34 | US-10 Leaving the window | Window closes, back at the command line | tui/delivery.go:324-325, 490-493 | AT:863 | asserts-oracle | produces-oracle | shallow 0.49 | produces-oracle 0.96 | 🟠 mis-asserted | escalate (disagree) | Claude: `WaitFinished` = program exited, which is the oracle under teatest. Jev: shallow |
| BR-1 | §4 The window refreshes about once a second | Snapshot re-requested every ~1 s | tui/config.go:26-28, tui/delivery.go:182-197 | DT:895 | asserts-oracle | produces-oracle | asserts-oracle 0.27 | produces-oracle 0.81 | ✅ conforms | escalate (low confidence) | DT pins "one tick pending", not the 1 s default (DT:945 checks defaults) |
| BR-2 | §4 Changing the selected project resets the agent selection to its first agent | First agent row selected after moving project | tui/domain.go:160-178 | WT:191 | asserts-oracle | produces-oracle | asserts-oracle 0.73 | unclear 0.17 | ❔ unclear | escalate (disagree) | Re-read: `selectedItemID=""` → row 0 |
| BR-3 | §4 When the selected agent disappears the first remaining one is selected | Row 0 selected after the agent vanishes | tui/domain.go:45-56, 235-245 | WT:167 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.23 | ✅ conforms | escalate (low confidence) | |
| BR-4 | §4 Daemon away → dedicated screen, retry every 2 s | Away screen; retries at 2 s | tui/delivery.go:111-118, 192-195, tui/config.go:29-31 | DT:816 | asserts-oracle | produces-oracle | asserts-oracle 0.79 | produces-oracle 0.71 | ✅ conforms | recheck | |
| BR-5 | §4 Any refused action → status bar shows the Daemon's reason | Daemon's reason text in status bar | tui/delivery.go:132-137, tui/daemon_proxy.go:148-151 | DT:415 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.95 | ✅ conforms | accept | |
| BR-6 | §4 An action needing a selection without one → status says what to select | "select a … first" | tui/domain.go:189-221 | DT:598, DT:621, DT:712 | asserts-oracle | produces-oracle | asserts-oracle 0.64 | produces-oracle 0.79 | ✅ conforms | recheck | |
| NFR-1 | §6 Key press answered without waiting for the Daemon; refreshes never block input | No proxy call on the Update path | tui/delivery.go:159-180, 458-468 | DT:882 | asserts-oracle | produces-oracle | no-test 0.07 | produces-oracle 0.68 | 🟡 partial | escalate (disagree) | All RPCs run inside `tea.Cmd` closures; no test proves non-blocking directly |
| NFR-2 | §6 The window talks only to the local Daemon | Only UDS Connect + local cajex binary | tui/daemon_proxy.go:34-40, cmd/cajex/tui.go:39-47 | tui/daemon_proxy_test.go:225 | asserts-oracle | produces-oracle | no-test 0.76 | produces-oracle 0.51 | 🟡 partial | escalate (disagree) | Structural property; not testable meaningfully |
| NFR-3 | §6 Terminal at least 80 × 24 | Layout fits 80 × 24 | tui/view.go:35-60 | DT:190 | asserts-oracle | produces-oracle | shallow 0.57 | unclear 0.32 | ❔ unclear | escalate (disagree) | DT checks 24 lines at the fallback size; widths 20+28+32 = 80 at <100 cols. Colour degradation not tested |

## Orphans (behaviour with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| tui/delivery.go:412-415 | "Open project" on an open project / "Close project" on a closed one → `project is already open/closed` (ARCH §3.7) | undocumented in PRD (benign) |
| tui/delivery.go:318-321 | `enter` attaches and `m` merges regardless of focused pane; DESIGN §3 scopes them to the middle column | undocumented deviation from DESIGN (see REVIEW-REPORT R1-3) |
| tui/view.go:316-333 | Exit code shown right-aligned for exited agents | DESIGN-only (benign) |
| tui/delivery.go:322-323, 450-451 | `r` / palette "Refresh" forces a refresh | DESIGN-only (benign) |

No out-of-scope item (messages, freezing, identicons, mouse, typing into an agent, removing projects, creating/removing
worktrees) is implemented.

## Summary

- Conforms: 30/43 clauses ✅ (70%)
- Violations: AC-11 (Jev; confirmed only for agents started within the same millisecond)
- Mis-asserted: AC-31, AC-34 (Jev "shallow" at low confidence; Claude judged both asserts-oracle)
- Partial: NFR-1, NFR-2
- Gaps: none
- Unclear: AC-4, AC-14, AC-20, AC-21, AC-22, AC-33, BR-2, NFR-3 (all Jev "unclear" against Claude's produces-oracle; every mapped AC re-ran green)
- Orphans: 4
- Jev: ran on 43 clauses
- Needs James:
  - AC-11 (violation) — actionable: keep the Daemon's creation order on equal-millisecond ties
  - AC-4, AC-14, AC-20, AC-21, AC-22, AC-31, AC-33, AC-34, BR-2, NFR-1, NFR-2, NFR-3 (disagree)
  - AC-6, AC-7, AC-10, AC-13, AC-16, AC-17, AC-18, AC-27, AC-28, AC-29, BR-1, BR-3 (low confidence)

---

## Round 2 — re-check of AC-11 after the fix (`f3aa797..68e5cb1`)

Reviewed head: `68e5cb1` (code fix in `a8fc933`; `68e5cb1` only refreshes AC-REPORT.md). Only AC-11 was re-audited;
every other row above stands as recorded in round 1. Corroboration: `go test -race ./tui/... ./cmd/...` ok;
`go test -tags acceptance -run TestTUI ./test/acceptance/...` ok.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route | Notes |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|-------|
| AC-11 | US-03 Agents without a recorded starter are listed flat, oldest first | "first" above "second", same indentation | tui/domain.go:108-109 (stable sort on the millisecond only), tui/daemon_proxy.go:42-70 (no re-sort; Daemon order kept), internal/infrastructure/sqlite/agent_repository.go:50-51 (`created_at ASC`) | AT:484, tui/domain_test.go:85-92 (same-ms tie keeps input order), tui/daemon_proxy_test.go:174 (Daemon order kept) | asserts-oracle | produces-oracle | asserts-oracle 0.91 | diverges 0.44 | 🔴 violation | escalate (violation) | Claude re-check: the round-1 divergence (random-id tie-break) is removed; the Daemon lists `created_at ASC` and the window keeps that order on equal milliseconds; roots all have depth 0. No remaining divergence found by reading or by test. A `--verbose` re-run gave Jev `diverges 0.53` with no stated cause. Status left as Jev returned it; **Needs James** to accept or name the divergence |

### Round 2 summary

- AC-11: Jev still `violation` (low confidence, 0.44–0.53), Claude `conforms`; escalated to James. The concrete defect
  found in round 1 is fixed and pinned by unit tests.
- Totals otherwise unchanged from round 1: 30 conforms · 1 violation (AC-11, disputed) · 2 mis-asserted · 2 partial ·
  0 gaps · 8 unclear.
- Needs James: AC-11 (Jev violation vs Claude conforms), plus the round-1 escalations.
