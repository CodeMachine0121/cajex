# Review Report — orchestrator-mcp

Rules: .sdd/REVIEW.md (last updated 2026-12-09)
Design: .sdd/2026-12-09-orchestrator-mcp/ARCH.md
Base branch: main (origin/main)

Rounds are appended in order. Never edit a past round. Record fixes and dismissals in later rounds and in the
Dismissals table.

---

## Round 1 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (Anthropic), review-agent. Fresh context: **partial**. This session wrote no code in
  the diff. Implementation ran on Sonnet (imple-agent). The same session ran `/contract` first, so it had read
  `PRD.md` and `AC-REPORT.md` before this pass. That is the order the agent-team flow sets, but it is not the strict
  input isolation the review skill asks for.
- Reviewed: `9fae2f4..4401b9b` · working tree clean (only the untracked `CONTRACT.md` from this session)
- Files reviewed: 54 (ignored: 9 under `gen/**`, `go.sum`, `.sdd/**`)
- Scanners: none installed (defaults, no `.sdd/security-scanners.json`). Built-in secret checks on added lines ran
  (0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST, dependency or vulnerability scanner ran (`govulncheck` and `gosec` are still not installed). The
  new dependency `github.com/modelcontextprotocol/go-sdk v1.8.0` was not checked against advisories. 0 outside-diff
  candidates.
- Actively exploited (KEV), anywhere in the repo: none reported (no dependency scanner ran)

### Focus areas checked (no finding)

| Area | What was verified |
|---|---|
| Project isolation via the Agent Token | No orchestrator request message has a project field (`orchestrator.proto`). Every use-case method takes `AgentTokenClaimsVo`. List, inbox and message storage are keyed by `claims.ProjectID` (`usecase.go:86,90,131`). A send to another project's agent is refused before anything is stored (`usecase.go:120-122`). A spawn starts the Sub-agent with `ProjectID = caller.ProjectID` (`domain.go:221`), and the agent use case checks that project is open again (`agent/usecase.go:99-105`). `project.resolve` looks up by ID before display name (`project/usecase.go:141-144`), so a claims ID cannot be taken over by another project's name. |
| Token verification | Shape `v1.<payload>.<sig>`, strict raw base64url, HMAC-SHA256 over version+payload, `hmac.Equal` (constant time), payload must name project and agent, `now >= exp` refused (`domain.go:93-115`). Every failure returns the same `ErrAgentTokenInvalid`. The secret must be at least 32 bytes. The bearer prefix is checked exactly (`delivery.go:73-79`). The token is never logged or put in an error. The unhandled-error log (`rpcerror/interceptor.go:69`) only sees git/store errors. |
| Secret and launch file permissions | `PrivateFileProxy.WriteFile` creates folders 0700, writes to a temp sibling chmodded 0600 before any content, then renames. So the file is never briefly world-readable, a looser existing file is replaced, and a symlink at the destination is replaced, not followed (`private_file_proxy.go:27-53`). An existing secret is re-chmodded to 0600 (`:69`). The token appears only in `mcp.json` (0600) and the agent's environment, never on a command line (`launch.go:44-53`). Launch-time additions are never persisted to the agent record (`agent/domain.go:148-160`). |
| Shell quoting in the hook command | `'` + path with every `'` replaced by `'\''` + `'` (`domain.go:398`) is correct POSIX single-quote escaping and also covers spaces, `$`, backticks and newlines. The JSON is built with `encoding/json` from structs, not concatenated. The MCP server entry runs the program directly, with no shell. |
| git invocations | All through `exec.CommandContext` with argument vectors, never a shell (`git/worktree_proxy.go:33`). The `merge-base` base branch comes from the stored worktree record, and that branch was validated when the worktree was created. |
| SQL | GORM typed API plus parameterised `Where("id IN ?", ids)` / `"read_at IS NULL"`. Tables come from `AutoMigrate`. `TakeUnread` runs in a transaction on a store limited to one connection (`sqlite/store.go:22`), so two readers cannot both receive a message. |
| Dependency direction / model rules | Feature packages import no infrastructure. Connect and MCP types stay in `delivery.go` / `mcp_delivery.go`. Entities carry only fields, ORM tags and `ToDto`. Mocks embed `mock.Mock` and only call `m.Called`. |
| Cleanup on failure | A failed agent start removes the new worktree with a non-cancellable context. A failed link write stops the agent and removes the worktree (`usecase.go:66-80`). |

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Nit | | internal/infrastructure/git/worktree_proxy.go:175-182 | When the worktree has no index file yet (e.g. a checkout created with `--no-checkout`, or an index deleted by hand), the temp index stays a 0-byte file. `git add -A` then fails with `index file smaller than expected` (reproduced), so `ReportResult` fails with an internal error instead of counting. Worktrees created by the worktree feature always have an index, so the current flow does not reach this. Fix: if the real index is missing, remove the empty temp file before `add -A` and let git create it. | open |
| R1-2 | Nit | | internal/infrastructure/sqlite/message_repository.go:39 | Two messages to the same agent with an identical `created_at` are ordered by the random `msg-` id, not by send order. Only reachable when the clock does not advance between two sends (coarse clocks). A monotonic sequence column would make "oldest first" exact. | open |
| R1-3 | Pre-existing | security | internal/agent/delivery.go (StartAgent), cmd/cajex/daemon.go:61-104 | The Agent Token protects only `OrchestratorService`. Any owner process, including an agent of project "shop", can call `AgentService.StartAgent` for project "blog" with a program that prints `$CAJEX_AGENT_TOKEN`, and so obtain a valid "blog" token. It can also read other projects' agent output directly. The diff does not make this worse: before the diff the same caller could already start programs in, and read, any project through the unauthenticated socket. PRD §7 and ARCH §6 accept this for a single-user machine. Recorded so that F6/guard work can bring the other services behind the token or a separate owner credential. | recorded |

No Important findings. No Fail condition in `.sdd/REVIEW.md` is hit.

### Spec gaps

- None from findings. (Note for the owner: per-agent launch files under `<home>/agents/` hold tokens that stay valid
  for 7 days and are never cleaned. ARCH lists this as known debt. A PRD scenario for clean-up or revocation when an
  agent exits would make it tracked work.)

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 1 of max 3)
- Open Important: none
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed (1 pre-existing security item recorded)
- Pre-existing recorded: 1
