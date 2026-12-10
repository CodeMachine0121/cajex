# Workspace Pages and the Agents Page — Architecture Design

**Status:** Confirmed (autonomous run)

> **Superseded in part (2026-12-10):** later changes: real text cursor, Option+1-3 and tab clicks (PR #13), Shift+Enter newline (PR #14), mouse wheel (PR #16), text selection (PR #19). The terminal emulator module is renamed from `charmbracelet/x/vt` to `charm.land/cvt` (PR #22, same API). Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Source PRD:** `.sdd/2026-12-09-workspace-pages/PRD.md` · **Look:** `design/*.png` (binding) · **Assumptions:** `BRIEF.md`
**Tech context:** Go 1.27 · Bubble Tea v2 (`charm.land/bubbletea/v2` v2.2.0) · Lip Gloss v2 · Bubbles v2 ·
`github.com/charmbracelet/x/vt` v0.1.2 · teatest v2 (pinned pseudo-version) · Connect-RPC over UDS.
**Builds on:** `.sdd/2026-12-09-tui/ARCH.md` (package `tui`, proxies, daemon-away screen, palette, forms) and
`.sdd/2026-12-09-guardrails/ARCH.md` (freeze, messages, rate-limit warning, queue). Everything below replaces the
three-column window; what is not mentioned keeps working as designed there.


> **Layout update (2026-12-10):** `tui/` was split into subpackages and merge now uses the `MergeWorktree` RPC. File
> names below refer to the old flat package; see `.sdd/2026-12-09-tui/ARCH.md` §11 for where each part lives now.

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** rebuild `tui.Model` into a **frame** (top bar, page area, bottom line, overlays, key routing) that
  hosts **pages** behind one `IPage` seam; implement the **Agents page** as tiles of live agent screens arranged by a pure
  `TileLayoutDomain`, with typing into an agent through its emulator, every agent resized to its tile, and the
  Terminals / Review pages as placeholders; make `cajex attach` recognise its leave key in every keyboard encoding.
- **Guiding principle:** **focus is data, routing is a pure function.** A `KeyScopeDomain` maps *(focus, key)* to exactly
  one target (agent, leave, page switch, global action, overlay, page key). No handler decides on its own whether a key
  is "for it", so a key can never fire in the wrong place, and the rule is table-tested without a terminal. Layout is the
  second pure function: *(agents, area, swaps, zoom)* → tiles + strip. The Bubble Tea code only applies their answers.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `tui/` | **Rewrite (same package)** | frame + pages; see §3. Old three-column view, rail, middle list, single preview, attach-from-window removed |
| `proto/cajex/project/v1/project.proto` + `gen/` | **Modify (additive)** | `Project.current_branch = 6` (US-09: root agent's branch). Regenerate with `go generate ./...` |
| `internal/project/` | **Modify** | `IRepositoryProxy.CurrentBranch`; `ProjectDto.CurrentBranch` filled in `List` / `Get` / `Open` / `Close` / `Register` (best effort: error → `""`); `ToProto` maps it; mock updated |
| `internal/infrastructure/git/repository_proxy.go` | **Modify** | `CurrentBranch(ctx, path)`: `git -C <path> symbolic-ref --short -q HEAD`; exit 1 (detached) → `""`, nil |
| `internal/attach/domain.go` (+ usecase) | **Modify** | `KeystrokeFilterDomain` becomes stateful and recognises ctrl+] in legacy / kitty CSI u / modifyOtherKeys forms, also split across reads (§3.9) |
| `internal/infrastructure/terminal/terminal_proxy.go` | **Modify** | `Restore` also writes the keyboard-mode reset `"\x1b[<99u\x1b[>4;0m"` before restoring termios (US-12) |
| `cmd/cajex/tui.go` | **Modify** | drop `AttachEnabled`; keep `MergeEnabled: true` |
| `.sdd/UL-MAP.md` | **Modified in the PRD commit** | Page, Current Project, Project Switcher, Agents Page, Agent Tile, Tile Layout, Overflow Strip, Zoom, Typing, Leave Key, Finished Tile, Key Hints |
| `test/acceptance/tui_test.go`, TUI parts of `test/acceptance/guardrails_test.go` | **Replace (ac-agent)** | they assert the removed three-column window (rail, middle list, preview, attach from window); superseded by this PRD. New file `test/acceptance/workspace_test.go`; attach scenarios added to `attach_test.go` |
| `internal/agent`, `internal/orchestrator`, `internal/worktree`, agent / worktree / orchestrator protos | **Not touched** | `SendInput`, `ResizeAgent`, `StreamOutput` (one stream per agent, many at once), `DiffWorktree`, messages and freeze RPCs already exist. No new endpoint; the parallel diff-content feature owns the worktree proto |
| Terminals / Review page content | **Not touched** | placeholders only (§3.6) |

---

## 3. New Classes / Modules (`tui/`)

### 3.1 Files

| File | Contents |
| :--- | :--- |
| `config.go` | `Config` (+ `CountsInterval` default 5 s, `Clock func() time.Time` default `time.Now`; `AttachEnabled` removed), `New` builds the frame and its pages |
| `dto.go` | DTOs (extended, §3.2) |
| `repository.go` | `IDaemonProxy` (extended), `ICajexCommandProxy` (`Merge` only), **`IPage`** (§3.5), `ErrDaemonUnreachable` |
| `repository_mock.go` | `MockDaemonProxy`, `MockCajexCommandProxy` updated (`m.Called` only) |
| `daemon_proxy.go` | Connect implementation (+ `SendInput`, `ResizeAgent`, `ChangeCounts`, new DTO fields) |
| `cajex_command_proxy.go` | `Merge` only |
| `domain.go` | `WindowDomain`: snapshot + **current project** (rail/middle selection removed) |
| `key_scope.go` | `FocusVo`, `KeyTargetVo`, `KeyScopeDomain` (§3.3) |
| `key_hints.go` | `KeyHintVo`, the hint catalogue per focus, bottom-line and `?` list builders (§3.4) |
| `layout.go` | `RectVo`, `TileAgentVo`, `TileVo`, `LayoutVo`, `TileLayoutDomain` (§3.7) |
| `screen.go` | `AgentScreenDomain` (replaces `preview.go`, §3.8) |
| `project_switcher.go` | `ProjectSwitcherDomain` (filter over projects + `+ Add project` row) |
| `palette.go` | catalogue updated (§3.10) |
| `form.go` | unchanged |
| `frame.go` | `Model` (Init / Update / View): refresh loop, routing, overlays, actions (replaces `delivery.go`) |
| `frame_view.go` | top bar, bottom line, overlays, messages panel, daemon-away screen (replaces `view.go`) |
| `agents_page.go` | `AgentsPage` (implements `IPage`): tiles, streams, typing, zoom, strip, resizes |
| `agents_page_view.go` | tile / strip rendering |
| `placeholder_page.go` | `PlaceholderPage` (implements `IPage`) — Terminals and Review until their features land |
| `styles.go` | colour tokens (unchanged values) + top-bar background slate `#1e293b`, page background untouched |
| `*_test.go` | unit tests per file (§7) |

### 3.2 DTO / proxy changes

```go
type ProjectDto struct { ProjectID, Name, RootPath string; Open bool; CurrentBranch string }      // + CurrentBranch
type AgentDto struct { ...; WorkingDirectory string; ExitedAtUnixMilli int64 }                    // + 2 fields
type WorktreeDto struct { WorktreeID, Branch, CheckoutPath string }                               // + CheckoutPath
type ChangeCountsVo struct { Added, Removed int }

type IDaemonProxy interface {
    Snapshot(ctx, repositoryPath string) (WindowSnapshotDto, error)   // unchanged contract
    RegisterProject, OpenProject, CloseProject, StartAgent, StopAgent, Freeze, Thaw, ListMessages,
    ClearRateLimitWarning, StreamOutput                                     // unchanged
    SendInput(ctx context.Context, agentID string, data []byte) error
    ResizeAgent(ctx context.Context, agentID string, columns, rows int) error
    // ChangeCounts totals each worktree's Changes (range All); a worktree that fails is left out (never an error for it alone).
    ChangeCounts(ctx context.Context, projectID string, worktreeIDs []string) (map[string]ChangeCountsVo, error)
}
type ICajexCommandProxy interface { Merge(ctx context.Context, worktreeID string) (MergeResultDto, error) }
```

`ChangeCounts` calls `ChangeService.ListChanges` (range All, whitespace counted) for every id at once (at most 4 in flight, one 2 s context
for all, so a slow worktree never starves the others) and keeps the response's `added_lines` / `removed_lines`: committed, uncommitted and new files, the totals the Review
page shows; `ErrDaemonUnreachable` mapping as today. Done in the TUI follow-up PR (BRIEF Assumption 2); a repeat look at an
unchanged worktree reuses the Daemon's change snapshot (#23), so the 5-second tick stays cheap. It lives in
`tui/client/daemon_proxy_change.go`.

`AgentDto.BranchAndCounts` is *not* on the DTO: the tile title is derived by `WindowDomain.TileTitle(agent)`
(`TileTitleVo{Branch string; Counts *ChangeCountsVo; Root bool}`): worktree whose `CheckoutPath == WorkingDirectory`
→ its branch + counts (counts nil until first fetched); `WorkingDirectory == project.RootPath` → `CurrentBranch`, no
counts; else no branch. Root = `ParentAgentID == ""`.

### 3.3 `KeyScopeDomain` (`key_scope.go`) — the routing rule

```go
type FocusVo int // FocusNavigate, FocusTyping, FocusStrip, FocusPalette, FocusProjectSwitcher, FocusForm, FocusKeyList, FocusMessages, FocusAway
type KeyTargetKind int // TargetNone, TargetForwardToAgent, TargetLeave, TargetPage, TargetGlobal, TargetOverlay, TargetPageKey
type KeyTargetVo struct { Kind KeyTargetKind; Page int /*1..3*/; Action string /*global action id*/ }

func (KeyScopeDomain) Resolve(focus FocusVo, key tea.KeyPressMsg) KeyTargetVo
func (KeyScopeDomain) IsLeaveKey(key tea.KeyPressMsg) bool
```

| Focus | alt+1/2/3 | ctrl+g / ctrl+] | ctrl+k ctrl+p ? q ctrl+c | anything else |
|---|---|---|---|---|
| Away | — | — | `q`, `ctrl+c` → Global quit; `r` → Global refresh | None |
| Typing | Page | **Leave** | ForwardToAgent (incl. ctrl+c, q) | ForwardToAgent |
| Palette / ProjectSwitcher / Form | Page (closes overlay) | Overlay | `ctrl+c` → Global quit; others → Overlay (so `q` types `q`) | Overlay |
| KeyList / Messages | Page (closes overlay) | Overlay | Global (`ctrl+k`, `ctrl+p` replace the overlay, `q` quits) | Overlay (esc / own key closes) |
| Navigate / Strip | Page | PageKey (no-op) | Global | PageKey |

- `IsLeaveKey`: `key.Code` is `'g'` or `']'` and `key.Mod &^ (ModCapsLock|ModNumLock|ModScrollLock) == ModCtrl`. Bubble
  Tea already decodes the plain control byte (`0x07`, `0x1d`), kitty CSI u (`ESC[103;5u`, `ESC[93;5u`, with event / lock
  sub-parameters) and modifyOtherKeys (`ESC[27;5;103~`, `ESC[27;5;93~`) into that shape; unit tests feed the Model
  `tea.KeyPressMsg` values, the AC feeds raw bytes (§7). If a decoding differs (e.g. `0x1d` arriving as ctrl+5), extend
  `IsLeaveKey` — the only place that knows the leave keys.
- Global action ids: `palette`, `projects`, `keys`, `quit`, `refresh`.

### 3.4 Key hints (`key_hints.go`)

`KeyHintVo{Key, Label string; Accent bool}`. `IPage.KeyHints()` gives the page's hints for its own state; the frame
appends the global ones (`ctrl+p projects · ctrl+k commands · alt+1-3 pages`). Exact strings (mock-ups):

- Agents page, running tile: `enter type · z zoom · d review changes · x stop · ←↑↓→ move` (+ `c clear warning` when the
  project carries a warning).
- Finished tile: `x close · d review changes · ←↑↓→ move`. Zoomed: `z restore · enter type · x stop`.
- No agents: `s start`. Strip highlighted: strip line right side `tab to cycle · enter to swap in`, bottom line
  `enter swap in · tab next · esc back`.
- Typing (frame-owned): `Every key goes to <name>. ctrl+g back to Cajex`.
- Project switcher: `enter choose · esc close` (+ global none). Palette: `enter run · esc close`. Form: `tab next field ·
  enter submit · esc cancel`. Key list / messages: `esc close`.
- `?` list: `IPage.HelpKeys()` (all page keys incl. `s start`, `f freeze project`, `F freeze all`, `v messages`,
  `tab strip`) + global (`ctrl+k commands`, `ctrl+p projects`, `alt+1-3 pages`, `? keys`, `q quit`).
- A feedback message (`✓`/`✗`/refusal, 5 s) is rendered first on the bottom line, then ` · ` and the hints.

### 3.5 `IPage` — the page seam (`repository.go`)

```go
type PageTargetVo struct{ WorktreeID, AgentID string } // why the page was opened (d → Review); zero = plain switch
type IPage interface {
    Title() string                                   // "Agents" / "Terminals" / "Review"
    Show(target PageTargetVo) tea.Cmd                // page becomes visible
    Hide() tea.Cmd                                   // page stops being visible (must end its typing)
    Update(msg tea.Msg) tea.Cmd                      // every non-key message (snapshot, window size, its own msgs)
    HandleKey(key tea.KeyPressMsg) tea.Cmd           // TargetPageKey and TargetForwardToAgent keys
    HandlePaste(text string) tea.Cmd                 // tea.PasteMsg while the page is typing
    Typing() (name string, typing bool)              // frame shows TYPING hints and routes keys
    StopTyping() tea.Cmd                             // leave key / page switch
    RunAction(id string) (tea.Cmd, bool)             // palette entries that act on the page's focus (stop, merge…)
    KeyHints() []KeyHintVo
    HelpKeys() []KeyHintVo
    View(width, height int) string                   // exactly width × height
}
```

Pages are built in `New` as `[]IPage{agents, NewPlaceholderPage("Terminals"), NewPlaceholderPage("Review")}`. The
terminals-page / review-page features replace one entry each; nothing else in the frame or the Agents page changes. Pages
communicate upwards only through messages the frame handles: `pageSwitchMsg{page int; target PageTargetVo}`,
`frameActionMsg{id string}` (freeze / thaw / messages / clear warning / start agent form), `statusMsg{text; level}`,
`typingEndedMsg{name, reason}`.

### 3.6 `PlaceholderPage`

`NewPlaceholderPage(title)`: `View` centres `<Title> is not available yet` (muted) in the area; no keys, no hints; other
methods no-ops.

### 3.7 `TileLayoutDomain` (`layout.go`) — pure

```go
type RectVo struct{ X, Y, Width, Height int }
type TileAgentVo struct{ AgentID string; CreatedAtUnixMilli int64 }
type TileVo struct{ AgentID string; Rect RectVo; Root bool }
type LayoutVo struct{ Tiles []TileVo; Strip []string; Zoomed bool }

func NewTileLayoutDomain() *TileLayoutDomain
func (d *TileLayoutDomain) Arrange(agents []TileAgentVo, ancestors map[string]string, area RectVo) LayoutVo
func (d *TileLayoutDomain) Swap(shownAgentID, stripAgentID string)   // records override; next Arrange applies it
func (d *TileLayoutDomain) ToggleZoom(agentID string)               // zoom on / off for that agent
func (d *TileLayoutDomain) Neighbour(layout LayoutVo, fromAgentID string, direction DirectionVo) (string, bool)
```

Rules (area = the page area; `MinWidth = 60`, `MinHeight = 12`):

1. **Tree:** `Arrange(agents []TileAgentVo, ancestors map[string]string, area RectVo)` — `agents` are the agents to
   place (current project, not closed); `ancestors` maps every known agent id of the project (closed ones included) to its
   parent id. An agent's parent is its closest ancestor that is in `agents`; none → it is a root. Roots in creation
   order; a group's members = the root's descendants in depth-first creation order.
2. **Zoom:** if zoomed agent is in the list → one tile = whole area, `Strip` empty, `Zoomed=true`; others hidden. If it is
   gone, zoom is cleared.
3. **Groups:** `k` roots; `shown = min(k, max(1, (area.Width+Gap)/(MinWidth+Gap)))` with `Gap = 1` (the mock-ups' blank
   column between tiles side by side); groups beyond `shown` go entirely to the strip. Group widths (`splitColumns`):
   `area.Width - Gap*(shown-1)` split evenly, the first ones +1, a `Gap` column after each but the last.
4. **Inside a group** (rect `g`, children `n`):
   - `n == 0` → root fills `g`.
   - **one group and `g.Width >= 2*MinWidth+Gap`** → `g.Width` split in two like group widths: root left, children
     region right after the gap, full height.
   - otherwise → root top `g.Height/2`, children region = bottom rest; if that region is `< MinHeight` rows, children go
     to the strip and the root fills `g`.
   - **Children region** (`w × h`): `rowsMax = h/MinHeight`; `cols = 2` if `w >= 2*MinWidth+Gap && n > rowsMax`, else 1;
     if `w < MinWidth` (several groups narrower than 60) → `cols = 1` anyway (a lone root rule only covers roots).
     `capacity = cols*rowsMax`; first `capacity` children get tiles, the rest go to the strip. Column `c` gets
     `ceil(placed/cols)` for the first column, the rest to the second (column-major, start order). Column widths split
     like group widths; rows of a column split `h/count` with the first `h%count` rows +1.
5. **Strip:** if any agent lands in the strip, re-run 3–4 with `area.Height-1` (the strip line is the last row of the
   area) and take that result's strip; strip order = group order, then start order.
6. **Swaps:** after placement, for each recorded `(shown, strip)` pair in order: if `shown` has a tile and `strip` is in
   the strip, exchange them (the strip agent takes the tile rect, the other takes the strip position). Pairs naming an
   agent not in the list are dropped.
7. **Neighbour:** candidates strictly in the direction (`right`: `t.X >= f.X+f.Width`, etc.); prefer candidates
   overlapping the focused tile on the other axis; then smallest gap; ties → smaller Y, then smaller X.

Sizes check (160×46 window → area 160×44): lone root 160×44 (inner 158×42); root + 1 child → root 80×44 (inner 78×42),
gap column 80, child 79×44 at x 81 (inner 77×42); root + 2 → children 79×22 (inner 77×20); root + 4 → strip, area 43
rows, `rowsMax = 3`; 260 wide + 4 children → root 130, right 129 ≥ 121 and 4 > 3 → 2 columns of 64.

### 3.8 `AgentScreenDomain` (`screen.go`)

One per agent of the current project that has (or had) a tile. Wraps a `vt.Emulator`.

- `NewAgentScreenDomain(agentID string, width, height int, sink func([]byte))`: starts the reply-drain goroutine
  `io.Copy(sinkWriter, emulator)`; the sink is held in an `atomic.Pointer`. `SetSink(fn)` / `SetSink(nil)` — nil discards.
  While the Developer types into this agent the sink sends the bytes with `SendInput` (2 s context, errors dropped);
  otherwise discarded (other clients — e.g. an attached terminal — answer the agent's terminal queries).
- `Write(data)`, `Resize(w, h)` (no-op when unchanged), `Size() (w, h)`.
- `SendKey(key tea.KeyPressMsg)` → `emulator.SendKey(uv.KeyPressEvent(key))` (x/vt encodes for the agent's current
  modes, e.g. application cursor keys); `Paste(text)` → `emulator.Paste(text)` (bracketed paste when the agent asked).
  The encoded bytes come out of the reply pipe → sink → `SendInput`, in order.
- `Lines(dimmed bool) []string`: the screen rows; not dimmed → `emulator.Render()` split by line (styles produced by the
  emulator from its cells, never raw agent bytes); dimmed → `emulator.String()` rows rendered in `text-muted`. Each line
  cut / padded to the width with `ansi.Truncate`.
- `Close()`.

### 3.9 `cajex attach` leave key (`internal/attach`)

`KeystrokeFilterDomain` becomes a pointer type with a `pending []byte`:

```go
func NewKeystrokeFilterDomain() *KeystrokeFilterDomain
// Filter returns what to forward and whether the leave key (ctrl+]) was seen. Bytes after the leave key are dropped.
func (k *KeystrokeFilterDomain) Filter(keystrokes []byte) ([]byte, bool)
```

- Input = `pending + keystrokes`. Scan left to right; a leave key is any of: byte `0x1d`; `ESC [ 93 [:alt…] [; mods
  [:event]] u` with `(mods-1) &^ (64|128) == 4` and event ≠ 3 (release); `ESC [ 27 ; mods ; 93 ~` with the same modifier
  rule. Everything else passes through byte for byte (so other kitty / modifyOtherKeys sequences reach the agent intact).
- If the input ends inside an **incomplete CSI sequence** (`ESC [` followed only by digits / `;` / `:`), those bytes are
  kept in `pending` and not forwarded yet; a lone trailing `ESC` is forwarded at once (so the escape key is never
  delayed). A release event of ctrl+] (event 3) is swallowed.
- `AttachUseCase` creates one filter per attach (it already owns the read loop); `TerminalProxy.Restore` writes
  `ESC[<99u` (pop every kitty keyboard flag) and `ESC[>4;0m` (modifyOtherKeys off) before restoring termios.

### 3.10 Frame (`frame.go`) — message flow

State: `WindowDomain`, `pages []IPage`, `current int`, `overlay` (palette / switcher / form / key list / messages /
none), `status`, `away`, size, refresh bookkeeping (unchanged from the old model).

- **Focus** = `FocusAway` if away; else the open overlay's focus; else `FocusTyping` if `page.Typing()`; else
  `FocusNavigate`. The strip highlight is the Agents page's own state (it interprets `tab` / `enter` / `esc`), so the
  frame never needs `FocusStrip`; the value exists in `FocusVo` only for the hint catalogue.
- `tea.KeyPressMsg` → `KeyScopeDomain.Resolve(focus, key)` → dispatch: Page → `current.Hide()` (+ close overlay),
  switch, `Show({})`; Leave → `page.StopTyping()`; Global → action; Overlay → overlay handler; PageKey /
  ForwardToAgent → `page.HandleKey`. `tea.PasteMsg` → typing page `HandlePaste`, overlay input, else ignored.
- **Refresh:** as before (1 s, 2 s when away), `Snapshot(currentProject.RootPath)` + `ListMessages` while the messages
  overlay is open. `snapshotMsg` → `WindowDomain.Apply` → forwarded to **every** page's `Update`. Away → typing stops
  (`StopTyping`).
- **Current project:** `WindowDomain.CurrentProject()`; default per BRIEF Assumption 4; kept by id; if it vanished →
  first project. Switching: `SetCurrentProject(id)` → immediate refresh; pages receive the next snapshot and rebuild.
  Choosing a closed project → `OpenProject` then switch.
- **Actions** (palette, keys, `frameActionMsg`): one `runAction(id)` as before. Catalogue: `add-project`,
  `switch-project` (ctrl+p), `close-project`, `start-agent` (`s`), `stop-agent` (`x`, page), `merge-worktree` (page:
  focused agent's worktree, `MergeEnabled`), `review-changes` (`d`, page), `freeze-project`/`thaw-project` (`f`),
  `freeze-all` (`F`), `thaw-all`, `show-messages` (`v`), `clear-warning` (`c`), `zoom` (`z`, page), `show-keys` (`?`),
  `refresh`, `quit`. Page-scoped ids go to `current.RunAction(id)`; refusals keep their old texts (`open the project
  first`, `select an agent first`).
- **Start agent** form: Folder = current project root, Program = `claude` (as before); starts a root agent.
- `View()`: `AltScreen = true`; away → daemon-away screen (unchanged texts); else top bar (1 line) + `page.View(width,
  height-2)` + bottom line, overlays composited centred over the page area.
- **Top bar:** left `cajex` (amber bold) `  <project> ▾` (bold) [` ‖ frozen` cyan]; then tabs: current tab amber
  background with dark text `" 1 Agents "`, others `" 2 Terminals "` muted; right: [`! rate limit hit (<n> refused) ·
  c clear` rose `  `] `● daemon · <n> running` cyan. Whole line slate background `#1e293b`. Running count =
  `WindowDomain.LiveAgentCount()` (starting/running/frozen of the current project).
- **Messages overlay:** box over the page area (inset 2 columns / 1 row), title `Messages · <project> · <count>`,
  rendering as in guardrails DESIGN §6 (newest visible, `No messages`). `v` or `esc` closes.

### 3.11 `AgentsPage` (`agents_page.go`)

State: `screens map[agentID]*AgentScreenDomain`, per-agent stream (`cancel`, `generation`, channel), `layout
*TileLayoutDomain`, `lastLayout LayoutVo`, `focusedID`, `stripIndex` (-1 none), `typingID`, `closed set`, `seenLive set`,
`openedAt` (`Config.Clock()` at `New`), `sentSize map[agentID][2]int`, `counts map[worktreeID]ChangeCountsVo`, size.

- **Which agents:** current project's agents, minus `closed`, minus exited agents that were never seen live and whose
  `ExitedAtUnixMilli < openedAt` (BRIEF Assumption 1). Project change → stop every stream, close every screen, clear
  focus / zoom / swaps / typing. `closed` and `seenLive` are keyed by agent id and kept for the window's lifetime, so a
  closed finished tile stays closed after switching away and back (PRD §4, BRIEF Assumption 1).
- **Names are inert:** every agent and project name drawn anywhere (tile titles, strip cards, switcher, top bar,
  messages header, status lines) goes through `TerminalTextSanitizer.SanitizeLine` first. The feedback message itself
  is sanitized once in `statusVo.render`, so every status (merge results with git file names, Daemon error texts)
  is inert whatever built it.
- **Streams:** one per shown-or-stripped agent (same pump / coalescing / generation pattern as the old preview, keyed by
  agent id: `screenOutputMsg{agentID, generation, data}`, `screenEndedMsg{agentID, generation}`). A live agent whose
  stream ended is reconnected on the next snapshot; an exited one is not (its replay already arrived).
- **Re-layout** after snapshot, window size, zoom, swap, close: `Arrange(...)` → for every tile: screen
  `Resize(inner)`; if the agent is not exited and `sentSize` differs → `ResizeAgent` command (errors ignored) and record.
  Focus kept by id; if gone → first tile; typing target gone or exited → `StopTyping` + `typingEndedMsg{name,"ended"}`
  → frame status `<name> ended`.
- **Keys (navigating):** arrows / `hjkl` → `Neighbour` (ignored while zoomed; also ends strip highlight); `enter` →
  strip highlighted ? `Swap(focused, strip[i])`, focus the swapped-in agent : start typing (refusals per BRIEF
  Assumption 5); `tab` → next strip card (wraps; no strip → no-op); `esc` → end strip highlight; `z` → `ToggleZoom`;
  `x` → exited ? close tile : `StopAgent`; `s`, `f`, `F`, `v`, `c` → `frameActionMsg`; `d` → worktree of focused agent
  ? `pageSwitchMsg{3, {WorktreeID, AgentID}}` : status `<name> has no worktree to review`.
- **Typing:** `typingID = focused`; screen `SetSink(sendInput)`; keys → `screen.SendKey`; paste → `screen.Paste`;
  `StopTyping` → `SetSink(nil)`, `typingID = ""`. `Hide()` calls `StopTyping`.
- **Counts:** a page-owned tick every `CountsInterval` → `ChangeCounts(current project, worktree ids of its shown agents)` →
  `countsMsg` → stored; first fetch right after the first snapshot with worktrees.
- **View:** each tile = Lip Gloss normal border (`┌─┐`), border colour amber when focused, slate otherwise; title drawn
  into the top border: ` ● name STATUS · branch  +a −r ` left (dot emerald for running, amber starting/queued, cyan
  frozen, `○` muted exited; status words `RUN` emerald, `START` amber, `QUEUE #n` amber, `FROZEN` cyan, `EXIT n` muted /
  rose when n≠0; branch muted; `+a` emerald, `−r` rose) and `root` (muted) or the amber `TYPING · ctrl+g to leave`
  badge right; bottom border right: `ZOOMED · <n> more agents · z to restore` (amber) when zoomed, `x close` when a
  focused finished tile. Queued agents' tiles show `waiting in the spawn queue (#n)` centred. Empty states per PRD §5.
  Strip line per PRD §5 (`○`/`●` cards, highlighted card amber).

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `tui.Model` (`delivery.go`/`view.go`) | three-column window | replaced by frame (§3.10); daemon-away screen texts, palette, forms and status logic reused |
| `WindowDomain` | rail / middle selection, `CanX` | keeps snapshot + `CurrentProject`, `SetCurrentProject`, `Projects`, `AgentsOfCurrent`, `LiveAgentCount`, `IsFrozen`, `Warning`, `TileTitle`, `CanStartAgent`; drops rail/middle/focus/row logic |
| `PreviewDomain` | single preview | becomes `AgentScreenDomain` (§3.8) |
| `PaletteDomain` | catalogue | catalogue per §3.10; filter / move unchanged |
| `DaemonProxy` | Connect client | + `SendInput`, `ResizeAgent`, `ChangeCounts`; maps `working_directory`, `exited_at_unix_milli`, `checkout_path`, `current_branch` |
| `CajexCommandProxy` | attach + merge | merge only |
| `ProjectUseCase` / `RepositoryProxy` / project proto | project listing | `current_branch` (§2) |
| `KeystrokeFilterDomain`, `AttachUseCase`, `TerminalProxy` | ctrl+] byte only | §3.9 |
| `cmd/cajex/tui.go` | wiring | drop `AttachEnabled` |

---

## 5. Component Relationships

```mermaid
flowchart TD
    Cmd[cmd/cajex/tui.go] --> New[tui.New]
    New --> Frame[Model frame]
    Frame --> Scope[KeyScopeDomain]
    Frame --> WS[WindowDomain]
    Frame --> Overlays[Palette / ProjectSwitcher / Form / key list / messages]
    Frame -->|IPage| Agents[AgentsPage]
    Frame -->|IPage| PH1[PlaceholderPage Terminals]
    Frame -->|IPage| PH2[PlaceholderPage Review]
    Agents --> Layout[TileLayoutDomain]
    Agents --> Screen[AgentScreenDomain x/vt]
    Frame --> DP[IDaemonProxy]
    Agents --> DP
    DP --> Daemon[(Daemon: Project / Agent / Worktree / Message services)]
    Attach[cajex attach] --> Filter[KeystrokeFilterDomain]
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirements:** the Terminals page (Developer shells), the Review page (opened by `d`), counts from
  "All changes", remembering layouts, mouse.
- **Where they land:** a new page = one type implementing `IPage`, swapped into the `pages` slice in `New`; it receives
  snapshots and its own messages through `Update`, typing through `HandleKey` / `Typing` / `StopTyping` (the frame's
  routing and leave keys work unchanged). `d` already sends `PageTargetVo{WorktreeID, AgentID}` to page 3. Counts:
  `DaemonProxy.ChangeCounts` only. New layout rules: `TileLayoutDomain` only (table tests).
- **Do not hardcode:** leave keys outside `KeyScopeDomain.IsLeaveKey`; key hint strings outside `key_hints.go`; tile
  minimum outside `layout.go`; colours outside `styles.go`.
- **Known debt:** polling (1 s / 5 s) instead of an event feed; no per-agent scrollback in tiles; last-writer-wins
  terminal size when several windows show one agent; counts are saved work only until diff-content lands.

---

## 7. Testing Notes

- **Unit (imple-agent):** `KeyScopeDomain` table over every focus × key class (incl. `q`/`a`/`ctrl+c` while typing,
  `a` while navigating → PageKey that the Agents page ignores, alt+1-3 everywhere, leave keys with lock modifiers);
  `TileLayoutDomain` table (every PRD US-04 / US-05 / US-07 case with exact rects, groups, strip re-run, swaps,
  neighbours, closed parents); `AgentScreenDomain` (write → lines, `\x1b[c` does not block, `SendKey` reaches the sink in
  order, nil sink discards); `ProjectSwitcherDomain`; `WindowDomain` (current project default / kept / fallback,
  running count, tile title); `KeystrokeFilterDomain` (each encoding, split CSI, lone ESC, release event, other CSI
  passthrough); `RepositoryProxy.CurrentBranch` (temp repo, detached HEAD → ""); `ProjectUseCase` with mock; frame /
  page `Update` tests with `MockDaemonProxy` asserting `View()` and mock calls (`SendInput`, `ResizeAgent`).
- **Acceptance (ac-agent), `test/acceptance/workspace_test.go`:**
  - Real daemon from the harness, fake agents (shell scripts on `PATH`, never real `claude`); hierarchy through the
    orchestrator's `SpawnAgent` with the root's Agent Token (see `orchestrator_test.go` helpers: fake claude records its
    token).
  - Drive `tui.New(tui.Config{HTTPClient: d.HTTPClient, BaseURL: d.BaseURL, SocketPath, Home, ExecutablePath,
    MergeEnabled, RefreshInterval: 200ms, RetryInterval: 200ms, CountsInterval: 300ms})` with
    `teatest.NewTestModel(t, m, teatest.WithInitialTermSize(160, 46))`; read the screen through a `vt.NewEmulator(160,
    46)` fed from `tm.Output()` (reply reader drained), polling up to 5 s. Window resize: `tm.Send(tea.WindowSizeMsg{…})`.
  - **Leave keys in raw encodings:** run the model with `tea.NewProgram(m, tea.WithInput(pipeReader),
    tea.WithOutput(screenWriter), tea.WithWindowSize(160, 46), tea.WithoutSignals())` and write the raw bytes
    (`"\x07"`, `"\x1b[103;5u"`, `"\x1b[27;5;103~"`, `"\x1d"`, `"\x1b[93;5u"`, `"\x1b[27;5;93~"`) to the pipe.
  - **Agent sees its size:** a fake agent that prints `stty size` on start, on `SIGWINCH` (`trap … WINCH`) and when it
    reads a line `size`; assert e.g. `42 158` in its tile.
  - **Agent receives keys:** a fake agent that echoes each input line (`got:<line>`); for "did not receive the leave
    key" use a raw-mode fake (`stty raw -echo` + `od`) and assert no `07`/`1d`/`1b` byte was printed.
  - Counts: a sub-agent's worktree with a committed file of 42 lines (saved work).
  - Attach (US-12) in `attach_test.go` with the existing `StartCLIInPTY` / `PTYSession`: write each encoding, assert the
    `detached from agent` note and the agent still running; split write; output contains `\x1b[<99u`.

---

## 8. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 The window opens on the Agents page | `New` (page 0), top bar view, `LiveAgentCount` |
| US-01 alt+2 and alt+3 show pages that are not available yet | `KeyScopeDomain` (Page), `PlaceholderPage` |
| US-01 The running count counts only the current project's live agents | `WindowDomain.LiveAgentCount` |
| US-02 A key that belongs elsewhere does nothing on the Agents page | `KeyScopeDomain` → PageKey; `AgentsPage.HandleKey` ignores `a` |
| US-02 Adding a project is offered from the command palette | palette `add-project` → form |
| US-02 While typing, the window's keys go to the agent | `KeyScopeDomain` (Typing → Forward), `AgentScreenDomain.SendKey` → `SendInput` |
| US-02 Page keys still work while typing | `KeyScopeDomain` (Typing → Page), `IPage.Hide` / `StopTyping` |
| US-02 The full key list of the current page | `show-keys` overlay, `IPage.HelpKeys` + global hints |
| US-02 The bottom line follows the focus | `key_hints.go`, frame bottom line |
| US-03 Only the current project's agents have tiles | `WindowDomain.AgentsOfCurrent`, `AgentsPage` |
| US-03 Switching project from the project switcher | `ProjectSwitcherDomain`, `SetCurrentProject` |
| US-03 Choosing a closed project opens it | switcher → `OpenProject` then switch |
| US-03 A project without agents | `AgentsPage` empty state |
| US-03 Adding a project from the project switcher | switcher `+ Add project` row → form |
| US-04 A single root agent fills the page | `TileLayoutDomain` rule 4 (`n == 0`) |
| US-04 A root agent and the two agents it started | rule 4 (side by side, stacked children) |
| US-04 A newly started agent appears by itself | refresh → `Arrange` → new stream |
| US-04 Agents that do not fit wait in the strip | rules 4–5, strip view |
| US-04 A wide right half uses two columns | rule 4 (`cols = 2`) |
| US-04 Two root agents form two groups side by side | rule 3–4 (top/bottom inside groups) |
| US-04 Swapping an agent in from the strip | `tab` / `enter`, `TileLayoutDomain.Swap` rule 6 |
| US-05 Zooming the focused tile | `ToggleZoom` rule 2, zoom border text |
| US-05 Restoring the layout | `ToggleZoom`, focus kept by id |
| US-06 Starting to type into an agent | `AgentsPage` typing, TYPING badge, frame typing hint |
| US-06 Leaving with ctrl+g | `KeyScopeDomain.IsLeaveKey` → `StopTyping` |
| US-06 Leaving works in every keyboard encoding | Bubble Tea decoding + `IsLeaveKey` (AC with raw bytes) |
| US-06 The agent ends while the Developer is typing | snapshot / stream end → `typingEndedMsg` → `<name> ended` |
| US-06 Typing into an agent that has ended is refused | `AgentsPage` enter refusal `<name> has ended` |
| US-07 A single agent gets the whole page's size | layout + `ResizeAgent` to inner size |
| US-07 Agents side by side get half the width | same |
| US-07 A zoomed agent gets the zoomed size and gets its tile size back | `ToggleZoom` → re-layout → `ResizeAgent` |
| US-07 Resizing the window resizes the agents | `tea.WindowSizeMsg` → re-layout → `ResizeAgent` |
| US-08 An agent that ends with code 0 keeps its tile | `AgentsPage` keeps exited agents, dimmed `Lines(true)`, title `EXIT 0` |
| US-08 A failing exit code is shown in rose | tile title style |
| US-08 Closing a finished tile | `x` on exited → `closed` set → re-layout |
| US-08 Stopping a running agent first | `x` on running → `StopAgent` |
| US-09 An agent working in a worktree | `WindowDomain.TileTitle`, `ChangeCounts` |
| US-09 A root agent working in the project folder | `TileTitle` + `Project.current_branch` (`RepositoryProxy.CurrentBranch`) |
| US-10 Starting a new root agent | `s` → `frameActionMsg` → start form → `StartAgent` |
| US-10 Starting an agent in a closed project is refused | `WindowDomain.CanStartAgent` |
| US-10 Reviewing an agent's worktree | `d` → `pageSwitchMsg{3}` → Review placeholder |
| US-10 Reviewing an agent without a worktree | `d` refusal text |
| US-11 Opening the window without a Daemon | frame away screen (unchanged texts) |
| US-11 The window recovers when the Daemon starts | refresh retry |
| US-11 The Daemon stops while the window is in use | refresh failure → away, typing stopped |
| US-11 Freezing the current project | `f` → `freeze-project` / `thaw-project`; top bar `‖ frozen`, `FROZEN` status |
| US-11 Freezing all projects | `F` → `freeze-all` |
| US-11 Viewing the project's messages | `v` → messages overlay |
| US-11 A rate-limit warning shows and can be cleared | top bar warning, `c` → `clear-warning` |
| US-11 A queued agent | status word `QUEUE #n` on tile / strip card |
| US-12 ctrl+] leaves attach in every keyboard encoding | `KeystrokeFilterDomain` (§3.9) |
| US-12 The leave key arriving in two parts still leaves | `KeystrokeFilterDomain.pending` |
| US-12 The terminal's keyboard mode is reset on leaving | `TerminalProxy.Restore` reset bytes |
| US-12 Other keys still reach the agent | filter passthrough |

---

## 9. Risks & Open Decisions

- **Bubble Tea decoding of `0x1d`** might surface as ctrl+5 or ctrl+]; `IsLeaveKey` absorbs either once the AC shows
  which. Same for kitty lock modifiers.
- **x/vt `SendKey`** supports legacy encodings only (the agent's own kitty requests are not honoured inside the window):
  acceptable — Claude Code accepts legacy keys.
- **Several streams at once:** h2c multiplexes them over the socket; ~10 streams are fine.
- **Old acceptance tests** of the three-column window are removed by design (see §2); the guardrail daemon-side
  scenarios in `guardrails_test.go` stay.
