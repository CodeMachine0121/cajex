# Agent Programs

An agent runs one of five Agent Programs: **Claude Code** (`claude`), **Codex** (`codex`), **OpenCode** (`opencode` /
`opencode-cli`), **Junie** (`junie`) and **Antigravity** (`agy`). Any other program is refused (open a Terminal for a
shell). A program is installed when the Daemon finds it under its usual name on its `PATH` when it starts, or at the
place you give it; a shell alias is not enough. Each agent gets the agent tools; Claude Code, Codex, OpenCode and
Antigravity also get Turn Reminders and are [woken when something arrives](#waking-idle-agents), while Junie agents are
marked `no turn reminder` and see messages only when they read their Inbox.

## Daemon settings

Pass these to `cajex daemon start` (or set the environment variable before the daemon starts).

| Daemon flag | Environment | Default |
|---|---|---|
| `--default-program <program>` | `CAJEX_DEFAULT_PROGRAM` | `claude-code` |
| `--program-path <program>=<place>` (repeatable) | `CAJEX_PROGRAM_PATH_<PROGRAM>` (`_CLAUDE_CODE`, `_CODEX`, ...) | the usual names on `PATH` |
| `--program-arguments <program>=<options>` (repeatable) | `CAJEX_PROGRAM_ARGUMENTS_<PROGRAM>` | none |
| `--program-models <program>=<m1,m2>` (repeatable) | `CAJEX_PROGRAM_MODELS_<PROGRAM>` | none (every model may be named) |
| `--highest-permission-level <level>` | `CAJEX_HIGHEST_PERMISSION_LEVEL` | `auto` |
| `--folder-trust on\|off` | `CAJEX_FOLDER_TRUST` | `on` |
| `--agent-wake on\|off` | `CAJEX_AGENT_WAKE` | `on` |
| `--wake-wait <duration>` | `CAJEX_WAKE_WAIT` | `30s` |

The daemon's other settings (guardrails, worktree home, background jobs) are listed in [cli.md](cli.md#daemon).

## Permission Levels

Permission Levels, lowest first: `ask_every_time`, `approve_edits`, `auto`, `approve_everything`. A spawner picks its
Sub-agent's program, model and level (`cajex_spawn_agent`); the level never exceeds the Highest Permission Level or the
spawner's own. A Root Agent's level is yours to pick (`cajex agent start --permission-level`, or the TUI picker) and
defaults to `auto`. In the TUI picker the level you want follows you from program to program: a program that does not
offer it shows its highest level below it (its lowest when it offers none that low), and the next program that offers
it shows it again.

The level is Cajex's to set: a permission mode or an approve-everything switch in a program's extra options
(`--permission-mode`, `--dangerously-skip-permissions`, Codex `-s`/`-a`/`--yolo`/`--full-auto`, OpenCode `--auto`,
Junie `--brave`, Antigravity `--mode`) is dropped. Only you may start a program by its exact place; a spawner names
programs by name.

## Models and allowance

Cajex keeps no list of models. `cajex_list_programs` (`cajex orchestrator programs`) shows what each installed program
reports itself: its models and how much of its usage limits (its allowance) is left, with the age of the figures.
Reported models are reused for up to an hour and an allowance for up to a minute, unless a fresh look is asked for.

| Program | Models | Allowance |
|---|---|---|
| Claude Code | cannot be listed | the last figure a running Claude Code agent learned, through its status line |
| Codex | listed | unknown |
| OpenCode, Junie | listed | unknown |
| Antigravity | listed | asked for |

A spawner may name any model; with `--program-models` set for a program, only those. A start is never refused over a
model the program did not report or an allowance that is used up: the spawner gets a reminder with its answer instead.

To learn Claude Code's allowance, its agents run Cajex's status line command. It runs your own status line command (from
the folder's or your user settings, which Cajex only reads) with the same input and shows its output unchanged; without
one, nothing is shown. With `--folder-trust off` a folder's own status line is not run: only the one in your user
settings is.

## Agent tools

Every agent finds these tools; a program you start yourself, without an Agent Token, finds none.

| Tool | What it does | Works on |
|---|---|---|
| `cajex_list_programs` | Agent Programs, their models, levels and allowance | the machine |
| `cajex_spawn_agent` | Start a Sub-agent | its project |
| `cajex_list_agents` | List the agents | its project |
| `cajex_get_agent` | Task, state, last report, how long quiet, and the newest output | its project; output only for itself and agents below it |
| `cajex_stop_agent` | Stop an agent, with `with_team` everyone below it too | agents below it |
| `cajex_type_to_agent` | Type a text, and press Enter | agents below it |
| `cajex_send_message`, `cajex_read_inbox`, `cajex_report_result` | Messages and the final report | its project |
| `cajex_diff_worktree`, `cajex_mark_viewed` | Review a worktree's changes and mark files viewed | worktrees of itself and agents below it |
| `cajex_merge_worktree` | Merge a worktree into its base branch, and with `remove` ask to remove it | worktrees of itself and agents below it |
| `cajex_remove_worktree` | Ask you to remove a worktree, with `discard_uncommitted` also one with uncommitted changes | idle worktrees of its project |
| `cajex_list_boards`, `cajex_close_board` | Boards | its project; closing only when every agent on it is itself or below it |

Every worktree removal an agent asks for waits for your answer in the TUI, also one made with `cajex worktree remove`. The
question shows what would be lost. Without an answer within 5 minutes, or when the worktree changed after the question,
nothing is removed. Your own removals ask nothing.

Freezing, the daemon, projects, devices, remote access and rate-limit warnings stay yours: there is no tool for them.

## Waking idle agents

An agent that has ended its turn is woken when something arrives that it has to act on, so nobody needs to poll or to be
told "continue":

| What arrives | Wakes an idle agent |
|---|---|
| a request (every message whose sender says nothing else), a result report, a quiet notice | yes |
| a reply (`reply_to`) | only when it answers a request |
| a note (`kind: note`) | no; it is seen the next time the agent works |

An agent that works, or waits for your permission, is never disturbed: it sees what arrived when its turn ends. Nothing is
typed into its terminal, so a text you have half written stays as it is. A frozen agent is woken after the thaw.

A message counts as read once the agent's turn has begun. When a woken agent does not begin within the Wake Wait
(`--wake-wait`), it is tried again; after three failed tries it is marked `cannot be woken`, its messages stay unread, and
its parent agent is told. The mark goes with its next turn.

| Program | Woken | From version |
|---|---|---|
| Claude Code | yes | 2.1.335 |
| OpenCode | yes | 2.0 |
| Antigravity | yes | any |
| Codex | yes, not yet tried with a real Codex | any |
| Junie | no | |

With `--agent-wake off`, or on a program that is not woken, the sender is told that the message is seen only when the
receiver reads its Inbox.

## Quiet notices

When a Sub-agent that still owes a result report shows an unchanged screen for the Quiet Time (`--quiet-time`, default
two minutes), or ends without reporting, its parent agent gets a quiet notice with the newest output in its inbox: once
per quiet spell. Cajex does not guess why the agent stands still; the parent looks and decides.

## Known limits

- **A status line that keeps changing**, such as one with a clock, changes the agent's screen, so that agent never looks
  quiet.

- **Antigravity** reads its agent tools and hooks only from `~/.gemini/config/`, so the Daemon keeps one entry named
  for Cajex there (your file as it was before Cajex's first change is kept as `*.cajex-backup`); in your own `agy`
  sessions it does nothing. A folder Cajex adds to Antigravity's trusted folders is taken out again when its agent
  ends.
- **Session Reports and Turn Reminders come only from the agent's own program process.** The Daemon takes a hook's
  call only when the nearest process above the hook that runs the same executable is the program the Daemon started.
  A program started through a wrapper script that does not `exec` the program (`--program-path <program>=<script>`)
  runs as a shell, and so does every hook shell beneath it, so its Session Reports and Turn Reminders are refused
  without a word and its agents cannot be resumed. End such a wrapper with `exec <program> "$@"`. Junie's own launcher
  (`~/.local/bin/junie`) stays a `bash` parent of the Junie binary; that works because Junie runs its hooks with
  `/bin/sh -c` and Cajex's hook is one simple command, which `sh` replaces itself with, so no other `bash` (macOS runs
  `/bin/sh` as `bash`) stands between them.
  Two programs run their hooks in a second process of their own: OpenCode in its server, and Codex below Cajex's host.
  Only that direct child counts as the agent's program too; a copy the agent starts itself does not.
- **Junie** gets no Turn Reminders and is not woken: its agents see messages only when they read their Inbox.
- **OpenCode** 2 shows its start screen until the next key press when a session that was never used is woken; the agent
  works all the same. While its Project is frozen, only the OpenCode program itself stands still, as before.
- **Antigravity** tells nobody that you interrupted it. Cajex takes it for idle when you pressed Esc or Ctrl-C and its
  screen then stood still for 2 seconds.
- **Codex** is supported from its documentation and source only: it has not been run on a real installation yet, so
  its Permission Level mapping (`approve_edits` is `-s workspace-write -a on-request` with you as the reviewer, the closest Codex offers), folder
  trust, Turn Reminders, its `SessionStart` Session Report, `codex resume <id>` and waking it are unverified at runtime.
  Every Codex agent runs a server of its own (`codex app-server`) beside its screen, so that its commands stay inside the
  agent; if that server does not start, the agent runs with `--no-daemon` (never on the shared server) and cannot be
  woken. With `--agent-wake off` every Codex agent runs with `--no-daemon`. The server's output, or why there is none, is in
  `<home>/agents/<agent id>/codex-server.log` while the agent lives; a failed wake in `daemon.log` names that file.
