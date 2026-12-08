# AC Report — Agent Runtime

**Suite:** `go test -tags acceptance -count=1 ./test/acceptance/...` (file: `test/acceptance/agent_test.go`)
**Round:** 3 (HEAD 750d462, after the fix that waits for in-flight starts before the daemon stops its agents)
**Result:** 46 / 46 agent scenarios PASS (plus the existing skeleton scenarios). Also green with `-race` (no data races reported).
**Round history:** round 1 — 45 / 45 PASS. Round 2 — PRD gained "A Daemon that is stopping refuses new agents"; it failed against the previous HEAD (starts were still accepted while stopping, a code gap, test unchanged) and passes after 2fff0c6. Round 3 — 46 / 46 PASS again on 750d462, also with `-race`; no test changes.
**Leftover processes after the run:** none observed.
**Test changes needed after implementation landed:** none.

| Story | Scenario | Result |
| :--- | :--- | :--- |
| US-01 | An agent starts with the given details | PASS |
| US-01 | Without a name the agent is named after its program | PASS |
| US-01 | Without a program the agent runs the Claude Code agent | PASS |
| US-01 | Without a terminal size the agent gets 80 by 24 | PASS |
| US-01 | The chosen terminal size is used | PASS |
| US-01 | Extra settings reach the agent | PASS |
| US-01 | A project is required | PASS |
| US-01 | The working folder must exist | PASS |
| US-01 | A program that cannot be found is refused | PASS |
| US-01 | A zero terminal size is refused | PASS |
| US-02 | A program that finishes successfully | PASS |
| US-02 | A program that finishes with a failure code | PASS |
| US-03 | Stopping a running agent | PASS |
| US-03 | Stopping also ends the agent's helper processes | PASS |
| US-03 | An agent that ignores the polite request is forced to end | PASS |
| US-03 | Stopping an exited agent changes nothing | PASS |
| US-03 | Stopping an unknown agent | PASS |
| US-04 | A watcher first sees the recent output, then new output | PASS |
| US-04 | Two watchers see the same output | PASS |
| US-04 | Watching an exited agent replays its output and ends | PASS |
| US-04 | A watch ends when the agent exits | PASS |
| US-04 | The agent keeps running after its last watcher leaves | PASS |
| US-04 | Only the most recent output is kept | PASS |
| US-04 | Watching an unknown agent | PASS |
| US-05 | Keystrokes reach the agent | PASS |
| US-05 | Resizing a running agent | PASS |
| US-05 | Keystrokes to an exited agent are refused | PASS |
| US-05 | Resizing an exited agent is refused | PASS |
| US-05 | A zero terminal size is refused on resize | PASS |
| US-05 | Keystrokes to an unknown agent | PASS |
| US-05 | Resizing an unknown agent | PASS |
| US-06 | Listing all agents | PASS |
| US-06 | Listing one project's agents | PASS |
| US-06 | Listing a project with no agents | PASS |
| US-06 | Looking at one agent | PASS |
| US-06 | Looking at an unknown agent | PASS |
| US-07 | An exited agent is remembered after a restart | PASS |
| US-07 | A running agent of a crashed Daemon is shown as interrupted | PASS |
| US-07 | A Daemon that is asked to stop stops its agents first | PASS |
| US-07 | A Daemon that is stopping refuses new agents | PASS |
| US-08 | Starting an agent from the command line | PASS |
| US-08 | Listing agents from the command line | PASS |
| US-08 | Following an agent's output from the command line | PASS |
| US-08 | Stopping an agent from the command line | PASS |
| US-08 | Agent commands without a Daemon | PASS |
| US-08 | Starting without a project or folder is a usage error | PASS |

No failures; nothing to escalate.
