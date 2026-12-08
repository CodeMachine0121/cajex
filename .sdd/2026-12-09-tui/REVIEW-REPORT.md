# Review Report — Terminal UI (F8)

Rules: .sdd/REVIEW.md (last updated 2026-12-09)
Design: .sdd/2026-12-09-tui/ARCH.md (DESIGN.md for keys/layout)
Base branch: main (`origin/main`)

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes relative to the author (this session wrote no code);
  note it ran `/contract` first in the same session, so it had read PRD.md before this pass
- Reviewed: `9fae2f4..76af083` · working tree clean
- Files reviewed: 23 (ignored: 10 — `go.sum`, `.sdd/**`)
- Scanners: none installed (built-in secret checks on added lines ran: 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner (`gosec`, `govulncheck`) available; 0 outside-diff candidates. Unit tests
  re-run with `-race` (ok) and the TUI acceptance suite re-run (ok) as corroboration
- Actively exploited (KEV), anywhere in the repo: none reported

### Fail-condition check (`.sdd/REVIEW.md`)

| Condition | Result |
|---|---|
| Listener other than owner-only UDS | Not touched — TUI is a client (`uds.NewHTTPClient`), cmd/cajex/tui.go:40 |
| Home/socket permissions | Not touched |
| Agent-facing project from caller | Not applicable (no agent-facing entry point added) |
| Worktree escape | Not applicable |
| Shell/git built by string concatenation | None — `exec.Command(path, "attach", id)` / `"worktree", "merge", id` as argv (tui/cajex_command_proxy.go:23, 29); program split with `strings.Fields`, no shell (tui/delivery.go:385-390) |
| Dependency direction | `tui/` imports only `gen/...`, connect, charm libs, stdlib; `internal/` untouched |
| Static factories / fakes | Mocks embed `mock.Mock` and only call `m.Called` (tui/repository_mock.go, tui/daemon_proxy_test.go:25-86) |
| Hand-written SQL / DDL | None |
| Float money | Not applicable |
| Secrets in logs/errors | None |
| Subprocess / socket left behind | Stream cancelled on quit (tui/delivery.go:490-493); acceptance agents registered with `stopOnCleanup`; teatest program quit in `t.Cleanup` |

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Nit | contract AC-11 | tui/daemon_proxy.go:69-74 (same rule repeated at tui/domain.go:104-109) | Two agents started within the same millisecond ("first" then "second"): the Daemon returns them `created_at ASC`, but the proxy re-sorts by millisecond then by random agent id, so "second" can be listed above "first" — breaks "oldest first". Fix: keep the Daemon's order on equal milliseconds (stable sort on the timestamp only, drop the id tie-break) | open |
| R1-2 | Nit | | tui/delivery.go:160-180 with tui/domain.go:45-46, 177 | A refresh for project alpha is in flight; the Developer presses `j` on the rail to select beta. `MoveProject` clears the worktrees, but the in-flight snapshot (worktrees of alpha's repository) is then applied under beta, so beta's middle column lists alpha's worktrees until the queued refresh returns; `m` in that window would merge alpha's worktree. Window is one local round-trip, so practically hard to hit. Fix: tag the snapshot with the repository path it was asked for and drop worktrees that do not match the selected project | open |
| R1-3 | Nit | | tui/delivery.go:318-321 | DESIGN §3 binds `enter` (attach) and `m` (merge) to the middle column; the handler runs them with the rail focused too. With the rail focused and attach enabled, pressing `enter` on a project attaches to that project's first agent | open |

No Important findings. No security findings.

### Spec gaps

- The PRD does not say how agents started at the same moment are ordered; "oldest first" should be defined as the
  Daemon's creation order (R1-1).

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
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed
- Pre-existing recorded: 0
- Note: the contract matrix (CONTRACT.md) records AC-11 as a violation (same root cause as R1-1); the feature gate
  stays open until that is fixed or a human accepts it
