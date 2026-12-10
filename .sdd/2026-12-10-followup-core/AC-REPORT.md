# AC Report — Follow-up core

**Implementation HEAD:** `55d1ce7` (final tidy-up; earlier runs: `bb3d00d` 27/27, `0c82a2e` 27/27, `03ece2c` 26/27, `6b4e1b6` 27/27)
**Command:** `go test -tags acceptance -count=1 ./test/acceptance/...` (whole suite, macOS)
**Result:** `ok github.com/CodeMachine0121/cajex/test/acceptance 237.215s` — 709 subtests passed, 0 failed
**Feature scenarios:** 27 / 27 pass
**Tests:** `test/acceptance/followup_core_test.go` (black box: Connect-RPC, `cajex` CLI, Daemon flags/env, restart on
the same home with the file record store, `CLAUDE_CONFIG_DIR`)

## US-01 — Terminals come back after a Daemon restart (`TestFollowupCore_US01_TerminalsComeBack`)

| Scenario | Result |
| :--- | :--- |
| Terminals left open come back when the Project is next opened | PASS |
| Numbered Terminals keep their names | PASS |
| Nothing comes back before the Project is opened | PASS |
| Terminals come back after the Daemon ended unexpectedly | PASS |
| A restored Terminal comes back again after another restart | PASS |
| A closed tab does not come back | PASS |
| A Terminal whose shell ended by itself does not come back | PASS (also 3 / 3 with `-count=3`) |
| Terminals of a closed Project do not come back | PASS |
| A Terminal whose worktree is gone is forgotten | PASS |
| Forgetting a Project forgets its Terminals | PASS |

## US-02 — A Sub-agent on a chosen model (`TestFollowupCore_US02_SubAgentModel`)

| Scenario | Result |
| :--- | :--- |
| An allowed model is used for the Sub-agent | PASS |
| A model not on the list is refused | PASS |
| No model may be chosen when the Developer allows none | PASS |
| No model named, none allowed: unchanged spawn | PASS |
| No model named, some allowed: unchanged spawn | PASS |
| Blanks around the model are ignored | PASS |
| A chosen model replaces the spawn options' model only (`--model x` and `--model=x` forms) | PASS |
| The next spawn without a model uses the spawn options again | PASS |
| The Daemon refuses an unusable allow-list (start option and environment setting) | PASS |

## US-03 — No trust question for Daemon-started Claude Code (`TestFollowupCore_US03_FolderTrust`)

| Scenario | Result |
| :--- | :--- |
| A new folder is trusted before Claude Code starts in it | PASS |
| A folder inside a trusted folder is left alone | PASS |
| An already trusted folder is left alone | PASS |
| Missing settings stay missing | PASS |
| Unreadable settings are left alone | PASS |
| The Developer turned the behaviour off (start option and environment setting) | PASS |
| Programs other than Claude Code are not affected | PASS |
| Sub-agents are covered too | PASS |

## Round 2 failure on `03ece2c` (fixed in round 3)

**A Terminal whose shell ended by itself does not come back** — fails 10 / 10 in isolation (`-count=10`); it passed on
`bb3d00d` and `0c82a2e`. The test types `exit` into Terminal "main", waits until `ListShells` reports it
`SHELL_STATUS_EXITED` (what the Developer sees), then stops the Daemon the normal way, starts it and opens "shop":

```
followup_core_test.go:329:
    Error:  Should be empty, but was [shell_id:"sh-82c67eeb" project_id:"bc524f65-…" name:"main"
            working_directory:"/private/var/folders/…/shop" status:SHELL_STATUS_RUNNING …]
    Test:   TestFollowupCore_US01_TerminalsComeBack/A_Terminal_whose_shell_ended_by_itself_does_not_come_back
```

Cause per `b069da6`'s message: a self-exit is forgotten only after a drain window and only if the Daemon has not
begun to stop by then. A Terminal already shown as exited therefore comes back when the Daemon is stopped inside that
window — the PRD scenario's Given ("whose shell has exited") holds, its Then ("has no Terminals") does not. This is a
code (or spec) issue for main-agent, not a test mistake; the test was not changed.

Round 3 (`c7654da`, `c4efa11`) decides a self-ended Terminal's record before it shows exited; the scenario passes in the
whole-suite run and 3 / 3 times in isolation (`-count=3`), on `6b4e1b6` and again on `55d1ce7`.

## Notes

- **Test fix during the run (test mistake, not code):** the first run failed two US-02 assertions that read the MODEL
  column of `cajex orchestrator list` by splitting on tabs; the list is space-aligned. The values were right (`sonnet`,
  `-`); the test now takes the last whitespace-separated field.
- **Harness isolation:** every `cajex` process the suite starts (`StartDaemon`, `RunCLI`, `StartCLI`,
  `StartCLIInPTY`, the scripted Daemon of the authorization tests, `runCLIIn`, `runCLIStdin`, the MCP shim) now gets an
  empty `CLAUDE_CONFIG_DIR` of its own unless the test sets one, so folder trust never writes the Developer's real
  `~/.claude.json` during a test run.
- Round 1 (`0c82a2e`): the two new PRD §4 rules (a shell ending during a Daemon stop counts as the stop; an
  Open/Close/Open overlap leaves every running Terminal remembered) are timing races with no reliable black-box trigger;
  they are covered by imple-agent's unit tests. The restart scenarios above re-confirm the stop path end to end.
- "The agent starts" in US-03 is checked by the agent reaching `running`; "trusted before Claude Code starts" by a copy
  of the config that the fake `claude` takes at its own start.
