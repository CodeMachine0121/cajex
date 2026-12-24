# Project Overview

**Project:** Cajex
**Bounded Context:** Local multi-project agent orchestration (control plane Daemon + clients)
**Last Updated:** 2026-12-10
**Status:** Current — kept in step with `main` by the agents (owner delegated wording to them)

> Sources: `docs/spec.html` (original vision), `docs/tech-stack.md` (decisions and spec amendments, which win over the
> spec), `docs/progress.md` (what has shipped), `CLAUDE.md` and `.claude/rules/`. Domain terms: `.sdd/UL-MAP.md`.

---

## 1. Vision & Mission

- **Problem Statement:** A developer running several AI coding agents across several repositories has no single place
  that keeps those projects isolated, gives agents conflict-free places to work, lets agents of one project delegate to
  and talk with each other, keeps agents from doing what only the developer should do, and stops them when they run away.
- **Target Users:** One developer (the owner) driving multiple coding agents on one machine. Single user, single
  machine, macOS first, Linux best-effort.
- **Success Metrics:**
  - Cajex is used to develop Cajex itself (reached on 2026-12-09: PRs #14–#21 were built by Cajex agents).
  - Two projects run agents at the same time with zero cross-project reads or messages.
  - A Sub-agent's worktree is ready in under 1 second (spec target 300 ms once copy-on-write caching lands).
  - A runaway agent tree is frozen with one key.
- **Out of Scope (for now):** remote / multi-machine orchestration, multi-user collaboration, Agent Programs other than
  Claude Code, Codex, OpenCode, Junie and Antigravity, installing or signing in to them, hosted services, the desktop
  app, automatic conflict resolution.

---

## 2. Core Tech Stack

| Layer | Technology | Version / Notes |
| :--- | :--- | :--- |
| Frontend | Terminal UI: Bubble Tea v2 + Lip Gloss v2 + Bubbles v2, screens emulated with `charm.land/cvt` | Desktop (Wails v3) deferred |
| Backend | Go Daemon, single binary `cajex` with sub-commands | Go 1.27 |
| API | Connect-RPC + protobuf over an owner-only Unix Domain Socket; MCP over stdio for agents (`cajex mcp`) | buf codegen into `gen/` |
| Database | SQLite via GORM + `github.com/glebarez/sqlite` (pure Go) | `AutoMigrate`; `file::memory:` in acceptance tests |
| Infrastructure | Local machine only | No network listener |
| Key Libraries | `modelcontextprotocol/go-sdk`, `creack/pty`, `charm.land/cvt`, `alecthomas/chroma`, `golang.org/x/sys`, `stretchr/testify` | |
| External Programs | `git` CLI; the Agent Programs Claude Code, Codex, OpenCode, Junie and Antigravity | one proxy each under `internal/infrastructure/agentprogram/` |

---

## 3. Architecture Principles

- **Style:** Modular monolith: one Daemon process owns everything; the Terminal UI, the CLI, `cajex attach` and the
  Bridge (`cajex mcp`) are thin clients.
- **Key Patterns:** Go package-by-feature, consumer-defined interfaces, Repository for SQLite, Proxy for every external
  program or OS facility (`git`, PTY, process tree, files), small cross-feature interfaces implemented by another
  feature's UseCase, composition root in `cmd/cajex/daemon.go`, one `Register(mux, Deps)` per feature.
- **Data Flow:** Client → Connect-RPC over UDS → **Caller Guard** (decides Developer's Call / Agent's Call from the
  peer process tree, refuses Developer actions for agents) → Handler → UseCase → Domain Model → Repository / Proxy.
  Agents → `cajex mcp` stdio Bridge → Daemon with `CAJEX_AGENT_TOKEN` → orchestrator UseCases; the project is taken
  from the token only.

### Module map

| Package | Responsibility |
| :--- | :--- |
| `internal/project` | Register / open / close / unregister Projects on any folder; find a Project's repositories and locate a place in one; Project Context registry; open / close / unregister listeners |
| `internal/worktree` | Create (at a place, by branch, under the Worktree Home), list, merge (squash), diff, remove, garbage-collect worktrees; started / taken-over branches; legacy adoption; Base Branch fallback; in-use refusal |
| `internal/change` | Line-level Changes of a worktree (ranges, kinds, Changed Sections, Changed Words), Viewed Marks |
| `internal/agent` | Agent lifecycle in a PTY, scrollback and watchers (bounded for ended agents), Spawn Queue / Concurrency Cap, freeze and thaw, input and resize, who works in a folder |
| `internal/orchestrator` | Agent tools (the Bridge's fifteen: spawn, look, type, message, report, and the team's worktrees and Boards), Quiet Notices, Agent Token, Agent Workspace, Max Spawn Depth, Message Rate Limit, launch files and hooks, Messages View data |
| `internal/agentprogram` | Supported Agent Programs and their settings; the models and Allowance each reports |
| `internal/authorization` | Caller (Developer / Agent) per request, the Caller Guard in front of every service, and the Agent Subtree an agent may act on |
| `internal/remote` | Opt-in Tailscale remote settings, one-time pairing codes, paired device credential lifecycle (hashed Device Token / Refresh Token), revocation, and the Remote Caller Guard |
| `internal/infrastructure/tailscale` | Embedded Tailscale (`tsnet`) private tailnet listener with persistent owner-only state directory |
| `internal/shell` | The Developer's Terminals: open, list, close, input, resize, watch; end with their Project |
| `internal/attach` | `cajex attach`: raw terminal, Detach Key, window size |
| `internal/health` | Health Check |
| `internal/daemon` | Cajex Home, Guardrail Settings |
| `internal/job` | Background jobs (`WorktreeGarbageCollectionJob`, `QuietNoticeJob`) and the `JobScheduler` |
| `internal/domainerror` | Domain error kinds shared by features, mapped to Connect codes |
| `internal/utilities/rpcerror` | Error interceptor: domain error → Connect code, nothing internal leaks |
| `internal/utilities/terminaltext` | Strips terminal control sequences from text shown to the Developer |
| `internal/infrastructure/sqlite` | GORM repositories and the store |
| `internal/infrastructure/git` | `git` CLI proxies (repository, worktree, changes) and the private change snapshots |
| `internal/infrastructure/pty` | PTY + process-group proxy |
| `internal/infrastructure/process` | Peer process of a socket connection and its lineage (macOS, Linux) |
| `internal/infrastructure/uds` | Owner-only socket, single-instance lock, per-connection context, client |
| `internal/infrastructure/filesystem` | Owner-only private files (token secret, launch files) |
| `internal/infrastructure/terminal` | The Developer's own terminal for `cajex attach` (raw mode, size); the emulated screen of each agent |
| `internal/infrastructure/daemonclient` | Agent session proxy used by `cajex attach` |
| `tui` | Terminal UI frame: pages, top and bottom bars, Project Switcher, Command Palette, start form |
| `tui/agents`, `tui/terminals`, `tui/review` | The three Pages (Agent Tiles and Tile Layout; Terminal tabs; Changes review) |
| `tui/window` | The window's snapshot of the Daemon and the Current Project |
| `tui/screen` | Terminal screens (vt emulator), input delivery, Text Selection |
| `tui/canvas`, `tui/page` | Drawing (colours, geometry) and what every Page shares (key hints, actions, messages) |
| `tui/client` | `DaemonProxy`: the TUI's only Connect client, implementing every page's consumer interfaces |
| `cmd/cajex` | Sub-commands and the composition root |
| `test/acceptance` | Acceptance suite (build tag `acceptance`) |
| `tools/singleuse` | Check run in CI: a private function or method used in one place only fails |

---

## 4. Development Conventions

- **Naming:** `.claude/rules/naming.md` with the overrides in `.claude/rules/architecture/go-package-by-feature.md`;
  domain words from `.sdd/UL-MAP.md` only.
- **Process:** two tiers (see `CLAUDE.md`): Tier 1 small fixes by one agent; Tier 2 full SDD feature folders.
  Run book: `.sdd/PLAYBOOK.md`.
- **Branching Strategy:** Trunk-based. One short-lived branch per change (`cajex/<slug>` when cut by a Cajex spawn),
  in its own git worktree; one pull request; once CI is green `main` is fast-forwarded to the branch with every commit
  kept (never squashed, never `gh pr merge`); remote branch deleted after the merge.
- **Testing Requirements:** Unit tests next to code (testify, table-driven, mock only interfaces); acceptance tests in
  `test/acceptance/` behind the `acceptance` build tag, one test per PRD scenario, real Daemon + in-memory SQLite +
  temp git repo.
- **Code Review Rules:** `.sdd/REVIEW.md`. Tier 2 passes `/contract`, `/review` (different model than the author) and
  the acceptance suite on the same HEAD; max 3 fix rounds, then `BLOCKED`.
- **CI:** `.github/workflows/ci.yml` on every pull request and on `main`, on Linux (macOS checked locally before shipping): build, vet, `golangci-lint`
  (`.golangci.yml`), private functions used in one place only (`tools/singleuse`), unit tests with the race detector, the acceptance suite and `govulncheck`. A merge waits for it.
- **Commits:** English Conventional Commits with a body (what and why); author and committer `CodeMachine0121`.

---

## 5. Non-Negotiables & Constraints

- **Performance SLAs:** Daemon API calls answer within 50 ms locally (design target, not measured in CI); agent output
  reaches the Terminal UI with no perceptible lag.
- **Security Requirements:**
  - Project isolation is enforced by the Daemon, never by client cooperation: every agent request is routed by the
    project inside its signed Agent Token; no agent API accepts a target project from the caller.
  - The Daemon listens on a Unix Domain Socket with owner-only permissions by default; optional remote access is opt-in (`--tailscale on`) via an embedded Tailscale (`tsnet`) node strictly inside the private tailnet, never on a public TCP port, and requires a paired Device Token for every protected RPC.
  - **Agents are not the Developer:** a request from inside an Agent's Work (or carrying an Agent Token) may use the
    agent tools, the Health Check and the Subtree Actions on its own Agent Subtree (stop / watch / type into its
    Sub-agents; merge, remove, diff, review the worktrees cut for them); every other action is refused "for the
    Developer only", and a target outside the subtree is refused as Outside Reach. A program the Daemon runs gets only
    the agent tools and the Health Check.
  - An Agent Token is accepted only while its agent has not exited and only for its own agent; 7 days is the outer limit.
  - Agents work only in their Agent Workspace (own worktree, a shared worktree of the same project, or the project folder).
  - Text from agents, shells and repositories is stripped of terminal control sequences before it reaches the
    Developer's terminal; spawned agents get their task after `--`.
  - Guardrails: Max Spawn Depth 2, Concurrency Cap 24 live agents per project, Message Rate Limit 20 per minute per
    project, kill switch freezes one or all projects.
- **Operational Constraints:** Runs on the developer's machine; no network services beyond what agents use themselves.
  Agents run as the developer's OS user: a program written on purpose to leave its agent's process tree and call
  without a token passes as the Developer (accepted limit, `.sdd/2026-12-09-agent-authorization/PRD.md`).
- **Known Technical Debt:** none parked. Open follow-ups are listed, with owners, in `docs/progress.md` ("Open
  follow-ups"); each one is scheduled for an agent, not left as "pre-existing".

---

## 6. Glossary Reference

> Domain terms are maintained in `.sdd/UL-MAP.md`; this table is a pointer, the map wins.

| Term | Short Definition |
| :--- | :--- |
| Project | Any registered local folder; its repositories (none, one or many) are found by themselves |
| Project Context | The isolated runtime space of one open Project |
| Agent | One Agent Program running in a Daemon-owned PTY for one Project |
| Root Agent / Sub-agent | Started by the Developer / spawned by another agent of the same Project |
| Spawn Depth | Distance from the Root Agent; capped by Max Spawn Depth (default 2) |
| Agent Workspace | Where a spawned agent works: `new_worktree` (default), `shared_worktree` or `project_folder` |
| Worktree | A git worktree of one Project Repository, kept at `<Worktree Home>/<project>/<repository place>/<branch>` on a started or taken-over branch; cut for one agent, shareable within its Project |
| Agent Token | Signed credential binding an agent to its Project; valid only while the agent has not exited |
| Caller | Who a request comes from: a Developer's Call or an Agent's Call |
| Developer Only | Refusal of a Developer action requested by an Agent's Call |
| Agent Subtree | An agent and every agent it spawned, transitively, with the worktrees cut for them; where its Subtree Actions reach |
| Message / Inbox | Same-project agent notes, pulled from the recipient's Inbox |
| Result Report | A Sub-agent's "task done" declaration with Change Counts, addressed to its Parent Agent |
| Terminal | A shell the Developer opened in Cajex; never an agent |
