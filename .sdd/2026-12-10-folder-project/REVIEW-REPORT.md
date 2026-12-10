# Review Report — Folder Projects

## Round 1 — FAIL

- Reviewed: `origin/main...HEAD` = `ed44e1a` (110 files outside Ignore paths, +4960/-804), working tree clean
- Reviewer: independent session, model Sonnet 5.5 (not the author's model)
- Rules: `.sdd/REVIEW.md` (2026-12-10). Sensitive paths touched: `internal/worktree/**`, `internal/orchestrator/**`, `internal/infrastructure/git/**`, `cmd/cajex/daemon.go` (risk High).
- Process note: the caller asked for `/contract` and `/review` in the same session, so PRD.md, AC-REPORT.md and CONTRACT.md were read before the review pass (the review skill normally forbids this). Findings below were each re-derived from code, not taken from the PRD.

### Verdict

**FAIL.** No Important finding, but nine Nits (N1–N9) and one Pre-existing are open, and the contract has one violation (BR-5, same defect as N1). The owner's gate is zero open findings, so every Nit goes back to the author. N1 deviates from a PRD invariant that ARCH §8 accepted; the lead decides between amending the PRD and stopping the reclaim (see Needs James).

### Ceiling

- Ran: `go build`, `go vet`, `go test ./...` (all ok), `go test -race` on worktree, project, orchestrator, shell (ok), `golangci-lint run` (0 issues), `gosec -exclude-dir=gen ./...` (no findings; 28 findings are all in `gen/`, excluded by REVIEW.md).
- Not run: `sec_scan.py` (it writes `SECURITY-SCAN.json`, and this run may write only two files); no KEV data consulted; `govulncheck` not run (CI runs it). No dependency manifest changed except `go.sum` (ignored).
- Not checked dynamically: the 1 s search target, behaviour on case-insensitive volumes.

### Fail conditions, checked one by one

| Condition | Result |
|---|---|
| Owner-only socket / home | Not touched. New Worktree Home is created 0700; default one is chmod 0700 (`cmd/cajex/daemon.go:430-449`). User-chosen home keeps 0700 on folders it creates. OK |
| Agent request takes project from the caller | OK: spawn and team list use `claims.ProjectID` (`orchestrator/usecase.go:97,123,230`); `Locate` is given that id, never a path-derived project |
| Agent reach / Subtree Actions | Not changed. `ListProjectRepositories` and `ListWorktrees(project)` are not in `subtreeProcedures`, so Developer-only |
| Agent file escape | Worktree path is `<home>/<project>/<place>/<branch>`; branch passes `git check-ref-format` (rejects `..`, leading `.`, control chars) and a leading `-` check (`git/worktree_proxy.go:157-168`), then a prefix guard (`worktree/home_domain.go:24-32`). A project name `..` or `x/../..` is refused by the same guard. No escape found |
| Command built from external input | All git calls are argv, user text after `--` or `--end-of-options` (`worktree add ... -- path ref`, `branch -D -- name`); base branch must match an existing local ref first. OK |
| Layering | `internal/worktree`, `shell`, `orchestrator` import only DTOs, VOs and sentinels of `project`; infrastructure imports features, not the reverse. OK |
| Entity clean, no static factory / `FromXxx`, mocks embed `mock.Mock` only | OK (`entity.go` has `ToDomain` only; new mocks only call `m.Called`) |
| Hand SQL | None; GORM `Where("project_id = ?")` and `Updates` |
| Secrets in logs | None added |
| Terminal control sequences | Repository place, branch, owner, folder all pass `TerminalTextSanitizer` in the new TUI code (`window/domain.go:39`, `place_chooser.go:51`, `review_picker_view.go:31`) |
| Spawn program arguments | Not changed |
| Subprocess / worktree left behind | Rollback on store failure and spawn failure keeps a taken-over branch (`worktree/usecase.go:206-214`) |

### Security pass: what was attacked

- **Worktree escape.** Branch names (`../x`, `a/../../x`, `.`, absolute, `-x`, `HEAD`, `@`), project names (`..`, `.`, `a/b`), repository places: no way found to put a checkout outside `<home>/<project>/<place>/`. Project names with separators only misdirect (N6).
- **Links.** `Register`, `Locate`, `ContainingProject` resolve with `EvalSymlinks` before the bounds check; `FindRepositories` never follows links (`WalkDir`, symlink entries are not dirs). A link place is refused (verified by the acceptance test and by reading the order at `place_usecase.go:61-68`).
- **Project isolation.** `Locate` is always bounded by the token's Project folder and refuses the Worktree Home. A `.git` file that points outside the Project makes its folder a "repository" (`git/repository_proxy.go:119-129`); this does not cross the Project boundary for file access (agents already have it) and cannot be separated from `--separate-git-dir` repositories, so it is recorded inside N4 rather than as a finding.
- **Branch deletion.** Every `DeleteBranch` call site: `worktree/usecase.go:211` (rollback, gated by `OwnsBranch`), `:351` (gated), `garbage_collection_usecase.go:149` (name-prefix reclaim, NOT gated by origin: N1). Legacy `""` origin reads as started, as designed; every record the old code wrote was started.
- **Legacy back-fill.** `AdoptLegacy` is idempotent, only touches `project_id`/`repository_place` (`Select` + `Updates`), logs and retries on failure. Matches by cleaned path equality of project folder and repository path, which held for every pre-change Project. Orphan case: N7.
- **Locking.** `lock(root)` in Create is keyed by git's top folder, the same string Remove and Clean-up use; `PathExists` and branch state are read under the lock; `-race` clean. No race found.

### Findings

| # | Grade | Site | Scenario |
|---|---|---|---|
| N1 | Nit | `internal/worktree/garbage_collection_usecase.go:111-117,139-150` | The developer removes (or Clean-up forgets) a worktree on taken-over branch `cajex/hotfix` that already has no work its default branch lacks. The record is deleted; the next Clean-up round lists `cajex/`-prefixed branches with no record, finds it not checked out and contained in the default branch, and runs `branch -D`. PRD US-07 and Expected Outcome say a taken-over branch is never deleted; ARCH §8 knowingly accepted this for the `cajex/` namespace. Protection (`!forgotten[branch]`, line 117) lasts one round only. Fix: stop reclaiming (the step exists for leftovers of older versions) or keep a tombstone of taken-over names; otherwise record the exception in PRD §4. Pre-existing mechanism, new reach through taken-over branches. |
| N2 | Nit | `internal/worktree/usecase.go:191`, `internal/infrastructure/git/worktree_proxy.go:226-232` | Verified with git: cutting `feature/login` makes `<home>/ws/backend/feature/`; `git worktree remove` leaves the empty `feature/` folder. Later spawn on branch `feature` (its ref is free once the started `feature/login` branch is deleted) is refused with "worktree folder already exists" because `PathExists` is true for an empty folder, and the empty folders pile up in the Worktree Home. Fix: treat an empty folder as free, and remove empty parents up to the home after a removal. |
| N3 | Nit | `internal/worktree/usecase.go:124-127` | The made-up branch is computed before looking at `dto.Branch`, so an owner name with no ASCII letter or digit (for example `小明`) is refused with "owner name not usable" even when `--branch feature/x` is given and no branch needs making up. Compute `MadeUpBranch()` only when `branch == ""`. |
| N4 | Nit | `internal/project/place_usecase.go:72-94` vs `git/repository_proxy.go:96-110` | `Repositories()` skips hidden, dependency and nested repositories and linked worktrees (PRD US-03), but `Locate` accepts any place whose innermost `git` top folder lies in the Project. Spawn with place `backend/vendor/lib` (or `.worktrees/wt-legacy`, or a hand-made linked worktree) cuts a worktree of that inner repository, kept at `<home>/ws/backend/vendor/lib/<branch>`, which can also collide with branch `vendor/lib/x` of `backend`. The Worktree Picker and Clean-up then know it only through the record. Fix: make `Locate` accept only a top folder that `Repositories` lists (or the Project-folder repository). |
| N5 | Nit | `internal/orchestrator/usecase.go:255-259` → `place_usecase.go:73-81` | `cajex_list_agents` calls `Locate` for each agent working outside a worktree; for an agent in a folder with no repository, `Locate` runs `repositoriesOf` (a full directory walk) only to pick between two error texts. N such agents = N walks per call (PRD NFR: 1 s for 10,000 folders). Fix: have `ListAgents` use a cheaper lookup (one `Repositories` call for the whole list, matching folders) and let `Locate` run the walk only on the spawn path. |
| N6 | Nit | `internal/project/domain.go:42-49`, `internal/worktree/home_domain.go:25` | `cajex project add ~/ws --name "../x"` is accepted; every later worktree cut is refused with "not a valid branch name" (wrong text, the branch is fine). Name `a/b` nests under Project `a`'s folder; name `.` drops the project segment. No escape (prefix guard holds). Fix: refuse a name with a path separator, `.` or `..` at Register, or sanitize the segment in `WorktreeHomeDomain`. |
| N7 | Nit | `internal/worktree/usecase.go:255-283` | Legacy worktree records are adopted only by a Project whose folder equals the repository, and only at Daemon start. Legacy Project `backend` is unregistered to register `workspace`, or unregistered and registered again while the Daemon runs: its worktrees keep `ProjectID == ""`, are invisible to `ListByProject` (Picker, Terminal places, spawn-share), until restart or forever. Fix: adopt by containment, and also at Register. |
| N8 | Nit | `internal/project/usecase.go:55-63` | An upgraded database may hold Project `shop` and Project `shop/lib` (nested repositories were two valid Projects before). Nothing flags it, `ContainingProject` returns whichever is listed first, and agents of `shop` can `Locate` into `shop/lib`'s repository. Fix: log or surface overlapping legacy Projects at start. |
| N9 | Nit | `internal/worktree/home_domain.go:18-19` | `WorktreeHomeDomain.Folder()` has no production caller (only `domain_test.go:107`); remove it and its assertion. |

Pre-existing:

| # | Site | Note |
|---|---|---|
| P1 | `git/worktree_proxy.go:197-206` | `AddWorktree` recognises a case-collision failure by matching "already exists" in git's text; a localized git prints another text. Unchanged by this feature. |

Uncovered line named by the author (`cmd/cajex/daemon.go` `EvalSymlinks` error after `MkdirAll`): defensive and correct (the folder can vanish between the two calls); not a finding.

### Stale text check

`docs/tech-stack.md`, `docs/progress.md`, `README.md`, `.sdd/UL-MAP.md`, `.sdd/PROJECT.md`, `proto` comments and CLI usage were updated and agree with the code. `grep` finds no leftover `ExcludeList`, `.worktrees/` creation, `ErrRepositoryMissing` or "repository already registered" outside the old SDD folders (those carry "superseded in part" notes). UL-MAP keeps **Top Folder** as `To Be Deleted`; ARCH §8 said "retire", so delete the row when the owner agrees.

### Spec gaps to add to PRD

- Whether a taken-over branch under `cajex/` may be reclaimed (N1).
- A Project name must be usable as one path segment (N6).
- A place must be a repository `Repositories` lists (N4).

### Dismissals

None.

### Needs James

N1: accept the `cajex/` namespace exception (amend PRD §4) or stop the unowned-branch reclaim for taken-over names.

Next: fix the Nits in the author's session (owner wants zero tech debt), commit, then a round 2 over the new diff only; or `/pr-prep` once N1 is decided.

---

## Round 2 — FAIL

- Reviewed: `ed44e1a..963fafe` (code identical to `af86869`; code commits `dd44036`, `9f12633`), working tree clean
- Reviewer: independent session, model Sonnet 5.5 (not the author's model)
- Rules: `.sdd/REVIEW.md`. Sensitive paths touched again: `internal/worktree/**`, `internal/orchestrator/**`, `internal/infrastructure/git/**`, `cmd/cajex/daemon.go`.
- Process note: as in Round 1, the caller asked for `/contract` and `/review` in one session, so PRD.md, AC-REPORT.md and CONTRACT.md were read first. Findings were re-derived from the code.

### Verdict

**FAIL.** No Important finding. One Nit (N10) is open, and the contract is not all conform: NFR-1 is still partial (no test pins the 1 s target; measured 0.15 to 0.21 s for about 10,100 folders through a real Daemon, so the target holds). All of N1 to N9 and P1 are fixed.

### Ceiling

Ran: `go build ./...`, `go vet ./...`, `go test ./internal/... ./cmd/...` (ok), `golangci-lint run` (0 issues), the acceptance tests `TestFolderProject_OnlyStartedBranchesAreDeleted` and `TestFolderProject_ReviewFollowUps` (ok), and a one-off timing of `cajex project repos` against a scratch Project (removed). Not run: `sec_scan.py` (it writes `SECURITY-SCAN.json`), `gosec`, `govulncheck` (CI runs it); no dependency manifest changed, so no dependency candidates exist. No outside-diff candidates were looked at.

### Round 1 findings, one by one

| # | Result | Evidence |
|---|---|---|
| N1 | Fixed | Clean-up has no `DeleteBranch` and no prefix listing (`worktree/garbage_collection_usecase.go`, whole file); `BranchesWithPrefix` is gone from the proxy, interface and mock; the two remaining delete sites are gated by `OwnsBranch()` (`worktree/usecase.go:213`, `:359`). Acceptance `folder_project_test.go:822-838` asserts the branch survives about seven rounds after its record is gone. No stale text: `grep` finds no `reclaim` / `ReclaimedBranchCount` / "namespace" claim left outside history notes (`docs/progress.md:54,141` describe #27 as it was; `:115-116` records the removal). |
| N2 | Fixed | `FolderIsTaken` treats an empty folder as free (`git/worktree_proxy.go:204-215`, used at `worktree/usecase.go:193`); `removeLocked` sweeps the empty folders above the checkout (`usecase.go:357`) with `FoldersAbove` (`home_domain.go`, only folders strictly between the checkout and the home) and `RemoveEmptyFolders` (`worktree_proxy.go:217-224`, `os.Remove`, stops at the first failure). Acceptance "A worktree can be cut where a removed worktree left an empty folder" asserts both halves. |
| N3 | Fixed | `worktree/usecase.go:124-131` computes the made-up branch only when none is named; acceptance with owner `小明` and branch `fix-1`. |
| N4 | Fixed | `place_usecase.go:73-93`: a place must be in a repository `Repositories` lists; acceptance refuses `backend/vendor/lib` and checks no worktree was cut. |
| N5 | Fixed | `orchestrator/usecase.go:249-274` collects the outside agents and makes one `RepositoryPlaces` call (`place_usecase.go:98-120`, one search); a failing search is logged and shows no repository. |
| N6 | Fixed | `project/domain.go:44-56` refuses `/`, `\`, `.`, `..` with `ErrProjectNameNotAFolderName`; acceptance "../x". Applies to the default name too (a folder named `/` is refused). |
| N7 | Fixed | `worktree/usecase.go:258-290`: records whose Project is not registered are adopted through `ContainingProject` + `Locate`, at start (`cmd/cajex/daemon.go:246-247`) and on every Register (`project/usecase.go:44-92` tells `IProjectRegisterListener` after the lock is released; wired at `daemon.go:217`). Records are read before the Projects, so a record made for a Project registered meanwhile is never taken as unowned. Acceptance "A Project registered again adopts the worktrees it holds". |
| N8 | Fixed | Innermost wins (`place_usecase.go:124-148`, tested in both listing orders); `ReportNestedProjects` logs each outer/inner pair at start (`:150-165`, `daemon.go:246`). |
| N9 | Fixed | `Folder()` is gone (`grep "Folder()" internal/worktree` finds nothing). |
| P1 | Closed (claim verified) | Every git call, `AddWorktree` included, goes through `captureWithEnvironment`, which sets `LC_ALL=C` after the inherited environment (`git/worktree_proxy.go:51`, comment on `:50`); `AddWorktree` calls `p.capture` (`:192`). `LC_ALL=C` makes gettext ignore `LANGUAGE`, so the English match holds. |

### Pass A and Pass B over the round-2 diff

Checked and found sound:

- **Empty-folder sweep.** `FoldersAbove` returns nothing for a path not under `home + separator` (legacy `.worktrees/`, a record from an older home, `/trees-old`), and stops at the home; `os.Remove` refuses a non-empty folder, so nothing with content is ever deleted and nothing above the home is touched. Each sweep runs under the repository lock, the same one `Create` takes (keyed by git's top folder), so same-repository Create/Remove are serialised. A symlink inside the owner-only Worktree Home would be unlinked, not followed: it needs the owner to plant it, so no finding.
- **Sibling-repository race (dismissed, not a finding).** Two repositories under one non-repository folder (`services/api`, `services/web`) share `<home>/<project>/services`. A Remove in `api` could unlink that folder in the microseconds between git creating `services` and `services/web` during a Create in `web` (different locks). The result would be a failed spawn that works on retry, with nothing lost; I could not build a realistic failing scenario, so it is not reported.
- **AdoptLegacy at Register.** It only updates `project_id` and `repository_place` of records whose Project is not registered; a record of a registered Project is never moved (`usecase.go:267-269`), so one Project cannot take another's record. The new owner is the innermost Project holding the repository, and `Locate` is bounded by that Project. Listeners run after the lock is released, so the call back into the use case cannot deadlock. Cost: each orphan record whose repository some Project holds costs one search per Register; records no Project holds stop at `ContainingProject`.
- **Locate restriction.** Only a top folder the Project lists is accepted; refusal order unchanged (no repository, then not in a repository). A linked legacy worktree or a vendor repository is refused, as N4 asked.
- **Removal of the reclaim.** No stale reference in code, UL-MAP (`Worktree Clean-up`, `Taken-over Branch`, `Branch` rows), ARCH §4/§8, `docs/tech-stack.md:94`, `docs/progress.md:115-116`, DTO (`GarbageCollectionDto` has only `ForgottenCount`; its one consumer, the job, uses nothing else), proto, CLI usage. The job's mock and `IWorktreeGarbageCollector` still compile.
- **Rules.** Listener `IProjectRegisterListener` / `ProjectRegistered` follows naming.md ("被通知一件已發生的事" gets `Listener`) and matches the open and unregister listeners; its mock embeds `mock.Mock` and only calls `m.Called`; the new proxy mocks do the same. No static function or `FromXxx`; `ReportNestedProjects` and `RepositoryPlaces` are methods of the use case; no SQL (`UpdateProject` unchanged). `registerRecord` is a private method with one caller, kept to scope the lock (the architecture file's lock exception).
- **Security.** Owner-only home untouched; no new input path to git (all argv); Agent reach unchanged (`RepositoryPlaces` takes the token's Project id); no secret or new dependency.

### Findings

| # | Grade | Site | Scenario |
|---|---|---|---|
| N10 | Nit | `.sdd/UL-MAP.md:24`; `.sdd/2026-12-10-folder-project/PRD.md` (no line) | UL-MAP's **Display Name** row says a name "may not hold `/` or `\\`". In a Markdown table cell a code span shows both backslashes, so the reader sees a two-character `\\` while the code (`project/domain.go:53`, `strings.ContainsAny(name, "/\\")`) refuses a single `\`. Round 1 also asked for the name rule (and the place rule) to be added to the PRD; the place rule is covered by the existing scenario "this place is not in a repository; name one", but the PRD still has no scenario or business rule for the name, so a behaviour that refuses input is documented only in UL-MAP and ARCH. Fix: write the row as "`/`, a backslash, `.` or `..`", and add a PRD scenario ("A Project name must be usable as a folder name") or a line in §4. |

Pre-existing: none open (P1 closed above).

### Spec gaps to add to PRD

- A Project name must be usable as one folder name (N10).

### Dismissals

None by a human. The sibling-repository race above was dropped by the reviewer as unbacked, not dismissed.

### Needs James

Nothing. The BR-5 decision (no reclaim) is implemented and pinned.

Next: fix N10 (two doc lines) and decide whether a regression test for the 1 s target is wanted (NFR-1 stays partial without one; if the owner accepts the measured result as evidence, record that in the PRD's NFR), then a short round 3 over the doc diff only.

## Round 3 — PASS

- Reviewed: `git diff f760f85..HEAD` at HEAD `215effc` (a different model from the author). `git diff 963fafe..HEAD --stat` confirms no production code changed since Round 2: the diff is docs (PRD, UL-MAP, AC-REPORT), `test/acceptance/folder_project_test.go` and one benchmark added to `internal/infrastructure/git/repository_proxy_test.go`.
- Process note: PRD.md, AC-REPORT.md and CONTRACT.md were read first; findings were re-derived from the code.
- Run: build, vet (also with the acceptance tag), `golangci-lint run` (0 issues), the `RegisterAnyFolder` acceptance test (new Outline, 4 example subtests pass), the benchmark (0.204 s/op). Working tree clean; no `*.orig` / `*.rej` files.

### Round 2 items

| ID | Status |
|----|--------|
| N10 (UL-MAP backslash, name rule missing from PRD) | Closed. UL-MAP row now reads `\`; PRD §4 has the Display Name rule and a Scenario Outline; both match `project/domain.go:44-56`. |
| NFR-1 (partial, no test) | Closed by the lead's decision: no wall-clock assertion in a gating suite; the benchmark is not run by `go test ./...` and its result is recorded in AC-REPORT (~0.17 s) and the PRD (0.15-0.21 s). Re-measured 0.204 s. |

### Checks on the new tests

- Acceptance: one `t.Run` per example inside the scenario; each asserts the Connect code, the refusal text (`requireRefusal`) and that no Project exists (`listProjects` empty, fresh rig per example); the backslash is a raw string; daemon and temp folders are cleaned by the rig and `t.TempDir`. The old guard "A Project name must be usable as a folder name" was removed from ReviewFollowUps and is now covered by the Outline (AC-REPORT drops it too).
- Benchmark: `b.TempDir()`, `b.Loop()`, `require` on setup, mock is the existing `MockProjectRepository` (embeds `mock.Mock`, only `m.Called`), the real proxy over real folders; nothing leaks, nothing global. Go 1.27 supports `range 100` and `b.Loop`.
- AC-REPORT: 784 subtests on `55afc4f`, the only commit after it is docs; scenario rows and subtest names match the test file; the four example rows match the subtests.

### Findings

None. Important: 0. Nit: 0. Pre-existing open: 0.

**Verdict: PASS** (no Important, no Nit, no Pre-existing open; every contract clause conforms, 73/73).

## Round 4 — FAIL (docs only)

- Reviewed: `git diff 4bacbfe..HEAD` at HEAD `5a422ed` (a different model from the author): test commit `5a422ed`, docs commits `b38165a`, `165c4a6`. No production code changed. No contract clause is affected, so CONTRACT.md has no Round 4 note.
- Run: `go test -race -count=50 -run TestAgentUseCase_Watch ./internal/agent/` ok (51.8 s).

### (a) Flake fix `5a422ed` — sound, no finding

- The waiter (`internal/agent/usecase.go:263-270`) does `delete(u.running, id)` and `u.endedOutputs.Keep(...)` inside one `u.mutex` section. `HasProgramEnded` (`query_usecase.go:28`) reads `u.running` through `liveAgent`, which takes the same mutex. So `!HasProgramEnded` true after the exit record implies the delete already happened, hence `Keep` too: no window left. The ended state is set earlier (`markProgramEnded`), so the helper cannot pass before the exit.
- Bounded: `require.Eventually` with 5 s / 1 ms, fails with a message. Only `mock.Mock` mocks used, no hand fake. Both sibling scenarios (20th kept / 21st lost; running agent keeps output) still assert their outcomes.

### (b) Docs

- **N11 (Nit)** `.sdd/PROJECT.md:100` — Branching Strategy still says "squashed **locally** into one commit with a body". Scenario: an agent reading PROJECT.md (the "read first" list) squashes against the owner's rule. Fix: same wording as `CLAUDE.md:101-102`.
- **N12 (Nit)** `.sdd/2026-12-10-folder-project/PR.md` Testing — says "Commits after [215effc] touch `.sdd/` and `CLAUDE.md` / `.sdd/PLAYBOOK.md` only", but `5a422ed` changes `internal/agent/usecase_test.go`; the numbers were "Run now on `b38165a`", and "3 rounds" is now 4. Scenario: a human reviewer trusts the claim and skips that file. Fix: re-run on HEAD, state the test-only commit and Round 4.
- ~~N13~~ Withdrawn by review-agent on verification: line length is formatting, which `.sdd/REVIEW.md` "Do not report" excludes, and the file already holds other lines over 120 columns.
- **N14 (Nit)** `docs/progress.md:120-122` says every merge since #20 "is squashed locally ... from this change on the squashed commit also carries a body"; now false for this change. Fix: note the owner's no-squash rule since 2026-12-10.
- PR.md: Risk High with Sensitive paths and Round 3 PASS match the reports; no employer or company name found.

**Verdict: FAIL** (Important 0, Nit 3 open: N11, N12, N14; all in documents, no re-review of code needed).

## Round 5 — PASS

- Reviewed: `git diff 11eacae..60df9b5` (docs only: `.sdd/PROJECT.md`, `docs/progress.md`, `docs/mvp-plan.md`, `PR.md`), re-checked by review-agent directly because no code changed.
- N11 fixed: `.sdd/PROJECT.md:100-101` describes the fast-forward with every commit kept.
- N14 fixed: `docs/progress.md:120-123` separates #20–#29 (squashed) from #30 on (nothing squashed); the same stale line in `docs/mvp-plan.md:74-75` is fixed too.
- N12 fixed: `PR.md` Testing is a run on `98caf9b` (the last non-docs commit), names 4 rounds, the test-only flake fix and the docs after `215effc`; its "Where to look first" line numbers match the code.
- The remaining "squash" mentions in the repository describe Cajex's own worktree `Merge` (a product feature) or historical feature folders, not the shipping rule.
- Gate on `5a422ed` (no code since): build, vet, lint 0, `go test ./...`, `go test -race -count=200 -run TestAgentUseCase_Watch_KeepsOnlyTheMostRecentlyEndedOutputs ./internal/agent/` ok, `GOMAXPROCS=2 go test -race -count=100 -run TestAgentUseCase_Watch ./internal/agent/` ok, acceptance ok.

**Verdict: PASS** (no Important, no Nit, no Pre-existing open; contract 73/73 conform).

## Round 6 — FAIL (one doc Nit)

- Reviewed: `git diff d77b55f..6617788` (test commit `6617788`, docs commit `75eef61`) by a Sonnet sub-session, verified by review-agent.
- Test fix sound, no finding: `closeGracePeriod` is a field of the fixture's own `ShellUseCase` (`internal/shell/usecase.go:59`), so nothing global is changed and nothing needs restoring (no `t.Parallel` in the package). `Close` hangs up, then waits on `live.done` against the grace (`usecase.go:420-425`); the scripted shell ends on the hang-up at once, so the 30 s is never waited on, and the subtest still asserts HangUp sent and Kill never sent. The "ignores the hang-up" subtest keeps the 50 ms grace and asserts the kill, which a slow runner only delays. `GOMAXPROCS=2 go test -race -count=50 -run TestShellUseCase_Close ./internal/shell/`: ok, about 0.12 s per run.
- **N15 (Nit)** `.sdd/2026-12-10-folder-project/PR.md:47` — "Run now on `98caf9b` (the last code change; only this file follows it)" is false since `6617788` changed `internal/shell/usecase_test.go`. Scenario: a human reviewer trusts the line and skips the shell test change. Fix: state the test-only commits after `98caf9b` (`5a422ed`, `6617788`) and the run they were checked on.

**Verdict: FAIL** (Important 0, Nit 1 open: N15, in the lead's PR.md; no code re-review needed).

## Round 7 — PASS

- Reviewed: `git diff 5be7da2..7e7eb31` (`PR.md` only), checked by review-agent directly.
- N15 fixed: `PR.md` Testing now names the run head, both test-only flake fixes (`5a422ed`, `6617788`), the `GOMAXPROCS=2` race checks and six review rounds. Its run head `5be7da2` holds the same code and tests as `6617788` (the commit between them changes `REVIEW-REPORT.md` only), so the run covers what ships.
- Race checks by review-agent on `6617788`: `GOMAXPROCS=2 go test -race -count=200 -run TestShellUseCase_Close ./internal/shell/` ok, `GOMAXPROCS=2 go test -race -count=20 ./internal/shell/` ok.

**Verdict: PASS** (no Important, no Nit, no Pre-existing open; contract 73/73 conform).

## Round 8 — FAIL (one Pre-existing product gap behind the CI flake)

- Reviewed: `git diff 763c950..7997f99` (test commit `7997f99`, docs commit `7d3acbe`) by a Sonnet sub-session, verified by review-agent. Gate on `7997f99`: build, vet, lint 0, `go test ./...` ok; `GOMAXPROCS=2 go test -race -count=50 -run TestRunningProcess_HangUpEndsBackgroundJobs ./internal/infrastructure/pty/` ok.
- Test change sound: waiting for `READY_42` (the `$((40+2))` echo cannot match the typed command line) and for the job to have exec'd `sleep` only moves the hang-up to a settled shell; the scenario (hang up → shell ends → job ends) is still asserted. PR.md change accurate.
- **P2 (Pre-existing; predates this branch, last changed in #22 `eefddd0`)** `internal/infrastructure/pty/process_proxy.go:128-136` with `internal/shell/usecase.go:420-428`.
  - `Signal(HangUp)` sends SIGHUP to a snapshot of the session's members, then to the shell's process group. `Signal(Kill)` reaches only the shell's process group (`-pid`), never the session members or the jobs' own process groups.
  - `Close` returns as soon as the shell has ended (`live.done`), so a job whose hang-up was lost is never killed.
  - Scenario (what the macOS CI run showed): a Developer starts `sleep 1000 &` in a Terminal and closes it at once. The SIGHUP lands while the job is between fork and exec, so the shell's inherited handler takes it and it is lost; or the job is forked after the member snapshot. zsh exits on its own hang-up, `Close` returns, and `sleep` keeps running with no Terminal.
  - The test now waits past that window, so the suite no longer shows the gap.
  - Not counted as a gap: a job that ignores the hang-up on purpose (`nohup`, `trap '' HUP`) outliving its Terminal is the usual terminal behaviour.
  - Suggested fix (product side, plus a test): after the shell ends, or on Kill, signal the remaining session members as HangUp already does. A unit or pty test would pin it: a job forked after the hang-up, or one that missed it, is gone once `Close` returns.

**Verdict: FAIL** (Important 0, Nit 0, Pre-existing 1 open: P2; the owner's rule is zero debt, so the lead decides whether it is fixed in this pull request or in an immediate follow-up).

## Round 9 — FAIL

- Reviewed: `git diff 00147cc..8b9f07d` (fix `a4010b2`, docs `8b9f07d`) by a Sonnet sub-session; review-agent found I1 independently and verified every item.
- Sound: the macOS root cause is real and fixed (`kern.proc.session` lists nothing; now `kern.proc.all` + `getsid`, as Linux does through `/proc`); only shells are hung up (agents untouched); no lock is held while signalling; mocks only call `m.Called`; the real-pty test cleans up every process it starts.

| # | Grade | Where | Finding and failing scenario | Fix |
|---|---|---|---|---|
| I1 | Important | `internal/shell/usecase.go:416-418`, `internal/infrastructure/pty/process_proxy.go:142-148`, `internal/infrastructure/pty/session_members_*.go` | `HangUpSession` runs on every `Close` path, including a tab whose shell ended long ago (`exited`). Its session id is the old shell pid. Once that session is empty, the pid is free again; a new Terminal or agent (both start with `Setsid`) can get it and lead a new session with the same id. Scenario: the Developer types `exit` in Terminal A and leaves the tab; later Terminal B's shell (or an agent) gets that pid; closing tab A SIGHUPs every process of B's session, and B's shell and jobs end, or the agent ends. The test `usecase_test.go:276` asserts this hang-up for an already-ended shell. | Sweep once, in the shell's waiter right after it ended, not at `Close` of an exited tab. Also skip the sweep when a live process has pid == session id (only a reused session can have a live leader after the shell ended). Change the test to assert the opposite: no hang-up for a tab that was already exited. Update UL-MAP, tech-stack and progress wording. |
| N16 | Nit | `internal/shell/usecase.go:432-436` | When the shell is still alive `drainWindow*3` after Kill, the deferred `HangUpSession` runs before it ended, against the "after the shell ended" contract. Scenario: an unkillable (D-state) shell; the sweep runs early and misses jobs started later. | Moving the sweep into the waiter (I1) removes this. |
| N17 | Nit | `internal/infrastructure/pty/session_members_darwin.go:12-18`, `session_members_test.go:20-22` | `kern.proc.all` lists pid 0, and `unix.Getsid(0)` answers the caller's own session. So `sessionMembers(<own session>)` contains 0, and `Kill(0, SIGHUP)` would signal the caller's own group. It is unreachable for a shell session today, but the test's `Contains(os.Getpid())` can be met by the same phantom. | Skip pid <= 0, and assert 0 is never a member. |
| N18 | Nit | `internal/infrastructure/pty/session_members_test.go:23-28` | The loop only checks members `getsid` still answers for, so a lookup that returned unrelated pids that have since exited would pass. Scenario: a regression to "every pid" passes whenever the extra pids are gone. | Start a child in a new session (`Setsid`) and assert its pid is a member of that session and not of the test's session. |

**Verdict: FAIL** (Important 1, Nit 3; I1 is a Project and Terminal isolation defect introduced by this round's fix).

## Round 10 — PASS

- Reviewed: `git diff 7655445..6cf4889` (fix `22332ee`, docs `6cf4889`) by a Sonnet sub-session and by review-agent.
- I1 closed: `Close` hangs nothing up any more. The sweep runs once, in the shell's waiter right after `Wait` returns (`internal/shell/usecase.go:341-344`). By then the shell is reaped (`process_proxy.go:77-82`), so no zombie of it is listed. `HangUpSession` sends nothing while a process leads the session (`process_proxy.go:149-152`): a new session that reused the number has a leader with pid == session id, so it is left alone. The only caller is the shell waiter; agents never call it. The exited-tab test asserts `Close` adds no hang-up, and `TestRunningProcess_HangUpSession_LeavesALedSessionAlone` pins the leader rule.
- P2 still fixed: a job that missed the first hang-up ends after the sweep, and a nohup job survives (real pty).
- N16 closed: the sweep follows the shell's real end on every path, the forced kill included.
- N17 closed: pid <= 0 is skipped on macOS and Linux and asserted.
- N18 closed: `TestSessionMembers` starts a `Setsid` child, asserts its session is exactly `[child]` and that the child is not in the test's session; `t.Cleanup` kills it.
- Docs (UL-MAP "Close a terminal", tech-stack "Terminal hang-up", progress) match.
- Gate by review-agent on `6cf4889`: build, vet, lint 0, `go test ./...` ok; `GOMAXPROCS=2 go test -race -count=50` of the pty hang-up/session tests and of `internal/shell` ok; `go test -count=1 -tags acceptance ./test/acceptance/...` ok (259 s, not cached); no stray process left.

**Verdict: PASS** (no Important, no Nit, no Pre-existing open; contract 73/73 conform).

## Round 11 — PASS

- Reviewed: `git diff 2a1d6ed..f3b919a` (`PR.md` only), checked by review-agent directly.
- `PR.md` matches the reports: 10 rounds, I1 (round 9) fixed in round 10, N1–N18 and P1/P2 fixed, the three CI flakes with their commits, the macOS session lookup. Its run head `2a1d6ed` holds the code and tests of `6cf4889`, and the commits after it touch `.sdd/` only. Every "Where to look first" line range matches the code (`internal/shell/usecase.go:341-344`, `pty/process_proxy.go:143-155`, `worktree/home_domain.go:34-42`, `worktree/usecase.go:212` and `:358`).

**Verdict: PASS** (nothing open; contract 73/73 conform).
