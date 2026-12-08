<!-- Title (one line, Conventional Commit style, English):
feat: add guardrails with spawn depth limit, per-project spawn queue, message rate limit and freeze kill switch
-->

## Risk: High

- Sensitive path touched — `cmd/cajex/daemon.go` (three new guardrail flags, wiring, startup log line)
- More than 800 changed lines — 78 files, +7427 / −168 (of which ~1050 generated code under `gen/`, ~1370 SDD docs, ~1010 acceptance tests)
- Public interface changed (additive proto) — `proto/cajex/agent/v1/agent.proto`, `proto/cajex/orchestrator/v1/orchestrator.proto`
- Owners required: none found (no code-owners file)
- Override: `CONTRACT.md` still lists AC-12, AC-18 and BR-6 as violations. These are low-confidence picks of the
  automated second opinion (0.17 / 0.49 / 0.16); the reviewer re-read each path and found the code produces the oracle,
  the matching acceptance tests pass, and main-agent accepted that reading.

## Summary

Agents can no longer run away. A spawn deeper than the max spawn depth (default 2) is refused before anything is
created and tells the agent to finish the task itself. A project runs at most its concurrency cap of live agents
(default 6); further Sub-agents wait in the project's first-come-first-served Spawn Queue with a visible queue
position and start by themselves when a place frees up (the Developer's own agents never wait). Agents of a project
may send at most the message rate limit per minute (default 20); beyond it messages are refused and the project shows
a rate-limit warning until the Developer clears it. The Developer can freeze one project or all projects (every agent
process group paused, output kept) and thaw them again — from the CLI (`cajex freeze`, `cajex thaw`), the Terminal UI
(`f`, `F`) or the RPC. All limits are daemon options (`--max-spawn-depth`, `--project-concurrency`, `--message-rate`,
or `CAJEX_*` env), 0 meaning no limit. The Terminal UI also gains a messages view (`v`) and `cajex messages` lists a
project's messages and result reports. Agents' launch files are now removed when they end.

## Changes

| Area | What changed | Lines |
|---|---|---|
| Agent runtime (`internal/agent`) | Spawn Queue / admission book, queued and frozen statuses, freeze / thaw, auto-start on exit and thaw, launch-file release | +1448 / −26 |
| Orchestrator (`internal/orchestrator`) | Max spawn depth check, message rate window and warnings, user `MessageService`, MCP outputs show queue status | +925 / −19 |
| Daemon settings (`internal/daemon`) | `GuardrailSettingsDomain` (flag > env > default) | +89 / −1 |
| Infrastructure | SIGSTOP / SIGCONT of the process group, `ListByProject`, `RemoveDirectory`, quiet "record not found" logging, terminal text sanitizer | +185 / −8 |
| CLI (`cmd/cajex`) | `freeze`, `thaw`, `messages`; agent list QUEUE column; daemon flags | +523 / −10 |
| Terminal UI (`tui`) | QUEUE / FROZEN badges, rail marks, messages pane, warning bar, keys `f` `F` `v` `c`, palette actions | +675 / −12 |
| Contracts (`proto`, `gen`) | Additive fields, enum values and RPCs | +1139 / −91 |
| Acceptance tests | One subtest per PRD scenario | +1009 |
| SDD docs | Brief, PRD, ARCH, AC report, contract, review, E2E record, DESIGN §6, UL-MAP terms | +1369 / −1 |

## Testing

- `go test ./... -count=1` on `a40e276`: 1182/1182 test cases passed (20 packages), `go vet ./...` clean, `golangci-lint run` 0 issues
- `go test -tags acceptance ./test/acceptance/... -count=1` on `a40e276`: 377/377 passed (whole suite, all features)
- Spec conformance: 46/64 clauses conform in `CONTRACT.md`; the rest are partial / unclear rows that the reviewer
  rechecked as conforming, plus the overridden low-confidence picks above
- Independent review: 2 rounds, reviewer Opus (implementation by Sonnet); 1 Important found (raw terminal sequences in
  `cajex messages`), 1 fixed, 0 dismissed; 8 Nits fixed in round 1, 1 new Nit open
- Manual: real end-to-end run with Claude Code (Haiku, `--strict-mcp-config`): root spawned a depth-1 Sub-agent that
  wrote and committed a file and reported; the report reached the root through the turn hook; the worktree merged;
  freeze put both Claude processes in state `T`, thaw resumed them; a depth-2 agent was refused at its spawn; the TUI
  froze and thawed. Two real bugs found there were fixed with tests and re-verified (see `.sdd/2026-12-09-guardrails/E2E.md`).

## How to revert

No schema change (agent statuses are stored as strings; no table gains a column). Revert the merge commit. To only loosen the guardrails at runtime, start the daemon with `--max-spawn-depth 0 --project-concurrency 0
--message-rate 0`.

## Where to look first

1. `internal/agent/usecase.go:162-300` (~140 lines) — `launch` / waiter / `startWaiting`: place released right after
   the program ends, launch files removed before the exit is signalled, queued agents started in order; check the lock
   discipline around the queue.
2. `internal/agent/usecase.go:423-470` (~50 lines) — `Freeze` / `Thaw`: every live agent of the project paused or
   resumed under the lock, then the queue moves on thaw.
3. `cmd/cajex/messages.go:85-101` (~15 lines) — the Important fix: agent-written bodies and names pass through
   `terminaltext.TerminalTextSanitizer` before printing.

## Known issues (not introduced here)

- Pre-existing: user-facing services (now including `MessageService`) take no credential beyond the owner-only socket;
  an agent running as the same OS user could call them directly (`internal/orchestrator/message_delivery.go`).
- Open Nit R2-1: after a program ends its place is freed at once, but its status can read `running` for up to ~2 s
  while its output drains; a freeze in that window counts it as frozen before it is recorded exited
  (`internal/agent/usecase.go:236-240`).
- Claude Code asks "trust this folder?" the first time it runs in a repository; a root agent in a never-trusted
  repository waits for that answer (attach to answer).

🤖 Generated with [Claude Code](https://claude.com/claude-code)
