# Contract Traceability Matrix — Hook-reported Program Sessions

Contract: PRD.md (v1.0, §3 Gherkin scenarios + §4 Non-functional)
Design map: ARCH.md (§7 Traceability)
Evidence: AC-REPORT.md (25/25 scenarios PASS at 83c8a71 + acceptance tests)
Implementation: `cmd/cajex/report_session.go`, `internal/agent/`, `internal/orchestrator/`,
`internal/infrastructure/agentprogram/{claudecode,codex,antigravity,opencode,launch}/`
Reviewed HEAD: 666869f
Oracle: Acceptance Criteria (23 scenarios + 3 NFR = 26 clauses; the Scenario Outline counts as one clause)
Reviewer: review-agent (Claude Opus 5.5; the author was an Antigravity agent)

> Ceiling: a **static** conformance audit. Each clause's oracle was written from PRD.md before any code or test was
> opened; the test and the code were then judged against that oracle independently. No new probes were written or
> run. Unit tests of the changed packages were run once as a sanity signal (green); the acceptance suite result is
> taken from AC-REPORT.md.

## Clauses

`Test audit` / `Code audit` are Claude's shadow verdict, recorded before Jev ran. `Jev test` / `Jev code` / `Status` /
`Route` are `jev_audit.py` output, copied as returned.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| US01-1 | A Claude Code agent that cleared its conversation is resumed into the new one | After restart + resume, Claude Code continues B (not A); first task not given again | `cmd/cajex/report_session.go:67-70`, `internal/agent/session_report_usecase.go:11-35`, `internal/infrastructure/agentprogram/claudecode/agent_program_proxy.go:107-116` | `test/acceptance/session_report_test.go:266-281` | asserts-oracle | produces-oracle | shallow 0.28 | produces-oracle 0.64 | 🟠 mis-asserted | escalate (disagree) |
| US01-2 | A Claude Code agent that never reported is resumed into its launch session | Resume continues A | `internal/agent/usecase.go` launch → `FixProgramSession` (`internal/agent/domain.go:299`) | `session_report_test.go:283-292` | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.40 | ✅ conforms | escalate (low confidence) |
| US01-3 | An OpenCode agent is resumed into the session it reported | OpenCode continues ses_B | `report_session.go:80-81`, `opencode/agent_program_proxy.go:67-118,140-195` | `session_report_test.go:294-306` | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.60 | ✅ conforms | recheck (mid confidence) |
| US01-4 | A reported session survives a Daemon that went away without stopping | After a kill + start and resume, Claude Code continues B | `session_report_usecase.go:29-33` (record written before the RPC answers) | `session_report_test.go:308-318` | asserts-oracle | produces-oracle | asserts-oracle 0.84 | not-implemented 0.05 | ❌ gap | escalate (disagree) |
| US01-5 | A resumed agent keeps reporting | After the second restart, Claude Code continues C | `session_report_usecase.go:22-27`; `runningAgent.lastReportSeq` zero per launch (`internal/agent/usecase.go:37-38,264-269`) | `session_report_test.go:320-335` | asserts-oracle | produces-oracle | asserts-oracle 0.92 | unclear 0.48 | ❔ unclear | escalate (disagree) |
| US02-1 | An Antigravity agent that reported its conversation is resumed into it | ag running; Antigravity continues C; first task not given again | `report_session.go:76-79`, `antigravity/agent_program_proxy.go:147-163,205-212` | `session_report_test.go:339-353` | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.71 | ✅ conforms | recheck (mid confidence) |
| US02-2 | Two Antigravity agents in one folder are each resumed into their own conversation | ag1 continues C1, ag2 continues C2 | `internal/orchestrator/usecase.go:385-391` (agent id from token claims only); discovery deleted | `session_report_test.go:355-387` | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.37 | ❔ unclear | escalate (disagree) |
| US02-3 | An Antigravity agent that never reported cannot be resumed | Listed exited + not resumable; project resume reports it not resumable | `internal/agent/domain.go:247-252` (`IsResumable` needs a session) | `session_report_test.go:389-402` | asserts-oracle | produces-oracle | asserts-oracle 0.71 | unclear 0.53 | ❔ unclear | escalate (disagree) |
| US02-4 | Antigravity's own conversation list is not used | Unreported agent stays not resumable despite a list entry | `antigravity/session_store.go` deleted; no `FindSession` anywhere | `session_report_test.go:404-415` | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.52 | ✅ conforms | escalate (low confidence) |
| US02-5 | The Antigravity hook always answers with an empty object | stdout `{}`, exit 0, whether or not the report was taken | `report_session.go:50-52` (deferred `{}` on every path after flag parsing) | `session_report_test.go:417-436` | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.92 | ✅ conforms | accept |
| US03-1 | A Codex agent that reported its session is resumed into it | cx running; Codex told to resume X; first task not given again | `codex/agent_program_proxy.go:62-68,97-100`; `internal/agentprogram/domain.go` Codex `Resumable: true` | `session_report_test.go:441-455` | asserts-oracle | produces-oracle | shallow 0.20 | produces-oracle 0.84 | 🟠 mis-asserted | escalate (disagree) |
| US03-2 | A Codex agent that never reported cannot be resumed | Listed exited + not resumable | `domain.go:247-252` (Codex fixes no session at launch) | `session_report_test.go:457-466` | asserts-oracle | produces-oracle | asserts-oracle 0.84 | unclear 0.40 | ❔ unclear | escalate (disagree) |
| US03-3 | Junie stays not resumable | Listed exited + not resumable | `internal/agentprogram/domain.go` Junie `Resumable` false | `session_report_test.go:468-477` | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.64 | ✅ conforms | recheck (mid confidence) |
| US04-1 | An older report never replaces a newer one | Older report not recorded; resume continues B | `session_report_usecase.go:22-25` | `session_report_test.go:483-497` | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.77 | ✅ conforms | recheck (mid confidence) |
| US04-2 | Repeating the same session changes nothing | lead still has B | `domain.go:308-314` (same id → unchanged) | `session_report_test.go:499-510` | asserts-oracle | produces-oracle | asserts-oracle 0.75 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) |
| US04-3 | A report without an Agent Token is refused | Refused as unauthenticated; no session changes | `internal/orchestrator/delivery.go:85-91,180-194`, `usecase.go:47-63` | `session_report_test.go:512-524` | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.79 | ✅ conforms | recheck (mid confidence) |
| US04-4 | A session that does not look like a conversation id is refused | Refused as invalid argument; resume continues A | `domain.go:92-117` (`NewProgramSessionIDVo`) | `session_report_test.go:526-539` | asserts-oracle | produces-oracle | asserts-oracle 0.67 | produces-oracle 0.24 | ✅ conforms | escalate (low confidence) |
| US04-5 | Session ids of every program are accepted (Outline: UUID, `ses_…`) | Both recorded | `domain.go:92-117` | `session_report_test.go:541-555` | asserts-oracle | produces-oracle | asserts-oracle 0.76 | produces-oracle 0.21 | ✅ conforms | escalate (low confidence) |
| US04-6 | A report for an agent that has ended is refused | Refused; session unchanged | `orchestrator/usecase.go:55-58` (exited → token invalid); `session_report_usecase.go:18-21` | `session_report_test.go:557-570` | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.63 | ✅ conforms | recheck (mid confidence) |
| US05-1 | The Daemon cannot be reached | Exit 0; Claude Code/Codex print nothing; Antigravity prints `{}` | `report_session.go:86-95` | `session_report_test.go:587-599` | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) |
| US05-2 | A Claude Code sub-agent's session is ignored | lead keeps A | `report_session.go:67-70` | `session_report_test.go:601-611` | asserts-oracle | produces-oracle | asserts-oracle 0.71 | produces-oracle 0.40 | ✅ conforms | escalate (low confidence) |
| US05-3 | A nested Codex session is ignored | cx's session does not change | `report_session.go:71-75` | `session_report_test.go:613-633` | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.87 | ✅ conforms | accept |
| US05-4 | Hooks are installed only where Cajex installs launch files today | Session hook in the agent's own launch settings; Developer's Claude Code settings unchanged | `claudecode/agent_program_proxy.go:103-125` | `session_report_test.go:635-650` | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.96 | ✅ conforms | accept |
| NFR-1 | A session hook finishes within 2 seconds even when the Daemon does not answer | Hook ends < 2 s with an unreachable Daemon | `report_session.go:22,86` (1.8 s RPC timeout) | `session_report_test.go:70-78` (every hook run timed) | asserts-oracle | produces-oracle | asserts-oracle 0.72 | unclear 0.52 | ❔ unclear | escalate (disagree) |
| NFR-2 | A repeated report of the same session does not write the agent record | No record write on a same-id report | `session_report_usecase.go:26-33` | `internal/agent/session_report_usecase_test.go:20-76` | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.97 | ✅ conforms | accept |
| NFR-3 | Session ids are handed back to the program as one separate argument on resume | `--resume <id>`, `--session <id>`, `--conversation <id>`, `codex resume … <id>`, each id its own argv element | claudecode `:142-150`, codex `:97-100`, antigravity `:205-212`, opencode `:97-108` | `session_resume_test.go:399-407`, `session_report_test.go:186-198` | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.75 | ✅ conforms | recheck (mid confidence) |

### Recheck notes (status left as the script set it)

- **US01-1 / US03-1 (Jev: shallow).** Re-read: `requireContinues` pins `--resume B` as the value after the option,
  no `--session-id`, no `--`, and the task text absent; the scenario also asserts A is absent. `requireCodexResumes`
  pins `resume` first, X last, no `--`, task absent, and the agent is RUNNING. Both tests pin every `Then` line; the
  shadow verdict stays asserts-oracle.
- **US01-4 (Jev: not-implemented 0.05).** Jev was given only the use case; the record is written synchronously by
  `u.records.writeAll` before the RPC answers (`session_report_usecase.go:33`), and the test kills the Daemon
  (`killAndStart`) before resuming. Very low Jev confidence; the shadow verdict is produces-oracle.
- **US01-5 / US02-2 / US02-3 / US03-2 (Jev: unclear).** Re-read: each relies on `IsResumable` (session present) and on
  the agent id coming only from token claims; both are direct. A narrow launch-time race that can lose a Codex
  agent's only SessionStart report is recorded in REVIEW-REPORT.md (it does not change these scenarios' outcomes
  as written).
- **NFR-1 (Jev: unclear).** The RPC timeout (1.8 s) covers dialling the socket; stdin is read before the timer starts,
  which is bounded by the program closing the hook's stdin. Every acceptance hook run asserts < 2 s, including the
  unreachable-Daemon cases.
- **Low-confidence `conforms` rows** were re-read; no divergence found.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| `codex/agent_program_proxy.go:80-89` | Drops a leading `resume`/`fork` word and `--last` from the Developer's Codex options | undocumented in PRD; designed in ARCH §2 (keeps the session Cajex's to set). Not out of scope. |
| `antigravity/agent_program_proxy.go:153-160` | Session handler also on `PreInvocation` (first invocation of each turn) | undocumented in PRD; ARCH §3.5. Supports US-02. |
| `cmd/cajex/report_session.go:41` | `--home <folder>` flag on `report-session` | undocumented in PRD §5 wording (usage line); harmless, mirrors `cajex inbox`. |

No orphan implements a PRD Out-of-Scope item (Junie, OpenCode Turn Reminders, TUI display, resume flow).

## Summary

- Conforms: 16/26 clauses ✅ (62 %) by the script's statuses; 26/26 by the shadow verdict
- Violations: none 🔴
- Mis-asserted: US01-1, US03-1 🟠 (Jev only; shadow re-read finds both tests pin the oracle)
- Partial: none 🟡
- Gaps: US01-4 ❌ (Jev only, confidence 0.05; shadow: produces-oracle)
- Unclear: US01-5, US02-2, US02-3, US03-2, NFR-1 ❔ (Jev only)
- Orphans: 3 (none out of scope)
- Jev: ran on 26 clauses (jev-latest)
- Needs James: US01-1 (disagree), US01-4 (disagree), US01-5 (disagree), US02-2 (disagree), US02-3 (disagree),
  US03-1 (disagree), US03-2 (disagree), NFR-1 (disagree), US01-2, US02-4, US04-2, US04-4, US04-5, US05-1, US05-2
  (low confidence)

**Contract verdict (review-agent):** no violation and no real gap; every disagreement is Jev against a shadow verdict
that was re-read and held. The contract is met for the scenarios as written; the escalated rows are for James's
spot-check, not a fix loop.

---

## Round 2 — PRD amendment a406346 (4 new US-05 scenarios + 1 NFR), HEAD cd56b8b

Evidence: AC-REPORT.md round 2 (28/29 PASS). Oracles written from the amended PRD before reading the new code/tests.
The 26 round-1 clauses were re-run by ac-agent from beneath the program (all PASS); their verdicts above stand.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| US05-5 | A report from another program run beneath the agent is refused | Refused; resume continues A | `internal/agent/domain.go:318-352` (protocol ≠ program) | `session_report_test.go:762-775` | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.84 | ✅ conforms | recheck (mid confidence) |
| US05-6 | A report from a second copy of the agent's own program run beneath it is refused | Refused; ag keeps C | `domain.go:340-347`, `internal/infrastructure/process/process_tree_proxy.go:74-94` | `session_report_test.go:777-791`, `:87-89` — **FAILS** (AC-REPORT round 2) | mis-asserted | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.85 | ✅ conforms | escalate (disagree) |
| US05-7 | The first report made as the program starts is not lost | Codex resumes X | `cmd/cajex/report_session.go:93-115` | `session_report_test.go:793-804`; unit `cmd/cajex/report_session_test.go:295-360` | shallow | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.39 | ✅ conforms | escalate (disagree) |
| US05-8 | An outer Codex thread in the Daemon's environment does not hide a Codex agent's reports | Report recorded; agent resumable into X | `codex/agent_program_proxy.go:100-112`, `pty/process_proxy.go:54-56` | `session_report_test.go:806-817` | asserts-oracle | produces-oracle | asserts-oracle 0.56 | produces-oracle 0.31 | ✅ conforms | escalate (low confidence) |
| NFR-4 | A report made while the Daemon is still registering a just-started agent is retried by the hook for up to 5 seconds | Retries within 5 s, then gives up silently | `report_session.go:93-115` | unit `report_session_test.go:295-360` | asserts-oracle | produces-oracle | shallow 0.15 | produces-oracle 0.28 | 🟠 mis-asserted | escalate (disagree) |

### Round 2 notes

- **US05-6.** Jev scored the script `conforms`, but the test is red on the real run, so that status cannot stand as
  evidence. Shadow verdict: the code produces the oracle for a real second copy (same executable identity nearer than
  the agent's pid → PermissionDenied). The test's "second copy" is `/bin/sh -c '…'`, which is not a copy of the
  `#!/bin/sh` stand-in program (identity shell + script). That makes the test **mis-asserted**: it fails because it
  doesn't model the Given, not because the code is wrong. Fix the test by running the stand-in script itself beneath
  the agent (REVIEW-REPORT R2-1). Main-agent decides, per the escalation rule.
- **US05-7.** The Given ("while the Daemon is still registering") cannot be forced from outside, so the acceptance
  test passes with or without the retry (shallow). The retry is pinned by the unit tests (NFR-4).
- **NFR-4.** Re-read the unit tests: they pin retrying a transient refusal until success, giving up once the window
  ends, and never retrying a non-transient refusal. The shadow verdict asserts-oracle stands against Jev's shallow 0.15.

### Round 2 summary

- New clauses: 5 · conforms by shadow: 5 (code); test issues: US05-6 (mis-modelled, red), US05-7 (non-discriminating)
- Violations: none · Gaps: none
- Needs James: US05-6, US05-7, NFR-4 (disagree), US05-8 (low confidence)
- **Contract verdict (review-agent):** the code meets the amended PRD. US05-6 stays red until its test runs a real
  second copy of the stand-in.

---

## Round 3 — HEAD 5cb1e73

| ID | Change | Test audit | Code audit | Status |
|----|--------|------------|------------|--------|
| US05-6 | Test now starts a real second copy of the stand-in program beneath the agent (`session_report_test.go:84-88,777-791`); code compares image paths (`process_tree_proxy.go:53-67`) | asserts-oracle | produces-oracle | ✅ conforms (shadow; Jev not re-run — round-2 Jev already read conforms and the only change is the test's Given; the reviewer ran the test at 5cb1e73: PASS) |

All other clauses unchanged since round 2; `TestSessionReport` acceptance re-run by the reviewer at 5cb1e73: PASS.

**Contract verdict (review-agent, round 3):** the code meets the amended PRD at 5cb1e73. No violations, no gaps, no red
acceptance scenarios. The escalated rows (Needs James, rounds 1–2) are left for spot-checks; they do not block.
