<!-- Title:
feat: make any folder a project and cut worktrees by place and branch
-->

## Risk: High

- Touches Sensitive paths — `internal/worktree/**`, `internal/orchestrator/**`, `internal/infrastructure/git/**`,
  `cmd/cajex/daemon.go`
- More than 800 changed lines — about 6,870 changed lines outside `gen/`, `go.sum` and `.sdd/`
  (+5,756 / −1,112 in 121 files)
- Also touches the Terminal hang-up in `internal/shell` and `internal/infrastructure/pty` (session lookup on macOS)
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
no longer reclaims unowned `cajex/` branches. Existing Projects and worktrees keep working. Closing a Terminal now
reliably ends the jobs its shell started (a pre-existing gap CI surfaced: on macOS the session lookup listed nothing),
while jobs that ignore the hang-up on purpose (`nohup`) keep running. Shipping now keeps every
commit (no squash), and `CLAUDE.md` / `.sdd/PLAYBOOK.md` say so.

## Changes

| Area | What changed | Lines |
|---|---|---|
| Projects (`internal/project`) | Register any existing folder; containment refused; name must be one folder name; repositories found on demand; Locate a place → repository; Open needs only the folder | +1,072 / −124 |
| Worktrees (`internal/worktree`) | Cut at a place on a branch (start / take over / track / refuse); Worktree Home layout; Project, Repository Place and branch origin recorded; only started branches deleted; legacy adoption; Clean-up without branch reclaim; empty folders swept | +1,239 / −509 |
| Agent tools (`internal/orchestrator`) | `place` and `branch` on spawn; base default only within the caller's repository; team list shows the repository | +487 / −110 |
| Terminals, Changes (`internal/shell`, `internal/change`) | Terminal in a repository's folder; the session is hung up the moment a Terminal's shell ends; worktrees belong to a Project by its id | +186 / −43 |
| Daemon (`internal/daemon`, `internal/domainerror`, `cmd/cajex`) | Worktree Home setting; `cajex project repos`; `cajex worktree create --branch`; adoption at start | +255 / −20 |
| git, terminals and records (`internal/infrastructure`) | Repository search, branch-name check, remote branch lookup, three worktree-add modes; macOS session lookup by `getsid`, session hang-up; new columns | +677 / −104 |
| Protocol (`proto/cajex`) | Additive fields and `ListProjectRepositories` | +46 / −4 |
| Terminal UI (`tui`) | Repository in tile titles; Worktree Picker and Terminal places grouped by repository | +565 / −112 |
| Acceptance tests (`test/acceptance`) | Every PRD scenario end to end | +1,157 / −65 |
| Agents (`internal/agent`) | Test only: a race-mode flake fixed | +18 / −0 |
| Docs (`docs`, `README.md`, `CLAUDE.md`) | Tech-stack amendments (incl. Terminal hang-up), progress, README, MVP plan; ship without squash | +53 / −21 |

## Testing

Run now on `2a1d6ed`, whose code and tests are those of `6cf4889` (the commits after it touch `.sdd/` only):

- `go build ./... && go vet ./...`: ok
- `golangci-lint run`: 0 issues
- `go test -count=1 ./...`: 34 packages ok, 0 failed
- `go test -race -count=1 ./...`: 34 packages ok, 0 failed
- `go test -tags acceptance -count=1 ./test/acceptance/...`: 119 tests and 665 subtests passed, 0 failed, 0 skipped
  (255.8 s)
- Spec conformance: 73/73 clauses conform (61 scenarios including the name Outline, 7 business rules, 2
  non-functional, 3 edge cases); 55/55 acceptance scenarios pass, US-09's six screen scenarios by `tui/window` unit
  tests
- Toolchain: `go.mod` now pins `toolchain go1.27.5`. CI's vulnerability check failed on go1.27.4 with four
  newly published standard-library advisories (GO-2026-7052, -7051, -7049 in `net/http` / HTTP/2, -7038 in
  `encoding/json`), all fixed in go1.27.5. Re-run on go1.27.5 locally: `govulncheck ./...` no vulnerabilities;
  build, vet, lint 0, unit 34/34, race 34/34, acceptance 119 tests + 665 subtests (264.2 s), 0 failed.
- Repository search benchmark: about 0.17–0.20 s per search of 10,000 folders (target ≤ 1 s, not gating)
- CI on earlier heads of this pull request failed on three pre-existing timing problems, each fixed here:
  `internal/agent` `TestAgentUseCase_Watch_KeepsOnlyTheMostRecentlyEndedOutputs` (test waited for the exit record
  only; `5a422ed`), `internal/shell` `TestShellUseCase_Close` (a 50 ms grace raced a slow runner; `6617788`), and
  `internal/infrastructure/pty` `TestRunningProcess_HangUpEndsBackgroundJobs//bin/zsh`, whose root cause was a real
  gap: on macOS `kern.proc.session` listed no process, so a Terminal's hang-up never reached its jobs
  (`7997f99`, `a4010b2`, `22332ee`). Checked with `GOMAXPROCS=2 go test -race -count=200` on `internal/shell`,
  `internal/infrastructure/pty` and `internal/agent`, `-race -count=20 ./...`, and under hogged CPUs: ok.
- Independent review: 11 rounds by a Sonnet sub-session (author on Opus); round 11 re-checked this description. Important found 1 (I1, round 9: the first
  session-hang-up fix could signal a reused session id when a long-dead tab was closed), fixed in round 10; every Nit
  (N1–N18) and the pre-existing P1 and P2 fixed. Round 3 passed the feature on `215effc`; round 10 passed `6cf4889`.

## How to revert

Revert the branch's commits on `main` (`git revert --no-edit <first>^..<last>`). The schema change is additive
(new nullable columns, GORM `AutoMigrate`): older code ignores them, so rolling back code needs no migration step.
After a revert, worktrees cut in the Worktree Home are still valid git worktrees but the older code lists worktrees by
repository folder, so remove them with `git worktree remove` if they are not wanted; Projects registered on a plain
folder or inside a repository would fail to open under the older code and should be unregistered first.

## Where to look first

1. `internal/shell/usecase.go:341-344` and `internal/infrastructure/pty/process_proxy.go:143-155` (~15 lines) — the
   fix of the one Important finding (I1): the session is hung up once, right after the shell is reaped, and skipped
   while a process leads the session; check no path can signal a session id another Terminal or agent now owns.
2. `internal/worktree/home_domain.go:34-42` (~9 lines) — the only path computation for a worktree folder: check that
   no project name, repository place or branch name can leave the Worktree Home.
3. `internal/worktree/usecase.go:205-215` and `:350-365` (~25 lines) — branch deletion on rollback and removal:
   check it is gated by `OwnsBranch()` so a taken-over branch is never deleted.

## Known issues (not introduced here)

- `cajex/` branches left behind by versions before #23/#27 are no longer reclaimed by Clean-up; delete them by hand.
- `.sdd/UL-MAP.md` keeps **Top Folder** and **Private Ignore List** as `To Be Deleted` rows until the owner agrees to
  drop them.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
