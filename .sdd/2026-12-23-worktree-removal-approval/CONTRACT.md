# Worktree Removal Approval — Contract Verification

Date 2026-12-23. Oracle: the Acceptance Criteria and section 4 of `PRD.md`. Range
`87a72efc5dbbde6bd9046f24bd4854df60afa797..8f9de2dec18676518fdda24f035cda36230670cf` (updated for the second commit: three new
US-05 scenarios and the fixes of review round 1).

Static conformance audit: expected outcomes come from the PRD, then test and production code are each judged against
them by reading. Corroboration only: `go test` of `internal/worktree`, `tui` (tests matching `Removal`) and the Codex
proxy package passed. Acceptance tests were not run here. Jev: not run (no external services).

**Verdict: PASS** — no violation or gap; 1 clause has a test that does not pin its duration.

## Clauses

UC = `internal/worktree/removal_request_usecase.go`, H = `internal/worktree/delivery.go`, W = `internal/worktree/usecase.go`.

| ID | Clause | Oracle | Code | Test | Test audit | Code audit | Status |
|---|---|---|---|---|---|---|---|
| AC-1 | The Developer approves | stays until approved; then gone, lead told removed | UC:40-61, H:119-135 | test/acceptance/worktree_removal_approval_test.go:206; internal/worktree/removal_request_usecase_test.go:92 | asserts-oracle | produces-oracle | conforms |
| AC-2 | The Developer refuses | stays; lead told the refusal words | UC Answer, domain.go | test/acceptance/worktree_removal_approval_test.go:233 | asserts-oracle | produces-oracle | conforms |
| AC-3 | A worktree of another team | may be asked and is removed | H:119-135, authorization/delivery.go:195 | test/acceptance/worktree_removal_approval_test.go:247 | asserts-oracle | produces-oracle | conforms |
| AC-4 | A worktree of another Project | outside reach; not asked | authorization/delivery.go:195-205 | test/acceptance/worktree_removal_approval_test.go:262; internal/worktree/removal_request_usecase_test.go:298 | asserts-oracle | produces-oracle | conforms |
| AC-5 | An unknown worktree | same words; not asked | removal_loss_usecase.go ProjectIDOf | test/acceptance/worktree_removal_approval_test.go:275; internal/worktree/removal_request_usecase_test.go:298 | asserts-oracle | produces-oracle | conforms |
| AC-6 | The command line asks too | waits for the Developer | H:119-135 | test/acceptance/worktree_removal_approval_test.go:284 | asserts-oracle | produces-oracle | conforms |
| AC-7 | The Developer's own removal | at once, no request | H:136 | test/acceptance/worktree_removal_approval_test.go:306 | asserts-oracle | produces-oracle | conforms |
| AC-8 | Uncommitted work, loss not accepted | refused naming a.go; not asked | removal_loss_usecase.go PrepareRemoval | test/acceptance/worktree_removal_approval_test.go:324 | asserts-oracle | produces-oracle | conforms |
| AC-9 | Uncommitted work, loss accepted | a.go named lost; gone on approval | PrepareRemoval, UC:61 | test/acceptance/worktree_removal_approval_test.go:335 | asserts-oracle | produces-oracle | conforms |
| AC-10 | Commits never merged | request says commits are lost | removal_loss_usecase.go:55 | test/acceptance/worktree_removal_approval_test.go:348 | asserts-oracle | produces-oracle | conforms |
| AC-11 | Changed after the request | nothing removed; "changed since" | usecase.go:339-356 | test/acceptance/worktree_removal_approval_test.go:363; internal/worktree/removal_request_usecase_test.go:93, internal/worktree/removal_request_usecase_test.go:179 | asserts-oracle | produces-oracle | conforms |
| AC-12 | An agent still works there | refused naming it; not asked | PrepareRemoval refuseInUse | test/acceptance/worktree_removal_approval_test.go:386 | asserts-oracle | produces-oracle | conforms |
| AC-13 | The merge does not wait | base has work before answer; then removed, told both | UC Merge | test/acceptance/worktree_removal_approval_test.go:418; internal/worktree/removal_request_usecase_test.go:234 | asserts-oracle | produces-oracle | conforms |
| AC-14 | Merged, removal refused | merged, kept, told both | UC Merge, dto.go NotRemoved | test/acceptance/worktree_removal_approval_test.go:437; internal/worktree/removal_request_usecase_test.go:234 | asserts-oracle | produces-oracle | conforms |
| AC-15 | An agent tries to answer | Developer only; still waits | H ListRemovalRequests / AnswerRemovalRequest | test/acceptance/worktree_removal_approval_test.go:458; internal/worktree/removal_request_usecase_test.go:298 | asserts-oracle | produces-oracle (accepted limit: review P-1) | conforms |
| AC-16 | Nobody answers | after 5 minutes: kept, told, no longer shown | UC:12, await | internal/worktree/removal_request_usecase_test.go:139, internal/worktree/removal_request_usecase_test.go:165 | asserts-oracle | produces-oracle | conforms |
| AC-17 | The asking agent goes away | not shown; nothing removed | UC await | test/acceptance/worktree_removal_approval_test.go:499; internal/worktree/removal_request_usecase_test.go:92 | asserts-oracle | produces-oracle | conforms |
| AC-18 | Asked twice | second refused with those words | UC enqueue | test/acceptance/worktree_removal_approval_test.go:521; internal/worktree/removal_request_usecase_test.go:92 | asserts-oracle | produces-oracle | conforms |
| AC-19 | The question | who, branch, folder, Project, loss | tui/removal_prompt.go:120, frame_view.go:346 | test/acceptance/worktree_removal_approval_test.go:583; tui/removal_prompt_test.go:38, tui/removal_prompt_test.go:73 | asserts-oracle | produces-oracle (long names are cut: review N-9) | conforms |
| AC-20 | Answering | y approves, n refuses | frame_actions.go:344 | test/acceptance/worktree_removal_approval_test.go:583, test/acceptance/worktree_removal_approval_test.go:628; tui/removal_prompt_test.go:92 | asserts-oracle | produces-oracle | conforms |
| AC-21 | Enter is no answer | question stays | frame_actions.go:344 | test/acceptance/worktree_removal_approval_test.go:583; tui/removal_prompt_test.go:106 | asserts-oracle | produces-oracle | conforms |
| AC-22 | While typing / other pop-up | no key taken; top bar says it waits | frame_actions.go:330 | test/acceptance/worktree_removal_approval_test.go:628; tui/removal_prompt_test.go:129, tui/removal_prompt_test.go:143, tui/removal_prompt_test.go:155 | asserts-oracle | produces-oracle | conforms |
| AC-23 | Later | closes, waits, palette reopens | frame_actions.go, palette.go | test/acceptance/worktree_removal_approval_test.go:583; tui/removal_prompt_test.go:116 | asserts-oracle | produces-oracle | conforms |
| AC-24 | A question that just opened | y within a second approves nothing; question stays | tui/removal_prompt.go:16,89; frame_actions.go:344 | tui/removal_prompt_test.go:55 | shallow | produces-oracle | mis-asserted |
| AC-25 | The asked-about request ends | its question closes before the other is asked | tui/removal_prompt.go:44; frame_actions.go:330 | tui/removal_prompt_test.go:55 | asserts-oracle | produces-oracle | conforms |
| AC-26 | A window too small | y approves nothing; window says it is too small | frame_view.go:364; frame_actions.go:344 | tui/removal_prompt_test.go:73 | asserts-oracle | produces-oracle | conforms |
| NFR-1 | Names shown without control characters | no control character from a file, branch or agent name reaches the window | tui/removal_prompt.go:120 | tui/removal_prompt_test.go:38 | asserts-oracle | produces-oracle (window; CLI: review P-2) | conforms |
| NFR-2 | Memory only; stopped Daemon | every waiting agent answered, nothing removed | UC Stop, cmd/cajex/daemon.go StopBegins | test/acceptance/worktree_removal_approval_test.go:537; internal/worktree/removal_request_usecase_test.go:92 | asserts-oracle | produces-oracle | conforms |

Notes on the weak test:

- AC-24: the test presses `y` at the instant the question opens and then advances the clock by `removalReadTime` itself,
  so it still passes if the constant becomes 100 ms (the PRD says one second).

## Orphans

None found. The PRD's Out of Scope items (other actions, answering from command line or remote device, remembering an
answer) are not implemented: the two new procedures are absent from `remoteAllowedProcedures` and the command line has no
command for them.

## Summary

28 clauses: 27 conforms, 1 mis-asserted, 0 violations, 0 partial, 0 gaps, 0 unclear, 0 orphans. Conformance 96%.
