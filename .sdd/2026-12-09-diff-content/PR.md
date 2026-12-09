<!-- Title: feat: read a worktree's changes line by line and tick files off as viewed -->

## Risk: High

- Touches a Sensitive path — `cmd/cajex/daemon.go` (one wiring block for the new change service; no permission or
  listener change)
- More than 800 changed lines — 7 061 added / 32 removed outside `gen/`, `go.sum`, `.sdd/` (about half are tests)
- Public interface (proto) — new `proto/cajex/change/v1/change.proto` (`ChangeService`); `worktree/v1` untouched
- Data schema — new `viewed_marks` table via GORM `AutoMigrate` (additive)
- Owners required: none found (no code-owners file)
- Override: `CONTRACT.md` still lists Jev-only script statuses under "Needs James" (e.g. BR-03, AC-16 marked
  violation). The reviewer's own audit contradicts each with a green test that asserts the oracle, and the
  orchestrator authorised merging on a round-4 review PASS; recorded here so a human can confirm them afterwards.
- Review ran 4 rounds; the 4th was explicitly authorised by the orchestrator after round 3 escalated.

## Summary

For any Worktree of a Project, the Daemon now answers its Changes: every changed file with its kind (added, modified,
deleted, renamed, binary with old/new size), counts and flags (whitespace only, large > 5000 lines, viewed, changed
since viewed), in three ranges — All (from the split-off point to the folder, committed and uncommitted together),
Committed, Uncommitted. One file opens into sections with 3 lines of context, old and new line numbers, the exact
changed words inside paired lines, and a note when a line lacks its final line break; unchanged lines are fetched on
demand, whitespace can be ignored. Files can be marked viewed; a mark survives restarts and is withdrawn automatically
when the file's content changes. Requests are scoped to the named Project and never alter the Worktree. The same is
readable with `cajex worktree changes` and `cajex worktree viewed`.

## Changes

| Area | What changed | Lines |
|---|---|---|
| Changes (`internal/change`) | domain (sections, line pairing, changed words, whitespace / large / viewed rules, totals), use case, delivery, viewed-mark entity, interfaces + mocks, tests | +2 959 |
| Git proxy (`internal/infrastructure/git`) | ranges via merge-base + throw-away index, listing in both whitespace modes, patch reader (type changes, blank-line config), total fingerprints through `os.Root`; shared throw-away-index helper (also fixes a racily-clean miss in `DiffStats`) | +1 928 / −32 |
| Record store (`internal/infrastructure/sqlite`) | `ViewedMarkRepository` | +154 |
| Worktree (`internal/worktree`) | `Get` by identifier | +48 |
| Contract (`proto/cajex/change/v1`) | `ChangeService` | +152 |
| CLI / wiring (`cmd/cajex`) | `worktree changes`, `worktree viewed`, daemon registration | +571 |
| Acceptance (`test/acceptance`) | one subtest per PRD scenario on real temp repos | +1 292 |

## Testing

- `go build ./... && go vet ./... && golangci-lint run` on the rebased head: clean, 0 issues
- `go test ./...` on the rebased head: 21 packages ok, 0 failures
- `go test -tags acceptance ./test/acceptance/... -count=1` on the rebased head: ok (whole suite; 448/448 recorded in
  `AC-REPORT.md` on the pre-rebase head, 62 of them for this feature)
- Spec conformance (`CONTRACT.md`, round 4): reviewer PASS, no behaviour violation; script 52/72 with the remainder
  Jev-only statuses listed under "Needs James" (see Risk)
- Independent review: 4 rounds, reviewer Claude Opus 5.5; 1 security + 10 Important/Nit findings across rounds —
  every Important fixed (type change, blank-line config, FIFO / link-following fingerprints, pairing performance,
  looping-link failure), 0 dismissed
- Manual: CLI smoke test on a real repo (ranges, rename sort, binary size, base-branch work hidden, viewed
  invalidation, path escape refused, Worktree status unchanged)

## How to revert

Revert the merge commit. The only schema change is a new, additive `viewed_marks` table; old binaries ignore it and
it can stay. No existing RPC, message or CLI output changed.

## Where to look first

1. `internal/infrastructure/git/worktree_change_proxy.go:428-500` (~70 lines) — fingerprints are total and confined to
   the Worktree: check every `os.Root` outcome maps to the ARCH §3.3 table and nothing can fail the request.
2. `internal/change/domain.go:240-340` (~100 lines) — line pairing with the per-file comparison budget: check the
   budget bounds all work and the fallback still marks words correctly.
3. `internal/change/usecase.go:25-44` (~20 lines) — project scoping: a Worktree of another Project or a vanished
   folder must read as "worktree not found".

## Known issues (not introduced here)

- Open Nit R4-1: a socket fingerprints as `unreadable` where the ARCH table says `special` (both read as changed since
  viewed).
- Viewed-mark rows of removed Worktrees are not deleted (never shown again; deferred clean-up).
- On a machine with global `core.autocrlf=input`, git itself normalises CRLF-only changes away.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
