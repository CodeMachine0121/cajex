# Contract Traceability Matrix — Agent Wake

Contract: PRD.md (v1.0, approved 2026-12-24)
Design map: ARCH.md
Implementation: `internal/orchestrator/agent_wake_*.go`, `internal/agent`, `internal/agentprogram`, `internal/infrastructure/agentwake/*`,
`internal/infrastructure/agentprogram/*`, `cmd/cajex/{inbox,codex_host,daemon}.go`, `tui/`
Evidence: `AC-REPORT.md` (34/34 scenarios PASS at `ea27d69`), `AC-PLAN.md`
Reviewed commit: `997e4da` (code unchanged since `ea27d69`)
Oracle: Acceptance Criteria (34 scenarios) + business rules and edge cases of §4 + §5 + §6 — 58 clauses

**Ceiling.** Static conformance audit: each clause's expected outcome was written from the PRD before any code was
opened, then the mapped test and the production code path were judged against it separately. No scenario was invented
or executed; the acceptance suite was not re-run (it passed on `ea27d69`, and the code has not changed). Build, vet,
unit tests and `golangci-lint` were run on `997e4da`: all green.

Reviewer: review-agent (Claude Opus 5.5), a different model from the author. Skill questions were answered with the
recommended option (no human available): clause list taken as extracted; edge cases of §4 numbered `BR-E*`, the
interactions of §5 `UX-*`.

`Test audit` / `Code audit` are the reviewer's shadow verdict, recorded before Jev ran. `Jev test` / `Jev code` are
Jev's picks with confidence. `Status` and `Route` are copied as `jev_audit.py` returned them where Jev ran; elsewhere
they follow the shadow verdict. Jev ran on the 34 scenarios plus BR-E3 and NFR-2 (36 clauses); the remaining 22
rule / UX / NFR clauses were judged by the shadow verdict only, to keep the run bounded — they restate behaviour the
scenarios already pin, except where noted.

## Clauses

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-01 | A Request wakes an idle agent | tester starts working without the Developer; sees "please test the login" and that coder sent it | `agent_wake_usecase.go:73-147`, `cmd/cajex/inbox.go:115-127` | `agent_wake_test.go:36` | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.53 | ✅ conforms | escalate (low confidence) |
| AC-02 | A Result Report wakes the Parent Agent | lead starts working and sees coder's report | `usecase.go:358-397` → `Deliver` | `agent_wake_test.go:50` | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.57 | ✅ conforms | escalate (low confidence) |
| AC-03 | A Quiet Notice wakes the Parent Agent | lead starts working and sees the Quiet Notice | `quiet_notice_usecase.go:57-91` | `agent_wake_test.go:61` | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.55 | ✅ conforms | escalate (low confidence) |
| AC-04 | A Request arrives at the moment an agent finishes | seen without the Developer, exactly once | per-agent lock `agent_wake_usecase.go:74-77,160-179` | `agent_wake_test.go:73` | asserts-oracle | produces-oracle | asserts-oracle 0.19 | produces-oracle 0.40 | ✅ conforms | escalate (low confidence) |
| AC-05 | The Developer has half typed a text | tester works on the Request; "check the" stands and was not sent | no proxy writes to the terminal (`waiting_line_wake_proxy.go:59`, `antigravity_wake_proxy.go:83`, `codex_wake_proxy.go:34`) | `agent_wake_test.go:102` (4 programs) | asserts-oracle | produces-oracle | asserts-oracle 0.80 | produces-oracle 0.40 | ✅ conforms | escalate (low confidence) |
| AC-06 | A Request arrives while the agent works | not interrupted; seen after the work | `agent_wake_usecase.go:94-96,169-179` | `agent_wake_test.go:151` (4 programs) | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.53 | ✅ conforms | escalate (low confidence) |
| AC-07 | Several Requests arrive while the agent works | woken once; sees the 3, oldest first | `agent_wake_usecase.go:169-222` | `agent_wake_test.go:172` | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.60 | ✅ conforms | recheck (mid confidence) |
| AC-08 | The agent waits for the Developer's permission | question stays open; Request seen after the answer and the end of the work | state stays `working` until a turn end; no idleness from a still screen (`rest_usecase.go:27-65` needs a key) | `agent_wake_test.go:206` (4 programs) | asserts-oracle | produces-oracle | asserts-oracle 0.60 | not-implemented 0.19 | ❌ gap | escalate (disagree) |
| AC-09 | A Reply wakes the one who asked | tester works; sees the Reply and which Request it answers | `message_domain.go:83-93`, `agent_wake_usecase.go:210-217`, `inbox.go:121-123` | `agent_wake_test.go:247` | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.75 | ✅ conforms | recheck (mid confidence) |
| AC-10 | A second Reply to the same Request wakes again | tester works again and sees "done" | `message_domain.go:91` (per Reply) | `agent_wake_test.go:259` | asserts-oracle | produces-oracle | asserts-oracle 0.84 | produces-oracle 0.52 | ✅ conforms | escalate (low confidence) |
| AC-11 | A Reply to a Reply wakes nobody | coder idle; "thank you" unread | `message_domain.go:91` | `agent_wake_test.go:271` | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.91 | ✅ conforms | accept |
| AC-12 | A Note wakes nobody | reviewer idle; sees the Note next time it works | `message_domain.go:77`, `agent_wake_usecase.go:166-168` | `agent_wake_test.go:286` | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.33 | ✅ conforms | escalate (low confidence) |
| AC-13 | A Reply to a Result Report wakes nobody and asks for nothing | coder idle, owes nothing, no Quiet Notice about it | `usecase.go:350-352`, `quiet_notice_usecase.go:71` | `agent_wake_test.go:304` | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.32 | ✅ conforms | escalate (low confidence) |
| AC-14 | A new Request makes a Sub-agent owe a Result Report again | coder works and owes a report | `usecase.go:350-352` (`WorkGiven` for a Request) | `agent_wake_test.go:324` | asserts-oracle | produces-oracle | shallow 0.23 | produces-oracle 0.44 | 🟠 mis-asserted | escalate (disagree) |
| AC-15 | A Reply must answer something the sender received | refused: "reviewer did not receive that message"; coder unchanged | `message_domain.go:84-86`, `usecase.go:330-343` | `agent_wake_test.go:340` | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.69 | ✅ conforms | recheck (mid confidence) |
| AC-16 | Antigravity reports to Claude Code | lead (Claude Code) works and sees the report | `Deliver` → `WaitingLineWakeProxy` | `agent_wake_test.go:364` | asserts-oracle | produces-oracle | asserts-oracle 0.96 | unclear 0.45 | ❔ unclear | escalate (disagree) |
| AC-17 | Sub-agents on different programs work together directly | Codex tester works; lead stays idle | `Deliver` → `CodexWakeProxy` | `agent_wake_test.go:377` | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) |
| AC-18 | Every program wakes every program (16 pairs) | each receiver works and sees the Request | `agent_wake_usecase.go:137-147` (receiver's program only) | `agent_wake_test.go:393` | asserts-oracle | produces-oracle | asserts-oracle 0.79 | unclear 0.48 | ❔ unclear | escalate (disagree) |
| AC-19 | The receiver runs a program that cannot be woken | unread at helper; coder told the exact sentence | `agent_wake_usecase.go:274-282` | `agent_wake_test.go:421` | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.76 | ✅ conforms | recheck (mid confidence) |
| AC-20 | The team list says who can be woken | OpenCode tester "woken", Junie helper "not woken" | `agent_wake_usecase.go:254-270`, `usecase.go:272` | `agent_wake_test.go:433` | asserts-oracle | produces-oracle | asserts-oracle 0.85 | unclear 0.76 | ❔ unclear | escalate (disagree) |
| AC-21 | A Request counts as read once the agent works on it | unread while being woken; read once working; not seen again | nudge carries no content `agent_wake_usecase.go:18,146`; read at `166-168` | `agent_wake_test.go:447` (4 programs) | asserts-oracle | produces-oracle | asserts-oracle 0.79 | produces-oracle 0.49 | ✅ conforms | escalate (low confidence) |
| AC-22 | The third try works | after 2 failures the 3rd works; no mark; lead told nothing | `agent_wake_usecase.go:341-344`, `agent_wake_domain.go:67-93` | `agent_wake_test.go:469` | asserts-oracle | produces-oracle | asserts-oracle 0.81 | diverges 0.28 | 🔴 violation | escalate (violation) |
| AC-23 | Three tries in a row fail | unread; "cannot be woken" to the Developer and in the team list; lead gets one notice | `agent_wake_usecase.go:345-356` | `agent_wake_test.go:485` | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.55 | ✅ conforms | escalate (low confidence) |
| AC-24 | A Root Agent cannot be woken | shown "cannot be woken"; no agent notified | `agent_wake_usecase.go:285-294,350-353` | `agent_wake_test.go:505` | asserts-oracle | produces-oracle | asserts-oracle 0.40 | produces-oracle 0.68 | ✅ conforms | escalate (low confidence) |
| AC-25 | The agent works again | typed turn shows the Request; mark gone | `agent_wake_domain.go:37-39` | `agent_wake_test.go:527` | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.71 | ✅ conforms | recheck (mid confidence) |
| AC-26 | The receiver has ended | coder told "tester has ended and will not answer" | `agent_wake_usecase.go:276-277` | `agent_wake_test.go:543` | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.97 | ✅ conforms | accept |
| AC-27 | A frozen Project | not woken while frozen; after thaw works and sees it | `agent_wake_usecase.go:108-110,361-371`, `freeze_usecase.go:75-79` | `agent_wake_test.go:559` | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.73 | ✅ conforms | recheck (mid confidence) |
| AC-28 | The receiver waits in the Spawn Queue | starts; sees Task and Request without the Developer | message kept; first `turn_began` hands it out | `agent_wake_test.go:577` | asserts-oracle | produces-oracle | shallow 0.23 | unclear 0.73 | ❔ unclear | escalate (disagree) |
| AC-29 | A resumed Project | tester works and sees the Request; coder stays idle | `agent_wake_usecase.go:180-194,226-236` | `agent_wake_test.go:595` | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.53 | ✅ conforms | escalate (low confidence) |
| AC-30 | Agent Wake is on by default | a Request wakes tester | `internal/daemon/domain.go:245-262` | `agent_wake_test.go:618` | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.68 | ✅ conforms | recheck (mid confidence) |
| AC-31 | The Developer turned Agent Wake off | tester idle; Request unread; coder told it is not woken by itself | `agent_wake_usecase.go:113-115,278-279` | `agent_wake_test.go:629` (option and environment) | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.81 | ✅ conforms | recheck (mid confidence) |
| AC-32 | Agents of different Projects | refused as no such agent; writer idle | `usecase.go:325-327` | `agent_wake_test.go:655` | asserts-oracle | produces-oracle | asserts-oracle 0.71 | produces-oracle 0.85 | ✅ conforms | recheck (mid confidence) |
| AC-33 | Waking Codex is marked | Codex "not yet tried"; the other three without the mark | `agentprogram/domain.go:101-126` | `agent_wake_test.go:676` | asserts-oracle | produces-oracle | asserts-oracle 0.60 | produces-oracle 0.41 | ✅ conforms | escalate (low confidence) |
| AC-34 | Waking Codex does not work | Codex tester "cannot be woken"; lead one notice; Claude Code reviewer still woken | `agent_wake_usecase.go:296-357` (state per agent) | `agent_wake_test.go:708` | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.67 | ✅ conforms | recheck (mid confidence) |
| BR-1 | What wakes (table §4) | Request, Reply to a Request, Result Report, Quiet Notice, wake failure notice wake; Note and Reply to anything else do not | `message_domain.go:77,91`; notice kind `agent_wake_usecase.go:355` | `usecase_test.go:1267`, AC-09…13 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-2 | Who: any agent of a Project wakes any other, whatever their places; Cajex passes on what was written unchanged | any teammate's Request wakes; body unchanged | `usecase.go:300-356` | AC-17, AC-18 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-3 | Idle: finished and would wait; working or waiting for the Developer is not idle | wake only after a turn end, an interrupt or a session start without work | `agent_wake_domain.go`, `inbox.go:74-93` | AC-06, AC-08, edges `:31` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-4 | Seeing: everything unread, oldest first, with sender, kind and what a Reply answers | hand-out lists all unread oldest first, each with sender, kind, answered message | `inbox.go:115-127`, `agent_wake_usecase.go:199-222` | `inbox_test.go:48`, AC-09, AC-12 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-5 | A Reply may only answer something its sender received | refused otherwise | `message_domain.go:83-93` | AC-15 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-6 | Guidance to agents (Request only when there is work, no thanks, self-contained messages, settle details, ask parent before scope change) | every agent is told this | `mcp_delivery.go:68-73`, tool descriptions `team_mcp_delivery.go` | `mcp_delivery_test.go:68` (one sentence) | shallow | produces-oracle | not run | not run | 🟠 mis-asserted | — |
| BR-7 | No waiting loops: end the turn when waiting; the earlier way where waking is off or impossible | agents told so; PLAYBOOK / CLAUDE.md say so | `mcp_delivery.go:72`, `.sdd/PLAYBOOK.md` "Waiting for teammates" | `mcp_delivery_test.go:68` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-8 | Trying again: 3 tries, then marked until it works; a later Request tried anew; parent told once each time the mark appears | as stated | `agent_wake_usecase.go:296-357`, `agent_wake_domain.go:96-98` | `agent_wake_usecase_test.go:412`, AC-22/23 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-9 | Limits: the rate limit counts Requests, Replies and Notes; being woken counts toward none | as stated | `usecase.go:344-349` (before `Deliver`; wakes never metered) | `usecase_test.go:1350` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-E1 | Reads its Inbox just before it would be woken → not woken for it | no wake for what was read | `agent_wake_usecase.go:332-340`, `169-174` | edges `:52`, `:69` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-E2 | The Developer interrupts a working agent → idle; what is unread and wakes, wakes it | woken after the interrupt | `inbox.go:83`, `rest_usecase.go:27-65`, `agent_wake_usecase.go:375-385` | edges `:31` (4 programs) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-E3 | The agent ends while it is being woken → what it had not started on stays unread; no failed try | still unread after the end | `agent_wake_usecase.go:389-394`; OpenCode `plugin/index.js:70-115` | edges `:85`; plugin `agent_program_proxy_test.go:216` | shallow | diverges | asserts-oracle 0.89 | produces-oracle 0.32 | ✅ conforms | escalate (disagree) |
| BR-E4 | The Daemon stops while an agent is being woken → still unread afterwards | unread after the restart | read only at hand-out; `agent_wake_usecase.go:56-59` | — (AC-29 covers unread across a restart, not mid-wake) | no-test | produces-oracle | not run | not run | 🟡 partial | — |
| BR-E5 | Allowance used up → fails like any failure → "cannot be woken" | marked after 3 tries | no turn begins → failed try (`agent_wake_domain.go:88-90`) | — | no-test | produces-oracle | not run | not run | 🟡 partial | — |
| UX-1 | "cannot be woken" on the tile (where "no turn reminder" stands) and in the command-line agent list | both show it | `tui/window/dto.go` `Note()`, `cmd/cajex/team_output.go` | AC-23 (tile + `cajex agent list`) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| UX-2 | Messages View shows Request, Reply or Note | kind in the heading | `team_output.go`, `tui/frame_view.go` | edges `:144` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| UX-3 | Agent Programs show whether woken, and "not yet tried" for Codex | as stated | `team_output.go`, `tui/frame_view.go` | AC-33 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| UX-4 | A woken agent shows what arrived in its own conversation | hand-out appears in the agent's conversation | hook output / `synthetic` | AC-01 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| NFR-1 | Waking never answers a question or permission request for the Developer | no wake while a question is open; nothing typed | as AC-08 | AC-08 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| NFR-2 | Waking gives no agent more reach | a hook of a program the agent starts itself cannot act as the agent's program; only own Inbox | `agent/domain.go:370-416`; claims from the token | `agent/domain_test.go:531,583`; `session_report_test.go` nested Codex | asserts-oracle | produces-oracle | asserts-oracle 0.71 | produces-oracle 0.64 | ✅ conforms | recheck (mid confidence) |
| NFR-3 | Only Cajex can wake; what it needs is readable by the Developer only and gone once the agent ends | socket/state owner-only and removed | Codex socket in the agent's 0700 files folder, removed by `launch.go:67-83`; waiting line in memory behind token + origin | `codex_host_test.go:112` (no permission/removal assertion) | no-test | produces-oracle | not run | not run | 🟡 partial | — |
| NFR-4 | A woken agent keeps its Permission Level | same sandbox / approval as started | Codex server gets only `-c` and hook trust (`codex_host.go:119-130`), not the level's `-s`/`-a`/bypass switches; relies on the UI passing them per conversation | — | no-test | unclear | not run | not run | ❔ unclear | — |
| NFR-5 | Compatibility: a version that cannot be woken is listed as not woken; the Developer's own sessions behave as before | as stated | `agentprogram/domain.go:229-235`, hooks only in Cajex launch files | `domain_test.go:39`, `session_report_test.go:885` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| NFR-6 | Woken as soon as something arrives; an idle waiting agent uses no Allowance | event-driven, no polling turns | `Deliver` wakes at once; waiter holds an RPC | AC suite | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |

### Notes on rechecks and escalations

- **AC-08 (Jev: not-implemented 0.19), AC-16/18/20/28 (Jev: unclear).** Re-read: the paths exist and are covered by
  green, oracle-asserting acceptance tests on all four programs. Jev's low confidence comes from the references
  (behaviour spread over hooks, the waiting line and the state machine), not from a missing path. Status left as returned.
- **AC-14 (Jev: shallow 0.23).** The test asserts that coder is woken and that going idle without a report leads to a
  Quiet Notice — that is what "owes a new Result Report" means observably. Shadow: asserts-oracle.
- **AC-22 (Jev: diverges 0.28).** Re-traced: try 1 handed over → no turn within the Wake Wait → `HasTriesLeft`
  (1 < 3) → try 2 → try 3 (2 < 3) → the turn begins and `WithTurnBegun` clears tries and mark; nothing is sent to
  lead. Shadow: produces-oracle. The violation status is Jev's, at low confidence.
- **BR-E3 (shadow: shallow / diverges; Jev: conforms).** For Claude Code, Codex and Antigravity the shadow agrees
  with Jev. For OpenCode it does not: the plugin's hand-out is marked read by the Daemon when the turn moment is told
  (`agent_wake_usecase.go:166-179`), and a text OpenCode refuses is held only in the plugin's memory
  (`plugin/index.js:72-96`). When OpenCode ends before it takes the text, the text is read but was never started on,
  and a resumed agent never sees it. The plugin test (`agent_program_proxy_test.go:216`) only checks the in-process
  retry, never the end. This is review finding **I-1** in `REVIEW-REPORT.md`.
- **NFR-4.** Cannot be judged by reading: whether `codex --remote` hands the level to the private server is
  Codex's behaviour, which ARCH §10 lists as unproven. See review finding N-6.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| `internal/infrastructure/agentprogram/antigravity/agent_program_proxy.go:47` (commit `fd68c9e`) | Antigravity "ask every time" now starts with `agentMode ""` instead of `"default"`, which Antigravity 1.6.3 refused | undocumented (a bug fix found during the trials; outside this PRD, not out of scope) |
| `cmd/cajex/team_output.go` `when idle:` line in `cajex agent get` | shows an agent's wake outlook | undocumented UX, consistent with UX-1 |
| OpenCode gets Turn Reminders (`agentprogram/domain.go:114`) | ARCH §5; a side effect of the new plugin | documented in ARCH, no PRD clause |

No orphan implements an Out of Scope item (no Junie waking, no cross-Project waking, no new wake limit, no broadcast).

## Summary

- Conforms: 46/58 clauses ✅ (79%)
- Violations: AC-22 🔴 (Jev, confidence 0.28; shadow conforms — see notes)
- Mis-asserted: AC-14 🟠 (Jev; shadow asserts-oracle), BR-6 🟠 (guidance tested by one sentence only)
- Partial: BR-E4, BR-E5, NFR-3 🟡
- Gaps: AC-08 ❌ (Jev, confidence 0.19; shadow conforms)
- Unclear: AC-16, AC-18, AC-20, AC-28 (Jev), NFR-4 (shadow) ❔
- Orphans: 3 (none out of scope)
- **Shadow verdict** (reviewer, before Jev): 52 conform; **1 violation — BR-E3 on OpenCode** (finding I-1); 1
  mis-asserted (BR-6); 3 partial; 1 unclear (NFR-4).
- Jev: ran on 36 clauses (34 scenarios, BR-E3, NFR-2); 2 accept, 12 recheck, 22 escalate.
- Needs James: AC-08 (disagree), AC-14 (disagree), AC-16 / AC-18 / AC-20 / AC-28 (disagree), AC-22 (violation),
  BR-E3 (disagree), and the low-confidence escalations AC-01…06, 10, 12, 13, 17, 21, 23, 24, 29, 33. The reviewer's
  recheck of each is in the notes; only BR-E3 is a real defect in the reviewer's judgement.

---

## Round 2 — re-check at `d0d4a5d` (code changes `2a1a459..d0d4a5d`)

Scope, as the lead asked: BR-E3, the partial rows (BR-E4, BR-E5, NFR-3), the unclear NFR-4, and every clause whose code
or test changed (AC-21 and AC-22/23 through the wake state and hand-out, AC-26 through `Deliver`, BR-4 through the
hand-out text). Oracles are unchanged from round 1. Acceptance suite: not re-run by this reviewer; ac-agent verifies
`d0d4a5d` in parallel and the lead forwards its result. Build, vet, unit tests, `golangci-lint`: green on `d0d4a5d`.
Jev ran on 6 clauses (BR-E3, BR-E4, NFR-4, AC-21, AC-26, BR-4).

| ID | Clause | Impl (round 2) | Test (round 2) | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|----------------|----------------|------------|------------|----------|----------|--------|-------|
| BR-E3 | The agent ends while it is being woken → what it had not started on stays unread | `agent_wake_usecase.go:171-246` (`hand_out_refused` marks exactly the last hand-out unread), `plugin/index.js:73-85`, `message_repository.go:61-69` | edges `:186-261` (`TestAgentWake_ARefusedHandOutIsNotLost`: next hand-out, end + restart + resume, refused every time) | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.61 | ✅ conforms | recheck (mid confidence) |
| BR-E4 | The Daemon stops while an agent is being woken → still unread afterwards | read only at hand-out; `Stop` `agent_wake_usecase.go:72-76` | edges `:316-336` (4 programs: woken, restart, unread, resumed agent sees it) | asserts-oracle | produces-oracle | asserts-oracle 0.91 | unclear 0.31 | ❔ unclear | escalate (disagree) |
| BR-E5 | Allowance used up → fails like any failure → "cannot be woken" | unchanged: no turn begins → failed try | unchanged; AC-23 / AC-34 / edges "refused every time" show the general failure path, none plays a used-up Allowance | no-test | produces-oracle | not run | not run | 🟡 partial | — |
| NFR-3 | What waking needs is readable by the Developer only and gone once the agent ends | unchanged (socket in the 0700 files folder, removed on release) | unchanged | no-test | produces-oracle | not run | not run | 🟡 partial | — |
| NFR-4 | A woken agent keeps its Permission Level | `codex/agent_program_proxy.go:39-58` (`serverPermissions` per level as `-c` on the host; `approvals_reviewer="user"` on the UI at the asking levels), `codex_host.go:36-50,108-136` | `codex/agent_program_proxy_test.go:22` (level → UI options and host settings), `codex_host_test.go` (settings reach the server) | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.52 | ✅ conforms | escalate (low confidence) |
| AC-21 | A Request counts as read once the agent works on it | `agent_wake_usecase.go:144-246` | `agent_wake_test.go:447` (unchanged) | asserts-oracle | produces-oracle | asserts-oracle 0.71 | produces-oracle 0.57 | ✅ conforms | escalate (low confidence) |
| AC-22 / AC-23 | The third try works / Three tries in a row fail | `agent_wake_domain.go:81-94` adds `WithHandOutRefused` only; the try / mark path is unchanged | unchanged | asserts-oracle | produces-oracle | not run | not run | ✅ conforms (shadow) | — |
| AC-26 | The receiver has ended | `agent_wake_usecase.go:90-111` (an ended recipient's message is stored without wake state), `:323-332` | `agent_wake_test.go:543` (unchanged) | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.73 | ✅ conforms | recheck (mid confidence) |
| BR-4 | Seeing: everything unread, oldest first, with sender, kind and what a Reply answers | `cmd/cajex/inbox.go:116-130` (`messageBody` indents every body line; names and excerpts through `SanitizeLine`), `team_output.go:100-111` | edges `:263-314` (forged headings on 4 programs and in `cajex messages`), `inbox_test.go` | asserts-oracle | produces-oracle | asserts-oracle 0.81 | produces-oracle 0.35 | ✅ conforms | escalate (low confidence) |

### Notes

- **BR-E3.** Re-traced: the plugin reports a refusal in the same serial `telling` chain right after the hand-out, so
  the Daemon's "last hand-out" is that one; `MarkUnread` is limited to the caller's Project, the caller as recipient
  and those ids. The residual window — OpenCode ending between a hand-out and its refusal — is stated in ARCH §10 and
  accepted by the lead; it is not graded here.
- **BR-E4 (Jev unclear 0.31).** Re-traced: nothing marks a message read except `TakeUnread` at a hand-out; the Daemon
  stopping cancels the try and closes the waiting line, touching no message. The new test asserts exactly the
  oracle on all four programs. Status left as returned.
- **NFR-4.** Conforms by reading, on the assumption ARCH §10 still names: that Codex applies `-c sandbox_mode` /
  `approval_policy` / `approvals_reviewer` given to its own server. Codex remains "not yet tried".
- **Spec gap from round 1** ("a message cannot pass for another sender's") now has acceptance tests
  (`TestAgentWake_AMessageCannotPassForAnotherSenders`) but no PRD scenario; recorded here as covered behaviour, not
  as a clause.

### Round 2 summary

- Shadow verdict on the 58 clauses after round 2: **55 conform, 0 violations**, 2 partial (BR-E5, NFR-3: no test,
  code produces the oracle), 0 unclear. BR-6 stays 🟠 mis-asserted from round 1 (guidance tested by one sentence) —
  test strength only, unchanged.
- Jev statuses this round: 5 conforms, 1 unclear (BR-E4, rechecked above).
- Contract violations: **0**.
