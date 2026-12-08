# Contract Traceability Matrix — merge-attach (F7 merge + F9 attach-cli)

Contract: PRD.md (v1.0)
Design map: ARCH.md (§8 Traceability)
Evidence: AC-REPORT.md (code HEAD 924701d + tests cb53293; whole acceptance suite green, run twice)
Implementation: `internal/worktree/`, `internal/attach/`, `internal/infrastructure/{git,terminal,daemonclient}/`, `cmd/cajex/{worktree,attach}.go`
Oracle: Acceptance Criteria — 56 clauses (46 AC · 7 BR · 3 NFR)
Audited at: HEAD db055f728319 · 2026-12-09 · review-agent (Claude Opus 5.5) + Jev (jev-latest)
History: round 1 at cb5329377abb (full audit) · round 2 at db055f728319: re-audited BR-05, NFR-02 and the clauses whose code
path the fix touched (AC-01, AC-03, AC-04, AC-05, AC-10, AC-11, AC-12, AC-16, AC-39); every other row is carried over
from round 1 unchanged

> **Ceiling.** Static conformance audit: test assertions and code paths were judged against an oracle derived from
> the PRD text before any code was opened. No invented scenario was executed. The AC-REPORT green run is
> corroboration only, never the verdict.

## Clauses

`Test audit` / `Code audit` are Claude's shadow verdict (recorded before Jev ran). `Jev test` / `Jev code` /
`Status` / `Route` are copied as `jev_audit.py` returned them. Rows marked *(shadow)* were not sent to Jev (composite
flow rules or untestable NFRs); their Status comes from the shadow verdict.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-01 | Scenario: A clean Worktree is merged as one change with the given message | Merge succeeds naming the merged change; main points at it; single parent = previous main tip; message "add a and b"; contains a.txt and b.txt | internal/worktree/usecase.go:177-259 | test/acceptance/merge_test.go:114-133 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.89 | ✅ conforms | accept |
| AC-02 | Scenario: Without a message the merged change names the owner | Merged change message is "Merge work of Coder 1 (cajex/coder-1)" when no message given | internal/worktree/domain.go:143-149 | test/acceptance/merge_test.go:134-143 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.39 | ✅ conforms | escalate (low confidence) |
| AC-03 | Scenario: Work added to the Base Branch meanwhile is kept | After merge main contains both c.txt (added on main meanwhile) and a.txt | internal/worktree/usecase.go:194-248 | test/acceptance/merge_test.go:144-156 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.67 | ✅ conforms | recheck (mid confidence) |
| AC-04 | Scenario: A Worktree with nothing new is refused | Merge refused with "nothing to merge"; main unchanged | internal/worktree/usecase.go:202-218 | test/acceptance/merge_test.go:157-167 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.81 | ✅ conforms | recheck (mid confidence) |
| AC-05 | Scenario: A Worktree merged once has nothing new the second time | Second merge of already merged worktree refused with "nothing to merge" | internal/worktree/usecase.go:202-218 | test/acceptance/merge_test.go:168-178 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.97 | ✅ conforms | accept |
| AC-06 | Scenario: A Worktree with unsaved edits is refused | Refused with "worktree has uncommitted changes"; main and worktree unchanged | internal/worktree/usecase.go:185-193 | test/acceptance/merge_test.go:179-196 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.91 | ✅ conforms | accept |
| AC-07 | Scenario: A Worktree with a new untracked file is refused | Untracked file in worktree: refused with "worktree has uncommitted changes" | internal/worktree/usecase.go:185-193 | test/acceptance/merge_test.go:197-207 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.71 | ✅ conforms | recheck (mid confidence) |
| AC-08 | Scenario: A deleted Base Branch is refused | Deleted base branch: refused with "base branch not found" | internal/worktree/usecase.go:194-200 | test/acceptance/merge_test.go:208-219 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.75 | ✅ conforms | recheck (mid confidence) |
| AC-09 | Scenario: An unknown Worktree cannot be merged | Unknown worktree: refused with "worktree not found" | internal/worktree/usecase.go:178-181 | test/acceptance/merge_test.go:220-228 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.40 | ✅ conforms | escalate (low confidence) |
| AC-10 | Scenario: A conflict changes nothing and lists the file | Conflict answer lists exactly shared.txt; main unchanged; repo folder clean and shared.txt unchanged; worktree branch and folder unchanged | internal/worktree/usecase.go:202-215 | test/acceptance/merge_test.go:232-252 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.88 | ✅ conforms | accept |
| AC-11 | Scenario: Every conflicting file is listed | Conflict lists one.txt and two.txt | internal/worktree/usecase.go:202-215 | test/acceptance/merge_test.go:253-266 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.83 | ✅ conforms | recheck (mid confidence) |
| AC-12 | Scenario: A conflict never removes the Worktree | Conflict with removal asked: answer is conflict, worktree still listed and folder exists | internal/worktree/usecase.go:202-215 | test/acceptance/merge_test.go:267-280 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.85 | ✅ conforms | accept |
| AC-13 | Scenario: The repository folder shows the merge when the Base Branch is open there | Repo folder where main is open contains a.txt and reports no unsaved edits after merge | internal/worktree/usecase.go:216-245 | test/acceptance/merge_test.go:284-294 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.68 | ✅ conforms | recheck (mid confidence) |
| AC-14 | Scenario: Unsaved edits in an open folder block the merge | Refused with reason saying folder has uncommitted changes naming the repo folder; main unchanged; README edit kept | internal/worktree/usecase.go:216-228 | test/acceptance/merge_test.go:295-315 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.89 | ✅ conforms | accept |
| AC-15 | Scenario: An untracked file in an open folder that the merge does not touch is kept | Merge succeeds; repo folder contains a.txt and still notes.txt | internal/infrastructure/git/worktree_proxy.go:221-239 | test/acceptance/merge_test.go:316-328 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.43 | ✅ conforms | escalate (low confidence) |
| AC-16 | Scenario: An untracked file the merge would overwrite blocks the merge | Untracked a.txt would be overwritten: refused; main unchanged; a.txt still "mine" | internal/infrastructure/git/worktree_proxy.go:27-45, internal/infrastructure/git/worktree_proxy.go:229-241 | test/acceptance/merge_test.go:329-342 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.65 | ✅ conforms | recheck (mid confidence) |
| AC-17 | Scenario: A Base Branch open nowhere is merged without touching other folders | develop open nowhere: merge succeeds, develop points at merged change; repo folder still on main with README edit | internal/worktree/usecase.go:239-243 | test/acceptance/merge_test.go:343-357 | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.75 | ✅ conforms | recheck (mid confidence) |
| AC-18 | Scenario: A Base Branch open in another Worktree is kept in step there | Worktree B on main: B's folder contains a.txt and is clean after merging A | internal/infrastructure/git/worktree_proxy.go:198-219 | test/acceptance/merge_test.go:358-372 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.36 | ✅ conforms | escalate (low confidence) |
| AC-19 | Scenario: A merged Worktree is removed when asked | Merge succeeds and says removed; worktree not listed, folder gone, branch gone | internal/worktree/usecase.go:248-255 | test/acceptance/merge_test.go:376-389 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.51 | ✅ conforms | escalate (low confidence) |
| AC-20 | Scenario: A merged Worktree stays without removal | Merge succeeds without removal; worktree listed, folder and branch exist | internal/worktree/usecase.go:248-255 | test/acceptance/merge_test.go:390-404 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.84 | ✅ conforms | recheck (mid confidence) |
| AC-21 | Scenario: The summary lists each changed file with lines added and removed | Summary lists a.txt 3/0 and README 1/1 | internal/infrastructure/git/worktree_proxy.go:250-276 | test/acceptance/merge_test.go:408-431 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.52 | ✅ conforms | escalate (low confidence) |
| AC-22 | Scenario: A Worktree with no saved work has an empty summary | Worktree with no saved changes: summary lists no files | internal/worktree/usecase.go:258-273 | test/acceptance/merge_test.go:432-441 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.63 | ✅ conforms | recheck (mid confidence) |
| AC-23 | Scenario: Work added to the Base Branch meanwhile is not in the summary | Summary lists a.txt and not c.txt added on main meanwhile | internal/infrastructure/git/worktree_proxy.go:250-276 | test/acceptance/merge_test.go:442-458 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.31 | ✅ conforms | escalate (low confidence) |
| AC-24 | Scenario: An unknown Worktree has no summary | Unknown worktree diff refused with "worktree not found" | internal/worktree/usecase.go:258-263 | test/acceptance/merge_test.go:459-468 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | unclear 0.63 | ❔ unclear | escalate (disagree) |
| AC-25 | Scenario: The merge command reports the merged change | CLI merge exits 0, prints "merged <id> into main as <change>"; main has message "add a" | cmd/cajex/worktree.go:159-177 | test/acceptance/merge_test.go:471-483 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.75 | ✅ conforms | recheck (mid confidence) |
| AC-26 | Scenario: The merge command removes the Worktree when asked | CLI merge --remove exits 0, prints merged line and "removed <id>"; worktree not listed | cmd/cajex/worktree.go:159-177 | test/acceptance/merge_test.go:484-496 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.23 | ✅ conforms | escalate (low confidence) |
| AC-27 | Scenario: The merge command lists conflicts | CLI merge conflict ends unsuccessfully, prints "conflict: nothing was merged" and line "shared.txt" | cmd/cajex/worktree.go:159-170 | test/acceptance/merge_test.go:497-515 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.99 | ✅ conforms | accept |
| AC-28 | Scenario: The merge command shows a refusal | CLI merge refusal ends unsuccessfully with "cajex worktree: nothing to merge" | cmd/cajex/worktree.go:159-200 | test/acceptance/merge_test.go:516-525 | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.13 | ✅ conforms | escalate (low confidence) |
| AC-29 | Scenario: The diff command shows the summary | CLI diff exits 0, line with 3, 0, a.txt; last line "1 file changed, 3 insertions(+), 0 deletions(-)" | cmd/cajex/worktree.go:35-61 | test/acceptance/merge_test.go:526-544 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.84 | ✅ conforms | recheck (mid confidence) |
| AC-30 | Scenario: The merge command without an identifier shows the usage | CLI merge without id: usage error and worktree usage shown | cmd/cajex/worktree.go:80-116 | test/acceptance/merge_test.go:545-553 | asserts-oracle | produces-oracle | asserts-oracle 0.76 | produces-oracle 0.83 | ✅ conforms | recheck (mid confidence) |
| AC-31 | Scenario: Attach shows the agent's recent output | Attaching terminal shows "ready" (recent output) | internal/attach/usecase.go:26-98 | test/acceptance/attach_test.go:75-85 | asserts-oracle | produces-oracle | asserts-oracle 0.63 | produces-oracle 0.60 | ✅ conforms | recheck (mid confidence) |
| AC-32 | Scenario: Keystrokes reach the agent | Typing "hello" enter shows hello echoed back by agent | internal/attach/usecase.go:100-120 | test/acceptance/attach_test.go:86-98 | asserts-oracle | produces-oracle | asserts-oracle 0.80 | unclear 0.33 | ❔ unclear | escalate (disagree) |
| AC-33 | Scenario: The agent takes the size of the attaching window | Agent reports 30 rows 100 columns for 100x30 window | internal/attach/usecase.go:48-56 | test/acceptance/attach_test.go:99-106 | asserts-oracle | produces-oracle | asserts-oracle 0.69 | produces-oracle 0.29 | ✅ conforms | escalate (low confidence) |
| AC-34 | Scenario: A resized window resizes the agent | After window becomes 120x40 agent reports 40 rows 120 columns | internal/attach/usecase.go:122-127 | test/acceptance/attach_test.go:107-117 | asserts-oracle | produces-oracle | asserts-oracle 0.84 | produces-oracle 0.39 | ✅ conforms | escalate (low confidence) |
| AC-35 | Scenario: ctrl+c goes to the agent, not to attach | ctrl+c interrupts agent which exits; attach ends because agent exited | internal/attach/usecase.go:64-82 | test/acceptance/attach_test.go:118-133 | asserts-oracle | produces-oracle | asserts-oracle 0.75 | produces-oracle 0.77 | ✅ conforms | recheck (mid confidence) |
| AC-36 | Scenario: ctrl+] detaches and the agent keeps running | ctrl+] ends attach successfully with "detached from agent <id>; it keeps running"; agent running; terminal settings restored | internal/attach/usecase.go:26-83 | test/acceptance/attach_test.go:135-148 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.64 | ✅ conforms | recheck (mid confidence) |
| AC-37 | Scenario: Attach ends when the agent exits | Agent exits with code 3: attach ends successfully with "agent <id> exited with code 3"; terminal restored | cmd/cajex/attach.go:57-74 | test/acceptance/attach_test.go:149-161 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | diverges 0.57 | 🔴 violation | escalate (violation) |
| AC-38 | Scenario: Attaching to an exited agent shows its output and the exit note | Attach to exited agent shows "bye" and ends successfully with "agent <id> exited with code 0" | internal/attach/usecase.go:26-83 | test/acceptance/attach_test.go:162-174 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.55 | ✅ conforms | escalate (low confidence) |
| AC-39 | Scenario: A lost Daemon ends attach | Daemon goes away: attach ends unsuccessfully with "connection to the cajex daemon was lost"; terminal restored | internal/attach/usecase.go:64-101 | test/acceptance/attach_test.go:175-187 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.96 | ✅ conforms | accept |
| AC-40 | Scenario: Attach told to quit restores the terminal and leaves the agent running | Told to quit: attach ends, agent still running, terminal restored | cmd/cajex/attach.go:40-56 | test/acceptance/attach_test.go:188-199 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | unclear 0.23 | ❔ unclear | escalate (disagree) |
| AC-41 | Scenario: Attaching to an unknown agent is refused | Unknown agent: ends unsuccessfully with "cajex attach: agent not found" | internal/infrastructure/daemonclient/agent_session_proxy.go:27-56 | test/acceptance/attach_test.go:200-209 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.72 | ✅ conforms | recheck (mid confidence) |
| AC-42 | Scenario: Attach without a Daemon is refused | No daemon: ends unsuccessfully with "cajex attach: cannot reach the cajex daemon at <socket>" | cmd/cajex/attach.go:43-56 | test/acceptance/attach_test.go:210-219 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.95 | ✅ conforms | accept |
| AC-43 | Scenario: Attach needs a terminal | Input not a terminal: ends unsuccessfully with "cajex attach: standard input is not a terminal"; agent still running | internal/attach/usecase.go:26-29 | test/acceptance/attach_test.go:220-230 | asserts-oracle | produces-oracle | asserts-oracle 0.79 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) |
| AC-44 | Scenario: Attach without an agent shows the usage | cajex attach with no agent: usage error showing "usage: cajex attach" | cmd/cajex/attach.go:24-32 | test/acceptance/attach_test.go:231-241 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.95 | ✅ conforms | accept |
| AC-45 | Scenario: Two attached terminals see the same output | Two attached terminals both show "ping" typed in one | internal/attach/usecase.go:26-98 | test/acceptance/attach_test.go:244-255 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | not-implemented 0.24 | ❌ gap | escalate (disagree) |
| AC-46 | Scenario: One terminal detaching leaves the other attached | First detaches; second types "still here" and sees it; agent still running | internal/attach/usecase.go:100-120 | test/acceptance/attach_test.go:256-270 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.65 | ✅ conforms | recheck (mid confidence) |
| BR-01 | Merge flow (§4): find → refuse unsaved → base exists → dry run → conflict stops → nothing-to-merge → open-folder check → merged change → move folder / CAS branch → optional removal | Each step yields the outcome named by its AC rows; no write before every refusal check | internal/worktree/usecase.go:177-256 | AC-01..AC-20 rows | asserts-oracle | produces-oracle | not run | not run | ✅ conforms *(shadow)* | — (composite; judged through AC-01..20, see BR-05 for the dry-run window) |
| BR-02 | One at a time per repository: merges, creates, removes and clean-up of the same repository never overlap | Merges, creates, removes and clean-up of the same repository never overlap | internal/worktree/usecase.go:32-43 | - | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.67 | 🟡 partial | recheck (mid confidence) |
| BR-04 | Attach flow (§4): terminal check → look up → raw → size → recent+live output, keystrokes except ctrl+] → resize → end on detach/exit/lost/quit → restore → closing note on a new line | Each ending restores the terminal and prints its note on its own line | internal/attach/usecase.go:26-127, cmd/cajex/attach.go:24-74 | AC-31..AC-46 rows | asserts-oracle | produces-oracle | not run | not run | ✅ conforms *(shadow)* | — (composite; judged through AC-31..46) |
| BR-03 | Diff summary: files changed since the fork point, saved work only, lines added and removed (binary files count as 0 and 0) | Diff summary: saved work since fork point, lines added/removed, binary files count 0 and 0 | internal/infrastructure/git/worktree_proxy.go:250-276 | internal/infrastructure/git/worktree_proxy_test.go:462-473 | asserts-oracle | produces-oracle | asserts-oracle 0.67 | produces-oracle 0.61 | ✅ conforms | recheck (mid confidence) |
| BR-05 | Edge case: Base Branch moved by someone else between dry run and update → refused, nothing changed | Base Branch moved by someone else between dry run and update -> merge refused, nothing changed | internal/worktree/usecase.go:194-248, internal/infrastructure/git/worktree_proxy.go:229-250 | internal/worktree/usecase_test.go:521-540, internal/worktree/usecase_test.go:755-765, internal/infrastructure/git/worktree_proxy_test.go:243-254 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.88 | ✅ conforms | accept |
| BR-06 | Edge case: removal after a successful merge fails → the merge stands and the failure is reported | Removal after a successful merge fails -> the merge stands and the failure is reported | internal/worktree/usecase.go:248-255 | internal/worktree/usecase_test.go:777-790 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.99 | ✅ conforms | accept |
| BR-07 | Edge case: keystrokes reaching an agent that just exited are dropped silently (attach ends with the exit note) | Keystrokes reaching an agent that just exited are dropped silently (attach ends with exit note) | internal/attach/usecase.go:100-120 | internal/attach/usecase_test.go:162-173 | asserts-oracle | produces-oracle | asserts-oracle 0.32 | produces-oracle 0.28 | ✅ conforms | escalate (low confidence) |
| NFR-01 | Performance: merge on a small repository answers in under 1 s; no perceptible keystroke/output lag | Small-repo merge < 1 s | internal/worktree/usecase.go:177-256 (≈9 git calls) | — (AC merges run 0.26–0.32 s each, AC-REPORT) | no-test | produces-oracle | not run | not run | 🟡 partial *(shadow)* | — |
| NFR-02 | Safety: a refused or conflicting merge changes no branch, folder or file; a merge never discards an unsaved edit | A refused or conflicting merge changes no branch, folder or file; a merge never discards an unsaved edit | internal/worktree/usecase.go:194-248 | test/acceptance/merge_test.go:232-252, internal/worktree/usecase_test.go:755-765 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.59 | ✅ conforms | escalate (low confidence) |
| NFR-03 | Compatibility: git 2.38+ (dry-run merge); macOS first, Linux best-effort | Works on git ≥ 2.38 | internal/infrastructure/git/worktree_proxy.go:181-190 (`merge-tree --write-tree`) | — (no version gate / no test on older git) | no-test | produces-oracle | not run | not run | 🟡 partial *(shadow)* | — |

### Recheck / escalation notes

- **BR-05 / NFR-02 — round 2: shadow and Jev agree (`asserts-oracle,produces-oracle`).** Fixed in d62803f.
  `Merge` reads `BranchTip` once (`usecase.go:204`) and runs the dry run against `tip.CommitID()` (`usecase.go:208`).
  The same tip is the parent (`usecase.go:235`) and the compare-and-swap old value (`usecase.go:244`). A commit landing
  on the base after the tip read makes `update-ref` / `merge --ff-only` refuse with `ErrBaseBranchMoved`, and nothing
  changes. The unit mocks now accept `MergeTree` only with `"tip-commit"` (`usecase_test.go:534`), which pins the
  binding. `worktree_proxy_test.go:243` proves that a merge against a pinned change id ignores later base commits.
  *Round 1 (cb5329377abb):* the shadow verdict was `shallow,diverges` and Jev said conforms (escalated as disagree);
  this became review finding R1-1.
- **AC-37 — Jev `diverges` (escalate: violation); shadow `produces-oracle`.** Re-read: `usecase.go:69-81` turns stream
  EOF into `Describe` → `AttachEndingAgentExited` with the daemon's exit code; `attach.go:62-67` prints
  `agent <id> exited with code <n>` and returns 0. The mapped acceptance test passes (AC-REPORT). Jev was given the CLI
  lines only, so the shadow verdict stands for the reader. The Status is left as returned.
- **AC-45 — Jev `not-implemented` (escalate: disagree).** Fan-out to several watchers is F3 daemon code outside this
  diff (ARCH §5: "one Watch per client, no coordination needed"); each `cajex attach` opens its own `Watch`. The
  acceptance test passes.
- **AC-24, AC-32, AC-40 — Jev `unclear` (escalate: disagree).** Re-read: AC-24 `Diff` → `FindByID` returns
  `ErrWorktreeNotFound` (F2 repository); AC-32 input goroutine → `SendInput` (`usecase.go:100-120`); AC-40
  `signal.NotifyContext(SIGINT,SIGTERM,SIGHUP)` → `ctx.Done()` → `AttachEndingInterrupted` with a deferred restore and
  no stop call. All three mapped acceptance tests pass.
- **Recheck routes (mid confidence)**: re-read each code path; no divergence found beyond BR-05.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| internal/worktree/usecase.go:265-271 | `Diff` refuses with "base branch not found" when the base branch was deleted | undocumented (harmless; consider a PRD scenario) |
| cmd/cajex/attach.go:69-71 | Interrupted attach prints `cajex attach: interrupted; agent <id> keeps running` and exits 1 (PRD §5 lists no note or exit code for this ending) | undocumented (ARCH-specified) |
| internal/attach/usecase.go:93-96 | A terminal that cannot show output ends attach as "connection to the cajex daemon was lost" | undocumented (message is misleading for a local write error) |

No orphan implements an Out-of-Scope item (no conflict resolution, no rebase/sync, no other target branch, no merge
of unsaved edits, no TUI/agent-triggered merge, fixed detach key, no auto-reconnect).

## Summary

- Conforms: 48/56 clauses ✅ (85.7%)
- Violations: AC-37 (Jev; shadow disagrees, see notes)
- Mis-asserted: none
- Partial: BR-02, NFR-01, NFR-03
- Gaps: AC-45 (Jev; shadow disagrees: daemon fan-out lives in F3)
- Unclear: AC-24, AC-32, AC-40 (Jev; shadow says conforms)
- Orphans: 3 (all undocumented, none out of scope)
- Jev: ran on 52 clauses (BR-01, BR-04, NFR-01, NFR-03 judged by shadow only)
- Jev round 2: re-ran on 11 clauses (BR-05, NFR-02, AC-01, AC-03, AC-04, AC-05, AC-10, AC-11, AC-12, AC-16, AC-39), all conform and agree with the shadow
- Needs James: AC-02, AC-09, AC-15, AC-18, AC-19, AC-21, AC-23, AC-26, AC-28, AC-33, AC-34, AC-38, AC-43, BR-07,
  NFR-02 (low Jev confidence; shadow and Jev agree on conforms) · AC-24, AC-32, AC-40, AC-45 (disagree; shadow says
  conforms) · AC-37 (Jev says violation; shadow disagrees, see notes)
