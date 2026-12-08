# Contract Traceability Matrix — guardrails

Contract: PRD.md (v1.0)
Design map: ARCH.md (§7 Traceability)
Implementation: `internal/agent`, `internal/orchestrator`, `internal/daemon`, `internal/infrastructure/{pty,sqlite,filesystem}`, `cmd/cajex`, `tui`
Evidence: AC-REPORT.md (refreshed in 0cf5f7b; whole acceptance suite green). Round 2 corroboration by the reviewer:
`go test -race ./...` green and `go test -tags acceptance ./test/acceptance/...` green (79 s) on 0cf5f7b
Oracle: Acceptance Criteria — 49 scenarios + 12 business rules / edge cases + 3 NFRs = 64 clauses
Reviewed head: 0cf5f7b (round 2; round 1 was 515b6ea)

**Ceiling:** static conformance audit. Each oracle was derived from PRD.md before any code was opened; tests and
code were then judged against it independently. No new probes were written and no invented scenario was run. The
unit suite (`go test -race ./...`) was run once as corroboration and is green.

`Test audit` / `Code audit` = Claude's shadow verdict (recorded before Jev). `Jev test` / `Jev code` = Jev
(`jev-latest`) pick + confidence. `Status` / `Route` are exactly as `jev_audit.py` returned them. Jev's code
confidence was low on most clauses because each code reference was a narrow slice of a multi-file path; every
`recheck` / `escalate` clause was re-read by Claude and the outcome is in Notes. Status was not overridden.

## Clauses

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-1 | A root agent spawns a Sub-agent at depth 1 | "h1" is running at Spawn Depth 1 | orchestrator/usecase.go:44, domain.go:410 | guardrails_test.go:257 | shallow | produces-oracle | asserts-oracle 0.73 | unclear 0.47 | ❔ unclear | escalate (disagree) |
| AC-2 | A depth-1 agent spawns a Sub-agent at depth 2 | "h2" is running at Spawn Depth 2 | orchestrator/domain.go:410 | guardrails_test.go:268 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | unclear 0.65 | ❔ unclear | escalate (disagree) |
| AC-3 | A depth-2 agent is told to finish the task itself | refused as over a limit with the exact depth message; no Worktree, no agent "h3" | orchestrator/usecase.go:45 | guardrails_test.go:278 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.75 | ✅ conforms | recheck (mid confidence) |
| AC-4 | The depth check comes before the spawn details are checked | unknown role still refused with the depth message | orchestrator/usecase.go:45 | guardrails_test.go:294 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.81 | ✅ conforms | recheck (mid confidence) |
| AC-5 | A max spawn depth of 1 stops depth-1 agents | refused as over a limit | orchestrator/domain.go:422 | guardrails_test.go:304 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.68 | ✅ conforms | recheck (mid confidence) |
| AC-6 | A max spawn depth of 0 means no limit | "h3" running at Spawn Depth 3 | orchestrator/domain.go:422 | guardrails_test.go:314 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.40 | ✅ conforms | escalate (low confidence) |
| AC-7 | A spawn below the concurrency cap starts at once | "h1" is running | agent/domain.go:326 | guardrails_test.go:328 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.53 | ✅ conforms | escalate (low confidence) |
| AC-8 | A spawn at the concurrency cap waits in the Spawn Queue | accepted, queued at position 1, caller told so, Worktree+branch exist, program not started | agent/usecase.go:111-133 | guardrails_test.go:338 | asserts-oracle | produces-oracle | asserts-oracle 0.40 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) |
| AC-9 | Queued Sub-agents start in spawn order when places free up | "h2" starts by itself; "h3" at position 1 | agent/usecase.go:231-283 | guardrails_test.go:357 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.56 | ✅ conforms | escalate (low confidence) |
| AC-10 | One project's full Spawn Queue does not delay another project | "b2" is running | agent/domain.go:300-345 | guardrails_test.go:375 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | unclear 0.16 | ❔ unclear | escalate (disagree) |
| AC-11 | Stopping a queued Sub-agent removes it from the Spawn Queue | "h2" exited, stopped, never ran; "h3" at position 1 | agent/usecase.go:350-390 | guardrails_test.go:389, agent/guardrails_test.go:612 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.69 | ✅ conforms | recheck (mid confidence) |
| AC-12 | The Developer's own agent is never queued | it is running; "shop" has 3 live agents | agent/domain.go:326 | guardrails_test.go:407 | asserts-oracle | produces-oracle | asserts-oracle 0.68 | diverges 0.17 | 🔴 violation | escalate (violation) |
| AC-13 | Frozen agents count as live | after thaw, "h3" is queued | agent/usecase.go:387-435 | guardrails_test.go:425 | asserts-oracle | produces-oracle | asserts-oracle 0.80 | produces-oracle 0.31 | ✅ conforms | escalate (low confidence) |
| AC-14 | A concurrency cap of 0 means no limit | "h4" is running | agent/domain.go:318 | guardrails_test.go:439 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | unclear 0.43 | ❔ unclear | escalate (disagree) |
| AC-15 | A message under the rate limit is delivered | H1's Inbox receives it | orchestrator/usecase.go:130 | guardrails_test.go:463 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | unclear 0.20 | ❔ unclear | escalate (disagree) |
| AC-16 | A message over the rate limit is refused and the project is flagged | refused as over a limit with the exact rate message; not delivered; warning with 1 refused | orchestrator/usecase.go:130-132, domain.go:461 | guardrails_test.go:472 | asserts-oracle | produces-oracle | asserts-oracle 0.73 | produces-oracle 0.39 | ✅ conforms | escalate (low confidence) |
| AC-17 | Messages older than one minute no longer count | the message is delivered | orchestrator/domain.go:468 | orchestrator/domain_test.go:442 (unit only, per ARCH) | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.24 | ✅ conforms | escalate (low confidence) |
| AC-18 | The message rate limit is per project | "blog" message delivered, "blog" shows no warning | orchestrator/domain.go:440-479 | guardrails_test.go:486 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | diverges 0.49 | 🔴 violation | escalate (violation) |
| AC-19 | Result reports are never refused or counted | Parent's Inbox receives the report | orchestrator/usecase.go:153 | guardrails_test.go:498 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.44 | ✅ conforms | escalate (low confidence) |
| AC-20 | The Developer clears the rate-limit warning | no warning; messages unchanged | orchestrator/usecase.go:219 | guardrails_test.go:511 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.87 | ✅ conforms | accept |
| AC-21 | A message rate limit of 0 means no limit | all 30 delivered | orchestrator/domain.go:464 | guardrails_test.go:529 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | unclear 0.79 | ❔ unclear | escalate (disagree) |
| AC-22 | Freezing a project pauses all its agents | R1, H1 frozen; no progress; output still watchable | agent/usecase.go:387, pty/process_proxy.go:101 | guardrails_test.go:542 | asserts-oracle | produces-oracle | asserts-oracle 0.79 | produces-oracle 0.79 | ✅ conforms | recheck (mid confidence) |
| AC-23 | Freezing all projects pauses every project with agents | every agent of both frozen | agent/usecase.go:387, 437 | guardrails_test.go:563 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.60 | ✅ conforms | recheck (mid confidence) |
| AC-24 | Thawing a project resumes its agents | running and making progress again | agent/usecase.go:410 | guardrails_test.go:577 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.61 | ✅ conforms | recheck (mid confidence) |
| AC-25 | A frozen project accepts no new agent | refused as not allowed now, "project is frozen" | agent/domain.go:328 | guardrails_test.go:597 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.83 | ✅ conforms | recheck (mid confidence) |
| AC-26 | A frozen project accepts no spawn | refused as not allowed now, "project is frozen" | orchestrator/usecase.go:67-77 | guardrails_test.go:607 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.43 | ✅ conforms | escalate (low confidence) |
| AC-27 | A frozen project holds its Spawn Queue | "h2" still queued; starts on thaw | agent/domain.go:352, usecase.go:410 | guardrails_test.go:620 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.64 | ✅ conforms | recheck (mid confidence) |
| AC-28 | A frozen agent can be stopped | H1 exited, stopped | agent/usecase.go:338-345 | guardrails_test.go:638 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.55 | ✅ conforms | escalate (low confidence) |
| AC-29 | Freezing a project without agents marks it frozen | shown frozen; thaw clears it | agent/usecase.go:387-452 | guardrails_test.go:651 | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.36 | ✅ conforms | escalate (low confidence) |
| AC-30 | Freezing an unknown project is refused | refused as not found, "project not found" | agent/usecase.go:446 | guardrails_test.go:662 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.60 | ✅ conforms | recheck (mid confidence) |
| AC-31 | Thawing all when nothing is frozen changes nothing | succeeds; nothing frozen | agent/usecase.go:410 | guardrails_test.go:670 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) |
| AC-32 | Defaults apply when nothing is chosen | depth 2, cap 6, rate 20 | daemon/domain.go:72-111 | guardrails_test.go:686, daemon/domain_test.go:53 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.85 | ✅ conforms | accept |
| AC-33 | A start option wins over the environment setting | depth 3 | daemon/domain.go:100 | guardrails_test.go:694 | asserts-oracle | produces-oracle | asserts-oracle 0.80 | produces-oracle 0.23 | ✅ conforms | escalate (low confidence) |
| AC-34 | A setting of 0 removes that limit | spawns never queued | daemon/domain.go:87, agent/domain.go:318 | guardrails_test.go:715 | asserts-oracle | produces-oracle | asserts-oracle 0.72 | unclear 0.44 | ❔ unclear | escalate (disagree) |
| AC-35 | A setting that is not a whole number of zero or more stops the Daemon | does not start, unsuccessful exit, names the concurrency cap setting | daemon/domain.go:105, cmd/cajex/daemon.go:131 | guardrails_test.go:727 | asserts-oracle | produces-oracle | asserts-oracle 0.84 | produces-oracle 0.35 | ✅ conforms | escalate (low confidence) |
| AC-36 | A queued agent shows its queue position | row shows "QUEUE" and "#1" | tui/view.go:373 | guardrails_test.go:768 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.57 | ✅ conforms | escalate (low confidence) |
| AC-37 | A frozen agent and its project are marked | row "FROZEN"; rail frozen mark | tui/view.go:102, 373 | guardrails_test.go:779 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) |
| AC-38 | The freeze key toggles the selected project | "f" freezes, "f" again thaws | tui/delivery.go:345 | guardrails_test.go:791 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.76 | ✅ conforms | recheck (mid confidence) |
| AC-39 | The kill switch key freezes all projects | every agent of both frozen | tui/delivery.go:350, daemon_proxy.go:131 | guardrails_test.go:806 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | unclear 0.31 | ❔ unclear | escalate (disagree) |
| AC-40 | The messages view shows the project's messages and result reports | both listed oldest first with sender/recipient; not marked read | tui/view.go:177, orchestrator/usecase.go:186 | guardrails_test.go:822 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | unclear 0.19 | ❔ unclear | escalate (disagree) |
| AC-41 | The rate-limit warning stays visible until cleared | status bar names "shop", rail warning mark; gone after "c" | tui/view.go:199-230 | guardrails_test.go:841 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.49 | ✅ conforms | escalate (low confidence) |
| AC-42 | Freeze and thaw one project from the command line | frozen + count reported; thaw resumes | cmd/cajex/freeze.go:37 | guardrails_test.go:863 | asserts-oracle | produces-oracle | asserts-oracle 0.85 | unclear 0.29 | ❔ unclear | escalate (disagree) |
| AC-43 | Freeze and thaw all projects from the command line | all frozen; thaw resumes | cmd/cajex/freeze.go:37 | guardrails_test.go:879 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.61 | ❔ unclear | escalate (disagree) |
| AC-44 | The freeze command needs exactly one target | usage shown, unsuccessful exit | cmd/cajex/freeze.go:43 | guardrails_test.go:897, main_test.go:22 | asserts-oracle | produces-oracle | asserts-oracle 0.51 | produces-oracle 0.80 | ✅ conforms | escalate (low confidence) |
| AC-45 | Listing a project's messages shows the warning | each message with time, sender, recipient, kind, text, oldest first; warning line with refused count | cmd/cajex/messages.go:76-105 | guardrails_test.go:908, messages_test.go:93-137 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.69 | ✅ conforms | recheck (mid confidence) |
| AC-46 | Clearing the warning from the command line | no warning | cmd/cajex/messages.go:74 | guardrails_test.go:927 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.59 | ✅ conforms | escalate (low confidence) |
| AC-47 | The agent list shows queued and frozen agents | "h2" queued #1, R1 frozen | cmd/cajex/agent.go:178 | guardrails_test.go:939 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.28 | ✅ conforms | escalate (low confidence) |
| AC-48 | Launch files are removed when an agent ends | launch files no longer exist | agent/usecase.go:162-268, orchestrator/launch.go:58 | guardrails_test.go:968, agent/guardrails_test.go:499-592 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.63 | ✅ conforms | recheck (mid confidence) |
| AC-49 | Launch files of agents interrupted by a restart are removed | launch files no longer exist after restart | agent/usecase.go:545-563 | guardrails_test.go:984 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.25 | ✅ conforms | escalate (low confidence) |
| BR-1 | Spawn order of checks: depth → details → project open → **not frozen** → Worktree created → start or queue | a frozen project is refused before any Worktree is created | orchestrator/usecase.go:60-62 | orchestrator/usecase_test.go:602 | asserts-oracle | produces-oracle | asserts-oracle 0.64 | produces-oracle 0.85 | ✅ conforms | recheck (mid confidence) |
| BR-2 | Live = starting, running or frozen; queued not live | live count excludes queued, includes frozen | agent/domain.go:300-361 | agent/domain_test.go:295 | asserts-oracle | produces-oracle | asserts-oracle 0.41 | produces-oracle 0.84 | ✅ conforms | escalate (low confidence) |
| BR-3 | Per-project FIFO; on each end or thaw, queued start in order while room and not frozen | FIFO start on exit and on thaw | agent/usecase.go:248, 254, 431 | agent/guardrails_test.go:130, 357 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.56 | ✅ conforms | escalate (low confidence) |
| BR-4 | Agent Token and launch files made when the queued agent actually starts | nothing prepared at queue time | agent/usecase.go:111-133, 155 | agent/guardrails_test.go:47 | shallow | produces-oracle | asserts-oracle 0.27 | produces-oracle 0.91 | ✅ conforms | escalate (disagree) |
| BR-5 | Status flow queued → running → (frozen ⇄ running) → exited; queued → exited | those transitions only | agent/domain.go:176-215 | agent/domain_test.go:295, guardrails_test.go:155 | asserts-oracle | produces-oracle | asserts-oracle 0.64 | produces-oracle 0.19 | ✅ conforms | escalate (low confidence) |
| BR-6 | Sliding 60 s window per project over **delivered** messages; refusal increments count and time; clearing resets both | only delivered messages count | orchestrator/usecase.go:134-141, domain.go:480 | orchestrator/domain_test.go:424-530, usecase_test.go:765 | asserts-oracle | produces-oracle | asserts-oracle 0.79 | diverges 0.16 | 🔴 violation | escalate (violation) |
| BR-7 | Freeze pauses the whole process group; thaw resumes it | SIGSTOP / SIGCONT to the group | pty/process_proxy.go:101-114 | pty/process_proxy_test.go:149 | asserts-oracle | produces-oracle | asserts-oracle 0.76 | produces-oracle 0.97 | ✅ conforms | recheck (mid confidence) |
| BR-8 | Queued Sub-agent that cannot start ends exited "could not start"; next is tried | exited start_failed; next starts | agent/usecase.go:254-283 | agent/guardrails_test.go:155 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.35 | ✅ conforms | escalate (low confidence) |
| BR-9 | Agent starting while project frozen is frozen as soon as running | frozen at registration | agent/usecase.go:185-196 | agent/guardrails_test.go:380 | asserts-oracle | produces-oracle | asserts-oracle 0.83 | produces-oracle 0.87 | ✅ conforms | recheck (mid confidence) |
| BR-10 | Daemon stopping: queued end as stopped; frozen resumed so they can end | drain → stopped; Stop resumes frozen | agent/usecase.go:463-498, 338-345 | agent/guardrails_test.go:243, 397 | asserts-oracle | produces-oracle | asserts-oracle 0.68 | produces-oracle 0.89 | ✅ conforms | recheck (mid confidence) |
| BR-11 | After restart, queued or frozen agents recorded as interrupted by restart | interrupted_by_restart | sqlite/agent_repository.go:62, agent/usecase.go:545 | sqlite/agent_repository_test.go:90 | asserts-oracle | produces-oracle | no-test 0.35 | produces-oracle 0.87 | 🟡 partial | escalate (disagree) |
| BR-12 | Closing a project keeps its agents running and its queue working (documented) | close stops nothing; help text says so | cmd/cajex/project.go:26 | — | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.43 | 🟡 partial | escalate (low confidence) |
| NFR-1 | Freeze within 1 s; a queued Sub-agent starts within 1 s of a place freeing up | both ≤ 1 s | agent/usecase.go:236-240, 430 | agent/guardrails_test.go:593 | asserts-oracle | produces-oracle | asserts-oracle 0.69 | produces-oracle 0.21 | ✅ conforms | escalate (low confidence) |
| NFR-2 | Message listing only via the owner-only socket; no agent reads another project's messages | user service on UDS only; agent tools token-scoped | orchestrator/delivery.go:167-176, message_delivery.go | message_delivery_test.go | shallow | produces-oracle | no-test 0.55 | produces-oracle 0.51 | 🟡 partial | escalate (disagree) |
| NFR-3 | Every key sendable by ordinary terminals | f, F / shift+f, v, c | tui/delivery.go:345-356 | tui/guardrails_test.go:142 | asserts-oracle | produces-oracle | no-test 0.37 | produces-oracle 0.47 | 🟡 partial | escalate (disagree) |

### Notes (recheck / escalate follow-up by Claude, status left as returned)

**Round 2 (0cf5f7b)** — Jev re-ran on the clauses the fix round touched: BR-1, BR-6, NFR-1, AC-11, AC-45, AC-48.

- **BR-1 — now conforms.** `SpawnAgent` refuses a frozen project via `IAgentRunner.IsProjectFrozen` before
  `worktrees.Create` (`orchestrator/usecase.go:60-62`); `usecase_test.go:602` asserts `Create` is never called. A freeze
  that lands after the check still ends in `agent.ErrProjectFrozen` with the worktree removed (second subtest).
- **BR-6 — Jev still says `diverges`, at 0.16 confidence (escalate).** Claude rechecked: when the store fails, the
  message's slot is now given back (`MessageRateDomain.Withdraw`, `orchestrator/domain.go:480`, called at
  `usecase.go:139`), pinned by `usecase_test.go:765` and `domain_test.go:501`. The one residue Claude can name: while a
  doomed insert is in flight, its slot is briefly counted, so a concurrent message could be refused in that instant.
  Claude reads the code as producing the oracle; a human should confirm or dismiss Jev's pick.
- **NFR-1 — now conforms.** The waiter releases the place and starts the line right after `process.Wait()`
  (`agent/usecase.go:236-240`), before the output drain; pinned by `agent/guardrails_test.go:593`. Freeze is synchronous.
- **AC-11 / AC-45 / AC-48 — conform.** Stop of an agent leaving the line at that moment now waits for it to be live and
  stops it (`agent/usecase.go:373-389`); `cajex messages` output is unchanged for ordinary text and inert for control
  sequences; launch files are removed before `Stop`/`StopAll` return and on every failed launch.

**Round 1 (515b6ea)** — kept for history:

- **AC-12, AC-18 — rechecked, Claude finds the code produces the oracle.** AC-12: `StartAgent` RPC never sets
  `QueueWhenFull`, so `Admit` always counts and starts (`agent/domain.go:326-336`); AC green. AC-18: windows and
  warnings are keyed by project (`orchestrator/domain.go`); AC and unit test green. Jev's code confidence was 0.17 and
  0.49 from narrow references.
- **Unclear rows (AC-1, 2, 10, 14, 15, 21, 34, 39, 40, 42, 43)** — rechecked by reading the full path; Claude finds each
  produces the oracle and the matching acceptance test passes. AC-1's test also accepts status `starting` (weaker than
  "running"), a test-only nit.
- **Partial rows** — BR-11 is pinned by `sqlite/agent_repository_test.go` (FindActive) plus the existing
  `usecase_test.go` RecoverInterrupted test and AC-49; BR-12 is unchanged behaviour with help text only; NFR-3 keys are
  pinned by `tui/guardrails_test.go:142`.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| `cmd/cajex/daemon.go:125-136` | `CAJEX_MAX_SPAWN_DEPTH` etc. env vars apply when no flag is given (AC test `guardrails_test.go:705`) | undocumented in PRD scenarios, implied by US-05 "environment setting"; fine |
| `cmd/cajex/agent.go:182` | exit column shows `start failed` | supports BR-8; no clause, fine |
| `internal/orchestrator/mcp_delivery.go:35-36, 52` | MCP spawn/list output gains `status`, `queue_position` | supports AC-8 "R1 is told"; fine |
| `tui/palette.go:36-45` | palette actions incl. "Thaw all projects" | PRD §5; no Gherkin clause |
| `tui/view.go:210-212` | with several flagged projects the status bar reads `! rate limit hit in <first> and <n> more` | reconciled in round 2: PRD §5 now states this wording (0172292) |

None matches an Out of Scope item.

## Summary

Round 2 (0cf5f7b):

- Conforms: 46/64 clauses ✅ (72%)
- Violations: AC-12, AC-18 (round-1 Jev picks at 0.17 / 0.49, code unchanged since), BR-6 (round-2 Jev pick at 0.16) —
  Claude rechecked all three as producing the oracle; none is a confirmed divergence
- Mis-asserted: none
- Partial: BR-11, BR-12, NFR-2, NFR-3
- Gaps: none
- Unclear: AC-1, AC-2, AC-10, AC-14, AC-15, AC-21, AC-34, AC-39, AC-40, AC-42, AC-43 (Jev low confidence; Claude: produces-oracle)
- Orphans: 5 (none out of scope; the status-bar wording one is now in the PRD)
- Jev: ran on 64 clauses in round 1, re-ran on 6 changed clauses in round 2 (`jev-latest`)
- Needs James: BR-6, AC-12, AC-18 (Jev `violation` at low confidence vs Claude `produces-oracle` — confirm or dismiss);
  the other `escalate` rows are low-confidence agreements
- Round 1 confirmed divergences BR-1, BR-6 (store failure), NFR-1: fixed in dd749fe
