# Contract Verification — Agent Authorization

**Oracle:** `PRD.md` (Gherkin AC, US-01 … US-04)
**HEAD verified:** `a66b395` (code `4171550`; round 3. Round 2 `987f63b`, round 1 `d604eb2`)
**Reviewer:** review-agent (Opus 5.5), expected outcomes derived from the PRD before reading the implementation.

## Evidence

| Command | Result |
|---|---|
| `go test -count=1 ./...` | PASS on `a66b395` (two full runs). One earlier run hit `internal/agent` `TestAgentUseCase_QueuedAgentsStartInOrderWhenPlacesFree` — pre-existing flake, 1/25 on `origin/main` and 1/25 on this branch |
| `go test -count=1 -tags acceptance ./test/acceptance/...` | PASS (203.0 s on `4171550`/`a66b395`), incl. `test/acceptance/authorization_test.go` |

## Traceability Matrix

| # | Scenario | Expected (from spec) | Test asserts it? | Code produces it? | Verdict |
|---|---|---|---|---|---|
| US-01.1 | Developer starts an agent from own terminal | CLI exit 0, agent running | yes (`RunCLI agent start`, waits RUNNING) | guard → developer | CONFORMS |
| US-01.2 | Agent's command cannot start an agent | refusal "for the Developer only", no extra agent | yes (stderr + agent list == [A]) | lineage sid/pgid = A's pid → agent; AgentService not allow-listed | CONFORMS |
| US-01.3 | Agent cannot merge+remove another's worktree | refusal; B's dir + branch exist; base unchanged | yes (all three) | WorktreeService denied | CONFORMS |
| US-01.4 | Agent cannot freeze a project | refusal; not frozen | yes (status RUNNING) | AgentService denied | CONFORMS |
| US-01.5 | Agent cannot read another project's agents | refusal | yes | denied | CONFORMS |
| US-01.6 | Program started by an agent cannot register a project | refusal; no new project | yes (detached background program, parent gone) | ancestors/sid → agent | CONFORMS |
| US-01.6b | Program the Daemon runs during an agent's spawn cannot register a project (added at 302c089) | refusal; no new project | yes — the hook backgrounds its call with `( … ) &` and returns (covers the direct form too) | Daemon leads its process group (`setpgid`); `Classify` matches Daemon pid in `CandidateIDs()`, Terminal exempt | CONFORMS |
| US-01.7 | Agent may ask for Health Check | "serving" | yes (curl over UDS) | HealthService allow-listed | CONFORMS |
| US-01.8 | Developer merges a worktree from a Terminal | work reaches base branch | yes (ShellService input, `ls-tree` on base) | Terminal not in `running` → developer | CONFORMS |
| US-01.9 | Developer keeps every Developer action | list running → freeze → thaw → stop | yes (each step + status) | developer path unchanged | CONFORMS |
| US-01.10 | Developer actions work again after the agent exited | left-over program lists projects | yes | lookup per request; exited agent not in `running` | CONFORMS |
| US-02.1 | Running agent spawns Sub-agent with own token | depth 1 | yes (depth 1, parent A) | `Authenticate` same-agent + live | CONFORMS |
| US-02.2 | Running agent reads inbox with own token | receives the Message | yes | | CONFORMS |
| US-02.3 | Developer cannot use agent tool without token | "agent token is missing or invalid" | yes (`unauthenticated` + text) | `Verify` fails | CONFORMS |
| US-03.1 | Running agent's token works | Message in B's inbox | yes | | CONFORMS |
| US-03.2 | Frozen agent's token works | team listed | yes | frozen ≠ exited | CONFORMS |
| US-03.3 | Stopped agent's token refused | refusal; no Sub-agent | yes (both) | status exited → invalid | CONFORMS |
| US-03.4 | Exited-by-itself token refused | refusal; message still unread | yes (both, via MessageService) | `Authenticate` before inbox read | CONFORMS |
| US-03.5 | Token refused after Daemon restart | refusal | yes (file DB, restart) | `RecoverInterrupted` → exited | CONFORMS |
| US-03.6 | Token older than seven days refused | refusal | yes (forged token with expiry passed, signed with the real secret) | `Verify` expiry | CONFORMS (expiry field stands in for issue time + 7 d; equivalent) |
| US-04.1 | Sub-agent using parent's token refused | refusal; no Sub-agent | yes | `caller.AgentID (H) != claims (P)` | CONFORMS |
| US-04.2 | Token from outside every agent's work acts as its agent | team of "shop" | yes | agent with empty id, live token | CONFORMS |
| US-04.3 | Token does not unlock Developer actions | "for the Developer only" | yes (`permission_denied` + text, no new agent) | Authorization header → agent | CONFORMS |

**23 / 23 scenarios conform.** No orphan tests, no shallow assertions found.

## Business-rule gaps (beyond the listed scenarios)

| Rule (PRD §4 / §1) | Status |
|---|---|
| "Daemon helpers are never the Developer … and whatever those run in turn" (§4) | Met — direct and plain-background forms refused (verified independently). A hook that turns on job control (`set -m`) still escapes; authz-sdd ruled it PRD §7 (a66b395). |
| "Every Developer action requested from inside a live agent's work is refused" (§1) | Met, within the §7 accepted limit. |
| Fail closed when the caller cannot be identified (§4, §6) | Met (N-2 fixed in 987f63b). |
| "An Agent Token stops working the moment its agent has exited" (§1) | Met (N-1 fixed in 2b40f20). |

## Verdict

**PASS (round 3)** on `a66b395`. Round 1: FAIL (I-1). Round 2: FAIL (I-2).
