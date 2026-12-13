# AC Report — Agent Session Resume and Delete Project

**Result: PASS — 36 / 36 scenarios pass** (implementation HEAD `d25a54c`, after fix round 4, 2026-12-13, macOS).

History: round 0 at `c5b6d58` — 29 / 29 pass; round 1 at `acbef56` — 29 / 29 pass, whole suite `ok` (389 s); round 2 at `f963624` — 29 / 29 pass, whole suite `ok` (389 s); US-05 added at `34ab1c5` — 34 / 34 pass, whole suite `ok` (406 s); round 3 at `6c50800` (2 more US-05 scenarios, which failed at `f5d13e7` before the fix) — 36 / 36 pass, whole suite `ok` (418 s); round 4 at `d25a54c` — 36 / 36 pass, whole suite `ok` (420 s).

- Suite: `test/acceptance/session_resume_test.go` (build tag `acceptance`), one subtest per Gherkin scenario of
  `PRD.md` US-01 … US-05, written from the spec only (black-box).
- Commands: `go test -tags acceptance -run TestSessionResume -v ./test/acceptance/` (26 s) and the whole suite
  `go test -tags acceptance ./test/acceptance/...` → `ok` (420 s at `d25a54c`), so no other acceptance test regressed.
- Entry points driven: Connect-RPC (`AgentService.ResumeProject`, `ListAgents`, `GetAgent`, `StopAgent`,
  `FreezeProjects`, `ProjectService.UnregisterProject`, orchestrator and shell services), CLI (`cajex project resume`,
  `cajex project remove`), Terminal UI (`tui.New` with a terminal emulator: resume offer, switcher `ctrl+r` / `ctrl+d`).
- Each scenario runs a real Daemon on a file record store, stopped (`cajex daemon stop`) or killed (SIGKILL) and started
  again on the same home. Claude Code and Junie are stand-ins that record each launch's arguments, Agent Token and pid,
  so `--session-id <id>` on the first launch and `--resume <same id>` without a task on a resume are observed.

## Scenarios

| Story | Scenario | Result |
|---|---|---|
| US01 | A running agent is resumable after the Daemon is stopped and started again | PASS |
| US01 | A running agent is resumable after the Daemon went away without stopping | PASS |
| US01 | A frozen agent is resumable after a restart | PASS |
| US01 | An agent of a program that cannot resume stays interrupted | PASS |
| US01 | An agent the Developer stopped is not resumable | PASS |
| US01 | An agent that ended on its own is not resumable | PASS |
| US01 | An agent recorded before this change is not resumable | PASS |
| US02 | Resuming a Project returns each agent to the same conversation in the same folder | PASS |
| US02 | A resumed Sub-agent keeps its place in the team | PASS |
| US02 | An agent that cannot be resumed is skipped and reported | PASS |
| US02 | An agent whose folder is gone is skipped and reported | PASS |
| US02 | Agents beyond the Concurrency Cap wait in the Spawn Queue | PASS |
| US02 | A closed Project is refused | PASS |
| US02 | A Project with nothing to resume | PASS |
| US02 | Running agents are left alone | PASS |
| US02 | An agent may not resume a Project | PASS |
| US02 | The Terminal UI offers the resume when a Project with resumable agents is opened | PASS |
| US02 | The Developer declines the offered resume | PASS |
| US02 | A resumed agent is resumable again after the next restart | PASS |
| US03 | A waiting agent starts once its Project is opened after a restart | PASS |
| US03 | A waiting agent still waits while its Project is closed | PASS |
| US03 | Waiting agents keep their order | PASS |
| US04 | Deleting a Project forgets it and its agents | PASS |
| US04 | A wrong name cannot confirm | PASS |
| US04 | A Project with a running agent is not deleted | PASS |
| US04 | A Project with a waiting agent is not deleted | PASS |
| US04 | An open Project with no active agent is closed and deleted | PASS |
| US04 | Resumable agents are forgotten with their Project | PASS |
| US04 | Cancelling changes nothing | PASS |
| US05 | An OpenCode agent continues its conversation | PASS |
| US05 | An Antigravity agent whose conversation was found continues it | PASS |
| US05 | An Antigravity agent whose conversation was not found cannot be resumed | PASS |
| US05 | Two Antigravity agents whose conversations cannot be told apart cannot be resumed | PASS |
| US05 | Two Antigravity agents in one folder are never handed each other's conversation | PASS |
| US05 | An Antigravity agent whose conversation list could not be read at the start cannot be resumed | PASS |
| US05 | A Codex agent cannot be resumed | PASS |

## Test changes outside the new suite (spec changes, not code bugs)

- `test/acceptance/main_test.go`: the Claude Code stand-in also drops `--session-id <id>` and `--resume <id>`, which
  Cajex now adds to every Claude Code launch.
- `test/acceptance/project_test.go`: "An open Project cannot be removed" became "An open Project with no active agent is
  closed and removed" (PRD US-04); the CLI refusal example now removes an unknown Project ("project not found") instead
  of an open one.

- Round 2 (review Nit R2-1): the Claude Code proxy now strips `-c` from an agent's options, so stand-ins that ran a
  script as `sh -c <script>` (`shRequest` in `agent_test.go`, two sites in `orchestrator_test.go`) now write the script
  to a file under the suite's script folder (`ScriptDir`, made by `TestMain`) and run `sh <file>`.

- US-05: the rig puts stand-ins for `opencode`, `agy` and `codex` on the Daemon's PATH and gives each Daemon its own
  HOME. The test acts as Antigravity's store: it writes `<HOME>/.gemini/antigravity-cli/conversation_summaries.db`
  (`conversation_id`, `workspace_uris` as a JSON array of `file://` URIs) after the agent starts. Whether Cajex found a
  conversation cannot be seen before a restart, so these scenarios wait 5 s (Cajex looks every 2 s) before stopping the
  Daemon. The "could not be read at the start" scenario makes the store a text file that is not a database while the
  agent starts, then replaces it with a real store holding a row for the agent's folder.

## Notes

- One test mistake was fixed during the run: the "recorded before this change" scenario first dropped the
  `program_session_id` column, which panics in the SQLite migrator; it now empties that column for the agent, which is
  how a pre-change row reads after `AutoMigrate` adds the column.
- No scenario failed because of the implementation; no code bug to report.
