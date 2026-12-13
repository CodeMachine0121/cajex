# AC Report — Hook-reported Program Sessions

**HEAD under test:** 83c8a71 (implementation) + the acceptance tests of this commit
**Command:** `go test -tags acceptance ./test/acceptance/... -count=1 -v` (whole suite, macOS)
**Result:** PASS — 929 test/subtest results passed, 0 failed (409 s). All 25 PRD scenarios pass.

Tests: `test/acceptance/session_report_test.go` (one subtest per Gherkin scenario). Black-box: a real Daemon on a
file record store, stopped / killed and started again; stand-in programs on the Daemon's PATH record each launch's
arguments and Agent Token. Reports go through `cajex agent report-session --hook <protocol>` with the agent's token
(Claude Code: the SessionStart command Cajex wrote into the agent's `--settings` file), or through
`OrchestratorService.ReportProgramSession` (Connect JSON) for chosen sequences, no token and bad ids.

| Story | Scenario | Result |
|---|---|---|
| US-01 | A Claude Code agent that cleared its conversation is resumed into the new one | PASS |
| US-01 | A Claude Code agent that never reported is resumed into its launch session | PASS |
| US-01 | An OpenCode agent is resumed into the session it reported | PASS |
| US-01 | A reported session survives a Daemon that went away without stopping | PASS |
| US-01 | A resumed agent keeps reporting | PASS |
| US-02 | An Antigravity agent that reported its conversation is resumed into it | PASS |
| US-02 | Two Antigravity agents in one folder are each resumed into their own conversation | PASS |
| US-02 | An Antigravity agent that never reported cannot be resumed | PASS |
| US-02 | Antigravity's own conversation list is not used | PASS |
| US-02 | The Antigravity hook always answers with an empty object (taken, later turn, refused id, no input, no token, Daemon unreachable) | PASS |
| US-03 | A Codex agent that reported its session is resumed into it | PASS |
| US-03 | A Codex agent that never reported cannot be resumed | PASS |
| US-03 | Junie stays not resumable | PASS |
| US-04 | An older report never replaces a newer one | PASS |
| US-04 | Repeating the same session changes nothing | PASS |
| US-04 | A report without an Agent Token is refused | PASS |
| US-04 | A session that does not look like a conversation id is refused | PASS |
| US-04 | Session ids of every program are accepted (UUID, `ses_…`) | PASS |
| US-04 | A report for an agent that has ended is refused | PASS |
| US-04 | (extra) A report for an agent the Developer stopped is refused | PASS |
| US-05 | The Daemon cannot be reached (claude-code, codex, antigravity) | PASS |
| US-05 | A Claude Code sub-agent's session is ignored | PASS |
| US-05 | A nested Codex session is ignored | PASS |
| US-05 | (extra) A nested Codex session is ignored when cx never reported its own | PASS |
| US-05 | Hooks are installed only where Cajex installs launch files today | PASS |

## Changes to existing acceptance tests

`test/acceptance/session_resume_test.go` (parent feature `.sdd/2026-12-13-agent-session-resume/`): the five
Antigravity scenarios built on Cajex reading Antigravity's conversation list, and "A Codex agent cannot be resumed",
are removed — this PRD reverses them (US-02, US-03). The OpenCode scenario stays (`TestSessionResume_US05_OpenCodeIsResumable`).

## Not covered from outside

- NFR "a repeated report of the same session does not write the agent record" — not observable through a public
  entry point; covered by unit tests only.
- Real Claude Code / Codex / Antigravity / OpenCode binaries are not run; stand-ins check the launch arguments and
  the hook command, not the programs' own hook execution (e.g. the OpenCode plugin JS is not executed).
