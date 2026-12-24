# Boards — Architecture Design

**Status:** Confirmed (main-agent, autonomous run); amended 2026-12-14 for flat Boards (below)
**Source PRD:** `.sdd/2026-12-14-boards/PRD.md`

> **Amendment 2026-12-14 — flat Boards.** There is no Main Board any more; where this document mentions Main, read the
> following instead. `ListBoards` returns only stored Boards (possibly none). `BoardNameVo` treats "main" as an
> ordinary name; `NewMainBoardDomain`, `IsMain`, `MainBoardName` and `ErrMainBoardNotClosable` are gone and
> `BoardDomain.Close` cannot fail. `openBoards.Plan` refuses a Root Agent that names no Board, and a Sub-agent naming none
> whose parent has `BoardID ""`, with `ErrBoardRequired` (InvalidArgument). An agent record with `BoardID ""` (started
> on the former Main Board) gets an empty `BoardName`, is never Resumable, is skipped by `ResumeProject`, and is stopped
> instead of started when it reaches the head of the Spawn Queue. `cajex agent start` requires `--board`. In the TUI,
> `BoardsOfCurrent` has no default, the Agents Page shows "No boards" when a Project has none and only the shown
> Board's agents otherwise, and `s` / "Close board" are refused without a shown Board.
**Tech context:** Go Package-by-Feature · Connect-RPC over UDS · MCP Bridge · GORM/SQLite Code First · Bubble Tea TUI

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** persist a per-Project `Board` that every agent record points at, decide an agent's Board in
  one place when it starts, expose Boards on the agent service (so every client — window, CLI, remote, later the
  phone — sees the same thing), and let the Agents Page filter its existing Tile Layout to one Board behind a tab row.
- **Guiding principle:** **Boards live inside the agent feature** (`internal/agent`), because every Board rule is an
  agent rule (which Board a new agent joins, which agents closing stops, what a tab summarises). The agent use case is
  the single deep module that answers "which Board?" (`StartAgentDto.Board`) and "close this Board"; the orchestrator,
  the CLI and the TUI only pass a name through. No new feature package, no cross-feature interface, no import cycle.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `proto/cajex/agent/v1/agent.proto` | **Modify** | `Board` message; `ListBoards`, `OpenBoard`, `CloseBoard` RPCs on `AgentService`; `board_id`, `board_name` on `Agent`; `board` on `StartAgentRequest`. Regenerate `gen/` with buf. |
| `proto/cajex/orchestrator/v1/orchestrator.proto` | **Modify** | `board` on `SpawnAgentRequest`; `board` (name) on `TeamAgent`. |
| `internal/agent` | **Modify / Add** | Add the `Board` entity, `BoardNameVo`, `BoardDomain` (`board_domain.go`), `board_usecase.go`, `board_delivery.go` (or methods in `delivery.go`), `BoardID` on `Agent`, `Board`/`BoardName` on DTOs, `IBoardRepository` in `repository.go`. |
| `internal/infrastructure/sqlite` | **Add** | `BoardRepository` (GORM, `AutoMigrate(&agent.Board{})`); `Agent.BoardID` column comes from `AutoMigrate` of the existing agent table. |
| `internal/orchestrator` | **Modify** | `SpawnAgentDto.Board` → `agent.StartAgentDto.Board`; `TeamAgentDto.Board`; MCP schema for `cajex_spawn_agent` (`board`) and `cajex_list_agents` output. |
| `internal/authorization` | **Not touched** (logic) | Close by an agent reuses `AgentReachFromContext` + `ReachDomain.IncludesAgent` and `ErrOutsideReach`. Only `cmd/cajex/daemon.go`'s `subtreeProcedures` gains `ListBoards` and `CloseBoard`. `OpenBoard` stays Developer Only. |
| `cmd/cajex` | **Modify / Add** | `board.go`: `cajex board list|open <name>|close <name>` (`--project`); `cajex agent start --board`; `cajex agent list` shows a BOARD column; `cajex orchestrator spawn --board`; wiring in `daemon.go`. |
| `tui/window`, `tui/client` | **Modify** | `BoardDto`, `AgentDto.BoardID`, `WindowSnapshotDto.Boards`; `IWindowProxy.OpenBoard/CloseBoard`; `StartAgentDto.Board`; `DaemonProxy.Snapshot` also calls `ListBoards` for the Current Project. |
| `tui/agents` | **Modify / Add** | `BoardTabsDomain` (tab row: order, shown Board, right-else-left, summaries, hit test); `AgentsPage` filters agents by the shown Board before `TileLayoutDomain.Arrange`, draws the tab row, handles `[`/`]`/click, and switches Board on a target agent. |
| `tui` (frame) | **Modify** | Palette: dynamic "Go to board: <name>" entries + "Open board" / "Close board" actions; Open-board form (reuses `FormDomain`); a small confirm overlay for Close board. |
| `TileLayoutDomain` | **Not touched** | `Arrange` already takes any subset and treats an agent whose ancestors are not placed as a group root — exactly a Board's view (a lead started from Main heads its Board's group). |
| Spawn Queue / Concurrency Cap / Guardrails | **Not touched** | Stay per Project (PRD out of scope). |
| Agent Workspace / worktrees | **Not touched** | A Board is not tied to a worktree. |
| `.sdd/PLAYBOOK.md`, `.sdd/UL-MAP.md` | **Modify** (main-agent, docs commit) | Run book steps 2 and 8; new terms. |
| `docs/` (`progress.md`, CLI reference if any) | **Modify** (imple-agent) | Mention Boards and the new commands where commands are listed. |

---

## 3. New Classes / Modules

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `agent.Board` (`board_entity.go` or `entity.go`) | Entity | Persisted Board: `ID`, `ProjectID` (index), `Name` (as typed, trimmed), `NameKey` (trimmed + lower-case; lookup key), `CreatedAt` (order), `ClosedAt *time.Time`. Closed rows stay so closed agents still name their Board. `ToDto()`. | — | US-01, US-04 restart, US-06 record |
| `agent.BoardNameVo` (`board_domain.go`) | VO (constructor `NewBoardNameVo(raw)`) | Normalises and validates a name: trims; blank → `ErrBoardNameBlank`; `/`, `\`, `.`, `..` → `ErrBoardNameNotAFolderName`; `Key()` lower-case; `IsMain()` when key is `main`. | — | US-02 invalid names, US-03 blank/taken |
| `agent.BoardDomain` (`board_domain.go`) | Domain Model | One Board's rules: `IsMain()`, `IsClosed()`, `Close(now)`. Main is **not stored**: it is the Board with `ID ""`, name `Main`, always first, never closed. `ToEntity()/ToDto()`. | — | US-01 Main, US-06 Main refusal |
| `agent.BoardUseCase` methods on `AgentUseCase` (`board_usecase.go`) | UseCase | `ListBoards(ctx, ListBoardsDto{ProjectID, IncludeClosed})` (Main first, then open Boards by `CreatedAt`); `OpenBoard(ctx, OpenBoardDto{ProjectID, Name})` (refuses taken / invalid); `CloseBoard(ctx, CloseBoardDto{ProjectID, Name, Reach authorization.ReachDomain, CallerAgentID})` returns `CloseBoardResultDto{StoppedAgentIDs}`; internal `resolveBoard(projectID, name, parentAgentID)` used by `Start`. | `IBoardRepository`, `IAgentRepository`, `Stop`, Spawn Queue | US-02, US-03, US-06, US-07 |
| `agent.IBoardRepository` (`repository.go`) | Repository interface | `Create`, `Update`, `FindOpenByKey(projectID, key)`, `ListByProject(projectID)`, `ListOpenByProject(projectID)`, `ListByIDs(ids)`. Mock in `repository_mock.go`. | — | — |
| `sqlite.BoardRepository` | Repository | GORM implementation; `AutoMigrate(&agent.Board{})` in its constructor like `NewAgentRepository`. | GORM | US-04 restart |
| `agent` errors (`board_domain.go`) | Sentinel errors | `ErrBoardNameBlank` (InvalidArgument, "board name must not be blank"), `ErrBoardNameNotAFolderName` (InvalidArgument, "board name must be usable as a folder name (no /, \\, . or ..)"), `ErrBoardNameTaken` (AlreadyExists, "board name already taken"), `ErrBoardNotFound` (NotFound, "board not found"), `ErrMainBoardNotClosable` (FailedPrecondition, "the Main board cannot be closed"). Built with `domainerror.New`. | — | quoted refusals |
| `tui/agents.BoardTabsDomain` (`board_tabs_domain.go`) | Domain Model (TUI) | The tab row: `Apply(boards)` keeps the shown Board by id, else right neighbour, else left (same rule as `TerminalTabsDomain`); `Next()/Previous()` clamp at the ends; `Show(boardID)`; `Tabs(agents) []BoardTabVo{BoardID, Name, LiveCount, Warning, Done, Shown}`; `Line(width)` renders and scrolls to keep the shown tab visible and records hit ranges; `At(column)` for clicks. | `window.AgentDto` | US-04, US-05 |
| `tui` confirm overlay (`confirm.go`, `ConfirmDomain`) | Domain Model (TUI) | One yes/no question with the action to run on yes (`y`/`enter` yes, `n`/`esc` no). Used for Close board; reusable for later confirmations. | frame | US-06 confirm/decline |

Tab summary rules (in `BoardTabsDomain`, from `window.AgentDto`):
- `LiveCount` = agents with status starting, running or frozen.
- `Warning` = any agent frozen, or exited with reason `process_exited` and exit code ≠ 0, or reason `start_failed`,
  or reason `interrupted_by_restart`. Reason `stopped` is never a warning.
- `Done` = at least one agent and every agent exited. Rendered `name ✓` instead of the count.

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `agent.Agent` (entity) | Agent record | Add `BoardID string` (`gorm:"index"`); `""` = Main. Existing rows read as Main with no data migration. |
| `agent.StartAgentDto` | Start input | Add `Board string` (name; blank = default). |
| `AgentUseCase.Start` (`usecase.go`) | Starts / queues an agent | Before creating the record, `resolveBoard`: a non-blank `Board` → `NewBoardNameVo`; `IsMain()` → `""`; existing open Board by key → its id; else create the Board (same lock as other project writes, so two spawns naming the same new Board make one). Blank → the parent's `BoardID` when `ParentAgentID` is set (parent's Board even if just closed — it is about to be stopped anyway), else `""` (Main). Invalid name refuses before anything is created. |
| `agent.AgentDto` / `toDto` | Agent output | Add `BoardID` and `BoardName` (Main → `Main`). Filled by `openBoards.AttachNames` from one `ListByIDs` per call (`List`, `Get`). |
| `AgentUseCase.CloseBoard` (new, `board_usecase.go`) | — | 1) `NewBoardNameVo`; Main → `ErrMainBoardNotClosable`; find open Board or `ErrBoardNotFound`. 2) every agent record with that `BoardID` (ended ones included) must satisfy `Reach.IncludesAgent`, else `authorization.ErrOutsideReach` and nothing changes. 3) mark the Board closed (persist `ClosedAt`). 4) `Stop` every agent on it not yet exited (queued ones leave the Spawn Queue as stopped, via the existing `Stop`), **except** `CallerAgentID`. 5) if the caller is on the Board, stop it in a goroutine after `callerStopDelay` (1 s, `context.Background()`), so its CLI/MCP call is answered first. |
| `agent` `Handler` (`delivery.go`) | Connect handler | `ListBoards`, `OpenBoard`, `CloseBoard`; `StartAgent` passes `board`; `Agent` proto gets `board_id`/`board_name`. `CloseBoard` gets the reach from `authorization.AgentReachFromContext` and the caller's agent id from `CallerFromContext`. Project is taken from the request (`project_id` or name, like `StartAgent`); when an agent calls `ListBoards` / `CloseBoard` without a project, its own Project is used (from its agent record), so `cajex board close <name>` works inside an agent without `--project`; for an agent caller its Reach already confines it to its own Project (`ReachDomain.IncludesProject`). |
| `cmd/cajex/daemon.go` | Composition root | Build `sqlite.NewBoardRepository(store)`, add to `agent.Deps`; add `ListBoards` and `CloseBoard` procedures to `subtreeProcedures`. |
| `orchestrator.SpawnAgentDto` / `OrchestratorUseCase.Spawn` | Spawn | Add `Board string`; pass to `agent.StartAgentDto.Board`. `TeamAgentDto.Board` from `AgentDto.BoardName`. |
| `orchestrator` MCP delivery | `cajex_spawn_agent` schema | New optional `board`: "board the new agent joins, opened when it does not exist; omitted = your own board". `cajex_list_agents` shows each agent's `board`. |
| `cmd/cajex` | CLI | New `board.go` (`list`, `open`, `close`); `agent start --board`; `agent list` BOARD column; `orchestrator spawn --board`. |
| `tui/window/dto.go` | Snapshot DTOs | `BoardDto{ID, Name}`, `AgentDto.BoardID`, `WindowSnapshotDto.Boards` (open Boards, Main first). `StartAgentDto.Board`. |
| `tui/client/daemon_proxy.go` | Daemon Proxy | `Snapshot` calls `ListBoards` when a project is asked for; `OpenBoard`, `CloseBoard`; `StartAgent` sends `board`. |
| `tui/repository.go` | `IWindowProxy` | Add `OpenBoard(ctx, projectID, name) error`, `CloseBoard(ctx, projectID, name) error`; mock updated. |
| `tui/agents/agents_page*.go` | Agents Page | Height minus one row for the tab row; `p.agents` filtered by `BoardTabsDomain` shown id before `Arrange`; keys `[` `]`; click on row 0 → `At`; `s` start carries the shown Board's name; a `PageSwitchMsg` target agent (and Messages View "go to") selects that agent's Board, then focuses it; key hints add `[ ] board`. |
| `tui/palette.go` | Static catalogue | `PaletteDomain.SetBoards([]BoardDto)` adds "Go to board: <name>" entries (id `page.ActionGoToBoard` + board id) to the filtered list; catalogue adds `ActionOpenBoard` "Open board", `ActionCloseBoard` "Close board" (group BOARD). |
| `tui/frame_actions.go` | Frame actions | Open board → `FormDomain("Open board", name)` → `OpenBoard` → show it. Close board → confirm overlay "Close board <name>? N live agents will be stopped." → `CloseBoard`. Main: action refused locally with the same message as the Daemon. |

---

## 5. Component Relationships

```mermaid
flowchart TD
    MCP[cajex_spawn_agent board] --> Orch[OrchestratorUseCase.Spawn]
    CLI[cajex board / agent start --board] --> AH[agent Handler]
    TUI[Agents Page tabs + palette] --> DP[tui/client DaemonProxy] --> AH
    Orch -->|StartAgentDto.Board| AUC[AgentUseCase]
    AH --> AUC
    AH -->|AgentReachFromContext| Auth[authorization]
    AUC --> BRepo[(IBoardRepository)]
    AUC --> ARepo[(IAgentRepository)]
    AUC -->|Stop / Spawn Queue| AUC
    TUIA[tui/agents BoardTabsDomain] -->|filtered agents| TL[TileLayoutDomain.Arrange]
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** the phone app shows Boards; then "move an agent to another Board", "rename a
  Board", and an "awaiting your answer" tab signal.
- **Where it lands:**
  - Phone: already served — `ListBoards` and `Agent.board_id/board_name` go through the remote handler like every
    `AgentService` call. The phone only needs a client view.
  - Move / rename: the agent references the Board by **id**, never by name, and names are looked up through `NameKey`,
    so rename is one `UpdateName` on `BoardDomain` and move is one `AgentDomain.MoveTo(boardID)` plus an RPC.
  - Awaiting-input signal: add one field to `window.AgentDto` and one rule in `BoardTabsDomain.Tabs`; the tab row and
    summary rendering stay as they are.
- **How to add a tab summary rule:** extend `BoardTabVo` and `BoardTabsDomain.Tabs`; nothing else reads agent status
  for tabs.
- **Patterns applied & why:** one deep use-case method per business action (`Start` decides the Board, `CloseBoard`
  checks, closes and stops) so no caller sequences steps; Main as a virtual Board (id `""`) so old databases need no
  migration and Main can never be lost.
- **Do not hardcode:** the closer's stop delay (`callerStopDelay` constant beside `stopGracePeriod`); the Main name
  only in `BoardDomain`/`BoardNameVo`.
- **Known debt / deferred:** closed Board rows are never deleted (small; they keep old agents' Board names). Board rows
  of an unregistered Project stay like its agent records.

---

## 7. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 A Project always has a Main Board | `AgentUseCase.ListBoards` (virtual Main), `cajex board list` |
| US-01 Agents that existed before Boards are on Main | `Agent.BoardID` default `""`, `AgentDto.BoardName = Main` |
| US-01 Root Agent from CLI without a Board is on Main | `resolveBoard` (blank, no parent) |
| US-01 Boards belong to one Project | `IBoardRepository.ListByProject` |
| US-02 Naming a Board that does not exist opens it | `resolveBoard` creates; `SpawnAgentDto.Board`; MCP `board` |
| US-02 A teammate started without a Board joins the starter's Board | `resolveBoard` (parent's `BoardID`) |
| US-02 Naming an existing Board joins it, whatever the letter case | `BoardNameVo.Key`, `FindOpenByKey` |
| US-02 Naming Main puts the teammate on Main | `BoardNameVo.IsMain` |
| US-02 A queued teammate is already on its Board | `resolveBoard` runs before queueing in `Start` |
| US-02 A Board name that cannot be used is refused | `NewBoardNameVo` → `ErrBoardNameNotAFolderName`, before any record |
| US-02 A blank Board name means the starter's Board | `resolveBoard` (blank) |
| US-02 Every agent can see each agent's Board | `TeamAgentDto.Board`, `cajex_list_agents` |
| US-03 The Developer opens a Board from the command line | `OpenBoard`, `cajex board open` |
| US-03 Opening a Board whose name is taken is refused | `ErrBoardNameTaken` |
| US-03 Opening a Board with a blank name is refused | `ErrBoardNameBlank` |
| US-03 Developer starts an agent on a Board from the CLI | `StartAgentRequest.board`, `cajex agent start --board` |
| US-03 Starting an agent on a Board that does not exist opens it | `resolveBoard` |
| US-03 The Developer opens a Board from the window | palette "Open board" + form, `BoardTabsDomain.Show` |
| US-03 An agent started from the Agents Page goes on the Board shown | `AgentsPage` `s` → `StartAgentDto.Board` |
| US-03 An agent may not open a Board on its own | `OpenBoard` not in `subtreeProcedures` → `ErrDeveloperOnly` |
| US-04 Tabs follow the order the Boards were opened | `ListBoards` order, `BoardTabsDomain` |
| US-04 A tab shows only its Board's agents | `AgentsPage` filter → `TileLayoutDomain.Arrange` |
| US-04 A tab counts its Live Agents | `BoardTabsDomain.Tabs` `LiveCount` |
| US-04 A tab warns when frozen or failed | `BoardTabsDomain.Tabs` `Warning` |
| US-04 A stopped agent is not a failure | `Warning` excludes `stopped` |
| US-04 All ended is marked done and stays | `Done`, Board only removed by `CloseBoard` |
| US-04 A Board with no agents is not marked done | `Done` needs ≥ 1 agent |
| US-04 The window remembers nothing it would lose | Boards persisted; snapshot via `ListBoards` |
| US-04 Boards survive a Daemon restart | `sqlite.BoardRepository`, `Agent.BoardID` |
| US-05 `]` / `[` / ends | `BoardTabsDomain.Next/Previous` |
| US-05 Clicking a tab | `BoardTabsDomain.At` |
| US-05 Command Palette goes to a Board | `PaletteDomain.SetBoards` |
| US-05 Going to an agent switches to its Board | `AgentsPage` target handling |
| US-06 Developer closes from the window after confirming | `ConfirmDomain` + `CloseBoard` |
| US-06 Declining changes nothing | `ConfirmDomain` no |
| US-06 All ended stops nothing | `CloseBoard` stops only not-exited agents |
| US-06 Also cancels its queued agents | `CloseBoard` → `Stop` on queued |
| US-06 Main cannot be closed | `ErrMainBoardNotClosable` |
| US-06 Agents of a closed Board stay in the record | closed row kept; `AgentDto.BoardName`; Agents Page shows open Boards only |
| US-06 Shown Board closed elsewhere → right, else left | `BoardTabsDomain.Apply` |
| US-07 Agent closes a Board holding only agents it started (stopped last) | `CloseBoard` reach check + delayed self stop; `CloseBoard` in `subtreeProcedures` |
| US-07 The starter of the lead may close the lead's Board | `ReachDomain` (lead and teammates in its subtree) |
| US-07 Refused when holding an agent it did not start | `ErrOutsideReach` |
| US-07 An agent may not close Main | `ErrMainBoardNotClosable` |
| US-07 Closing a Board that does not exist | `ErrBoardNotFound` |
| US-08 Sharing a Board gives no power | authorization unchanged |
| US-08 One Board holds agents in different places | Board independent of Agent Workspace |
| US-09 Run book uses Boards | `.sdd/PLAYBOOK.md` steps 2 and 8 |

### Public entry points for acceptance tests

- Connect-RPC `cajex.agent.v1.AgentService`: `ListBoards`, `OpenBoard`, `CloseBoard`, `StartAgent` (`board`),
  `ListAgents` / `GetAgent` (`board_id`, `board_name`).
- Connect-RPC `cajex.orchestrator.v1.OrchestratorService`: `SpawnAgent` (`board`), `ListAgents` (`TeamAgent.board`),
  with an Agent Token.
- MCP tool `cajex_spawn_agent` (`board`), `cajex_list_agents`.
- CLI: `cajex board list|open|close [--project]`, `cajex agent start --board`, `cajex agent list`,
  `cajex orchestrator spawn --board`.
- TUI: the window's public entry point `tui.New(tui.Config{...})` run by a `tea.Program` against the real Daemon, as
  `test/acceptance/workspace_test.go` already does (US-03 window, US-04, US-05, US-06 window).

---

## 8. Agreed wire names (binding for imple-agent and ac-agent)

- `agent.proto`: `message Board { string board_id = 1; string project_id = 2; string name = 3; int64 created_at_unix_milli = 4; }`
  (Main: `board_id` `""`, name `Main`).
  `rpc ListBoards(ListBoardsRequest { string project_id = 1; bool include_closed = 2; }) returns (ListBoardsResponse { repeated Board boards = 1; })`
  — `project_id` takes an id or a name; empty = the calling agent's own Project.
  `rpc OpenBoard(OpenBoardRequest { string project_id = 1; string name = 2; }) returns (OpenBoardResponse { Board board = 1; })`.
  `rpc CloseBoard(CloseBoardRequest { string project_id = 1; string name = 2; string board_id = 3; /* wins over name; the window closes by id */ }) returns (CloseBoardResponse { repeated string stopped_agent_ids = 1; })`.
  `Agent`: `string board_id = 22; string board_name = 23;` (21 is `resumable`, added on main). `StartAgentRequest`: `string board = 9;`.
- `orchestrator.proto`: `SpawnAgentRequest.board = 12`; `TeamAgent.board = 18` (Board name).
- CLI: `cajex board list|open <name>|close <name> [--project <p>]`; `cajex agent start --board <name>`; `cajex agent list`
  has a `BOARD` column; `cajex orchestrator spawn --board <name>`.
- MCP: `cajex_spawn_agent` argument `board`; each `cajex_list_agents` item carries `board`.
- TUI: the tab row is screen line 1 (right under the top bar), tabs separated by two spaces, e.g. `Main 2  search ✓`.
  Command Palette (`ctrl+k`) entries: `Go to board: <name>`, `Open board` (a one-field form, `enter` submits),
  `Close board` (confirm overlay; `y`/`enter` yes, `n`/`esc` no; its text contains `live agent`).
- **Going to an agent from a message** (US-05): the Messages View (`v` on the Agents Page) gains a highlighted row:
  `up`/`down` (or `k`/`j`) move it, `enter` closes the view and goes to the message's **sender** on the Agents Page:
  its Board is shown and the agent is focused. This is the new gesture; a `PageSwitchMsg` whose target names an agent
  does the same from other pages.
