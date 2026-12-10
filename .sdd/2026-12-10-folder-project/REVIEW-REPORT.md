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
