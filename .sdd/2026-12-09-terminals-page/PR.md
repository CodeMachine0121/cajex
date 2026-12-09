<!-- Title: feat: open the Developer's own shells in tabs on the Terminals page -->

## Risk: High

- Touches a Sensitive path — `cmd/cajex/daemon.go` (composition root: shell feature wired, project-close listener, stop hook)
- More than 800 changed lines — 4 641 added outside `.sdd/` and generated code is ~1 160 of them (`gen/cajex/shell/v1`)
- Changes a public interface — new proto `proto/cajex/shell/v1/shell.proto` (`ShellService`); additive `agent.ProcessSignalHangUp`
- Owners required: none found (no code-owners file)
- Override (main-agent, autonomous run): `CONTRACT.md` still lists 🔴 AC-1, AC-27, BR-2 and ❌ AC-16 flagged by Jev
  alone at low confidence (0.05–0.53); the reviewer's own recheck found the code produces the oracle for each, and every
  matching acceptance test is green. Shipped with these rows unresolved for the owner to confirm.

## Summary

Page 2 of the window is now the Terminals page. The Developer opens shells of the current project with ctrl+t, in the
project folder (`main`) or one of the project's worktrees (named after the worktree owner, `main (2)` for a second one),
switches tabs with ctrl+←/→, closes with ctrl+w, and types into the current shell; ctrl+g / ctrl+] leave typing in every
keyboard encoding. Shells belong to the Daemon: they survive page and project switches and closing the window, end
(with their background jobs) when their tab or project is closed or the Daemon stops, and keep their tab marked
`exited` when they end by themselves. They never appear as agents and never count against the guardrails.

## Changes

| Area | What changed | Lines |
|---|---|---|
| `internal/shell` (new feature) | `ShellUseCase` (open / list / close with hang-up / input / resize / watch, project close, Daemon stop), naming rule, Connect handler | +1 383 |
| `proto` + `gen` | `ShellService` contract and generated code | +87 / +1 164 |
| `internal/project` | `IProjectCloseListener`, `ProjectUseCase.AddCloseListener`; listeners told after an open project closes | +85 / −3 |
| `internal/infrastructure/pty`, `internal/agent` | SIGHUP as `ProcessSignalHangUp`; real-terminal hang-up test | +98 |
| `cmd/cajex/daemon.go` | wiring, `$SHELL` (default `/bin/sh`), stop hook | +15 / −2 |
| `tui` | `TerminalsPage` (tabs, place chooser, typing), `TerminalTabsDomain`, `PlaceChooserDomain`, `ShellProxy`, hints; `pages[1]` replaced | +2 128 / −10 |
| `test/acceptance` | `terminals_test.go` (one subtest per PRD scenario), workspace alt+2 assertion updated | +845 / −3 |

## Testing

Run now on the rebased branch (on top of `21572df`, review-page):

- `go build ./... && go vet ./... && golangci-lint run`: clean, 0 issues
- `go test ./...`: 2 192 subtests passed; across 5 more full runs, one pre-existing timing test failed once (see Known issues)
- `go test -tags acceptance ./test/acceptance/...`: 567 passed, 0 failed (whole suite, Agents, Review and Terminals pages)
- Spec conformance: 29/37 clauses conform; the rest are Jev-only escalations or a partial (EC-2), see Risk override
- Independent review: 3 rounds, reviewer Opus; 2 Important found (shell close did not really hang up the shell, so its background jobs survived; a feature test imported infrastructure), 2 fixed, 0 dismissed; security findings 0
- Manual: ran `cajex tui` against a real Daemon in a terminal pane with zsh, compared with `design/p5-terminals.png`:
  empty state, chooser, `main` / `auth-worker` / `main (2)`, amber underline, TYPING badge, `main · exited`, ctrl+w, and
  tabs still there after closing and reopening the window

## How to revert

No schema or data change (shells are not stored). Reverting the merge commit is safe; any shells running in a Daemon
built from this change end when that Daemon stops.

## Where to look first

1. `internal/shell/usecase.go:188-220` (~33 lines) — closing a shell: SIGHUP first, then the terminal, then a forced kill after 2 s; check nothing waits forever and the pump/terminal are released.
2. `internal/shell/usecase.go:58-128` (~70 lines) — open: project-open check, re-check after registering (race with project close), name reservation outside the process start.
3. `internal/project/usecase.go:112-140` (~30 lines) — close listeners are called after the mutex is released and only when the project was open.

## Known issues (not introduced here)

- `internal/agent` `TestAgentUseCase_QueuedAgentsStartInOrderWhenPlacesFree` can hit its 5 s wait when the whole suite runs in parallel under load (1 of 6 runs); green alone 6/6. This branch only adds a constant to that package.
- Open Nits: R2-2 (`internal/shell/usecase.go:117-120`, a failed project re-read is treated as "closed"); `AgentScreenDomain` name is agent-specific though reused for shells; duplicated output pump in the Agents and Terminals pages.
- ctrl+←/→ need a terminal that sends the xterm or kitty form (macOS Terminal's default alt+b/f is not recognised).
