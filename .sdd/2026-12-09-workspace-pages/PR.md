<!-- Title (one line, Conventional Commit style, English):
feat: rebuild the TUI as pages with a tiled Agents page you can type into
-->

## Risk: Medium

- More than 300 changed lines — 73 files, +9234 / −4097 (outside `.sdd/`, excluding tests: 38 files, +2863 / −1232).
  Most of it is the `tui/` rewrite. Under 800 changed production lines would be Low/Medium; the whole diff, tests
  included, is above 800, so treat it as the upper end of Medium.
- Public interface (proto) — `proto/cajex/project/v1/project.proto` adds `Project.current_branch = 6` (additive,
  wire compatible) and the regenerated `gen/cajex/project/v1/project.pb.go`.
- Dependency manifest — `go.mod` / `go.sum`: `charmbracelet/colorprofile` becomes a direct dependency;
  the unused `x/exp/teatest/v2` (and its indirect `go-udiff`, `x/exp/golden`) is dropped.
- No Sensitive path touched (`internal/infrastructure/uds/**`, `cmd/cajex/daemon.go`, `internal/utilities/rpcerror/**`
  unchanged).
- Owners required: none found (no code-owners file).
- Contract decision by main-agent: CONTRACT lists AC-7 and AC-48 as Jev `violation` at low confidence (0.43 / 0.12)
  and AC-15 / AC-25 as Jev `mis-asserted` at low confidence. The review model rechecked each against the code as
  producing the expected outcome and the acceptance subtests for all four pass; these are dismissed as false
  positives. No confirmed violation remains (BR-3 was fixed in this branch).

## Summary

`cajex tui` is now a window of three pages (alt+1 Agents, alt+2 Terminals, alt+3 Review) with one top bar
(current project, branch, running count, Daemon state) and one bottom line of key hints for whatever has focus.

On the Agents page the Developer can now:

- See every live agent of the current project as a tile showing its real screen (colour included), grouped by root
  agent, with its status, branch and `+added −removed` counts in the title.
- Move between tiles with the arrows / `hjkl`, zoom one with `z`, swap in agents waiting in the overflow strip
  (`tab`, `enter`), close a finished tile with `x`, stop a running agent with `x`.
- Press `enter` to type straight into an agent; ctrl+g or ctrl+] leaves, recognised in the plain byte form, the kitty
  keyboard protocol form and the xterm modifyOtherKeys form.
- Rely on each agent's terminal being resized to its tile (and to the zoomed size), so its screen draws correctly.
- Switch project with ctrl+p (current branch shown per project), keep the freeze, rate-limit, messages (`v`) and
  Daemon-away views inside the new frame.

Terminals and Review are "not available yet" placeholders behind one page component each, ready for the later features.

`cajex attach` now also leaves on ctrl+] in all three keyboard encodings (even split across reads) and resets the
terminal's keyboard mode on leaving.

## Changes

| Area | Files | What |
|---|---|---|
| Window (TUI) | `tui/` (frame, pages, key scope, tile layout, agent screens, project switcher) | Rewritten as a frame hosting pages; keys routed by focus; tiles of live agents; old single-screen view removed |
| Project | `proto/cajex/project/v1/project.proto`, `internal/project/`, `internal/infrastructure/git/repository_proxy.go` | Each project reports its current branch |
| Attach | `internal/attach/`, `internal/infrastructure/terminal/terminal_proxy.go` | Stateful leave-key filter for all encodings; keyboard-mode reset on restore |
| Wiring | `cmd/cajex/tui.go` | Drops the old attach toggle |
| Tests | `test/acceptance/workspace_test.go`, `attach_test.go`, `guardrails_test.go`; old `tui_test.go` replaced | Window driven through its public entry point with raw-byte input against a real Daemon and shell-script agents |

## Testing (run on dadf9d2)

- `go test -count=1 ./...` — 1370 tests/subtests passed, 0 failed.
- `go test -tags acceptance -count=1 -timeout 40m ./test/acceptance/...` — 401 passed, 0 failed (103 s).
- `go vet ./...` and `golangci-lint run` — 0 issues.
- Contract (`.sdd/2026-12-09-workspace-pages/CONTRACT.md`): 54/70 clauses conform; no confirmed violation; no gap
  (BR-2 closed by stating in the PRD that keys reach the agent in the legacy encoding); remaining rows are
  low-confidence `unclear` / `partial` (BR-9, NFR-3) with passing acceptance coverage.
- Review (`REVIEW-REPORT.md`): PASS in round 2 of 3. Round 1 had no Important finding; the contract violation BR-3
  (closed tiles came back after a project switch) and Nits R1-1 (attach leave key after an unfinished escape) and
  R1-4 (names drawn without removing control characters) were fixed in round 2.
- Manual: ran `cajex tui` in a 140×39 pane with 1 root + 2 child fake agents and compared against the approved
  mock-ups; agent terminal sizes followed the tiles (35×68, 17/16×68, zoomed 35×138), typing and the kitty leave key
  worked.

## How to revert

No database schema or data change (`current_branch` is computed, not stored; the proto field is additive). Revert the
merge commit; older clients ignore the new field.

## Where to look first

1. `tui/key_scope.go:61-104` (~45 lines) — `IsLeaveKey` / `Resolve`: the single table deciding which place handles a
   key; check no key reaches two places and alt+1-3 / leave keys behave as stated.
2. `tui/agents_page.go:144-185` (~40 lines) — `resetForProject` / `visibleAgents`: the BR-3 fix keeps closed tiles
   across project switches while streams, focus, zoom and swaps are reset.
3. `internal/attach/domain.go:55-160` (~105 lines) — `KeystrokeFilterDomain.Filter` and `ControlSequenceVo`: leave-key
   detection across encodings and split reads (R1-1 fix: a control byte ends a held sequence).

## Known issues (not introduced here unless stated)

- Open Nit R1-2: every project list runs `git symbolic-ref` per registered project; the window lists projects every
  second, so many registered projects mean many short `git` runs, and a slow folder can push a refresh past its 2 s
  deadline (`internal/project/usecase.go:63-70`).
- Open Nit R1-3: typed keys share a 256-chunk buffer with non-blocking send; while the Daemon stalls, keys past that
  are dropped silently (`tui/screen.go:30-46`).
- Keys reach agents in the legacy encoding only (the terminal emulator library encodes no kitty / modifyOtherKeys
  forms); stated in the PRD.
- The mock-ups show a 1-column gap between tiles; tiles here touch, because a gap would change the agent terminal
  sizes the PRD fixes. The mock-up's block cursor is not drawn.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
