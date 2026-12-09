# Contract Traceability Matrix — Daemon Lifecycle Hygiene

Contract: PRD.md (v1.0, updated in `79ee40d` after review round 1)
Design map: ARCH.md
Implementation: `internal/agent`, `internal/worktree`, `internal/orchestrator`, `internal/infrastructure/git`, `cmd/cajex/daemon.go`
Oracle: Acceptance Criteria (29 scenarios) + Core Business Rules (5) + Edge Cases (4) + NFR (2) = 40 clauses
Reviewed head: `cdf7ea46aff754325eb7a6f9b2bcdd898bf98801` (working tree clean) — round 2; round 1 was `ec29605`
Reviewer: Claude Opus 5.5 (review-agent of team "lifecycle"); independent audit by Jev (`jev-latest`)

Ceiling: static conformance audit. Each clause's oracle was written from PRD.md before the code was read; test and code
were each judged against the oracle, never against each other. No new probe was written. The suites were run as
corroboration only (see Evidence).

## Evidence (suites run by the reviewer on `cdf7ea4`)

| Command | Result |
|---|---|
| `go test -count=1 ./...` | PASS (exit 0) |
| `go test -count=1 -race ./internal/...` | PASS (exit 0) |
| `go test -count=1 -tags acceptance ./test/acceptance/...` | PASS (exit 0, 197 s) |
| `$TMPDIR/cajex-snapshots-*` count before / after the three suites | 1058 / 1058 (no new leftovers) |
| AC-REPORT.md | every scenario of this feature `pass`; oracle check against `3117fd0` shows the new-behaviour scenarios fail before the change |

## Clauses

`Test audit` / `Code audit` are the reviewer's shadow verdict, recorded before Jev ran. `Jev test` / `Jev code`, `Status`
and `Route` are copied from `jev_audit.py` as returned. Test paths: `T` = `test/acceptance/lifecycle_test.go`.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-01 | US-01 An ended Agent's output is replayed | "hello" is replayed and the watch ends | `internal/agent/domain.go:453`, `internal/agent/usecase.go:559` | T:132 | asserts-oracle | produces-oracle | shallow 0.33 | produces-oracle 0.67 | 🟠 mis-asserted | escalate (disagree) |
| AC-02 | US-01 The 20th most recently ended Agent still has its output | after 19 later ends, "hello" is replayed, watch ends | `internal/agent/domain.go:453` | T:141 | asserts-oracle | produces-oracle | asserts-oracle 0.75 | produces-oracle 0.49 | ✅ conforms | escalate (low confidence) |
| AC-03 | US-01 The 21st most recently ended Agent has lost its output | after 20 later ends, nothing replayed, watch ends, A still listed exited | `internal/agent/domain.go:453`, `internal/agent/usecase.go:559` | T:150 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.65 | ✅ conforms | recheck |
| AC-04 | US-01 A running Agent keeps its output however many Agents end | "first" replayed; later output keeps arriving | `internal/agent/usecase.go:258` (running map untouched) | T:162 | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.41 | ✅ conforms | escalate (low confidence) |
| AC-05 | US-01 Watching an unknown Agent is refused | refused as not found | `internal/agent/usecase.go:559` | T:180 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.44 | ✅ conforms | escalate (low confidence) |
| AC-06 | US-02 A Worktree whose Agent has ended is removed | folder and branch gone, not listed | `internal/worktree/usecase.go:172` | T:194 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.91 | ✅ conforms | accept |
| AC-07 | US-02 A running Agent blocks even a forced removal | refused as wrong state, "worktree is in use by an agent: coder"; folder, branch, listing remain | `internal/worktree/usecase.go:35`, `:180` | T:207 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.88 | ✅ conforms | accept |
| AC-08 | US-02 A frozen Agent blocks removal | refused, message names coder | `internal/agent/usecase.go:581` (FindActive incl. frozen) | T:218 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.77 | ✅ conforms | recheck |
| AC-09 | US-02 An Agent waiting in line blocks removal | refused, message names next | `internal/agent/usecase.go:581` (FindActive incl. queued) | T:230 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.76 | ✅ conforms | recheck |
| AC-10 | US-02 An Agent in a folder inside the Worktree blocks removal | refused, message names deep | `internal/agent/domain.go:247` | T:242 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.80 | ✅ conforms | recheck |
| AC-11 | US-02 An Agent in the project folder does not block removal | worktree no longer listed; root still running | `internal/agent/domain.go:247` | T:254 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.20 | ✅ conforms | escalate (low confidence) |
| AC-12 | US-03 Merge with removal is refused while an Agent works in the Worktree | refused, message names coder; Base Branch unmoved; worktree listed | `internal/worktree/usecase.go:290` | T:269 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.81 | ✅ conforms | recheck |
| AC-13 | US-03 Merge without removal is allowed while an Agent works in the Worktree | Base Branch contains the change; worktree listed | `internal/worktree/usecase.go:290` (check skipped) | T:282 | asserts-oracle | produces-oracle | asserts-oracle 0.84 | produces-oracle 0.79 | ✅ conforms | recheck |
| AC-14 | US-03 Merge with removal works once the Agent has ended | Base Branch contains the change; worktree no longer listed | `internal/worktree/usecase.go:282` | T:294 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.76 | ✅ conforms | recheck |
| AC-15 | US-04 Sharing the Worktree of an Agent whose Worktree was removed is refused | refused as wrong state, says that agent's worktree no longer exists; no new Agent listed | `internal/orchestrator/usecase.go:94` | T:312 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.92 | ✅ conforms | accept |
| AC-16 | US-05 A vanished Worktree without unmerged work is forgotten with its branch | not listed, branch gone, creating for owner "api" succeeds | `internal/worktree/usecase.go:438` | T:336 | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.68 | ✅ conforms | recheck |
| AC-27 | US-05 A vanished Worktree whose work was merged without removal is forgotten with its branch | no longer listed; branch no longer exists | `internal/worktree/usecase.go:441` | T:350 (lands the change through Cajex's own `MergeWorktree`) | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.81 | ✅ conforms | recheck |
| AC-17 | US-05 A vanished Worktree with unmerged work is kept | still listed; branch exists | `internal/infrastructure/git/worktree_proxy.go:209` | T:349 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) |
| AC-18 | US-05 The Worktrees of an unreachable repository are kept | still listed | `internal/worktree/usecase.go:419` | T:361 | asserts-oracle | produces-oracle | asserts-oracle 0.72 | produces-oracle 0.79 | ✅ conforms | recheck |
| AC-19 | US-05 A Worktree whose folder still exists is kept | still listed | `internal/worktree/usecase.go:421` | T:373 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.84 | ✅ conforms | recheck |
| AC-20 | US-06 Repeated looks at an unchanged Worktree leave no stored data behind | 20 identical answers; repository's stored data not grown | `internal/infrastructure/git/change_snapshot.go:82`, `worktree_change_proxy.go:77` | T:393 | asserts-oracle | produces-oracle | asserts-oracle 0.71 | produces-oracle 0.41 | ✅ conforms | escalate (low confidence) |
| AC-21 | US-06 Opening one file repeatedly leaves no stored data behind | 20 identical answers; stored data not grown | `worktree_change_proxy.go:149` | T:406 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.45 | ✅ conforms | escalate (low confidence) |
| AC-22 | US-06 A further edit to an already changed file shows on the next look | "a.txt" listed with 2 added lines | `change_snapshot.go:100` (new folder tree → memo miss) | T:418 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.13 | ✅ conforms | escalate (low confidence) |
| AC-23 | US-06 A new saved change shows on the next look | "b.txt" listed as added among Committed | `worktree_change_proxy.go:78` (key on HEAD) | T:428 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.68 | ✅ conforms | recheck |
| AC-24 | US-06 A new split-off point shows on the next look | "b.txt" no longer among Committed | `worktree_change_proxy.go:88` (key on split-off) | T:438 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.44 | ✅ conforms | escalate (low confidence) |
| AC-25 | US-06 An untouched Viewed file stays Viewed | "a.txt" Viewed on all 5 looks | `internal/infrastructure/git/fingerprint_memo.go:45` | T:450 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.72 | ✅ conforms | recheck |
| AC-26 | US-06 A Viewed file edited afterwards shows as changed since viewed | "a.txt" shown as changed since viewed | `fingerprint_memo.go:54` (stamp differs → re-read) | T:460 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.32 | ✅ conforms | escalate (low confidence) |
| AC-28 | US-06 A Daemon that was killed leaves no change-look copies behind after it restarts | no copy of the previous run's change looks remains in the Cajex home | `cmd/cajex/daemon.go:214` (wipe after taking the home lock) | T:514 (precondition `require.NotEmpty` at T:509) | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.87 | ✅ conforms | accept |
| AC-29 | US-06 A Daemon that stops normally leaves no change-look copies behind | no copy of its change looks remains in the Cajex home | `cmd/cajex/daemon.go:135`, `internal/infrastructure/git/change_snapshot.go:269` | T:530 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.92 | ✅ conforms | accept |
| BR-1 | Ended-Agent output: 20 most recently ended keep output; oldest dropped; dropped replays empty | as stated | `internal/agent/domain.go:453` | `internal/agent/domain_test.go:456`, `usecase_test.go:763` | asserts-oracle | produces-oracle | asserts-oracle 0.63 | produces-oracle 0.65 | ✅ conforms | recheck |
| BR-2 | Worktree in use: removal (forced or not) and merge-with-removal refused before anything changes; refusal names every such Agent; merge without removal unaffected | as stated | `internal/worktree/usecase.go:35`, `:180`, `:290` | `internal/worktree/usecase_test.go:634`, `:641` | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.93 | ✅ conforms | accept |
| BR-3 | Shared-Worktree spawn: target's Worktree must still be listed, else refused | as stated | `internal/orchestrator/usecase.go:94` | `internal/orchestrator/usecase_test.go:385` | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.96 | ✅ conforms | accept |
| BR-4 | Clean-up per repository: unreachable skipped; vanished Worktree forgotten with its branch only when the branch holds no unmerged work (judged by content: work merged without removal counts as merged; a merge that would conflict counts as unmerged), else kept; one failure does not stop the others | content the Base Branch already holds → forgotten; content it lacks or a conflict → kept | `internal/worktree/usecase.go:441` (BranchTip + MergeTree + `AlreadyContains`) | `internal/worktree/usecase_test.go:510`, `:521`, `:531` | asserts-oracle | produces-oracle | asserts-oracle 0.52 | produces-oracle 0.67 | ✅ conforms | escalate (low confidence) |
| BR-5 | Change looks: answers identical; unchanged look reuses the previous; any change seen next look; never adds to stored data | as stated | `worktree_change_proxy.go:77`, `change_snapshot.go:82` | `internal/infrastructure/git/change_snapshot_test.go:53`, `:86` | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.64 | ✅ conforms | recheck |
| EC-1 | An Agent ends while a removal is checking: judged on the Agents not ended at that moment | as stated | `internal/agent/usecase.go:581` (reads FindActive at check time) | — | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.37 | 🟡 partial | escalate (low confidence) |
| EC-2 | Base Branch of a vanished Worktree is gone: judged against the fallback base; none found → kept | as stated | `internal/worktree/usecase.go:439` → `liveBaseLocked` | `internal/worktree/usecase_test.go:540`, `:555` | asserts-oracle | produces-oracle | asserts-oracle 0.32 | produces-oracle 0.73 | ✅ conforms | escalate (low confidence) |
| EC-3 | A daemon restart drops everything kept for cheap looks | first look after restart reads in full | `internal/infrastructure/git/worktree_proxy.go:28` (in-memory stores) | — | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.72 | 🟡 partial | recheck |
| EC-4 | Copies for cheap looks live in the Cajex home only while the Daemon runs: removed on a normal stop, wiped at start after a kill; a copy that vanished while the Daemon runs is rebuilt on the next look | as stated | `change_snapshot.go:89` (drop failing earlier snapshot, retry once), `:207`, `:269`; `cmd/cajex/daemon.go:214` | `internal/infrastructure/git/change_snapshot_test.go:349`, `:360` | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.45 | ✅ conforms | escalate (low confidence) |
| NFR-1 | A repeat look at an unchanged Worktree does not re-read file contents | as stated | `fingerprint_memo.go:45`, `change_snapshot.go:100` (private index stat cache) | `change_snapshot_test.go:150` | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.61 | ✅ conforms | recheck |
| NFR-2 | Memory for ended Agents' output bounded by 20 × per-Agent limit | as stated | `internal/agent/domain.go:440`, `usecase.go:85` | `domain_test.go:456` | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.60 | ✅ conforms | recheck |

### Recheck notes

- **AC-01 (Jev: shallow).** Re-read T:132-139: `watcher.waitDone(t)` fails the test unless the watch ends, and
  `assert.Contains(watcher.output(), "hello")` pins the replay. Both halves of the `Then` are asserted. Status left as
  returned; listed under Needs James.
- **BR-4 — round 1 (shadow: diverges; Jev: produces-oracle 0.32).** Cajex merges are squash merges: `Merge` writes one commit with
  only the base tip as parent (`internal/worktree/usecase.go:338-345`), so the worktree branch's own commits never
  become ancestors of the Base Branch. `HasUnmergedWork` judges by ancestry (`git rev-list --count base..branch`,
  `internal/infrastructure/git/worktree_proxy.go:214`). After a merge **without** removal (US-03, explicitly allowed),
  the Base Branch contains the change — the PRD's own wording in US-03 — yet clean-up counts it as unmerged forever, so
  a vanished, fully merged Worktree is never forgotten and its owner name is never freed. The unit test for "a saved
  change the base branch took in" lands the change with `git merge --ff-only` (`worktree_proxy_test.go:670`), a path
  Cajex never takes. Status left as returned (Jev); the defect is raised as Important `R1-1` in REVIEW-REPORT.md.
- **BR-4 — round 2.** PRD now pins the content meaning. `forgetVanishedLocked` judges with `BranchTip` + `MergeTree` +
  `AlreadyContains` (`internal/worktree/usecase.go:441`), the same rule `Merge` uses for "nothing to merge"; a conflict
  keeps the Worktree; a branch already gone is forgotten. Shadow and Jev agree: conforms. AC-27 lands its change through
  Cajex's own squash merge.
- **Low-confidence code routes (AC-02/04/05/11/17/20/21/22/24/26, EC-2).** Re-read each path; Jev saw only the
  referenced ranges, not the whole call chain. Every one produces the oracle on reading and its acceptance test passes.
- **EC-1 / EC-3.** Behaviour holds by construction (status read once from the store; stores are fields of a proxy built
  per daemon start). No test pins either; low value to add.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| `tui/review_page.go:55` | drops an unused `mouse` field from the file-answer message | undocumented, behaviour-neutral (ARCH says `tui/` not touched) |
| `internal/infrastructure/sqlite/agent_repository.go:65` | `FindActive` now ordered by creation time | supports "names … oldest first" in ARCH §3.2; benign |
| `test/acceptance/lifecycle_test.go:546` | "An Agent started from a link to a folder inside the Worktree blocks removal" (R1-4 fix in `cmd/cajex/agent.go:123`) | test with no PRD scenario — spec gap, sent to lifecycle-sdd |
| `internal/worktree/repository.go:39` | `Prune` dropped from `IWorktreeProxy`; GC no longer prunes on its own | ARCH §3.5 step 3; `RemoveWorktree` prunes a missing folder; benign |

No orphan matches an Out-of-Scope item (Review page rhythm, output across restarts, Terminals blocking removal, old
branches, deleting Agent-to-Worktree links): none of those were touched.

## Summary

- Conforms: 37/40 clauses ✅ (92.5%)
- Violations: none
- Mis-asserted: AC-01 (Jev only; reviewer recheck finds the test pins the oracle)
- Partial: EC-1, EC-3
- Gaps: none
- Unclear: none
- Orphans: 4 (all benign; one is a test the PRD has no scenario for)
- Jev: ran on 40 clauses (round 1: 36; round 2: AC-27, AC-28, AC-29, BR-4, EC-4)
- Needs James: AC-01 (disagree), AC-02, AC-04, AC-05, AC-11, AC-17, AC-20, AC-21, AC-22, AC-24, AC-26, BR-4, EC-1, EC-2, EC-4 (low confidence) — each rechecked by the reviewer and found conforming
