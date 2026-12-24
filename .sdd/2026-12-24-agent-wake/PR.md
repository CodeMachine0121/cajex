# feat: wake idle agents when something arrives for them

## Risk: High

- Sensitive paths: `internal/orchestrator/**`, `internal/agent/**`, `internal/daemon/**`, `cmd/cajex/daemon.go`; more than 800 changed lines, most of them tests.
- Public interface: new procedures and fields in the agent, agent program and orchestrator protos (additive), new `kind` and `reply_to` on `cajex_send_message`.
- Data schema: two new columns on the messages, added by `AutoMigrate`.
- **Codex was never tried with a real installation**, and Codex agents now start in a new way (below).
- After the reviewed commit `d0d4a5d` production code only had names changed: the wake state of an agent (`51f108c`) and `wakesRecipient` of a message with its new, not yet released column. The owner asked to ship it without another review round.
- Owners required: none found (no code-owners file, so no sensitive path has an owner rule).

## Summary

An idle agent now starts working by itself when a request, a reply to its request, a result report or a quiet notice
arrives. Nobody has to press a key in its terminal, and no agent has to poll. It works for Claude Code, Antigravity,
Codex and OpenCode, mixed in one team; Junie agents are not woken.

- An agent that works or waits for the Developer's permission is never disturbed: it sees what arrived when it is done. Text the Developer has half typed stays as it is.
- Waking is only a nudge. The content is handed out, and marked read, when the turn begins, so a failed wake loses nothing.
- An agent that does not begin is tried three times; then it shows as `cannot be woken` and its Parent Agent is told once.
- Messages are requests, replies (`reply_to`) or notes (`kind: note`). A note and a reply to a reply wake nobody, so a conversation ends by itself.
- **Behavior change:** each Codex agent runs on an app-server of its own instead of the shared background one.
- **Behavior change:** the text of a message is shown indented below its heading, so it cannot pass for another message.
- Prepares the v1.6.0 release (`docs/progress.md`; the version itself is the tag, set after the merge).

Spec: `.sdd/2026-12-24-agent-wake/`.

## Testing

At `1c4728b` on macOS; only documents and a fix of the test harness for Linux (`text file busy`) follow it:

- `go build ./...`, `go vet ./...`, `golangci-lint run`: clean. `go test ./...`: pass.
- `go test -tags acceptance ./test/acceptance/`: 189 of 189 test functions pass, 0 skipped (run as six parallel parts). All 34 acceptance scenarios and 13 further cases are among them.
- Spec conformance: 0 violations in 58 clauses; two have right code but no test of their own, one is tested weakly (`CONTRACT.md`).
- Independent review by another model (Claude Opus 5.5): PASS in round 2; 1 Important and 5 security findings, all fixed.
- Tried by hand: waking works with real Claude Code, Antigravity and OpenCode, each on its own.
- **Not tried:** a real Codex; a team of several real programs from start to end (the tests use stand-ins).

## How to revert

`cajex daemon start --agent-wake off` (or `CAJEX_AGENT_WAKE=off`) turns waking off without a new build. To take the code
out, revert the commits of this branch; the two new columns are additive and may stay.

## Where to look first

1. `internal/orchestrator/agent_wake_usecase.go`, `Deliver` and `HandOut` — a message is stored, seen and marked read exactly once under the agent's lock.
2. `cmd/cajex/codex_host.go` — the private Codex app-server: started, given its permission settings and ended with its agent.
3. `internal/infrastructure/agentwake/antigravity/antigravity_wake_proxy.go` — the agent's local access token is neither logged nor stored.

## Known issues

- Freezing a Project does not stop OpenCode 2.x's second process, so a frozen OpenCode agent goes on working (older than this change).
- A hand-out OpenCode refuses early in a long run may cause a false "cannot be woken" notice.
- A prompt typed within the two seconds a wake waits leaves the agent without a waiting command until its next turn.
- An agent's name may look like part of a message heading; the real id still follows it.

All are scheduled in `docs/progress.md`.
