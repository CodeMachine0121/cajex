# Review Report — guardrails

Rules: .sdd/REVIEW.md (last updated 2026-12-09)
Design: ARCH.md
Base branch: main

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — BLOCKED

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes for the code (this session wrote no code); note that
  the same session ran `/contract` first and therefore had read PRD.md, as the agent-team flow prescribes
- Reviewed: `6265555..515b6ea` · working tree dirty only by untracked `.sdd/` files (E2E.md, SECURITY-SCAN.json)
- Files reviewed: 60 (ignored: 10 — `gen/**`, `.sdd/**`)
- Scanners: none installed (no `.sdd/security-scanners.json`); built-in secret checks ran on added lines (0 hits) · KEV data: 2026-12-09
- Ceiling: no SAST / dependency scanner installed (`govulncheck`, `gosec` still recommended); 0 outside-diff candidates.
  Corroboration: `go vet ./...` clean, `go test -race ./...` green; acceptance suite green per AC-REPORT.md
- Actively exploited (KEV), anywhere in the repo: none

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Important | security | cmd/cajex/messages.go:97-98 | An agent (e.g. steered by a prompt injection in the code it reads) calls `cajex_send_message` with a body such as `"\x1b[2K\x1b[1A\x1b[2K"` or an OSC 52 sequence `"\x1b]52;c;<base64>\x07"`. The Developer runs `cajex messages shop`: the body is written raw to their terminal, so it erases the preceding `! rate limit hit` / header lines (hiding what the agent did) or, on terminals with OSC 52 enabled, overwrites the Developer's clipboard. The TUI pane strips exactly these sequences (`tui/dto.go:77-91`, "so it can never repaint the window"); the new CLI path does not. Fix: strip escape/control sequences from body (and names) the same way before printing. | open |
| R1-2 | Nit | | internal/orchestrator/usecase.go:67-77 | Freeze "shop", then a spawn request already in flight (or from a process outside the paused group) reaches `SpawnAgent`: `git worktree add` runs in the frozen project's repository (hooks included) and the worktree + branch are then force-removed, because the frozen check lives in `agents.Start`. PRD §4 orders "project not frozen" before "Worktree created" (CONTRACT BR-1). End state is clean; reconcile PRD vs ARCH §4.3 or check frozen before `worktrees.Create`. | open |
| R1-3 | Nit | | internal/orchestrator/usecase.go:130-136 | Rate limit 3: the store fails on one `messages.Create` → the message is not delivered but `Allow` already counted it, so the project gets one fewer delivery in that minute (PRD §4 says the window counts delivered messages; CONTRACT BR-6). | open |
| R1-4 | Nit | | internal/agent/usecase.go:219-250 | Cap 1, the running agent leaves a background helper holding its terminal and exits: the waiter waits up to two `drainWindow`s (2 s) before `queue.Release` + `startWaiting`, so the queued Sub-agent starts ~2 s after the place freed (NFR-1 says within 1 s; CONTRACT NFR-1). Releasing the place right after `process.Wait()` would decouple admission from output draining. | open |
| R1-5 | Nit | | internal/agent/usecase.go:362-376 | Cap 1: the Developer stops queued "h2" at the same moment the live agent exits. `stopWaiting` reads the record as queued, but `startWaiting` pops h2 first, so `queue.Remove` returns false and Stop returns h2 as running — the stop request is silently dropped and h2 keeps running. | open |
| R1-6 | Nit | | internal/agent/usecase.go:155-163, 254-282 | A queued Sub-agent whose `proxy.Start` fails after `preparer.Prepare` succeeded ends `start_failed`, but `preparer.Release` is never called for it, so `<home>/agents/<id>/` (holding its Agent Token in `mcp.json`) stays on disk for good (RecoverInterrupted only scans active records). Same for the Developer start path, which predates this diff. | open |
| R1-7 | Nit | | internal/agent/usecase.go:89-133, 463-472 | A spawn passes `Start`'s `stopping` check, then `StopAll` drains the queues, then the spawn enqueues: that agent stays recorded as `queued` through shutdown instead of "stopped" (PRD §4 edge case). Recovered as interrupted on next start, so no leak. | open |
| R1-8 | Nit | | internal/orchestrator/domain.go:443-450, internal/agent/usecase.go:362 | `.claude/rules/architecture.md` private-method threshold: `MessageRateDomain.window` and `AgentUseCase.stopWaiting` each have a single public caller and should be inlined. | open |
| R1-9 | Pre-existing | security | internal/orchestrator/message_delivery.go:17-19 (and every user service) | User-facing services (now including `MessageService`) take no credential; the socket is owner-only, but agents run as the same OS user with shell access, so an agent can call `ListMessages` for another project or `FreezeProjects`/`StopAgent` directly over the socket. This is the project's existing trust model (agent-facing isolation is enforced only on the MCP/orchestrator surface), not introduced here; worth a design note before `internal/auth/`. | recorded |

Fail conditions checked explicitly: no new listener (UDS only); no home/socket permission change; agent-facing
requests still take the project from the token (`SpawnAgent`, `SendMessage` use `claims.ProjectID`); `Release` refuses
ids that are not a single path element (`orchestrator/launch.go:58-65`); no shell/SQL string building (GORM chained
query in `message_repository.go`); feature packages import no infrastructure; no `FromXxx`/static model factories;
mocks embed `mock.Mock`; no secrets logged; StopAll resumes frozen groups and ends queued agents, so nothing is left
running on a normal stop.

### Spec gaps

- PRD §4 spawn order vs ARCH §4.3: decide whether the frozen check must precede worktree creation (R1-2 / CONTRACT BR-1).
- PRD §5 status-bar text for several flagged projects is not what the TUI prints (`… and <n> more`); state the intended
  wording (CONTRACT orphans).
- Messages shown to the Developer are agent-controlled text; add a rule that every Developer-facing surface shows them
  inert (no terminal control sequences) — R1-1.

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: BLOCKED (round 1 of max 3)
- Open Important: R1-1
- Security findings, all rounds: 1 found · 0 fixed · 0 dismissed (plus 1 pre-existing recorded)
- Pre-existing recorded: 1
