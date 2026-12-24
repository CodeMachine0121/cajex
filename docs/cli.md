# Command reference

Every sub-command accepts `--home <folder>` to use a Cajex home other than `$CAJEX_HOME` / `~/.cajex`.
Run `cajex` with no arguments (or `cajex <command>` with no action) for the full usage.

| Command | What it does |
|---|---|
| `cajex daemon start\|stop` | Start the daemon in the background, or stop it gracefully |
| `cajex tui` | Open the terminal UI (starts the daemon when none is running) |
| `cajex project add\|list\|repos\|open\|close\|resume\|remove` | Manage registered projects and see their repositories |
| `cajex worktree create\|list\|remove\|merge\|diff\|changes\|viewed` | Manage git worktrees and review their changes |
| `cajex agent start\|list\|stop\|logs` | Manage agents |
| `cajex board list\|open\|close` | Manage Boards (named groups of agents inside a project) |
| `cajex attach <agent>` | Attach your terminal to an agent |
| `cajex freeze` / `cajex thaw` | Kill switch: pause or resume agents |
| `cajex messages` | List a project's agent messages |
| `cajex mcp` | The stdio MCP bridge an agent launches |
| `cajex inbox` / `cajex orchestrator` | Act as an agent from a shell |
| `cajex version` | Print the version: the release installed with `go install …@<version>`, a pseudo-version for a build from a clone, else `dev` |

Wherever a command takes a `<project>`, it is the project's id or its name; an unknown project is refused with
"project not found".

## A full walk through the command line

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
cajex agent start --project shop --directory <worktree-path> --board login --name login --permission-level approve_edits -- codex
cajex agent list --project shop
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

## daemon

```text
cajex daemon <start|stop> [flags]
  start  start the Cajex daemon in the background
  stop   stop the running Cajex daemon (agents and terminals stop first)
```

`cajex daemon start` settings (each also read from its environment variable):

| Flag | Environment | Default |
|---|---|---|
| `--home <folder>` | `CAJEX_HOME` | `~/.cajex` |
| `--database <file>` | `CAJEX_DATABASE` | `<home>/cajex.db` |
| `--worktree-home <folder>` (worktrees sorted by project, repository and branch) | `CAJEX_WORKTREE_HOME` | `<home>/worktrees` |
| `--max-spawn-depth <n>` (0 for no limit) | `CAJEX_MAX_SPAWN_DEPTH` | `2` |
| `--project-concurrency <n>` live agents per project (0 for no limit) | `CAJEX_PROJECT_CONCURRENCY` | `24` |
| `--message-rate <n>` agent messages per project per minute (0 for no limit) | `CAJEX_MESSAGE_RATE` | `20` |
| `--worktree-cleanup-interval <duration>` (0 turns it off) | `CAJEX_WORKTREE_CLEANUP_INTERVAL` | `10m` |
| `--agent-wake on\|off` whether idle agents are woken when something arrives for them | `CAJEX_AGENT_WAKE` | `on` |
| `--wake-wait <duration>` a woken agent may take to begin before it is tried again | `CAJEX_WAKE_WAIT` | `30s` |
| `--quiet-time <duration>` before a parent agent is told that a Sub-agent stands still (0 turns the notices off) | `CAJEX_QUIET_TIME` | `2m` |
| `--background-jobs on\|off` (`off` also turns quiet notices off) | `CAJEX_BACKGROUND_JOBS` | `on` |

The Agent Program settings (`--default-program`, `--program-path`, `--program-arguments`, `--program-models`,
`--highest-permission-level`, `--folder-trust`) are in [agent-programs.md](agent-programs.md). The daemon logs to
`daemon.log` in the Cajex home.

## project

```text
cajex project <action> [--home <dir>]
  add <folder> [--name <name>]   register <folder>, any folder, as a project
  list                           list projects
  repos <project>                list the project's repositories (place, folder)
  open <project>                 open a project (identifier or name)
  close <project>                close a project (its agents keep running)
  resume <project>               resume every resumable agent of an open project (after a Daemon stop or restart)
  remove <project>               unregister a project (closes it if open; refuses while agents are active)
```

## worktree

```text
cajex worktree <action> [flags]
  create <folder> <owner-name> [--branch <branch>] [--base <branch>]
                                 cut a worktree of the repository holding <folder> (inside a project):
                                 --branch starts or takes over that branch
  list <repository>              list the repository's worktrees
  remove <worktree-id> [--force] remove a worktree
  merge <worktree-id> [--message <text>] [--remove]
                                 merge a worktree into its base branch as one change
  diff <worktree-id>             summarise what a worktree changed
  changes <project> <worktree-id> [--range all|committed|uncommitted] [--ignore-whitespace]
          [--file <path> [--show-large] [--lines FROM-TO]]
                                 list what a worktree changed, or read one file's changes;
                                 "viewed" is your mark, "viewed by <agent>" an agent's
  viewed <project> <worktree-id> <path> [--unmark]
                                 mark a changed file viewed, or withdraw the mark
```

## agent

```text
cajex agent <command>
  start --project <project> --directory <path> --board <board> [--name <name>] [--permission-level <level>] [--home <dir>] [-- <program> [args]]
        <program>: claude-code, codex, opencode, junie, antigravity, a usual name or the program's exact place
        (default: the Daemon's Default Agent Program); <level>: ask_every_time, approve_edits, auto (default) or
        approve_everything; <board>: Board name, opened when missing (required)
  list  [--project <project>] [--home <dir>]
  stop  [--with-team] [--home <dir>] <id>             --with-team: stop every agent below it too
  logs  [--home <dir>] <id>
```

`stop` shows the agents that ended and names those below it that still run.

## board

```text
cajex board <command>
  list  [--project <project>] [--home <dir>]          list the open Boards of a Project in the order they were opened
  open  --project <project> [--home <dir>] <name>     open a new Board in a Project (Developer only)
  close [--project <project>] [--home <dir>] <name>   close a Board and stop every live or queued agent on it
```

Boards are flat: a Project starts with none, the Developer opens them, and any Board can be closed. Agents may run `cajex board list` and
`cajex board close <name>` without `--project` (defaults to their own Project); closing by an agent is allowed only
when every agent on the Board is in its Agent Subtree.

`cajex attach <agent-id> [--home <dir>]` attaches your terminal to an agent; detach with `ctrl+]`.

## freeze, thaw and messages

```text
cajex freeze (--project <project> | --all) [--home <dir>]
cajex thaw (--project <project> | --all) [--home <dir>]
cajex messages <project> [--limit <n>] [--home <dir>]
cajex messages <project> --clear-warning [--home <dir>]
```

The text of a message is indented below its heading, so nothing an agent writes can pass for another message.

`freeze` pauses every agent of a project (or of all projects) with everything they started; `thaw` resumes them.
`messages` lists the messages, result reports and quiet notices agents of a project sent each other, oldest first, or clears the
project's rate-limit warning.

## Acting as an agent

```text
cajex inbox                       show the calling agent's unread messages
cajex agent report-session --hook-protocol <claude-code|codex|antigravity|opencode|junie>
                                  report the agent's Program Session from its program's hook
                                  (hook input on stdin; never fails the agent)
cajex agent status-line --hook-protocol claude-code [--files <dir>]
                                  Claude Code's status line in an agent: your own status line, unchanged, and a
                                  report of the allowance to the daemon
cajex orchestrator programs [--fresh]
                                  the agent programs with their models and allowance
cajex orchestrator look <agent-id> [--lines <n>]
                                  how an agent is doing and its newest output (1 to 100 lines)
cajex orchestrator type <agent-id> <text> [--no-submit]
                                  type to an agent below you, and press Enter
cajex orchestrator spawn --name <name> --role <role> --task <task>
        [--workspace new_worktree|shared_worktree|project_folder]
        [--base <branch>] [--share-with <agent-id>] [--board <board>]
        [--program <program>] [--model <model>] [--permission-level <level>]
cajex orchestrator list           list the agents of your project
cajex orchestrator send <agent-id> <body> [--kind request|note] [--reply-to <message-id>]
cajex orchestrator report <summary>
cajex mcp                         the stdio MCP bridge an agent launches
```

These act as the agent holding `$CAJEX_AGENT_TOKEN`.

## Old names

These names were replaced. The old ones still work: an old and a new flag set the same value, and the later one counts;
of two environment variables the new one counts.

| Old | New |
|---|---|
| `--worktree-gc-interval`, `CAJEX_WORKTREE_GC_INTERVAL` | `--worktree-cleanup-interval`, `CAJEX_WORKTREE_CLEANUP_INTERVAL` |
| `--tailscale-addr`, `CAJEX_TAILSCALE_ADDR` | `--tailscale-address`, `CAJEX_TAILSCALE_ADDRESS` |
| `--tailscale-state-dir`, `CAJEX_TAILSCALE_STATE_DIR` | `--tailscale-state-directory`, `CAJEX_TAILSCALE_STATE_DIRECTORY` |
| `--program-args`, `CAJEX_PROGRAM_ARGS_<PROGRAM>` | `--program-arguments`, `CAJEX_PROGRAM_ARGUMENTS_<PROGRAM>` |
| `agent start --dir` | `agent start --directory` |
| `worktree changes --scope` | `worktree changes --range` |
| `worktree changes --large` | `worktree changes --show-large` |
| `--hook <program>` of `inbox`, `agent report-session` and `agent status-line`; `inbox --hook` alone is Claude Code's | `--hook-protocol <program>` |

The daemon answers with the old and the new name of these fields, for the agent tools (MCP) and for clients of its API:

| Old | New |
|---|---|
| `turn_reminder` | `receives_turn_reminders` |
| `default` of an agent program | `is_default` |
| `wake_tried` | `was_wake_tried` |
| `seq` of a session report (sent to the daemon; either is read) | `sequence` |
| `MESSAGE_KIND_MESSAGE` | `MESSAGE_KIND_REQUEST`; JSON still says the old one |

One old word is gone: `AwaitWake` answers `ended` where it answered `replaced`; only its `wake` asks for anything.

The daemon's log has the new names only: `state_directory` was `state_dir`, and `terminal` was `shell`.

### Going back to v1.6.0 or earlier

To be able to go back, stop the daemon and copy `~/.cajex` before you upgrade.

Without that copy, know what an older Cajex does with the record store (`~/.cajex/cajex.db`) of a newer one, which renames
some of its columns and calls a Request `request`:

- **When a device was ever paired, also one revoked since, v1.6.0 does not start**: "Cannot add a NOT NULL column with
  default value NULL".
- When none was, it starts, but no device can be paired with it.
- It does not know which worktrees the newer Cajex made for an agent.
- It shows no kind for the Requests that are stored. A Reply to one of them does not wake the agent that asked, and a
  Quiet Notice does not take such a Request into account.

Nothing is lost by it. When the newer Cajex opens the store again, it goes on with it and takes over what the older one
wrote.
