# Review Report — Terminal UI (F8)

Rules: .sdd/REVIEW.md (last updated 2026-12-09)
Design: .sdd/2026-12-09-tui/ARCH.md (DESIGN.md for keys/layout)
Base branch: main (`origin/main`)

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes relative to the author (this session wrote no code);
  note it ran `/contract` first in the same session, so it had read PRD.md before this pass
- Reviewed: `9fae2f4..76af083` · working tree clean
- Files reviewed: 23 (ignored: 10 — `go.sum`, `.sdd/**`)
- Scanners: none installed (built-in secret checks on added lines ran: 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner (`gosec`, `govulncheck`) available; 0 outside-diff candidates. Unit tests
  re-run with `-race` (ok) and the TUI acceptance suite re-run (ok) as corroboration
- Actively exploited (KEV), anywhere in the repo: none reported

### Fail-condition check (`.sdd/REVIEW.md`)

| Condition | Result |
|---|---|
| Listener other than owner-only UDS | Not touched — TUI is a client (`uds.NewHTTPClient`), cmd/cajex/tui.go:40 |
| Home/socket permissions | Not touched |
| Agent-facing project from caller | Not applicable (no agent-facing entry point added) |
| Worktree escape | Not applicable |
| Shell/git built by string concatenation | None — `exec.Command(path, "attach", id)` / `"worktree", "merge", id` as argv (tui/cajex_command_proxy.go:23, 29); program split with `strings.Fields`, no shell (tui/delivery.go:385-390) |
| Dependency direction | `tui/` imports only `gen/...`, connect, charm libs, stdlib; `internal/` untouched |
| Static factories / fakes | Mocks embed `mock.Mock` and only call `m.Called` (tui/repository_mock.go, tui/daemon_proxy_test.go:25-86) |
| Hand-written SQL / DDL | None |
| Float money | Not applicable |
| Secrets in logs/errors | None |
| Subprocess / socket left behind | Stream cancelled on quit (tui/delivery.go:490-493); acceptance agents registered with `stopOnCleanup`; teatest program quit in `t.Cleanup` |

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Nit | contract AC-11 | tui/daemon_proxy.go:69-74 (same rule repeated at tui/domain.go:104-109) | Two agents started within the same millisecond ("first" then "second"): the Daemon returns them `created_at ASC`, but the proxy re-sorts by millisecond then by random agent id, so "second" can be listed above "first" — breaks "oldest first". Fix: keep the Daemon's order on equal milliseconds (stable sort on the timestamp only, drop the id tie-break) | open |
| R1-2 | Nit | | tui/delivery.go:160-180 with tui/domain.go:45-46, 177 | A refresh for project alpha is in flight; the Developer presses `j` on the rail to select beta. `MoveProject` clears the worktrees, but the in-flight snapshot (worktrees of alpha's repository) is then applied under beta, so beta's middle column lists alpha's worktrees until the queued refresh returns; `m` in that window would merge alpha's worktree. Window is one local round-trip, so practically hard to hit. Fix: tag the snapshot with the repository path it was asked for and drop worktrees that do not match the selected project | open |
| R1-3 | Nit | | tui/delivery.go:318-321 | DESIGN §3 binds `enter` (attach) and `m` (merge) to the middle column; the handler runs them with the rail focused too. With the rail focused and attach enabled, pressing `enter` on a project attaches to that project's first agent | open |

No Important findings. No security findings.

### Spec gaps

- The PRD does not say how agents started at the same moment are ordered; "oldest first" should be defined as the
  Daemon's creation order (R1-1).

---

## Round 2 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes relative to the author (this session wrote no code;
  it also ran `/contract`, so it had read PRD.md)
- Reviewed: `f3aa797..68e5cb1` · working tree clean (only the untracked round-1 scan output)
- Files reviewed: 7 (ignored: 1 — `.sdd/2026-12-09-tui/AC-REPORT.md`)
- Scanners: none installed (built-in secret checks ran: 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner; 0 outside-diff candidates. `go vet ./tui/` ok, `go test -race ./tui/...
  ./cmd/...` ok, TUI acceptance suite ok
- Actively exploited (KEV), anywhere in the repo: none reported

### Findings

No new findings. The fix touches only `tui/` (no new dependency, no subprocess or shell change, no Fail-condition
hit). Checked: the `RepositoryPath` guard in `Apply` (tui/domain.go:53-56) also holds when the selection falls back
to the first project, and on the first refresh (asked with `""`) worktrees are simply loaded on the next tick, as
before; the palette still reaches attach / merge from any focus, which DESIGN allows.

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R1-1 | open | fixed | Proxy no longer re-sorts (tui/daemon_proxy.go:42-70); `AgentRows` sorts stably on the millisecond only (tui/domain.go:108-109); tests tui/domain_test.go:85-92, tui/daemon_proxy_test.go:174 |
| R1-2 | open | fixed | Snapshot carries `RepositoryPath` (tui/dto.go:40-41, tui/daemon_proxy.go:51); `Apply` drops worktrees not listed for the selected project's root (tui/domain.go:53-56); tests tui/domain_test.go:209-232, tui/delivery_test.go `TestModel_StaleWorktrees` |
| R1-3 | open | fixed | `enter` / `m` ignored unless the middle column has focus (tui/delivery.go:318-325); tests tui/delivery_test.go `TestModel_EnterAndMergeNeedTheMiddleColumn` |

### Spec gaps

- None new. The round-1 gap (define "oldest first" as the Daemon's creation order) still applies to PRD.md.

---

## Round 3 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes relative to the author (this session wrote no code)
- Reviewed: `3de9537..5ef828d` (`cmd/cajex/tui.go`) plus the rebase resolutions against `origin/main` (`e5e338c`) in
  `cmd/cajex/main.go`, `cmd/cajex/main_test.go`, `test/acceptance/skeleton_test.go`, `.sdd/UL-MAP.md` · working tree
  clean (only the scan output)
- Files reviewed: 5 (`.sdd/UL-MAP.md` read for the conflict resolution although `.sdd/**` is an ignore path)
- Scanners: none installed (built-in secret checks ran: 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner. The TUI acceptance tests drive attach / merge through a recording script, not
  the real `cajex` binary, so the CLI match below was checked by reading both sides. `go build ./...`, `go vet ./...`,
  `go test -race ./...` and the full acceptance suite (`go test -tags acceptance ./test/acceptance/...`, incl. the
  merge and attach features from `origin/main`) all pass on `5ef828d`
- Actively exploited (KEV), anywhere in the repo: none reported

### Rebase resolutions

| File | Result |
|---|---|
| cmd/cajex/main.go | Keeps `origin/main`'s `case "attach": runAttach(...)`, adds `case "tui": runTui(...)`, leaves only `mcp` as not implemented. Correct |
| cmd/cajex/main_test.go | Keeps `origin/main`'s attach-usage row; replaces only the old `tui` not-implemented row. Correct |
| test/acceptance/skeleton_test.go | Removes only the `tui` row; the `attach` row was already removed on `origin/main`; `mcp` remains. Correct |
| .sdd/UL-MAP.md | The five TUI terms are appended after `origin/main`'s merge/attach terms; nothing from `origin/main` lost. Correct |

### TUI invocation vs the real CLIs

| TUI side | CLI side | Match |
|---|---|---|
| `exec.Command(exe, "attach", <agent-id>)` + `CAJEX_HOME=<home>` (tui/cajex_command_proxy.go:22-26), run with `tea.ExecProcess` (tui/delivery.go:441), which hands the program's own terminal to the child | `cajex attach <agent-id> [--home]` (cmd/cajex/attach.go:21-36): exactly one positional; home from `$CAJEX_HOME` via the same `daemon.NewHomeDomain`; uses `os.Stdin`/`os.Stdout` (cmd/cajex/main.go `runAttach(args[1:], os.Stdin, os.Stdout, stderr)`). Detach (ctrl+]) or agent exit → exit 0 → TUI refreshes and restarts the preview | ✅ |
| `exec.CommandContext(ctx, exe, "worktree", "merge", <worktree-id>)` + `CAJEX_HOME`, `CombinedOutput`, exit 0 → succeeded, non-zero exit → failed with the output as message (tui/cajex_command_proxy.go:28-40) | `cajex worktree merge <worktree-id> [--message] [--remove]` (cmd/cajex/worktree.go:21-26, 101-103, 159-186): success prints `merged <wt> into <base> as <id>` and exits 0; conflict prints `conflict: nothing was merged` + paths and exits 1; Daemon refusal / unreachable → stderr, exit 1. `--remove` not passed, so the worktree stays listed | ✅ → status `✓ merge <wt> succeeded: merged <wt> into main as <id>` / `✗ merge <wt> failed: conflict: nothing was merged a.txt` |
| `AttachEnabled: true`, `MergeEnabled: true` (cmd/cajex/tui.go:39-40) | Both commands exist on this branch | ✅ |

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R3-1 | Nit | | tui/delivery.go:143-147 with cmd/cajex/attach.go:48-55 | Attach fails (e.g. the Daemon stops, or the agent id vanished): `cajex attach` writes its reason to the terminal's stderr and exits 1, then the TUI redraws over it and the status bar shows only `✗ exit status 1`, so the Developer never sees why. Fix: capture the child's stderr for the status (or show a fixed hint such as "attach ended with an error") | open |

No Important or security findings.

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R1-1..R1-3 | fixed in round 2 | still fixed | The rebase changed no `tui/` file (`git diff 3de9537..HEAD` touches only cmd/cajex/tui.go) |

### Spec gaps

- None new.

---

## Post-rebase check — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes relative to the author
- Reviewed head: `41eb252` (rebased onto `origin/main` `d558039`, orchestrator feature) · working tree clean
- Scope: commits `ddcba5c`, `41eb252`; rebase resolutions `git diff origin/main...HEAD -- cmd/cajex/main.go go.mod
  test/acceptance/skeleton_test.go .sdd/UL-MAP.md`
- Scanners: none installed (built-in secret checks ran: 0 candidates) · KEV data: 2026-12-09
- Corroboration: `go build ./...`, `go vet ./...`, `go test -race ./...` and the full acceptance suite pass on `41eb252`;
  the tree scenario now runs (no longer skipped) and passes

| Item | Result |
|---|---|
| `ddcba5c` tui/daemon_proxy.go:59 | Maps `parent_agent_id` from the Agent proto into `AgentDto.ParentAgentID` — the one-line change ARCH §8 planned; `AgentRows` already builds the tree, and a parent outside the project falls back to a root. Unit test pins the mapping (tui/daemon_proxy_test.go:99, 182). ✅ |
| `41eb252` test/acceptance/tui_test.go:479-506 | Replaces the skip with a real scenario: root agent p1 spawns c1 through the orchestrator rig (fake `claude` on PATH, no real agent); asserts c1 is directly below p1 and indented further. ✅ |
| cmd/cajex/main.go | Keeps `origin/main`'s `inbox` / `orchestrator` / `attach` routes; replaces `origin/main`'s `tui` "not implemented" case with `runTui`. ✅ |
| go.mod | Only the TUI's charm / x/vt / teatest requirements and their indirects are added on top of `origin/main`'s module list; nothing from `origin/main` dropped. ✅ |
| test/acceptance/skeleton_test.go | `origin/main` had only the `tui` row left in the not-implemented table; the resolution removes that table and loop entirely, leaving the usage checks. ✅ |
| .sdd/UL-MAP.md | The five TUI terms appended after `origin/main`'s orchestrator terms; nothing lost. ✅ |

No new findings. R3-1 (Nit) remains open; nothing Important is open.

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 3 of max 3; post-rebase check PASS on `41eb252`)
- Open Important: none (R1-1..R1-3 fixed in round 2; R3-1 is a Nit)
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed
- Pre-existing recorded: 0
- Note: round 2 of the contract matrix still records Jev's low-confidence `violation` on AC-11 (Claude found no
  remaining divergence); it is escalated to James to accept
