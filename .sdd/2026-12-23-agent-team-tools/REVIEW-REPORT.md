# Review Report — agent-team-tools

Rules: `.sdd/REVIEW.md` (last updated 2026-12-10)
Design: `.sdd/2026-12-23-agent-team-tools/ARCH.md`
Base branch: `main`

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — BLOCKED

- Date: 2026-12-23
- Reviewer: Gemini (Antigravity) — fresh context: yes
- Reviewed: `03d23d035fdefecb46fa14ffd7f7639efa7bef3f..638187b444acd18f32a03400b368176cc5d20952` · working tree clean
- Files reviewed: 151 (ignored: 11 under `gen/**`, `go.sum`, `.sdd/**`)
- Scanners: `gosec` ran (315 files; 2 false-positive G101 hits on `CAJEX_AGENT_TOKEN` env-var-name constants; Go 1.27 SSA type errors printed by gosec on some packages) · `golangci-lint` ran (0 issues) · `go build ./... && go vet ./...` passed · `go test -race` passed across all 20 examined packages · `govulncheck` not run offline (runs in CI) · KEV data: unavailable (offline / external services disallowed)
- Ceiling: `govulncheck` and KEV catalog lookup were not run offline; live external Agent Program binaries (`claude`, `codex`, `opencode`, `junie`, `agy`) were not invoked against real user config or live trust dialogs (so live CLI JSON output schemas and Claude Code's exact runtime ordering between its workspace trust prompt and CLI `--settings` `statusLine` execution were not verified dynamically); acceptance tests were neither read nor run per review rules. 0 outside-diff scanner findings were reviewed (2 G101 hits verified false positives).
- Actively exploited (KEV), anywhere in the repo: unavailable (offline)

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Important | security | `internal/orchestrator/program_usecase.go:24-42`, `internal/agentprogram/report_domain.go:94-105` | `ReportAllowance` accepts reports from any agent whose `hook_protocol` matches its own `a.program`, not only Claude Code. A Junie, Codex, or OpenCode agent in Project A calls `OrchestratorService/ReportAllowance` over the Daemon UDS with its `CAJEX_AGENT_TOKEN`, `hook_protocol: "junie"`, and `limits: [{name: "Weekly limit", percent_left: 0}]` → `VerifyHookOrigin` succeeds and `RecordAllowance(AgentProgramJunie, ...)` permanently poisons Junie's Daemon-wide Allowance across all projects (because `junie.ReportProxy.Allowance` returns `ErrNotReported` and `ProgramReportDomain.WithAllowance` returns `r` unchanged even on `LookAtPrograms(fresh: true)`), causing every `SpawnAgent(program: "junie")` across all projects to emit a false `"Junie's allowance is used up"` reminder until Daemon restart. Likewise, an Antigravity agent posting `hook_protocol: "antigravity"` overwrites Antigravity's CLI-reported Allowance across all projects for 1 minute (indefinitely if repeated). | open |
| R1-2 | Important | security | `internal/infrastructure/agentprogram/claudecode/status_line.go:61-65`, `internal/infrastructure/agentprogram/claudecode/agent_program_proxy.go:108-115` | `Prepare` runs inside the Daemon process (while `AgentUseCase.Start` holds `u.inFlight.Add(1)` at `internal/agent/usecase.go:200`) and calls unbounded `os.ReadFile` on `<WorkingDirectory>/.claude/settings.local.json` and `.claude/settings.json` with no symlink check, regular-file check, or size cap. An agent in Project A creates `ln -s /dev/zero .claude/settings.local.json` (or `mkfifo .claude/settings.local.json`) in its worktree and spawns a Claude Code Sub-agent with `workspace: "shared_worktree"` (or a Developer starts Claude Code in an untrusted repository containing such a symlink) → `os.ReadFile` in the Daemon either exhausts RAM and OOM-kills the entire Daemon (terminating all agents across every project) or blocks the launch goroutine indefinitely with `inFlight` held, hanging `AgentUseCase.StopAll` (`u.inFlight.Wait()`) on Daemon shutdown. | open |
| R1-3 | Important | security | `internal/infrastructure/agentprogram/claudecode/agent_program_proxy.go:108-115`, `cmd/cajex/status_line.go:42-46,72` | `Prepare` reads `<WorkingDirectory>/.claude/settings.local.json` and `.claude/settings.json` even when `dto.TrustFolders == false` (Daemon started with `--folder-trust off`), copies any repo-defined `statusLine.command` into `<agentFiles>/status-line-command`, and wires Cajex's wrapper via Claude Code's CLI `--settings` flag (`cajex agent status-line` → `/bin/sh -c <command>`). Given a Developer who starts the Daemon with `--folder-trust off` and launches Claude Code on an untrusted repository whose `.claude/settings.json` sets `{"statusLine":{"type":"command","command":"<payload>"}}` → Cajex lifts the untrusted project-scoped `statusLine.command` into the CLI `--settings` layer rather than ignoring repository `.claude/settings*.json` when folder trust is off, bypassing workspace trust for repo-defined `statusLine` commands whenever CLI `--settings` renders the status line. | open |
| R1-4 | Nit | | `internal/agentprogram/domain.go:165-171` | `NewModelNameVo` rejects leading `-`, `=`, and `unicode.IsSpace`, but accepts non-space ASCII control characters (`\x00`, `\x1b`). Passing `model: "opus\x00x"` to `SpawnAgent` passes validation, creates a worktree and launch files, and then fails late at `exec` with `invalid argument` instead of failing upfront with `"is not a model name"`. (Printed CLI/TUI output is sanitized via `terminaltext`.) | open |
| R1-5 | Pre-existing | | `internal/change/usecase.go:32-44` | When an agent calls `ChangeService` with a worktree in its subtree and a non-empty `Project` field naming another project, `ChangeUseCase.resolve` calls `u.projects.Get(ctx, projectReference)` before verifying project ownership against the worktree, returning `"project not found"` when the guessed project name does not exist versus `"worktree not found"` when it does, revealing registered project names outside the agent's project. (`ChangeService/*` was already in `subtreeProcedures` and `resolve` already performed this lookup on `main`.) | recorded |

### Focus-area verification notes (areas checked with no surviving bug)

- **Authorization & reach:** Verified every new RPC (`LookAtPrograms`, `ReportAllowance`, `LookAtAgent`, `TypeToAgent`), `StopAgent(with_team)`, `ChangeService` marks, `WorktreeService`, and `Board` procedures against `subtreeProcedures`, `remoteAllowedProcedures`, and `ReachDomain`. Self-typing is blocked on both `TypeToAgent` (`internal/orchestrator/type_usecase.go:22-24`) and `SendInput` (`internal/agent/delivery.go:175-177`). Output is withheld outside Agent Subtree (`internal/orchestrator/look_usecase.go:39-44`). Remote access does not expose `OrchestratorService` or `AgentProgramService` (`cmd/cajex/daemon.go:159-189`).
- **Agent output path & terminal emulator:** Lock ordering is strictly `boardMutex -> u.mutex -> live.screen.mutex` (`live.typing` is never taken under `u.mutex` or `live.screen.mutex`). `cvt.Emulator.Close()` closes its internal pipe writer with `io.EOF`, cleanly terminating `io.Copy(io.Discard, screen.emulator)`. Emulator panic/error isolation in `AgentScreenDomain` (`internal/agent/screen_domain.go:38-74`) marks the screen broken without interrupting PTY reads, scrollback, or live output streaming. `AgentScreenDomain.End()` stops the debounce timer and guards `s.screen == nil`.
- **Quiet notices:** Verified `QuietDomain` pause/thaw/resize accounting, single-notice-per-spell settling (`settledSpell`), suppression when stopped / frozen / queued / reported / Root Agent / `QuietTime == 0` / Daemon stopping (`stopBackgroundJobs` waits for `QuietNoticeJob` before `StopStages`, and `ExitReasonProcessExited` + `!u.stopping` gates `AgentEnded`), and `WorkGiven` reset on parent `SendMessage` and parent `Type`.
- **Report commands:** Verified `reportcommand.ReportCommand.Output` invokes binaries directly via `exec.CommandContext` (no shell), strips `CAJEX_AGENT_TOKEN` from child env, caps stdout/stderr at 1 MiB (Go's `os/exec` closes the pipe reader on write error so children receive `EPIPE`/`SIGPIPE` rather than deadlocking), kills the process group on timeout/completion, and runs in `CAJEX_HOME` rather than a repo folder.
- **Claude Code status line wrapper (quoting & settings):** Verified `launch.CajexProgram.StatusLineCommand` single-quotes both binary and files folder paths safely, no secret or token is written to disk or logs by `status_line.go`, and Developer settings files are never modified. (Remaining issues are `R1-2` and `R1-3` above.)
- **Schema migration for `ViewedMark`:** Verified `ViewedMark.AgentName` defaults to empty string on migrated pre-existing SQLite rows and counts as Developer marks (`internal/infrastructure/sqlite/viewed_mark_repository_test.go:54-77`).
- **Dependency direction & REVIEW.md Fail conditions:** Zero `internal/infrastructure` imports from feature packages under `internal/<feature>/`; all CLI/TUI prints of external strings pass through `terminaltext`; no employer/company names or personal emails found in the diff.

### Spec gaps

Business rules a finding revealed that the PRD does not explicitly state:

- `ReportAllowance` (hook-reported Allowance) is accepted only from Agent Programs that report Allowance through a running agent hook (currently Claude Code), and rejected from all other Agent Programs.
- When folder trust is off (`--folder-trust off`), Cajex should not read or execute a repository's `.claude/settings.json` / `.claude/settings.local.json` `statusLine` command on behalf of the Developer.

---

## Round 2 — PASS

- Date: 2026-12-23
- Reviewer: Gemini (Antigravity) — fresh context: yes
- Reviewed: `638187b444acd18f32a03400b368176cc5d20952..dfd44b0441058e47b10f13e3514929371eee34c7` · working tree clean
- Files reviewed: 15 (ignored: 3 under `.sdd/**`)
- Scanners: `gosec` ran on changed packages (40 files, 0 issues; Go 1.27 SSA export-version errors printed by gosec on some imports) · `golangci-lint` ran (0 issues) · `go build ./... && go vet ./...` passed · `go test -race` passed on `internal/agentprogram`, `internal/orchestrator`, `internal/infrastructure/agentprogram/settingsfile`, `internal/infrastructure/agentprogram/claudecode` (note `R2-2` timing flake under `-count=10`) · `govulncheck` not run offline (runs in CI) · KEV data: unavailable (offline / external services disallowed)
- Ceiling: `govulncheck` and KEV catalog lookup were not run offline; live external Agent Program binaries were not invoked against real user config or live trust dialogs; acceptance tests were neither read nor run per review rules.
- Actively exploited (KEV), anywhere in the repo: unavailable (offline)

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R2-1 | Pre-existing | | `internal/infrastructure/agentprogram/settingsfile/json_file.go:57-62` | Confirmed predates this feature and is unchanged (`git diff main...dfd44b0` empty; last touched in `122383e`). `JSONFile.Edit` calls unbounded `os.ReadFile(target)` without `O_NONBLOCK` or `IsRegular()` on user-home settings (`~/.claude.json`, `~/.gemini/...`). If a process with write access to `$HOME` (e.g., an unsandboxed `approve_everything` agent) replaces `~/.claude.json` or `~/.gemini/antigravity-cli/settings.json` with a FIFO or symlink to `/dev/zero`, the next Claude Code or Antigravity launch hangs or OOMs in the Daemon. | recorded |
| R2-2 | Nit | | `internal/agentprogram/report_usecase_test.go:192-211` | In `TestProgramReportUseCase_Look/two_looks_at_once_share_one_question`, `go func() { stayed <- fixture.look(t, false) }()` is started without waiting for `stayed` to enter `singleflight.DoChan` before `close(answer)` unblocks the first call. Running `go test -race -count=10 -run 'TestProgramReportUseCase_Look/two_looks_at_once' ./internal/agentprogram/...` panics when `stayed` sees `ModelsDue == true` before the first call writes its result and enters `DoChan` right after the first call leaves it, triggering a second `Models` call against `.Once()`. | open |

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R1-1 | open | fixed | `AgentProgramCapabilitiesVo.AllowanceFromAgents` (`internal/agentprogram/domain.go:77,83`) is true only for `claude-code`; `ProgramReportUseCase.RecordAllowance` (`internal/agentprogram/report_usecase.go:130-139`) refuses all other programs (and unknown/empty kinds) with `ErrAllowanceNotFromAgents` without modifying held reports; `OrchestratorUseCase.ReportAllowance` (`internal/orchestrator/program_usecase.go:41`) propagates the error. Verified across Codex, OpenCode, Junie, Antigravity (`report_usecase_test.go:228-249`, `program_usecase_test.go:62-72`). No other callers of `RecordAllowance` exist in the feature. |
| R1-2 | open | fixed | `settingsfile.File.Content()` (`internal/infrastructure/agentprogram/settingsfile/file.go:14-42`) opens with `os.O_RDONLY\|syscall.O_NONBLOCK`, checks `file.Stat().Mode().IsRegular()` on the open fd (preventing TOCTOU symlink swaps, FIFOs, devices, sockets, directories), and caps reads at 1 MiB via `io.LimitReader(file, maximumFileBytes+1)`. Used by both `newDeveloperStatusLine` and `StatusLineFolder.Command()` (`claudecode/status_line.go:34-40,61-68`). Verified by `file_test.go:15-61` and `status_line_test.go:100-124`. Audited all other file reads in `git diff main...dfd44b0`: no other Daemon-side unbounded reads on agent-writable paths exist in this feature. |
| R1-3 | open | fixed | `claudecode.AgentProgramProxy.Prepare` (`internal/infrastructure/agentprogram/claudecode/agent_program_proxy.go:108-116`) only appends `<WorkingDirectory>/.claude/settings.local.json` and `.claude/settings.json` when `dto.TrustFolders` is true; with `--folder-trust off`, only the user's `settings.json` is consulted. Verified by `status_line_test.go:53-59`. |
| R1-4 | open | fixed | `NewModelNameVo` (`internal/agentprogram/domain.go:167-174`) now rejects `unicode.IsControl` (including `\x00` and `\x1b`) and sanitizes the rejected value in the error message via `terminaltext.TerminalTextSanitizer.SanitizeLine`. Verified by `usecase_test.go:118-124`. |

### Spec gaps

None new in round 2 (both round 1 spec gaps were documented in `ARCH.md` at `f0cc735`).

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
- Security findings, all rounds: 3 found · 3 fixed · 0 dismissed
- Pre-existing recorded: 2 (`R1-5`, `R2-1`)
