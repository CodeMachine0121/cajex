# Terminals Split & Rename — Architecture Design

**Status:** Confirmed (owner, 2026-12-22)
**Source PRD:** `.sdd/2026-12-22-terminals-split-rename/PRD.md`
**Tech context:** Go · package-by-feature (`internal/shell`) · Connect-RPC over UDS · Bubble Tea TUI (`tui/terminals`)

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** the Daemon owns each project's Terminal tabs (which Terminals a tab holds and how it is split)
  and every Terminal's name, so splits, renames and "a Terminal of a split that ends goes away" hold with no window
  open and survive a Daemon restart; the TUI only draws a tab, keeps the focus and turns keys and clicks into calls.
- **Guiding principle:** one tree type per side, behind one domain each. `ShellTabsDomain` (Daemon) is the only code
  that changes a tab's tree; `SplitLayoutVo` (TUI) is the only code that turns a tree into rectangles. Every next
  layout requirement (ratios, moving a Terminal, tab names) is a change inside one of those two, never in the page or
  the use case flow.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `proto/cajex/shell/v1/shell.proto` (+ `gen/`) | **Modify** | `RenameShell` RPC; `OpenShellRequest.split_of`; `ListShellsResponse.tabs`; messages `ShellTab`, `ShellLayout`, `ShellSplit`, enum `SplitDirection` |
| `internal/shell` | **Modify / Add** | tabs domain + entity + repository interface; rename on `ShellDomain`; naming keeps a Developer's name; use case keeps tabs in step on open / split / close / exit / restore / project close |
| `internal/infrastructure/sqlite` | **Add** | `ShellTabRepository` (`AutoMigrate(&shell.ShellTab{})`) |
| `cmd/cajex/daemon.go` | **Modify** | inject `ShellTabRepository` into `NewShellUseCase` |
| `tui/client/daemon_proxy_shell.go` | **Modify** | map tabs, split and rename |
| `tui/terminals` | **Modify / Add** | tabs domain holds tabs + trees + focus per tab; `SplitLayoutVo` geometry; `RenamePromptDomain`; keys, mouse, view, hints; arriving no longer types |
| `tui/canvas` + `tui/agents/tile_layout.go` | **Modify** | move the "nearest rectangle in a direction" rule into `canvas` so both pages share it |
| `test/acceptance/` | **Add** | Daemon-level scenarios: split, rename, exit in a split, layout restore after restart |
| `.sdd/UL-MAP.md`, `docs/` key lists, `.sdd/2026-12-09-terminals-page/PRD.md` | **Modify** | superseded notes / new keys |
| frame key routing (`tui/key_scope.go`, `frame_input.go`) | **Not touched** | in navigation every non-global key already reaches the page; `[ ] v s n h j k l` are free there |
| Agents / Review pages, agent runtime, worktrees | **Not touched** | out of scope |
| Frame form (`tui/form.go`) | **Not touched** | rename uses an in-page prompt via the existing `IInputCapture` → `FocusPageInput` (PRD Assumption 2 updated) |

---

## 3. New Classes / Modules

### Daemon — `internal/shell`

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `SplitDirection` (`SplitSideBySide`, `SplitStacked`) | VO (string enum) | which way a Terminal is split | — | v / s scenarios |
| `ShellLayoutVo` | VO (recursive) | a tab's tree: a leaf names one shell (`ShellID`), a node has `Direction`, `First`, `Second` (and `Ratio`, fixed 0.5 now — see §6) | — | layout scenarios |
| `ShellTabsDomain` (`tabs_domain.go`) | Domain Model | the ordered tabs of one project and every change to them: `Place(shellID)` → new tab; `Split(ofShellID, newShellID, direction)` → the leaf becomes a node (old first, new second); `Remove(shellID)` → the sibling takes the parent's place, an empty tab disappears, returns the changed / removed tab; `IsAlone(shellID)`; `TabOf(shellID)`; `Keep(liveIDs)` → drops unknown leaves (restore), returns which tabs changed; `ToDtos()` | `ShellTab` | split, nest, exit-in-split, close tab, restore |
| `ShellTab` (entity, `entity.go`) | Entity | remembered tab: `ID`, `ProjectID`, `Position int`, `Layout ShellLayoutRecord \`gorm:"serializer:json"\``; `ShellLayoutRecord` is the plain recursive struct (code-first, typed, no hand-written SQL); `ToDomain` / domain `ToEntity` convert | — | restore scenarios |
| `IShellTabRepository` (`repository.go`) | Interface | `Save(tab)`, `Delete(tabID)`, `ListByProject(projectID)` (by `Position`), `DeleteByProject(projectID)` | sqlite `ShellTabRepository` | restore scenarios |
| `ShellSplitDto` / `RenameShellDto` / `ShellTabDto` (`dto.go`) | DTO | input of a split (`ShellID`, `Direction`) inside `OpenShellDto.SplitOf *ShellSplitDto`; rename input (`ShellID`, `Name`); a tab as callers see it (`TabID`, `Layout ShellLayoutVo`) | — | — |
| `ErrTerminalNameBlank` (`domain.go`) | sentinel (`InvalidArgument`, "a terminal name may not be blank") | — | — | blank name |
| `ErrSplitAmbiguous` (`InvalidArgument`) | sentinel | `split_of` together with a worktree / repository place | — | — |

### TUI — `tui/terminals`

| Name | Kind | Responsibility | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `SplitLayoutVo` (`split_layout.go`) | VO + methods | the TUI copy of a tab's tree; `Panes(area) []PaneVo` — rectangles for every leaf (a split tab gives each Terminal a 1-row name line on top and a 1-column divider between side-by-side halves; a single leaf has neither, as today); `CanSplit(shellID, direction, area)` — both halves keep ≥ 20 × 5 of screen; `ShellIDs()` | `canvas.RectVo` | layout, minimum size, names |
| `PaneVo` | VO | `ShellID`, `Rect` (the whole cell), `Screen` (the shell's screen area), `NameLine bool` | — | — |
| `TerminalTabsDomain` (reworked `terminal_tabs.go`) | Domain Model | tabs in Daemon order, each `TerminalTabVo{TabID, Layout}` + shells by id; current tab; **focused shell per tab** (kept when switching; falls back to the first leaf when it vanishes); `Apply(shells, tabs)`, `Move(step)` (stops at ends), `Select(tabID)`, `Current()`, `Focused()`, `Focus(shellID)`, `Neighbour(direction, area)`, `Remove(tabID)`, `Add(shell, tabID)`; a tab's label is its focused shell's `TabLabel()` | `SplitLayoutVo`, `canvas.Nearest` | switching, focus, names |
| `RenamePromptDomain` (`rename_prompt.go`) | Domain Model | the in-page prompt: a `textinput` filled with the current name; `Submit()` returns the trimmed name or `ErrTerminalNameBlank`-equivalent warning text; drawn with `canvas.Pane` like the place chooser, title "Rename terminal" | `textinput` | rename scenarios |
| `tabRowHitVo` (in `terminals_page_view.go`) | VO | the column spans of each tab, its `×` and `+ new terminal`, produced by the same code that draws the row so clicks and drawing never drift | — | click scenarios |

### Shared — `tui/canvas`

| Name | Kind | Responsibility | Satisfies |
| :--- | :--- | :--- | :--- |
| `Nearest(from RectVo, candidates []RectVo, direction DirectionVo) (int, bool)` (`geometry.go`) | pure function on rectangles | the existing Agents rule (overlap on the other axis first, then nearest, then top-left), lifted out of `TileLayoutDomain.Neighbour`, which now calls it | h/j/k/l scenarios |

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `ShellNamingDomain` | lowest free number per place | a Developer's name has `Number == 0`: it holds no number (`Choose` already ignores it since numbers start at 1); `Keep(place, 0, …)` returns `(0, rememberedName)` — the restore path passes the remembered name |
| `ShellDomain` | one shell's life | `Rename(name) error`: trims; blank → `ErrTerminalNameBlank`; exited → `ErrShellNotRunning`; sets `name`, `number = 0`. `ToEntity` / `Shell.ToDomain` unchanged in shape |
| `ShellUseCase.Open` | open in a place | with `SplitOf`: the place is the split shell's place (`ErrSplitAmbiguous` if a place was also given; `ErrShellNotFound` / `ErrShellNotRunning` for the split shell); after `start` succeeds, under the mutex: `tabs[project].Split(...)` or `.Place(...)`, then save the changed `ShellTab`. Returns the new `ShellDto` (its `TabID` set) |
| `ShellUseCase.Rename` (new) | — | `runningShell` → `domain.Rename` → `repository.Save(domain.ToEntity())` → `ShellDto` |
| `ShellUseCase.Close` | end one shell | also `tabs.Remove(shellID)`; save or delete the tab. Closing a whole tab = the TUI closing each of its shells (no new RPC; each close collapses the tree and the last one deletes the tab) |
| `ShellUseCase.run` (end by itself) | forget record, mark exited | in the same locked decision: when **not stopping** and the shell is **not alone** in its tab → remove it from the tab, save the tab, forget the record **and drop the shell from `shells` / `order`** (it behaves as closed); alone → as today (record forgotten, shell stays exited in its tab) |
| `ShellUseCase.ProjectOpened` | bring back Terminals | after the shells come back: load tabs, `Keep(restoredIDs)`, save changed / delete empty tabs; a restored shell in no tab (records from before this feature, or a lost tab) gets `Place` → its own tab, appended |
| `ShellUseCase.ProjectClosed` / `ProjectUnregistered` / `StopAll` | end / forget | tabs follow their shells: project close / unregister also `DeleteByProject` on tabs and drop the in-memory tabs; a Daemon stop keeps every tab record (like shells) |
| `ShellUseCase.List` / new `Tabs(projectID)` | list shells | `Tabs` returns `[]ShellTabDto` in order; an in-memory `map[projectID]*ShellTabsDomain` guarded by `u.mutex` |
| `ShellDto` | shell for callers | + `TabID` |
| `delivery.go` | RPC mapping | `RenameShell`; `split_of` → `SplitOf`; `ListShells` fills `tabs`; `SplitDirection` mapping; unknown direction → `InvalidArgument` |
| `tui/client` proxy | Daemon calls | `OpenShell(…, splitOf)`, `RenameShell`, `ListShells` → `(shells, tabs)` |
| `TerminalsPage` | page | `Show()` never begins typing (drop `arriving`); typing begins on `enter`, after `ctrl+t` open and after a split; streams / sizes for **every shell of the current tab** at its `PaneVo.Screen` size (other tabs' shells keep their last size); `handleShells` applies tabs; `TextCursor`, `currentPane` → pane of the typing / focused shell; `CapturesInput()` while the rename prompt is open |
| `terminals_page_keys.go` | keys | remove `tabSteps`; navigation keys: `[ ]` tab, `enter` type, `v` / `s` split (refuse with "no room to split this terminal" when `!CanSplit`), `n` rename (refuse "<name> has exited"), `h j k l` / arrows focus, `ctrl+t`, `ctrl+w` (close every shell of the current tab). Hints per PRD §5 |
| `terminals_page_mouse.go` | selection, wheel | press on the tab row → `tabRowHitVo` (tab → select + end typing; `×` → close tab; `+` → open chooser); press inside a pane → focus it (end typing if it was another shell) and start a selection in that pane; wheel goes to the pane under the pointer |
| `terminals_page_view.go` | draw | tab row from `tabRowHitVo`; area from `SplitLayoutVo.Panes`: name line (amber when focused, `TYPING · ctrl+g to leave` on the typing pane), muted divider `│`; rename prompt over the area |
| `TileLayoutDomain.Neighbour` (agents) | nearest tile | delegates to `canvas.Nearest` (behaviour unchanged; its tests stay) |

---

## 5. Component Relationships

```mermaid
flowchart TD
    Page[TerminalsPage keys/mouse/view] --> Tabs[TerminalTabsDomain]
    Tabs --> Split[SplitLayoutVo]
    Tabs --> Nearest[canvas.Nearest]
    Agents[TileLayoutDomain] --> Nearest
    Page --> Prompt[RenamePromptDomain]
    Page --> Proxy[tui/client shell proxy]
    Proxy -->|Connect-RPC| Delivery[shell delivery.go]
    Delivery --> UC[ShellUseCase]
    UC --> ShellD[ShellDomain + ShellNamingDomain]
    UC --> TabsD[ShellTabsDomain]
    UC --> ShellRepo[(IShellRepository)]
    UC --> TabRepo[(IShellTabRepository)]
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** resize the halves of a split (keys or mouse drag); then "move a Terminal to another
  tab" and "name a tab".
- **Where it lands:** `ShellLayoutVo` already carries `Ratio` (0.5 today, persisted); resizing = a `ShellTabsDomain.Resize`
  + one RPC + `SplitLayoutVo.Panes` honouring the ratio. Moving = `ShellTabsDomain.Remove` + `Split` across tabs. A tab
  name = a field on `ShellTab`.
- **How to add it:** add a method to `ShellTabsDomain`, expose it from the use case; the TUI picks it up through
  `ListShells.tabs` with no page logic change beyond the key.
- **Patterns applied & why:** a recursive value tree with one owner per side (Composite) because splits nest; the shared
  `canvas.Nearest` because "nearest in a direction" is the same rule on both pages.
- **Do not hardcode:** the minimum pane size (20 × 5) and the ratio (0.5) live as named constants next to the type that
  uses them.
- **Known debt / deferred:** the focus inside a tab is TUI-only (back to the first leaf after the window reopens);
  persist it on `ShellTab` if the owner asks.

---

## 7. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 Arriving on the page does not type | `TerminalsPage.Show` (no `arriving` typing) |
| US-01 Enter starts typing into the Focused Terminal | `terminals_page_keys` `enter` + `TerminalTabsDomain.Focused` |
| US-01 ctrl+g leaves typing | frame Leave Key → `TerminalsPage.StopTyping` (unchanged) |
| US-01 A new Terminal is typed into at once | `TerminalsPage.handleOpened` |
| US-01 An Exited Terminal cannot be typed into | `terminals_page_keys` `enter` guard |
| US-02 ] moves to the next tab | `TerminalTabsDomain.Move(+1)` |
| US-02 ] stops at the last tab / [ stops at the first tab | `TerminalTabsDomain.Move` clamp |
| US-02 While typing, ] goes to the shell | frame `FocusTyping` → forward (unchanged) |
| US-02 The old tab keys no longer switch tabs | `tabSteps` removed |
| US-02 A click on a tab makes it current | `tabRowHitVo` + `HandleMousePress` + `TerminalTabsDomain.Select` |
| US-02 A click on a tab's × closes that tab | `tabRowHitVo` + close every shell of the tab → `ShellUseCase.Close` / `ShellTabsDomain.Remove` |
| US-02 A click on + new terminal opens the place chooser | `tabRowHitVo` + `PlaceChooserDomain` |
| US-03 v splits side by side / s splits stacked | keys → `OpenShell(split_of)` → `ShellUseCase.Open` → `ShellTabsDomain.Split`; naming by `ShellNamingDomain`; typing in `handleOpened` |
| US-03 h and ← move the focus left / The focus stops at the edge | `TerminalTabsDomain.Neighbour` → `canvas.Nearest` over `SplitLayoutVo.Panes` |
| US-03 Splits nest | `ShellTabsDomain.Split` on a leaf inside a node |
| US-03 A split with no room is refused | `SplitLayoutVo.CanSplit` (20 × 5) |
| US-03 A click on a Terminal focuses it without typing | `HandleMousePress` + `TerminalTabsDomain.Focus` |
| US-03 ctrl+w closes the whole tab | keys → `Close` per shell → `ShellTabsDomain.Remove` |
| US-03 A Terminal of a split that ends goes away | `ShellUseCase.run` + `ShellTabsDomain.IsAlone` / `Remove` |
| US-03 The last Terminal of a tab that ends stays as exited | `ShellUseCase.run` (alone branch, unchanged behaviour) |
| US-03 The layout comes back after the window is reopened | Daemon `Tabs` via `ListShells.tabs` → `TerminalTabsDomain.Apply` |
| US-03 The layout comes back after a Daemon restart | `ShellTab` + `IShellTabRepository` + `ShellUseCase.ProjectOpened` + `ShellTabsDomain.Keep` |
| US-03 Names on a split tab | `SplitLayoutVo.Panes` name lines + tab label from focused shell |
| US-04 n renames the Focused Terminal | `RenamePromptDomain` → `RenameShell` → `ShellDomain.Rename` |
| US-04 A renamed Terminal gives its number back | `ShellDomain.Rename` (`number = 0`) + `ShellNamingDomain.Choose` |
| US-04 Two Terminals may share a name | `ShellDomain.Rename` (no uniqueness check) |
| US-04 A blank name is refused | `RenamePromptDomain.Submit` + `ErrTerminalNameBlank` in `ShellDomain.Rename` |
| US-04 esc cancels the rename | `RenamePromptDomain` |
| US-04 A Terminal Name is kept across a Daemon restart | `ShellNamingDomain.Keep(…, 0, …)` + `ShellUseCase.start` restore path |
| US-04 An Exited Terminal cannot be renamed | `terminals_page_keys` `n` guard + `ErrShellNotRunning` |

---

## 8. Risks & Open Decisions

- **Risks / trade-offs:** closing a tab is N close calls; a failure mid-way leaves a smaller tab, which the next list
  shows truthfully — acceptable for a Developer action. Dropping an exited split shell from memory means its last screen
  is gone; that is what the PRD asks for.
- **Concurrency:** every tab change happens under `ShellUseCase.mutex`, in the same critical section as the shell map
  change, so a list never sees a tab naming a shell that is not held (or vice versa). Repository writes for tabs follow
  the existing pattern for shells (local, short).
- **Open decisions (for implementation):** none blocking. The exact divider glyph and name-line style follow
  `canvas` styles already used by Agents tiles.

---

## 9. Implementation Notes (as built)

Accepted by main-agent after implementation; where these differ from §3–§4, these win.

1. `Shell` (proto) carries `tab_id` (field 10) so the TUI can place a Terminal opened without a split.
2. An unknown or unspecified split direction is refused with `ErrSplitDirectionUnknown` (`InvalidArgument`).
3. `SplitLayoutVo.CanSplit` also returns the new Terminal's screen size, which `OpenShell` is asked for.
4. The TUI applies a split locally (`TerminalTabsDomain.Add(shell, splitOf)`) with the Daemon's rule, so typing starts
   at once; the next list confirms it.
5. Every Terminal of every tab is sized to its own pane (not only the current tab's).
6. A listed shell that no tab names gets a tab of its own, both in the TUI and at Daemon restore (covers Remembered
   Terminals from before this feature).
7. A blank (or over-long) name keeps the rename prompt open with the warning.
8. Tabs load lazily per project and are dropped (memory first, then records) on project close or unregister; a Daemon
   stop writes nothing.
9. Review round 1: a Terminal kept for the next open (place look-up failed) keeps its tab record; names are capped at
   64 characters (`MaxTerminalNameLength`); the Daemon refuses a requested split size under 20 × 5 (the sibling half
   stays a window rule); a close answered "not found" counts as closed; a list requested before the latest open or
   rename is requested again instead of shown.
