# Daemon Runs in the Background — Requirements Brief

## Goal

The Developer never has to keep a terminal open for the Daemon. `cajex tui` starts the Daemon by itself when none is
running for the chosen Cajex Home, and the Daemon keeps running after the Developer leaves the TUI. Two commands manage
it by hand: `cajex daemon start` starts it in the background and returns at once, `cajex daemon stop` stops it the same
graceful way Ctrl-C does today. The foreground `cajex daemon [flags]` command goes away.

## Requirements (agreed with the Developer — not to be reopened)

1. **`cajex tui` starts the Daemon when none is reachable** for that Cajex Home (respecting `--home` / `CAJEX_HOME` and
   every other `CAJEX_*` setting in its environment), then opens the UI. When the Developer leaves the TUI, the Daemon
   keeps running.
2. **`cajex daemon start`** starts the Daemon in the background and returns at once; it never holds the terminal. It
   accepts every flag the old `cajex daemon` accepted. When a Daemon already runs for that Cajex Home it says so and
   does not start a second one. It reports failure when the Daemon does not come up: it waits until the Daemon answers
   a Health Check, with a time limit.
3. **`cajex daemon stop`** is the way to stop the Daemon: the same graceful stop as Ctrl-C today (agents and Terminals
   stop, then serving ends, then the record store closes). When no Daemon runs, it says so.
4. **The bare `cajex daemon [flags]` foreground command goes away.** Users have only `cajex daemon start` and
   `cajex daemon stop`; a hidden mode the detached Daemon process runs in is fine. The Supervisor
   (`cmd/cajex/daemon_supervisor.go`) is reconsidered: the background Daemon detaches from the terminal — a session of
   its own, standard input from `/dev/null`, output to an owner-only log file in the Cajex Home — so closing the
   terminal or the TUI does not stop it.

## Examples

| Situation | Result |
|---|---|
| No Daemon for `~/.cajex`; Developer runs `cajex tui` | Daemon starts in the background, the UI opens on it |
| Developer quits the TUI | Daemon still answers `cajex project list` |
| Developer closes the terminal window the Daemon was started from | Daemon still running |
| `cajex daemon start --home /tmp/cjx --spawn-models opus,sonnet` | Returns within seconds: started, its process id and log file |
| `cajex daemon start` while one runs for that home | "already running", no second Daemon, exit 0 |
| `cajex daemon start --project-concurrency=-1` | Refused as before (usage error, exit 2), nothing started |
| Daemon cannot open its record store | `cajex daemon start` reports failure (exit 1) and shows the Daemon's own error from the log |
| `cajex daemon stop` with agents running | Agents and Terminals stop, then the Daemon ends; command returns once it has ended |
| `cajex daemon stop` with no Daemon | "not running", exit 0 |
| An agent runs `cajex daemon stop` | Refused: "this action is for the Developer only" |
| `cajex daemon --home x` (old form) | Usage error listing `start` and `stop` |

## Out of scope

Starting the Daemon at login (launchd / systemd units); restarting it after a crash; Windows; changing the Daemon's
settings while it runs (stop and start again); a `status` sub-command (the Health Check through any client already
tells); other clients (`cajex project …`, `cajex agent …`) starting the Daemon by themselves — only `cajex tui` does.

## Assumptions (main-agent decisions, for the owner's review)

- **Stop mechanism:** a new Connect-RPC `DaemonService.StopDaemon` (proto package `cajex.daemon.v1`). It is not on
  the agent allow-list, so the existing Caller Guard refuses it to agents with "this action is for the Developer only".
  The Daemon answers first, then begins the same stop a terminate signal starts. Interrupt and terminate signals still
  stop the Daemon gracefully (for service managers and `kill`), but no user command relies on them.
- **Idempotent exit codes:** `start` on a running Daemon and `stop` on a stopped one both exit 0 with a message
  saying so — the wanted state already holds (as `systemctl start/stop` do). Bad flags exit 2; a Daemon that fails to
  come up or to stop in time exits 1.
- **`start` validates flags itself** before it starts anything, so a bad flag is a usage error in the Developer's
  terminal, not a line in the log.
- **Start time limit:** 15 s until the Health Check answers. On timeout the half-started Daemon is told to stop
  (terminate, then killed after 5 s) so nothing lingers, and `start` exits 1 naming the log file.
- **Early exit:** when the Daemon process ends before answering, `start` prints what this attempt wrote to the log
  (e.g. "a cajex daemon is already running" when another Daemon on that home is still stopping) and exits 1.
- **Stop time limit:** 30 s until the Daemon process has ended (its own stop is bounded at about 5 s plus serving).
- **Log file:** `<Cajex Home>/daemon.log`, owner-only (0600), appended to. Rotation: when it is 10 MiB or larger at a
  start, it is renamed to `daemon.log.1` (replacing an older one) and a new one is begun. No rotation while running.
- **Output:** `start` prints `cajex daemon started (pid <n>, home <dir>, log <file>)`; `stop` prints
  `cajex daemon stopped (home <dir>)`; the "already/not running" messages name the home.
- **Hidden mode:** the detached process runs `cajex daemon serve [flags]` — today's foreground Daemon. It is not in
  any usage text or document for users. It still makes itself leader of its own process group when it is not already.
- **Supervisor removed:** the detached Daemon leads its own session (and so its own process group), so programs it
  runs are still never taken for the Developer; the Supervisor, its link pipe and `CAJEX_DAEMON_SUPERVISED` go.
- **TUI start:** `cajex tui` checks the Health Check before the UI opens; when nothing answers it starts the Daemon
  exactly as `cajex daemon start --home <home>` would (environment inherited, so `CAJEX_*` settings apply) and prints
  one line `cajex tui: started the daemon (pid <n>, log <file>)` before the screen switches. On failure it prints the
  same failure `start` would and exits 1 without opening the UI.
- **Environment hygiene:** the detached Daemon does not inherit an Agent Token (`CAJEX_AGENT_TOKEN`) from whoever
  started it.
