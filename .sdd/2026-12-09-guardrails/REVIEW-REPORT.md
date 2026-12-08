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

## Round 2 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes for the code (this session wrote no code)
- Reviewed: `2299481..0cf5f7b` (fix commits 0172292, 5783c14, 501b331, dd749fe; 0cf5f7b is AC-REPORT only) · working
  tree clean apart from untracked `.sdd/` files
- Files reviewed: 15 (ignored: 4 — `.sdd/**`)
- Scanners: none installed; built-in secret checks only (round 1 scan, 0 hits; no new dependency added) · KEV data: 2026-12-09
- Ceiling: no SAST / dependency scanner installed. Corroboration on 0cf5f7b: `go vet ./...` clean,
  `go test -race -count=1 ./...` green, `go test -tags acceptance -count=1 ./test/acceptance/...` green (79 s)
- Actively exploited (KEV), anywhere in the repo: none

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R2-1 | Nit | | internal/agent/usecase.go:236-240 | Cap 2, agent A's program exits; the waiter now frees A's place at once (good for NFR-1) but A stays in `running` with status `running` until the drain ends (≤ 2 s). In that window `ListAgents` shows three running agents in a cap-2 project, and a `freeze` sends SIGSTOP to A's dead group (ESRCH, ignored), records A as `frozen` and counts it in `agent_count`; the waiter then overwrites A as `exited`. Display/count only; no process or file is left behind. | open |

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R1-1 | open (Important, security) | fixed | `cmd/cajex/messages.go:85-101` runs body through `TerminalTextSanitizer.Sanitize` and names/ids through `SanitizeLine` (`internal/utilities/terminaltext/sanitizer.go`: `ansi.Strip` then drops every `unicode.IsControl` rune, which includes C1 such as U+009B). `messages_test.go:122-137` feeds CSI erase, OSC 52, `\r` and a newline in a name and asserts no ESC/CR remain. The TUI now uses the same sanitizer (`tui/dto.go:80-83`), so both Developer-facing surfaces share one rule. |
| R1-2 | open (Nit) | fixed | `orchestrator/usecase.go:60-62` refuses a frozen project via `IsProjectFrozen` before `worktrees.Create`; `usecase_test.go:602` asserts `Create` is not called; a freeze after the check still cleans up. |
| R1-3 | open (Nit) | fixed | `usecase.go:134-141` calls `rate.Withdraw(project, sentAt)` when `messages.Create` fails; `domain_test.go:501`, `usecase_test.go:765`. Residue: a doomed insert briefly holds a slot (concurrent sender could be refused in that instant) — accepted, not reported. |
| R1-4 | open (Nit) | fixed | waiter releases the place and starts the line right after `process.Wait()` (`agent/usecase.go:236-240`); `guardrails_test.go:593`. Side effect recorded as R2-1. |
| R1-5 | open (Nit) | fixed | `Stop` on an agent that left the line at that moment polls (5 ms) until it is live, then stops it, or returns it when its start failed; bounded by the grace period and ctx (`agent/usecase.go:373-389`); `guardrails_test.go:612`. |
| R1-6 | open (Nit) | fixed | `launch` releases the launch files on every error after `Prepare` (deferred on the named `err`; the inner `if err := save(...)` returns explicitly, so the named result is set) — `agent/usecase.go:162-174`; `guardrails_test.go:548`. |
| R1-7 | open (Nit) | fixed | `Start` refuses to enqueue once `stopping` is set (`agent/usecase.go:120-124`); `guardrails_test.go:646`. |
| R1-8 | open (Nit) | fixed | `MessageRateDomain.window` inlined into `Allow`; `stopWaiting` inlined into `Stop`. |
| R1-9 | recorded (Pre-existing) | recorded | unchanged trust model. |
| E2E bug 1 | — | fixed | waiter removes launch files before `close(live.done)` (`agent/usecase.go:262-265`), so `Stop`/`StopAll` return only after the files are gone; `guardrails_test.go:499` covers Stop and StopAll. |
| E2E bug 2 | — | fixed | `sqlite/store.go:19-25` GORM logger at Warn with `IgnoreRecordNotFoundError`; real failures and slow queries still logged (`store_test.go`). Not-found is still returned to callers as `gorm.ErrRecordNotFound`. |

Fail conditions re-checked on the fix diff: `internal/utilities/terminaltext` is a stateless, domain-free text tool (fits
the `utilities/` threshold in code-style.md); `orchestrator` → `agent` import already existed (`agent.ErrProjectFrozen`
is a feature error, not infrastructure); mocks only call `m.Called`; no new listener, SQL string or secret in logs.

### Spec gaps

- none new (round-1 status-bar wording gap closed by 0172292; BR-1 order now matches the PRD).

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 2 of max 3)
- Open Important: none
- Security findings, all rounds: 1 found · 1 fixed · 0 dismissed (plus 1 pre-existing recorded)
- Pre-existing recorded: 1
- Open Nit: R2-1
