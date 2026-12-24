# Agent Switcher — Architecture Design

**Status:** Confirmed
**Source PRD:** `.sdd/2026-12-24-agent-switcher/PRD.md`
**Tech context:** Terminal UI (`tui/`), Bubble Tea v2; no change to the Daemon, the protocol or the store

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** list the window's agents as a tree in a pop-up and bring the chosen one into the focused tile.
- **Guiding principle:** the Agents Page owns *which agents are shown* and *how to go to one*; every way to go to an agent
  (Agent Switcher, messages, later ones) passes a `TargetVo` and knows nothing of tiles, swaps or zoom.

---

## 2. Approach Decision

Both ends lead to the same design for the pop-up: a further `IPopUp` like the Project Switcher. One real choice remained,
who tells that the Developer stopped an agent:

| | Lowest cost | Best practice |
| :--- | :--- | :--- |
| **Approach** | The window remembers the agents it was asked to stop | The Daemon records who stopped an agent |
| **Touches** | `tui/agents` | proto, store migration, agent use cases, clients |
| **Costs** | Forgotten when the window closes; then the tile does not come back, which the owner accepts | Protocol change on a sensitive path for a fact only this window needs |

- **Chosen:** Lowest cost. The rule is about this window's Developer, so the fact belongs to the window, next to
  `closedTiles` and `seenLive`.
- **Signal that the debt is due:** a second client has to know who stopped an agent.

---

## 3. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `tui/agent_switcher.go` | **Add** | the pop-up |
| `tui/agents` | **Modify** | no strip, tree with depth, going to an agent, which agents are open, tile of a stopped agent |
| `tui` (key scope, hints, palette, frame, pages, bottom line) | **Modify** | key, action, hints, the pause after an interrupted typing |
| `tui/agents/strip.go` | **Delete** | replaced |
| `docs/tui.md`, `docs/progress.md`, `.sdd/UL-MAP.md` | **Modify** | keys, terms, status row |
| `proto/`, `internal/`, `cmd/`, store | **Not touched** | `ExitReason` `stopped` is already sent |
| Terminals and Review pages | **Not touched** | their keys stay |

---

## 4. New Classes / Modules

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `AgentSwitcherDomain` (`tui/agent_switcher.go`) | Pop-up (`IPopUp`, `IPopUpPaste`, `IPopUpFollower`) | Filters, highlights and draws the choices, and hands back the chosen agent. Scrolls so that the highlight is visible | a function giving the choices, a function going to an agent | US-01, 02, 03 |
| `AgentChoiceDto` (`tui/window/dto.go`) | DTO | One listed agent: agent, Board, `Depth` in its Board's tree, `StartedBy` (name, only when the starter is on another Board), whether it is focused, whether it has a tile | — | US-02 |

The choices arrive in display order with their depth; the pop-up derives the branch lines from the depths of the rows it
draws, so a filtered list needs no second tree.

---

## 5. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `AgentTreeDomain` | groups agents for the tiles | also gives its agents in display order with their depth; the same "closest ancestor among these" rule serves tiles and list |
| `ShownAgentsDomain` | which agents are shown | one predicate "is open" used by the tiles and by the choices of all Boards; an agent whose exit reason is `stopped` is open only when this window's Developer stopped it; remembers those |
| `TileLayoutDomain` / `LayoutVo` | places tiles, strip, zoom | `Strip` becomes `Waiting`; no row is taken from the tiles; one method brings an agent in for the focused one, also while zoomed. |
| `TileSeatingDomain` (new) | — | decides who has which tile of the layout the tree gives. It remembers the agents the Developer went to by the place of their tile, one for each place at most; the focused agent takes the tile at its last place when it would have to wait, which is not remembered |
| `TileFocusDomain` | focused tile and strip card | the card and everything about it go |
| `AgentsPage` | the page | `Show(TargetVo)` goes to an agent by the rule of US-04; gives the choices; `x` remembers the stop when it is asked for and forgets it when the stop fails (else a refresh that arrives before the answer would close the tile); no `tab`, no strip |
| `KeyScopeDomain` | key → target | `FocusStrip` goes, `FocusAgentSwitcher` comes; `alt+0`, and `º` with `macOptionKeys`, is a global action in `FocusNavigate` only; elsewhere it is an ordinary key of that focus. `FocusPagePopUp` is a page that shows a pop-up of its own: the older global keys go on working there, as the workspace pages specify |
| `GlobalHints`, `HelpGlobalHints` | bottom line, key list | `alt+0 agents` / `opt+0 agents` |
| `Model` (`tui/frame.go`) | the frame | holds keys back after the focused tile closed by itself, until one second without a key; uses `cfg.Clock`. The page begins the pause (`page.KeyPauseDomain`) inside the refresh that closes the tile: a message would arrive one step later, and a key in between would reach the next agent. The removal question uses the same type with an instance of its own |
| Command Palette | actions by name | "Switch agent" |
| `IBoardOwner`, `PagesDomain` | the frame's way to the Agents Page | also gives the choices |

---

## 6. Component Relationships

```mermaid
flowchart TD
    Key[alt+0 / Command Palette] --> Frame[Model.runAction]
    Frame --> Switcher[AgentSwitcherDomain]
    Switcher -- choices --> Pages[PagesDomain] --> Page[AgentsPage]
    Page --> Shown[ShownAgentsDomain] --> Tree[AgentTreeDomain]
    Switcher -- chosen agent --> Target[TargetVo]
    Messages[Messages pop-up] --> Target
    Target --> Page
    Page --> Layout[TileLayoutDomain] --> Tree
```

---

## 7. External Interface

Everything is seen in the Terminal UI (`cajex tui`), driven by keys.

| Scenario | Entry point | Input | Visible outcome |
| :--- | :--- | :--- | :--- |
| Open while navigating | any page | `alt+0` (ESC `0` or kitty `CSI 48;3u`) | pop-up with the title `Agents`, placeholder `find an agent`, highlight mark `▌` on the focused agent |
| Mac terminal | any page, on macOS only | `º` | the same |
| Typing goes on | Agents Page, typing | `alt+0` | no pop-up; the agent receives ESC `0` |
| Another pop-up is open | Command Palette | `alt+0` | the palette stays |
| Open from the Command Palette | `ctrl+k` | `Switch agent`, enter | the same pop-up |
| Rows | pop-up | — | Board name on a line of its own (muted); per agent the branch (`├ `, `└ `, `│ `; none at the top level), `●` (`○` once ended), name, `by <name>`; at the right `current` or `on screen`, then the status word (`RUN`, `EXIT 3`, …) |
| Keys | pop-up | `↑` `↓` / `enter` / `esc` / text | highlight / go to agent and close / close / filter |
| No agents, nothing matches | pop-up | — | `No agents` / `No matching agents` |
| Hints in the pop-up | bottom line | — | `↑↓ select · enter go to agent · esc close` |
| Hint while navigating | bottom line, `?` | — | `alt+0 agents` (`opt+0 agents` on a Mac) |
| Go to an agent | pop-up, messages | enter | Agents Page, the agent's Board tab, the agent's tile with the focused (amber) frame; `ZOOMED` stays when it was there |
| No strip | Agents Page | — | tiles end directly above the bottom line; no `+N more`; `tab` does nothing |
| Stopped by an agent | `cajex_stop_agent`, `cajex agent stop` | — | the tile closes within a refresh |
| Stopped with `x` | Agents Page | `x` | the tile stays with `○ <name> EXIT …`; `x` again closes it |
| Interrupted typing | Agents Page, typing | the agent is stopped by another | the tile closes, the bottom line says that the agent ended; keys do nothing until 1 s without a key |
| Focused tile closed while navigating | Agents Page | the focused agent is stopped by another | the tile closes, another one is focused; keys do nothing until 1 s without a key |

---

## 8. Extensibility & Handoff Notes

- **Most likely next requirement:** another way to go to an agent (a click on a Quiet Notice, a link in the Review page),
  or acting on the highlighted agent in the pop-up.
- **Where it lands:** `TargetVo` + `AgentsPage.Show`; a key in `AgentSwitcherDomain.HandleKey`.
- **Do not hardcode:** the depth of the tree (Max Spawn Depth is a setting).
- **Known debt / deferred:** who stopped an agent is known to the window only, see section 2.

---

## 9. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| Open while navigating · What a Mac terminal types for Option+0 · Typing goes on · Open after leaving the typing · Another pop-up is open | `KeyScopeDomain` |
| Open from another page · Close without choosing · No agents | `Model.runAction`, `AgentSwitcherDomain` |
| Open from the Command Palette | Command Palette catalogue |
| Agents are listed under the agent that started them · The starter is no longer listed | `AgentTreeDomain`, `AgentSwitcherDomain` |
| The shown Board comes first · The starter works on another Board · Where an agent is now | `ShownAgentsDomain`, `AgentChoiceDto` |
| More agents than rows · The team changes while the list is open | `AgentSwitcherDomain` |
| Filter by name · The highlight skips agents that are only there for context · Filter by Board · Nothing matches | `AgentSwitcherDomain` |
| The agent has no tile · The agent has a tile · A tile is zoomed | `TileLayoutDomain`, `AgentsPage.Show` |
| The agent is on another Board · Typing starts only when asked · Going to an agent from the messages follows the same rule | `AgentsPage.Show`, `TargetVo` |
| Agents without a tile are not listed below the tiles · tab does not switch any more | `AgentsPage`, `TileLayoutDomain` |
| The key is shown | `KeyScopeDomain` hints |
| An agent stops its Sub-agent · The Developer stops an agent with x · Closing the tile of an agent the Developer stopped · An agent ends by itself | `ShownAgentsDomain`, `AgentsPage` |
| A pop-up of the page is open | key scope, `IPage` |
| The agent that was replaced is stopped · A new agent starts while there is no room | `TileLayoutDomain` |
| The Board of a focused finished agent is closed from elsewhere | `AgentsPage`, `KeyPauseDomain` |
| The agent being typed into is stopped by another agent · Keys work again after a pause · The focused agent is stopped by another agent while the Developer navigates | `Model`, `KeyPauseDomain` |
| The stopped agent was zoomed | `TileLayoutDomain` |

---

## 10. Risks & Open Decisions

- **Risk:** hints are cut by the window's width; `alt+0 agents` has to be visible at 80 columns while navigating.
- **Risk:** `º` can still be typed into agents, because the key counts only while navigating.
- **Open decisions (for implementation):** none.
