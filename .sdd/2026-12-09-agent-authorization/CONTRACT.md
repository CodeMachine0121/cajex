# Contract Verification — Agent Authorization

## Round 6 (2026-12-10, HEAD 4275a89)

**Oracle:** `PRD.md` (new US-05 scenario "An agent cannot reach a sibling's branch by spelling it in other letters'
case", §4 "A merge writes only inside the Agent Subtree", new §7 note "Branches outside Cajex's records"), `ARCH.md`
§8.5 (letter case, check then act). **Diff:** `ee058f8..4275a89` for the changed clauses, and `origin/main...4275a89`
for regressions. **Reviewer:** review-agent (Opus 5.5). I derived the expected outcomes from the PRD before opening the
code. This is the last round (rounds 4–6) for this change.

**Ceiling:** a static audit, plus the AC run, the unit run and two scratch probes against real git and SQLite
(`/private/tmp/claude-501/s/520508887330/scratchpad/review6/repo/test/review6/`, see `REVIEW-REPORT.md` round 6).

### Evidence

| Command | Result on `4275a89` |
|---|---|
| `go test -race -count=1 ./...` | PASS (25 packages ok incl. `cmd/cajex`, no race reports) |
| `go test -tags acceptance -count=1 ./test/acceptance/... -run TestAuthorization -v` | PASS (22.4 s); 51 PASS lines (6 stories + 45 sub-tests), 0 FAIL, 0 SKIP |
| `AC-REPORT.md` | 45/45 PASS (whole suite 220.2 s); mutation check: reverting `BranchExists` to name resolution makes the new scenario fail |

### Verdict: **PASS**. All 45 Gherkin scenarios and the §4 merge rule conform. Nothing is violated.

### Changed or new clauses

| ID | Clause | Oracle (from spec) | Test | Code | Verdict |
|---|---|---|---|---|---|
| US-05.new-c | An agent cannot reach a sibling's branch by spelling it in other letters' case | the spawn is refused because the base does not exist (NotFound); H2's branch is unchanged | `authorization_test.go:775` checks `CodeNotFound` and that H2's `rev-parse` is unchanged; proxy unit test `worktree_proxy_test.go:88` | `WorktreeProxy.BranchExists` lists `refs/heads/` and compares names exactly (`worktree_proxy.go:108-114`). `Create` therefore returns `ErrBaseBranchNotFound` (`worktree/usecase.go:87-94`) | ✅ conforms |
| §4 rule | A merge writes only inside the Agent Subtree | an agent's merge never moves a branch of a Worktree outside its subtree, however the base is named | AC above + `:758`; unit `MergeTargetOf` "spelled in other letters' case still names its worktree"; `Merge` "allowed into another base branch is refused once the lock is held" | (1) A base must be an exact stored ref name. Probe: case variants, `refs/heads/`, `heads/`, trailing `/` or `.`, `//`, `./`, `@{0}`, `^0`, `~0`, `@{-1}`, `HEAD`, `@`, embedded newline and NFD are all refused, for loose and for packed refs. (2) Owner lookup ignores case (`usecase.go:299`). (3) The approved base is re-checked under the lock (`usecase.go:340-342`). Both round-5 probes (case bypass, removal race) are now refused | ✅ conforms |
| §7 note | Branches outside Cajex's records count as owned by no Worktree; branch names are exact | — | — | Matches `MergeTargetOf`. The defence-in-depth `EqualFold` is stricter than "exact" on a case-sensitive disk (review N-10, fail-closed) | ✅ conforms (N-10) |
| ARCH §8.5 | Check then act: the merge refuses when the base changed after the check; the record is read under the lock | `ErrMergeBaseChanged` | unit tests at `usecase_test.go:893-937` | `RequireMerge` returns the approved base → `MergeWorktreeDto.ApprovedBaseBranch` (`worktree/delivery.go:113-122`) → compared after `liveBaseLocked`. The Developer passes "" (no check) | ✅ conforms |
| US-01.8 / Developer (regression) | The Developer merges anything | merged | `:349`, unit "the Developer merges anything without a lookup" (approved = "") | early return | ✅ conforms |
| US-05.3 / .10 / .11 / new-a / new-b, US-01.3 (regression) | as round 5 | as round 5 | AC PASS | `MergeTargetVo{BaseBranch, WorktreeID}` replaces `(id, found)`; the semantics are unchanged; an empty base now fails closed | ✅ conforms |
| US-06 (test-only change) | supervisor fd-3 adoption | — | `TestTakeSupervisorLink` now runs 3 child-process cases (pipe, `/dev/null`, no mark) and none skip | unchanged | ✅ conforms (N-7 closed) |

### Carried forward (unchanged since round 5, AC re-run PASS)

US-01.1–.2, .4–.7, .9–.11; US-02.1–.3; US-03.1–.6; US-04.1–.3; US-05.1, .2, .4–.9, .12–.14; US-06 scenarios:
✅ conforms.

### Gaps / orphans

- Round-5 gaps closed: the AC and unit tests now cover a case-variant base (I-4), and the N-7 test no longer skips.
- No orphans: `MergeTargetVo`, `ApprovedBaseBranch` and `ErrMergeBaseChanged` trace to PRD §4 / ARCH §8.5 / BRIEF #16.

---

## Round 5 (2026-12-10, HEAD ee058f8)

**Oracle:** `PRD.md` (Gherkin AC US-01 … US-06; two new US-05 merge scenarios; new §4 rule "A merge writes only inside
the Agent Subtree"). **Diff:** `465ea1f..ee058f8` (changed clauses), with `origin/main...ee058f8` for regressions.
**Reviewer:** review-agent (Opus 5.5). I derived the expected outcomes from the PRD before opening the code. Clauses
not touched by `ee058f8` are carried forward from round 4, and their mapped AC tests were re-run.

**Ceiling:** a static audit, plus the mapped AC run and the two scratch probes recorded in `REVIEW-REPORT.md` round 5.

### Evidence

| Command | Result on `ee058f8` |
|---|---|
| `go test -race -count=1 ./...` | PASS (24 packages ok, no race reports) |
| `go test -tags acceptance -count=1 ./test/acceptance/... -run TestAuthorization -v` | PASS (26.5 s); 50 PASS lines (6 stories + 44 sub-tests), 0 FAIL, 0 SKIP |
| `AC-REPORT.md` | 44/44 PASS (whole suite 219.2 s) |

### Verdict: **FAIL** — 1 violated clause (§4 "A merge writes only inside the Agent Subtree", via review I-4). All 44 Gherkin scenarios conform.

### Changed or new clauses

| ID | Clause | Oracle (from spec) | Test | Code | Verdict |
|---|---|---|---|---|---|
| US-05.new-a | A Root Agent merges a Sub-agent's work into the Worktree of that Sub-agent's parent | exit 0; `deep.txt` in H's branch | `authorization_test.go:742` checks that G's base is H's branch, the command succeeds and the file is in `hTeam.Branch` | `RequireMerge`: G in reach, target H's worktree is cut for H, live workers {H} are in R's reach → `Merge` | ✅ conforms |
| US-05.new-b | An agent cannot merge into the branch of a Worktree outside its Agent Subtree | refused "for the Developer only"; H2's branch unchanged | `:758` checks the refusal text and that H2's `rev-parse` is unchanged | `MergeTargetOf` → H2's worktree → cut for H2, not in reach(H1) → `ErrOutsideReach` (`authorization/usecase.go:73-82`) | ✅ conforms for the scenario as written |
| §4 rule | A merge writes only inside the Agent Subtree (a branch of a subtree Worktree, or one no Worktree owns) | any merge by an agent into another agent's Worktree branch is refused | covered only by the exact-name scenario above; there is no test for another spelling of the branch name | `MergeTargetOf` matches `Branch` by exact string (`worktree/usecase.go:295`), while git on a case-insensitive volume resolves `CAJEX/H2` to `cajex/h2`. Reproduced: H1's merge into H2's branch is allowed and moves it (review I-4). A concurrent removal can also change the target after the check (review N-6) | ❌ **violates** |
| US-01.3 (regression) | Agent cannot merge+remove its sibling's worktree | refused; folder, branch and base unchanged | `:263` | the first `RequireWorktree` inside `RequireMerge` refuses before the target lookup (unit "refused before its target is looked at") | ✅ conforms |
| US-05.3 / .10 / .11 (regression) | merge of a Sub-agent's worktree into the project branch / refusal when shared with an outsider / refusal when not cut | as round 4 | `:624`, `:721`, `:775` | `found=false` for the project folder's branch → allowed; the other two are refused by the first check | ✅ conforms ×3 |
| US-01.8 (regression) | Developer merges from a Terminal | merged | `:349` | `RequireMerge` returns early for the Developer | ✅ conforms |
| US-06 (changed code) | The Daemon started from a script stops on Ctrl-C, etc. | as round 4 | US-06 sub-tests PASS | supervisor now also handles TSTP/CONT and exits 128+n; the INT/TERM/HUP paths are unchanged | ✅ conforms |
| BRIEF #14 / #15 | decisions recorded | — | — | match ARCH §8.4–8.5 and the code | ✅ (ARCH §8.5 "Check then act" is out of date: see review N-6) |

### Carried forward (unchanged since round 4, AC re-run PASS)

US-01.1–.2, .4–.7, .9–.11; US-02.1–.3; US-03.1–.6; US-04.1–.3; US-05.1, .2, .4–.9, .12–.14; US-06 scenarios:
✅ conforms (round-4 matrix below; the round-4 "unclear" rows were resolved there by re-reading the code and the
passing AC).

### Gaps / orphans

- **Gap:** no AC or unit test uses a base branch spelled differently from the stored branch (review I-4). Suggested
  scenario: "An agent cannot merge into a sibling's branch named in another letter case". It should be refused,
  either at spawn ("base branch not found") or at merge.
- **Gap:** `TestTakeSupervisorLink/"a mark without an inherited pipe is dropped"` always skips under `go test` on this
  machine (review N-7).
- No orphans: the new code (`IMergeTargetReader`, `RequireMergeInReach`, supervisor changes) traces to PRD §4 /
  US-05 and BRIEF #14–15.

---


## Round 4 (2026-12-10, HEAD 465ea1f)

**Oracle:** `PRD.md` v1.1 (Gherkin AC US-01 … US-06, §4 rules). **Diff:** `origin/main...465ea1f`.
**Reviewer:** review-agent (Opus 5.5). Expected outcomes were written from the PRD before the code was opened (Phase 2),
then the test and the code were judged separately against them. Jev (TypeSafe decision model) ran on the 19 clauses that
changed this round (revised US-01.3, US-05, US-06); clauses unchanged since round 3 (US-01 except .3, US-02 … US-04)
are carried forward from my audit with "Jev: not run (unchanged since round 3)".

**Ceiling:** static conformance audit. It reads the tests and the code paths against the spec's expected outcome. It
does not run scenarios it makes up. The only exception is the I-3 probe recorded in `REVIEW-REPORT.md`, which was run
from a scratch copy outside the repository. The mapped acceptance tests were run as corroboration only.

### Evidence

| Command | Result on `465ea1f` |
|---|---|
| `go test -race -count=1 ./...` | PASS (24 packages ok, no race reports) |
| `go test -tags acceptance -count=1 ./test/acceptance/... -run TestAuthorization` | PASS (20.8 s); `-v` re-run: 48 PASS lines (6 stories + 42 sub-tests), 0 FAIL, 0 SKIP |
| `AC-REPORT.md` | 42/42 PASS (whole suite 221.8 s) |

### Traceability Matrix

Legend: Shadow = my verdict (test audit / code audit). Status / Jev columns are copied from `jev_audit.py` as returned.

| ID | Scenario | Oracle (from spec) | Test | Code | Shadow | Jev test / code | Status | Route |
|---|---|---|---|---|---|---|---|---|
| US-01.1 | Developer starts an agent from own terminal | agent running | `authorization_test.go:240` | guard → developer (`authorization/domain.go:40`) | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-01.2 | Agent's command cannot start an agent | refused "for the Developer only"; only A in shop | `:252` | `StartAgent` not in either list → `Decide` denied (`domain.go:58`) | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-01.3 | Agent's command cannot merge+remove its **sibling's** worktree (revised) | refused "for the Developer only"; H2's folder and branch exist; base unchanged | `:263` (all three asserted) | subtree procedure → `RequireWorktreeInReach` (`worktree/delivery.go:113`) → cut for H2 ∉ reach(H1) → `ErrOutsideReach` (`authorization/usecase.go:56`) | asserts / produces | asserts 0.99 / produces 0.73 | ✅ conforms | recheck: re-read path + test PASS |
| US-01.4 | Agent cannot freeze a project | refused; not frozen | `:282` | `FreezeProjects` not listed → denied | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-01.5 | Agent cannot read another project's agents | refused "for the Developer only" | `:293` | `ListAgents` → project ∉ reach → `ErrOutsideReach` (`agent/delivery.go:123`), its text contains "for the Developer only" | asserts / produces | not run (path changed, outcome unchanged) | ✅ conforms | — |
| US-01.6 | Program started by an agent cannot register a project | refused; no new project | `:304` | lineage → agent; ProjectService denied | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-01.7 | Agent may ask for Health Check | "serving" | `:337` | HealthService in `agentServices` | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-01.8 | Developer merges a worktree from a Terminal | work in base branch | `:349` | Terminal → developer → `Decide` allowed, `reachOf` → everything | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-01.9 | Developer keeps every Developer action | list running → freeze → thaw → stop | `:374` | developer path | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-01.10 | Program the Daemon runs during a spawn cannot register a project | refused; no new project | `:317` loop (direct and `( … ) &` forms) | `Source = daemonHelper` → denied | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-01.11 | Developer actions work again once the agent has exited | projects listed | `:398` | per-request lookup; exited agent not live | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-02.1 | Running agent spawns with own token | depth 1 | `:419` | `Authenticate` | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-02.2 | Running agent reads inbox with own token | receives the Message | `:434` | | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-02.3 | Developer cannot use agent tool without token | "agent token is missing or invalid" | `:447` | | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-03.1 … US-03.6 | Token lives with its agent (running ok, frozen ok, stopped / exited / restart / >7 d refused) | as round 3 | `:460`–`:541` | `Authenticate` (unchanged) | asserts / produces | not run (unchanged) | ✅ conforms ×6 | — |
| US-04.1 | Sub-agent using parent's token refused | refused; no Sub-agent | `:545` | | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-04.2 | Token from outside acts as its agent | team of shop | `:558` | | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-04.3 | Token does not unlock Developer actions | "for the Developer only" | `:568` | `StartAgent` denied whatever the source | asserts / produces | not run (unchanged) | ✅ conforms | — |
| US-05.1 | Root Agent stops its Sub-agent | H exited | `:599` | `agent/delivery.go:174` → `RequireAgentInReach` → `NewReachDomain` (`domain.go:86`) | asserts / produces | asserts 0.72 / unclear 0.56 | ❔ unclear | escalate (disagree) |
| US-05.2 | Root Agent stops a grandchild | G exited | `:611` | breadth-first walk includes G | asserts / produces | asserts 0.89 / unclear 0.64 | ❔ unclear | escalate (disagree) |
| US-05.3 | Root Agent merges and removes Sub-agent's worktree | H's work in base; folder + branch gone | `:624` | `worktree/delivery.go:112` → in reach → `Merge` + `removeLocked` | asserts / produces | asserts 0.96 / unclear 0.77 | ❔ unclear | escalate (disagree) |
| US-05.4 | Cannot remove a worktree its Sub-agent still works in | refused because in use; folder exists | `:641` | in reach → `Remove` → `refuseInUse` (`worktree/usecase.go:180`) | asserts / produces | asserts 0.95 / produces 0.88 | ✅ conforms | accept |
| US-05.5 | Root Agent looks at Sub-agent's changes | file listed | `:653` | `change/delivery.go:128` | asserts / produces | asserts 0.99 / unclear 0.61 | ❔ unclear | escalate (disagree) |
| US-05.6 | Agent sees only its Agent Subtree | R, H listed; S not | `:666` (both `list` and `list --project`) | `agent/delivery.go:115-141` filters agents and frozen projects | asserts / produces | asserts 0.97 / produces 0.35 | ✅ conforms | escalate (low confidence) |
| US-05.7 | Sub-agent cannot stop its sibling | refused "for the Developer only"; H2 running | `:683` | H2 ∉ reach(H1) | asserts / produces | asserts 0.97 / unclear 0.33 | ❔ unclear | escalate (disagree) |
| US-05.8 | Sub-agent cannot stop its parent | refused; R running | `:696` | walk goes down only | asserts / produces | asserts 0.96 / unclear 0.36 | ❔ unclear | escalate (disagree) |
| US-05.9 | Agent cannot stop an agent of another project | refused; B running | `:708` | `ProjectAgentsOf` is R's project only | asserts / produces | asserts 0.97 / produces 0.29 | ✅ conforms | escalate (low confidence) |
| US-05.10 | Cannot merge a worktree shared with an outsider | refused; base unchanged | `:721` | `IncludesWorktree` with live worker T ∉ reach (`domain.go:115`) | asserts / produces | asserts 0.93 / produces 0.67 | ✅ conforms | recheck: re-read + test PASS |
| US-05.11 | Cannot merge a worktree not cut for its subtree | refused; base unchanged | `:742` | no `Cut` link → `found=false` → `ErrOutsideReach` (`usecase.go:55`) | asserts / produces | asserts 0.91 / unclear 0.41 | ❔ unclear | escalate (disagree) |
| US-05.12 | A program the Daemon runs has no Agent Subtree | refused "for the Developer only" | `:760` | `Source = daemonHelper` → `Decide` denied (`domain.go:72`) | asserts / produces | asserts 0.91 / produces 0.28 | ✅ conforms | escalate (low confidence) |
| US-05.13 | Token from outside manages its agent's subtree | H exited | `:770` | guard resolves token → `AgentID = R` (`delivery.go:69-80`) | asserts / produces | asserts 0.97 / unclear 0.71 | ❔ unclear | escalate (disagree) |
| US-05.14 | Token from outside cannot reach outside its subtree | permission denied "for the Developer only"; S running | `:782` | S ∉ reach(R) | asserts / produces | asserts 0.97 / produces 0.45 | ✅ conforms | escalate (low confidence) |
| US-06.1 | Daemon from a script stops on Ctrl-C | stops cleanly; new Daemon on same home | `:852` (exit 0, gone, restart) | supervisor forwards SIGINT (`daemon_supervisor.go:66-71`) | asserts / produces | asserts 0.32 / produces 0.31 | ✅ conforms | escalate (low confidence) |
| US-06.2 | … stops when asked to terminate | stops cleanly; restart | `:863` | SIGTERM forwarded | asserts / produces | asserts 0.84 / produces 0.47 | ✅ conforms | escalate (low confidence) |
| US-06.3 | … stops when its command is killed | stops; restart | `:875` | pipe EOF → `supervisorGone` (`daemon.go:251-259`) | asserts / produces | asserts 0.55 / produces 0.24 | ✅ conforms | escalate (low confidence) |
| US-06.4 | Daemon helper is not the Developer under a supervisor | refused; no project | `:886` | child leads its group (`Setpgid`), `os.Getpid()` is the child's pid | asserts / produces | asserts 0.99 / unclear 0.29 | ❔ unclear | escalate (disagree) |

**Why Jev says "unclear":** every disagreement is "unclear", never "diverges". Each one comes from a code path that
crosses the guard, the reach use case, a reader implemented in another feature and the handler, so a few line ranges
cannot show all of it. I re-read each full path, and every mapped acceptance sub-test PASSES on `465ea1f` (corroboration).
My shadow verdict is conforms for all 41 PRD scenarios.

### Business rules (PRD §1 / §4)

| Rule | Status |
|---|---|
| §4 "What each caller may do": Subtree Actions only on its own Agent Subtree, the rest "for the Developer only", new RPCs Developer-only by default | Met. All 14 subtree procedures check the target in their handler (`agent`, `worktree`, `change` delivery). Every other RPC is denied by `Decide`. |
| §4 "Whose Agent Subtree" (work → its agent; token must match; outside work → token's agent; helper / unknown → none) | Met (`domain.go:40-82`, `delivery.go:62-82`) |
| §4 "Listing agents" (only own subtree, other project refused) | Met (also filters frozen project ids) |
| §4 "Finding a Sub-agent's Worktree" (team list and spawn answer name it) | Met (`worktree_id` field 12, MCP and CLI) |
| §4 "Worktree in use" refused for agents as for the Developer | Met (`refuseInUse` under the worktree lock) |
| §1 / US-05 goal: "it still cannot touch its siblings', its parent's or another project's work" | **🔴 violation (I-3).** A Subtree Action can write into a branch outside the subtree. H1 spawns G with `base_branch` set to sibling H2's branch, then merges G's (in-reach) Worktree. H2's branch moves, and H2's live checkout is fast-forwarded. Reproduced; see REVIEW-REPORT Round 4. |
| §6 Security: refusals reveal nothing | Met. An unknown agent, an unknown worktree, a worktree that was not cut, an outsider and another project all get the same `ErrOutsideReach` text. |

### Orphans

None. `worktree_id` in the team list and the spawn answer is backed by §4 "Finding a Sub-agent's Worktree".

### Summary

✅ 32 conforms · ❔ 9 unclear (Jev disagreements, shadow = conforms, tests PASS) · 🔴 1 business-rule violation (I-3) ·
🟠 0 · 🟡 0 · ❌ 0 · ⚠️ 0. Scenario conformance (shadow) 41/41.

**Jev:** ran on 19 clauses. **Needs James:** US-05.1, .2, .3, .5, .7, .8, .11, .13, US-06.4 (disagree: Jev "unclear");
US-05.6, .9, .12, .14, US-06.1, .2, .3 (low confidence); and the I-3 business-rule violation.

### Verdict — Round 4: **FAIL**

All 41 scenarios conform. The US-05 goal ("cannot touch its siblings' … work") is violated through the spawn
`base_branch` + merge route (I-3). Fix it, or have the owner rule it an accepted limit in PRD §7, then re-run.

---


## Round 3 and earlier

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
