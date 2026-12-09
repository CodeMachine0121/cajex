# Review Report — workspace-pages

Rules: .sdd/REVIEW.md (last updated 2026-12-09)
Design: ARCH.md
Base branch: main

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — PASS (review) · feature gate BLOCKED by CONTRACT BR-3

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes for the code (this session wrote no code); the same
  session ran `/contract` first and therefore had read PRD.md / BRIEF.md, as the agent-team flow prescribes
- Reviewed: `018d048..f59cbb9` · working tree clean
- Files reviewed: 63 (ignored: 7 — `gen/**`, `go.sum`, `.sdd/**`)
- Scanners: none configured or installed (no `.sdd/security-scanners.json`); built-in secret checks ran on added lines
  (0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST / dependency scanner (`govulncheck`, `gosec` still recommended); 0 outside-diff candidates.
  Corroboration: `go build`, `go vet ./...` clean; `go test ./...` green; `go test -race` green on `tui`,
  `internal/attach`, `internal/project`, `internal/infrastructure/terminal`; acceptance suite green per AC-REPORT.md
- Actively exploited (KEV), anywhere in the repo: none

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Nit | | internal/attach/domain.go:55-85, 97-112 | `NewControlSequenceVo` takes the first byte that is not a digit, `;` or `:` as the final byte, control bytes included. The Developer presses Esc then `[` (read 1 ends with `ESC [`, held in `pending`), then ctrl+] as the plain byte `0x1d` (read 2): the input is `ESC [ 0x1d`, parsed as a complete CSI with final `0x1d`, not the detach key, and forwarded — the agent receives `0x1d` and attach does not end. Same for a held `ESC [ 9 3 ;` followed by `0x1d`. Fix: end the parameter scan at a C0 control byte and handle that byte on its own (forward the held prefix, then check `0x1d`). | open |
| R1-2 | Nit | | internal/project/usecase.go:63-70, 137-144 | Every `ListProjects` now runs `git symbolic-ref` once per registered project. The window lists projects on every refresh (1 s, `tui/daemon_proxy.go:52`), so 10 registered projects and two open windows mean ~20 `git` processes per second for a value that rarely changes; the git calls also inherit the 2 s refresh deadline, so a slow folder (network mount) makes the whole snapshot time out and the window flips to the daemon-away screen. Consider computing the branch only for open projects or caching it briefly. | open |
| R1-3 | Nit | | tui/screen.go:30-46 | Typed keys and the agent-query answers share a 256-chunk channel whose send is non-blocking (`default:` drops). While the Daemon stalls (`SendInput` waits up to 2 s per chunk, `tui/agents_page.go:355-361`), keys typed beyond 256 chunks are silently lost and the agent sees a garbled line with no feedback to the Developer. | open |
| R1-4 | Pre-existing | security | tui/agents_page_view.go:74, 149; tui/frame_view.go:57, 189, 232 | Agent names (tile titles, strip cards, messages header) and project names are rendered without `TerminalTextSanitizer.SanitizeLine`, unlike message bodies (`tui/dto.go:137-142`). A root agent started with a name containing `\x1b[2J` or an OSC sequence would act on the Developer's terminal. Sub-agent names also become branch names (`cajex/<name>`), which git rejects for control characters, so agents cannot inject this today; root names come from the Developer. The previous window rendered names the same way. | recorded |

Fail conditions checked explicitly: no new listener (still a client over the owner-only UDS); no home/socket permission
change; no agent-facing request added (the TUI uses only user-facing RPCs; `SendInput`/`ResizeAgent` already existed);
`git` invoked with an argument vector (`repository_proxy.go:40`), no shell or SQL string building; `internal/project`
imports no infrastructure (`CurrentBranch` goes through `IRepositoryProxy`); no `FromXxx`/static model factories (the
new `NewControlSequenceVo` is a constructor); `MockDaemonProxy`/`MockRepositoryProxy` additions only call `m.Called`; no
secrets logged; streams, emulators and their goroutines are released on project switch, stream replacement and quit
(`tui/agents_page.go:143-160`, `:207-233`; `tui/frame.go:553-561`), and the attach terminal restore still runs once.

Scope vs ARCH §2: matches (tui rewrite, additive `Project.current_branch`, attach filter, terminal reset, old TUI
acceptance tests replaced). `internal/agent`, `internal/orchestrator`, `internal/worktree` untouched as declared.

### Blocking item from `/contract` (not a review finding)

- **CONTRACT BR-3 — violation, confirmed by Claude and Jev.** `tui/agents_page.go:143-160` clears `closed` (and
  `seenLive`) on every project switch, so a finished tile the Developer closed reappears after switching to another
  project and back. PRD §4 ("An agent whose tile was closed is not shown") and BRIEF Assumption 1 ("remembered by this
  window") say the close lasts for the window's lifetime; ARCH §3.11 and the unit test at
  `tui/agents_page_test.go:942` prescribe clearing. main-agent decides: fix the code (keep `closed` across project
  switches) or amend PRD/BRIEF.

### Spec gaps

- PRD §4 vs ARCH §3.11 on whether closed tiles (and swaps / zoom) survive a project switch — see CONTRACT BR-3.
- PRD §4 "encoded the way the agent's terminal expects": x/vt v0.1.2 encodes legacy keys only; state in the PRD that
  kitty / modifyOtherKeys encodings toward the agent are not provided (CONTRACT BR-2).
- Names shown on Developer-facing surfaces are free text; add a rule that every name is shown inert (R1-4).

---

## Round 2 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes for the code (this session wrote no code)
- Reviewed: `d66eca9..d7d7e5d` (code fixes 1305cd1, 848dee9; tests d628103; docs 6e764b8, d7d7e5d) · working tree clean
  apart from this round's `.sdd/` outputs
- Files reviewed: 11 (ignored: 4 — `.sdd/**`)
- Scanners: none configured or installed; built-in secret checks on added lines (0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST / dependency scanner; 0 outside-diff candidates. Corroboration: `go vet ./...` clean, `go test -race`
  green on `tui` and `internal/attach`; acceptance suite 401 pass / 0 fail at 848dee9 per AC-REPORT.md
- Actively exploited (KEV), anywhere in the repo: none

### Findings

No new finding. The changed code was read hunk by hunk:

- `internal/attach/domain.go:106-110` — a byte below 0x20 now ends the parameter scan and returns only the bytes before
  it with no final byte, so it is never a key; `Filter` forwards that prefix and handles the control byte on its own
  (0x1d detaches, others pass through). `Raw` is at least `ESC [`, so the scan always advances. A lone `ESC [` followed
  by a printable final byte is unchanged.
- `tui/agents_page.go:79, 143-160` — `closed` / `seenLive` live for the window; per-project state (streams, sizes,
  counts, layout, focus, typing) is still reset. The maps only grow by agent ids seen in this window.
- `tui/dto.go:164-188` and every caller — names pass through `TerminalTextSanitizer.SanitizeLine`; the switcher filters
  on the displayed name, so what the Developer types matches what is drawn.

Fail conditions re-checked on the new diff: none hit (no listener, permission, shell/SQL building, dependency-direction,
static-factory, hand-written fake or leaked-process change; the new `DisplayName` methods are instance methods on the
DTOs that own the data).

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R1-1 | open (Nit) | fixed | `internal/attach/domain.go:106-110`; table cases `\x1b[\x1d`, `\x1b[93;\x1dzzz` and split reads `\x1b[` + `\x1d`, `\x1b[93;` + `\x1d` detach and forward only the held prefix (`domain_test.go:33-34, 82-93`) |
| R1-2 | open (Nit) | open (Nit) | unchanged by decision: `git symbolic-ref` per project per `ListProjects` |
| R1-3 | open (Nit) | open (Nit) | unchanged by decision: reply channel still drops when full (`tui/screen.go:36-40`) |
| R1-4 | recorded (Pre-existing) | fixed | every drawn agent / project / sender / recipient name uses `DisplayName` (`tui/dto.go:164-188`); unit test asserts no `ESC[2J` / OSC in `View().Content` (`tui/agents_page_test.go:978-993`); the acceptance case ran because the daemon accepts such a root-agent name, which confirms the finding was reachable by the Developer's own input |
| CONTRACT BR-3 | violation | conforms | closed tiles survive a project switch (`tui/agents_page.go:79, 143-160`); acceptance `workspace_test.go:1242-1278` passes |

### Spec gaps

- Closed by PRD/ARCH amendments in 6e764b8: closed tiles across project switches (BR-3), legacy key encoding toward the
  agent (BR-2), names shown as plain text (BR-13).
- Still open: none.

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 2 of max 3)
- Open Important: none
- Open Nits: R1-2, R1-3 (left open by decision)
- Contract: no confirmed violation (CONTRACT.md round 2: 54/70 conforms; AC-7, AC-48 are low-confidence Jev picks
  awaiting a human dismissal)
