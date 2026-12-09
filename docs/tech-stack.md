# Cajex — Tech Stack

Product spec: [spec.html](spec.html). This file records the technical decisions that refine it.

## Shape

One Go binary, several sub-commands. The daemon is the product; every UI is a client of it.

| Sub-command | Role |
|---|---|
| `cajex daemon` | Control plane: ProjectContext isolation, worktrees, agent PTYs, MCP orchestration, guardrails |
| `cajex tui` | First UI (Bubble Tea): project rail, agent tree, message stream, low-fidelity PTY preview |
| `cajex attach <agent>` | Full-screen raw attach to one agent's PTY (tmux-attach style) |
| `cajex mcp` | stdio MCP shim launched by each agent; forwards to the daemon over UDS with `CAJEX_AGENT_TOKEN` |

## Decisions

| Concern | Choice | Why |
|---|---|---|
| Language | Go only (spec's "Go / Rust" narrowed) | One toolchain for a solo project |
| Client ↔ daemon | Connect-RPC + protobuf (buf) over Unix Domain Socket | gRPC-compatible, also callable from a TS desktop client later |
| MCP | `github.com/modelcontextprotocol/go-sdk` | Official SDK |
| Agent → MCP | stdio shim (`cajex mcp`) instead of one MCP server per agent | stdio works in Claude Code, Codex CLI, OpenCode; orchestration logic lives once, in the daemon |
| PTY | `github.com/creack/pty`, owned by the daemon, with a scrollback ring buffer | Agents survive client restarts; TUI, attach and desktop read the same stream |
| Git | Shell out to the `git` CLI behind `IWorktreeProxy` | go-git's worktree support is incomplete; CLI behaves exactly like the user's git |
| Dependency cache | Copy-on-write clone (APFS `clonefile`, Linux reflink, plain copy fallback) | Not symlinks: an agent running `npm install` would write into a shared dir and break isolation |
| Persistence | SQLite via GORM + pure-Go driver (`github.com/glebarez/sqlite`), `AutoMigrate` | No cgo; Code First per `.claude/rules/persistence.md`; `file::memory:` for acceptance tests |
| Event bus | In-process channels, one set per ProjectContext | Single machine; the isolation boundary is the ProjectContext struct |
| Agent token | HMAC over `(project_id, agent_id, spawn_depth, exp)` | Router trusts only the token's project_id; no `target_project_id` parameter exists |
| Kill switch | One process group per agent (`Setpgid`), `SIGSTOP` the group | Freezes the agent and everything it spawned |
| TUI | Bubble Tea v2, Lip Gloss, Bubbles; preview via `charmbracelet/x/vt` | De-facto Go TUI stack |
| TUI mouse | The TUI owns the mouse (tabs, wheel) so it selects text itself: drag in an agent tile, a shell or the Review changes; the text is copied on release via OSC 52 (`tea.SetClipboard`). Over a program that asked for mouse reports (vim, …) the press goes to that program; Shift+drag selects anyway | The outer terminal's own drag-to-select stops working once mouse reporting is on. OSC 52 needs terminal support (iTerm2: allow clipboard access; tmux: `set-clipboard on`; macOS Terminal.app has none). Many terminals keep Shift+drag for their own selection, which also works |
| Desktop (Phase 4) | Wails v3 + React + xterm.js + React Flow + Monaco diff | Stays Go-native (no Rust toolchain); re-verify Wails v3 stability before starting |
| Tests | testify; acceptance tests behind `//go:build acceptance` | See `.claude/rules/testing/go-package-by-feature.md` |

## Spec amendments

1. **Message delivery into an agent.** CLI agents have no reliable push input; writing into PTY stdin mid-output corrupts it. Delivery is:
   pull via a `cajex_read_inbox` MCP tool, plus Claude Code hooks (`UserPromptSubmit` / `Stop`) that inject unread messages each turn,
   and a one-line PTY nudge only while the agent is idle.
2. **`.worktrees/`** is added to `.git/info/exclude` automatically so the main repo's `git status` stays clean.
3. **Conflict-Resolver Agent** moves to Phase 4. Until then a merge conflict is handed to the user with an attach window.
4. **TUI cannot embed an agent's full TUI losslessly.** Panes show a low-fidelity preview; Enter switches to `cajex attach`.
5. **A worktree per agent is a choice, not a rule (2026-12-09).** The spec's "1 Agent = 1 Git Worktree" is dropped.
   `cajex_spawn_agent` (and `cajex orchestrator spawn --workspace`) takes `workspace`:
   `new_worktree` (default when omitted; a worktree and branch `cajex/<slug>` of its own, from `base_branch`),
   `shared_worktree` (joins the worktree of `share_with_agent_id`, an agent of the same project; the caller may name itself), or
   `project_folder` (runs in the project folder, no worktree, no branch of its own).
   The default stays `new_worktree` because it is the only choice that keeps agents from overwriting each other and keeps
   existing callers working unchanged. `base_branch` is refused outside `new_worktree` and `share_with_agent_id` outside
   `shared_worktree`, so a caller never silently gets something other than what it asked for.
   Downstream: several agents may link to one worktree (`AgentWorktree` rows share a `WorktreeID`, no schema change);
   `cajex_report_result` counts the whole worktree (sharers included) and reports zero in the project folder or once the
   worktree was removed; a failed spawn removes a worktree only if that spawn cut it, so a shared worktree and the project
   folder are never removed. Stopping or exiting an agent never removes any worktree. The Developer's own agents
   (`cajex agent start --dir`, TUI `s start`) already pick any folder and are unchanged.

## Milestones

| Milestone | Delivers | Done when |
|---|---|---|
| M1 Core Daemon | Multiple ProjectContexts, worktree create/GC, agent in PTY, SQLite, `cajex attach` | Two projects each run agents via CLI without interfering |
| M2 MCP Orchestrator | stdio shim, token, spawn/send/list/report/sync/read_inbox, depth limit, queue, rate limit, kill switch | Claude Code spawns a sub-agent and finishes a task through it |
| M3 TUI | Project rail, agent tree, message stream, preview panes, command palette, merge action | Daily dogfooding |
| M4 Desktop | Wails app: xterm grid, topology graph, diff viewer, Conflict-Resolver | Full spec experience |

Each milestone is split into features that go through the SDD workflow in `CLAUDE.md`
(e.g. M1 → `project-context`, `worktree-lifecycle`, `agent-pty`).
