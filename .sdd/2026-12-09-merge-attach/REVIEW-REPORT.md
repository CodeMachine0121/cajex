# Review Report — merge-attach (F7 merge + F9 attach-cli)

Rules: .sdd/REVIEW.md (last updated 2026-12-09)
Design: ARCH.md
Base branch: main (origin/main)

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — BLOCKED

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (Anthropic), review-agent. Fresh context: yes, this session wrote no code in the diff.
  Note: the same session ran `/contract` first, as the SDD flow orders, so it had read PRD.md and AC-REPORT.md before
  this pass.
- Reviewed: `9fae2f4..cb53293` · working tree clean
- Files reviewed: 36 (ignored: 7 — `gen/**` ×2, `.sdd/**` ×5)
- Scanners: none installed (defaults config, built-in secret checks only, 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST / dependency scanner installed (`govulncheck`, `gosec` still missing); 0 outside-diff candidates.
- Actively exploited (KEV), anywhere in the repo: none reported

### Fail-condition sweep (REVIEW.md)

| Condition | Result |
|---|---|
| Daemon listens on non-UDS / socket permissions | Not touched (attach dials the existing UDS via `uds.NewHTTPClient`) |
| Agent request takes project from caller / cross-project | N/A: merge/diff are Developer RPCs on the local socket, like the existing Remove |
| Agent file op escaping its worktree | N/A |
| Shell / git command by string concatenation | Clean: every git call is `exec.CommandContext` argv, never a shell; branch names come from cajex records; message goes via stdin (`commit-tree -F -`) |
| Dependency direction | Clean: `internal/attach` and `internal/worktree` import no infrastructure; `daemonclient` and `terminal` import `attach` (infra → feature) |
| Logic in entity / static factory / hand-written fake | Clean: VOs use `NewXxxVo` constructors; mocks embed `mock.Mock` and only call `m.Called` |
| Hand-written SQL / DDL | None |
| Money as float | N/A |
| Secrets in logs/errors/responses | None |
| Subprocess / worktree / socket left behind | Clean: PTY sessions, daemon and CLI children are killed in `t.Cleanup` (`test/acceptance/harness.go:173,274,367`) |

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Important | concurrency, data-loss | internal/worktree/usecase.go:202-245 (with internal/infrastructure/git/worktree_proxy.go:181-190) | The dry run is computed against the base branch **name** (`MergeTree(repo, base, branch)`), and the base tip is read **afterwards** (`BranchTip`, line 209). That later tip becomes both the parent of the merged change (line 233) and the compare-and-swap old value (line 242). Given `main` at B0 and a Worktree adding `a.txt`: `merge-tree` yields tree T = B0 + a.txt. Before `BranchTip` runs, the Developer commits B1 (adding `c.txt`) on `main` in the repository folder. `BranchTip` returns B1, `CommitTree(T, parent B1)` succeeds, and `UpdateBranch(main, new, old=B1)` or `merge --ff-only` succeeds because B1 is still the tip. Result: `main` moves to a commit whose tree lacks `c.txt`, so B1's work is silently reverted and the folder's `c.txt` is deleted. This breaks the PRD §4 edge case ("Base Branch moved … between dry run and update → refused, nothing changed") and NFR Safety. Fix: read `BranchTip` first and run `merge-tree` against `tip.CommitID()` (not the branch name), so the tree, the parent and the CAS old value all come from the same commit. Add a unit case asserting that `MergeTree` receives the tip commit read before it. | open |
| R1-2 | Nit | | internal/infrastructure/git/worktree_proxy.go:227-248 | `FastForwardCheckout` and `UpdateBranch` classify git failures by matching English stderr (`"would be overwritten"`, `"Not possible to fast-forward"`, `"cannot lock ref"`). Given a Developer whose daemon runs with a translated git (for example `LANG=de_DE.UTF-8`), an untracked-file collision comes back as a raw `git merge: exit status 128: …` internal error, not as the `failed_precondition` refusal. Nothing changes on disk, so this is a message and code problem only. Set `LC_ALL=C` (or `LANGUAGE=C`) in `capture`'s environment. | open |
| R1-3 | Nit | | internal/attach/usecase.go:93-96 | When writing to the Developer's own terminal fails (stdout closed or EIO), attach ends with "connection to the cajex daemon was lost", which blames the daemon for a local failure. Exit code and restore are correct; the message is misleading. | open |

No security findings: the diff adds no new trust boundary. It adds two RPCs on the existing owner-only socket and a client that dials that socket.

### Spec gaps

- None new. R1-1 violates a rule PRD §4 already states. Optionally promote "Base Branch moved between dry run and
  update" from §4 edge cases to a Gherkin scenario so it gets its own test.

---

## Round 2 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (Anthropic), review-agent. Fresh context: yes, this session wrote no code in the diff
  (the fix was made in imple-agent's session).
- Reviewed: `c9804ca..db055f7` · working tree clean. Code change: `d62803f`. `8de82ba` (ARCH sync) and `db055f7`
  (AC-REPORT refresh) touch `.sdd/**` only.
- Files reviewed: 10 (ignored: 2 — `.sdd/**`; ARCH.md was read as the design input)
- Scanners: none installed (built-in secret checks only, 0 candidates in round 1; this diff adds no dependency,
  config or credential) · KEV data: 2026-12-09
- Ceiling: no SAST / dependency scanner installed; review limited to the fix diff, as round 2 requires.
- Corroboration: `go test ./...` is green, and `go test -tags acceptance ./test/acceptance/... -run 'TestMerge|TestAttach'`
  is green at db055f7.

### Findings

No new findings. The fix diff adds nothing that needs a finding:
- The `LC_ALL=C` env is appended after `os.Environ()`, so Go's exec dedup keeps it over any inherited `LC_ALL`. gettext
  ignores `LANGUAGE` under the C locale. `-z` outputs and commit message encoding are not locale-dependent.
- `BranchTip` now also runs on the conflict path, which costs one extra read and does not change behaviour.
- `ErrTerminalWriteFailed` falls through `runAttach`'s default branch: `cajex attach: cannot write to the terminal`,
  exit 1, printed after the deferred restore.

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R1-1 | open (Important) | fixed in round 2 | `internal/worktree/usecase.go:204` reads `BranchTip` once. `:208` runs `MergeTree` against `tip.CommitID()`. The same tip is the parent (`:235`) and the CAS old value (`:244`). A base commit after the tip read makes `update-ref` / `merge --ff-only` refuse with `ErrBaseBranchMoved`, and nothing changes. Unit mocks accept `MergeTree` only with the tip commit (`usecase_test.go:534`). `worktree_proxy_test.go:243` proves a merge against a pinned change id ignores later base commits. |
| R1-2 | open (Nit) | fixed in round 2 | `internal/infrastructure/git/worktree_proxy.go:31-32`: every git call runs with `LC_ALL=C`, so the stderr classification in `FastForwardCheckout` / `UpdateBranch` no longer depends on the Developer's locale |
| R1-3 | open (Nit) | fixed in round 2 | `internal/attach/usecase.go:73-75,97`: a terminal write failure is wrapped as `ErrTerminalWriteFailed` and returned as such, not as `ErrConnectionLost`. Asserted by `usecase_test.go:259-276` (`ErrorIs` the new error, `NotErrorIs` `ErrConnectionLost`) |

### Spec gaps

- None.

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 2 of max 3) at db055f7 (code d62803f)
- Open Important: none (R1-1 fixed in round 2)
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed
- Pre-existing recorded: 0
