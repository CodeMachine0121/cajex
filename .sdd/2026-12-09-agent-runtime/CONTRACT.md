# Contract Traceability Matrix — agent-runtime (F3)

Contract: PRD.md (v1.0)
Design map: ARCH.md (§9 Traceability)
Implementation: `internal/agent/`, `internal/infrastructure/{pty,sqlite,uds}/`, `cmd/cajex/{agent,daemon,main}.go`
Evidence: AC-REPORT.md (round 2: 46/46 PASS, also with `-race`)
Oracle: Acceptance Criteria + Core Business Rules + Edge Cases + NFR (60 clauses)
Reviewed HEAD: `a558058` (round 1), `fc2c033` (round 2: AC-46, BR-11, BR-12 added), `750d462` (round 3: BR-12 re-audited; other rows unchanged)

> **Ceiling.** Static conformance audit. Each clause's oracle was derived from the PRD alone, then the mapped
> acceptance test and the production path were judged against it independently. No new scenario was executed
> as the basis of a verdict. Two throw-away probes (in a detached scratch worktree, since removed) were run to
> confirm concurrency defects that the review raises; they are cited under Notes, not used as verdicts.

## Clauses

`Test audit` / `Code audit` are the reviewer's shadow verdict, recorded before Jev ran. `Jev test` / `Jev code`
are Jev's picks with confidence. `Status` and `Route` are as returned by `jev_audit.py` (not overridden).
Test paths are `test/acceptance/agent_test.go` (`AT`) unless stated; `UT` = `internal/agent/usecase_test.go`,
`DT` = `internal/agent/domain_test.go`.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-1 | An agent starts with the given details | New identity; project p1, name greeter, that folder, program echo + arg hello; running or exited | usecase.go:52, domain.go:92 | AT:292 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.45 | ✅ conforms | escalate (low confidence) |
| AC-2 | Without a name the agent is named after its program | Name is "sleep" | domain.go:100-103 | AT:309 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | diverges 0.39 | 🔴 violation | escalate (violation) |
| AC-3 | Without a program the agent runs the Claude Code agent | Program is "claude" | domain.go:96-99 | AT:317 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | unclear 0.63 | ❔ unclear | escalate (disagree) |
| AC-4 | Without a terminal size the agent gets 80 by 24 | Output shows 24 rows, 80 columns | domain.go:104-107, process_proxy.go:59-61 | AT:323 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | diverges 0.12 | 🔴 violation | escalate (violation) |
| AC-5 | The chosen terminal size is used | Output shows 40 rows, 120 columns | delivery.go:87-93, process_proxy.go:59-61 | AT:329 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | unclear 0.20 | ❔ unclear | escalate (disagree) |
| AC-6 | Extra settings reach the agent | Output contains "hi" | process_proxy.go:37-58 | AT:337 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.43 | ✅ conforms | escalate (low confidence) |
| AC-7 | A project is required | Refused "project is required"; nothing listed | domain.go:93-95 | AT:345 | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.35 | ✅ conforms | escalate (low confidence) |
| AC-8 | The working folder must exist | Refused "working directory does not exist"; nothing listed | process_proxy.go:32-35 | AT:354 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.24 | ✅ conforms | escalate (low confidence) |
| AC-9 | A program that cannot be found is refused | Refused "cannot start"; nothing listed | process_proxy.go:59-64 | AT:364 | asserts-oracle | produces-oracle | asserts-oracle 0.59 | unclear 0.21 | ❔ unclear | escalate (disagree) |
| AC-10 | A zero terminal size is refused | Refused "invalid terminal size"; nothing listed | domain.go:67-72, delivery.go:87-93 | AT:373 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.27 | ✅ conforms | escalate (low confidence) |
| AC-11 | A program that finishes successfully | Exited, exit code 0 | usecase.go:99-127, process_proxy.go:107-114 | AT:387 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.72 | ✅ conforms | recheck |
| AC-12 | A program that finishes with a failure code | Exited, exit code 3 | usecase.go:99-127, process_proxy.go:107-114 | AT:393 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.72 | ✅ conforms | recheck |
| AC-13 | Stopping a running agent | Exited, exit code 143 | usecase.go:155-174 | AT:403 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.81 | ✅ conforms | recheck |
| AC-14 | Stopping also ends the agent's helper processes | Agent exited; helper gone | process_proxy.go:94-104 | AT:414 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.48 | ✅ conforms | escalate (low confidence) |
| AC-15 | An agent that ignores the polite request is forced to end | Within 10 s, exited with 137 | usecase.go:162-172, delivery.go:17 | AT:429 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | unclear 0.32 | ❔ unclear | escalate (disagree) |
| AC-16 | Stopping an exited agent changes nothing | Stop succeeds; still exited with 3 | usecase.go:156-159 | AT:442 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | unclear 0.59 | ❔ unclear | escalate (disagree) |
| AC-17 | Stopping an unknown agent | Refused "agent not found" | usecase.go:156-159, sqlite/agent_repository.go:40-42 | AT:453 | asserts-oracle | produces-oracle | asserts-oracle 0.77 | produces-oracle 0.27 | ✅ conforms | escalate (low confidence) |
| AC-18 | A watcher first sees the recent output, then new output | Receives "ready" first, then "next" | domain.go:247-258, delivery.go:153-180 | AT:463 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.88 | ✅ conforms | accept |
| AC-19 | Two watchers see the same output | Both receive "ping" | domain.go:233-242 | AT:478 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.67 | ✅ conforms | recheck |
| AC-20 | Watching an exited agent replays its output and ends | Receives "bye"; watch ends | usecase.go:219-237 | AT:489 | asserts-oracle | produces-oracle | asserts-oracle 0.79 | produces-oracle 0.89 | ✅ conforms | recheck |
| AC-21 | A watch ends when the agent exits | Watch ends | usecase.go:125, domain.go:261-272 | AT:501 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.68 | ✅ conforms | recheck |
| AC-22 | The agent keeps running after its last watcher leaves | Agent still running | domain.go:294-301 | AT:513 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.33 | ✅ conforms | escalate (low confidence) |
| AC-23 | Only the most recent output is kept | Replay ≤ 2 MiB, ends "the-end", no first output | domain.go:214-232 | AT:528 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.52 | ✅ conforms | escalate (low confidence) |
| AC-24 | Watching an unknown agent | Refused "agent not found" | usecase.go:228-231 | AT:543 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.37 | ✅ conforms | escalate (low confidence) |
| AC-25 | Keystrokes reach the agent | Output shows "hello" | usecase.go:199-206, process_proxy.go:84-86 | AT:555 | asserts-oracle | produces-oracle | asserts-oracle 0.59 | unclear 0.47 | ❔ unclear | escalate (disagree) |
| AC-26 | Resizing a running agent | Program sees 30 rows, 100 columns | usecase.go:209-215, process_proxy.go:89-91 | AT:564 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.73 | ✅ conforms | recheck |
| AC-27 | Keystrokes to an exited agent are refused | Refused "agent is not running" | usecase.go:265-270 | AT:574 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.67 | ✅ conforms | recheck |
| AC-28 | Resizing an exited agent is refused | Refused "agent is not running" | usecase.go:265-270 | AT:582 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.72 | ✅ conforms | recheck |
| AC-29 | A zero terminal size is refused on resize | Refused "invalid terminal size" | delivery.go:142-145 | AT:590 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.75 | ✅ conforms | recheck |
| AC-30 | Keystrokes to an unknown agent | Refused "agent not found" | usecase.go:265-268 | AT:598 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.57 | ✅ conforms | escalate (low confidence) |
| AC-31 | Resizing an unknown agent | Refused "agent not found" | usecase.go:265-268 | AT:603 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.64 | ✅ conforms | recheck |
| AC-32 | Listing all agents | List is A then B | sqlite/agent_repository.go:50-60 | AT:624 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.81 | ✅ conforms | recheck |
| AC-33 | Listing one project's agents | Only A | sqlite/agent_repository.go:52-54 | AT:633 | asserts-oracle | produces-oracle | asserts-oracle 0.77 | produces-oracle 0.32 | ✅ conforms | escalate (low confidence) |
| AC-34 | Listing a project with no agents | Empty list | sqlite/agent_repository.go:50-60 | AT:641 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.76 | ✅ conforms | recheck |
| AC-35 | Looking at one agent | p1, greeter, folder, sleep, 30, running | usecase.go:145-151, delivery.go:49-69 | AT:648 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.52 | ❔ unclear | escalate (disagree) |
| AC-36 | Looking at an unknown agent | Refused "agent not found" | sqlite/agent_repository.go:37-47 | AT:665 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.85 | ✅ conforms | accept |
| AC-37 | An exited agent is remembered after a restart | Listed exited, exit code 0 | sqlite/agent_repository.go:32-34, usecase.go:240-255 | AT:675 | asserts-oracle | produces-oracle | asserts-oracle 0.84 | unclear 0.15 | ❔ unclear | escalate (disagree) |
| AC-38 | A running agent of a crashed Daemon is shown as interrupted | Listed exited, interrupted by restart (no code) | usecase.go:240-255, domain.go:151-156 | AT:691 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.83 | ✅ conforms | recheck |
| AC-39 | A Daemon that is asked to stop stops its agents first | Program gone; listed exited after restart | daemon.go:108-118, usecase.go:177-196 | AT:713 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.43 | ✅ conforms | escalate (low confidence) |
| AC-46 | A Daemon that is stopping refuses new agents | Start refused "daemon is stopping"; no program left running after the Daemon exits | usecase.go:84-86, 224-245 | AT:734 | shallow | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.56 | ✅ conforms | escalate (disagree) |
| AC-40 | Starting an agent from the command line | Prints new identity; ends successfully | cmd/cajex/agent.go:116-131 | AT:740 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.88 | ✅ conforms | accept |
| AC-41 | Listing agents from the command line | Shows first id with "running"; not the second | cmd/cajex/agent.go:133-144, 176-185 | AT:755 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | diverges 0.29 | 🔴 violation | escalate (violation) |
| AC-42 | Following an agent's output from the command line | "hello" then "world"; ends successfully after exit | cmd/cajex/agent.go:156-173 | AT:773 | asserts-oracle | produces-oracle | asserts-oracle 0.85 | unclear 0.37 | ❔ unclear | escalate (disagree) |
| AC-43 | Stopping an agent from the command line | Ends successfully; agent exited | cmd/cajex/agent.go:146-154 | AT:786 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.32 | ❔ unclear | escalate (disagree) |
| AC-44 | Agent commands without a Daemon | Told daemon cannot be reached; unsuccessful | cmd/cajex/agent.go:104-107 | AT:795 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.91 | ✅ conforms | accept |
| AC-45 | Starting without a project or folder is a usage error | Told project and folder required; unsuccessful | cmd/cajex/agent.go:72-75 | AT:802 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.67 | ✅ conforms | recheck |
| BR-1 | Life of an agent: starting → running → exited. Exited is final. | Status only moves forward; exited never changes | domain.go:138-161, usecase.go:156-159 | DT:100, AT:442 | asserts-oracle | produces-oracle | asserts-oracle 0.79 | unclear 0.33 | ❔ unclear | escalate (disagree) |
| BR-2 | Exit code: own code; signal → 128+n (143 / 137); interrupted → no code, "interrupted by restart" | As stated | process_proxy.go:107-114, domain.go:143-156 | pty test:79, AT:691 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) |
| BR-3 | Stop: polite request to the whole process group; forced after 5 seconds. Stopping an exited agent is a no-op. | Group TERM, KILL at 5 s, exited unchanged | usecase.go:155-174, delivery.go:17, process_proxy.go:94-104 | UT:222, AT:429 | shallow | produces-oracle | asserts-oracle 0.49 | produces-oracle 0.75 | ✅ conforms | escalate (disagree) |
| BR-4 | Recent output: at most 2 MiB per agent, newest kept; in memory only | ≤ 2 MiB newest, not persisted | domain.go:31, 214-232; entity.go:7-19 | DT:152, AT:528 | asserts-oracle | produces-oracle | asserts-oracle 0.84 | produces-oracle 0.71 | ✅ conforms | recheck |
| BR-5 | Watchers: replay then live until exit or leave; slow watcher disconnected; watchers never keep an agent alive | As stated | domain.go:214-301, delivery.go:153-180 | DT:179-236, AT:513 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.95 | ✅ conforms | accept |
| BR-6 | Defaults: program claude, name = program, 80 × 24; sizes 1–1000 | As stated | domain.go:27-124 | DT:12-91 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.73 | ✅ conforms | recheck |
| BR-7 | Environment: daemon env + terminal type + extras (extras win) | As stated | process_proxy.go:37-58 | pty test:38-78 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.67 | ✅ conforms | recheck |
| BR-8 | Daemon stop: stop every running agent, then stop. Daemon start: starting/running → exited, interrupted by restart | Every running agent ended before daemon exits; active records interrupted at start | daemon.go:108-118, usecase.go:177-196, 240-255 | cmd/cajex/agent_test.go:124, AT:713 | asserts-oracle | diverges | asserts-oracle 0.64 | produces-oracle 0.15 | ✅ conforms | escalate (disagree) |
| BR-9 | Failed start (missing folder, program not found, invalid size, missing project) → refused, nothing recorded | Refused; no record | usecase.go:53-60 | UT:122, AT:345-381 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.97 | ✅ conforms | accept |
| BR-10 | Record store error while an agent ends → logged; the agent still ends | Logged; agent ends | usecase.go:117-126 | UT:204 | asserts-oracle | produces-oracle | asserts-oracle 0.48 | produces-oracle 0.96 | ✅ conforms | escalate (low confidence) |
| BR-11 | An agent counts as stopped only when the stop reached it while its program was still running; a program that already ended on its own keeps "ended by itself" even if a stop arrives just after | Reason "stopped" only for a stop that reached a running program; otherwise "ended by itself", no signal | usecase.go:18-51, 133-136, 200-207 | UT:578-614 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | diverges 0.51 | 🔴 violation | escalate (violation) |
| BR-12 | Once the Daemon is asked to stop, it refuses new agents ("daemon is stopping") and stops every agent it owns, including one whose start was in progress | Refusal; every owned agent, in-flight ones included, ended before the Daemon exits | usecase.go:86-93, 169-173, 230-255 | UT:532-592, AT:734 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.56 | ✅ conforms | escalate (low confidence) |
| NFR-1 | Live output reaches a watcher with no perceptible delay (< 100 ms locally) | < 100 ms | usecase.go:84-96, domain.go:233-242 | — | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.28 | 🟡 partial | escalate (low confidence) |
| NFR-2 | Reachable only through the Daemon's owner-only private address; agents run as the Developer | Socket-only, no privilege change | delivery.go:183-192, daemon.go:96-110 | — (inherited F0 tests) | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.57 | 🟡 partial | escalate (low confidence) |

Not extracted: NFR "Compatibility: macOS first; Linux best-effort" (not statically verifiable beyond
`process_proxy.go:77` EIO→EOF mapping) and "Analytics: N/A".

### Notes (rechecks and escalations)

- **AC-2 / AC-4 / AC-41 (Jev "diverges", low confidence 0.12–0.39).** Reviewer re-traced each path:
  `filepath.Base("sleep") == "sleep"` (domain.go:102); `DefaultTerminalSize{80,24}` → `Winsize{Cols:80, Rows:24}`
  and `stty size` prints `rows cols` = `24 80` (also pinned by `process_proxy_test.go:56`); `ListAgents` filters
  by project server-side and `agentLine` prints `running` (agent.go:184). The mapped acceptance tests pass
  (AC-REPORT). Reviewer believes these are false Jev violations; status left as Jev returned, escalated.
- **AC-3/5/9/15/16/25/35/37/42/43, BR-1 (unclear by Jev).** Narrow code refs; every one is traced to
  `produces-oracle` by the reviewer and its acceptance test passes. No action beyond confirmation.
- **BR-3 (shadow `shallow`).** No test pins the 5-second grace: the AC only asserts "< 10 s" and the unit test uses
  millisecond graces. A grace of 9 s would still be green. Code does use 5 s (`delivery.go:17`).
- **BR-8 (shadow `diverges`, Jev `produces-oracle 0.15`).** "Stop every running agent" does not hold for an agent
  whose start is in flight or arrives while `StopAll` runs: `StopAll` snapshots the live map once
  (`usecase.go:178-183`) and the server keeps accepting `StartAgent` until the hooks return (`daemon.go:113-118`).
  Confirmed with a throw-away probe: an agent started 100 ms into `StopAll` was still live after `StopAll`
  returned. Raised as an Important finding in REVIEW-REPORT.md. Status left as Jev returned.
- **AC-1 (data race).** `Start` returns `domain.ToDto()` after launching the waiter that calls
  `domain.MarkExited` (`usecase.go:115` vs `usecase.go:128`). Confirmed by `go test -race` with a probe; see
  REVIEW-REPORT.md. The acceptance test still asserts the oracle ("running or exited").

### Round 2 notes (HEAD `fc2c033`)

- **Decision recorded — AC-2, AC-4, AC-41 are false positives.** main-agent judged (round 2), concurring with the
  reviewer's round-1 recheck, that Jev's low-confidence "diverges" picks on AC-2, AC-4 and AC-41 are false
  positives: each mapped acceptance test asserts the oracle and passes, and the traced code produces it. The
  Status column keeps Jev's output as the script requires; for the feature gate these three count as conforming.
- **AC-46 (shadow test `shallow`).** The acceptance test proves the refusal and that the stubborn agent's program
  is gone after the Daemon exits, but does not check the agents its retry loop may have started before the
  signal was handled ("no program is left running" covers them too). The refused start itself never spawns a
  program (refused at usecase.go:84-86 before `proxy.Start`).
- **BR-11 (Jev "diverges", 0.51).** Reviewer re-traced: `requestStop` and `markProgramEnded` race on one CAS
  (usecase.go:37-46); the waiter marks the end right after `Wait` returns (usecase.go:133-136), and `Stop` on an
  ended program waits for the record without signalling (usecase.go:200-207). Unit tests pin both outcomes.
  Reviewer believes produces-oracle; left as Jev returned, escalated.
- **BR-12 (shadow code `diverges`).** Refusal and the in-flight registration check are correct, but `StopAll`
  does not wait for an in-flight start it refused: the refused `Start` stops its own agent with the *request*
  context and the 5 s grace (usecase.go:161-167), while the daemon's stop hook has already returned
  (`TestAgentUseCase_StopAll_RefusesNewAgentsWhileStopping` itself calls `StopAll` to completion before the
  in-flight start proceeds, usecase_test.go:565-566). Raised as R2-1 in REVIEW-REPORT.md. The unit test is
  shallow for this clause: it asserts the refusal and the TERM signal, not that the agent has ended when
  `StopAll` returns.

### Round 3 notes (HEAD `750d462`)

- **BR-12 re-audited.** `Start` registers itself in a `WaitGroup` under the same mutex that guards `stopping`
  (usecase.go:86-93); `StopAll` sets `stopping`, waits for every accepted start to register (usecase.go:231-234),
  then snapshots and stops all live agents with its own deadline. The unit test now asserts that `StopAll` does
  not return while a start is in flight and that the in-flight program's exit is recorded (forced by `StopAll`'s
  budget) before it returns. Shadow and Jev agree: conforms (Jev code confidence 0.56 → escalate, low confidence).
  This replaces the round-2 note on BR-12.
- **Observation (not a clause verdict).** A start refused *while in flight* still leaves an agent record (exited,
  stopped), although the client was told "daemon is stopping". The PRD's "failed start records nothing" edge case
  lists other causes only, so this is not a violation; raised as a spec gap / Nit in REVIEW-REPORT.md (R3-2).

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| proto `Agent.exit_reason` = `PROCESS_EXITED` / `STOPPED` (domain.go:51-55, usecase.go:111-114) | Distinguishes a stopped agent from one that ended by itself; PRD only names the "interrupted by restart" reason | undocumented (ARCH-designed; consider a PRD rule) |
| proto `created_at_unix_milli` / `exited_at_unix_milli` (delivery.go:59-67) | Exposes start and end times | undocumented |
| `cajex agent stop` prints the agent row (cmd/cajex/agent.go:146-154) | PRD only requires success | undocumented (harmless) |

No orphan matches an Out of Scope item (no project check, worktree, token, restart, or persisted output).

## Summary

- Conforms: 43/60 clauses ✅ (72%) by Jev status; 46/60 (77%) counting AC-2, AC-4, AC-41 as conforming per
  the recorded main-agent decision
- Violations: AC-2, AC-4, AC-41 (judged false positives by main-agent and reviewer); BR-11 (Jev 0.51, reviewer
  recheck says false positive — escalated)
- Mis-asserted: none by status (reviewer shadow flags BR-3 and AC-46 tests as shallow)
- Partial: NFR-1, NFR-2
- Gaps: none
- Unclear: AC-3, AC-5, AC-9, AC-15, AC-16, AC-25, AC-35, AC-37, AC-42, AC-43, BR-1
- Orphans: 3 (all undocumented, none out of scope)
- Jev: ran on 60 clauses
- Needs James: BR-11 (violation, 0.51); AC-46 (disagree); BR-12 (low confidence, round 3); AC-2, AC-4, AC-41 resolved by main-agent
  decision (false positives, round 2); AC-3, AC-5, AC-9, AC-15, AC-16, AC-25, AC-35,
  AC-37, AC-42, AC-43, BR-1, BR-3, BR-8 (disagree); AC-1, AC-6, AC-7, AC-8, AC-10, AC-14, AC-17, AC-22, AC-23,
  AC-24, AC-30, AC-33, AC-39, BR-2, BR-10, NFR-1, NFR-2 (low confidence)
