# Contract Traceability Matrix — Agent Session Resume and Delete Project

Contract: PRD.md (v1.0, US-01 … US-04, §4 rules and edge cases, §6 NFR)
Design map: ARCH.md (§7 Traceability)
Implementation: `internal/agent`, `internal/project`, `internal/orchestrator`, `internal/infrastructure/{agentprogram/claudecode,filesystem,sqlite}`, `cmd/cajex`, `tui/`
Evidence: AC-REPORT.md (29/29 PASS; re-recorded at `980eb95` after fix round 1); round 1 re-ran at HEAD `2757a29`: `go test -tags acceptance -run TestSessionResume ./test/acceptance/` → ok (26.9 s); `go build/vet/test ./...` green.
Oracle: Acceptance Criteria (36 scenarios, incl. US-05 since round 3) + 6 business rules + 3 edge cases + 5 NFR = 50 clauses
Reviewer: Claude Opus 5.5 (Claude Code), fresh context; author program Antigravity. Jev: jev-latest.

**Ceiling:** static conformance audit. Oracles were derived from the PRD before the code was read; test and code were
each judged against the oracle. The only test run was the feature's own acceptance suite (corroboration, not verdict).

## Clauses

`Test audit` / `Code audit` are the reviewer's shadow verdict (recorded before Jev ran). `Jev test` / `Jev code`,
`Status` and `Route` are copied from `jev_audit.py` as returned.

Test file abbreviation: `SR` = `test/acceptance/session_resume_test.go`.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| US01-1 | A running agent is resumable after the Daemon is stopped and started again | lead listed exited and resumable | stop_usecase.go:116 (StopAll → daemon stop), usecase.go:54 (markProgramEnded → daemon_stopped), domain.go:217 (IsResumable) | SR:434 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.43 | ✅ conforms | escalate (low confidence) |
| US01-2 | A running agent is resumable after the Daemon went away without stopping | lead listed exited, interrupted by the restart, resumable | query_usecase.go:147 (RecoverAfterRestart → MarkInterrupted) | SR:447 | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.23 | ✅ conforms | escalate (low confidence) |
| US01-3 | A frozen agent is resumable after a restart | frozen lead listed resumable | stop_usecase.go:116, domain.go:217 | SR:460 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.13 | ❔ unclear | escalate (disagree) |
| US01-4 | An agent of a program that cannot resume stays interrupted | Junie rev exited, not resumable; tile says "cannot be resumed" | domain.go:217; tui/window/dto.go ResumeLabel; tui/agents/agents_page_view.go:78 | SR:472 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.33 | ✅ conforms | escalate (low confidence) |
| US01-5 | An agent the Developer stopped is not resumable | listed stopped, not resumable | usecase.go:43-66 (stop kind kept) | SR:489 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.53 | ✅ conforms | escalate (low confidence) |
| US01-6 | An agent that ended on its own is not resumable | listed ended, not resumable | usecase.go:54 | SR:503 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.59 | ✅ conforms | escalate (low confidence) |
| US01-7 | An agent recorded before this change is not resumable | interrupted by restart, not resumable | entity.go ProgramSessionID empty; domain.go:217 | SR:517 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.91 | ✅ conforms | accept |
| US02-1 | Resuming a Project returns each agent to the same conversation in the same folder | lead running, same id/name/folder; program continues prior conversation; task not repeated; result "resumed" | resume_usecase.go:14; claudecode/agent_program_proxy.go:244 (`--resume <id>`, no task) | SR:537 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.73 | ✅ conforms | recheck |
| US02-2 | A resumed Sub-agent keeps its place in the team | lead before coder; coder keeps parent/role/depth; can message/report to lead; lead can stop coder | domain.go:240 (CompareResumeOrder); resume_usecase.go:61 | SR:556 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.41 | ❔ unclear | escalate (disagree) |
| US02-3 | An agent that cannot be resumed is skipped and reported | lead running; Junie rev stays interrupted; result lists rev not resumable | resume_usecase.go:62-68 | SR:596 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.49 | ✅ conforms | escalate (low confidence) |
| US02-4 | An agent whose folder is gone is skipped and reported | coder stays exited and resumable; result: not resumable, folder gone | resume_usecase.go:69-75 | SR:617 | asserts-oracle | produces-oracle | mis-asserted 0.31 | produces-oracle 0.83 | 🟠 mis-asserted | escalate (disagree) |
| US02-5 | Agents beyond the Concurrency Cap wait in the Spawn Queue | 2 running, 3rd queued #1; when one ends the queued one starts and continues its own conversation | resume_usecase.go:110-130; domain.go:165 (Resume = session != "") | SR:635 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.59 | ✅ conforms | escalate (low confidence) |
| US02-6 | A closed Project is refused | refused "the project is not open"; lead stays resumable | resume_usecase.go:31-33 | SR:679 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.60 | ✅ conforms | recheck |
| US02-7 | A Project with nothing to resume | nothing started; result says no agent to resume | resume_usecase.go:47-58; cmd/cajex/project.go:170 | SR:693 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.95 | ✅ conforms | accept |
| US02-8 | Running agents are left alone | coder running; lead same program | resume_usecase.go:40-46 (only interrupted considered) | SR:715 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.72 | ✅ conforms | recheck |
| US02-9 | An agent may not resume a Project | refused "this action is for the Developer only" | cmd/cajex/daemon.go:186 (not in subtreeProcedures) | SR:737 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.80 | ✅ conforms | recheck |
| US02-10 | The Terminal UI offers the resume when a Project with resumable agents is opened | TUI asks to resume the 2 agents; nothing resumed before confirm | tui/frame.go:203; tui/frame_actions.go:108 | SR:752 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.93 | ✅ conforms | accept |
| US02-11 | The Developer declines the offered resume | agents stay resumable; can resume later from TUI | tui/frame_input.go:195; frame_actions.go:125 (ctrl+r) | SR:776 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.93 | ✅ conforms | accept |
| US02-12 | A resumed agent is resumable again after the next restart | lead resumable; resume continues same conversation | domain.go:251 (FixProgramSession keeps id); usecase.go:54 | SR:812 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.71 | ✅ conforms | recheck |
| US03-1 | A waiting agent starts once its Project is opened after a restart | tester running after open | stop_usecase.go:122 (records stay queued); query_usecase.go:155; project_listener_usecase.go:9 | SR:838 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.39 | ✅ conforms | escalate (low confidence) |
| US03-2 | A waiting agent still waits while its Project is closed | tester queued #1 | query_usecase.go:155 | SR:852 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.32 | ✅ conforms | escalate (low confidence) |
| US03-3 | Waiting agents keep their order | a #1, b #2 | query_usecase.go:155; sqlite/agent_repository.go:65 (created_at, id) | SR:870 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | unclear 0.44 | ❔ unclear | escalate (disagree) |
| US04-1 | Deleting a Project forgets it and its agents | shop, its agents, messages not listed; folder and worktrees on disk | project/usecase.go:216; agent/project_listener_usecase.go:15; orchestrator/usecase.go:234; tui/frame_actions.go:196 | SR:892 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.83 | ✅ conforms | recheck |
| US04-2 | A wrong name cannot confirm | confirmation not accepted; shop listed | tui/frame_actions.go:222 | SR:918 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.89 | ✅ conforms | accept |
| US04-3 | A Project with a running agent is not deleted | refused "project shop still has active agents; stop them first" | project/usecase.go:241-247; agent/project_listener_usecase.go:22 | SR:933 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.85 | ✅ conforms | accept |
| US04-4 | A Project with a waiting agent is not deleted | same refusal | same (queued counted) | SR:952 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.91 | ✅ conforms | accept |
| US04-5 | An open Project with no active agent is closed and deleted | not listed; Terminals ended | project/usecase.go:216-231 (close listeners) | SR:969 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.23 | ✅ conforms | escalate (low confidence) |
| US04-6 | Resumable agents are forgotten with their Project | shop and agents not listed | as US04-1 | SR:988 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.80 | ✅ conforms | recheck |
| US04-7 | Cancelling changes nothing | shop listed, unchanged | tui/frame_input.go (form esc) | SR:1005 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.63 | ✅ conforms | recheck |
| US05-1 | An OpenCode agent continues its conversation | oc running; OpenCode continues the conversation oc started with; task not repeated | opencode/agent_program_proxy.go:63-132 (`--session ses_…`, no `--prompt` on resume) | SR:952 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.85 | ✅ conforms | accept |
| US05-2 | An Antigravity agent whose conversation was found continues it | ag running; Antigravity continues that conversation; task not repeated | antigravity proxy Prepare snapshot + FindSession; agent/usecase.go:415 discovery → FixProgramSession; `--conversation <id>`, no `-i=` | SR:972 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.35 | ✅ conforms | escalate (low confidence) |
| US05-3 | An Antigravity agent whose conversation was not found cannot be resumed | exited, not resumable; resume reports not resumable | no session → IsResumable false | SR:994 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.27 | ✅ conforms | escalate (low confidence) |
| US05-4 | Two Antigravity agents whose conversations cannot be told apart cannot be resumed | neither resumable | FindSession ambiguous, both claimed as contested | SR:1012 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.51 | ✅ conforms | escalate (low confidence) |
| US05-5 | A Codex agent cannot be resumed | exited, not resumable | agentprogram/domain.go capability `Resumable=false` | SR:1033 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.67 | ✅ conforms | recheck |
| US05-6 | Two Antigravity agents in one folder are never handed each other's conversation | neither tester nor coder resumable | FindSession contender rule → ambiguous for both | SR:1033 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.80 | ✅ conforms | recheck |
| US05-7 | An Antigravity agent whose conversation list could not be read at the start cannot be resumed | ag exited, not resumable | Prepare stores no entry on a read error; FindSession → ambiguous | SR:1055 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.68 | ✅ conforms | recheck |
| BR-1 | (amended f5d13e7) Program Session fixed at start (Claude Code, OpenCode) or found after (Antigravity: the one new conversation for the folder after the agent started, and the agent is the only waiting Antigravity agent in that folder that started before it appeared; unreadable list at start → none); kept for life; a resume always continues it | one conversation id per agent; never a wrong one | domain.go:251; opencode proxy:63-132; antigravity/agent_program_proxy.go:193-340; session_store.go:30-60; agent/usecase.go:286, :415 | SR:812, SR:1012-1072; antigravity/agent_program_proxy_test.go:433 | asserts-oracle | produces-oracle | asserts-oracle 0.80 | produces-oracle 0.76 | ✅ conforms | recheck — round 4 |
| BR-2 | Resumable Agent definition | resumable iff exited by restart/Daemon stop, Resumable program, session recorded | domain.go:210-235 | domain_test.go:268 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.95 | ✅ conforms | accept |
| BR-3 | Daemon stop: ended by the Daemon stop; waiting stay waiting | reason daemon_stopped; queued records unchanged | stop_usecase.go:116-140 | SR:434, SR:852 | asserts-oracle | produces-oracle | asserts-oracle 0.72 | produces-oracle 0.51 | ✅ conforms | escalate (low confidence) |
| BR-4 | Daemon start: active → interrupted; waiting back in queue **in original order** | queue order after restart = queue order before | query_usecase.go:147-180 (sort by CompareQueueOrder); domain.go:259 (QueuedAt, fallback created_at); usecase.go:136 (strictly increasing QueuedAt) | project_listener_usecase_test.go:32; SR:870 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.59 | ✅ conforms | escalate (low confidence) — round 2 |
| BR-5 | Resume a Project (Developer only, open, parents first, cap, skip+reason, identity kept, new token, no task, exit cleared) | as stated | resume_usecase.go:14-139; domain.go:256 | resume_usecase_test.go:32-130 | asserts-oracle | produces-oracle | asserts-oracle 0.52 | produces-oracle 0.31 | ✅ conforms | escalate (low confidence) |
| BR-6 | Delete Project (refuse while active, close if open, forget agents/messages/links, disk untouched, CLI same) | as stated | project/usecase.go:216-260; listeners | project/usecase_test.go:158; SR:892-1003 | asserts-oracle | produces-oracle | shallow 0.21 | produces-oracle 0.67 | 🟠 mis-asserted | escalate (disagree) |
| EC-1 | Same Project resumed twice at once: every agent once | each agent resumed once | resume_usecase.go:76-110 (`resuming` set) | resume_usecase_test.go:267 | asserts-oracle | produces-oracle | asserts-oracle 0.84 | produces-oracle 0.80 | ✅ conforms | recheck |
| EC-2 | Program cannot be started on resume: reported with start error, **stays resumable** | outcome failed; agent remains resumable (also after waiting in the queue) | resume_usecase.go:130-139 (direct); usecase.go:342-380 (queued: folder re-checked, failure → MarkInterrupted) | resume_usecase_test.go:176, 201 | asserts-oracle | produces-oracle | asserts-oracle 0.63 | produces-oracle 0.41 | ✅ conforms | escalate (low confidence) — round 2 |
| EC-3 | Daemon stopped while a resumed agent runs: resumable again | resumable | usecase.go:54; domain.go:251 | resume_usecase_test.go:210; SR:812 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.31 | ✅ conforms | escalate (low confidence) |
| NFR-1 | Resume and Delete Project are Developer-only | agent call refused "this action is for the Developer only" | cmd/cajex/daemon.go:186 | SR:737 (resume only; delete-by-agent not tested) | shallow | produces-oracle | asserts-oracle 0.72 | produces-oracle 0.72 | ✅ conforms | escalate (disagree) |
| NFR-2 | (amended b143f80) Resumed agent's token newly issued; a pre-restart token is usable again only for the same agent while it runs again and only from inside that agent's own process tree, so it grants nothing extra | old token grants nothing the new one does not | orchestrator/usecase.go:44-62; launch.go (new token per launch) | — | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.28 | 🟡 partial | escalate (low confidence) — round 2 |
| NFR-3 | Conversation id never shown in the TUI | no session id in any TUI view | tui/window/dto.go (no field); tui/client/daemon_proxy.go | — | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.87 | 🟡 partial | accept |
| NFR-4 | A pre-change store keeps working; agents have no Program Session | old rows load, not resumable | entity.go:36; AutoMigrate | SR:517 | asserts-oracle | produces-oracle | asserts-oracle 0.57 | produces-oracle 0.87 | ✅ conforms | escalate (low confidence) |
| NFR-5 | Daemon start time not noticeably changed by re-queueing | in-memory O(n) enqueue | query_usecase.go:155 | — | no-test | produces-oracle | not run | not run | 🟡 partial | — |

### Notes on recheck / escalate rows

- The `low confidence` escalations are mostly paths that span several files (stop → waiter → recorder → domain); Jev
  agreed with the shadow on every one. The feature's acceptance suite is green at HEAD (`2757a29`), which corroborates
  every AC row.
- **US02-4 / BR-6 (Jev: mis-asserted / shallow, low confidence):** re-read. US02-4's test asserts all four parts of
  the oracle (outcome not resumable, reason "its folder is gone", still exited and resumable, program not started).
  BR-6 is covered across `project/usecase_test.go` and SR:892-1003 (refusal running/waiting, open project closed,
  agents and messages gone, folders and worktrees kept, CLI `project remove`). The reviewer's shadow stands at
  asserts-oracle; Status kept as Jev returned it.
- **US01-3, US02-2, US03-3 (Jev: unclear):** code paths re-read; the acceptance tests are green and assert the
  oracle. Shadow: conforms.
- **BR-4, EC-2, NFR-2 (shadow: diverges; Jev disagreed):** the reviewer traced concrete divergences, reported as
  review findings in `REVIEW-REPORT.md`:
  - BR-4 → R1-3: re-enqueue order is `created_at`, not the queue order (a resumed, older agent queued behind a newer
    spawn jumps ahead after a restart).
  - EC-2 → R1-2: a resumed agent that waited in the Spawn Queue and then fails to start is recorded `start_failed`
    and is no longer resumable; the folder check is also skipped on that path.
  - NFR-2 → R1-5: the token key persists and tokens are not bound to a launch, so a pre-restart token is accepted
    again once its agent is resumed (only for callers outside any agent tree, who are already the Developer). ARCH §6
    accepts this; PRD §6 says the opposite. Spec/design mismatch for main-agent to settle.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| cmd/cajex/agent.go:198-210 | `cajex agent list` shows `daemon stopped` in the exit column and `resumable` in the note column | undocumented (consistent with the feature; not out of scope) |
| tui/frame_actions.go:113-118 | the resume offer also appears when the Developer chooses an already open Project with resumable agents in the switcher | undocumented (fits "makes it the Current Project"; PRD §5 says "opening it") |
| internal/orchestrator/usecase.go:246 | `ProjectUnregistered` also clears the project's message-rate state | undocumented, benign |

No out-of-scope item (auto resume, Scrollback persistence, other programs resumable, deleting folders/worktrees) is
implemented.

## Round 2 (HEAD `980eb95`)

Re-audited only the rows the fix round touched (BR-4, EC-2, NFR-2); the rest are unchanged from round 1 and the
acceptance suite was re-recorded 29/29 green by ac-agent at `980eb95`; unit tests and `golangci-lint run` green here.

- BR-4 now conforms: `QueuedAt` is persisted (GORM AutoMigrate column), strictly increasing within a Daemon run, and
  re-enqueue sorts by it. A probe (via `go test -overlay`, worktree untouched) confirmed SQLite keeps nanoseconds, so
  the 1 ns tie-break survives the store.
- EC-2 now conforms: a queued resumed agent whose folder is gone or whose program fails returns to interrupted and
  resumable; the next queued agent is tried.
- NFR-2 was amended in PRD §6 to ARCH §6's rule. Note (shadow recorded before this note): Authenticate also accepts
  the old token from a caller outside every agent tree (`caller.AgentID == ""`), which the amended wording "only from
  inside that agent's own process tree" does not mention. Such a caller is the Developer, so "grants nothing extra"
  holds; the wording is reported as review Nit R2-2.

## Round 3 (HEAD `cdea325`, owner decision change 2)

Audited the new US-05 scenarios and the amended BR-1; re-checked NFR-2 wording (595739b). AC-REPORT.md records
34/34 at `34ab1c5`; build, vet, unit tests and `golangci-lint run` green here at `cdea325`.

- US05-1 … US05-5 conform: the acceptance tests assert each oracle and the code produces it on those paths.
- **BR-1 (shadow: diverges; Jev disagreed):** two probes (via `go test -overlay`, worktree untouched) against the
  Antigravity proxy:
  - a read error when `Prepare` takes its snapshot leaves an **empty** snapshot, so a conversation that existed before
    the start (the Developer's own, in that folder) is later "found" as the agent's → review R3-2;
  - tester starts, coder starts in the same folder, coder's conversation appears, tester polls first → tester is
    handed coder's conversation and coder then gets tester's → review R3-1. This one meets BR-1's literal wording
    ("exactly one new … no other agent claimed it"), so the rule itself needs tightening (spec gap).
- NFR-2 wording now matches the code ("never from another agent's process tree"); BRIEF numbering fixed.

## Round 4 (HEAD `ef3e4cc`; US-05 scope round 1, BRIEF Assumption 12)

Audited the two new US-05 scenarios and the amended BR-1 (f5d13e7). AC-REPORT.md records 36/36 at `6c50800`; build,
vet, unit tests and `golangci-lint run` green here. The round-3 probes (overlay, worktree untouched) now answer
`ambiguous` for both shared-folder agents and for the agent whose snapshot failed, so the BR-1 divergence is gone.

## Summary

- Conforms: 45/50 clauses ✅ (90 %) — Status as returned by Jev (round 4 adds US05-6, US05-7; BR-1 agreed)
- Violations: none
- Mis-asserted: US02-4, BR-6 (Jev low-confidence; reviewer re-read and disagrees)
- Partial: NFR-2, NFR-3, NFR-5
- Gaps: none
- Unclear: US01-3, US02-2, US03-3 (corroborated green by the acceptance suite)
- Orphans: 3 (benign)
- Jev: ran on 42 / 3 / 6 / 3 clauses in rounds 1–4 (NFR-5 not run)
- Needs James: the `escalate` rows (low confidence on multi-file paths, Jev agreeing with the shadow) and the
  disagreements US02-4 / BR-6 / US01-3 / US02-2 / US03-3, all corroborated by the green acceptance suite
