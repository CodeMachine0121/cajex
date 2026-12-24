# Terminal UI — Architecture Design

> **Superseded in part (2026-12-10, Folder Projects — `.sdd/2026-12-10-folder-project/`):** a Project is any folder
> (kept as chosen, no repository needed; no Project Folder holds another); its repositories are found by themselves;
> worktrees are cut at a place on a branch (started, taken over or followed from the remote) and kept under the
> Worktree Home, not in `<repository>/.worktrees/` (nothing is written to `.git/info/exclude` any more); only branches
> Cajex started are deleted. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Status:** Confirmed (autonomous run)

> **Superseded in part (2026-12-10):** the three-column window described here (Project Rail, agent list, Preview) was replaced by the page-based window in PR #9 (`.sdd/2026-12-09-workspace-pages/`). Command palette, forms and status logic were kept. Current terms: `.sdd/UL-MAP.md`. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Source PRD:** `.sdd/2026-12-09-tui/PRD.md` · **Design:** `.sdd/2026-12-09-tui/DESIGN.md` (layout, keys, states, colours — binding)
**Tech context:** Go 1.27 · Bubble Tea v2 (`charm.land/bubbletea/v2` v2.2.0) · Lip Gloss v2 (`charm.land/lipgloss/v2` v2.1.1) ·
Bubbles v2 (`charm.land/bubbles/v2` v2.2.2, `textinput`) · `github.com/charmbracelet/x/vt` v0.1.2 ·
tests: `github.com/charmbracelet/x/exp/teatest/v2` (pseudo-version `v2.0.0-20261206002344-4cc49e817cf1`). Probe-built OK.
**Binding conventions:** `.sdd/2026-12-09-skeleton/ARCH.md` §6. Reuses the merged project-context, worktree-lifecycle and
agent-runtime services **only through their generated Connect clients** (no `internal/` import from `tui/`).

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** a top-level `tui` package exposing `tui.New(tui.Config) *tui.Model` (a Bubble Tea v2 model) that
  reads the Daemon through one consumer-defined `IDaemonProxy` (one `Snapshot` per refresh + one method per action + an
  output stream), keeps all selection / tree / availability rules in a `WindowDomain`, renders the agent stream
  through a `PreviewDomain` (x/vt emulator), and hands attach / merge to the `cajex` binary through an
  `ICajexCommandProxy`; `cajex tui` wires it with the UDS HTTP client.
- **Guiding principle:** **the Bubble Tea model only routes messages.** Every rule a test cares about (what is selected,
  what is live, what may run and why not, how the tree indents, what the palette matches) lives in plain domain structs
  testable without a terminal; every byte from outside comes through two proxies that tests mock. New views (messages,
  freeze — F6) become new rows in the snapshot DTO and new entries in the action catalogue, not changes to the loop.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `tui/` (new top-level package `tui`) | **Add** | The client. Top-level (not `internal/`) per the architecture rule's folder tree, so acceptance tests can drive it with teatest black-box; it imports only `gen/...`, `connectrpc.com/connect`, charm libraries and stdlib |
| `cmd/cajex/tui.go` | **Add** | `runTui(args, stderr) int`: flags `--home`; resolves socket via `daemon.NewHomeDomain`, client via `uds.NewHTTPClient`, executable via `os.Executable()`; runs `tea.NewProgram(model).Run()` |
| `cmd/cajex/main.go` | **Modify** | `case "tui": return runTui(args[1:], stderr)` (remove `tui` from the not-implemented case; keep `attach`, `mcp` there unless F9/F5 already took them — keep every side on rebase) |
| `go.mod` / `go.sum` | **Modify** | add bubbletea v2, lipgloss v2, bubbles v2, x/vt, teatest v2 |
| `.sdd/UL-MAP.md` | **Modify** | add Terminal UI, Project Rail, Command Palette, Preview, Live Agent Count |
| `test/acceptance/tui_test.go` (+ helper in same file or `tui_screen.go`) | **Add** (ac-agent) | one subtest per PRD scenario |
| `internal/**`, `proto/**`, `gen/**` | **Not touched** | TUI is a pure client of existing RPCs |
| `test/acceptance/harness.go` | **Not touched** | `StartDaemon`, `NewTempHome`, `NewUnixHTTPClient`, `NewClient`, `NewGitRepo` suffice |

---

## 3. New Classes / Modules (`tui/`)

### 3.1 Files

| File | Contents |
| :--- | :--- |
| `config.go` | `Config`, `New(cfg Config) *Model` (the composition point for the package: builds proxies from `Config` unless injected) |
| `dto.go` | `ProjectDto`, `AgentDto`, `WorktreeDto`, `WindowSnapshotDto`, `RegisterProjectDto`, `StartAgentDto`, `MergeResultDto`, `AgentStatus` (string enum `starting`/`running`/`exited`) |
| `repository.go` | interfaces `IDaemonProxy`, `ICajexCommandProxy`; sentinel `ErrDaemonUnreachable` |
| `repository_mock.go` | `MockDaemonProxy`, `MockCajexCommandProxy` (testify/mock, `m.Called` only) |
| `daemon_proxy.go` | `DaemonProxy` — Connect implementation of `IDaemonProxy` (Project/Agent/Worktree service clients) |
| `cajex_command_proxy.go` | `CajexCommandProxy` — `os/exec` implementation of `ICajexCommandProxy` |
| `domain.go` | `WindowDomain` (snapshot + selection + rules), `AgentRowVo` |
| `palette.go` | `PaletteDomain` + `ActionVo` catalogue (id, title, group, key) |
| `preview.go` | `PreviewDomain` (x/vt emulator for one agent) |
| `delivery.go` | `Model` (`Init`/`Update`/`View`), message types, commands (refresh tick, stream pump, exec) |
| `view.go` | rendering of rail / middle / preview / status bar / overlays / daemon-away screen (methods on `Model`) |
| `styles.go` | colour tokens + Lip Gloss styles (DESIGN §5) |
| `form.go` | `FormDomain`: labelled `textinput.Model`s, focus cycling, values |
| `*_test.go` | unit tests per file (see §7) |

Package name `tui`; file roles follow the feature layout (entity/usecase are absent: the TUI owns no records and its
"use cases" are the action handlers in `delivery.go` that call the proxies).

### 3.2 `Config` and entry point

```go
type Config struct {
    HTTPClient      connect.HTTPClient // h2c over UDS (cmd: uds.NewHTTPClient; AC: harness client)
    BaseURL         string             // "http://cajex"
    SocketPath      string             // shown on the daemon-away screen
    Home            string             // passed to child commands as CAJEX_HOME
    ExecutablePath  string             // the cajex binary used for attach / merge
    AttachEnabled   bool               // false until F9 lands → "attach is not available yet"
    MergeEnabled    bool               // false until F7 lands → "merge is not available yet"
    RefreshInterval time.Duration      // default 1s
    RetryInterval   time.Duration      // default 2s (daemon away)
    DaemonProxy     IDaemonProxy       // optional override (unit tests); nil → NewDaemonProxy(HTTPClient, BaseURL)
    CommandProxy    ICajexCommandProxy // optional override; nil → NewCajexCommandProxy(ExecutablePath, Home)
}
func New(cfg Config) *Model
```

### 3.3 Interfaces (`repository.go`)

```go
type IDaemonProxy interface {
    // Snapshot lists all projects, all agents, and the worktrees of repositoryPath ("" → none).
    Snapshot(ctx context.Context, repositoryPath string) (WindowSnapshotDto, error)
    RegisterProject(ctx context.Context, request RegisterProjectDto) error
    OpenProject(ctx context.Context, projectID string) error
    CloseProject(ctx context.Context, projectID string) error
    StartAgent(ctx context.Context, request StartAgentDto) error
    StopAgent(ctx context.Context, agentID string) error
    // StreamOutput calls onOutput for every chunk until the stream ends, ctx is cancelled or an error occurs.
    StreamOutput(ctx context.Context, agentID string, onOutput func([]byte)) error
}
type ICajexCommandProxy interface {
    AttachCommand(agentID string) *exec.Cmd                                   // for tea.ExecProcess
    Merge(ctx context.Context, worktreeID string) (MergeResultDto, error)     // runs to completion
}
var ErrDaemonUnreachable = errors.New("cannot reach the cajex daemon")
```

- `DaemonProxy` maps errors: `connect.CodeUnavailable` or any `*net.OpError` / dial error → `ErrDaemonUnreachable`
  (wrapped); other `*connect.Error` → `errors.New(connectErr.Message())` (the Daemon's reason, e.g. `folder is not a
  repository`). It maps protos to DTOs (proxy normalises wire → DTO). `AgentDto.ParentAgentID` is `""` until the agent
  proto carries a parent field (F5); at rebase, if `Agent.parent_agent_id` exists, map it here — nothing else changes.
- `Snapshot` = `ListProjects` + `ListAgents{}` (all projects, one call) + `ListWorktrees{repository_path}` when given;
  sorted: projects as listed, agents by `created_at_unix_milli` then id.
- `CajexCommandProxy`: `AttachCommand` = `exec.Command(ExecutablePath, "attach", agentID)` with `CAJEX_HOME=<Home>`
  appended to `os.Environ()`. `Merge` runs `ExecutablePath worktree merge <id>` with the same env, `CombinedOutput`;
  `MergeResultDto{Succeeded bool, Message string}` where Message = trimmed output with newlines joined by `" "`; a
  non-zero exit is `Succeeded=false` (not an error); error only when the program cannot start.

### 3.4 `WindowDomain` (`domain.go`)

State: last `WindowSnapshotDto`, `selectedProjectID`, `selectedRow` (index in middle rows), `focus` (`FocusRail` |
`FocusMiddle`). Methods (all pure, value-tested):

| Method | Rule |
| :--- | :--- |
| `Apply(snapshot)` | replace data; keep selection **by id** (project id, agent / worktree id); fall back to first project / first row |
| `Projects() []ProjectDto`, `SelectedProject() (ProjectDto, bool)` | |
| `LiveAgentCount(projectID) int` | agents of the project with status ≠ `exited` |
| `AgentRows() []AgentRowVo` | selected project's agents as a tree: roots = no parent or parent not in project; children under parent; siblings by creation order; `Depth` per row. Flat when no parents |
| `MiddleRows()` | agent rows followed by worktree rows (one cursor across both) |
| `SelectedAgent() (AgentDto, bool)`, `SelectedWorktree() (WorktreeDto, bool)` | |
| `MoveProject(delta)`, `MoveRow(delta)`, `ToggleFocus()` | clamp; moving project resets row to 0 |
| `CanStartAgent() error` | no project → `select a project first`; closed → `open the project first` |
| `CanStopAgent()`, `CanAttach()` | no agent selected → `select an agent first` |
| `CanMerge()` | no worktree selected → `select a worktree first` |
| `CanToggleProject()` | no project → `select a project first` |

Availability errors are plain `errors.New` values shown verbatim (amber) in the status bar.

### 3.5 `PaletteDomain` (`palette.go`)

- Catalogue (DESIGN §3): `add-project` "Add project" (PROJECT, `a`), `open-project` "Open project" (`o`),
  `close-project` "Close project" (`o`), `start-agent` "Start agent" (AGENT, `s`), `stop-agent` "Stop agent" (`x`),
  `attach-agent` "Attach to agent" (`enter`), `merge-worktree` "Merge worktree" (WORKTREE, `m`), `refresh` "Refresh"
  (APP, `r`), `quit` "Quit" (`q`).
- `Filter(query)`: case-insensitive; every whitespace-separated word of the query must be a substring of the title.
  `Matches() []ActionVo`, `Move(delta)`, `Chosen() (ActionVo, bool)`. Empty → view shows `No matching actions`.
- Choosing an action dispatches exactly the same handler as its key, so availability checks are shared.

### 3.6 `PreviewDomain` (`preview.go`)

- `NewPreviewDomain(agentID string, width, height int)` creates `vt.NewEmulator(width, height)` and starts a goroutine
  draining the emulator's reply reader (`io.Copy(io.Discard, emulator)`) — **x/vt writes terminal replies (DA, DSR) to an
  internal pipe and `Write` blocks if nobody reads it.** `Close()` closes the emulator.
- `Write([]byte)`, `Resize(w, h)`, `Lines() []string` (emulator screen as plain text, trailing spaces trimmed),
  `AgentID()`. Low fidelity: no colours in the preview.

### 3.7 `Model` (`delivery.go`) — message flow

- `Init`: `refresh` command + `tea.RequestWindowSize` (v2) .
- **Refresh:** `refreshCmd` calls `Snapshot(ctx 2s, selectedProject.RootPath)` → `snapshotMsg` or `refreshFailedMsg`.
  At most one refresh in flight (`refreshing` flag); next `tea.Tick(RefreshInterval)` scheduled on result
  (`RetryInterval` while away). `ErrDaemonUnreachable` → `away = true` (daemon-away screen); a later success → `away =
  false`. Other refresh errors → status-bar error, layout kept.
- **Preview stream:** after every `Apply` / selection change, if `SelectedAgent().AgentID != preview.AgentID()`: cancel
  the previous stream context, create a new `PreviewDomain` sized to the preview pane's inner area, bump
  `streamGeneration`, start a goroutine running `StreamOutput` that pushes chunks into a buffered channel (cap 64); a
  `waitForOutput(gen, ch)` command drains **all** chunks currently queued into one `outputMsg{gen, data}` (coalescing,
  keeps 15 agents cheap) and is re-issued after each message; `streamEndedMsg{gen}` on close. Messages with a stale
  generation are dropped. No agent → preview closed, placeholder text.
- **Actions** (key or palette): check `WindowDomain.CanX()`; on refusal set status (amber) and return. Otherwise run
  the proxy call in a `tea.Cmd` (context 5 s) → `actionDoneMsg{text}` (emerald `✓`) or `actionFailedMsg{err}` (rose
  `✗ <reason>`), then an immediate refresh. Status message expires after 5 s (`statusExpiredMsg` with a sequence number).
  - Add project → `FormDomain` (Folder, Name) → `RegisterProject`.
  - Open/close (`o`) → `OpenProject` or `CloseProject` depending on `Open`; palette "Open project" on an open project
    and "Close project" on a closed one are no-ops with status `project is already open/closed`.
  - Start agent → `FormDomain` (Folder = project root, Program = `claude`) → `StartAgentDto{ProjectID, WorkingDirectory,
    Command, Args}` from `strings.Fields(program)`; empty program → `claude`.
  - Stop → `StopAgent`.
  - Attach → `!AttachEnabled` → `attach is not available yet`; else `tea.ExecProcess(CommandProxy.AttachCommand(id),
    func(err) tea.Msg { return attachDoneMsg{err} })`; on return: refresh + restart preview stream (new generation).
  - Merge → `!MergeEnabled` → `merge is not available yet`; else `Merge` in a command → status
    `✓ merge <wt-id> succeeded: <message>` or `✗ merge <wt-id> failed: <message>`.
- **Keys:** DESIGN §3. While the palette or a form is open, keys go to it only (`q` types a `q`). `ctrl+c` always quits.
  On the daemon-away screen only `r`, `q`, `ctrl+c` act.
- `View()` returns `tea.View` with `AltScreen = true`; layout per DESIGN §2. The window is rendered from `WindowDomain`
  + `PreviewDomain.Lines()` only — no RPC from `View`.
- `tea.WindowSizeMsg` → store size, resize preview emulator to the pane inner size.

### 3.8 Status strings (exact; acceptance tests match them)

`No projects`, `press a to add one`, `No agents`, `press s to start one`, `open the project to start agents`,
`Select an agent to preview its output`, `No matching actions`, `Cannot reach the Cajex daemon`, `looked for: <socket>`,
`start it with:  cajex daemon`, `open the project first`, `select an agent first`, `select a worktree first`,
`attach is not available yet`, `merge is not available yet`, `● daemon online · N projects`, `RUN` / `START` / `EXIT`,
open marker `●` / closed marker `○` (rail rows: `● alpha  2`; acceptance tests assert open/closed via the marker before
the name and the count after it, on the same line). Palette title `Cajex Everywhere`.

---

## 4. Modified Components

### 4.1 `cmd/cajex/tui.go` (new) and `main.go`

```go
func runTui(args []string, stderr io.Writer) int // flags: --home
```
Builds `tui.Config{HTTPClient: uds.NewHTTPClient(socket), BaseURL: "http://cajex", SocketPath: socket, Home: home,
ExecutablePath: exe, AttachEnabled: <true once F9's `cajex attach` exists>, MergeEnabled: <true once F7's
`cajex worktree merge` exists>}` and runs `tea.NewProgram(tui.New(cfg)).Run()`; exit 0 on normal quit, 1 on error.
Usage line in `main.go` already lists `tui`.

---

## 5. Component Relationships

```
cmd/cajex/tui.go ──builds──▶ tui.Config ──▶ tui.New ──▶ Model
                                             │
           Model ──rules──▶ WindowDomain, PaletteDomain, FormDomain, PreviewDomain(x/vt)
           Model ──calls──▶ IDaemonProxy ──impl──▶ DaemonProxy ──Connect/UDS──▶ daemon (project, agent, worktree services)
           Model ──calls──▶ ICajexCommandProxy ──impl──▶ CajexCommandProxy ──exec──▶ cajex attach / cajex worktree merge
```

---

## 6. Behavior Details

- Refresh never blocks input: all RPCs run inside `tea.Cmd`s; the model only applies results.
- The daemon-away screen appears on the first unreachable refresh (also at start) and disappears on the first success.
- Projects keep daemon order (registration order). Selection survives refresh by id.
- The preview shows the emulator screen's last rows that fit; an exited agent's scrollback stays (the stream replays it).
- Widths (DESIGN §2): rail 20, middle 32 (28 under 100 cols), preview = rest; heights = window − 1 (status bar).
  Names truncated with `…`.

---

## 7. Testing Notes

- **Unit (imple-agent):** `WindowDomain` (selection by id, live count, tree/flat rows, `CanX` reasons), `PaletteDomain`
  (filter, empty, move), `PreviewDomain` (write → lines, does not block on `\x1b[c` device-attribute query), `FormDomain`,
  `CajexCommandProxy` (with a temp shell script: args, env `CAJEX_HOME`, exit code → `Succeeded`), `DaemonProxy` error
  mapping (unreachable socket → `ErrDaemonUnreachable`), `Model.Update` table tests with `MockDaemonProxy` /
  `MockCajexCommandProxy` (actions, refusals, away/recover, stale stream generations) asserting on `View()` content.
- **Acceptance (ac-agent), `test/acceptance/tui_test.go`:**
  - Drive `tui.New(tui.Config{HTTPClient: d.HTTPClient, BaseURL: d.BaseURL, SocketPath: d.SocketPath, Home: d.Home,
    ExecutablePath: <path>, AttachEnabled/MergeEnabled: per scenario, RefreshInterval: 200ms, RetryInterval: 200ms})`
    with `teatest.NewTestModel(t, model, teatest.WithInitialTermSize(140, 40))`. Arrange data with the Connect clients
    (`NewClient(d, projectv1connect.NewProjectServiceClient)` etc.) and `NewGitRepo`.
  - **Assert on the current screen, not the byte stream:** a helper pumps `tm.Output()` into a `vt.NewEmulator(140, 40)`
    (draining its reply reader) and polls `emulator.String()` until a predicate holds (timeout 5 s). "Does not show"
    assertions poll until the text is absent.
  - Attach / merge: `ExecutablePath` = a shell script in a temp dir that appends `"$@"` to a file and, for merge,
    prints a message / exits non-zero per scenario (`echo "conflict in a.txt" >&2; exit 1`). Assert the file contains
    `attach <agent-id>` / `worktree merge <wt-id>`.
  - Daemon away: `home := NewTempHome(t)`; `Config.HTTPClient = NewUnixHTTPClient(<home>/cajex.sock)` before any daemon;
    then `StartDaemon(t, WithHome(home))` → layout returns. Stop: `d.Stop(t)` → away screen.
  - Tree scenario: no public entry point can create a parent link before F5; the subtest `t.Skip`s with that reason
    while no agent RPC accepts a parent (covered by `WindowDomain` unit tests).
  - Quit: send `q`, `tm.WaitFinished(t, teatest.WithFinalTimeout(5s))`.
  - Agents run `sleep 30` / `sh -c '...'` (never real `claude`).

---

## 8. Extensibility & Handoff Notes

- **Most likely next requirements:** F6 messages / freeze views; spawn tree once F5 adds parent ids; worktree create/remove;
  sending a line to an agent from the TUI.
- **Where they land:** new data → a new field in `WindowSnapshotDto` filled by `DaemonProxy.Snapshot`; new actions →
  one `ActionVo` + one `CanX` + one handler; parent ids → one mapping line in `DaemonProxy`; F7/F9 → flip
  `MergeEnabled` / `AttachEnabled` in `cmd/cajex/tui.go`.
- **Do not hardcode:** colours outside `styles.go`; status strings outside one place per message; the `cajex` path
  (always `Config.ExecutablePath`).
- **Known debt:** polling instead of an event stream (no daemon feed exists); preview has no colour; no scrolling of the
  preview history beyond the emulator screen.

---

## 9. Traceability

| PRD Scenario | Fulfilled by | Verified by |
| :--- | :--- | :--- |
| An open project shows its live agent count | `WindowDomain.LiveAgentCount`, rail view | AC + domain test |
| A closed project without agents shows zero | `LiveAgentCount`, rail view `○` | AC + domain test |
| No projects registered | rail empty state | AC + model test |
| Adding a repository folder registers it | add-project form → `RegisterProject` | AC + model test |
| Opening a closed project | `o` → `OpenProject` | AC + model test |
| Closing an open project | `o` → `CloseProject` | AC + model test |
| Adding a folder that is not a repository is refused | `DaemonProxy` error mapping → status bar | AC + proxy/model test |
| Only the selected project's agents are listed | `WindowDomain.AgentRows` filter | AC + domain test |
| A project without agents | middle empty state | AC + model test |
| Agents that record who started them are shown as a tree | `AgentRows` tree | domain test (AC skips until F5) |
| Agents without a recorded starter are listed flat, oldest first | `AgentRows` ordering | AC + domain test |
| The selected project's worktrees are listed | `Snapshot` worktrees, middle view | AC (worktree via WorktreeService) |
| Starting an agent in an open project | start form → `StartAgent` | AC + model test |
| Leaving the program empty starts the Claude Code agent | form default `claude` | AC + form/model test |
| Starting an agent in a closed project is refused by the window | `CanStartAgent` | AC + domain test |
| Starting an agent in a missing folder is refused | `DaemonProxy` error → status | AC + model test |
| Stopping a running agent | `x` → `StopAgent` | AC + model test |
| The preview shows live output | stream pump + `PreviewDomain` | AC + preview test |
| Switching agents switches the preview | stream generation switch | AC + model test |
| An exited agent's output stays visible | `StreamOutput` replay | AC |
| Nothing selected | preview placeholder | AC + model test |
| Attaching hands the terminal to the agent and comes back | `tea.ExecProcess` + `CajexCommandProxy.AttachCommand` | AC (recording script) + proxy test |
| Merging a worktree reports its outcome | `CajexCommandProxy.Merge` → status | AC (recording script) + proxy test |
| A failed merge is reported | `MergeResultDto.Succeeded=false` | AC + proxy test |
| Attach or merge not available yet | `AttachEnabled` / `MergeEnabled` | AC + model test |
| The palette filters as the Developer types | `PaletteDomain.Filter` | AC + palette test |
| Choosing an action runs it and closes the palette | palette → shared handler | AC + model test |
| Text matching nothing | palette empty state | AC + palette test |
| An action that cannot run explains why | `CanStopAgent` | AC + model test |
| Opening the window without a Daemon | `ErrDaemonUnreachable` → away screen | AC + model test |
| The window recovers when the Daemon starts | retry tick | AC |
| The Daemon stops while the window is in use | refresh failure → away | AC |
| Five projects and fifteen agents | single `Snapshot`, coalesced stream | AC |
| Leaving the window | `q` → `tea.Quit` | AC + model test |

---

## 10. Risks & Open Decisions

- **teatest v2 is a pseudo-version** (no tags); pinned. If `tea.ExecProcess` misbehaves without a TTY in teatest, the
  attach AC still passes through the recording script (the process gets the program's pipes).
- **x/vt reply pipe** can deadlock writers — mitigated by the drain goroutine (§3.6), unit-tested.
- **F7/F9 timing:** wired by flipping two flags at rebase; if they never land, the actions stay "not available yet".
- **Command names after F7/F9:** assumed `cajex attach <id>` and `cajex worktree merge <id>`; verify at rebase.

---

## 11. Package structure and debt repayment (2026-12-10)

**Status:** Implemented (debt-tui). This section is the current layout of `tui/`; where §3–§8 above or the page
ARCH docs (`workspace-pages`, `terminals-page`, `review-page`) name a file of the flat `package tui`, the file now lives
in the subpackage below. Behaviour is unchanged except where §11.3 says otherwise.

### 11.1 Packages (compiler-enforced boundaries)

Dependencies point downwards only; no package imports one listed above it.

| Package | Role | Holds |
| :--- | :--- | :--- |
| `tui` (root) | The window's frame and composition point | `Config`, `New`, `Model` (`frame.go` routes messages, keys and the mouse and puts the window together; `frame_actions.go` runs the actions) over `PagesDomain`, `RefreshCycleDomain`, `BottomLineDomain`, `AwayScreenVo` and `KeyScopeDomain`; the pop-ups, each an `IPopUp` that answers its keys and draws itself (at most one is open, `Model.popUp`): palette, project switcher, program picker, form, confirm, resume prompt, removal question, messages, key list, `RemoteSettingsPopUp`; `IWindowProxy`, `IRemoteProxy`, `IPage` and the optional page and pop-up interfaces (consumer side); window-level tests (`harness_test.go`) |
| `tui/client` | Infrastructure: the one Connect proxy | `DaemonProxy` — implements `IWindowProxy` (a refresh is `Overview`, then `ProjectDetails` of the current project), `IRemoteProxy`, `agents.IAgentProxy`, `review.IChangeProxy`, `terminals.IShellProxy`; maps wire → DTO, errors through `rpcerror.FromClient` |
| `tui/agents` | Agents page | `AgentsPage` (page, keys, mouse, view) coordinates `ShownAgentsDomain` (who is shown), `BoardTabsDomain`, `TileLayoutDomain` over `AgentTreeDomain` (where), `screen.LiveTerminalsDomain` (their terminals), `TileFocusDomain` and `LineCountsDomain`; `AgentTileVo` and `StripVo` draw themselves; `IAgentProxy` + mock |
| `tui/terminals` | Terminals page | `TerminalsPage` (page, keys, mouse, view), `TerminalTabsDomain`, `SplitLayoutVo`, `TabRowVo`, `PlaceChooserDomain`, `RenamePromptDomain`, `ShellDto`, `IShellProxy` + mock |
| `tui/review` | Review page | `ReviewPage` (page, keys, mouse, view) coordinates `ReviewTargetDomain` (what is reviewed, toolbar), `WorktreePickerDomain`, `FileListDomain`, `ChangesPaneDomain` (the right pane, over `OpenFileDomain`, cursor and search) and `ChangeReaderDomain` (asks the Daemon); settings, layout, document, rows, line, syntax, change DTOs, `IChangeProxy` + mock |
| `tui/screen` | Terminal screens | `TerminalScreenDomain` (x/vt wrapper, shared by agents and shells), `OutputStream`, input delivery, `ControlStringDomain`, `TerminalModesDomain`, `TextSelectionDomain`, `MouseSelectionDomain`, `LiveTerminalsDomain` (a page's screens, streams, sent sizes and who is typed into) |
| `tui/window` | The window's snapshot of the Daemon | project / agent / worktree / message DTOs, `WindowDomain`, `MergeOutcomeDto`, `ProgramOptionsVo` |
| `tui/page` | What the frame and the pages say to each other | messages (`StatusMsg`, `ActionDoneMsg`, `ActionFailedMsg`, `FrameActionMsg`, `PageSwitchMsg`, `TypingEndedMsg`, `MergeWorktreeMsg`, `SnapshotChangedMsg`), action ids, `KeyHintVo`, `TargetVo`, `HintPolicyVo` |
| `tui/canvas` | Drawing on a grid of terminal cells | colour tokens and styles, `RectVo` / `CursorPositionVo` / `DirectionVo`, stateless drawing functions (`Pane`, `PopUp`, `Centre`, `PlaceOver`, `PlaceAt`, `Fit`, `Spread`, `Gutter`, `RowText`, `OnBar`) |
| `tui/tuitest` | Test support only | key presses, `MessagesOf` / `MessagesNowOrLater` (a command that works is waited for, one that waits on a timer or a channel is not), golden files, clipboard and cell helpers |

### 11.2 Decisions

| # | Decision | Why |
| :--- | :--- | :--- |
| D1 | One `client.DaemonProxy` for the whole window; each consumer declares the capability interface it needs (`IWindowProxy`, `IAgentProxy`, `IChangeProxy`, `IShellProxy`) | naming rule "one external resource, one Proxy" + "interfaces on the consumer side, named by capability". The old `ShellProxy` folded into it; `IDaemonProxy` became `IWindowProxy` |
| D2 | `tui.New` stays the window's composition point and builds the proxy from `Config.HTTPClient` when none is injected | the acceptance tests drive the public entry point `tui.New(tui.Config{HTTPClient, BaseURL, …})`; `cmd/cajex/tui.go` stays a thin host |
| D3 | Drawing functions live in `tui/canvas`, not `internal/utilities/` | they meet the helper threshold (stateless, no domain data, technical) but are TUI-only and depend on lipgloss/ansi; keeping them with the colour tokens they use is the cohesive place. Recorded as an exception in `.claude/rules/architecture/go-package-by-feature.md` |
| D4 | Merge goes through `WorktreeService.MergeWorktree` (no `--remove`, default message) and the status line shows `merged <branch> into <base> as <12-char id>`, `conflict merging <branch> into <base>, nothing was merged: a, b, c +N more`, or `cannot merge <branch>: <Daemon's reason>` | every other Daemon call is Connect; shelling out to `cajex` and parsing its text was fragile. `Config.ExecutablePath`, `Home`, `MergeEnabled` and `ICajexCommandProxy` are gone. All status text is still sanitised (`TerminalTextSanitizer.SanitizeLine`) before it is drawn |
| D5 | Transport-error mapping lives once, in `internal/utilities/rpcerror` (`FromClient`, `ErrUnreachable`), next to the server-side kind↔code table; `tui/client` and `internal/infrastructure/daemonclient` both use it | two copies had drifted. A refusal comes back as a `domainerror.Error` of the kind the Daemon refused with, so attach still maps NotFound / FailedPrecondition to its own errors; `tui.ErrDaemonUnreachable` is the same sentinel |
| D6 | Input is never dropped silently and typing never waits for the Daemon: the emulator's reader appends to a pending buffer owned by the screen (up to 16 MiB) and one goroutine sends it in order in batches of up to 64 KiB; input that does not fit behind a stuck Daemon, and all input after it until the pending input drained, is counted and reported (`too much input is waiting for the daemon`), so the program never gets later input after a gap | the old `select { default: }` dropped input silently and one RPC per 4 KiB chunk made slow Daemons worse. A blocking queue was tried and rejected in review: x/vt's input pipe is synchronous and written from the update loop, so blocking the reader froze the whole window |
| D7 | A refused send is reported: `InputFailedMsg` → bottom line `<name> did not get <n> bytes of input: <reason>`; the input already waiting behind the failed batch is dropped with it and counted, typing goes on | errors were ignored. Dropping the queued tail keeps the program from receiving later input after a gap it does not know about; the count makes the loss visible |
| D8 | The sink is read when input is delivered: input still waiting when typing ends (ctrl+g right after a paste), or when its screen is closed (the stream is replaced after it ended), goes nowhere | the emulator's input pipe gives no way to tag bytes with the sink at the moment they were typed; these are the only remaining discards: one follows the Developer's own leave key, the other a terminal whose output stream already ended (its input would be refused) |
| D9 | The Start agent program line is split shell-style by `window.ProgramOptionsVo` (blanks, `'…'`, `"…"` with `\ " $ \`` escapes, backslash outside quotes, empty quotes = empty argument); an unclosed quote or a trailing backslash keeps the form open with the reason | `strings.Fields` could not express an argument with a space. No variables or globbing: the line is never run by a shell |
| D10 | Agents and Terminals share `screen.OutputStream`; a page recognises its own stream by identity (`p.streams[id] == msg.Stream`) instead of a generation counter | the two pages had copies of the pump / burst / generation logic |
| D11 | `PlaceholderPage`, `TileLayoutDomain.ZoomedAgentID` and `FileDocumentDomain.ChangeCount` were removed | dead code (used by tests only) |
| D12 | Review follow-ups: a closed screen drops its sink (an old screen's queued input never races a reconnected one), an empty program name (`"" --model x`) is refused instead of starting `claude`, a merge without an outcome says so, the tile title's branch is sanitised (`TileTitleVo.DisplayBranch`), and the page close capability is the named `IClosable` | findings of the independent review |

### 11.3 Testing notes

- Window-level behaviour stays in root tests through `harness_test.go`; each subpackage tests its own domains and page
  internals (e.g. `terminals.TestTerminalsPage_LateAnswers`, `screen.TestOutputStream`, `screen.TestTerminalScreenDomain_InputDelivery`).
- Commands that wait (ticks, open streams, `NextInputFailure`) are no longer lost by the harness: `tuitest.MessagesNowOrLater`
  hands their results to a channel that `harness.awaitLate` feeds back into the window.
- Negative "nothing was sent" checks use an ordering marker (send `z` afterwards and expect exactly `z`) instead of sleeps.
