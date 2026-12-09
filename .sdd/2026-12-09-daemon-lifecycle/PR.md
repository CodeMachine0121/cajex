<!-- Title: fix: keep a long-running daemon bounded and never pull a worktree from under an agent -->

## Risk: High

- Touches a Sensitive path — `cmd/cajex/daemon.go` (composition root: wiring order, snapshot folder wiped at start and removed on stop)
- Touches a future Sensitive path — `internal/worktree/**` (removal / merge / clean-up rules)
- More than 800 changed lines — 2 180 insertions, 198 deletions outside `.sdd/` (about 1 400 of them tests)
- Owners required: none found (no code-owners file)
- Warning: `cmd/cajex/daemon.go` and `internal/worktree/**` have no owner rule, so no human approval is forced by the platform
- Override: the contract audit lists AC-01 as mis-asserted by the automated second opinion only; the reviewer re-checked it and found the test pins the expected outcome, so this was not treated as a spec failure

## Summary

A Daemon left running for days with hundreds of Sub-agents now stays bounded and safe:
- only the 20 most recently ended Agents keep their output in memory (older ones replay empty, as after a restart);
- a Worktree cannot be removed — even with force — nor merged-with-removal while an Agent that has not ended works in it
  (the refusal names the Agents), and a spawn into another Agent's Worktree is refused when that Worktree is gone;
- clean-up skips repositories it cannot reach, forgets a vanished Worktree **and deletes its branch** only when its work is
  already on the Base Branch (judged by content, so squash-merged work counts as merged), and keeps it otherwise;
- the Review page's repeated looks reuse a per-Worktree snapshot kept under `<CAJEX_HOME>/snapshots/`: an unchanged
  Worktree costs one stat walk, re-reads no file contents and writes nothing into the repository's object store.

## Changes

| Area | What changed | Lines |
|---|---|---|
| Agent (`internal/agent`, `cmd/cajex/agent.go`) | bounded ended-output store; `NamesWorkingIn` (who works in a folder); start folder resolved through links | +246 / −13 |
| Worktree (`internal/worktree`) | in-use refusal on remove and merge-with-remove; content-based, reachability-aware clean-up | +359 / −68 |
| Orchestrator (`internal/orchestrator`) | shared-Worktree spawn checks the Worktree still exists | +40 / −0 |
| Git proxy (`internal/infrastructure/git`) | `ChangeSnapshotStore` (private index + objects, listing memo, retry on a vanished snapshot), fingerprint memo | +901 / −100 |
| Daemon (`cmd/cajex/daemon.go`, `internal/daemon`) | wiring order, one shared git proxy, snapshot folder wiped at start / removed on stop | +55 / −15 |
| Change (`internal/change`) | test timing budgets scaled under the race detector | +14 / −2 |
| Acceptance (`test/acceptance`) | 29 new scenarios; one existing test stops its Agent before removing the Worktree | +565 / −0 |

## Testing

Run now on the rebased head `2d6cd9d` (on top of `origin/main` `a7a5b78`):
- `go build ./...` — OK
- `go test -count=1 ./...` — 2 628/2 628 tests passed
- `go test -count=1 -race ./internal/...` — all packages passed (one earlier full run hit a timing flake in
  `TestAgentUseCase_QueuedAgentsStartInOrderWhenPlacesFree` and `TestProcessProxy_Start` under heavy parallel load;
  both pass in 6/6 isolated reruns on this branch and on `origin/main`, and the full rerun was green)
- `golangci-lint run ./...` — 0 issues
- `go test -count=1 -tags acceptance ./test/acceptance/...` — PASS (222 s)
- Spec conformance: 37/40 clauses conform, no violations, no gaps (EC-1 and EC-3 partial: race windows untestable by construction)
- Independent review: 2 rounds, reviewer Claude Opus 5.5 (separate agent from the author); 2 Important found (squash-merged
  work judged unmerged; snapshot folders leaked into the temp folder), 2 fixed, 0 dismissed; 2 Nits found, 2 fixed

## How to revert

Revert the merge commit. No schema or data change. Folders under `<CAJEX_HOME>/snapshots/` are disposable (the old code
never reads them); delete it by hand if desired.

## Where to look first

1. `internal/worktree/usecase.go:401-470` (~70 lines) — clean-up: repository skip, then the content-based "work already
   on the Base Branch" rule; confirm a conflict or any error keeps the Worktree and its branch.
2. `internal/infrastructure/git/change_snapshot.go:89-140` (~50 lines) — the snapshot look and its single retry; confirm
   the environment always points objects at the private folder, so nothing lands in the repository.
3. `cmd/cajex/daemon.go:105-125` and `:240-248` (~30 lines) — wiring order (Agents before Worktrees) and the snapshot
   folder wiped only after the home lock is held.

## Known issues (not introduced here)

- Stored Agent→Worktree links are never deleted; they are checked when a spawn uses them.
- Branches left behind by clean-ups that ran before this change are not reclaimed.
- `git add -A` still stats the whole Worktree once per look; removing that would need file-system notifications.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
