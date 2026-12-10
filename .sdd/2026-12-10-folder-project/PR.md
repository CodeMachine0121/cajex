<!-- Title:
feat: make any folder a project and cut worktrees by place and branch
-->

## Risk: High

- Touches Sensitive paths — `internal/worktree/**`, `internal/orchestrator/**`, `internal/infrastructure/git/**`,
  `cmd/cajex/daemon.go`
- More than 800 changed lines — about 6,600 changed lines outside `gen/`, `go.sum` and `.sdd/`
  (+5,518 / −1,101 in 112 files)
- Changes a data schema (new `worktrees` columns `project_id`, `repository_place`, `branch_origin`; new `shells`
  column `repository_place`) and public interfaces (`project.v1`, `worktree.v1`, `orchestrator.v1`, `shell.v1`,
  the `cajex_spawn_agent` tool schema)
- Owners required: none found (no code-owners file)
- Warning: Sensitive paths have no owner rule, so the platform does not force a human review of them
- No override: review PASS and contract all conform on the reviewed head

## Summary

A Project is no longer tied to a git repository: any folder can be registered, and the repositories inside it
(none, one or many, at any depth) are found by themselves. Agents of one Project spawn, list and message one another
whichever repository each works in, so a back end and a front end built together live in one Project and one screen.
A worktree is asked for at a place in the Project and on a branch: a missing branch is started, an existing one is
taken over, a remote-only one is tracked, one in use elsewhere is refused. Worktrees are kept together in the Worktree
Home (`<Cajex Home>/worktrees` by default, `--worktree-home` / `CAJEX_WORKTREE_HOME`), sorted by Project, repository
and branch, and nothing is written inside the user's repositories. Cajex deletes only branches it started; Clean-up
no longer reclaims unowned `cajex/` branches. Existing Projects and worktrees keep working. Shipping now keeps every
commit (no squash), and `CLAUDE.md` / `.sdd/PLAYBOOK.md` say so.

## Changes

| Area | What changed | Lines |
|---|---|---|
| Projects (`internal/project`) | Register any existing folder; containment refused; name must be one folder name; repositories found on demand; Locate a place → repository; Open needs only the folder | +1,072 / −124 |
| Worktrees (`internal/worktree`) | Cut at a place on a branch (start / take over / track / refuse); Worktree Home layout; Project, Repository Place and branch origin recorded; only started branches deleted; legacy adoption; Clean-up without branch reclaim; empty folders swept | +1,239 / −509 |
| Agent tools (`internal/orchestrator`) | `place` and `branch` on spawn; base default only within the caller's repository; team list shows the repository | +487 / −110 |
| Terminals, Changes (`internal/shell`, `internal/change`) | Terminal in a repository's folder; worktrees belong to a Project by its id | +161 / −42 |
| Daemon (`internal/daemon`, `internal/domainerror`, `cmd/cajex`) | Worktree Home setting; `cajex project repos`; `cajex worktree create --branch`; adoption at start | +255 / −20 |
| git and records (`internal/infrastructure`) | Repository search, branch-name check, remote branch lookup, three worktree-add modes; new columns | +489 / −99 |
| Protocol (`proto/cajex`) | Additive fields and `ListProjectRepositories` | +46 / −4 |
| Terminal UI (`tui`) | Repository in tile titles; Worktree Picker and Terminal places grouped by repository | +565 / −112 |
| Acceptance tests (`test/acceptance`) | Every PRD scenario end to end | +1,157 / −65 |
| Docs (`docs`, `README.md`, `CLAUDE.md`) | Tech-stack amendments, progress, README, MVP plan; ship without squash | +47 / −16 |

## Testing

Run now on `5be7da2`, whose code and tests are those of `6617788`, the last commit that changed them (only `.sdd/`
documents follow it):

- `go build ./... && go vet ./...`: ok
- `golangci-lint run`: 0 issues
- `go test -count=1 ./...`: 34 packages ok, 0 failed
- `go test -race -count=1 ./...`: 34 packages ok, 0 failed
- `go test -tags acceptance -count=1 ./test/acceptance/...`: 119 tests and 665 subtests passed, 0 failed, 0 skipped
  (255.2 s)
- Spec conformance: 73/73 clauses conform (61 scenarios including the name Outline, 7 business rules, 2
  non-functional, 3 edge cases); 55/55 acceptance scenarios pass, US-09's six screen scenarios by `tui/window` unit
  tests
- Repository search benchmark: about 0.17–0.20 s per search of 10,000 folders (target ≤ 1 s, not gating)
- Two pre-existing race-mode timing flakes surfaced by CI on this pull request are fixed in the tests only:
  `internal/agent` `TestAgentUseCase_Watch_KeepsOnlyTheMostRecentlyEndedOutputs` (the exit record is written before the
  ended output is kept; the test now waits for both) in `5a422ed`, and `internal/shell` `TestShellUseCase_Close`
  (a 50 ms grace period raced a slow runner, so a kill was sent) in `6617788`. Checked with
  `GOMAXPROCS=2 go test -race -count=20 ./...` and `-count=200` on both tests: ok.
- Independent review: 7 rounds by a Sonnet sub-session (author on Opus); Important 0; every Nit (N1–N15) and the
  pre-existing P1 fixed. Round 3 passed the feature on `215effc`; rounds 4–7 reviewed the two flake fixes, the shipping
  rule without squash (`CLAUDE.md`, `.sdd/PLAYBOOK.md`, `.sdd/PROJECT.md`, `docs/progress.md`, `docs/mvp-plan.md`) and
  this description; round 7 passed on `7e7eb31`.

## How to revert

Revert the branch's commits on `main` (`git revert --no-edit <first>^..<last>`). The schema change is additive
(new nullable columns, GORM `AutoMigrate`): older code ignores them, so rolling back code needs no migration step.
After a revert, worktrees cut in the Worktree Home are still valid git worktrees but the older code lists worktrees by
repository folder, so remove them with `git worktree remove` if they are not wanted; Projects registered on a plain
folder or inside a repository would fail to open under the older code and should be unregistered first.

## Where to look first

1. `internal/worktree/home_domain.go:34-50` (~17 lines) — the only path computation for a worktree folder: check that
   no project name, repository place or branch name can leave the Worktree Home.
2. `internal/worktree/usecase.go:205-215` and `:350-365` (~25 lines) — branch deletion on rollback and removal:
   check it is gated by `OwnsBranch()` so a taken-over branch is never deleted.
3. `internal/project/place_usecase.go:47-94` (~48 lines) — `Locate`: check links are resolved before the Project
   bound, places inside the Worktree Home are refused, and only listed repositories are accepted.

## Known issues (not introduced here)

- `cajex/` branches left behind by versions before #23/#27 are no longer reclaimed by Clean-up; delete them by hand.
- `.sdd/UL-MAP.md` keeps **Top Folder** and **Private Ignore List** as `To Be Deleted` rows until the owner agrees to
  drop them.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
