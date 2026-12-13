# Agent Programs

An agent runs one of five Agent Programs: **Claude Code** (`claude`), **Codex** (`codex`), **OpenCode** (`opencode` /
`opencode-cli`), **Junie** (`junie`) and **Antigravity** (`agy`). Any other program is refused (open a Terminal for a
shell). A program is installed when the Daemon finds it under its usual name on its `PATH` when it starts, or at the
place you give it; a shell alias is not enough. Each agent gets the agent tools; Claude Code, Codex and Antigravity also
get Turn Reminders, while OpenCode and Junie agents are marked `no turn reminder` and see messages only when they read
their Inbox.

## Daemon settings

Pass these to `cajex daemon start` (or set the environment variable before the daemon starts).

| Daemon flag | Environment | Default |
|---|---|---|
| `--default-program <program>` | `CAJEX_DEFAULT_PROGRAM` | `claude-code` |
| `--program-path <program>=<place>` (repeatable) | `CAJEX_PROGRAM_PATH_<PROGRAM>` (`_CLAUDE_CODE`, `_CODEX`, ...) | the usual names on `PATH` |
| `--program-args <program>=<options>` (repeatable) | `CAJEX_PROGRAM_ARGS_<PROGRAM>` | none |
| `--program-models <program>=<m1,m2>` (repeatable) | `CAJEX_PROGRAM_MODELS_<PROGRAM>` | none (every model choice refused) |
| `--highest-permission-level <level>` | `CAJEX_HIGHEST_PERMISSION_LEVEL` | `auto` |
| `--folder-trust on\|off` | `CAJEX_FOLDER_TRUST` | `on` |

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

## Known limits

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
- **OpenCode and Junie** get no Turn Reminders: they see messages only when they read their Inbox.
- **Codex** is supported from its documentation and source only: it has not been run on a real installation yet, so
  its Permission Level mapping (`approve_edits` is `-s workspace-write -a on-request`, the closest Codex offers), folder
  trust, Turn Reminders, its `SessionStart` Session Report and `codex resume <id>` are unverified at runtime.
