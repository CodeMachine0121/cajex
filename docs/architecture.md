# Architecture

How Cajex is put together. For using Cajex, start with the [README](../README.md).

```text
                 ┌──────────────────────────── cajex daemon ────────────────────────────┐
 cajex tui ──┐   │                                                                      │
 cajex CLI ──┼──▶│  Connect-RPC over a Unix domain socket (~/.cajex/cajex.sock)         │
 cajex attach┘   │     │                                                                │
                 │     ▼                                                                │
 agent ─stdio─▶ cajex mcp ──(agent token)──▶ orchestrator: spawn / look / message / report│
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
  ([fifteen agent tools](agent-programs.md#agent-tools): to spawn, watch, stop and message a team, and to review and merge
  its worktrees and, with the Developer's approval, remove them) to the daemon, authenticated by the `CAJEX_AGENT_TOKEN` the daemon gave that agent. The token pins the agent to its
  project, so an agent can never reach another project.
- **Agents in daemon-owned PTYs.** Every agent runs in a PTY the daemon owns, so it survives the UI closing.
- **TUI.** A Bubble Tea client with three pages: Agents, Terminals and Review ([key bindings](tui.md)).

Code is organised by feature under `internal/<feature>/`; external resources (SQLite, git, PTYs, the file system)
live behind interfaces in `internal/infrastructure/`. The full design is in [tech-stack.md](tech-stack.md) and the
product spec in [spec.html](spec.html).
