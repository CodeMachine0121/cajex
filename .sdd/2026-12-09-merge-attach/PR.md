<!-- Title: feat: merge worktrees into their base branch and attach the terminal to agents -->

## Risk: High

- Sensitive path touched (future-listed `internal/worktree/**`) — `internal/worktree/usecase.go`, `domain.go`, `delivery.go`, `repository.go`, `dto.go`
- More than 800 changed lines (≈3,000 in `internal/`, `cmd/`, `proto/`, excluding generated code and tests' share) — whole branch
- Public interface changed (proto) — `proto/cajex/worktree/v1/worktree.proto` (additive: `MergeWorktree`, `DiffWorktree`)
- Dependency manifest — `go.mod` (`golang.org/x/term` promoted to direct)
- Owners required: none found (no code-owners file)
- Override: the contract matrix keeps one automated-judge "violation" (attach ends when the agent exits) that the
  reviewer re-read and judged conforming; its acceptance test passes. Proceeding per the autonomous playbook.

## Summary

A Developer can now merge a finished Worktree back into its Base Branch. The merge is always dry-run first: a clean
result lands as one change on top of the Base Branch (message given or `Merge work of <owner> (<branch>)`); a conflict
changes nothing and returns the conflicting files. A folder where the Base Branch is checked out is moved forward with
it, and the merge is refused if that folder has uncommitted tracked changes. Optionally the Worktree is removed after a
successful merge, and `cajex worktree diff` shows what a Worktree changed. `cajex attach <agent>` turns the local
terminal into the agent's terminal (replay, live output, keystrokes, window size), detaches on ctrl+] without stopping
the agent, ends with a note when the agent exits, supports several attached terminals, and always restores the terminal.

## Changes

| Area | What changed |
|---|---|
| Worktree (merge, diff) | `WorktreeUseCase.Merge` / `Diff`, new `IWorktreeProxy` git operations (`merge-tree`, `commit-tree`, `update-ref` CAS, `merge --ff-only`, numstat), new RPCs, `cajex worktree merge|diff` |
| Attach | new client feature `internal/attach` (`AttachUseCase`, `KeystrokeFilterDomain`), `TerminalProxy` (raw mode, SIGWINCH), `AgentSessionProxy` (agent RPC client), `cajex attach` |
| Domain errors | `domainerror.Error.WithDetail` — refusal messages that name a folder while keeping `errors.Is` |
| Acceptance tests | `merge_test.go`, `attach_test.go` (real CLI under a PTY), PTY helpers in the harness; obsolete "attach not implemented" scenario removed |
| Docs | BRIEF, PRD, ARCH, AC report, contract, review; UL-MAP terms (Merged Change, Conflicting Files, Diff Summary, Attached Client, Detach Key) |

## Testing

- `go build ./... && go test ./...` on HEAD: all packages pass
- `go test -tags acceptance ./test/acceptance/...` on HEAD: pass (whole suite, incl. 46 merge/attach scenarios)
- Spec conformance: 48/56 clauses conform; the rest are judge disagreements the reviewer re-read as conforming, plus 3
  untested non-functional clauses (performance, compatibility)
- Independent review: 2 rounds, reviewer Opus; 1 Important found (dry run vs. base-tip race that could revert a
  concurrent base commit), fixed; 2 Nits fixed (locale-independent git output, terminal write failures no longer
  blamed on the daemon)

## How to revert

No schema or data change; revert the merge commit. Existing worktree RPCs are unchanged.

## Where to look first

1. `internal/worktree/usecase.go:177-250` (~75 lines) — the merge sequence: base tip read once and used for the dry
   run, the parent and the compare-and-swap (the Important fix); nothing written before the conflict / nothing-to-merge checks.
2. `internal/infrastructure/git/worktree_proxy.go` `MergeTree` … `UpdateBranch` (~80 lines) — git exit-code and stderr
   classification (`LC_ALL=C`), `worktree list --porcelain -z` parsing.
3. `internal/attach/usecase.go:26-130` (~100 lines) — every exit path restores the terminal; detach never stops the agent.

## Known issues (not introduced here)

- Staged-only changes in the Base Branch folder also block a merge (by design).
- A dangling commit object remains if the final move is refused (git GC cleans it).
- ctrl+] encoded by extended keyboard protocols (CSI-u) is not recognised as detach.
- PTY acceptance tests run the CLI without a controlling terminal and deliver SIGWINCH explicitly (macOS reclaims the
  terminal state otherwise); real terminals send SIGWINCH themselves.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
