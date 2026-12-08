# Contract Traceability Matrix — orchestrator-mcp

Contract: PRD.md (v1.0)
Design map: ARCH.md (§7 Traceability)
Implementation: `internal/orchestrator/`, `internal/agent/`, `internal/worktree/`, `internal/infrastructure/{filesystem,git,sqlite}/`, `cmd/cajex/{mcp,inbox,orchestrator,daemon}.go`
Evidence: AC-REPORT.md (222 passed, 0 failed); re-run on HEAD `4401b9b`: `go test ./...` green, `go test -tags acceptance -run Orchestrator ./test/acceptance/...` green
Oracle: Acceptance Criteria + Business Rules + NFR (50 clauses)

> **Ceiling:** static conformance audit. Test assertions and code paths were judged against the oracle derived from
> the PRD. No new probe was written and no invented scenario was run. The existing suites were run only as
> corroboration.

## Clauses

The `Spec-expected` column holds the business-observable oracle from Phase 2. The concrete artifact it bridges to
(via UL-MAP/ARCH) is what the audit columns check.

`Test audit` / `Code audit` are Claude's shadow verdict, recorded before Jev ran. `Jev test` / `Jev code` are Jev's
pick with its confidence. `Status` and `Route` come from `jev_audit.py` as returned.

T = `test/acceptance/orchestrator_test.go`, D = `internal/orchestrator/domain.go`, U = `internal/orchestrator/usecase.go`

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-01 | A started agent receives its Agent Token and the Cajex Home | Program sees a non-empty Agent Token and the daemon's Cajex Home | launch.go:33-40, agent/domain.go:148 | T:295 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.15 | ✅ conforms | escalate (low confidence) |
| AC-02 | Each agent receives its own Agent Token | Two agents' tokens differ | D:82, launch.go:34 | T:314 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.44 | ✅ conforms | escalate (low confidence) |
| AC-03 | A request without an Agent Token is refused | Refused as not signed in, "agent token is missing or invalid" | delivery.go:73, D:93 | T:325 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.29 | ✅ conforms | escalate (low confidence) |
| AC-04 | An altered Agent Token is refused | Refused as not signed in, same message | D:103 (`hmac.Equal`) | T:333 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.36 | ✅ conforms | escalate (low confidence) |
| AC-05 | An expired Agent Token is refused | An 8-day-old token is refused as not signed in | D:110-112, launch.go:35 | domain_test.go:62 | asserts-oracle | produces-oracle | asserts-oracle 0.79 | unclear 0.41 | ❔ unclear | escalate (disagree) |
| AC-06 | An Agent Token six days old is still accepted | Accepted with its project, agent and Spawn Depth | D:114 | domain_test.go:61 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.28 | ✅ conforms | escalate (low confidence) |
| AC-07 | An agent is started for an open project named by its Display Name | Recorded under shop's identifier, depth 0, no parent | agent/usecase.go:99-106 | T:352 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | unclear 0.57 | ❔ unclear | escalate (disagree) |
| AC-08 | An agent for an unknown project is refused | Refused as not found "project not found"; no agent recorded | agent/usecase.go:99-102 | T:366 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.21 | ❔ unclear | escalate (disagree) |
| AC-09 | An agent for a closed project is refused | Refused as not allowed now "project is not open"; no agent recorded | agent/usecase.go:103-105 | T:379 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.88 | ✅ conforms | accept |
| AC-10 | A root agent spawns a Sub-agent from the current branch | Worktree on `cajex/worker-auth` from main; Sub-agent named/role/parent R1/depth 1 runs there; task is its first message; caller gets identity, branch, folder | U:40-82, D:186-230 | T:398 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.33 | ✅ conforms | escalate (low confidence) |
| AC-11 | Without a Base Branch a Sub-agent's Sub-agent starts from its parent's branch | Worktree from `cajex/worker-auth`; parent H1, depth 2 | U:52-59, D:205 | T:430 | asserts-oracle | produces-oracle | asserts-oracle 0.72 | produces-oracle 0.59 | ✅ conforms | escalate (low confidence) |
| AC-12 | A named Base Branch is used | Worktree made from develop | D:205-215 | T:448 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.89 | ✅ conforms | accept |
| AC-13 | An unknown role is refused | Refused as invalid with the role list; nothing created | D:192-195 | T:464 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.88 | ✅ conforms | accept |
| AC-14 | An empty task is refused | Refused as invalid "task is required"; nothing created | D:196-199 | T:475 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.97 | ✅ conforms | accept |
| AC-15 | An empty name is refused | Refused as invalid "name is required"; nothing created | D:188-191 | T:486 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.87 | ✅ conforms | accept |
| AC-16 | A name whose branch already exists is refused | Refused as already existing "worktree branch already exists"; no new agent | U:61-64 | T:497 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.73 | ✅ conforms | recheck |
| AC-17 | An unknown Base Branch is refused | Refused as not found "base branch not found"; nothing created | U:61-64 | T:509 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.69 | ✅ conforms | recheck |
| AC-18 | Spawning in a closed project is refused | Refused as not allowed now "project is not open"; nothing created | U:45-51 | T:522 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.96 | ✅ conforms | accept |
| AC-19 | The Developer's extra start options reach spawned Claude Code agents | `--permission-mode acceptEdits` arrive before the first message | D:152-175, D:226 | T:536 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.88 | ✅ conforms | accept |
| AC-20 | The Developer can choose the program for spawned agents | Sub-agent runs `/tmp/fake-agent` | D:152-159, D:225 | T:552 | asserts-oracle | produces-oracle | asserts-oracle 0.65 | produces-oracle 0.75 | ✅ conforms | recheck |
| AC-21 | Listing shows the caller's project only | R1 and H1 oldest first, not B1; H1 with role, state, parent, depth 1, branch | U:85-103, D:244 | T:578 | asserts-oracle | produces-oracle | asserts-oracle 0.80 | unclear 0.33 | ❔ unclear | escalate (disagree) |
| AC-22 | A message reaches the target's Inbox | H1 receives one "use JWT" from R1 | U:107-140, message_repository.go:33 | T:617 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.48 | ✅ conforms | escalate (low confidence) |
| AC-23 | A read message is not handed out again | Second read yields nothing | message_repository.go:50 | T:629 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.95 | ✅ conforms | accept |
| AC-24 | Messages arrive oldest first | "a" then "b" | message_repository.go:39 | T:637 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.57 | ✅ conforms | escalate (low confidence) |
| AC-25 | A message to another project's agent is refused as unknown | Refused as not found "agent not found"; B1's Inbox empty | U:120-122 | T:645 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.85 | ✅ conforms | accept |
| AC-26 | A message to an unknown agent is refused | Refused as not found "agent not found" | U:116-119 | T:656 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.57 | ✅ conforms | escalate (low confidence) |
| AC-27 | An empty message is refused | Refused as invalid "message body is required" | D:284-286 | T:664 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.39 | ✅ conforms | escalate (low confidence) |
| AC-28 | A Sub-agent reports with its change counts | R1's Inbox holds a Result Report from H1 with "login done", 1 file / 3 added / 0 removed; H1 gets the same counts | U:143-172, D:337, git/worktree_proxy.go:163 | T:684 | asserts-oracle | produces-oracle | asserts-oracle 0.67 | produces-oracle 0.73 | ✅ conforms | recheck |
| AC-29 | A Sub-agent that changed nothing reports zero changes | Report says 0 / 0 / 0 | git/worktree_proxy.go:163-210 | T:705 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.68 | ✅ conforms | recheck |
| AC-30 | A root agent cannot report | Refused as not allowed now "agent has no parent to report to" | U:148-150 | T:720 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.87 | ✅ conforms | accept |
| AC-31 | A Claude Code agent is started with the bridge and the turn reminders | Told to load `cajex-orchestrator` run by this cajex; reminders at turn start and stop | launch.go:41-54, D:384-402 | T:748-786 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.77 | ✅ conforms | recheck |
| AC-32 | A spawned Claude Code agent is wired the same way | Sub-agent told to load bridge and reminders | launch.go:33-55 | T:787 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.63 | ✅ conforms | recheck |
| AC-33 | A program that is not Claude Code only gets its Agent Token | Receives token; not told to load the bridge | launch.go:41-43 | T:797 | asserts-oracle | produces-oracle | asserts-oracle 0.71 | produces-oracle 0.53 | ✅ conforms | escalate (low confidence) |
| AC-34 | Unread messages are shown when a turn begins | "use JWT" shown to H1 and marked read | cmd/cajex/inbox.go:69-84, message_repository.go:33 | T:817 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | diverges 0.04 | 🔴 violation | escalate (violation) |
| AC-35 | Unread messages hold back an agent that is about to stop | Told to continue with "use JWT" as reason | inbox.go:79-81 | T:829 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.77 | ✅ conforms | recheck |
| AC-36 | Nothing is shown when there is no unread message | Nothing shown; not held back | inbox.go:78 | T:845 | asserts-oracle | produces-oracle | asserts-oracle 0.80 | produces-oracle 0.55 | ✅ conforms | escalate (low confidence) |
| AC-37 | The bridge answers tool calls for the agent holding the Agent Token | Five tools offered; each answers for shop | mcp_delivery.go:124-212 | T:887 | shallow | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.76 | ✅ conforms | escalate (disagree) |
| AC-38 | The bridge command without an Agent Token stops at once | Ends unsuccessfully, token not set | cmd/cajex/mcp.go:35-38 | T:936 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.60 | ✅ conforms | recheck |
| AC-39 | Commands spawn, list, send and report by hand | Spawn prints identity+branch; list shows R1 and Worker; Worker's inbox prints "hi" | cmd/cajex/orchestrator.go:78-160 | T:945 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | unclear 0.32 | ❔ unclear | escalate (disagree) |
| AC-40 | A command-line refusal ends unsuccessfully | Ends unsuccessfully printing "message body is required" | orchestrator.go:155-158 | T:981 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | unclear 0.29 | ❔ unclear | escalate (disagree) |
| BR-1 | Agent Token binds project, agent, depth, 7-day expiry; secret kept owner-only; issued on every start | Token carries the four facts, expires after 7 days, secret file owner-only, new token each start | D:68-121, private_file_proxy.go:57-73, launch.go:34 | domain_test.go:45-82, private_file_proxy_test.go:54-76 | asserts-oracle | produces-oracle | asserts-oracle 0.80 | produces-oracle 0.72 | ✅ conforms | recheck |
| BR-2 | Project of every bridge request is the project in the token; no request carries a project | No request names a project; every answer scoped to token's project | orchestrator.proto, U:85-140 | T:578, T:645 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.75 | ✅ conforms | recheck |
| BR-3 | Spawn order: validate → open → worktree (base given/caller/current) → start with depth+1, parent; remove worktree if start fails | Steps in that order; failed start leaves no worktree | U:40-82 | usecase_test.go:100-260 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.61 | ✅ conforms | recheck |
| BR-4 | Spawned agents run: bridge set-up (Claude only), then extra options, then task | Argument order as stated | agent/domain.go:148-160, D:219-230 | agent/domain_test.go:238, T:536 | asserts-oracle | produces-oracle | asserts-oracle 0.67 | produces-oracle 0.56 | ✅ conforms | escalate (low confidence) |
| BR-5 | Inbox: unread for reader within project, oldest first; read marks atomically | As stated | message_repository.go:33-56 | message_repository_test.go:31-75 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.87 | ✅ conforms | accept |
| BR-6 | Result Report to parent with summary, branch, counts vs merge point; committed/uncommitted/new counted, ignored not | As stated | D:337-344, git/worktree_proxy.go:163-210 | worktree_proxy_test.go:209-260, domain_test.go:336 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.64 | ✅ conforms | recheck |
| BR-7 | Edge: token not tied to agent still running; messages to exited agents are kept | An exited agent's token still works; a message to it is stored | D:93-115, U:107-127 | — | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.61 | 🟡 partial | recheck |
| BR-8 | Edge: a Sub-agent whose program cannot start leaves no Worktree | No worktree left | U:67-71 | usecase_test.go:188-235 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.87 | ✅ conforms | accept |
| NFR-1 | Security: isolation from token alone; secret and set-up files owner-only; constant-time compare | As stated | private_file_proxy.go:27-73, D:103, launch.go:47-52 | private_file_proxy_test.go:15-76, launch_test.go | asserts-oracle | produces-oracle | shallow 0.36 | produces-oracle 0.41 | 🟠 mis-asserted | escalate (disagree) |
| NFR-2 | Performance: spawn well under 2 s; inbox under 50 ms | Latency bounds | U:40-82, message_repository.go:33 | — | no-test | unclear | no-test 1.00 | unclear 0.79 | ❔ unclear | recheck |

### Notes on rechecks and escalations

- **Jev's low code confidence** on most clauses comes from code paths that cross files (use case → agent use case →
  repository) while each reference shows only part of the path. I traced every path by hand. Where Jev disagreed
  (AC-05, 07, 08, 21, 39, 40), I re-read the full path and found the oracle produced; the AC suite and unit tests
  pass on HEAD.
- **AC-34 (Jev: diverges 0.04, near-uniform distribution; a second run said not-implemented 0.12).** Recheck: the hook
  calls `ReadInbox` → `MessageRepository.TakeUnread`, which sets `read_at` in the same transaction
  (message_repository.go:35-51). The reminder includes the body (inbox.go:38). The mapped AC test (T:817) asserts both
  the text and that a second read is empty, and it passes. Shadow verdict: conforms. Status kept as Jev returned it,
  per the script's rule.
- **AC-37:** shadow `shallow`. The MCP test calls spawn, list and read_inbox through the bridge, but never
  `cajex_send_message` or `cajex_report_result`. Those two RPCs are covered through the CLI (T:945), which uses the
  same daemon endpoints but a different client. A one-line addition to the bridge test would close it.
- **NFR-1:** the file modes and constant-time compare are tested. Owner-only modes of the per-agent launch files depend
  on `PrivateFileProxy.WriteFile`, which is mocked in launch_test and tested for 0600/0700 on its own. No test checks
  the real launch files' modes end to end.
- **NFR-2:** not measurable statically. The AC suite's spawn calls finish within its timeouts, but no test asserts the
  bound.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| D:44, D:287-289 | Message bodies over 64 KiB are refused ("message body is too long") | undocumented in PRD (designed in ARCH §3.3) |
| D:49, D:74-77 | Daemon refuses to start if the token secret is shorter than 32 bytes | undocumented in PRD (ARCH §3.3) |
| cmd/cajex/inbox.go:76-77 | `cajex inbox` without `--hook` prints "no unread messages" | undocumented (ARCH §3.8) |

No code implements an Out-of-Scope item (no depth limit, queue, rate limit, kill switch, token renewal or worktree
removal on exit).

## Summary

- Conforms: 40/50 clauses ✅ (80%)
- Violations: AC-34 (Jev only; shadow and recheck say it conforms, see Notes)
- Mis-asserted: NFR-1 (Jev: shallow)
- Partial: BR-7
- Gaps: none
- Unclear: AC-05, AC-07, AC-08, AC-21, AC-39, AC-40 (Jev disagreed with the shadow verdict), NFR-2 (not statically measurable)
- Orphans: 3 (all designed in ARCH, none out of scope)
- Jev: ran on 50 clauses
- Needs James: AC-34 (violation, low confidence 0.04); AC-05, AC-07, AC-08, AC-21, AC-37, AC-39, AC-40, NFR-1 (disagree); AC-01, AC-02, AC-03, AC-04, AC-06, AC-10, AC-11, AC-22, AC-24, AC-26, AC-27, AC-33, AC-36, BR-4 (low confidence)

**Review-agent reading:** no clause has a confirmed behavior violation. Every PRD scenario has a test that asserts its
oracle, except AC-37 (send/report not driven through the bridge) and BR-7 (no test). None of these blocks the
feature. They are listed for the owner to confirm.
