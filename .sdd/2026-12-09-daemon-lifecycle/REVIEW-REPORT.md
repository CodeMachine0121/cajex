# Review Report — Daemon Lifecycle Hygiene

Rules: .sdd/REVIEW.md (last updated 2026-12-09)
Design: ARCH.md
Base branch: main

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — BLOCKED

- Date: 2026-12-10
- Reviewer: Claude Opus 5.5 (review-agent, team "lifecycle") — fresh context: yes for the code (this session wrote none
  of it). Note: per the team flow the same session ran `/contract` first, so it had read PRD.md.
- Reviewed: `73d7d78..ec29605` (merge-base with `origin/main`; feature commits `3117fd0..ec29605`) · working tree clean
- Files reviewed: 35 (ignored: `.sdd/**`)
- Scanners: none installed (built-in secret checks ran: 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner installed (`govulncheck` / `gosec` recommended in REVIEW.md); 0 outside-diff
  candidates. Suites run by the reviewer on `ec29605`: `go test ./...` PASS, `go test -race ./internal/...` PASS,
  `go test -tags acceptance ./test/acceptance/...` PASS.
- Actively exploited (KEV), anywhere in the repo: none

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Important | | `internal/infrastructure/git/worktree_proxy.go:209-221`, `internal/worktree/usecase.go:438-451` | Worktree "api" has one saved change; the Developer merges it **without** removal (allowed, US-03). `Merge` lands it as a squash commit whose only parent is the base tip (`internal/worktree/usecase.go:339`), so the branch's own commit is never an ancestor of `main`. The Developer then deletes the folder by hand. Every clean-up round runs `git rev-list --count main..cajex/api` → `1` → "unmerged work" → the Worktree is kept forever and owner "api" can never get a Worktree again, although `main` already contains every change of the branch. The clean-up rule is meant to free exactly such names; it only works for branches with no commits at all or ones landed by a fast-forward Cajex never performs (the unit test models it with `git merge --ff-only`, `worktree_proxy_test.go:670`). Suggested fix: judge "unmerged" the way `Merge` judges "nothing to merge" — `MergeTree(base tip, branch)` and `tip.AlreadyContains(merge)`; a conflict counts as unmerged. | open |
| R1-2 | Important | | `internal/infrastructure/git/change_snapshot.go:187-202`, `internal/infrastructure/git/worktree_proxy.go:28-34`, `cmd/cajex/daemon.go:134` | The snapshot root `os.MkdirTemp("", "cajex-snapshots-*")` is never removed: the store has no close, the daemon's stop hooks (`daemon.go:134`) do not include it, and tests never clean it up. Each daemon start, and every test that builds a `WorktreeProxy` and looks at changes, leaves a folder holding a copy of the checkout's index and the compressed contents of its changed and untracked files. Observed after this round's test runs: **1 058** `cajex-snapshots-*` folders (12 MB) in `$TMPDIR`. Hits the REVIEW.md Fail condition "left behind on a normal stop or in test cleanup", and puts copies of working-tree content (untracked files included) outside the repository after the Daemon has stopped. ARCH §6 accepted the stop-time leak as debt, but the test leak was not considered and the fix is small: give the store/proxy a `Close` that removes its root, add it to the daemon's stop hooks, and call it from `t.Cleanup` in tests (or root the snapshots under `t.TempDir()` / the Cajex home). | open |
| R1-3 | Nit | | `internal/infrastructure/git/change_snapshot.go:88-106` | A prepared snapshot never heals: if its folder is removed under it (a `$TMPDIR` cleaner on a Daemon running for days, which is this feature's own premise), `git add -A` fails on every look and the Review page for that Worktree errors until the snapshot is evicted (only once more than 16 checkouts are looked at) or the Daemon restarts. Evicting the snapshot when `add -A` / `write-tree` fails would let the next look rebuild it. | open |
| R1-4 | Nit | | `internal/agent/domain.go:247-250`, `cmd/cajex/agent.go:119` | `WorksIn` compares paths as text. `cajex agent` sends `filepath.Abs(dir)`, which keeps a symlinked logical path (e.g. `~/code` → `/Volumes/Work/code`), while checkout paths come from `git rev-parse --show-toplevel` (resolved). An Agent started by the Developer from a symlinked path inside a Worktree is not seen, so a forced removal deletes its folder. Not introduced harm (there was no guard before), but the new guard is bypassed; resolving the start folder (`filepath.EvalSymlinks`) when the Agent is accepted would close it. | open |

Fail conditions in REVIEW.md checked explicitly against the diff: UDS only — unchanged; home/socket permissions —
unchanged (snapshot folders are created `0700`, index copies `0600`); agent-token project scoping — unchanged
(`SpawnAgent` still resolves the target within the caller's project before the new `Get`); worktree escape — fingerprint
memo reads through `os.Root`, escaping paths are not memoised; shell/git string concatenation — `HasUnmergedWork` passes
`refs/heads/<base>..refs/heads/<branch>` as one argv element after `--end-of-options`, branch names come from stored,
validated records; dependency direction — `worktree` defines `IAgentPresenceReader` and does not import `agent`;
model statics / hand-written fakes — new mocks embed `mock.Mock` and only call `m.Called`; no SQL/DDL; no money; no
secrets in logs; leftovers on stop / in tests — see R1-2.

Concurrency checked and found sound: agent exit records `exited` in the store before `running` is cleared, so
`NamesWorkingIn` never misses a live Agent that the store already shows as ended; `ChangeSnapshotStore` reads
`snapshot.folder` only when `users == 0`, so eviction never races a look in progress; the listing memo is keyed by
content ids (HEAD, split-off, folder tree), so a remembered listing cannot be stale.

### Spec gaps

- PRD §3 defines "unmerged work" as "saved changes on the Worktree's branch that its Base Branch does not contain".
  Since Cajex merges by squash, add a US-05 scenario that pins the content meaning: *Given a Worktree whose saved change
  was merged without removal and whose folder was then deleted by hand, When a few clean-up intervals pass, Then the
  Worktree is no longer listed and its branch no longer exists.*

## Round 2 — PASS

- Date: 2026-12-10
- Reviewer: Claude Opus 5.5 (review-agent, team "lifecycle") — fresh context: yes for the code (wrote none of it)
- Reviewed: `ca51065..cdf7ea4` (fix commits `34d9da4`, `98eb7d1`, `9cd9c20`, `59cbde2`; tests `fb52233`, `15c9f55`) ·
  working tree clean. A first IMPLE_DONE at `2f0f8d9` was put on hold because the tree was dirty; this round reviews the
  committed result only.
- Files reviewed: 16 (ignored: `.sdd/**`)
- Scanners: none installed (built-in secret checks only) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner installed. Suites run by the reviewer on `cdf7ea4`: `go test -count=1 ./...`
  PASS, `go test -count=1 -race ./internal/...` PASS, `go test -count=1 -tags acceptance ./test/acceptance/...` PASS;
  `$TMPDIR/cajex-snapshots-*` 1058 before and after the three suites (no new leftover).
- Actively exploited (KEV), anywhere in the repo: none

### Findings

None. The round-2 diff was read hunk by hunk and against the code around it; no new Important, Nit or Pre-existing
finding survived verification.

Checked and found sound:
- `forgetVanishedLocked` (`internal/worktree/usecase.go:441`): a squash-merged branch gives a merge tree equal to the
  base tip's → forgotten; base edited further on other lines → still equal → forgotten; work reverted on the base or
  edited differently → different tree or conflict → kept. Errors keep the record and are joined, as before.
- Snapshot root (`cmd/cajex/daemon.go:214`): wiped only after `uds.Listen` took the home lock, so a second Daemon that
  fails the lock never deletes the running one's snapshots; created `0700` under the `0700` home.
- Stop order (`cmd/cajex/daemon.go:135-140`): snapshots close after agents and terminals stop; `Close` drops every
  snapshot from the map, so a later look builds a new one and is refused by `newFolder` (`errSnapshotsClosed`) instead of
  re-creating the root.
- Retry (`internal/infrastructure/git/change_snapshot.go:89`): only a snapshot made by an earlier look is retried, at
  most once, never after the context is cancelled; the failing snapshot is evicted first, so the retry acquires a fresh
  one. Lock order is snapshot mutex → store mutex everywhere; `acquire`/`release` never take a snapshot mutex, so no
  deadlock.
- `cmd/cajex/agent.go:123`: links in the start folder are resolved before it is sent; an unresolvable folder is sent as
  is and refused by the Daemon as before.

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R1-1 | open | fixed in round 2 | content rule at `internal/worktree/usecase.go:441-470`; `HasUnmergedWork` removed from `IWorktreeProxy`; unit cases at `internal/worktree/usecase_test.go:510-560` (incl. conflict → kept); AC "merged without removal is forgotten" (`test/acceptance/lifecycle_test.go:350`) lands the change through Cajex's own merge and passes |
| R1-2 | open | fixed in round 2 | root `<CAJEX_HOME>/snapshots` (`internal/daemon/domain.go`), wiped at start (`cmd/cajex/daemon.go:214`), removed on stop (`:135`, `change_snapshot.go:269`); unit tests root under `t.TempDir()`; AC killed/stopped scenarios pass; no new `$TMPDIR` folder across all three suites |
| R1-3 | open | fixed in round 2 | `change_snapshot.go:89` drops a failing earlier snapshot and retries once; tests `change_snapshot_test.go:349`, `:360` |
| R1-4 | open | fixed in round 2 | `cmd/cajex/agent.go:123` resolves links; AC `test/acceptance/lifecycle_test.go:546` |

### Spec gaps

- PRD has no scenario for R1-4 ("An Agent started from a link to a folder inside the Worktree blocks removal"), although
  an acceptance test exists for it (`test/acceptance/lifecycle_test.go:546`). Add it to US-02.

### Follow-ups (zero tech debt; not blocking this feature)

- 1 058 `cajex-snapshots-*` folders (12 MB) left in the Developer's `$TMPDIR` by test runs of the round-1 code; the new
  code never creates them. Remove them once.
- ARCH §6 known debt: stale `AgentWorktree` links are never deleted; branches left by clean-ups before this feature are
  not reclaimed.

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 2 of max 3) on `cdf7ea46aff754325eb7a6f9b2bcdd898bf98801`
- Open Important: none (R1-1, R1-2 fixed in round 2; Nits R1-3, R1-4 fixed too)
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed
- Pre-existing recorded: 0
