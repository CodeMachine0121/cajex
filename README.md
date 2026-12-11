# Cajex

Cajex runs a team of AI coding agents on your machine, one project at a time. It gives every agent its own git
worktree and its own terminal, keeps the agents of one project fenced off from every other project, and lets you
watch, type into, freeze, review and merge their work from a single terminal UI.

- **Projects** — register any folder once (one repository, or a folder holding several, e.g. a back end and a front
  end); its repositories are found by themselves and everything an agent does is scoped to its project.
- **Agents** — any command-line agent (or any program) runs in a daemon-owned PTY, so it survives the UI closing.
- **Worktrees** — each agent can work in its own `git worktree` of any repository of the project, on a new or an
  existing branch, kept outside your repositories; review its changes and merge them back as one change.
- **Orchestration** — agents can spawn, list and message other agents of the same project through MCP tools.
- **Guardrails** — a per-project concurrency cap with a queue, spawn depth limits, and a kill switch that freezes
  an agent together with everything it started.

## Architecture

```text
                 ┌──────────────────────────── cajex daemon ────────────────────────────┐
 cajex tui ──┐   │                                                                      │
 cajex CLI ──┼──▶│  Connect-RPC over a Unix domain socket (~/.cajex/cajex.sock)         │
 cajex attach┘   │     │                                                                │
                 │     ▼                                                                │
 agent ─stdio─▶ cajex mcp ──(agent token)──▶ orchestrator: spawn / list / message / report│
                 │     │                                                                │
                 │     ▼                                                                │
                 │  project · agent · worktree · change · shell · guardrails            │
                 │     │            │            │                                      │
                 │  SQLite (GORM)  PTYs       git CLI                                   │
                 └──────────────────────────────────────────────────────────────────────┘
```

- **One binary, several sub-commands.** The daemon is the product; the TUI, the CLI and `attach` are clients. It runs
  in the background, detached from any terminal (`cajex daemon start`, or started by `cajex tui` when none is running),
  logs to `daemon.log` in the Cajex home, and keeps running until `cajex daemon stop`.
- **Connect-RPC over UDS.** Clients talk to the daemon with Connect-RPC (protobuf, see `proto/`) on a Unix domain
  socket in the Cajex home folder (`$CAJEX_HOME`, default `~/.cajex`).
- **MCP bridge.** Each agent launches `cajex mcp` as a stdio MCP server. The bridge forwards its tool calls
  (`cajex_spawn_agent`, `cajex_list_agents`, `cajex_send_message`, `cajex_read_inbox`, `cajex_report_result`) to the
  daemon, authenticated by the `CAJEX_AGENT_TOKEN` the daemon gave that agent. The token pins the agent to its
  project, so an agent can never reach another project.
- **TUI.** A Bubble Tea client with three pages: Agents, Terminals and Review.

Code is organised by feature under `internal/<feature>/`; external resources (SQLite, git, PTYs, the file system)
live behind interfaces in `internal/infrastructure/`. The full design is in [docs/tech-stack.md](docs/tech-stack.md)
and the product spec in [docs/spec.html](docs/spec.html).

## Install / build

Requirements: Go (the version in [go.mod](go.mod)) and `git`. macOS is the primary platform; Linux is supported.

```bash
go install github.com/CodeMachine0121/cajex/cmd/cajex@latest   # or, from a clone:
go build -o cajex ./cmd/cajex
cajex version
```

## Quick start

```bash
# 1. Start the daemon in the background (cajex tui also starts it when none is running).
cajex daemon start            # takes --home, --default-program, --program-path, --program-models, --project-concurrency, ...; logs to ~/.cajex/daemon.log

# 2. Register a folder as a project: a repository, or a folder holding several repositories.
cajex project add ~/code/shop --name shop
cajex project list
cajex project repos shop

# 3. Cut a worktree for an agent to work in (kept under ~/.cajex/worktrees/shop/<branch>).
cajex worktree create ~/code/shop feature-login --branch feature/login
cajex worktree list ~/code/shop

# 4. Start an agent in it; after -- comes the Agent Program (claude-code, codex, opencode, junie, antigravity, a usual
#    name such as agy, or the program's exact place) and its extra options. Nothing after -- is the default program.
cajex agent start --project <project> --dir <worktree-path> --name login --permission-level approve_edits -- codex
cajex agent list --project <project>      # <project>: its id or name
cajex agent logs <agent-id>

# 5. Watch and drive everything from the terminal UI ...
cajex tui
# ... or attach your terminal to one agent (detach with ctrl+]).
cajex attach <agent-id>

# 6. Review and merge the agent's work.
cajex worktree diff <worktree-id>
cajex worktree merge <worktree-id> --remove

# 7. Stop the daemon when you are done (agents and terminals stop first).
cajex daemon stop
```

Every sub-command accepts `--home <folder>` to use a Cajex home other than `$CAJEX_HOME` / `~/.cajex`.
Run `cajex` with no arguments (or `cajex <command>` with no action) for the full usage.

| Command | What it does |
|---|---|
| `cajex daemon start\|stop` | Start the daemon in the background, or stop it gracefully |
| `cajex tui` | Open the terminal UI (starts the daemon when none is running) |
| `cajex project add\|list\|repos\|open\|close\|remove` | Manage registered projects and see their repositories |
| `cajex worktree create\|list\|remove\|merge\|diff\|changes\|viewed` | Manage git worktrees and review their changes |
| `cajex agent start\|list\|stop\|logs` | Manage agents |
| `cajex attach <agent>` | Attach your terminal to an agent |
| `cajex freeze` / `cajex thaw` | Kill switch: pause or resume agents |
| `cajex messages` | List a project's agent messages |
| `cajex mcp` | The stdio MCP bridge an agent launches |
| `cajex inbox` / `cajex orchestrator` | Act as an agent from a shell |

## Agent Programs

An agent runs one of five Agent Programs: **Claude Code** (`claude`), **Codex** (`codex`), **OpenCode** (`opencode` /
`opencode-cli`), **Junie** (`junie`) and **Antigravity** (`agy`). Any other program is refused (open a Terminal for a
shell). A program is installed when the Daemon finds it under its usual name on its `PATH` when it starts, or at the
place you give it; a shell alias is not enough. Each agent gets the agent tools; Claude Code, Codex and Antigravity also
get Turn Reminders, while OpenCode and Junie agents are marked `no turn reminder` and see messages only when they read
their Inbox.

| Daemon flag | Environment | Default |
|---|---|---|
| `--default-program <program>` | `CAJEX_DEFAULT_PROGRAM` | `claude-code` |
| `--program-path <program>=<place>` (repeatable) | `CAJEX_PROGRAM_PATH_<PROGRAM>` (`_CLAUDE_CODE`, `_CODEX`, ...) | the usual names on `PATH` |
| `--program-args <program>=<options>` (repeatable) | `CAJEX_PROGRAM_ARGS_<PROGRAM>` | none |
| `--program-models <program>=<m1,m2>` (repeatable) | `CAJEX_PROGRAM_MODELS_<PROGRAM>` | none (every model choice refused) |
| `--highest-permission-level <level>` | `CAJEX_HIGHEST_PERMISSION_LEVEL` | `auto` |
| `--folder-trust on\|off` | `CAJEX_FOLDER_TRUST` | `on` |

Permission Levels, lowest first: `ask_every_time`, `approve_edits`, `auto`, `approve_everything`. A spawner picks its
Sub-agent's program, model and level (`cajex_spawn_agent`); the level never exceeds the Highest Permission Level or the
spawner's own. A Root Agent's level is yours to pick (`cajex agent start --permission-level`, or the TUI picker) and
defaults to `auto`. Antigravity reads its agent tools and hooks only from `~/.gemini/config/`, so the Daemon keeps one
entry named for Cajex there (your file as it was before Cajex's first change is kept as `*.cajex-backup`); in your own
`agy` sessions it does nothing. A folder Cajex adds to Antigravity's trusted folders is taken out again when its agent
ends. The level is Cajex's to set: a permission mode or an approve-everything switch in a program's extra options
(`--permission-mode`, `--dangerously-skip-permissions`, Codex `-s`/`-a`/`--yolo`/`--full-auto`, OpenCode `--auto`,
Junie `--brave`, Antigravity `--mode`) is dropped. Only you may start a program by its exact place; a spawner names
programs by name.

## Key bindings (TUI)

The bottom line always shows the keys that work where you are; press `?` for the full list of the current page.
On a Mac the page keys read `opt+1-3`.

**Everywhere**

| Key | Action |
|---|---|
| `alt+1` / `alt+2` / `alt+3` | Agents / Terminals / Review page |
| `ctrl+k` | Command palette |
| `ctrl+p` | Switch or add a project |
| `?` | Show keys |
| `q`, `ctrl+c` | Quit |
| `ctrl+g` | While typing into an agent: back to Cajex |
| drag / `shift+drag` | Select and copy text (shift selects over a program that uses the mouse) |

**Agents page**

| Key | Action |
|---|---|
| `s` | Start an agent |
| `enter` | Type into the selected agent |
| `z` | Zoom / restore |
| `x` | Stop the agent |
| `d` | Review its changes |
| `f` / `F` | Freeze the project / freeze all projects |
| `v` | Messages |
| `c` | Clear a rate-limit warning |
| `tab`, `←↑↓→` | Move between the strip and the tiles |

**Terminals page**

| Key | Action |
|---|---|
| `ctrl+t` | New terminal |
| `ctrl+w` | Close terminal |
| `ctrl+←` / `ctrl+→` (or `alt+←` / `alt+→`, macOS Terminal's `option+←` / `option+→`) | Switch tab |

**Review page**

| Key | Action |
|---|---|
| `w` | Pick a worktree |
| `j` / `k`, `g` / `G`, `ctrl+d` / `ctrl+u` | Scroll, top / bottom, half page |
| `n` / `N`, `]` / `[` | Next / previous change, next / previous file |
| `v` | Mark the file viewed |
| `s` | Split / unified |
| `a` / `c` / `u` | Scope: all / committed / uncommitted |
| `i` | Ignore whitespace |
| `/` | Search |
| `tab` | Files ⇄ diff |

## Development

```bash
go build ./...
go vet ./...
golangci-lint run ./...                          # config: .golangci.yml
go test -race ./...                              # unit tests
go test -tags acceptance ./test/acceptance/...   # acceptance tests: real daemon, in-memory SQLite, throwaway git repos
govulncheck ./...
```

CI ([.github/workflows/ci.yml](.github/workflows/ci.yml)) runs all of the above on macOS and Linux for every pull
request and every push to `main`.

Protobuf code in `gen/` is generated with [buf](https://buf.build) from `proto/` (`go generate ./...`).

Features are built with a spec-driven agent workflow: requirements, Gherkin acceptance criteria and architecture
live in `.sdd/<date>-<feature>/`, and the coding rules live in `.claude/rules/`. Start with [CLAUDE.md](CLAUDE.md)
and [.sdd/PLAYBOOK.md](.sdd/PLAYBOOK.md).

## License

See [LICENSE](LICENSE).
