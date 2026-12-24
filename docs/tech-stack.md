# Cajex — Tech Stack

Product spec: [spec.html](spec.html). This file records the technical decisions that refine it; where the two
disagree, this file wins. In particular the spec's Tauri desktop, "Go / Rust" daemon, Project Rail and
"1 Agent = 1 Git Worktree" are superseded below. What has shipped: [progress.md](progress.md).

## Shape

One Go binary, several sub-commands. The daemon is the product; every UI is a client of it.

| Sub-command | Role |
|---|---|
| `cajex daemon start\|stop` | Control plane, detached in the background (own session, log `<home>/daemon.log`), started by `start` or by `cajex tui`, stopped by `stop` (Developer only): ProjectContext isolation, Caller decision, worktrees, agent PTYs, Terminals, MCP orchestration, guardrails |
| `cajex tui` | Terminal UI (Bubble Tea): Agents page (live tiles you type into), Terminals page (the Developer's shells), Review page (a worktree's changes), Project Switcher, Command Palette |
| `cajex attach <agent>` | Full-screen raw attach to one agent's PTY (tmux-attach style) |
| `cajex mcp` | stdio MCP Bridge launched by each agent; forwards the agent tools to the daemon over UDS with `CAJEX_AGENT_TOKEN` |
| `cajex inbox`, `cajex orchestrator …` | Command-line forms of the agent tools, for agents (Agent Token required) |
| `cajex project`, `worktree`, `agent`, `freeze`, `thaw`, `messages` | Developer actions from the Developer's own terminal (refused from inside an agent) |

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
| Output streaming | One watcher channel per client over each agent's (or Terminal's) scrollback; no shared event bus | Single machine; isolation is enforced by scoping every query and every agent-tool call by project id (from the Agent Token for agents) |
| Agent token | HMAC over `(project_id, agent_id, spawn_depth, exp)`; accepted only while its agent is not exited and only for its own agent; 7-day outer limit | Router trusts only the token's project_id; no `target_project_id` parameter exists; a token copied out of an ended agent is dead |
| Caller decision | Peer process of each UDS connection (`SO_PEERCRED` / `LOCAL_PEERPID`) with its group, session and ancestors, matched against the live agents' programs and the Daemon's own process group; agents may use the agent tools, the Health Check and the Subtree Actions on their own Agent Subtree (#25) | A Developer secret file would sit in the Cajex Home every agent can read; process lineage is the one fact an agent cannot copy |
| Kill switch | One process group per agent (`Setpgid`), `SIGSTOP` the group | Freezes the agent and everything it spawned |
| Terminal hang-up | Every program runs in a session of its own (`Setsid`); closing a Terminal sends `SIGHUP` to the shell's group and to every member of its session; the moment a Terminal's shell ends (closed or by itself), what its session still holds gets `SIGHUP` once more, unless something leads that session again (its number reused). Never `SIGKILL` beyond the shell's own group, so `nohup` jobs live on | A terminal that goes away hangs up its whole session; not every shell passes the hang-up on (dash does not). The macOS session lookup used `kern.proc.session`, which lists nothing on current macOS, so before Folder Projects only the shell's own group was reached there; it now lists `kern.proc.all` and keeps the processes whose `getsid` is the session, as Linux does through `/proc`. Agents are not hung up (stop is `SIGTERM` then `SIGKILL` to their group) |
| TUI | Bubble Tea v2, Lip Gloss, Bubbles; screens emulated with `charm.land/cvt` (successor of `charmbracelet/x/vt`, PR #22) | De-facto Go TUI stack |
| TUI mouse | The TUI owns the mouse (tabs, wheel) so it selects text itself: drag in an agent tile, a shell or the Review changes; the text is copied on release via OSC 52 (`tea.SetClipboard`). Over a program that asked for mouse reports (vim, …) the press goes to that program; Shift+drag selects anyway | The outer terminal's own drag-to-select stops working once mouse reporting is on. OSC 52 needs terminal support (iTerm2: allow clipboard access; tmux: `set-clipboard on`; macOS Terminal.app has none). Many terminals keep Shift+drag for their own selection, which also works |
| Desktop (Phase 4) | Wails v3 + React + xterm.js + React Flow + Monaco diff | Stays Go-native (no Rust toolchain); re-verify Wails v3 stability before starting |
| Tests | testify; acceptance tests behind `//go:build acceptance` | See `.claude/rules/testing/go-package-by-feature.md` |

## Spec amendments

1. **Message delivery into an agent (changed 2026-12-24, Agent Wake).** CLI agents have no reliable push input; writing into
   PTY stdin mid-output corrupts it, so nothing is ever typed into an agent to deliver a message. Unread messages are handed
   out by each program's own hooks when a turn starts or is about to end (`cajex inbox --hook`), and by `cajex_read_inbox`.
   An **idle** agent is woken when a request, a reply to its request, a result report or a quiet notice arrives, by its
   program's own way: Claude Code and OpenCode keep `cajex inbox --wait` running, which the Daemon lets go; Antigravity
   through `agy agentapi send-message`; Codex through `codex queue` at a private server (built from the documentation, not
   tried yet). A wake is only a nudge: the content is handed out, and marked read, when the turn begins. Junie is not
   woken. The spec's PTY nudge was not built.
2. **Worktrees live outside the repository (2026-12-10, Folder Projects).** New worktrees are kept under the Worktree
   Home (`--worktree-home`, `CAJEX_WORKTREE_HOME`, default `<Cajex Home>/worktrees`, owner-only) at
   `<project>/<repository place>/<branch>`, so nothing is written inside the user's repositories (the earlier
   `.worktrees/` folder and its `.git/info/exclude` line are no longer made). Worktrees made before stay where they are.
3. **Conflict-Resolver Agent** moves to Phase 4. Until then a merge conflict is handed to the user with an attach window.
4. **The TUI shows agents as live tiles (2026-12-09, PR #9).** Each tile runs a terminal emulator (`charm.land/cvt` since PR #22, before that `charmbracelet/x/vt`) sized to the
   tile, so the agent's own screen is shown in full and the Developer types into it in place (ctrl+g / ctrl+] to leave). The first
   design's low-fidelity preview and the three-column window are gone; `cajex attach` remains for a raw full-screen terminal.
5. **A worktree per agent is a choice, not a rule (2026-12-09).** The spec's "1 Agent = 1 Git Worktree" is dropped.
   `cajex_spawn_agent` (and `cajex orchestrator spawn --workspace`) takes `workspace`:
   `new_worktree` (default when omitted; a worktree of its own, from `base_branch`; since Folder Projects at `place` on
   `branch`, see 9),
   `shared_worktree` (joins the worktree of `share_with_agent_id`, an agent of the same project; the caller may name itself), or
   `project_folder` (runs in the project folder, no worktree, no branch of its own).
   The default stays `new_worktree` because it is the only choice that keeps agents from overwriting each other and keeps
   existing callers working unchanged. `base_branch` is refused outside `new_worktree` and `share_with_agent_id` outside
   `shared_worktree`, so a caller never silently gets something other than what it asked for.
   Downstream: several agents may link to one worktree (`AgentWorktree` rows share a `WorktreeID`, no schema change);
   `cajex_report_result` counts the whole worktree (sharers included) and reports zero in the project folder or once the
   worktree was removed; a failed spawn removes a worktree only if that spawn cut it, so a shared worktree and the project
   folder are never removed. Stopping or exiting an agent never removes any worktree. The Developer's own agents
   (`cajex agent start --directory`, TUI `s start`) already pick any folder and are unchanged.
6. **Agents are not the Developer (2026-12-09, PR #21).** Every agent runs as the Developer's OS user and can reach the socket, so
   the Daemon decides per request whether it comes from an agent (its process tree, a program the Daemon itself runs, or an Agent
   Token) or from the Developer. Agents get only the agent tools and the Health Check; every other action answers "this action is
   for the Developer only". **Amended by PR #25 (2026-12-10):** an agent may stop, see, watch, type into and resize the
   agents it spawned (transitively), and merge, remove, diff and review the worktrees cut for them, so a lead agent can
   wind its own team down; projects, freeze / thaw, Terminals, starting agents through the Developer CLI and anything
   in another project stay Developer-only, and a program the Daemon runs still gets only the agent tools. Accepted limit: a program written on purpose to leave its agent's process tree and call without a
   token passes as the Developer (closing it needs OS-level separation).
7. **A spawner may choose a model, within the Developer's list (2026-12-10).** `cajex_spawn_agent` (and
   `cajex orchestrator spawn --model`) takes an optional `model`; it must be one of the Daemon's Allowed Models
   (`--spawn-models`, default none), else the spawn is refused and nothing is started. The model replaces any
   `--model` in `--spawn-args` for that Sub-agent and is shown in the team list. Program choice stays one per Daemon.
   **Amended by 11 (2026-12-11):** Allowed Models are per Agent Program (`--program-models <program>=<models>`), and
   the program is chosen per spawn too; `--spawn-models` and `--spawn-args` are replaced by `--program-models` and
   `--program-arguments`.
   **Amended by 12 (2026-12-23):** with no Allowed Models set, every model may be named.
8. **Claude Code's folder trust is answered by the Daemon (2026-12-10).** Claude Code asks "do you trust this folder?"
   in every interactive session started in an untrusted folder and has no per-launch option to skip it without also
   skipping every permission check. Before starting Claude Code, the Daemon marks exactly the agent's folder trusted in
   Claude Code's user config (only when neither it nor a folder above it is trusted, and only when the file exists and
   parses), keeping the previous file as `<config>.cajex-backup`. `--claude-folder-trust off` turns it off. A mark is
   permanent, like the Developer's own answer: a later `claude` in the same folder is not asked either.
   **Generalised by 11 (2026-12-11):** `--folder-trust off` replaces `--claude-folder-trust off`. Folder Trust covers every Agent Program that asks — Claude Code as above,
   Antigravity (`trustedWorkspaces` in `~/.gemini/antigravity-cli/settings.json`, same discipline), Codex
   (`-c projects={"<folder>"={trust_level="trusted"}}` for that run only), Junie (`--trust-project`, that run only); the
   switch is now `--folder-trust` / `CAJEX_FOLDER_TRUST`. OpenCode never asks.
9. **A Project is any folder (2026-12-10, Folder Projects).** The spec's "a Project is a repository" is dropped: any
   existing folder can be registered (kept as chosen, links resolved; no Project Folder is, holds or lies inside another),
   and its repositories — none, one or many, at any depth — are found on demand (`cajex project repos`), skipping
   hidden and dependency folders, the Worktree Home and anything inside a repository already found. The collaboration
   boundary stays the Project, so agents in a back end and a front end of one folder work together. A worktree is
   asked for at a place inside the Project (default: where the spawner works) and by branch: a missing branch is
   started, an existing one taken over (a remote-only one becomes a local branch following it), one in use elsewhere
   refused. Cajex deletes only branches it started; Clean-up no longer reclaims branches no worktree owns (#27).
   Accepted costs: a path that reaches a neighbouring repository by
   relative position does not reach it from a worktree; guidance placed above the repositories is not seen in
   worktrees; a folder with no repository has no worktree isolation. Repository search runs on every call with no
   cache (target ≤ 1 s for 10,000 searched folders); the window shows the last list found and searches again every
   30 s.
10. **The Daemon runs in the background (2026-12-11).** The foreground `cajex daemon [flags]` and its Supervisor are
   gone. `cajex daemon start [flags]` validates the flags, starts the Daemon detached (a session of its own, standard
   input from `/dev/null`, output appended to the owner-only `<home>/daemon.log`, rotated to `daemon.log.1` at 10 MiB on
   a start) and returns once the Health Check answers (limit 15 s; an early exit prints the Daemon's own error). A
   running Daemon is reported, never doubled. `cajex tui` does the same when nothing answers, and leaving the TUI leaves
   the Daemon running. `cajex daemon stop` calls `DaemonService.StopDaemon`, a Developer-only RPC (the Caller Guard
   refuses agents), which starts the same graceful stop a terminate signal does, and returns once the process has
   ended (limit 30 s). Signals still stop the Daemon gracefully for service managers.
11. **Five Agent Programs (2026-12-11).** The spec's "agent = Claude Code" is dropped: an agent runs Claude Code, Codex,
   OpenCode, Junie or Antigravity — nothing else (a shell belongs in a Terminal). Program facts (offered Permission
   Levels, Turn Reminders, folder trust, usual names) are one capability table in `internal/agentprogram`; how each
   program is given the agent tools, the hooks, its level, model and task lives in one proxy per program under
   `internal/infrastructure/agentprogram/`. A spawner chooses program, model and Permission Level (ask every time <
   approve edits < auto < approve everything; default auto, never above `--highest-permission-level` nor its own
   level); a Root Agent's level is the Developer's choice. A program is installed when found under its usual name on the
   Daemon's `PATH` or at `--program-path`, decided once at start. Codex is given everything as `-c` overrides and,
   since Agent Wake, runs below `cajex codex-host` with a server of its own; OpenCode and Junie get owner-only launch
   files, and Junie joins degraded, without Turn Reminders; Antigravity reads MCP servers and hooks only from `~/.gemini/config/`, so one idempotent entry
   named for Cajex lives there (harmless without an Agent Token: `cajex mcp` then serves no tool, `cajex inbox --hook`
   says nothing and `cajex agent report-session --hook antigravity` reports nothing, both printing `{}`); the folder it adds to `trustedWorkspaces` is taken out when the agent ends, and every edited global file
   keeps the Developer's content from before Cajex's first change as `*.cajex-backup`. Only the Developer may start a
   program by its exact place; a spawner names programs by name. The level wins over the Developer's extra options:
   each proxy drops the options that set a mode or approve everything. The old `--spawn-program`, `--spawn-args`,
   `--spawn-models` and `--claude-folder-trust` are gone.
12. **Agents run their team with fifteen tools (2026-12-23).** The Bridge offers what an agent could already do on its
   Agent Subtree through the command line (stop, type, diff, mark viewed, merge, remove, close a Board) and two looks:
   at the Agent Programs and at one agent. Cajex passes on the models and Allowance each program reports and keeps no
   list of models; without Allowed Models every model may be named, and an unreported model or a used-up Allowance is a
   reminder, never a refusal. Whether an agent is Quiet is measured on what its screen shows, the same for every
   program, with no list of causes; its Parent Agent gets one Quiet Notice per quiet spell (`--quiet-time`, default
   `2m`). Claude Code tells its Allowance only to its status line command, so its agents run Cajex's, which draws the
   Developer's own first. An agent's Viewed Mark carries its name and never counts as the Developer's.

## Milestones

| Milestone | Delivers | Done when | Status |
|---|---|---|---|
| M1 Core Daemon | Multiple ProjectContexts, worktree create/GC, agent in PTY, SQLite, `cajex attach` | Two projects each run agents via CLI without interfering | Done (PRs #1–#5) |
| M2 MCP Orchestrator | stdio Bridge, token, spawn/send/list/report/read_inbox, depth limit, queue, rate limit, kill switch | Claude Code spawns a sub-agent and finishes a task through it | Done (PRs #6, #8; `worktree_sync` deferred) |
| M3 TUI | Agents / Terminals / Review pages, Project Switcher, command palette, merge action | Daily dogfooding | Done (PRs #7, #9–#16, #19) |
| M4 Desktop | Wails app: xterm grid, topology graph, diff viewer, Conflict-Resolver | Full spec experience | Not started |

Each milestone is split into features that go through the SDD workflow in `CLAUDE.md`
(e.g. M1 → `project-context`, `worktree-lifecycle`, `agent-runtime`). Small fixes skip the feature folder (Tier 1, see `CLAUDE.md`).
