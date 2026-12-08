# AC Report — Guardrails

Command: `go test -tags acceptance ./test/acceptance/... -count=1` — **ok, whole suite passes** (~80 s), including the
older feature tests (no older test needed changes for the new statuses).
HEAD at run: dd749fe (re-run after the review fixes 5783c14..dd749fe; all scenarios still pass, ~88 s).

First run: 1 failure, a test mistake (fixed): US-06 "The freeze key toggles the selected project" waited for the badge
`RUNNING`; the Terminal UI badge is `RUN`. No code bug found.

| Scenario | Result |
| :--- | :--- |
| US-01 root spawns at depth 1 | PASS |
| US-01 depth-1 spawns at depth 2 | PASS |
| US-01 depth-2 told to finish the task itself | PASS |
| US-01 depth check before spawn details | PASS |
| US-01 max depth 1 stops depth-1 agents | PASS |
| US-01 max depth 0 means no limit | PASS |
| US-02 spawn below cap starts at once | PASS |
| US-02 spawn at cap waits in Spawn Queue | PASS |
| US-02 queued start in spawn order | PASS |
| US-02 other project not delayed | PASS |
| US-02 stopping a queued Sub-agent | PASS |
| US-02 Developer's own agent never queued | PASS |
| US-02 frozen agents count as live | PASS |
| US-02 cap 0 means no limit | PASS |
| US-03 message under limit delivered | PASS |
| US-03 message over limit refused and flagged | PASS |
| US-03 messages older than one minute | NOT COVERED (unit-only per ARCH) |
| US-03 limit is per project | PASS |
| US-03 result reports never refused/counted | PASS |
| US-03 Developer clears warning | PASS |
| US-03 rate limit 0 means no limit | PASS |
| US-04 freeze project | PASS |
| US-04 freeze all projects | PASS |
| US-04 thaw project | PASS |
| US-04 frozen project accepts no new agent | PASS |
| US-04 frozen project accepts no spawn | PASS |
| US-04 frozen project holds Spawn Queue | PASS |
| US-04 frozen agent can be stopped | PASS |
| US-04 freeze project without agents | PASS |
| US-04 freeze unknown project refused | PASS |
| US-04 thaw all when nothing frozen | PASS |
| US-05 defaults apply | PASS |
| US-05 start option wins over environment | PASS |
| US-05 setting of 0 removes limit | PASS |
| US-05 invalid setting stops the Daemon (`-1`, `many`) | PASS |
| US-06 queued agent shows position | PASS |
| US-06 frozen agent and project marked | PASS |
| US-06 `f` toggles selected project | PASS (after test fix) |
| US-06 `F` freezes all projects | PASS |
| US-06 messages view | PASS |
| US-06 rate-limit warning until cleared | PASS |
| US-07 freeze/thaw one project (CLI) | PASS |
| US-07 freeze/thaw all projects (CLI) | PASS |
| US-07 freeze needs exactly one target | PASS |
| US-07 messages shows warning | PASS |
| US-07 clear warning (CLI) | PASS |
| US-07 agent list shows queued and frozen | PASS |
| US-08 launch files removed on end | PASS |
| US-08 launch files removed after restart | PASS |
