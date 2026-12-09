## Summary

Agents may now manage their own **Agent Subtree** — themselves and every agent they spawned, transitively — instead of
being refused every Developer action (PR #21). The owner ruled that forbidding all of them contradicts the product:
the Developer wants agents to merge, remove worktrees and stop agents, and a root agent cleaning up the team it started
is how an orchestration session finishes its work.

**Rule (owner decision, `.sdd/2026-12-09-agent-authorization/BRIEF.md`):** an agent caller — inside a live agent's
process tree, or carrying a valid Agent Token from outside every agent's work — may, on targets in its subtree only:

- agents: stop, get / list (the list shows only the subtree), stream output, send input, resize;
- worktrees: merge (with or without remove), remove (the "in use" guard still applies), diff, Changes, Viewed Marks.
  A worktree is in the subtree when a spawn **cut** it for an agent of the subtree and no live agent outside the
  subtree works in it. A merge must also **write** inside the subtree: the base branch's worktree must be in the
  subtree, or the base must belong to no worktree (the project folder's branch).

Still Developer-only for agents: `cajex agent start` (agents spawn through the orchestrator tools so depth, queue and
rate limits apply), project add/open/close/remove, freeze/thaw, Terminals, the notes view, listing or creating
worktrees, anything on another project. A program the Daemon runs (a git hook) still gets only Health + agent tools.
All other #21 behaviour is kept (token lives with its agent, no borrowing, fail closed, accepted same-user limit).

Also fixes review nit **N-3**: `cajex daemon` started as a script's foreground command stops again on Ctrl-C /
terminate. When it does not already lead its process group it runs under a small supervisor that stays in the
terminal's group and passes signals on; the Daemon itself still leads its own group (the hook protection is kept).

## Design

- `internal/authorization`: `ReachDomain` (subtree walk over Parent Agent links), `ReachUseCase` (agent / worktree /
  merge checks) fed by `IAgentTreeReader` (agent feature), `IWorktreeCutReader` + `IAgentTokenReader`
  (orchestrator), `IMergeTargetReader` (worktree). The guard stays deny-by-default: an explicit list of subtree
  procedures is let through for a call that belongs to a known agent; each handler checks its target in one line.
- Spawns record whether they cut the worktree (`AgentWorktree.Cut`; old rows read false → agents cannot reach them).
- The team list of the agent tools (proto `TeamAgent.worktree_id`, MCP, `cajex orchestrator list|spawn`) names each
  agent's worktree, the only way an agent learns a sub-agent's worktree id.
- Branch existence compares names exactly (a case-variant name on a case-insensitive disk no longer resolves to
  another agent's branch); a merge re-checks its approved base branch under the repository lock.

## Testing

- `go build ./...`, `go vet ./...`, `golangci-lint run ./...` (0 issues), `go test -race -count=1 ./...` — pass.
- `go test -tags acceptance -count=1 ./test/acceptance/...` — pass; 45 authorization scenarios (US-01 … US-06) drive
  the real Daemon through agents' own CLI commands (`AC-REPORT.md`), with mutation checks for the Ctrl-C supervisor,
  the merge-target check and the exact branch match.
- Independent review (fresh agent, different context): rounds 4–6 in `REVIEW-REPORT.md` / `CONTRACT.md`. Round 4
  found I-3 (merge into a sibling's branch), round 5 found I-4 (same through letter case) — both fixed; round 6 PASS.
  Remaining nits fixed afterwards.

## Risk

High (authorization boundary). Look first at `internal/authorization/` (`domain.go`, `usecase.go`, `delivery.go`),
the subtree procedure list in `cmd/cajex/daemon.go`, `WorktreeUseCase.Merge` / `MergeTargetOf`, and
`cmd/cajex/daemon_supervisor.go`.

## Revert

Revert this single commit; `AgentWorktree.cut` and `TeamAgent.worktree_id` are additive and ignored by older code.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
