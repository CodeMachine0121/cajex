# AC Report — Daemon Runs in the Background

**Implementation HEAD:** `dcd8aaa` (fix round 1; docs follow-up `ac70b25`). Round 0 ran on `3aaf6cd`: also 22 / 22.
**Command:** `go test -tags acceptance -count=1 ./test/acceptance/...` (macOS)
**Result:** whole acceptance suite `ok` (351.7 s); this feature's scenarios **22 / 22 pass**, none skipped.
`golangci-lint run`: 0 issues. No Daemon process was left running after the run.

Tests: `test/acceptance/daemon_background_test.go` (black-box, from `PRD.md` and `ARCH.md` §2, §4, §5 only).

## Scenarios

| Story | Scenario | Result |
|---|---|---|
| US-01 | Start returns once the Daemon answers | PASS |
| US-01 | The Daemon keeps running after the starting command and its terminal are gone | PASS |
| US-01 | The Daemon is detached from the terminal | PASS |
| US-01 | Start accepts every setting the old daemon command accepted | PASS |
| US-01 | Settings come from the environment as before | PASS |
| US-01 | A bad setting is refused before anything starts | PASS |
| US-01 | A Daemon already running is not started twice | PASS |
| US-01 | A Daemon that cannot come up is reported | PASS |
| US-01 | A Daemon still stopping keeps its home | PASS |
| US-01 | A leftover socket from a crashed Daemon does not block a start | PASS |
| US-01 | The log is kept from growing without bound | PASS |
| US-02 | Stop ends the Daemon gracefully | PASS |
| US-02 | Stopping when nothing runs says so | PASS |
| US-02 | An agent may not stop the Daemon (command and stop request) | PASS |
| US-02 | The Daemon can be started again after a stop | PASS |
| US-03 | The TUI starts a missing Daemon | PASS |
| US-03 | The Daemon keeps running after the TUI ends | PASS |
| US-03 | The TUI uses a running Daemon | PASS |
| US-03 | The TUI reports a Daemon that cannot come up | PASS |
| US-04 | The old foreground form is gone | PASS |
| US-04 | The command list names the new actions | PASS |
| US-05 | An agent of a background Daemon is not the Developer | PASS |

## Non-functional: existing scenarios (PRD §4)

The acceptance harness now starts every Daemon with `cajex daemon start` (process id from the `started` line, output
from `<home>/daemon.log`) and stops it with `cajex daemon stop`; every existing scenario passes on it.

Replaced, as PRD §4 states:

- `TestAuthorization_US06_TheDaemonStopsOnCtrlC` (Supervisor passing Ctrl-C, Daemon ending with the command that
  started it, `WithoutOwnProcessGroup`) → PRD US-01 (detached, survives its terminal) and US-05.
- Skeleton US-05 "second Daemon refused", "still stopping", "leftover address" → PRD US-01 scenarios with the new
  expected outcomes (already running → exit 0; still stopping → exit 1; leftover socket → start succeeds).

## Test-side assumptions

- "The UI opens" is observed as the TUI hiding the cursor (`ESC[?25l`); "the UI is not opened" as its absence.
- "The Developer leaves the TUI" is a SIGTERM to the `cajex tui` process (the spec names no quit key).
- "Its standard input is not the terminal" is read with `lsof` on macOS and `/proc/<pid>/fd/0` on Linux.
- The agent's stop request is a raw Connect JSON call to `/cajex.daemon.v1.DaemonService/StopDaemon` with the agent's
  bearer token; it is refused with HTTP 403 and "for the Developer only".
