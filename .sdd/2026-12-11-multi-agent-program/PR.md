## Summary

Cajex agents can now run five Agent Programs — **Claude Code, Codex, OpenCode, Junie and Antigravity** — and one team
can mix them. Every supported program gets the agent tools; Claude Code, Codex and Antigravity also get Turn Reminders,
while OpenCode and Junie join degraded and are marked `no turn reminder`. A spawner chooses its Sub-agent's program,
model (per-program Allowed Models) and **Permission Level** (`ask_every_time` < `approve_edits` < `auto` <
`approve_everything`), never above the Developer's Highest Permission Level nor its own. The Developer picks a Root
Agent's program and level in a TUI picker that shows which programs are installed. Any other program is refused as an
agent; earlier agents on other programs stay listed as history.

Spec: `.sdd/2026-12-11-multi-agent-program/` (BRIEF, PRD, ARCH, SPIKES, TEST-PLAN, AC-REPORT, CONTRACT,
REVIEW-REPORT). Tier 2.

## Why

Only Claude Code was a full team member, so a review could not run on another vendor's agent, and other programs
stopped at their own folder-trust question with no agent tools.

## What changed

- New feature `internal/agentprogram/`: program kinds with one capability table, Permission Level, per-program
  settings, and `AgentProgramCatalogDomain.Choose` doing every program/model/level check in one call before anything
  is created (after the depth check, which stays first).
- One `IAgentProgramProxy` per program under `internal/infrastructure/agentprogram/<program>/`: flags, owner-only
  launch files, hooks, level mapping, where the task goes, folder trust. Nothing else names a concrete program.
- `cajex_spawn_agent` takes `program` and `permission_level`; team list, agent list and TUI tiles show program, level
  and the degraded mark. New `AgentProgramService.ListAgentPrograms` for the picker.
- `cajex inbox --hook <program>` speaks Claude Code / Codex and Antigravity hook protocols; `cajex mcp` without a
  token serves no tools.
- Test consolidation (owner's request): behaviour tested once at the UseCase; redundant domain/delivery rows removed;
  every security-boundary test kept.

## Breaking

`--spawn-program`, `--spawn-args`, `--spawn-models`, `--claude-folder-trust` and their environment variables are
removed. Use `--default-program`, `--program-path <program>=<place>`, `--program-args <program>=<options>`,
`--program-models <program>=<m1,m2>`, `--highest-permission-level`, `--folder-trust` ([docs/agent-programs.md](../../docs/agent-programs.md)).
With no settings, Claude Code behaves as before.

## Testing

- `go build ./...`, `go vet ./...`, `golangci-lint run` (0 issues), `go test ./...`, `go test -race` on the changed
  packages: pass.
- Acceptance (`-tags acceptance`, `-count=1`): whole suite pass — 844 tests and subtests, 0 failing (AC-REPORT.md).
  Stand-in programs are given as a program's place; every daemon runs with a temporary `HOME` so no test touches a
  real `~/.claude*`, `~/.codex`, `~/.gemini`, `~/.junie` or `~/.config/opencode`.
- Review: 6 rounds by a different model (sonnet; author opus). Important findings I1–I6 and nits N8–N24 resolved;
  last round has no finding. CONTRACT.md: every PRD scenario conforms (Codex runtime marked unverified, accepted).
- **Manual smoke test with the real programs** (owner-approved, isolated Cajex home, reviewed build 4828a82):
  - Antigravity: started without a trust question; bridge got the Agent Token; called `cajex_list_agents` and
    `cajex_send_message`; the `Stop` hook read its unread message (Turn Reminder works); its trusted folder was taken
    back when it stopped.
  - Junie: bridge + token; message sent; its message correctly stayed unread (degraded).
  - OpenCode: started via `--program-path`, `--prompt` submitted the task, bridge started with the token; the tool call
    itself failed only because the owner's default OpenCode model (local 8B, 8192-token context) could not hold the
    request.
  - Codex: not installed — skipped by owner decision.

## Known limits

- **Codex is supported from its documentation and source only** — not run on a real installation.
- **Codex runs with `--dangerously-bypass-hook-trust`**, needed for the per-launch Turn Reminder hooks; in a Cajex
  Codex agent the Developer's own Codex hooks also run without Codex's hook review (docs/progress.md known limits).
- **Antigravity reads agent tools and hooks only from `~/.gemini/config/`**: the Daemon keeps one Cajex entry there
  (inert in the Developer's own `agy` sessions) pointing at the running `cajex` program; a Daemon started from a
  temporary build leaves an entry pointing at that build until the next Daemon start rewrites it.
- OpenCode and Junie are degraded (no Turn Reminder): they see messages only when they read their Inbox.
- Install state is read once at Daemon start; a program installed later needs a restart.

## Risk

**High** — touches Sensitive paths (`internal/orchestrator/**` spawn and launch, agent token handling in launch files,
global settings edits) and ~10k changed lines (prod 3.2k, unit tests 3.7k, acceptance 1.1k, docs 1.7k, generated 0.5k).

## Where to look first

1. `internal/agentprogram/catalog_domain.go` — every program/model/level rule, including the ceiling.
2. `internal/infrastructure/agentprogram/antigravity/agent_program_proxy.go` — global file edits, trust give/take back.
3. `internal/infrastructure/agentprogram/launch/options.go` — options that could loosen a level are dropped.
4. `internal/orchestrator/usecase.go` `SpawnAgent` — check order; nothing created on refusal.

## How to revert

Revert the merge range on `main` (`git revert --no-edit <first>^..<last>`); no schema migration to undo (new columns
are additive). Developers who adopted the new daemon flags go back to the old ones. Cajex entries left in
`~/.gemini/config/` are inert without an Agent Token and can be deleted by hand.

## Follow-ups

- `cajex agent list --project <name>` silently lists nothing; only an id works (pre-existing on `main`) — Tier 1 fix
  scheduled after this merge.
