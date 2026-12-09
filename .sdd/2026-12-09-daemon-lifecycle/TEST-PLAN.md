# Test Plan — Daemon Lifecycle Hygiene

**Mode:** code-first

Expected outcomes were pinned from `PRD.md` §3–§4 before the build. Unit tests sit at the component that owns the rule
(`ARCH.md` §3); every scenario also has an acceptance subtest in `test/acceptance/lifecycle_test.go`.

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C1 | US-01 | An ended Agent's output is replayed | watch replays "hello", then ends | done |
| C2 | US-01 | 20th most recently ended Agent | watch replays "hello", then ends | done |
| C3 | US-01 | 21st most recently ended Agent | empty replay, watch ends, Agent still exited | done |
| C4 | US-01 | Running Agent after 21 Agents ended | replays "first"; later output keeps arriving | done |
| C5 | US-01 | Watching unknown "ghost" | refused NotFound | done |
| C6 | US-01 | Bound value | 20 (Daemon-wide, fixed) | done |
| C7 | US-02 | Remove a Worktree whose only Agent ended | folder, branch and listing gone | done |
| C8 | US-02 | Forced removal with running "coder" | FailedPrecondition "worktree is in use by an agent: coder"; folder, branch, listing kept | done |
| C9 | US-02 | Removal with frozen "coder" | FailedPrecondition "worktree is in use by an agent: coder" | done |
| C10 | US-02 | Removal with queued "next" | FailedPrecondition "worktree is in use by an agent: next" | done |
| C11 | US-02 | Removal with "deep" in a folder inside | FailedPrecondition "worktree is in use by an agent: deep" | done |
| C12 | US-02 | "root" in the project folder | removal succeeds; "root" still running | done |
| C13 | §4 | Several Agents in the Worktree | refusal names every one, oldest first, ", "-joined | done |
| C14 | §4 | Agents cannot be asked | removal / merge refused with that error; nothing changed | done |
| C15 | US-03 | Merge with removal, "coder" running | FailedPrecondition "worktree is in use by an agent: coder"; base not moved; still listed | done |
| C16 | US-03 | Merge without removal, "coder" running | base contains the change; still listed | done |
| C17 | US-03 | Merge with removal, "coder" ended | base contains the change; no longer listed | done |
| C18 | US-04 | Share the Worktree of X after it was removed | FailedPrecondition "that agent's worktree no longer exists…"; no new Agent listed | done |
| C19 | US-04 | Worktree lookup fails for another reason | that error; nothing started | done |
| C20 | US-05 | Vanished Worktree, no unmerged work | forgotten, branch deleted, owner "api" can be created again | done |
| C21 | US-05 | Vanished Worktree with one unmerged saved change | still listed, branch kept, no failure | done |
| C22 | US-05 | Repository folder unreachable | still listed | done |
| C23 | US-05 | Worktree folder exists | still listed | done |
| C24 | §4 | Base Branch of a vanished Worktree is gone | judged against the fallback base; no base found → kept, failure reported | done |
| C25 | §4 | One Worktree fails during clean-up | others still cleaned; failure reported | done |
| C26 | §5 | Unmerged-work judgement (git) | no saved change → false; unmerged change → true; merged → false; base-only work → false; missing branch → false; missing base → error | done |
| C27 | US-06 | List All 20× unchanged | 20 identical answers; repository's stored objects unchanged | done |
| C28 | US-06 | Open "a.txt" 20× unchanged | 20 identical answers; stored objects unchanged | done |
| C29 | US-06 | Further edit to "a.txt" | listed with 2 added lines | done |
| C30 | US-06 | New saved change adding "b.txt" | Committed lists "b.txt" as added | done |
| C31 | US-06 | New split-off point | "b.txt" no longer among Committed | done |
| C32 | US-06 | Untouched Viewed "a.txt", 5 looks | Viewed every time | done |
| C33 | US-06 | Viewed "a.txt" edited | shown as changed since viewed | done |
| C34 | §6 | Untouched file fingerprint | not read again (same fingerprint even when it became unreadable without a stat change) | done |
| C35 | §4 | Answers identical to before | a committed force-added ignored file is not shown deleted (index re-copied when it changes) | done |
| C36 | §6 | Snapshot / memo bounds | ≤ 16 snapshots; rebuilt after 32 folder trees; listing memo ≤ 256; fingerprint memo ≤ 4096 | done |
