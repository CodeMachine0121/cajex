# Review Report — terminals-page

Rules: .sdd/REVIEW.md (last updated 2026-12-09)
Design: .sdd/2026-12-09-terminals-page/ARCH.md
Base branch: main

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — BLOCKED

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (Anthropic) as review-agent. Fresh context: yes for the code (this session wrote none
  of it). Same session as `/contract`, so the PRD and CONTRACT.md were read before this pass. The skill normally
  forbids that; the user asked for both stages in one session.
- Reviewed: `8f7463f..a696223` · working tree dirty (only the untracked `CONTRACT.md` and this report).
  `a696223` differs from `d36b70a` only in `AC-REPORT.md`.
- Files reviewed: 40 (ignored: 7 under `gen/**`, `.sdd/**`)
- Scanners: none installed; only the built-in secret checks ran (0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner (`gosec` / `govulncheck` missing); 0 outside-diff candidates.
  `go build`, `go vet` and `go test -race` on `internal/shell`, `internal/project` and `tui` are green.
- Actively exploited (KEV), anywhere in the repo: none reported

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Important | Fail condition: subprocess left behind | internal/shell/usecase.go:178 (also :185, :247-276 via `ProjectClosed` / `StopAll`; root cause internal/infrastructure/pty/process_proxy.go:126 + creack/pty v1.1.24 `ioctl` → `f.Fd()`) | **Setup:** on macOS the PTY master is in blocking mode because creack/pty calls `f.Fd()` on it. When a shell is idle, the pump goroutine (`usecase.go:115`) is blocked in `Read`, so `process.Close()` does not run the real `close(2)`; Go waits for that `Read` to return first. No SIGHUP is sent. **Scenario:** the Developer runs `npm run dev &` (or any `cmd &`) in a terminal, then presses ctrl+w, closes the project, or stops the Daemon. After 2 s, `Signal(Kill)` only reaches the shell's own process group. Job-control shells give background jobs their own group, so the job keeps running forever, still holding its port and files. The Daemon also leaks the pump goroutine and the PTY fd until that job exits. **Repro:** a standalone program outside the repo used the same calls (`StartWithAttrs` with Setsid/Setctty, a reader goroutine idle in `Read`, `Close`, then a 2 s wait and kill of the group). zsh, bash and sh did not end after the hang-up in any of 3 runs each, and `sleep 600 &` survived every time. Each Close also always waits the full 2 s grace period. **Direction:** send the hang-up explicitly: a `ProcessSignalHangUp` (SIGHUP to the shell, which forwards it to its jobs) before or instead of relying on the master close. Another option is to keep the master non-blocking so `Close` interrupts `Read`. | open |
| R1-2 | Nit | | internal/shell/usecase.go:57-62 vs :256-264 | Window A presses enter in the chooser at the same moment `cajex project close alpha` runs elsewhere. `Open` sees the project open (:57) before the listener's `closeAll` snapshot (:258). The snapshot misses the shell, and `Open` then registers it (:102). Result: a running shell in a closed project, shown again when alpha is reopened, which breaks "reopened alpha says No terminals". The window is narrow and needs two clients. To fix, re-check that the project is open after registering, or have `ProjectClosed` mark the project so `Open` refuses. | open |
| R1-3 | Nit | | tui/terminals_page_keys.go:42-45, tui/terminals_page.go:253-256 | ctrl+w sends `CloseShell` and keeps the tab until the reply comes back, which takes ≥ 2 s today because of R1-1. A second ctrl+w sends a second `CloseShell` for the same id. The Daemon has already removed it and answers "shell not found", so the bottom line shows "✗ shell not found" for a close that worked. Remember pending closes, or ignore NotFound on close. | open |
| R1-4 | Nit | | internal/shell/usecase.go:86-104 | `Open` holds the use-case mutex across `processProxy.Start` (fork/exec plus PTY setup). While it starts, every `List`, `SendInput`, `Resize` and `Watch` of every shell waits, and so does the exit record of a shell that just ended. Typing stutters in all open terminals while another one opens. Name and register under the lock, but start outside it (reserve the name first). | open |

Checked and not reported:
- Shells never reach agent code: `internal/shell` has no reference to `AgentUseCase`, the agent repository, the spawn
  queue or freeze. Only the types `ProcessSpecDto`, `IRunningProcess`, `TerminalSizeVo` and `ScrollbackDomain` are
  reused, as ARCH allows. Daemon wiring is at `cmd/cajex/daemon.go:112-121`.
- Repaint safety: shell output reaches the window only through the `x/vt` emulator (`AgentScreenDomain.Lines`). Tab
  names (`ShellDto.DisplayName`), folders (`shortFolder`, `PlaceChooserDomain.Refresh`) and the typing-line name all
  go through `SanitizeLine`. Status texts are fixed strings or Daemon sentinels.
- TUI stream lifetime: every path that drops a screen also cancels its stream (`dropStream`, `forgetShells`,
  `startStream` replacing the previous one). Cancelling ends `StreamShellOutput` (Connect honours ctx), the pump closes
  the channel, and the blocked `waitForShellOutput` returns a stale-generation `shellEndedMsg` that is ignored. No
  goroutine is left waiting. Window quit calls `TerminalsPage.Close` through `Model.quit` (`tui/frame.go:555`).
- `ShellUseCase` data races: domain state is read and written under the mutex (`MarkExited` :135, `IsExited` :169,
  `ToDto` :154), and scrollback has its own lock. `go test -race` is green.
- Project-close listener: it is called after the project mutex is released, only when the project was open, with the
  request ctx.
- Daemon stop: `shellUseCase.StopAll` is registered as a stop hook after `agentUseCase.StopAll` and shares the
  bounded stop ctx (it is affected by R1-1).
- Authentication: `ShellService` sits behind the same owner-only socket and the same interceptor as the project,
  worktree and agent services. No agent token reaches a shell (`CAJEX_AGENT_TOKEN` is set to empty, :91). Shells
  start only in the project root or a worktree that `IWorktreeLister` returns for that root. The command is the
  Daemon's `$SHELL`, with no string concatenation.
- Dependency direction: `internal/shell` imports `internal/agent` and `internal/domainerror` and no infrastructure
  package. `internal/project` does not import `shell`.

### Spec gaps

- PRD §4 "Lifetime" says closing hangs up "its programs", but no scenario checks a background job. Add a scenario:
  *Given the Developer started `sleep 600 &` in tab "main", when they press ctrl+w, then that background program has
  ended too.* Add the same for project close and Daemon stop. The current AC only checks the shell's own pid, which
  the forced kill ends, so the suite stays green while R1-1 is present.

---

## Round 2 — BLOCKED

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (Anthropic) as review-agent. Same session as round 1 and `/contract` (the user asked for
  both stages here); this session wrote none of the code.
- Reviewed: `2f9aa86..1e78204` (a3cae14, 28173b9, 1e78204) · working tree dirty (only the untracked
  `SECURITY-SCAN.json`). 1e78204 adds acceptance assertions and AC-REPORT only; code identical to 28173b9.
- Files reviewed: 11 (ignored: `.sdd/**`)
- Scanners: none installed; built-in secret checks ran (0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner (`gosec` / `govulncheck` missing); 0 outside-diff candidates.
  `go build`, `go vet` and `go test -race` on `internal/shell`, `internal/infrastructure/pty`, `internal/project` and
  `tui` are green; `go test -tags acceptance -run TestTerminals` is green.
- Actively exploited (KEV), anywhere in the repo: none reported

### Round 1 findings

| ID | Status | Evidence |
|----|--------|----------|
| R1-1 | fixed (a3cae14) | `Close` now sends `ProcessSignalHangUp` (SIGHUP to the shell's group, `usecase.go:201`, `process_proxy.go:108`); the shell passes it to its jobs, and the terminal is released by the shell's waiter (`usecase.go:146-156`), so a blocked reader no longer matters. Project close and Daemon stop share it via `closeAll` (:279). Verified: `hangup_test.go` 3× green with sh/bash/zsh (≈0.5 s per close instead of the 2 s grace period); an extra probe through a `go test -overlay` file kept outside the repo (foreground `sleep 602` running, `sleep 601 &` in the background) ended both in all three shells, 2/2 runs, no leftover process; AC-10/AC-23 now assert the background job is gone. |
| R1-2 | fixed (a3cae14) | After registering, `Open` reads the project again (`usecase.go:117`) and closes the new shell when it is no longer open. `ProjectUseCase.closeContext` marks the project closed before the listeners run, so a shell registered after the `closeAll` snapshot is caught by the re-read, and one registered before it is in the snapshot. Unit test `TestShellUseCase_OpenRacingAProjectClose`. |
| R1-3 | fixed (28173b9) | ctrl+w removes the tab and its stream at once and remembers the id in `closing` (`terminals_page_keys.go:91`); stale lists cannot bring it back until the Daemon answers (`terminals_page.go:208`, :259). A second ctrl+w reaches the next tab. A refused close shows the error and the tab returns with the next list. |
| R1-4 | fixed (a3cae14) | The name is reserved under the lock (`pending`, `usecase.go:89-91`) and the program starts outside it; reservations are dropped on success and on failure (:104). Unit test `TestShellUseCase_OpenDoesNotStallOtherShellsWhileTheProgramStarts`. |

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R2-1 | Important | Fail condition: dependency direction | internal/shell/hangup_test.go:16 | The new test file is `package shell` and imports `internal/infrastructure/pty`. `go list -test -deps ./internal/shell` now lists `internal/infrastructure/pty`; on origin/main no feature package (code or test) imports infrastructure. REVIEW.md lists "a feature package under `internal/<feature>/` imports `internal/infrastructure/...`" as a fail condition, and the testing rules keep feature unit tests on mocks of the Proxy (`.claude/rules/testing.md`, "mock 只設在最外層的邊界"). Production code is not affected (`go list -deps` is clean), so this is a test-placement fix, not a behaviour bug. **Direction:** move the real-shell test where the direction is allowed, e.g. `internal/infrastructure/pty/` (infrastructure → feature is the permitted direction) or `test/acceptance/` (ac-agent owns it); replace `atoiOrZero` with `strconv.Atoi` while moving it. A human may instead dismiss this if the team reads the rule as production-only. | open |
| R2-2 | Nit | | internal/shell/usecase.go:117-120 | The re-read after registering treats any error as "project closed": when the caller's request is cancelled right after the program started, or the project read fails for another reason, the new shell is closed and the caller gets `ErrProjectNotOpen` ("open the project first") for a project that is open. Closing is the safe choice (the caller may never learn the shell id), but the error is misleading; return the read error itself and keep `ErrProjectNotOpen` for `!IsOpen`. | open |

Checked and not reported:
- A job that ignores the hang-up (`nohup`, `trap '' HUP`) and keeps the terminal open keeps the release goroutine
  (`usecase.go:148-152`) and the PTY fd until that job ends. That is the Developer's explicit choice and is bounded by
  the job's life; `MarkExited` and `Close` are no longer held up by it.
- A shell that ignores SIGHUP is still forced to end after the grace period (`usecase.go:208`); the kernel then hangs
  up its foreground group because the session leader exited.
- `pending` reservations compare whole `ShellDto` values; two live reservations can never be equal because `Choose`
  sees both lists. `ShellDto` is comparable (it compiles), so no panic.
- Data races: `pending`, `shells` and `order` are touched only under the mutex; `go test -race` is green.
- TUI: `closing` is cleared by every `shellClosedMsg` (the close command always answers, with a timeout) and by
  `forgetShells`; a refused close restarts the stream through `syncStreams` on the next list.
- Shell → agent isolation and repaint safety: unchanged by this diff. `ProcessSignalHangUp` is a new value of the
  shared `agent.ProcessSignal`; agent code never sends it.

### Spec gaps

- Round 1's gap is closed for ctrl+w and project close (AC-10, AC-23 now assert background jobs). Daemon stop with a
  background job still has no scenario of its own; it shares `closeAll` → `Close` with project close.

---

## Round 3 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (Anthropic) as review-agent. Same session as rounds 1–2 and `/contract`; this session
  wrote none of the code.
- Reviewed: `6c1b236..f040abd` (f040abd only) · working tree dirty (only the untracked `SECURITY-SCAN.json`, committed
  with this report).
- Files reviewed: 4 (ignored: `.sdd/**`)
- Scanners: none installed; built-in secret checks ran (0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner (`gosec` / `govulncheck` missing); 0 outside-diff candidates.
  `go build`, `go vet`, `go test -race` on `internal/shell`, `internal/infrastructure/pty`, `internal/project`, `tui`
  and `go test -tags acceptance -run TestTerminals` are green.
- Actively exploited (KEV), anywhere in the repo: none reported

### Round 2 findings

| ID | Status | Evidence |
|----|--------|----------|
| R2-1 | fixed (f040abd) | `internal/shell/hangup_test.go` is deleted; the real-shell check now lives in `internal/infrastructure/pty/hangup_test.go` (`package pty`, imports only `internal/agent`). `go list -test -deps ./internal/shell` and `go list -deps ./internal/shell` list no `internal/infrastructure` package. `atoiOrZero` is replaced by `strconv.Atoi`. The new test passes 9/9 (sh, bash, zsh × 3 runs) with no leftover `sleep 600`. End-to-end coverage of `ShellUseCase.Close` with a real background job remains in AC-10 / AC-23 (green). |
| R2-2 | fixed (f040abd) | `Open` (`usecase.go:117-124`) still closes the new shell when the re-read fails, but returns the read error itself; `ErrProjectNotOpen` is kept for a project that is really closed. Unit test `TestShellUseCase_OpenWhoseProjectReadFailsAfterStarting`. |

### Findings

None. The moved test kills the job in `t.Cleanup`, waits for the shell with a bounded timeout, and guards its output
buffer with a mutex (`-race` green).

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 3 of max 3), reviewed head f040abd
- Open Important: none (R1-1 fixed in a3cae14, R2-1 fixed in f040abd)
- Nits: R1-2, R1-3, R1-4, R2-2 all fixed
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed
- Pre-existing recorded: 0
