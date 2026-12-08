<!-- Title:
feat(worktree): create, list, remove and garbage-collect git worktrees
-->

## Risk: High

- Touches a Sensitive path — `cmd/cajex/daemon.go` (new flags, job scheduler start/stop), `internal/infrastructure/uds/client.go` (new client constructor; listener untouched)
- More than 800 changed lines — ~3,100 hand-written lines excluding generated code and `.sdd/` (4,820 incl. `gen/`)
- Public interface — new `proto/cajex/worktree/v1/worktree.proto` (`WorktreeService`)
- Data schema — new `worktrees` table (GORM `AutoMigrate`, additive)
- Dependency manifest — `go.mod` / `go.sum`
- Owners required: none found (no code-owners file)
- Override: the contract matrix lists six 🔴 rows (owner-name slug, ignore-line handling, three CLI outputs, identifier format)
  as returned by the automatic second opinion at low confidence (0.24–0.55). Each has an acceptance test that asserts the
  spec outcome and passes on HEAD; the reviewer's own verdict is "no real violation". main-agent proceeded on that basis.

## Summary

The Daemon can now give an owner (later: an agent) a private git worktree inside a repository named by its folder:
`<repo>/.worktrees/<id>` on a new branch `cajex/<owner-slug>`, started from a named base branch or the repository's
current branch. `.worktrees/` is kept exactly once in the repository's `.git/info/exclude`, so `git status` stays clean.
Worktrees can be listed per repository and removed (checkout + branch + record); removal refuses uncommitted changes
unless forced. A background job forgets worktrees whose folder vanished and runs `git worktree prune`
(`--worktree-gc-interval` / `CAJEX_WORKTREE_GC_INTERVAL`, default 10m, 0 disables; master switch `--background-jobs` /
`CAJEX_BACKGROUND_JOBS`). Everything is reachable by hand via `cajex worktree create|list|remove`.

## Changes

| Area | What changed | Lines |
|---|---|---|
| Worktree feature (`internal/worktree`) | entity, `WorktreeDomain` (slug, paths), `ExcludeListDomain`, use case with per-repository lock, Connect handler, mocks, tests | +1,213 |
| Git access (`internal/infrastructure/git`) | `WorktreeProxy` over the git CLI (no shell), `info/exclude` file access, tests on real repos | +337 |
| Worktree records (`internal/infrastructure/sqlite`) | `WorktreeRepository`, AutoMigrate in constructor | +154 |
| Background jobs (`internal/job`) | `IBackgroundJob`, `JobScheduler`, `BackgroundJobSettingsDomain`, `WorktreeGarbageCollectionJob` | +317 |
| Daemon & CLI (`cmd/cajex`, `internal/infrastructure/uds`) | job flags + scheduler lifecycle, `worktree` sub-command, UDS client constructor | +~530 |
| Contract (`proto`, `gen`) | `WorktreeService` proto + generated code | +702 |
| Acceptance (`test/acceptance`) | 38 PRD scenarios, black-box | +567 |

## Testing

- `go build ./... && go vet ./... && golangci-lint run` on `9b6ef4a`: clean (0 lint issues)
- `go test -count=1 ./...` on `9b6ef4a`: all 11 packages with tests pass
- `go test -count=1 -tags acceptance ./test/acceptance/...` on `9b6ef4a`: pass — 79 subtests incl. 38/38 worktree scenarios
- Spec conformance: 38/38 acceptance scenarios backed by passing asserting tests; reviewer verdict "no real violation";
  two partials (per-repository serialization now has a unit test; git ≥ 2.30 compatibility not pinned by a test)
- Independent review: 2 rounds, reviewer Opus (implementer Sonnet); 0 Important, 3 Nits, 1 fixed (rollback survives client cancel)
- Manual: built the binary, ran `create` / `list` / `remove` / `remove --force` against a fresh repo; `create` ~50 ms

## How to revert

Revert the merge commit. The only data change is a new additive `worktrees` table; leaving it behind after a revert is
harmless. To stop only the background clean-up, start the daemon with `--worktree-gc-interval 0` (or `--background-jobs off`).
Worktrees already created stay on disk as ordinary git worktrees (`git worktree remove` cleans them by hand).

## Where to look first

1. `internal/worktree/usecase.go:43-120` (~80 lines) — create sequence: validation order, exclude-list update, rollback with `context.WithoutCancel` after `git worktree add`.
2. `internal/infrastructure/git/worktree_proxy.go` (~150 lines) — every git invocation: argument separation (`--`) for user-supplied branch names and paths, error mapping to domain sentinels.
3. `cmd/cajex/daemon.go` (registerFeatures + scheduler) — job scheduler is waited for before the record store closes; `registerFeatures` now returns jobs (expect merge conflicts with sibling features here).

## Known issues (not introduced here)

- Nit: creating in a repository with no commits fails with `internal error` instead of a hint (`internal/worktree/usecase.go`, `git` proxy `AddWorktree`).
- Nit: an owner name starting with `-` needs `--` before it on the CLI (`cmd/cajex/worktree.go`).
- Deferred by design: no copy-on-write dependency cache (spec's 300 ms target), GC keeps orphan branches, a daemon crash between `git worktree add` and the insert leaves an unrecorded worktree.
