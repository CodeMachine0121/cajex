# Cajex

[![CI](https://github.com/CodeMachine0121/cajex/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/CodeMachine0121/cajex/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**Run a team of AI coding agents on your machine, and watch, steer, review and merge their work from one terminal UI.**

![Claude Code leads three Antigravity agents in the Cajex terminal UI: they work in parallel while terminals are opened in tabs and splits, then their diffs are reviewed and merged](docs/demo.gif)

*A real session: Claude Code leads three Antigravity agents. Waiting times are sped up, as marked.*

[Quick start](#quick-start) · [Everyday keys](#everyday-keys) · [Command line](#command-line) · [Documentation](#documentation)

## Why Cajex

- **Mix your agents.** Pick Claude Code, Codex, OpenCode, Junie or Antigravity for each agent.
- **Keep their work apart.** An agent can work in its own `git worktree`, outside your repositories. You merge its
  changes back as one change.
- **Let them team up.** Agents spawn teammates, message each other and report results, always inside their own project.
- **See everything in one place.** Watch every agent live, type into any of them, open shells and review diffs.
- **Close the UI, keep the work.** Agents live in a local daemon, so they keep running when you quit the UI.
- **Stay in control.** Limit how many agents run and how deep teams grow, or freeze a whole project with one key.

## Quick start

### 1. Install

You need **git**, **Go 1.27 or newer**, and at least one [supported agent](#supported-agents) that is installed and
signed in. macOS is the primary platform; Linux is supported.

```bash
go install github.com/CodeMachine0121/cajex/cmd/cajex@latest
cajex version
```

<details>
<summary><code>cajex: command not found</code>?</summary>

`go install` puts `cajex` in `$(go env GOBIN)`, or in `$(go env GOPATH)/bin` when `GOBIN` is not set. Add that folder to
your `PATH`.

</details>

### 2. Open the UI

```bash
cajex tui
```

This also starts the daemon when it is not running yet.

### 3. Run your first agent

1. **Add a project:** press `ctrl+p`, choose "+ Add project" and give a folder. It can be one repository, or a folder
   that holds several.
2. **Start an agent:** press `s`, then pick the agent program and its permission level.
3. **Give it a task:** press `enter` and type. Ask it to spawn teammates if the task is big; they show up as new tiles.
   Press `ctrl+g` to come back to Cajex.
4. **Review its changes:** press `d` to read the diff.
5. **Merge:** press `ctrl+k` and choose "Merge worktree".

## Supported agents

| Agent | Command on your `PATH` |
|---|---|
| Claude Code | `claude` |
| Codex | `codex` |
| OpenCode | `opencode` |
| Junie | `junie` |
| Antigravity | `agy` |

Models, permission levels and known limits of each one are in [Agent Programs](docs/agent-programs.md).

## Everyday keys

On a Mac, `alt` is the `opt` key. Press `?` in the UI for every key of the current page.

| Where | Key | Action |
|---|---|---|
| Everywhere | `alt+1` / `alt+2` / `alt+3` | Agents / Terminals / Review page |
| | `alt+0` | Find an agent |
| | `ctrl+k` | Command palette |
| | `q` | Quit the UI; agents keep running |
| Agents | `s` / `x` | Start / stop an agent |
| | `enter` / `ctrl+g` | Type into an agent / come back |
| | `d` | Review its changes |
| | `f` | Freeze or thaw the project |
| Terminals | `ctrl+t` | New terminal |
| | `v` / `s` | Split side by side / stacked |
| | `[` / `]` | Previous / next tab |

The full list is in [TUI key bindings](docs/tui.md).

## Command line

You can also work from your shell, without the UI:

```bash
# Register a folder as a project
cajex project add ~/code/shop --name shop

# Start an agent, then list the project's agents
cajex agent start --project shop --directory ~/code/shop --board login -- codex
cajex agent list --project shop

# Put your terminal on one agent (detach with ctrl+])
cajex attach <agent-id>

# Freeze every project, and resume
cajex freeze --all
cajex thaw --all

# Stop the daemon and everything it runs
cajex daemon stop
```

See the [command reference](docs/cli.md) for every command and a full walk-through.

## Documentation

| I want to… | Read |
|---|---|
| Look up a command or a daemon setting | [Command reference](docs/cli.md) |
| Look up a key | [TUI key bindings](docs/tui.md) |
| Set up an agent program | [Agent Programs](docs/agent-programs.md) |
| Understand how Cajex works | [Architecture](docs/architecture.md), [tech stack and design](docs/tech-stack.md) |
| Build, test or contribute | [Development](docs/development.md) |
| See what is planned and done | [Product spec](docs/spec.html), [progress](docs/progress.md) |

## License

[MIT](LICENSE)
