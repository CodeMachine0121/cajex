<!-- Title (one line, Conventional Commit style, English):
feat: keep agents to their agent tools and end their tokens with them
-->

## Risk: High

- Touches a Sensitive path — `cmd/cajex/daemon.go`, `internal/infrastructure/uds/server.go`
- More than 800 changed lines — 39 files, +2787 / −65 (800 of them spec documents; 566 acceptance tests)
- Changes a dependency manifest — `go.mod` (`golang.org/x/sys` becomes a direct requirement)
- Owners required: none found (no code-owners file in the repository)
- Warning: the Sensitive paths above have no owner rule, so the platform will not force a human review

## Summary

Before this change the Daemon checked who was calling only on the agent tools. Any agent could reach the socket and
start agents, merge or remove other agents' worktrees, register projects, or freeze projects, skipping every
guardrail. Now the Daemon decides for each request whether it comes from the Developer or from an agent, using the
process that opened the connection: an agent's own process tree, or any program the Daemon itself runs (git and its
hooks), counts as an agent. Agents may use only the agent tools and the Health Check; every other action is refused
with "this action is for the Developer only". An Agent Token is accepted only while its agent's program is running,
and only for its own agent: tokens of stopped, ended or restart-interrupted agents, and a parent's token used by a
Sub-agent, are refused. The Terminal UI, `cajex attach`, Terminals and the Developer's command line keep working
unchanged.

## Changes

| Area | What changed | Lines |
|---|---|---|
| Authorization (new, `internal/authorization`) | Caller (Developer / Agent) per request, allow-list gate in front of every service, `permission_denied` refusal | +571 / −0 |
| Process tree (new, `internal/infrastructure/process`) | Peer pid of a socket connection and its lineage (pid, group, session, ancestors) on macOS and Linux | +317 / −0 |
| Agent Token (`internal/orchestrator`) | `Authenticate` checks the agent's program is still running and that the token belongs to the calling agent | +175 / −31 |
| Agent / Terminal (`internal/agent`, `internal/shell`, `internal/infrastructure/pty`) | Expose live agent and Terminal processes by pid | +261 / −1 |
| Daemon (`cmd/cajex/daemon.go`, `internal/infrastructure/uds`) | Wire the gate around the mux, per-connection context, Daemon leads its own process group | +97 / −32 |
| Acceptance (`test/acceptance/authorization_test.go`) | One test per scenario, real daemon, real agents running `cajex` commands | +566 / −0 |
| Spec (`.sdd/2026-12-09-agent-authorization/`, UL-MAP) | Brief, PRD, architecture, contract, review; new terms Caller, Agent's Work, Developer Only | docs |

## Testing

Run now on the rebased branch (`1bc090c`, on top of `origin/main` `1fb3bf8`):

- `go build ./...` — OK
- `go test ./...` — 24/24 packages passed
- `go test -race ./internal/...` — all packages passed
- `golangci-lint run ./...` — 0 issues
- `go test -tags acceptance ./test/acceptance/...` — passed (197 s); the 24 authorization subtests pass
- Spec conformance: 23/23 acceptance scenarios conform (contract round 3)
- Independent review: 3 rounds, reviewer Opus 5.5 in a separate session. 2 Important found (I-1 git hook run by the
  Daemon for a spawn; I-2 the same hook backgrounding its call), both fixed; 0 dismissed. Nits N-1, N-2 fixed.

## How to revert

No schema or data change, no new configuration. Reverting the merge commit restores the previous behaviour fully.

## Where to look first

1. `internal/authorization/domain.go:26-55` (~30 lines) — the `Classify` order (unknown → agent; agent tree; Daemon
   helper unless inside a Terminal; token header; else Developer) and the service allow-list match. This is the whole
   security decision.
2. `cmd/cajex/daemon.go:185-196` (~12 lines) — the Daemon makes itself a process-group leader (fix for I-2) and
   refuses to start otherwise. Check the session-leader case and the effect on Ctrl-C (Nit N-3 below).
3. `internal/orchestrator/usecase.go:43-60` (~18 lines) — token acceptance: signature/expiry, same agent as the
   calling process tree, agent program still running.

## Known issues (not introduced here)

- **Accepted limit (PRD §7):** agents run as the Developer's OS user. A program written on purpose to leave its
  agent's process tree (new session + orphaning), or a git hook that turns on job control to leave the Daemon's
  process group, and then calls without a token, is treated as the Developer. Closing it needs OS-level separation.
- **Workflow change:** an agent (including a root agent driving other agents) can no longer run Developer commands
  such as `cajex worktree merge|remove` or `cajex agent stop`; the Developer runs them from their own terminal, the
  Terminal UI or a Terminal.
- **Nit N-3:** `cajex daemon` run in the foreground of a non-interactive script no longer receives Ctrl-C from that
  terminal (interactive shells are unaffected; they already give each job its own group).
- **Pre-existing P-1:** `internal/agent` `TestAgentUseCase_QueuedAgentsStartInOrderWhenPlacesFree` is flaky (about
  1 in 25 runs, also on `main`).

🤖 Generated with [Claude Code](https://claude.com/claude-code)
