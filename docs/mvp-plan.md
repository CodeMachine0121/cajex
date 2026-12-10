# Cajex — MVP Plan

Stack and spec amendments: [tech-stack.md](tech-stack.md). Product spec: [spec.html](spec.html).

**Status (2026-12-10):** MVP done on 2026-12-09 (PRs #1–#8); the agent-first workspace rounds R1 and R2 done (PRs #9–#12);
later fixes and features (PRs #13 onward) are listed in [progress.md](progress.md). This file is the historical plan;
where it differs from the code, [tech-stack.md](tech-stack.md) and [progress.md](progress.md) are current.

## MVP goal

Inside Cajex, Claude Code spawns sub-agents that work in parallel, each in its own git worktree, and their work merges back
to the parent branch — with two projects running at once and never seeing each other.

**Acceptance of the MVP:** Cajex is used to develop Cajex. From that point on, the deferred list is built with Cajex itself.

## Scope

| In the MVP | Deferred |
|---|---|
| Multi-project isolation (ProjectContext, token bound to a project) | Copy-on-write dependency cache (agents install deps themselves) |
| Worktree create / remove / GC, `.worktrees/` auto-excluded | Automatic WIP checkpoint commits |
| Agent in a PTY, process group, scrollback, `cajex attach` | Conflict-Resolver Agent |
| MCP: spawn, list, send, read_inbox, report | `worktree_sync` (rebase onto parent) |
| Guardrails: max spawn depth, concurrency cap + queue, message rate limit, kill switch | Topology graph, identicons (the command palette shipped with F8) |
| Merge: dry-run; clean → squash, conflict → hand to the user | Codex CLI / OpenCode support (MVP supports Claude Code only) |
| Minimal TUI: project list, agent tree, preview, attach, merge action (replaced by the page-based TUI, PR #9) | Desktop app (Wails) |

## Features and dependencies

```
F0 skeleton ──┬─▶ F1 project-context ──┐
              ├─▶ F2 worktree-lifecycle ┼─▶ F5 orchestrator-mcp ─▶ F6 guardrails ─┐
              ├─▶ F3 agent-runtime ─────┤                                         ├─▶ F8 tui
              └─▶ F4 agent-token ───────┘─▶ F7 merge (needs F2)                    │
                                          └▶ F9 attach-cli (needs F3) ────────────┘
```

| Id | Feature | Content |
|---|---|---|
| F0 | skeleton | Go module, `cmd/cajex` sub-command frame, daemon start/stop on a UDS, Connect-RPC health, GORM + SQLite, **acceptance-test harness** (start daemon, in-memory DB, temp git repo) |
| F1 | project-context | Register / open / list projects; one namespace per project |
| F2 | worktree-lifecycle | Create / remove worktrees via `IWorktreeProxy`, GC, `.git/info/exclude` |
| F3 | agent-runtime | Start an agent in a PTY, process group, scrollback, output stream, stop |
| F4 | agent-token | HMAC token issue / verify |
| F5 | orchestrator-mcp | `cajex mcp` stdio shim; spawn / list / send / read_inbox / report; inbox + hook delivery |
| F6 | guardrails | Depth limit, concurrency queue, rate limit, kill switch |
| F7 | merge | Dry-run merge, squash, conflict hand-off |
| F8 | tui | Minimal Bubble Tea client |
| F9 | attach-cli | `cajex attach` in raw mode |

## Waves

| Wave | Mode | Features | Why |
|---|---|---|---|
| 0 | Sequential, on `main` (done) | F0 | Every feature touches `go.mod`, `main.go`, proto conventions and the AC harness; these must exist before anyone branches |
| 1 | Parallel, 3 worktrees (done) | F1, F2, F3 | Depend on each other only through consumer-side interfaces. F4 moved into F5: it has no public entry point before F5 |
| 2 | Parallel, 3 worktrees (done) | F5, F7 + F9, F8 | Branch from `main` after all of Wave 1 has merged. F8 (TUI) moves up so a usable IDE exists as early as possible; it covers projects, agents, preview, attach and merge; message views arrive with F6 |
| 3 | Sequential (done) | F6 (+ TUI views for messages / freeze) | F6 changes F5's routing |
| Dogfood | Cajex builds Cajex (since PR #14) | Deferred list | Parallelism from here on runs through Cajex's own spawn + worktrees |

At most 3 features in flight per wave: each feature runs a 4-agent team, so 3 features is already 12 agents.

### Rules that keep parallel worktrees mergeable (fixed in F0's ARCH)

1. **One proto package per feature** (`proto/cajex/<feature>/v1/`), never a shared file.
2. **Each feature exposes its own registration function** (e.g. `project.Register(mux, deps)`); `main.go` only calls them, one line each.
3. **Interfaces are defined by the consumer** (per `.claude/rules/architecture/go-package-by-feature.md`), so a feature can code against a mock before its provider merges.

## Execution

- Before each wave, main-agent runs `/clarify` → `/prd` → `/architecture` for **all** of that wave's features, then fans implementation out.
- Each feature runs in its own worktree + branch (`feat/<feature-slug>`) with the agent team from `CLAUDE.md`.
- main-agent opens one PR per feature after `/pr-prep`, squash-merges it once contract, review and AC are green,
  then removes that feature's agents, worktree and branch (local and remote). (Superseded: since #30 nothing is
  squashed; `main` is fast-forwarded to the branch per `.sdd/PLAYBOOK.md` step 7; teams now run as Cajex agents.)
- The next wave branches from the updated `main`.

## Prerequisites

1. `/prd project` → `.sdd/PROJECT.md`, and `/ul-init` → `.sdd/UL-MAP.md`, so every feature's ARCH shares one vocabulary.
2. F0's ARCH fixes the cross-feature conventions: error → Connect code mapping, proto naming, the AC harness API.

## Post-MVP: agent-first workspace (2026-12-09)

The owner rejected the three-column TUI. Agreed design (mock-ups in each feature's `design/` folder):
an **Agents** page of live, self-arranging agent tiles (opens by default), a **Terminals** page of the Developer's own
shells in tabs, and a read-only **Review** page for a worktree's changes. Pages switch with alt+1-3; keys act only on
what has focus; ctrl+g / ctrl+] always leave an agent.

| Wave | Mode | Features | Why |
|---|---|---|---|
| R1 | Parallel, 2 worktrees (done: #9, #10) | `workspace-pages` (page frame + Agents page + key rules + leave-key fix), `diff-content` (Daemon: line-level changes, viewed marks) | Independent: one is the TUI frame, the other is Daemon-only |
| R2 | Parallel, 2 worktrees (done: #11, #12) | `terminals-page`, `review-page` | Both need the page frame; Review also needs `diff-content` |

Briefs: `.sdd/2026-12-09-{workspace-pages,diff-content,terminals-page,review-page}/BRIEF.md`.
