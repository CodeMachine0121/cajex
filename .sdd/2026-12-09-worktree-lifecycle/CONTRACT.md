# Contract Traceability Matrix — worktree-lifecycle

Contract: PRD.md (v1.0)
Design map: ARCH.md (§8 Traceability)
Implementation: `internal/worktree/`, `internal/job/`, `internal/infrastructure/{git,sqlite,uds}/`, `cmd/cajex/{worktree,daemon,main}.go`
Oracle: Acceptance Criteria — 47 clauses (38 AC, 6 BR, 3 NFR)
Evidence: AC-REPORT.md (38/38 pass); mapped acceptance subtests re-run on HEAD `1543950` — all PASS; `go test ./...` PASS.
Reviewed HEAD: `bd00321` (BR-5 re-audited; all other rows from `1543950`, code unchanged for them)

> **Ceiling.** Static conformance audit: the test assertions and code paths were judged against the spec oracle by
> reading; only the tests already mapped to clauses were run, as corroboration. No new probes were written.

## Clauses

`Test audit` / `Code audit` are Claude's shadow verdict (recorded before Jev). `Jev test` / `Jev code` are Jev's pick
with confidence. `Status` and `Route` are as returned by `jev_audit.py`.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-1 | A Worktree is created from the current branch | Answer: id, folder `<repo>/.worktrees/<id>`, branch `cajex/coder-1`, base `main`; folder is a checkout of that branch at `main`'s commit | usecase.go:43-116, domain.go:41-66 | worktree_test.go:134 | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.69 | ✅ conforms | recheck |
| AC-2 | A Worktree is created from a named Base Branch | On `cajex/api` at tip of `develop`; answer base `develop` | usecase.go:62-107 | worktree_test.go:150 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.31 | ✅ conforms | escalate (low confidence) |
| AC-3 | The owner name is turned into a slug for the branch | `"  --Fix__Login!!  "` → branch `cajex/fix-login` | domain.go:41-66 | worktree_test.go:163 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | diverges 0.24 | 🔴 violation | escalate (violation) |
| AC-4 | An owner name with nothing usable is refused | Refused as invalid input, "owner name is not usable"; no folder, no branch | usecase.go:52-54, domain.go:55-57 | worktree_test.go:170 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.99 | ✅ conforms | accept |
| AC-5 | An empty owner name is refused | Refused as invalid input, "owner name is not usable" | usecase.go:52-54 | worktree_test.go:178 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.77 | ✅ conforms | recheck |
| AC-6 | A folder that is not a repository is refused | Refused as invalid input, "not a git repository" | worktree_proxy.go:43-52 | worktree_test.go:184 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.72 | ✅ conforms | recheck |
| AC-7 | An unknown Base Branch is refused | Refused as not found, "base branch not found"; no `cajex/api` | usecase.go:68-76 | worktree_test.go:192 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.85 | ✅ conforms | accept |
| AC-8 | A repository on no branch needs a named Base Branch | Refused as wrong state, "repository has no current branch; name a base branch" | worktree_proxy.go:55-61 | worktree_test.go:199 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.20 | ✅ conforms | escalate (low confidence) |
| AC-9 | A second Worktree for the same branch is refused | Refused as already existing, "worktree branch already exists"; exactly one Worktree | usecase.go:82-88 | worktree_test.go:206 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.81 | ✅ conforms | recheck |
| AC-10 | Two Worktrees in one repository get different identifiers | ids differ, folders differ | usecase.go:47-51 | worktree_test.go:214 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.79 | ✅ conforms | recheck |
| AC-11 | A folder inside the repository stands for the repository | Folder is `<repo>/.worktrees/<id>` | worktree_proxy.go:43-52, usecase.go:56-80 | worktree_test.go:222 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.35 | ❔ unclear | escalate (disagree) |
| AC-12 | The ignore line is added on create | Private ignore list has `.worktrees/`; change list empty | usecase.go:90-98, domain.go:122-133 | worktree_test.go:241 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.73 | ✅ conforms | recheck |
| AC-13 | The ignore line is never duplicated | `.worktrees/` exactly once after two creates | domain.go:122-127 | worktree_test.go:254 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.60 | ✅ conforms | recheck |
| AC-14 | Other ignore lines are kept | `*.log` and `.worktrees/` on separate lines, each once | domain.go:128-132 | worktree_test.go:267 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | diverges 0.48 | 🔴 violation | escalate (violation) |
| AC-15 | A missing private ignore list is created | List exists and contains `.worktrees/` | worktree_proxy.go:73-95 | worktree_test.go:281 | asserts-oracle | produces-oracle | asserts-oracle 0.76 | not-implemented 0.29 | ❌ gap | escalate (disagree) |
| AC-16 | Worktrees are listed oldest first with their details | `a` then `b`, each with id, owner, branch, base, folder | usecase.go:118-136, worktree_repository.go:45-49 | worktree_test.go:296 | asserts-oracle | produces-oracle | asserts-oracle 0.71 | produces-oracle 0.71 | ✅ conforms | recheck |
| AC-17 | A repository with no Worktrees lists nothing | Empty list | usecase.go:118-136 | worktree_test.go:316 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.85 | ✅ conforms | accept |
| AC-18 | Only the named repository's Worktrees are listed | List of R1 holds only `a` | worktree_repository.go:47 | worktree_test.go:321 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.68 | ✅ conforms | recheck |
| AC-19 | A clean Worktree is removed with its branch | Folder gone, branch gone, not listed | usecase.go:138-163 | worktree_test.go:337 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.75 | ✅ conforms | recheck |
| AC-20 | A changed tracked file blocks removal | Refused as wrong state, "worktree has uncommitted changes"; folder, branch, listing kept | usecase.go:147-155, worktree_proxy.go:121-124 | worktree_test.go:348 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.72 | ✅ conforms | recheck |
| AC-21 | A new untracked file blocks removal | Refused as wrong state, "worktree has uncommitted changes" | worktree_proxy.go:121-124 | worktree_test.go:362 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.92 | ✅ conforms | accept |
| AC-22 | A forced removal discards unsaved edits | Folder and branch gone; not listed | usecase.go:147, worktree_proxy.go:131 | worktree_test.go:373 | asserts-oracle | produces-oracle | asserts-oracle 0.83 | produces-oracle 0.83 | ✅ conforms | recheck |
| AC-23 | A Worktree whose folder was deleted by hand is still removed | Success; branch gone; not listed | worktree_proxy.go:127-133 | worktree_test.go:385 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.57 | ✅ conforms | escalate (low confidence) |
| AC-24 | An unknown identifier is refused | Refused as not found, "worktree not found" | worktree_repository.go:32-42 | worktree_test.go:396 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.75 | ✅ conforms | recheck |
| AC-25 | A Worktree whose folder disappeared is forgotten | No longer listed; git's own worktree list lacks the folder | usecase.go:165-203, scheduler.go:25-48 | worktree_test.go:406 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.75 | ✅ conforms | recheck |
| AC-26 | A Worktree whose folder still exists is kept | Still listed | usecase.go:187-189 | worktree_test.go:421 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.25 | ✅ conforms | escalate (low confidence) |
| AC-27 | An interval of zero turns clean-up off | Still listed after 1 s | job/domain.go:32-39, scheduler.go:30-32 | worktree_test.go:431 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | unclear 0.32 | ❔ unclear | escalate (disagree) |
| AC-28 | The master switch turns all background work off | Still listed after 1 s | scheduler.go:26-28 | worktree_test.go:441 | asserts-oracle | produces-oracle | asserts-oracle 0.83 | unclear 0.24 | ❔ unclear | escalate (disagree) |
| AC-29 | Worktrees survive a restart with records on disk | `api` listed with same id after restart | worktree_repository.go:19-49 | worktree_test.go:455 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | unclear 0.33 | ❔ unclear | escalate (disagree) |
| AC-30 | A throwaway Daemon forgets its Worktrees on restart | Empty list after restart | worktree_repository.go:19-24 (+ F0 in-memory DSN) | worktree_test.go:469 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | unclear 0.37 | ❔ unclear | escalate (disagree) |
| AC-31 | The create command reports the new Worktree | Output shows id, folder, `cajex/api`; success | cmd/cajex/worktree.go:84-98 | worktree_test.go:484 | asserts-oracle | produces-oracle | asserts-oracle 0.68 | diverges 0.40 | 🔴 violation | escalate (violation) |
| AC-32 | The create command accepts a Base Branch | Output shows base `develop`; success | cmd/cajex/worktree.go:30-44, 84-98 | worktree_test.go:497 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | unclear 0.43 | ❔ unclear | escalate (disagree) |
| AC-33 | The list command shows the Worktrees | A line with id, `api`, `cajex/api`; success | cmd/cajex/worktree.go:99-112 | worktree_test.go:506 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | diverges 0.55 | 🔴 violation | escalate (violation) |
| AC-34 | The remove command removes the Worktree | Output says removed; folder gone | cmd/cajex/worktree.go:113-119 | worktree_test.go:521 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | diverges 0.24 | 🔴 violation | escalate (violation) |
| AC-35 | The remove command shows a refusal | Error output has "worktree has uncommitted changes"; unsuccessful end | cmd/cajex/worktree.go:129-133 | worktree_test.go:531 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.45 | ✅ conforms | escalate (low confidence) |
| AC-36 | The remove command with force discards edits | Success; folder gone | cmd/cajex/worktree.go:64-66, 113-119 | worktree_test.go:542 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | unclear 0.71 | ❔ unclear | escalate (disagree) |
| AC-37 | No running Daemon is reported | Error output has "cannot reach the cajex daemon"; unsuccessful end | cmd/cajex/worktree.go:124-128 | worktree_test.go:552 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.31 | ✅ conforms | escalate (low confidence) |
| AC-38 | A missing owner name shows the usage | Usage on error output; usage failure end | cmd/cajex/worktree.go:71-75 | worktree_test.go:560 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.81 | ✅ conforms | recheck |
| BR-1 | Create flow; if remembering fails the checkout and branch are taken back | Store failure → worktree removed + branch deleted, request fails | usecase.go:108-114 | usecase_test.go:147 | asserts-oracle | produces-oracle | asserts-oracle 0.77 | produces-oracle 0.43 | ✅ conforms | escalate (low confidence) |
| BR-2 | Remove flow (dirty check unless forced; tolerate missing folder; delete unmerged branch; forget record) | That sequence | usecase.go:138-163, worktree_proxy.go:127-143 | usecase_test.go:255 | asserts-oracle | produces-oracle | asserts-oracle 0.31 | produces-oracle 0.85 | ✅ conforms | escalate (low confidence) |
| BR-3 | Clean-up: forget vanished, prune per repo, vanished repo forgotten, failures isolated, branches kept | That behaviour | usecase.go:165-203 | usecase_test.go:360 | asserts-oracle | produces-oracle | asserts-oracle 0.35 | produces-oracle 0.39 | ✅ conforms | escalate (low confidence) |
| BR-4 | Identifier `wt-` + 8 lower-case hex, unique among remembered Worktrees | Format; no two records share an id | usecase.go:47-51, entity.go:8 | worktree_test.go:23,140; usecase_test.go:174 | asserts-oracle | produces-oracle | asserts-oracle 0.61 | diverges 0.49 | 🔴 violation | escalate (violation) |
| BR-5 | Creates and removes in the same repository never overlap | Serialized per repository | usecase.go:29-40, 60, 147 | usecase_test.go:483 | asserts-oracle | produces-oracle | asserts-oracle 0.65 | produces-oracle 0.83 | ✅ conforms | recheck |
| BR-6 | Record store error → internal error, no detail leaks | Internal, message "internal error" | rpcerror/interceptor.go:69-70 | interceptor_test.go:34 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.85 | ✅ conforms | accept |
| NFR-1 | Create < 1 s on a small repository | Elapsed < 1 s | usecase.go:43-116 | worktree_test.go:144 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | unclear 0.76 | ❔ unclear | escalate (disagree) |
| NFR-2 | Worktree folders always inside `<repository>/.worktrees/` | Checkout = root/.worktrees/<generated id> | domain.go:64 | worktree_test.go:141,227 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.29 | ✅ conforms | escalate (low confidence) |
| NFR-3 | git 2.30+ on macOS; Linux best-effort | Only commands available in git 2.30 | worktree_proxy.go:26-149 | — | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.75 | 🟡 partial | recheck |

### Recheck notes (Status left as returned)

- **Every 🔴 / ❌ / ❔ row** above has a test that both Claude and Jev rate `asserts-oracle` (≥ 0.68), and that test was
  re-run on HEAD and **passes**. A passing `asserts-oracle` test is direct dynamic evidence that the code produces the
  oracle, which contradicts Jev's low-confidence (0.24–0.55) `diverges` / `not-implemented` / `unclear` code picks.
  Claude's reading agrees with the tests:
  - AC-3: `"  --fix__login!!  "` → runs of non-`[a-z0-9]` collapse to one `-`, leading separator suppressed by
    `slug.Len() > 0`, trailing never written → `fix-login` (domain.go:44-54).
  - AC-14: `"*.log"` lacks `\n` → one is inserted before appending (domain.go:129-131).
  - AC-15: missing file → `""` (worktree_proxy.go:79-81), `WriteExcludeList` creates the folder (91-94).
  - AC-31/33/34: CLI prints `worktree/folder/branch/base`, tab-separated list rows, `removed <id>` (worktree.go:96, 109, 117).
  - BR-4: id is `wt-` + `hex(4 random bytes)`; uniqueness is enforced by the primary key — a collision fails the
    insert and the rollback undoes git (usecase.go:108-114). The 1-in-2³² collision surfaces as an internal error rather
    than a retry; accepted.
  - AC-27/28: interval `0` clamps to 0 and the scheduler skips `Interval() <= 0`; master switch off returns before any loop.
  - AC-29/30: file DSN keeps the table (AutoMigrate is idempotent); `file::memory:` is F0 behaviour.
  - NFR-1: AC-1 asserts < 1 s; observed 0.15–0.59 s.
- **BR-5** (re-audited at `bd00321`): `TestWorktreeUseCase_Create_SerializesPerRepository` blocks the first create
  inside `AddWorktree` and asserts the second has not reached the branch lookup; passes under `-race`. It pins
  create/create; remove takes the same `lock(root)` (usecase.go:147), which the test does not exercise directly.
- **NFR-3** has no version pin test; `worktree add -b`, `worktree remove --force`, `worktree prune`,
  `symbolic-ref --short`, `rev-parse --git-path` all predate git 2.30.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| usecase.go:44-46, 120-122 | Relative repository path refused with "repository path must be absolute" | undocumented at PRD level (ARCH §7 documents it; CLI always sends an absolute path) |
| job/domain.go:27-37, daemon.go:708-713 | Invalid background-jobs switch / interval → daemon usage error exit 2 | undocumented at PRD level (ARCH §7 documents it) |

No orphan matches an Out-of-Scope item (GC keeps branches; no Project/Agent linking; no merge/CoW/lock).

## Summary

- Conforms: 31/47 clauses ✅ (66% as returned by Jev routing)
- Violations: AC-3, AC-14, AC-31, AC-33, AC-34, BR-4 — all Jev low-confidence; contradicted by passing asserts-oracle tests
- Mis-asserted: none
- Partial: NFR-3
- Gaps: AC-15 — Jev 0.29; contradicted by passing asserts-oracle test
- Unclear: AC-11, AC-27, AC-28, AC-29, AC-30, AC-32, AC-36, NFR-1 — Jev disagree at low confidence; all tests pass
- Orphans: 2 (both documented in ARCH, harmless)
- Jev: ran on 47 clauses
- Needs James: AC-2, AC-3, AC-8, AC-11, AC-14, AC-15, AC-23, AC-26, AC-27, AC-28, AC-29, AC-30, AC-31, AC-32,
  AC-33, AC-34, AC-35, AC-36, AC-37, BR-1, BR-2, BR-3, BR-4, NFR-1, NFR-2 (escalated by route rules: Jev low
  confidence / disagreement). Claude's shadow verdict for all of them is `asserts-oracle` + `produces-oracle`,
  corroborated by the mapped tests passing on HEAD.
- **Claude verdict:** no real violation, gap or mis-assertion found. Contract is satisfied; the only remaining
  shortfall is the 🟡 partial NFR-3, which does not block.
