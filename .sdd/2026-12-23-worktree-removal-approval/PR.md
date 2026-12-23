## Risk: High

- Sensitive paths: `internal/authorization/**`, `internal/orchestrator/**`, `internal/worktree/**`, `cmd/cajex/daemon.go`; more than 800 changed lines, most of them tests.
- Public interface: two new procedures on `WorktreeService` (additive), changed behaviour of `cajex_remove_worktree`.
- No schema change, no new dependency. Owners required: none found (no code-owners file).

## Summary

An agent can now ask to remove any idle worktree of its Project, also one of another team and also when that loses work.
The Developer decides every time in the Cajex window, which shows who asks, what is removed and what would be lost.

- `y` removes, `n` refuses, `esc` decides later; `enter` does nothing. The question never opens while the Developer types or another pop-up is open; the top bar says that a removal waits.
- **Behavior change:** an agent no longer removes its own team's worktrees at once. This also holds for `cajex worktree remove` and for a removal after a merge; the merge itself does not wait.
- Without an answer in 5 minutes, or when the worktree changed after the question, nothing is removed.
- Only the Developer lists and answers requests: not agents, not remote devices. The Developer's own removals ask nothing.
- Prepares the v1.5.0 release (`docs/progress.md`; the version itself is the tag, set after the merge).

Spec: `.sdd/2026-12-23-worktree-removal-approval/`.

## Testing

At `8f9de2d` on macOS; only `.sdd/` documents follow it:

- `go build ./...`, `go vet ./...` (also `-tags acceptance`), `golangci-lint run`: clean. `go test -race ./...`: pass.
- `go test -tags acceptance ./test/acceptance/...`: all 975 results green.
- The separate black-box suite of the agent team tools, kept outside the repository: all 91 results green, approving removals in the real window. Its three tests of the old rule were changed.
- Contract and review by another model than the author's: contract PASS (28 clauses, one with a weak test); review PASS in round 2, after round 1 found two Important problems, both fixed.

Not tried: a real Agent Program waiting for the answer. Codex is not installed; its longer tool timeout follows its documentation.

## How to revert

Revert the merged range on `main`. Nothing is stored, so nothing is left behind.

## Where to look first

1. `internal/worktree/removal_request_usecase.go` — asking, waiting and answering.
2. `internal/worktree/delivery.go`, `RemoveWorktree` and `MergeWorktree` — every agent goes through the request.
3. `tui/frame_actions.go`, `applyRemovals` and `answerRemoval` — when the question opens and which key counts.

## Known issues

- The question names six lost files and how many more there are.
- An approval holds for the lost files' names and the branch's latest commit, not for the files' contents.
- A long file path is cut at its end, so its file name may not show.
- When an approved removal is then refused because the worktree changed, the window still says that it was approved; the agent gets the refusal.
- Commits made on a detached HEAD in the worktree are not shown as lost.
- Pre-existing: ignored files, such as `.env`, go with a worktree and are not listed.
- Pre-existing: a process an agent detaches completely, without its token, counts as the Developer (accepted limit of the authorization feature).

🤖 Generated with [Claude Code](https://claude.com/claude-code)
