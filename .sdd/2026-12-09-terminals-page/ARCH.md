# Terminals Page — Architecture Design

**Status:** Confirmed (autonomous run)

> **Superseded in part (2026-12-10):** later changes: mouse wheel scrolls a shell through its scrollback (PR #16), text selection (PR #19). The terminal emulator module is renamed from `charmbracelet/x/vt` to `charm.land/cvt` (PR #22, same API). Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Source PRD:** `.sdd/2026-12-09-terminals-page/PRD.md` · **Look:** `design/p5-terminals.png` (binding) · **Assumptions:** `BRIEF.md`
**Tech context:** Go 1.27 · package-by-feature · Connect-RPC over UDS · `creack/pty` · Bubble Tea v2 · `charmbracelet/x/vt`
**Builds on:** `.sdd/2026-12-09-agent-runtime/ARCH.md` (PTY proxy, `ScrollbackDomain`, stream pattern) and
`.sdd/2026-12-09-workspace-pages/ARCH.md` (frame, `IPage`, `KeyScopeDomain`, `AgentScreenDomain`, typing / leave keys).


> **Layout update (2026-12-10):** `tui/` was split into subpackages and merge now uses the `MergeWorktree` RPC. File
> names below refer to the old flat package; see `.sdd/2026-12-09-tui/ARCH.md` §11 for where each part lives now.

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** a new Daemon feature `shell` owns the Developer's shells per project (open / list / close / input /
  resize / stream), reusing the agent runtime's PTY proxy and scrollback but living entirely outside `AgentUseCase`, and a
  new `TerminalsPage` replaces the "Terminals" placeholder: a tab row driven by a pure `TerminalTabsDomain`, a place
  chooser, and the current shell drawn through the existing `AgentScreenDomain` emulator.
- **Guiding principle:** **a shell is not an agent, so it never enters the agent code path.** Shells get their own use
  case, proto service and client proxy; they share only the *mechanisms* (process proxy, scrollback, emulator), never the
  *records* (agent table, agent list, spawn queue, freeze). That is what makes "not counted, not guarded, not on the Agents
  page" true by construction instead of by filters. On the window side, the frame and the Agents page are untouched: the
  page plugs into the `IPage` seam, and every key rule (alt+1-3, leave keys in every encoding) comes from the frame.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `proto/cajex/shell/v1/shell.proto` + `gen/cajex/shell/v1/...` | **Add** | `ShellService` (§3.1). One proto package per feature. Generate with `go generate ./...` |
| `internal/shell/` | **Add** | domain, dto, repository (consumer interfaces), mocks, usecase, delivery (§3.2–3.5) |
| `internal/project/usecase.go`, `repository.go` (+ mock, tests) | **Modify (additive)** | `IProjectCloseListener` + `ProjectUseCase.AddCloseListener`; `Close` notifies listeners after the project was open (§4.1) |
| `cmd/cajex/daemon.go` | **Modify** | wire `shell.Register` after project / worktree; `projectUseCase.AddCloseListener(shellUseCase)`; stop hook `shellUseCase.StopAll` (§4.2) |
| `tui/repository.go` | **Modify (additive)** | `IShellProxy` (§3.7) — separate from `IDaemonProxy` so the parallel review-page feature and this one do not edit the same interface |
| `tui/shell_proxy.go` (+ test) | **Add** | Connect implementation of `IShellProxy` |
| `tui/repository_mock.go` | **Modify (additive)** | `MockShellProxy` (`m.Called` only) |
| `tui/dto.go` | **Modify (additive)** | `ShellDto`, `OpenShellDto`; `WorktreeDto.OwnerName` |
| `tui/daemon_proxy.go` | **Modify (one line)** | map worktree `owner_name` → `WorktreeDto.OwnerName` |
| `tui/domain.go` | **Modify (additive)** | `WindowDomain.WorktreesOfCurrent() []WorktreeDto` |
| `tui/config.go` | **Modify** | `Config.ShellProxy` (optional override), `Config.UserHome` (default `os.UserHomeDir()`); `pages[1] = NewTerminalsPage(cfg, workspace)` |
| `tui/key_hints.go` | **Modify (additive)** | Terminals page hint catalogue (§3.10) |
| `tui/terminal_tabs.go`, `place_chooser.go`, `terminals_page.go`, `terminals_page_view.go` (+ tests) | **Add** | §3.8–3.11 |
| `.sdd/UL-MAP.md` | **Modified in the PRD commit** | Terminals Page, Terminal, Shell, Terminal Place, Terminal Name, Exited Terminal + 3 actions |
| `test/acceptance/terminals_test.go` | **Add (ac-agent)** | one subtest per PRD scenario (§7) |
| `test/acceptance/workspace_test.go` | **Modify (ac-agent)** | the workspace-pages scenario "alt+2 and alt+3 show pages that are not available yet" now expects the Terminals page's empty state for alt+2; the Review half is unchanged |
| `internal/agent` (use case, records, spawn queue, freeze), orchestrator, agent proto | **Not touched** | shells never go through them (guiding principle). Only *types* are reused: `agent.ProcessSpecDto`, `agent.IRunningProcess`, `agent.TerminalSizeVo`, `agent.ScrollbackDomain` (precedent: orchestrator already imports `agent`) |
| `internal/infrastructure/pty` | **Not touched** | `ProcessProxy` already satisfies the shell feature's consumer interface |
| `tui/frame*.go`, `key_scope.go`, `agents_page*.go`, `screen.go`, `layout.go`, placeholder for Review | **Not touched** | the page fits the `IPage` seam; leave keys / alt+1-3 / typing line are the frame's. `AgentScreenDomain` is reused as-is (it is a generic emulator wrapper despite its name) |

---

## 3. New Classes / Modules

### 3.1 Proto (`package cajex.shell.v1`)

```proto
service ShellService {
  rpc OpenShell(OpenShellRequest) returns (OpenShellResponse);
  rpc ListShells(ListShellsRequest) returns (ListShellsResponse);
  rpc CloseShell(CloseShellRequest) returns (CloseShellResponse);
  rpc SendShellInput(SendShellInputRequest) returns (SendShellInputResponse);
  rpc ResizeShell(ResizeShellRequest) returns (ResizeShellResponse);
  rpc StreamShellOutput(StreamShellOutputRequest) returns (stream StreamShellOutputResponse);
}
message ShellSize { uint32 columns = 1; uint32 rows = 2; }
enum ShellStatus { SHELL_STATUS_UNSPECIFIED = 0; SHELL_STATUS_RUNNING = 1; SHELL_STATUS_EXITED = 2; }
message Shell {
  string shell_id = 1; string project_id = 2;
  string name = 3;                 // Terminal Name: "main", "auth-worker", "main (2)"
  string worktree_id = 4;          // empty = project folder
  string working_directory = 5;
  ShellStatus status = 6;
  optional int32 exit_code = 7;    // set once exited
  int64 created_at_unix_milli = 8;
}
message OpenShellRequest { string project_id = 1; string worktree_id = 2; ShellSize size = 3; } // size absent → 80×24
message OpenShellResponse { Shell shell = 1; }
message ListShellsRequest { string project_id = 1; }       // required; closed / unknown project → empty list
message ListShellsResponse { repeated Shell shells = 1; }  // oldest first
message CloseShellRequest { string shell_id = 1; }         message CloseShellResponse {}
message SendShellInputRequest { string shell_id = 1; bytes data = 2; }  message SendShellInputResponse {}
message ResizeShellRequest { string shell_id = 1; ShellSize size = 2; } message ResizeShellResponse {}
message StreamShellOutputRequest { string shell_id = 1; }
message StreamShellOutputResponse { bytes data = 1; }
```

### 3.2 Files (`internal/shell/`)

```text
domain.go           sentinels, ShellStatus, ShellDomain, ShellPlaceVo, ShellNamingDomain
dto.go              OpenShellDto, ShellDto
repository.go       IShellProcessProxy, IProjectReader, IWorktreeLister
repository_mock.go  MockShellProcessProxy, MockProjectReader, MockWorktreeLister (+ reuse agent.MockRunningProcess? no — own MockRunningProcess, m.Called only)
usecase.go          ShellUseCase (+ unexported liveShell bookkeeping)
delivery.go         Handler, Deps, Register
*_test.go
```

No entity, no repository for records: shells live as long as the Daemon (BRIEF Assumption 5), so nothing is persisted
and nothing needs `AutoMigrate`. If shells must survive a Daemon restart later, an entity is added then (§6).

### 3.3 Units

| Name | Kind | Responsibility | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `ShellPlaceVo` | VO | `{WorktreeID, Directory, PlaceName string}`: project folder → `{"", root, "main"}`; worktree → `{id, checkout path, owner name}` | — | US-01 |
| `ShellNamingDomain` | Domain (pure) | `NameFor(place string, existing []ShellDto) string`: lowest free `n ≥ 1` among `existing` whose place name is `place`; `n == 1` → `place`, else `place (n)`. (`ShellDto.PlaceName` carries the place for this check) | — | US-01 "gets a number" |
| `ShellDomain` | Domain | `NewShellDomain(id, projectID string, place ShellPlaceVo, name string, now time.Time)`; status `running`; `MarkExited(code int)`; `IsExited()`; `ToDto()` | — | all |
| `IShellProcessProxy` | Interface | `Start(spec agent.ProcessSpecDto) (agent.IRunningProcess, error)` — satisfied by `pty.ProcessProxy` | — | US-01 |
| `IProjectReader` | Interface | `Get(ctx, reference string) (project.ProjectDto, error)` — `ProjectUseCase` | — | US-01 closed project, place |
| `IWorktreeLister` | Interface | `List(ctx, repositoryPath string) ([]worktree.WorktreeDto, error)` — `WorktreeUseCase` | — | US-01 worktree place |
| `ShellUseCase` | UseCase (owns live state) | Fields: proxies, `program string`, `scrollbackCapacity` (2 MiB), `closeGracePeriod` (2 s), `clock`, mutex, `shells map[id]*liveShell`, `order []id`. Methods §3.4. Implements `project.IProjectCloseListener` | all above, `agent.ScrollbackDomain` | all daemon-side |
| `liveShell` (unexported) | Bookkeeping | `domain *ShellDomain`, `process agent.IRunningProcess`, `scrollback *agent.ScrollbackDomain`, `done chan struct{}` (closed once exited) | — | — |
| `Handler`, `Deps`, `Register` | Delivery | proto ↔ DTO; size via `agent.NewTerminalSizeVo`; stream = replay (≤ 32 KiB chunks) then live, as `agent.Handler.StreamOutput`; `rpcerror` interceptor. `Register(mux, Deps) *ShellUseCase` | `ShellUseCase` | — |

`Deps{ProcessProxy IShellProcessProxy; ProjectReader IProjectReader; WorktreeLister IWorktreeLister; Program string}`.

### 3.4 `ShellUseCase` methods

| Method | Behaviour |
| :--- | :--- |
| `Open(ctx, OpenShellDto{ProjectID, WorktreeID, Size *agent.TerminalSizeVo}) (ShellDto, error)` | `ProjectReader.Get` (not found → `project.ErrProjectNotFound` passes through); `!IsOpen` → `ErrProjectNotOpen`. Place: empty worktree → project root; else `WorktreeLister.List(root)` and find the id → not found → `ErrWorktreeNotInProject`. Under the mutex: name via `ShellNamingDomain` over the project's shells (exited included), id `sh-` + 8 hex (`crypto/rand`). `proxy.Start({Command: program, WorkingDirectory: dir, Size: size or 80×24, Environment: {"CAJEX_AGENT_TOKEN": ""}})` (errors pass through: `agent.ErrWorkingDirectoryMissing` / `ErrCannotStart`). Register, start **pump** (`Read` → scrollback) and **waiter** (`Wait` → wait pump ≤ 1 s → `Close` → `MarkExited(code)` → `scrollback.Close()` → `close(done)`) |
| `List(ctx, projectID) ([]ShellDto, error)` | the project's shells in `order` (oldest first), exited ones included |
| `Close(ctx, shellID) error` | unknown → `ErrShellNotFound`. Remove from map/order first (so a concurrent `List` no longer shows it). Running: `process.Close()` (**hang-up**: the kernel sends SIGHUP to the shell, which passes it to its jobs — an interactive shell ignores SIGTERM, so `Terminate` is not used), wait `done` up to `closeGracePeriod` or ctx, then `Signal(Kill)` and wait `done`. Exited: just drop it (scrollback released) |
| `SendInput(ctx, id, data)` / `Resize(ctx, id, size)` | unknown → `ErrShellNotFound`; exited → `ErrShellNotRunning`; proxy error `agent.ErrAgentNotRunning` → `ErrShellNotRunning` |
| `Watch(ctx, id) ([]byte, *agent.WatchDomain, error)` | `scrollback.Watch()` (an exited shell still replays its last output until closed) |
| `ProjectClosed(ctx, projectID)` | `Close` every shell of the project, concurrently, and wait |
| `StopAll(ctx)` | `Close` every shell, concurrently, bounded by ctx (Daemon stop hook) |

Sentinels (`domain.go`): `ErrShellNotFound` NotFound `shell not found`; `ErrShellNotRunning` FailedPrecondition
`shell is not running`; `ErrProjectNotOpen` FailedPrecondition `project is not open`; `ErrWorktreeNotInProject`
NotFound `worktree not found in this project`. Size errors reuse `agent.ErrInvalidTerminalSize`.

### 3.5 Why shells are never guarded

`ShellUseCase` has no reference to `AgentUseCase`, the agent repository or the spawn queue; `ListAgents`,
`LiveAgentCount`, freeze and the concurrency cap therefore never see a shell. Freeze deliberately does not reach shells
(BRIEF Assumption 7).

### 3.6 TUI DTOs (`tui/dto.go`)

```go
type ShellDto struct {
    ShellID, ProjectID, Name, WorktreeID, WorkingDirectory string
    Exited bool
    CreatedAtUnixMilli int64
}
func (s ShellDto) DisplayName() string     // SanitizeLine(Name)
func (s ShellDto) TabLabel() string        // DisplayName, + " · exited" when Exited
type OpenShellDto struct { ProjectID, WorktreeID string; Columns, Rows int }
// WorktreeDto gains OwnerName string
```

### 3.7 `IShellProxy` (`tui/repository.go`) and `ShellProxy` (`tui/shell_proxy.go`)

```go
type IShellProxy interface {
    ListShells(ctx context.Context, projectID string) ([]ShellDto, error)
    OpenShell(ctx context.Context, request OpenShellDto) (ShellDto, error)
    CloseShell(ctx context.Context, shellID string) error
    SendShellInput(ctx context.Context, shellID string, data []byte) error
    ResizeShell(ctx context.Context, shellID string, columns, rows int) error
    // StreamShellOutput calls onOutput for every chunk until the stream ends, ctx is cancelled or an error occurs.
    StreamShellOutput(ctx context.Context, shellID string, onOutput func([]byte)) error
}
```

`ShellProxy` = `shellv1connect` client over `cfg.HTTPClient` / `cfg.BaseURL`; unavailable → `ErrDaemonUnreachable`
(same mapping as `DaemonProxy`). Error messages of refusals pass through for status lines.

### 3.8 `TerminalTabsDomain` (`tui/terminal_tabs.go`) — pure

```go
func NewTerminalTabsDomain() *TerminalTabsDomain
func (d *TerminalTabsDomain) Apply(shells []ShellDto)            // replace list (oldest first); keep current by id;
                                                                  // current gone → rule below; none current & list non-empty → first
func (d *TerminalTabsDomain) Add(shell ShellDto)                  // append (if new) and make current
func (d *TerminalTabsDomain) Remove(shellID string)               // current removed → right neighbour, else left, else none
func (d *TerminalTabsDomain) Move(step int)                       // -1 / +1, clamped at both ends
func (d *TerminalTabsDomain) Current() (ShellDto, bool)
func (d *TerminalTabsDomain) Tabs() []ShellDto
func (d *TerminalTabsDomain) Reset()                              // project change
```

`Apply` uses the position the current tab had for the "gone" rule, so a tab closed elsewhere behaves like ctrl+w.

### 3.9 `PlaceChooserDomain` (`tui/place_chooser.go`) — pure

`NewPlaceChooserDomain(project ProjectDto, worktrees []WorktreeDto)`: rows `{Label: "project folder", Folder: root,
WorktreeID: ""}` then one per worktree `{Label: OwnerName (sanitized), Folder: CheckoutPath, WorktreeID}` in snapshot
order; `Move(step)` clamped; `Selected() PlaceRowVo`; `Rows()`; `Index()`.

### 3.10 `TerminalsPage` (`tui/terminals_page.go`, `terminals_page_view.go`) — implements `IPage`

State: `cfg`, `workspace`, `tabs *TerminalTabsDomain`, `chooser *PlaceChooserDomain` (nil = closed), `projectID`,
`width, height`, `visible`, `typing bool`, `streams map[shellID]*shellStream` (`screen *AgentScreenDomain`, cancel,
channel, generation, ended), `generation`, `sentSize map[shellID][2]int`, `listing bool` (one `ListShells` in flight).

- **Shell area:** page `w × h` → rows: 0 tab row, 1 underline row, 2 blank, `3..h-1` shell; columns 1..w-2.
  Shell size = `(w-2) × (h-3)` (160×46 window → page 160×44 → **158 × 41**; 120×40 → **118 × 35**). Each screen is
  resized to it; every running shell whose `sentSize` differs gets `ResizeShell` (errors ignored, retried on next change).
- **Messages:** `shellsMsg{projectID, shells, err}`, `shellOpenedMsg{shell, err}`, `shellClosedMsg{shellID, err}`,
  `shellOutputMsg{shellID, generation, data}`, `shellEndedMsg{shellID, generation}`, `shellResizeResultMsg`.
- **Update:** `tea.WindowSizeMsg` → size, resize all. `page.SnapshotChangedMsg` → current project changed? → stop all
  streams, close screens, `tabs.Reset()`, `chooser = nil`, typing off; then (if no list in flight) `ListShells(project)`
  cmd → `shellsMsg` (ignored if for another project) → `tabs.Apply` → open a stream + screen for each new shell, drop
  gone ones; if typing and the current shell is gone / exited → typing off + `typingEndedMsg{name, "ended"}`.
  `shellEndedMsg` → mark ended and request a list at once (the exit shows without waiting for the 1 s refresh).
  Output → `screen.Write`, same pump / generation pattern as `AgentsPage`.
- **Show:** `visible = true`; current running → `typing = true`, sink on. **Hide** → `StopTyping`. **Close()** (window
  quit) → cancel streams, close screens; shells keep running in the Daemon.
- **Keys (navigating, chooser closed):** `ctrl+t` → no open current project → `statusMsg("open the project first",
  refusal)`; else `chooser = NewPlaceChooserDomain(project, workspace.WorktreesOfCurrent())`. `ctrl+w` → current?
  `CloseShell` → `shellClosedMsg` → `tabs.Remove`, stop its stream; error → status. `ctrl+left/right` → `tabs.Move(∓1)`.
  `enter` → current running → typing on; exited → status `<name> has exited`; none → nothing. Others ignored.
- **Keys (chooser open):** `up`/`k`, `down`/`j` → move; `enter` → `OpenShell({project, row.WorktreeID, shell size})`
  → `shellOpenedMsg` → `tabs.Add`, stream + screen, typing on; error → status with the Daemon's message; `esc` → close
  chooser. (The frame still owns alt+1-3, ctrl+k, ctrl+p, `?`, `q`; `Hide` closes the chooser.)
- **Typing:** sink of the current screen → `SendShellInput` (2 s ctx, errors dropped); `HandleKey` → `screen.SendKey`;
  `HandlePaste` → `screen.Paste`; `StopTyping` → sink nil, `typing = false`. `Typing()` returns `(current.DisplayName(),
  typing)`. Switching tab is impossible while typing (keys go to the shell), so the sink follows `current` only on
  enter / open / show.
- **RunAction:** none (`nil, false`) — terminals have no palette entries in this release.
- **View:** exactly `w × h`.
  - Tab row: one space, then per tab ` <TabLabel>  × ` — current `styleTextBold` label + `styleTextBold` `×`; others
    `styleSecondary` label + `styleMuted` `×`; two spaces between tabs; then `styleAmberBold("+")` + `styleMuted(" new
    terminal")`. Right end (right-aligned, one space margin): [`styleAmber("TYPING · ctrl+g to leave")` + two spaces when
    typing] + `styleMuted(folder)`, folder = current `WorkingDirectory` sanitized with `cfg.UserHome` prefix → `~`.
    Overflow: drop the folder first, then cut the tab text with `…` before the right part.
  - Underline row: `▔` (U+2594) in amber under the current tab's ` <label>  × ` cells, blanks elsewhere.
  - Blank row, then the screen: `screen.Lines(dimmed = current.Exited)` with one column of margin each side.
  - No tab: centred `styleMuted("No terminals · ctrl+t opens one")` (tab row still shows `+ new terminal`).
  - Chooser: a bordered box (amber border, as the project switcher) centred over the page, title `New terminal`, rows
    `<label>  <folder>`, selected row amber.
- **Key hints (`key_hints.go`):** `hintsTerminals = {ctrl+t new, ctrl+w close, ctrl+←→ switch tab}`; empty →
  `{ctrl+t new}`; chooser → `{enter open, ↑↓ choose, esc cancel}`; `HelpKeys` → `{ctrl+t new, ctrl+w close, ctrl+←→
  switch tab, enter type}`. Typing line is the frame's.

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `project.ProjectUseCase` | open / close projects | `AddCloseListener(IProjectCloseListener)`; `Close` notifies (§4.1) |
| `cmd/cajex/daemon.go` `registerFeatures` | wiring | shell feature + listener + stop hook (§4.2) |
| `tui.New` / `Config` | builds pages | `pages[1] = NewTerminalsPage`, `ShellProxy`, `UserHome` |
| `tui.WindowDomain` | snapshot, current project | `WorktreesOfCurrent()` |
| `tui.DaemonProxy` | Connect client | maps `owner_name` |

### 4.1 Project close listener (`internal/project`)

```go
// IProjectCloseListener is told when an open Project has been closed, after its context is gone.
type IProjectCloseListener interface { ProjectClosed(ctx context.Context, projectID string) }
func (u *ProjectUseCase) AddCloseListener(listener IProjectCloseListener)   // composition root only
```

`Close`: under the mutex as today, remember whether the project was open; **after releasing the mutex**, if it was open,
call every listener with the request ctx (synchronously, so `CloseProject` returns after the shells ended). Listeners are
held in a slice guarded by the mutex. A dependency of project on shell is avoided: the interface lives in `project`, the
implementation in `shell`, and only `main` connects them (this breaks the cycle `shell → project reader → project →
shell`).

### 4.2 `registerFeatures`

```go
shellUseCase := shell.Register(mux, shell.Deps{
    ProcessProxy: pty.NewProcessProxy(), ProjectReader: projectUseCase, WorktreeLister: worktreeUseCase,
    Program: settings.ShellProgram,
})
projectUseCase.AddCloseListener(shellUseCase)
return jobs, []func(context.Context){agentUseCase.StopAll, shellUseCase.StopAll}, nil
```

`featureSettings.ShellProgram` = `os.Getenv("SHELL")`, `/bin/sh` when empty (read in `runDaemon`).

> Rebase note: review-page / other features also edit `registerFeatures` and `tui.New`'s pages slice. Keep every side:
> one block per feature; `pages[1]` is this feature's, `pages[2]` review-page's.

---

## 5. Component Relationships

```mermaid
flowchart TD
    subgraph Window[tui]
      Frame[Model frame] -->|IPage| TP[TerminalsPage]
      TP --> Tabs[TerminalTabsDomain]
      TP --> Chooser[PlaceChooserDomain]
      TP --> Screen[AgentScreenDomain x/vt]
      TP --> SP[IShellProxy / ShellProxy]
      TP --> WS[WindowDomain]
    end
    SP -->|Connect over UDS| SH[shell.Handler]
    SH --> UC[ShellUseCase]
    UC --> PTY[IShellProcessProxy = pty.ProcessProxy]
    UC --> SB[agent.ScrollbackDomain]
    UC --> PR[IProjectReader = ProjectUseCase]
    UC --> WL[IWorktreeLister = WorktreeUseCase]
    ProjectUC[ProjectUseCase] -->|IProjectCloseListener| UC
    AgentUC[AgentUseCase] -.not connected.- UC
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirements:** choosing the shell program per terminal; split panes; shells surviving a Daemon
  restart (re-opened in the same place); renaming a tab; palette entries ("New terminal in …").
- **Where they land:**
  - Shell program → `OpenShellDto.Program` + `ShellUseCase` default; nothing in the window but the chooser.
  - Split panes → a layout inside `TerminalsPage.View` only; Daemon unchanged (each pane is one shell).
  - Restart survival → add a `Shell` entity + `IShellRepository` to `internal/shell`, record on open / close, and on
    `Register` re-open recorded places (scrollback is lost by nature).
  - Tab naming rules → `ShellNamingDomain` only (table test). Tab order / current rules → `TerminalTabsDomain` only.
  - Palette entries → `TerminalsPage.RunAction` + `palette.go` catalogue.
- **Patterns applied & why:** consumer-defined interfaces (`IShellProcessProxy`, `IProjectReader`, `IWorktreeLister`,
  `IProjectCloseListener`) keep `shell` free of concrete features and break the project ↔ shell cycle; `IPage` keeps the
  frame closed for modification; pure domains (`TerminalTabsDomain`, `PlaceChooserDomain`, `ShellNamingDomain`) hold every
  rule the AC checks so they are table-tested without a terminal.
- **Do not hardcode:** leave keys anywhere in the page (they are the frame's `KeyScopeDomain`); hint strings outside
  `key_hints.go`; colours outside `styles.go`; the shell program outside `featureSettings`.
- **Known debt / deferred:** `AgentScreenDomain` is a generic emulator with an agent-specific name (rename when the Agents
  page is next touched); polling (1 s) for the tab list besides the stream-end trigger; each shell keeps up to 2 MiB in
  the Daemon until closed; last-writer-wins size when two windows show one shell.

---

## 7. Testing Notes

- **Unit (imple-agent):** `ShellNamingDomain` (first / second / gap reuse / exited counts / other place); `ShellUseCase`
  with mocks (open in root / worktree / unknown worktree / closed project / start error; list order and project scope;
  close running → `Close` then `Kill` after grace; close exited; input/resize on unknown / exited; `ProjectClosed` closes
  only that project; `StopAll`); delivery mapping; `ProjectUseCase.Close` notifies only when it was open, after unlock;
  `TerminalTabsDomain` table (apply / add / remove right-else-left / move clamp / reset); `PlaceChooserDomain`;
  `TerminalsPage` with `MockShellProxy` (`View()` strings: tab row, `main · exited`, TYPING badge, empty state, chooser;
  mock calls `OpenShell` size 158×41, `SendShellInput`, `ResizeShell`, `CloseShell`); `ShellProxy` against an
  in-process handler like `daemon_proxy_test.go`.
- **Acceptance (ac-agent), `test/acceptance/terminals_test.go`:**
  - Real daemon from the harness with `WithEnv("SHELL=/bin/sh")` (or bash) and a temp git repo registered and opened;
    worktree via `WorktreeService.CreateWorktree` with owner `auth-worker`. Never real `claude`.
  - Drive the window exactly like `workspace_test.go`: `tea.NewProgram(model, tea.WithInput(pipe), tea.WithOutput(…),
    tea.WithWindowSize(160, 46), tea.WithoutSignals())`, raw bytes on the pipe, screen read through a `vt` emulator,
    polling ≤ 5 s (reuse the `window` helpers in that file). Keys: ctrl+t `"\x14"`, ctrl+w `"\x17"`, ctrl+→
    `"\x1b[1;5C"`, ctrl+← `"\x1b[1;5D"`, alt+2 `"\x1b2"`, enter `"\r"`, esc, ctrl+g `"\x07"`; leave keys in all six raw
    encodings as in workspace_test.
  - "Shell has ended": in the shell `echo $$ > <tmp>/pid` first, then assert `kill -0` fails after the action. "Still
    running `sleep 600`": `sleep 600 & echo $! > <tmp>/sleep.pid` or a foreground sleep whose pid is found via `pgrep -f`
    with a unique argument (e.g. `sleep 600.123`).
  - Close / reopen window: stop the first program, start a second one against the same daemon.
  - Not an agent: `AgentService.ListAgents` count + top bar "1 running"; concurrency: daemon flag
    `--project-concurrency 1`, 2 shells open, `StartAgent` succeeds.
  - Sizes: `stty size` typed into the shell → `41 158`; resize via `tea.WindowSizeMsg{120, 40}` → `35 118`.
  - Update the workspace-pages alt+2 assertion (see §2).

---

## 8. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 A project without terminals | `TerminalsPage` empty view + `hintsTerminals` empty set; frame top bar |
| US-01 Opening a terminal in the project folder | `PlaceChooserDomain` (first row), `ShellUseCase.Open` (place root, name `main`), `TerminalTabsDomain.Add`, typing on, folder at tab-row end |
| US-01 A second terminal in the same place gets a number | `ShellNamingDomain.NameFor` |
| US-01 Opening a terminal in a worktree | `PlaceChooserDomain` worktree rows (`OwnerName`), `ShellUseCase.Open` via `IWorktreeLister` |
| US-01 A project without worktrees offers only the project folder | `PlaceChooserDomain` with no worktrees |
| US-01 Cancelling the chooser | `TerminalsPage` esc with chooser open |
| US-01 A closed project has no terminals to open | `TerminalsPage` ctrl+t refusal; Daemon `ErrProjectNotOpen` |
| US-02 Moving to the next tab | `TerminalTabsDomain.Move(+1)`; tab-row folder |
| US-02 Moving past the last tab stays on it | `TerminalTabsDomain.Move` clamp |
| US-02 Closing one of two terminals | ctrl+w → `ShellUseCase.Close` (hang-up, forced after 2 s); `TerminalTabsDomain.Remove` (right else left) |
| US-02 Closing the last terminal | `TerminalTabsDomain.Remove` → none; empty view |
| US-03 Keys reach the shell while typing | frame `KeyScopeDomain` (Typing → page), `AgentScreenDomain.SendKey` → `SendShellInput` |
| US-03 The tab row says how to leave while typing | tab-row TYPING badge; frame typing line |
| US-03 Leaving with ctrl+g | frame `IsLeaveKey` → `TerminalsPage.StopTyping`; `hintsTerminals` |
| US-03 enter resumes typing | `TerminalsPage` enter |
| US-03 Leaving works in every keyboard encoding | frame decoding + `KeyScopeDomain.IsLeaveKey` (unchanged); page never receives leave keys |
| US-03 Switching page while typing keeps the shell running | frame page switch → `Hide`/`StopTyping`; shell owned by `ShellUseCase` |
| US-03 Coming back to the page types into the current shell | `TerminalsPage.Show` (BRIEF Assumption 3) |
| US-04 Only the current project's terminals have tabs | `ListShells(projectID)`; `page.SnapshotChangedMsg` project change → `Reset` |
| US-04 Terminals survive closing and reopening the window | Daemon-owned `ShellUseCase`; `TerminalsPage.Close` only drops streams; reopen lists + replays scrollback |
| US-04 A shell that exits keeps its tab | waiter `MarkExited` keeps record + scrollback; stream end → list → `TabLabel` "· exited", dimmed screen, typing off |
| US-04 Typing into an exited shell is refused | `TerminalsPage` enter on exited → `<name> has exited` |
| US-04 Closing the project ends its terminals | `ProjectUseCase.Close` → `IProjectCloseListener` → `ShellUseCase.ProjectClosed` |
| US-05 Terminals never appear as agents | separate `ShellService`/`ShellUseCase`; `AgentUseCase` untouched (§3.5) |
| US-05 Terminals do not use up the concurrency cap | same: spawn queue never sees shells |
| US-06 A shell gets the page's size | `TerminalsPage` shell area `(w-2) × (h-3)` → `OpenShell` size |
| US-06 Resizing the window resizes the shell | `tea.WindowSizeMsg` → `ResizeShell` |

---

## 9. Risks & Open Decisions

- **Hang-up on close:** relies on closing the PTY master sending SIGHUP to the session leader (true on macOS and Linux);
  the 2 s forced kill reaches only the shell's own process group — a job the shell moved to another group and that
  ignores SIGHUP survives. Acceptable for the Developer's own shells; noted.
- **Default shell rc files** (zsh / bash) can print or prompt slowly; AC pins `SHELL=/bin/sh`.
- **ctrl+←/→ encodings:** Bubble Tea names the key `ctrl+left/right` for `ESC[1;5D/C` (xterm), `ESC Od/Oc` (rxvt) and
  the kitty forms, lock modifiers left out of the name. `terminals.tabSteps` also takes `alt+left/right` and `alt+b/f`
  (`ESC b`/`ESC f`, macOS Terminal's option+arrows), for terminals whose ctrl+arrows the system takes (TUI follow-up PR).
- **Supersedes** one workspace-pages AC assertion (alt+2 placeholder) — updated by ac-agent, recorded in AC-REPORT.
