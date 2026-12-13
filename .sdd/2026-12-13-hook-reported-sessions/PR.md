<!-- Title: feat(agent): resume agents into the conversation their program last reported -->

## Risk: High

- Touches Sensitive paths — `internal/agent/**` (session report use case, hook origin rule), `internal/orchestrator/**`
  (new Agent Token RPC `ReportProgramSession`, inbox hook origin), `internal/infrastructure/process/**` (ancestor
  executables in the peer lineage), `internal/authorization/**` (lineage value object gains ancestor executables)
- More than 800 changed lines — 2,782 insertions / 1,092 deletions outside `gen/`, `go.sum`, `.sdd/` (about 880 of
  them acceptance tests, about 540 deleted lines from Antigravity's conversation discovery)
- Public interface — `proto/cajex/orchestrator/v1/orchestrator.proto` (new RPC, new `hook_protocol` field on
  `ReadInboxRequest`); new CLI sub-command `cajex agent report-session`
- Owners required: none found (no code-owners file in the repository)
- Override (autonomous run): one docs-only commit follows the reviewed head (`0b8c7dc`, `docs/agent-programs.md` and
  the acceptance report wording) — it applies the reviewer's two round-3 Nits; no code changed after review.

## Summary

Every agent's program now tells the Daemon, from a hook Cajex installs with the agent's launch, which conversation
the agent is in — at start and whenever it clears, opens a new one or returns to an old one. A Project resume continues
the conversation each agent last reported, so a Claude Code agent that ran `/clear` is no longer resumed into its old
conversation (reproduced on Claude Code 2.1.346: `/clear` moves to a new session id). Reports carry the agent's own
Agent Token and must come from the agent's own program process, so agents sharing a folder are never confused and a
program run beneath an agent cannot overwrite its conversation. Antigravity's guess from its private conversation list
is removed (Antigravity agents sharing a folder are now resumable), and Codex agents are resumable.

## Changes

| Area | What changed | Lines |
|---|---|---|
| Agent (`internal/agent`) | `RecordProgramSession` (newest `seq` wins, only live agents, a repeated id writes nothing); `ProgramSessionIDVo` format check; hook origin rule `VerifyHookOrigin`; Antigravity discovery loop deleted | +682 / −285 |
| Orchestrator (`internal/orchestrator`, proto) | `ReportProgramSession` RPC with the Agent Token; `ReadInbox` from a hook applies the same origin rule; `FindSession` seam deleted | +249 / −90 |
| Agent Programs (`internal/agentprogram`, `internal/infrastructure/agentprogram`) | Claude Code and Codex `SessionStart` hooks, Antigravity `SessionStart` + turn-start `PreInvocation` session hook, OpenCode `cajex-session.js` plugin; Codex Resumable with `codex resume … <id>` and no inherited `CODEX_THREAD_ID`; Antigravity conversation store reader deleted | +308 / −557 |
| Process lineage (`internal/infrastructure/process`, `internal/authorization`) | Ancestors carry their executable image path | +104 / −7 |
| CLI (`cmd/cajex`) | `cajex agent report-session --hook <claude-code\|codex\|antigravity\|opencode>`: per-program payload parsing, sub-agent / nested-Codex skips, retry up to 5 s at start, never fails the agent | +530 / −25 |
| Acceptance tests (`test/acceptance`) | Session report scenarios; parent feature's Antigravity discovery scenarios replaced | +882 / −123 |
| Docs | progress, command reference, Agent Programs known limits, tech stack, UL-MAP (Session Report) | +20 / −5 |

## Testing

- `go build ./... && go vet ./...` on `0b8c7dc`: clean
- `go test ./...` on `0b8c7dc`: 42 packages ok, 0 failed
- `golangci-lint run` on `0b8c7dc`: 0 issues
- `go test -tags acceptance ./test/acceptance/...` on `0b8c7dc`: 933/933 test results passed
- Spec conformance: 29/29 PRD scenarios conform (contract round 3, no violation, no gap)
- Independent review: 3 rounds, reviewer Claude Code (author Antigravity); 2 Important found (first report lost while
  the agent registers; a program run beneath an agent could overwrite its conversation), 2 fixed, 0 dismissed
- Manual check: Claude Code 2.1.346 in a PTY with a recording `SessionStart` hook — `startup` then `clear` with a new
  session id (the bug this fixes)

## How to revert

Revert the branch's commits (no squash, so `git revert <first>^..<last>`). The only stored change is the existing
`program_session_id` column receiving newer values; no schema change, nothing to migrate back. After a revert, the
Antigravity entry in `~/.gemini/config/hooks.json` keeps the session handler until the next agent launch rewrites the
`cajex` entry; without the sub-command it only prints a usage error to stderr.

## Where to look first

1. `internal/agent/domain.go:318-352` (~35 lines) — the hook origin rule: protocol must be the agent's program, and the
   agent's program must be the nearest same-executable ancestor of the caller; check the "outside an agent's work"
   early return is intended (the Caller Guard already limits such callers).
2. `internal/agent/session_report_usecase.go:12-60` (~50 lines) — `seq` ordering, live-agent check and the single
   record write per changed id.
3. `cmd/cajex/report_session.go:86-115` (~30 lines) — retry window (Unauthenticated / NotFound / FailedPrecondition
   for 5 s) and the stdout rules (Claude Code and Codex print nothing, Antigravity always `{}`).

## Known issues (not introduced here)

- Codex is not installed on the author's machine: its `SessionStart` payload and `codex resume [options] <id>` follow
  its documentation and the reference design; acceptance tests use a stand-in (`docs/agent-programs.md` Known limits).
- A program started through a wrapper script that does not `exec` loses Session Reports and Turn Reminders (documented
  in `docs/agent-programs.md`).
- The start-race retry is pinned by unit tests only; the race cannot be forced from outside the Daemon.
- The OpenCode plugin JavaScript is checked by unit tests of the written file, not run inside a real OpenCode.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
