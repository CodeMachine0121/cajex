# Follow-up after Round 6 (main-agent, 2026-12-10)

Round 6 passed with nits N-9 and N-10; both were closed without changing the reviewed security logic:
- **N-9** — `WorktreeProxy.AddWorktree` maps git's "already exists" refusal to `worktree.ErrWorktreeBranchExists`
  (unit test `adding a branch git already has is refused as an existing branch`).
- **N-10** — spec aligned with the fail-closed implementation: PRD §7 now says names that differ only in letter case
  count as the same owner when deciding where a merge writes.
Full suite re-run on the follow-up commit: `go test -race ./...` PASS, `golangci-lint` 0 issues, acceptance PASS.

# Review Report — Agent Authorization

## Round 6 (2026-12-10, HEAD 4275a89)

**Diff:** `ee058f8..4275a89` in depth (the I-4 / N-6 / N-7 / N-8 / P-2 fix). `origin/main...4275a89` re-checked where
the fix touches it: every `BranchExists` caller (spawn base, new-branch collision, re-pointing lineage,
`DefaultBranch`, `BranchTip`, removal), the single merge entry point, and the Developer path.
**Reviewer:** review-agent (Opus 5.5), independent of the implementer's model.
**Inputs:** branch diff, `ARCH.md` §8.5, `PRD.md` (new US-05 scenario, §4, §7), `AC-REPORT.md`, `.sdd/REVIEW.md`,
`CLAUDE.md` + `.claude/rules/`.

### Verdict: **PASS**. No open Important. Two new nits (N-9, N-10), neither weakens the check.

| Round | HEAD | Result |
|---|---|---|
| 1 | `d604eb2` | FAIL — I-1 |
| 2 | `987f63b` | FAIL — I-2 |
| 3 | `4171550` / `a66b395` | PASS (N-3 open) |
| 4 | `465ea1f` | FAIL — I-3; N-4, N-5 |
| 5 | `ee058f8` | FAIL — I-4; N-6, N-7, N-8, P-2 |
| 6 | `4275a89` | **PASS** — I-4, N-6, N-7, N-8, P-2 fixed; N-9, N-10 new nits |

### Tests on `4275a89`

- `go test -race -count=1 ./...` — PASS (25 packages ok, no race reports).
- `go test -tags acceptance -count=1 ./test/acceptance/... -run TestAuthorization -v` — PASS (22.4 s), 51 PASS lines
  (6 stories + 45 sub-tests), 0 FAIL, 0 SKIP.

### Round-5 findings

| ID | Status | Evidence |
|---|---|---|
| I-4 | **Fixed** | `BranchExists` now runs `for-each-ref --format=%(refname) refs/heads/` and checks for an exact line match (`internal/infrastructure/git/worktree_proxy.go:108-114`). The round-5 probe, re-run on `4275a89` (`…/scratchpad/review6/repo/test/review6/case_test.go`), now fails at `Create` with `base branch not found`. `MergeTargetOf` also matches owners with `strings.EqualFold` (`internal/worktree/usecase.go:299`) as a second line of defence. A new AC scenario and new unit tests cover it. |
| N-6 | **Fixed** | `RequireMerge` returns the base it approved. `MergeWorktree` passes it on as `ApprovedBaseBranch` (`internal/worktree/delivery.go:113-122`). `Merge` refuses with `ErrMergeBaseChanged` when the base it finds under the lock differs (`internal/worktree/usecase.go:340-342`). The round-5 race probe (`…/review6/race_test.go`) now gets "base branch changed since the merge was allowed; try again: cajex/h2", and H2's checkout is untouched. The base cannot gain a new owner between the check and the merge: `Create` only makes new branches and refuses a name that is taken. ARCH §8.5 has been updated. |
| N-7 | **Fixed** | `TestTakeSupervisorLink` re-runs the test binary with `ExtraFiles` set to fd 3 = a pipe or `/dev/null`. All 3 cases run under `go test -v`, none skip. The probe child prints a line that the parent requires, so a skipped child would fail the test. |
| N-8 | **Fixed** | PRD §7 "Branches outside Cajex's records" spells out the rule. |
| P-2 | **Fixed** | `Merge` takes the lock first, then reads the record again (`internal/worktree/usecase.go:315-319`). A unit test covers a stale first read. |

### Security pass: trying to get past the merge-target check again

Real git 2.50.1 (Apple), a case-insensitive APFS volume, and the proxy as built
(`…/scratchpad/review6/repo/test/review6/spell_test.go`). `BranchExists` was called with each spelling, for loose
refs and again after `pack-refs --all`:

- **Refused:** `CAJEX/H2`, `Cajex/h2`, `cajex/H2`, `refs/heads/cajex/h2`, `heads/cajex/h2`, `cajex/h2/`, `cajex/h2.`,
  `cajex//h2`, `./cajex/h2`, `cajex/h2@{0}`, `cajex/h2^0`, `cajex/h2~0`, `@{-1}`, `HEAD`, `@`,
  `"cajex/h2\nrefs/heads/main"`, and the NFD spelling of an NFC branch `café`.
- **Accepted:** only the exact names `cajex/h2`, `main`, `café` (NFC), and a symbolic ref `refs/heads/alias`. A symbolic
  ref under `refs/heads/` can only be made with git directly, which is the accepted same-user escape (PRD §7). Cajex
  never creates one.
- **Unicode:** Cajex branch names are `cajex/` + `[a-z0-9-]` (`internal/worktree/domain.go:53-77`), so NFC/NFD cannot
  alias a Worktree branch. Developer branches are owned by no Worktree anyway.
- **Branch renamed or created after the spawn:** a recorded base that disappears is re-pointed by `liveBaseLocked`
  along recorded lineage. The candidates are exact recorded names, each checked by the exact `BranchExists`. A new
  Worktree cannot take an existing branch, so a branch owned by no one cannot later become an outsider's.
- **Approved base under the lock:** compared with `!=` against the same `liveBaseLocked` result the check used. The
  stored base may be re-pointed before the refusal, but that is the true live base and nothing is written.
- **Developer path:** `RequireMerge` returns `""` before any lookup, and `Merge` skips the comparison when it gets
  `""`. AC US-01.8 passes. An agent whose `MergeTargetOf` returns an empty base is refused (fail-closed, unit test).
- **Other `BranchExists` callers:** spawn base (exact now, as intended). The `DefaultBranch` candidates are better
  than before, because a `Main` branch is no longer reported as `main`. `BranchTip` and the removal branch check see
  only Cajex's lowercase names. The new-branch collision check in `Create`: see N-9.
- **Dependency direction:** `worktree/usecase.go` now imports `authorization` for `MergeTargetVo`, the type that the
  consumer-owned `IMergeTargetReader` returns. `worktree/delivery.go` already imported it, and there is no cycle. The
  interface is in the consuming feature's `repository.go`, the mock only calls `m.Called`, and the tests are
  table-driven.

### Nits

- **N-9 (collision check is now exact, git still refuses)** `internal/worktree/usecase.go:101-107`. The "branch
  taken" check before `AddWorktree` now uses the exact `BranchExists`. On a case-insensitive disk a Developer branch
  `Cajex/foo` (loose) no longer counts as taking `cajex/foo`. Spawning an agent named `foo` then reaches
  `git worktree add -b cajex/foo`, which fails with `fatal: a branch named 'cajex/foo' already exists` (reproduced).
  The client gets an unmapped git error instead of `ErrWorktreeBranchExists` (AlreadyExists). This fails closed and
  needs an unusual Developer branch name. A possible fix is to map that git failure to `ErrWorktreeBranchExists`, or to
  compare with `EqualFold` for the collision check only.
- **N-10 (defence in depth is stricter than PRD §7's wording)** `internal/worktree/usecase.go:299`. PRD §7 says a name
  in other letters' case "is a different branch". On a case-sensitive disk (Linux), a Developer branch `CAJEX/H2` can
  exist next to H2's `cajex/h2`. `MergeTargetOf` then attributes it to H2, so an agent's merge into it is refused,
  although by §4 it is owned by no Worktree and allowed. This fails closed and only matters on case-sensitive disks
  with such a name. Either accept it and add a sentence to §7, or leave it.

### Pre-existing / accepted

- **Packed-ref shadowing on case-insensitive disks.** If a branch exists only in `packed-refs` and someone creates a
  loose ref that differs only in case, git reads the loose file for both names. Cajex never creates a branch name with
  capitals, so this needs git to be used directly (the accepted escape). Behaviour is unchanged from before the branch.

---

## Round 5 (2026-12-10, HEAD ee058f8)

**Diff:** `465ea1f..ee058f8` in depth (the I-3 / N-4 / N-5 fix); `origin/main...ee058f8` re-checked where the fix touches
it (worktree base lookup, removal re-pointing, git proxy, the single merge entry point).
**Reviewer:** review-agent (Opus 5.5), independent of the implementer's model.
**Inputs:** branch diff, `ARCH.md` §8.2–8.5 and §9, `PRD.md` (two new US-05 merge scenarios, §4 "A merge writes only
inside the Agent Subtree"), `AC-REPORT.md`, `.sdd/REVIEW.md`, `CLAUDE.md` + `.claude/rules/`.

### Verdict: **FAIL** — 1 open Important (I-4)

| Round | HEAD | Result |
|---|---|---|
| 1 | `d604eb2` | FAIL — I-1 |
| 2 | `987f63b` | FAIL — I-2 |
| 3 | `4171550` / `a66b395` | PASS (N-3 open) |
| 4 | `465ea1f` | FAIL — I-3; N-4, N-5 |
| 5 | `ee058f8` | **FAIL** — I-3, N-4, N-5 fixed; I-4 new (bypass of the I-3 check); N-6, N-7, N-8, P-2 |

This is the fifth round, past the 3-round limit in `CLAUDE.md`: escalate to the owner.

### Tests on `ee058f8`

- `go test -race -count=1 ./...` — PASS (24 packages ok, no race reports).
- `go test -tags acceptance -count=1 ./test/acceptance/... -run TestAuthorization -v` — PASS (26.5 s), 50 PASS lines
  (6 stories + 44 sub-tests), 0 FAIL, 0 SKIP. Both new US-05 merge scenarios pass.

### Round-4 findings

| ID | Status | Evidence |
|---|---|---|
| I-3 | **Fixed for the exact branch name** | `MergeWorktree` now calls `RequireMergeInReach` (`worktree/delivery.go:113`). `ReachUseCase.RequireMerge` (`authorization/usecase.go:73-82`) also runs the worktree check on the Worktree that owns the live base branch (`WorktreeUseCase.MergeTargetOf`, `worktree/usecase.go:281-300`). The Developer returns early. Re-pointing when the recorded base is gone is followed, because `MergeTargetOf` uses `liveBase`. AC "An agent cannot merge into the branch of a Worktree outside its Agent Subtree" passes. **But see I-4: a different spelling of the same branch gets past it.** |
| N-4 | Fixed | `exitCodeOf` gives 128+signal (`daemon_supervisor.go:89-94`; unit test kills with TERM → 143). On SIGTSTP the supervisor sends SIGSTOP to the Daemon and then to itself. On `fg`/`bg` the shell's SIGCONT reaches the supervisor, which passes it on (`default` branch). A `kill %1` on a stopped job (TERM+CONT) is passed on too. |
| N-5 | Fixed | `takeSupervisorLink` now adopts fd 3 only when it is a FIFO (`daemon_supervisor.go:101-104`). Probe: with the mark set and fd 3 as `/dev/null` or closed (the Go runtime's descriptor), the link is `nil`. The leftover case (the mark leaked **and** an unrelated pipe on fd 3) is accepted. See N-7 for the test. |

### Important

#### I-4 — A case-variant spelling of a sibling's branch gets past the merge check (macOS)  *(CONFIRMED, reproduced)*

- **Where:**
  - `internal/worktree/usecase.go:295` `MergeTargetOf` matches the owner by exact string:
    `candidate.Branch == domain.BaseBranch()`.
  - `internal/infrastructure/git/worktree_proxy.go:106-112` `BranchExists` (`show-ref --verify refs/heads/<name>`).
    `BranchTip` (`:220`) and `UpdateBranch` (`:294-300`, `update-ref refs/heads/<name>`) all resolve loose refs
    through the file system. On a case-insensitive volume (macOS default APFS, the main platform), `CAJEX/H2`
    therefore *is* `cajex/h2`. `CheckoutOfBranch` (`:262`) compares exactly, so it does not see that the branch is
    checked out.
  - `internal/worktree/usecase.go:85-92` `Create` accepts the spawn's `base_branch` as given and stores it unchanged.
- **Scenario (reproduced on `ee058f8`):** R spawned H1 and H2. H1 spawns G with `base_branch = "CAJEX/H2"` (H2's
  branch upper-cased). `BranchExists` says yes and the spawn succeeds. G commits `planted.txt`. A command run by H1
  merges G's worktree. Then:
  1. `MergeTargetOf` finds no Worktree whose `Branch` equals `"CAJEX/H2"`, so `found=false`, the merge is treated
     like one into the project folder's branch, and `RequireMerge` allows it.
  2. `Merge` calls `CheckoutOfBranch("CAJEX/H2")`, which reports the branch as not open, so the uncommitted-changes
     check on H2's checkout is skipped. `update-ref refs/heads/CAJEX/H2` then moves **`cajex/h2`**.
  3. H2's branch moved (`d003be0` → `317e7a9`), but its live checkout was not fast-forwarded. `git status` in H2's
     folder now shows `D  planted.txt` staged, so H2's next commit silently reverts G's change.

  Probe: `/private/tmp/claude-501/s/520508887330/scratchpad/review5/repo/test/review5/case_test.go`. It uses a real
  git repository, a real SQLite store, the real `WorktreeUseCase` as `IMergeTargetReader`, and
  `authorization.ReachUseCase.RequireMerge` with H1 as the caller. `RequireMerge` returns `nil`, and H2's branch moves.
  Plain git confirmation (git 2.50.1): `show-ref --verify refs/heads/CAJEX/H2` succeeds and `update-ref` moves
  `cajex/h2`.
- **Why Important:** this is exactly the PRD §4 rule "A merge writes only inside the Agent Subtree" and the
  round-4 I-3 effect, reached deterministically through Daemon actions only. It is worse than I-3: it bypasses the
  dirty-checkout guard and leaves the victim's checkout inconsistent. It works as long as the target ref is loose,
  which is the case for every branch Cajex creates until `git gc` packs it.
- **Suggested fix:** make branch identity exact at the boundary. In the git proxy, `BranchExists` should list
  `git for-each-ref --format=%(refname) refs/heads/<name>` and require an exact (case-sensitive) match, or check the
  name against `git for-each-ref refs/heads/` output, so `Create` rejects `CAJEX/H2` with `ErrBaseBranchNotFound`.
  For defence in depth, `MergeTargetOf` could compare branches case-insensitively, or by resolved ref and checkout
  folder. Add a unit test that uses a case-variant base.

### Nits

- **N-6 (check then act on the merge target)** `internal/worktree/delivery.go:113-116`, `internal/worktree/usecase.go:306-311`.
  The target is computed by `RequireMergeInReach` outside the worktree lock, and `Merge` re-reads the record and
  re-points its base later. Interleaving reproduced deterministically: H1 spawns G1 cut from H2's branch, then G2 cut
  from G1's branch, and G2 saves work. H1 sends `merge G2` and, at the same time, `remove G1`. The check sees target =
  G1 (in reach). The removal then re-points G2's base to `cajex/h2`. `Merge` writes `planted.txt` into H2's branch and
  checkout (probe `/private/tmp/claude-501/s/520508887330/scratchpad/review5/repo/test/review5/race_test.go`:
  "merged into cajex/h2"). The real race window is about one git subprocess plus a few store reads, and it needs a
  deliberately concurrent agent, so this is graded Nit. ARCH §8.5 "Check then act" also no longer holds as written
  (it says only a sharing spawn can race). Cheap fix, ideally with I-4: have the check return the base branch it
  approved, pass it in `MergeWorktreeDto`, and have `Merge` refuse (or re-check) under the lock when `liveBaseLocked`
  gives a different base.
- **N-7** `cmd/cajex/daemon_supervisor_test.go:225-235`. Under `go test` the test process inherits a pipe on fd 3, so
  "a mark without an inherited pipe is dropped" always **skips** on this machine (`-v`: `SKIP`). The N-5 fix is
  therefore not covered by the suite. I verified it with a separately built test binary (`3</dev/null`, `3<&-` → `nil`).
  Suggest running the check in a child process started with fd 3 set explicitly (e.g. `ExtraFiles` with `/dev/null`),
  or factoring the `fstat` mode test so it can be driven with a non-FIFO file.
- **N-8 (spec note)** `internal/worktree/usecase.go:294-299`. A branch "no Worktree owns" is allowed. That includes
  a branch checked out in a folder Cajex did not record (e.g. a `git worktree add` by the Developer) where another
  project agent may be running. `Merge` would fast-forward that live checkout. PRD §4 explicitly allows the project
  folder's branch, so this behaviour conforms to the spec. Consider wording PRD §7 so "another agent's branch" is
  clearly limited to branches of recorded Worktrees.

### Pre-existing

- **P-2** `internal/worktree/usecase.go:306-311,326`. `Merge` reads the record before taking the lock. If a
  concurrent removal re-points this worktree's base while `Merge` waits, `liveBaseLocked` runs on the stale base. It
  finds the removed branch gone with no record left to walk, so it falls back to the default branch and overwrites
  the stored, correctly re-pointed base. The merge then lands in `main` rather than the re-pointed parent branch.
  This is not an escape: the project folder's branch is allowed. Fix: re-read the record after taking the lock, the
  same way `liveBase` does.

### Security pass — checked and holding

- **Recorded base gone / re-pointing:** `MergeTargetOf` uses `liveBase`, so a base deleted outside Cajex is resolved
  through the lineage before the check (G2 cut from G1 cut from H2's branch; G1's folder and branch deleted by hand →
  target H2 → refused). The only gap is the concurrent removal in N-6.
- **Base branch owned by two Worktrees:** not reachable. Every Worktree branch is `cajex/<slug>`, owner names are
  lower-cased into the slug, and `Create` refuses a branch that is taken. `MergeTargetOf` takes the first match.
- **Base is the caller's own Developer-made Worktree:** refused (not cut for the subtree, as in US-05.11). This
  matches PRD §4 wording. It is reached only with an explicit `base_branch`, because a Root Agent has no link and so
  defaults to the repository's current branch.
- **Project folder's branch:** allowed by rule. A branch checked out in an unrecorded folder: see N-8.
- **Merge with remove:** the target check runs before anything changes. Removal stays under the "in use" guard
  inside the lock. Re-pointing of other records on removal is unchanged from round 4.
- **Developer path:** `RequireMerge` returns before any lookup for `CallerKindDeveloper` (unit test "the Developer
  merges anything without a lookup"; AC US-01.8 passes). Daemon helpers and unknown callers are still refused by
  `RequireWorktree`.
- **Single entry point:** `WorktreeUseCase.Merge` is called only from `worktree/delivery.go:116`. The CLI and TUI
  merges both go through that RPC.
- **Supervisor:** SIGTSTP / SIGCONT handling, 128+n exit codes and the fd-3 FIFO check are reviewed above. No
  leaked processes: the Daemon still sees EOF on the link when the supervisor dies, including when it is stopped
  and then killed.
- **Rules:** new interface `IMergeTargetReader` sits in the consuming feature's `repository.go`. The mock embeds
  `mock.Mock` and only calls `m.Called`. Tests are table-driven. No dependency-direction break.

---

## Round 4 (2026-12-10, HEAD 465ea1f)

**Diff:** `origin/main...465ea1f` (ignore paths per `.sdd/REVIEW.md`). This round covers the new work: Agent Subtree
(US-05, ARCH §8) and the Ctrl-C supervisor (US-06, ARCH §9).
**Reviewer:** review-agent (Opus 5.5), independent of the implementer's model.
**Inputs:** branch diff, `ARCH.md` §8–§9, `PRD.md` v1.1, `.sdd/REVIEW.md`, `CLAUDE.md` + `.claude/rules/`.

### Verdict: **FAIL** — 1 open Important (I-3)

| Round | HEAD | Result |
|---|---|---|
| 1 | `d604eb2` | FAIL — I-1 |
| 2 | `987f63b` | FAIL — I-2 |
| 3 | `4171550` / `a66b395` | PASS (N-3 open: Ctrl-C) |
| 4 | `465ea1f` | **FAIL** — I-3; N-3 fixed (US-06); N-4, N-5 new nits |

### Tests on `465ea1f`

- `go test -race -count=1 ./...` — PASS (24 packages, no race reports; the P-1 flakes did not fire).
- `go test -tags acceptance -count=1 ./test/acceptance/... -run TestAuthorization` — PASS (20.8 s). Re-run with `-v`:
  42/42 scenario sub-tests PASS, 0 FAIL, 0 SKIP.

### Important

#### I-3 — A Subtree Action writes into a branch outside the Agent Subtree (merge into a chosen base branch)  *(CONFIRMED, reproduced)*

- **Where:**
  - `internal/authorization/usecase.go:46-66` `RequireWorktree` checks only the **source** Worktree: it was cut for a
    member and no live outsider works in it. It never checks the branch the merge **writes to**.
  - `internal/orchestrator/usecase.go:104-116` + `domain.go:275` A spawn takes any existing `base_branch`, including
    the branch of a sibling's, the parent's or another Root Agent's Worktree.
  - `internal/worktree/usecase.go:325-351` `Merge` then moves that branch. If the branch is checked out in a live
    folder with no uncommitted tracked changes, it fast-forwards that checkout (`FastForwardCheckout`).
- **Scenario (reproduced on `465ea1f`):** Root Agent R spawned H1 and H2 (new Worktrees). H1 spawns G with
  `base_branch = cajex/h2` (H2's branch). G commits `planted.txt` and exits. A command run by H1 then calls
  `cajex worktree merge <G's worktree>`. The guard and the handler accept it: G is in H1's subtree, and the worktree
  was cut for G. Result: `merged wt-… into cajex/h2`. H2's branch moved from `ded86fb` to `d8ab803`, and `planted.txt`
  appeared in **H2's live checkout while H2 was running**. Probe:
  `/private/tmp/claude-501/s/520508887330/scratchpad/review/repo/test/acceptance/zz_review_probe_test.go` (scratch
  copy, not in the repo).
- **Why Important:** PRD US-05 says the agent "still cannot touch its siblings', its parent's or another project's
  work". US-01.3 refuses H1 merging H2's worktree. This is the same effect reached by a different route: H1 writes its
  own commits into H2's branch and folder through a Daemon Subtree Action. The same route reaches the parent's branch
  (H spawns G with base = R's branch and merges) and another Root Agent's branch.
- **Mitigation context:** agents run as the same user, so an agent could also run `git update-ref` / edit H2's folder
  directly (PRD §7, no sandbox). The owner may rule this an accepted limit. If so, PRD §7 should say so explicitly,
  because today US-05's goal sentence promises the opposite.
- **Suggested fix:** in `RequireWorktree` (merge only) or in an agent-only check in `MergeWorktree`, also refuse
  when the target base branch is the branch of a recorded Worktree that is not in the caller's reach (cut for a
  non-member, or with a live non-member worker). A cheaper alternative: refuse an agent's spawn `base_branch` that
  names another agent's Worktree branch outside the caller's subtree. Add an AC scenario: "A Sub-agent cannot merge
  into its sibling's branch".

### Nits

- **N-4** `cmd/cajex/daemon_supervisor.go:66-78`. (a) A Daemon that dies by a signal makes the supervisor exit `1`
  rather than the shell's `128+n`. (b) Only INT/TERM/HUP are forwarded. Ctrl-Z (`SIGTSTP`) suspends the supervisor
  while the Daemon keeps running. Ctrl-\ (`SIGQUIT`) kills the supervisor with a core dump; the Daemon then stops
  cleanly via the pipe, so that part is fine. Cosmetic job-control mismatch, no safety impact.
- **N-5** `cmd/cajex/daemon_supervisor.go:26,85-96`. The "supervised" mark is just an environment variable. If
  `CAJEX_DAEMON_SUPERVISED=1` leaks into an unsupervised start (e.g. exported in the Developer's shell), the Daemon
  treats fd 3 as the supervisor link. On macOS, fd 3 is then the Go runtime's kqueue. Reproduced: the Daemon starts and
  keeps running, with supervisor-death detection silently meaningless, and `CloseOnExec`/`os.NewFile` act on a
  runtime-owned descriptor. Suggest checking that fd 3 is a pipe (`fstat` → FIFO) before adopting it, else ignore the mark.

### Security pass — checked and holding

- **Forged parent chains:** `ParentAgentID` is set only by `SpawnAgent` from verified claims. `StartAgentRequest` has
  no parent field (`agent.proto:64-74`). The reach walk goes downward only, stays inside the root's project, and keeps
  a visited set (`domain.go:86-101`).
- **Token borrowing:** on subtree procedures the guard resolves the header with `Authenticate` rules
  (`delivery.go:69-80`). A token of another agent from inside agent work → `unauthenticated`. A token from outside
  every agent's work acts for its live agent only. A malformed or non-Bearer header → `unauthenticated`.
- **Daemon helpers / unknown origin:** `Source ∈ {daemonHelper, unknown}` → `Decide` denies subtree procedures even
  with a token (`domain.go:72`). AC US-05.12 and US-06.4 prove it.
- **Sibling / parent / other project / not-cut / shared-with-outsider worktrees:** all refused with the same text.
  Queued, starting and frozen outsiders count as live workers (`FindActive`).
- **Handlers that forget the check:** all 14 listed procedures call `RequireAgentInReach` / `RequireWorktreeInReach` /
  `AgentReachFromContext` first. A handler reached without the guard fails closed (`reachOf` → `ErrDeveloperOnly`).
  Every RPC not listed (StartAgent, Freeze/Thaw, Create/ListWorktrees, Project*, Shell*, MessageService) is denied by
  `Decide`, and new RPCs are denied by default.
- **ListAgents leaks:** agents and `FrozenProjectIds` are filtered to the reach, and another project id → refused.
- **Existence oracle:** an unknown agent id, an unknown worktree id, a worktree that was not cut and an outsider's
  target all return the identical `ErrOutsideReach` text.
- **Races at agent exit / TOCTOU:** the caller is looked up per request. Subtree membership is immutable (parents
  never change, ids are never reused). The remove step is re-checked by `refuseInUse` under the worktree lock. The
  remaining merge-without-remove race with a sharing spawn is accepted in ARCH §8.5.
- **Supervisor:** the Daemon child leads its own group (`Setpgid`), and its pid is the one the policy matches. A
  supervised child that cannot lead its group refuses to start, so there is no re-exec loop. The write end of the pipe
  is `O_CLOEXEC` (the child never holds it). The read end is set close-on-exec in the Daemon before anything is
  started, and the mark is `Unsetenv`'d, so agents inherit neither. Supervisor death, even by `SIGKILL`, gives EOF →
  clean stop. The exit code is passed through.

### Pre-existing

- **P-1** (from round 3) flaky `internal/agent` `TestAgentUseCase_QueuedAgentsStartInOrderWhenPlacesFree` and
  `internal/change` `TestFileDiffDomain_Sections_OneBudgetBoundsTheWholeFile` under `-race`. Neither fired this round.

---

## Round 3 and earlier

**Diff:** `origin/main...a66b395` (ignore paths per `.sdd/REVIEW.md`); round 3 re-review of `987f63b..4171550`
**Round:** 3
**Reviewer:** review-agent (Opus 5.5) — independent of the implementer's model
**Inputs:** branch diff, `ARCH.md`, `.sdd/REVIEW.md`, `PRD.md` (updated at 302c089, 699ebee, a66b395)

## Verdict: **PASS** — no open Important findings

| Round | HEAD | Result |
|---|---|---|
| 1 | `d604eb2` | FAIL — I-1 (Important), N-1, N-2 |
| 2 | `987f63b` | FAIL — I-2 (bypass of the I-1 fix); I-1 direct form, N-1, N-2 fixed |
| 3 | `4171550` (+ docs `a66b395`) | **PASS** — I-2 fixed |

## Round 3

### Verified fix — I-2 (4171550)
- The daemon calls `setpgid(0,0)` at start and refuses to run unless it leads its process group; every helper and
  whatever it leaves behind keeps `pgid == daemon pid`. `Classify` matches the daemon pid against `CandidateIDs()`
  (pid, pgid, sid, ancestors), Terminal exception kept, the daemon itself exempt.
- Independently re-run: my backgrounded-hook reproduction (`( sleep 1; cajex project add … ) &`) is now refused with
  "for the Developer only"; the branch's own AC scenario covers the same form.
- Developers are not affected: Developer processes are never in the daemon's group; agents and Terminals have their
  own sessions (PTY proxy `Setsid`) and are matched first.

### Accepted limit (ruled by authz-sdd, PRD §7 at a66b395)
- A hook that starts with `set -m` (job control) moves its background job to a new process group; once re-parented,
  nothing in its lineage names the daemon → Developer (reproduced). Same class as an agent's `setsid` + double fork.
  Closing it would need the daemon to be a session leader (detaches it from the Developer's terminal).

### Nit
- **N-3** `cmd/cajex/daemon.go` `setpgid(0,0)`: when `cajex daemon` runs in the foreground of a *non-interactive*
  script started from a terminal, the daemon leaves the terminal's foreground group, so Ctrl-C in that terminal no
  longer reaches it (interactive shells and launchd are unaffected: already a group / session leader). Worth a line in
  the docs; no code change required.

### Pre-existing
- **P-1** `internal/agent` `TestAgentUseCase_QueuedAgentsStartInOrderWhenPlacesFree` is flaky (5 s timeout), 1/25 on
  `origin/main` and 1/25 on this branch — not caused by this change. Similarly `internal/change`
  `TestFileDiffDomain_Sections_OneBudgetBoundsTheWholeFile` under `-race` (reported by authz-imple, untouched here).

### Tests on `a66b395`
- `go test -count=1 ./...` PASS (two consecutive full runs). `go test -count=1 -tags acceptance ./test/acceptance/...`
  PASS (203.0 s).

---

# Round 2 findings (987f63b)

## Round 2 — Important

### I-2 — A Daemon helper that backgrounds its call escapes the "Daemon helper" rule  *(CONFIRMED, reproduced on 987f63b)*

- **Where:** `internal/authorization/domain.go` `Classify`: `slices.Contains(lineage.AncestorIDs, p.daemonProcessID)`
  only looks at the **parent chain at request time**. `cmd/cajex` and `internal/infrastructure/git` start helpers
  without their own session/group, and the Daemon is not a session leader (no `Setsid` anywhere except the PTY proxy).
- **Scenario:** agent A writes `.git/hooks/post-checkout` = `#!/bin/sh` + `( sleep 1; cajex project add /other ) &`,
  then calls the allowed `cajex orchestrator spawn`. The Daemon's `git worktree add` runs the hook; the hook returns at
  once, git exits, the background subshell is re-parented to launchd (pid 1). One second later its lineage is
  `[launchd]` — the Daemon is not among the ancestors, it is not in an agent's or Terminal's tree, no token →
  **Developer** → `AddProject` succeeds. This is plain shell `&`, the same pattern the PRD already treats as "a program
  started by an agent" (US-01.6, caught there through the agent's session id) — not a new session / detach (§7).
- **Reproduction:** `TestRepro_BackgroundedHookEscapesGuard` (scratch copy of `987f63b`, helpers of
  `authorization_test.go`): hook output `registered other …`, `ListProjects` = `[other shop]`.
- **Suggested fix:** give Daemon helpers a session id the guard can recognise, the way agents already have one:
  make the Daemon its own session leader at start (launcher starts it with `Setsid`, or the daemon calls `setsid()` /
  re-execs itself when it is not already a group leader), so every helper and whatever it leaves behind keep
  `sid == daemon pid` (agents and Terminals already get their own sessions via the PTY proxy). Then match the Daemon
  pid against `CandidateIDs()` (pid, pgid, sid, ancestors), not only `AncestorIDs`, keeping the Terminal exception.
  Add an acceptance scenario for the backgrounded hook (the PRD rule "and whatever those run in turn" already covers
  it). Only `setsid`/double-fork escapes then remain, which is §7.

## Round 2 — verified fixes

- **I-1** (931972d): direct-call form refused; new AC scenario passes; Terminal exception works
  ("The Developer merges a worktree from a Terminal" still passes). `ShellUseCase.HasLiveShellAmongProcessIDs` only
  counts shells not exited. Reopened by I-2 for the backgrounded form.
- **N-1** (2b40f20): `Authenticate` also refuses when `HasProgramEnded` — closes the drain window. OK.
- **N-2** (987f63b): a gone peer is `Known: false`. Checked that `getsid`/`getpgid` work across sessions on macOS,
  so a Developer in another terminal session is not refused by this change. OK.
- Tests on `987f63b`: `go test -count=1 ./...` PASS; acceptance PASS (191.9 s).

---

# Round 1 findings (d604eb2)

## Important

### I-1 — An agent escapes the guard through a git hook that the Daemon runs for it  *(CONFIRMED, reproduced)*

- **Where:** `internal/authorization/domain.go:390` (`Classify`: anything not in a live agent's tree and without a
  token is the Developer) together with `internal/infrastructure/git/worktree_proxy.go:164` (`git worktree add`, run
  by the Daemon with the repository's own hooks/config) reached from the allow-listed
  `OrchestratorService/SpawnAgent`.
- **Scenario:** agent A (running in "shop") writes `$(git rev-parse --git-common-dir)/hooks/post-checkout`
  containing `cajex project add /other/repo`, makes it executable, then calls the *allowed* agent tool
  `cajex orchestrator spawn …` (default workspace = new worktree). The Daemon runs `git worktree add`; git runs the
  hook as a child of the Daemon. The hook's lineage is Daemon → git → hook: not in any agent's tree, no token →
  classified **Developer** → `ProjectService/AddProject` succeeds.
- **Reproduction:** acceptance-style test against the real daemon in a scratch copy of the branch
  (`TestRepro_GitHookEscapesGuard`, built on the helpers of `test/acceptance/authorization_test.go`): spawn exit 0,
  hook output `registered other <id> …`, and `ListProjects` contains "other". The same route reaches every Developer
  action (merge/remove another agent's worktree, freeze, start agents beyond Max Spawn Depth / Spawn Queue).
- **Why it is not the §7 accepted limit:** the agent does not write a program that leaves its own work; it uses an
  ordinary repository feature and an allowed agent tool, and the Daemon itself launches the code. Hooks are only one
  door: repository config the agent controls (`core.hooksPath`, `filter.<x>.smudge` + `.gitattributes`,
  `core.fsmonitor`, …) is executed the same way by every git command the Daemon runs in that repository, including
  read-only ones (Changes view).
- **Suggested fix (root cause, not per git option):** a process whose lineage contains the **Daemon's own pid** is
  never the Developer unless it is inside a Terminal's tree. Concretely: the guard gets the Daemon pid (or the
  composition root passes it) and an `ILiveTerminalDirectory` (ShellUseCase knows its shells' pids, the same way
  `AgentUseCase` does); `Classify` → Daemon-descendant and not a Terminal → agent with no agent (Developer actions
  refused). Defense in depth (optional): run the Daemon's git with `-c core.hooksPath=/dev/null`. Add an acceptance
  scenario "a git hook run for an agent's spawn cannot register a project". If you think the PRD does not cover
  Daemon-launched helpers, raise it to authz-sdd rather than deciding in code.

---

## Nit

### N-1 — Agent Token still accepted for ~1–2 s after the agent's program ended
- **Where:** `internal/orchestrator/usecase.go:746` checks the *recorded* status; `internal/agent/usecase.go`
  records `exited` only after up to two `drainWindow` (1 s each) waits, while the guard already treats the program
  as ended (`isProgramRunning` false).
- **Scenario:** A starts a left-over program that keeps the PTY open and loops `cajex orchestrator spawn` with
  `CAJEX_AGENT_TOKEN`; A's program exits. For ~1 s (pump never sees EOF because the left-over holds the PTY slave)
  the status is still `running`, so the left-over (now outside the agent's work, `AgentID ""`) spawns as A.
  Low impact (claims keep A's depth/project; the left-over already has Developer power under PRD §7), but it
  contradicts "stops working the moment its agent has exited". Fix: also refuse when the agent has a `running` entry
  whose program has ended (e.g. expose a `HasEnded(id)` from `AgentUseCase`, or mark the record exited before draining).

### N-2 — A peer that is gone before the guard reads it is classified Developer (not fail closed)
- **Where:** `internal/infrastructure/process/process_tree_proxy.go:531-545`. `Getpgid`/`Getsid`/ancestor walk fail
  for a dead pid, but `Known: true` is returned with only the pid → candidate ids `[pid]` → Developer.
  The comment ("its identifier and ancestors still count") is inaccurate: no ancestors are read for a gone process.
- **Scenario:** a process in A's tree connects, forks, and exits before the Daemon's accept loop calls
  `ConnContext`; the child sends the request. Racy and needs a purpose-built program, so it is subsumed by the
  §7 accepted limit — but PRD §4/§6 ask for fail closed when the origin cannot be determined. Fix: if `Getpgid` of
  the peer fails, return `Known: false`.

---

## Observations (no action required)

- **Accepted limit is wider than "hostile program":** ordinary detaching tools already reach it — `tmux new -d …`,
  `screen -dm …`, `osascript -e 'tell app "Terminal" to do script …'`, `launchctl submit …` all run the command
  outside the agent's session and parent chain → Developer. This is exactly PRD §7 (new session + detach), so not a
  finding, but the owner should know the limit is reachable with stock tools, not only custom programs.
- Path matching in `CallerPolicyDomain.Allows` is strict (exactly three segments, no `.`/`..`, exact service name);
  `%2F` / dot-segment tricks are denied. Good.
- Lineage is read once per connection — correct for UDS (peer fixed at connect).
- `starting` map closes the window between `proxy.Start` and `running` (deviation 1) — good; the tiny window between
  `Start` returning and the map write remains (microseconds; program exec is slower).
- Dependency direction holds: `infrastructure/process → authorization`, `orchestrator → authorization`,
  `agent` does not import `authorization`. Mocks embed `mock.Mock` and only call `m.Called`.
- Tests: unit (`go test ./...`) and acceptance both PASS on `d604eb2`.
