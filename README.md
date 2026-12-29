# Cajex

Cajex runs a team of AI coding agents on your machine. A local daemon starts the agents, gives each one its own git
worktree and terminal, and keeps every project fenced off from the others. You watch, steer, review and merge their
work from one terminal UI.

![Claude Code leads three Antigravity agents in the Cajex terminal UI: they work in parallel while terminals are opened in tabs and splits, then their diffs are reviewed and merged](docs/demo.gif)

*A real session: Claude Code leads three Antigravity agents. Waiting times are sped up, as marked.*

- **Your choice of agent:** Claude Code, Codex, OpenCode, Junie or Antigravity, picked per agent.
- **Isolated work:** register any folder as a project (one repository or several). Each agent can work in its own
  `git worktree`, outside your repositories, and its changes are merged back as one change.
- **Agent teams:** agents spawn teammates, message each other and report results, always inside their own project.
- **One terminal UI:** watch every agent live, type into any of them, open shells, review diffs and merge.
- **Agents keep running:** they live in the daemon, so closing the UI does not stop them.
- **Guardrails:** a per-project agent limit with a queue, a spawn depth limit, a message rate limit, and a kill switch
  that freezes a project's agents together with everything they started.

## Install

You need:

- **Go 1.27 or newer** (see [go.mod](go.mod)) and **git**. macOS is the primary platform; Linux is supported.
- **At least one supported Agent Program**, installed on your `PATH` and signed in: `claude`, `codex`, `opencode`,
  `junie` or `agy`.

```bash
go install github.com/CodeMachine0121/cajex/cmd/cajex@latest   # or pin a release: …/cmd/cajex@v1.0.0
cajex version                                                  # prints the installed release, e.g. "cajex v1.0.0"
```

`go install` puts `cajex` in `$(go env GOBIN)`, or `$(go env GOPATH)/bin` when `GOBIN` is not set. That folder must be on
your `PATH`.

## Use

```bash
cajex tui
```

This opens the terminal UI and starts the daemon in the background if it is not running yet.

1. **Add a project:** press `ctrl+p`, choose "+ Add project" and give a folder: a repository, or a folder that holds
   several.
2. **Start an agent:** on the Agents page, press `s`, pick the Agent Program (`↑↓`) and its Permission Level (`←→`),
   then confirm the folder it starts in (the project folder by default) and any extra options.
3. **Give it a task and let it build a team:** press `enter` to type into the agent (`ctrl+g` comes back). It can
   spawn teammates (each in its own worktree by default), message them and wait for their reports; they show up as
   new tiles.
4. **Review and merge:** press `d` on an agent, or open the Review page with `alt+3`, to read its diff and mark files
   viewed. Merge its worktree with `ctrl+k` → "Merge worktree" (or `cajex worktree merge <worktree-id>`).
5. **Stop:** press `x` to stop an agent, or `f` to freeze a whole project. Quit the UI with `q`; the agents keep
   running. `cajex daemon stop` stops everything.

Common commands:

```bash
cajex project add ~/code/shop --name shop     # register a folder as a project
cajex agent start --project shop --directory ~/code/shop --board login -- codex
cajex agent list --project shop               # a project's id or name
cajex attach <agent-id>                       # your terminal on one agent; detach with ctrl+]
cajex freeze --all                            # kill switch; cajex thaw --all resumes
cajex daemon stop
```

## Documentation

- [Command reference](docs/cli.md): every command, the daemon settings, and a full walk through the command line
- [Agent Programs](docs/agent-programs.md): program settings, models, Permission Levels and known limits
- [TUI key bindings](docs/tui.md)
- [Architecture](docs/architecture.md)
- [Development](docs/development.md): building, testing and contributing
- [Product spec](docs/spec.html), [tech stack and design](docs/tech-stack.md), [progress](docs/progress.md)

## License

See [LICENSE](LICENSE).
