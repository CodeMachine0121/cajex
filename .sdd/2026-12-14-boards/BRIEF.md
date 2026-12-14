# Feature Brief — Boards

Agreed with the owner on 2026-12-14. Tier 2.

## Problem & Goal

The owner runs one feature as a team of agents (spec, implement, acceptance tests, review). When several features run
in parallel in one Project, the Agents Page shows every team side by side; teams that do not fit are flattened into the
strip as loose agent cards, so the owner cannot tell which agent belongs to which feature and does not know where to
look.

Goal: a **Board** is a named group of agents inside a Project — one per feature or piece of work. The agent the owner
talks to opens a Board for each feature and starts that feature's team on it. The Agents Page shows one tab per Board;
inside a tab, only that Board's agents are shown, arranged the way agents are arranged today.

## Terminology

- **Board** is the term (shown to the owner as "board"). Not "workspace": **Agent Workspace** already means where a
  spawned agent works (its own worktree, a shared worktree, or the Project Folder), and "workspace" alone is ruled out
  to avoid confusion. Not "feature" either: Boards also hold bug fixes and clean-up work.

## Requirements

1. **Boards outlive the window.** A Board belongs to one Project and has a name no other Board of that Project uses.
   Every way of looking at Cajex (the window, the command line, later the phone) sees the same Boards, and closing and
   reopening the window loses nothing.
2. **Every agent is on exactly one Board.** ~~Each Project always has a Board called **Main**, which cannot be closed.
   Agents that already exist, and agents started without a Board, are on Main.~~ Amended 2026-12-14 (see Amendments):
   Boards are flat; there is no Main Board.
3. **An agent starting a teammate can name the Board; otherwise the teammate joins the starter's Board.** Naming a
   Board that does not exist yet opens it. So the agent the owner talks to names the Board once when it starts a
   feature's lead, and the lead's teammates land on the same Board without doing anything.
4. **The owner can open a Board** from the window (and the command line) and start agents on it. An agent the owner
   starts from the Agents Page goes on the Board being shown.
5. **One tab per Board** on the Agents Page, in a row under the top bar, in the order the Boards were opened (Main
   first). Choosing a tab shows only that Board's agents, arranged exactly as agents are arranged today. Each tab shows:
   - the Board's name and how many of its agents are still alive;
   - a warning colour when any of its agents is frozen or ended with a failure;
   - **✓** once every agent of the Board has ended (the Board stays until it is closed).
6. **Getting around:** `[` and `]` go to the previous / next Board; clicking a tab chooses it; the command palette
   (`ctrl+k`) offers "Go to board", searchable by name. Going to an agent from anywhere (a message, a notification, a
   link from another page) also switches to the Board that agent is on.
7. **Closing a Board** asks the owner to confirm, then stops every agent still alive on it, then removes the Board.
   Main cannot be closed.
8. **Agents tidy up their own Board.** The usual end of a feature: the team pushes, the pull request is merged, then
   the owner asks the lead agent to clean up its agents and worktrees; the lead closes its Board as part of that.
   An agent may close a Board only when every agent on it is one it started (directly or through its teammates);
   otherwise it is refused, as any other action on agents it did not start.
9. **A Board only groups; it grants nothing.** Being on the same Board gives an agent no extra power over another.
   Who may stop or message whom is exactly as today.
10. **A Board is not tied to a worktree or branch.** One Board may hold agents working in several worktrees, in
    several repositories of the Project, or in the Project Folder.
11. **The team run book changes with it:** leads start their team on a Board named after the feature, and the
    wind-down closes that Board after the agents are stopped and the worktrees removed.

## Out of Scope

- The phone app. It must be able to follow later (Boards and each agent's Board are available to every client), but
  it shows nothing new in this feature.
- Moving an agent from one Board to another.
- Renaming a Board.
- Showing that an agent is waiting for the owner's answer: Cajex does not know that today (it only knows starting,
  running, queued, frozen, ended). The tab summary uses what Cajex knows; an "awaiting your answer" signal is a
  follow-up.

## Assumptions

- Board names follow the same rules as a Project's display name (no `/` or `\`, not `.` or `..`), surrounding spaces
  are dropped, and two names that differ only in upper/lower case are the same name.
- Closing a Board whose agents have all ended stops nothing; it still asks for the usual confirmation in the window.
- When the Board being shown is closed elsewhere, the page shows the Board to its right, else the one to its left
  (the same rule as Terminal tabs).
- The tab row takes one line of the Agents Page; the window's top bar and bottom line are unchanged.
- The limit of live agents and the spawn queue stay per Project, not per Board.

Added by main-agent during `/prd` and `/architecture` (autonomous run, 2026-12-14):

- "Still alive" counts Live Agents (starting, running, frozen); a queued agent is not counted but is not ended either.
- "Ended with a failure" means: ended by itself with an Exit Code other than 0, could not be started, or was
  cut off when the Daemon crashed (main's session resume, merged meanwhile, tells a crash from a clean Daemon stop;
  an agent ended by a clean stop is resumable, so it is not a failure). An agent of a closed Board is never resumable. An agent the Developer (or an agent) stopped is not a failure.
- ✓ needs at least one agent: a Board just opened, with no agents, shows `0`, not ✓.
- Closing a Board also takes its queued agents out of the Spawn Queue.
- When an agent closes the Board it is itself on (the lead at wind-down), its teammates are stopped first and the
  closer is stopped last, after it has been answered. The run book therefore makes closing the Board the lead's very
  last action, after `cajex_report_result`. The agent that started the lead may close the lead's Board instead.
- "Every agent on it is one it started" is checked against every agent ever on the Board, ended ones included, using
  the existing Agent Subtree rule and its refusal message.
- The agents of a closed Board keep their record (log, `cajex agent list`) with the Board's name; the Agents Page no
  longer shows them.
- Only the Developer opens a Board directly. An agent opens one only by naming it when it starts a teammate.
- Opening a Board whose name is taken is refused ("board name already taken"); naming an existing Board when starting
  an agent joins it. A blank name when starting an agent means "no Board named".
- The command line closes a Board without asking; the window asks to confirm.
- When the tabs do not fit on one line, the row scrolls to keep the shown tab visible.

## Amendments

**2026-12-14 — Boards are flat (owner's decision).** The owner does not want a Main Board: to the owner, Boards are one
flat list.

- A Project starts with no Board. The owner opens Boards; a Board may hold no agent until the owner presses `s` on it.
- There is no Main Board, so none is special: any Board can be closed, even the last, and "main" is an ordinary name.
- A Root Agent must name a Board (the Agents Page uses the Board shown; `cajex agent start` needs `--board`); a
  Sub-agent that names none joins its starter's Board, and is refused when its starter is on no Board.
- Agents started on the former Main Board are hidden, not migrated: they keep their record but are shown on no tab,
  never start from the Spawn Queue and are never resumed.
- A Project with no Board shows "No boards" on the Agents Page with how to open one.

## Notes for PRD and ARCH (not requirements)

- Tier 2: new MCP tool parameter (`board` on `cajex_spawn_agent`, omitted = inherit), proto change (Board service,
  `board` on agent messages), new persisted record (Code First, GORM `AutoMigrate`), TUI changes.
- Reuse the Tile Layout's existing group placement for one Board's agents instead of writing a new layout.
- Board close by an agent goes through the existing Agent Subtree check (`internal/authorization`), not a new rule.
- Update `.sdd/UL-MAP.md` (Board, Main Board, Open / Close a Board) and `.sdd/PLAYBOOK.md` steps 2 and 8.
- Review round 1 gaps, decided by main-agent: an agent may not close an empty Board (only the Developer can); a closed
  Board accepts no new agent ("board is closed"), and a start racing the close is either refused or stopped by it; a
  refused start opens no Board; the stops of a close finish even if the caller's request times out.
