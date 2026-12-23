# Worktree Removal Approval — Architecture Design

**Source PRD:** `PRD.md` in this folder

## 1. Approach
The rule lives in the Daemon's worktree service, so MCP, command line and any later entry point share it. The agent's call
stays open until the Developer answers (at most 5 minutes). Asking through the agent's own MCP client was rejected: an agent
can type into another agent's terminal and so answer for the Developer, and not every Agent Program supports it.

## 2. Components
| Component | Responsibility | Scenarios |
|---|---|---|
| `worktree.RemovalRequestUseCase` (new) | Keeps the waiting requests; asks, waits, answers, then removes | US-01…04 |
| `worktree.RemovalLossVo` (new) | What a removal loses; whether it is still what the Developer saw | US-02 |
| `worktree.WorktreeUseCase` | `RemovalLoss` looks; `Remove` compares the approved loss under the repository lock | US-02 |
| `authorization.RequireWorktreeInProject` (new) | An agent may name only its Project's worktrees | US-01 |
| `worktree.Handler` | The Developer removes at once; anyone else goes through the request | US-01, US-03 |
| `tui` removal prompt (new) | Shows the oldest waiting request and answers it | US-05 |

Not changed: clean-up job, remote access list (a remote device can neither list nor answer), merge rules.
Next likely requirement: approval for another action. Then the waiting part of the use case moves to its own feature.

## 3. External interface
**Connect-RPC, `cajex.worktree.v1.WorktreeService`** (Developer only; an agent gets PermissionDenied
"this action is for the Developer only"):
- `ListRemovalRequests({})` → `requests[]`, oldest first: `request_id`, `worktree` (the `Worktree` message), `agent_id`,
  `agent_name`, `lost_files[]` (uncommitted, sorted), `loses_unmerged_commits`, `requested_at_unix_milli`.
- `AnswerRemovalRequest({request_id, approved})` → `{}`; NotFound "removal request no longer waits" when it is over.

**`RemoveWorktree`, called by an agent** (`cajex_remove_worktree` {worktree_id, discard_uncommitted} → {removed}, and
`cajex worktree remove <id> [--force]`): blocks until answered. Refusals, before asking:
- other Project or unknown: PermissionDenied, the existing "this action is for the Developer only, or for an agent on itself
  and the agents it started".
- `worktree is in use by an agent: <names>`; `worktree has uncommitted changes: <files>`; `the Developer is already asked about this worktree`.

After asking: `the Developer refused to remove the worktree` (PermissionDenied); `the Developer did not answer in time`,
`the worktree changed since the Developer was asked; ask again` (FailedPrecondition).

**`MergeWorktree` with `remove`, called by an agent** (`cajex_merge_worktree` {remove: true}, `cajex worktree merge --remove`):
merges at once, then asks. Not removed: an error `merged but the worktree could not be removed: <commit>` followed by the
reason. A conflict asks nothing. Only for the agent's own team, as before.

**Window:** a pop-up titled `Remove worktree?`; keys `y` remove, `n` refuse, `esc` later. Top bar: `! 1 worktree removal waits`.
Command palette: `Answer worktree removal`. The window looks once per refresh.
What is lost stands first; a long name is cut with "…" (one row, the folder three), so the losses always show.

## 4. Traceability
US-01…04: Go tests of the use case and handler, and acceptance tests over MCP, command line and Connect-RPC. "Nobody answers"
is a unit test with a fake clock. US-05: window tests and one acceptance test with a real terminal.
