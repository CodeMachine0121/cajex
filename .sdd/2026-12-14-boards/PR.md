<!-- Title:
feat: group agents into Boards with one Agents Page tab per Board
-->

## Risk: High

- Touches Sensitive paths — `internal/agent/**` (new Board use case, start/stop/queue/resume paths), `internal/orchestrator/**` (`board` on spawn, MCP schema), and the caller gate in `cmd/cajex/daemon.go` (`ListBoards` / `CloseBoard` added to the Subtree Actions; `ListBoards` / `OpenBoard` / `CloseBoard` added to the remote allow-list, so a paired phone acts as the Developer).
- More than 800 changed lines — 71 files, +5127 / −207 outside `gen/`, `go.sum`, `.sdd/`.
- Public interface and schema — `agent.proto` (Board RPCs, `Agent.board_id = 22`, `board_name = 23`, `StartAgentRequest.board = 9`), `orchestrator.proto` (`SpawnAgentRequest.board`, `TeamAgent.board`), new `boards` table and `agents.board_id` column via GORM `AutoMigrate`.
- Owners required: none found (no code-owners file).

## Summary

A **Board** is a named group of agents inside a Project, one per feature or piece of work. Every agent is on exactly
one Board; every Project always has **Main**. An agent starting a teammate can name a Board (opened when new) or the
teammate joins the starter's Board, so a feature's whole team lands together. The Agents Page shows one tab per Board
under the top bar (live count, warning colour, ✓ when all ended); a tab shows only its Board's agents in the usual
Tile Layout. `[` / `]`, clicks, the Command Palette and "go to agent" move between Boards. Closing a Board (window with
confirmation, CLI, or a lead agent on its own team) stops what is still alive on it; Main cannot be closed, an agent
may only close a Board whose agents are all in its Agent Subtree, and a Board grants no power. Boards persist across
window and Daemon restarts and are served to every client. The team run book now starts each team on its own Board
and closes it at wind-down.

## Changes

| Area | What changed | Lines |
|---|---|---|
| Agent (`internal/agent`) | Board entity / name VO / domain, `ListBoards` / `OpenBoard` / `CloseBoard`, Board decided once in `Start` (named, inherited, or Main) under one lock with rollback on a failed start; closed Boards refuse new agents and are never resumed | +1938 / −56 |
| Persistence (`internal/infrastructure/sqlite`) | `BoardRepository` (Code First) | +164 / −0 |
| Orchestrator / MCP | `board` on `cajex_spawn_agent`, `board` on each `cajex_list_agents` item | +67 / −10 |
| Protocol (`proto/`, `gen/`) | Board RPCs and fields | +59 / −0 (+ generated) |
| Command line (`cmd/cajex`) | `cajex board list|open|close`, `agent start --board`, BOARD column, `orchestrator spawn --board`, wiring | +237 / −29 |
| Terminal UI (`tui/`) | Board tab row, palette entries, Open-board form, confirm overlay, Messages View go-to-sender, filtering before the Tile Layout | +1300 / −90 |
| Acceptance tests | 57 Board subtests; workspace tests adjusted for the tab row | +1338 / −13 |
| Docs | `docs/cli.md`, `docs/tui.md`, `docs/progress.md`; run book, UL-MAP | +24 / −9 |

## Testing

- `go build ./... && go vet ./... && golangci-lint run` on `54612c2`: clean, 0 lint issues
- `go test ./...` on `54612c2`: 42/42 packages pass
- `go test -tags acceptance ./test/acceptance/...` on `54612c2`: 1005/1005 tests and subtests pass, 0 fail (Boards: 55/55 scenarios incl. outline rows, close/start race run 5×)
- Spec conformance: every PRD clause conforms (49 scenarios + business rules + NFRs; final round after the session-resume rebase: AC-53, BR-6 conform)
- Independent review: 5 rounds by Claude Code against an Antigravity author; 3 Important found (a start racing a close left an agent alive on a closed Board; a close's stops were cut short by the caller's timeout; a clean Daemon stop showed as a tab warning), all fixed; 9 Nits found (2 of them where Boards meet agent session resume after the rebase), all fixed; 0 security findings; 0 dismissed

## How to revert

Revert the branch's commits (fast-forwarded, so `git revert <first>^..<last>`). The schema change is additive
(`boards` table, `agents.board_id` column): older code ignores both, so reverting the code needs no data step, and
agents keep running; their Board grouping is simply no longer shown. Nothing is lost by the revert.

## Where to look first

1. `internal/agent/board_usecase.go:72-190` (~120 lines) — `CloseBoard`: reach check over every agent ever on the Board, empty-Board rule, closed-before-stop ordering, detached parallel stops, delayed self-stop of a closer on its own Board.
2. `internal/agent/usecase.go:159-335` with `board_usecase.go:192-275` (~260 lines) — the Board decision inside `Start`: commit under `boardMutex` before `u.mutex`, rollback of a Board created by a start that then fails, the stopping re-check before enqueue.
3. `cmd/cajex/daemon.go:150-196` (~45 lines) — the procedure lists: `CloseBoard` / `ListBoards` as Subtree Actions, `OpenBoard` Developer-only, and the three Board RPCs on the remote allow-list.

## Known issues (not introduced here)

- None open. Every Important and Nit from the five review rounds (initial, two fix rounds, rebase, rebase follow-up) is fixed.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
