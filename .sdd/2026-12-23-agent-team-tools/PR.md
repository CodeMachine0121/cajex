## Risk: High

- More than 800 changed lines (about 10,000 added outside `gen/` and `.sdd/`, more than half of them tests).
- Sensitive paths: `internal/orchestrator/**`, `internal/agent/**`, `internal/worktree/**`, `internal/infrastructure/git/**`, `cmd/cajex/daemon.go`, `internal/daemon/**`.
- Public interface: new procedures and fields in the agent, change and orchestrator protos (additive), ten new MCP tools.
- Data schema: two new columns on the viewed marks, added by `AutoMigrate`.
- `golang.org/x/sync` becomes a direct dependency (same version).
- Owners required: none found (no code-owners file, so no sensitive path has an owner rule).

## Summary

An agent can now lead its team through MCP tools alone. It sees which Agent Programs are installed, the models they
report and how much of their allowance is left; it starts a teammate on any program and model, looks at what the
teammate is doing, types to it, stops it, reviews, merges and removes its worktree, and handles Boards. When a teammate
stands still or ends without a report, its parent agent is told once and decides itself what to do.

- An agent acts only on itself and the agents it started. Developer-only actions (freeze, projects, Daemon, remote access) are not offered.
- Cajex keeps no list of models. **Behavior change:** without Allowed Models any model may be named (before, every choice was refused). A list the Developer sets still limits.
- An agent's viewed mark is shown as `viewed by <agent>` and never counts as the Developer's progress.
- The command line offers the same: `cajex orchestrator programs|look|type`, `cajex agent stop --with-team`. `cajex daemon start --quiet-time` sets the time (default 2m, 0 turns the notices off).
- Claude Code tells its allowance only to its status line. Its agents therefore run a Cajex status line command that runs the Developer's own one, shows its output unchanged and reports the allowance. The Developer's settings are only read.

Spec: `.sdd/2026-12-23-agent-team-tools/`.

## Changes

| Area | What changed | Lines |
|---|---|---|
| Agent Programs | Models and allowance per program, reminders, any model name | +821 / −22 |
| Program and terminal adapters | One report proxy per program, status line, screen emulator | +1646 / −9 |
| Agent runtime | Screen, quiet time, typing, stopping a whole team | +1613 / −29 |
| Orchestrator | Ten MCP tools, looking at agents, quiet notices | +2409 / −257 |
| Changes and worktrees | Who viewed a file; a refused removal names the files | +416 / −54 |
| Command line, Daemon, window | New commands, `--quiet-time`, viewed-by note | +776 / −141 |
| Acceptance tests | 100 new results, four existing tests adjusted | +1955 / −12 |

## Testing

At `536eb98` on macOS; only `.sdd/` documents follow it:

- `go build ./...`, `go vet ./...` (also `-tags acceptance`), `golangci-lint run`: clean.
- `go test -race ./...`: pass.
- `go test -tags acceptance ./test/acceptance/...`: 955 of 955 results green, 100 of them new.
- A separate black-box suite, written from the spec only and kept outside the repository: 92 of 92 results green.
- By hand with a real Claude Code 2.1.357, an own Daemon and Cajex Home: the Developer's status line showed as before, the reported allowance matched it, a teammate started on a named model, and typed text was submitted and answered.
- Spec conformance: 86 of 86 clauses conform.
- Independent review: 3 rounds on other models than the author's; 3 Important found (all security), 3 fixed.

Not tried: Codex (not installed); typing into, and the finished screen of, the real Antigravity, Junie and OpenCode; a
program whose allowance is really used up.

## How to revert

Revert the merged range on `main`. The two new columns stay and are ignored; no data is lost, but marks set by agents
then count as the Developer's.

## Where to look first

1. `internal/infrastructure/agentprogram/claudecode/agent_program_proxy.go:108-138` with `settingsfile/file.go:14-42` (~60 lines) — a folder's status line is used only with folder trust on, and only small regular files are read.
2. `internal/agentprogram/report_usecase.go:130-140` with `internal/orchestrator/program_usecase.go:22-42` (~30 lines) — who may report an allowance that every project sees.
3. `internal/agent/screen_domain.go` (163 lines) — the emulator beside each agent's output: a fault in it must never stop the output.

## Known issues

- Pre-existing: an agent can tell from the wording of a refusal whether a project of another name exists (`internal/change/usecase.go:32-44`).
- Pre-existing: a program's own settings in the user's home are read without a size or file type check (`internal/infrastructure/agentprogram/settingsfile/json_file.go:57-62`).
- Open nits: four acceptance checks could be stricter (`agent_team_lead_test.go:142`, `agent_team_observe_test.go:53` and `:334`, `agent_team_harness_test.go:392`).

🤖 Generated with [Claude Code](https://claude.com/claude-code)
