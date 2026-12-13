# Review Report — Junie session resume (Tier 1)

Rules: `.sdd/REVIEW.md` (last updated 2026-12-10)
Design: `.sdd/2026-12-13-hook-reported-sessions/ARCH.md` (§3.3, §3.7, §5)
Branch: `feat/junie-session-resume` · Base branch: `main` (`origin/main`)

---

## Round 1 — PASS

- Date: 2026-12-13
- Reviewer: review-agent, Gemini 4 Neon (High) (author: Claude Opus 5.5) — fresh context: yes
- Reviewed: `origin/main...HEAD` (`af64a28`, `5f4f320`, `10a9d88`; Reviewed HEAD `10a9d88`) · working tree clean
- Files reviewed: 19 non-ignored (`cmd/cajex/`, `internal/agentprogram/`, `internal/infrastructure/agentprogram/junie/`, `internal/agent/*_test.go`, `test/acceptance/`, `tui/*_test.go`, `docs/`); 5 under `.sdd/` (ignored path, also inspected for question 3)
- Checks run at `10a9d88`:
  - `go build ./...` and `go vet ./...`: PASS
  - `go test ./internal/... ./cmd/... ./tui/...`: PASS (all packages green)
  - `go test -tags acceptance ./test/acceptance/ -run 'TestSessionReport|TestSessionResume' -count=1`: PASS
  - `golangci-lint run`: 0 issues
  - `gosec ./cmd/... ./internal/... ./tui/...`: 0 findings in changed packages (1 pre-existing low-confidence G101 in untouched `internal/infrastructure/process/detached_process_proxy.go:16`; note gosec skipped SSA on packages compiled with Go 1.27 export data v5)
  - `govulncheck`: CI only (no `go.mod` / `go.sum` changes in this diff)
- Ceiling: Junie's live runtime behavior when a Developer supplies a second `--config-location=<file>` in `--program-args junie` (whether multiple `--config-location` files merge or overwrite `hooks.SessionStart`, or whether `config.json` has any permission-bypass keys) was not run against the real Junie binary to avoid writing to `~/.junie`; `junie --help` (Junie 26.12.1 (4289.3)) and `~/.local/bin/junie` were inspected directly, and macOS `/bin/sh -c` `exec` behavior and `proc_pidpath` were checked live.
- Note on Sensitive paths: `internal/agent/delivery_test.go`, `internal/agent/domain_test.go`, and `internal/agent/resume_usecase_test.go` match `internal/agent/**` in `.sdd/REVIEW.md`, though zero production lines under `internal/agent/` changed.

### Answers to specific questions

1. **Can the Junie hook config, argument framing or resume form let a Developer option or a reported id override Cajex's session/level choices or inject an option?**
   - **Reported id (`dto.ProgramSessionID`) — No.** `NewProgramSessionIDVo` (`internal/agent/domain.go:101-114`) enforces 1–128 ASCII chars, `[A-Za-z0-9]` first, then `[A-Za-z0-9._:-]` (rejecting leading `-`, spaces, `=`, `/`, quotes, and control chars). Independently, `junie/agent_program_proxy.go:118` binds it into a single argv element `"--session-id=" + dto.ProgramSessionID` followed by `"--resume"` (passed directly to `execve`, no shell), so a reported id cannot inject another flag or option.
   - **Junie hook config (`junie-config.json`) — No.** Written owner-only (`0600`) inside the owner-only (`0700`) agent files folder via `IPrivateFileProxy.WriteFile` (`agent_program_proxy.go:87-97`), removed with that folder by `AgentLaunchPreparer.Release`. The command is built via `launch.CajexProgram(dto.CajexProgram).SessionHookCommand("junie")` (POSIX single-quoted Daemon binary path + fixed literal `" agent report-session --hook junie"`), encoded with `json.Marshal`, and scoped with `"when": {"scope": "top_level"}` and `"timeout": 30`. Neither Developer options, task text, nor reported ids enter the file.
   - **Developer options (`dto.Options`) — Holds for Junie's session and level flags.** Checked against `junie --help` (Junie 26.12.1): `--brave`, `--resume`, and `--fork-session` are boolean switches with no short flags (`WithoutSwitches`, `agent_program_proxy.go:106`); `--session-id` and `--model` take values with no short flags (`Without`, `agent_program_proxy.go:105,107-109`); `--` and anything after it are stripped by `BeforeEndOfOptions()` (`agent_program_proxy.go:105`) so Developer options cannot turn Cajex's trailing `--brave`, `--model=`, `--session-id=`, `--resume`, or `--prompt=` into positional text. Fresh-launch tasks stay bound inside `"--prompt=" + dto.Task` (`agent_program_proxy.go:122`); resumes omit `--prompt` (`agent_program_proxy.go:117-120`). Residual Developer-only surface (same threat model as the other proxies, noted in Ceiling): `--config-location` is additive per `junie --help` ("can be specified multiple times") and is not stripped (placed before `options...` at line 98); positional `<task>` / `junie://sessions/<id>` or `--prompt`/`--task` in Developer `--program-args` are not stripped (same as the other four proxies; agents cannot set `dto.Options`).

2. **Does the origin rule still hold given Junie's launcher (`~/.local/bin/junie`) is a bash script that stays the parent of the Junie binary and Junie runs hooks via `/bin/sh -c`?**
   - **Yes, today.** Inspected `/Users/james/.local/bin/junie`: it starts with `#!/bin/bash`, re-execs itself once via `exec_with_default_signals bash "$0" "$@"` (preserving PID `P1 = agentProcessID` with executable `/bin/bash` or `bash` on `PATH`), and launches the native Junie binary (`P2`, `.../junie.app/Contents/MacOS/junie` on macOS or `.../junie/bin/junie` on Linux) in a background subshell via `exec_with_default_signals "$binary" "$@"`. When `P2` invokes `/bin/sh -c "'<cajex>' agent report-session --hook junie"`, the single simple command triggers `/bin/sh`'s `exec` optimization (verified live on macOS: the child's parent PID is `P2` directly). Thus `Ancestors` is `[P2 (junie binary), P1 (/bin/bash), ...]`; `VerifyHookOrigin` (`internal/agent/domain.go:323-352`) finds `P1` at index 1, sees no nearer `/bin/bash`, and accepts the report.
   - **Security side:** A different program beneath Junie (e.g., `agy`) fails the protocol check (`domain.go:324-326`). A normal nested `junie` (`~/.local/bin/junie`) spawns a nearer `/bin/bash` and is refused (`domain.go:346-350`).
   - **Fragility / edge case recorded (R1-3):** Verified live via `proc_pidpath` on macOS that a *non-execing* `/bin/sh -c` has executable image `/bin/bash`, matching `P1`. So Junie's acceptance depends on `SessionHookCommand` remaining a single simple command that `/bin/sh -c` `exec`s directly (and on Junie not wrapping the hook command in a compound shell string).

3. **Any SDD doc or test the change leaves wrong?**
   - **Tests:** All unit and acceptance tests are consistent and green. `internal/agent/domain_test.go`, `internal/agent/delivery_test.go`, `internal/agent/resume_usecase_test.go`, `cmd/cajex/agent_test.go`, `cmd/cajex/report_session_test.go`, `internal/agentprogram/domain_test.go`, `internal/infrastructure/agentprogram/junie/agent_program_proxy_test.go`, `test/acceptance/session_report_test.go`, `test/acceptance/session_resume_test.go`, and `tui/*_test.go` were all cleanly updated (retired `/opt/aider` replaces Junie as the unsupported-program example; `session_resume_test.go` tests a Junie agent that never reported a conversation).
   - **Docs:** Two small doc inconsistencies remain (R1-1 and R1-2 below, both `Nit`).

### Security pass — checked and holding

- **Token & origin path**: `cmd/cajex/report_session.go:90-106` sends `HookProtocol: "junie"` with `CAJEX_AGENT_TOKEN`; `AgentUseCase.RecordProgramSession` (`internal/agent/session_report_usecase.go:12-40`) validates `ProgramSessionIDVo`, requires a live running agent, and calls `VerifyHookOrigin` before updating state.
- **Launch file permissions & lifecycle**: `junie-config.json` is written through `IPrivateFileProxy.WriteFile` (`0600` in `0700` agent files dir, atomic temp + rename) and contains no token; `AgentLaunchPreparer.Release` deletes the entire folder on agent exit.
- **Hook stdout / error handling**: `junie` protocol writes nothing to stdout; missing token, bad JSON, unreachable Daemon, and RPC errors log to stderr and exit 0 (`cmd/cajex/report_session.go:62-119`, verified in `cmd/cajex/report_session_test.go:236-266`). Unknown protocol exits 2.
- **Dependency direction & code style**: Only `internal/agentprogram/domain.go`, `internal/infrastructure/agentprogram/junie/`, `cmd/cajex/`, tests, and docs changed; no dependency-direction break, no hand-written fakes, no secrets or company names.

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|---|---|---|---|---|---|
| R1-1 | Nit | docs | `.sdd/2026-12-13-hook-reported-sessions/ARCH.md:28,40,152-156`; `.sdd/2026-12-13-agent-session-resume/PRD.md:21-22`; `.sdd/2026-12-13-agent-session-resume/ARCH.md:46,195` | In `hook-reported-sessions/ARCH.md`, §2 still says `Junie stays false` (line 28) and `Deliberately not touched: ... Junie's proxy` (line 40) without an amendment note, and §6 Security notes (lines 152–156) lists resume forms and hook locations for only the other four programs (omitting Junie's `--session-id=<id> --resume` and per-agent `junie-config.json`). In `agent-session-resume/PRD.md:21-22`, Out of Scope still says `resuming agents of Codex and Junie` without an amendment note (unlike §3 Background lines 39–42); `agent-session-resume/ARCH.md:46,195` still say Junie's proxy is untouched and describe the deleted `DiscoversSession`/`FindSession` seam. Given an engineer reading §2/§6 of `hook-reported-sessions/ARCH.md` (without §5) → they get the outdated claim that Junie is `Resumable: false` and writes no hook config file. | open |
| R1-2 | Nit | docs | `docs/progress.md:187-192` | In `Plan changes`, the `Hook-reported Program Sessions` bullet still names only four programs (`Claude Code and Codex SessionStart, Antigravity SessionStart and turn-start PreInvocation, an OpenCode plugin`) and `Codex is Resumable`, whereas `Decisions taken without the owner` (lines 171–173) and `Open follow-ups` (lines 200–203) were updated for Junie. Given a reader checking `Plan changes` to see which programs use hook-reported sessions → Junie appears omitted. | open |
| R1-3 | Pre-existing | security, reliability | `internal/agent/domain.go:336-351` (`VerifyHookOrigin`) with `~/.local/bin/junie` and `internal/infrastructure/agentprogram/junie/agent_program_proxy.go:87-93` | Because `~/.local/bin/junie` stays a `/bin/bash` parent (`P1`) of the native Junie binary (`P2`) and macOS `/bin/sh` resolves to `/bin/bash` when it does not `exec` (verified via `proc_pidpath`), Junie's origin check relies on `/bin/sh -c` `exec`-ing the single `SessionHookCommand` command. Given a future change to `SessionHookCommand` (or a Junie update) that turns the hook invocation into a compound shell command (e.g., `cmd; ...`) → `/bin/sh` stays alive as `/bin/bash` between `P2` and `cajex` and `VerifyHookOrigin` silently refuses every Junie Session Report (and any future Turn Reminder). Conversely, invoking the inner native Junie binary directly (`~/.local/share/junie/current/.../junie`, bypassing the shim) from a non-bash shell such as `/bin/zsh` would not place `/bin/bash` in nearer ancestors (low impact because Junie's hook is per-agent via `--config-location`, not global). Already noted in `docs/agent-programs.md:49-51`; keep in mind when adding Junie Turn Reminders. | recorded |

### Spec gaps

None.

---

## Summary

- Current verdict: **PASS** (round 1) at `10a9d88`
- Open Important: none
- Open Nit: R1-1, R1-2 (docs)
- Security findings: 0
- Pre-existing recorded: 1 (R1-3)
