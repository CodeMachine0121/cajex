# Contract Traceability Matrix — Agent Switcher

Contract: PRD.md (v1.0, finalized 2026-12-24)
Design map: ARCH.md
Implementation: `tui/` (`tui/agent_switcher.go`, `tui/agents/`, `tui/key_scope.go`, `tui/frame.go`, `tui/page/key_pause.go`)
Oracle: Acceptance Criteria — 37 scenarios (section 3), 7 business rules and 3 edge cases (section 4), 2 non-functional
requirements (section 6): 49 clauses
Audited at: 906350a (round 1), eb11cf0 (round 2: the clauses the PRD changed or added), 2026-12-25 · auditor: Claude
Opus 5.5 (the code was written by Claude Opus 5.6)

**Ceiling.** This is a static conformance audit: it judges each test's assertions and each code path against the
outcome the PRD states, not by running the full suite. The acceptance suite was not run (another agent was running it on
this machine); `AC-REPORT.md` (37/37 at 1717d3a) is evidence, not proof. The unit tests mapped to the disputed clauses
were run as corroboration (`TestAgentSwitcher_*`, `TestAgentsPage_StoppedAgents`, `TestAgentsPage_FocusedTileCloses`: 163
subtests green). Three temporary probes in `tui/` were run and removed (see BR-7 and `REVIEW-REPORT.md`).

## Clauses

`Test audit` / `Code audit` are the shadow verdict, recorded before Jev ran. `Jev test` / `Jev code` are Jev's pick
with its confidence. `Status` and `Route` are as `jev_audit.py` returned them; where they differ from the shadow
verdict, the Notes say what a re-read found. Test paths: `A` = `test/acceptance/agent_switcher_test.go`, `R` =
`test/acceptance/agent_switcher_rules_test.go`, `U` = `tui/agent_switcher_test.go`.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-01 | Open while navigating | alt+0 while navigating opens a pop-up titled "Agents"; lead highlighted and marked "current" | key_scope.go:150-161, frame_actions.go:63-64, agent_switcher.go:96-104 | A:27 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.85 | ✅ conforms | accept |
| AC-02 | What a Mac terminal types for Option+0 | on a Mac, "º" while navigating opens the "Agents" pop-up | key_scope.go:76-80, 154-156 | A:44 | asserts-oracle | produces-oracle | asserts-oracle 0.80 | produces-oracle 0.71 | ✅ conforms | recheck |
| AC-03 | Typing goes on | while typing into lead, alt+0 opens nothing and lead receives the key | key_scope.go:125-129 | A:60 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.67 | ✅ conforms | recheck |
| AC-04 | Open after leaving the typing | ctrl+g, then alt+0 opens the pop-up | key_scope.go:125-129, 150-161 | A:80 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.80 | ✅ conforms | recheck |
| AC-05 | Another pop-up is open | with the Command Palette open, alt+0 leaves it open; no agent list | key_scope.go:137-141 | A:91 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.35 | ✅ conforms | escalate (low confidence) |
| AC-06 | Open from another page | from the Review page, choosing core shows the Agents Page with core focused | frame_actions.go:167-170, agents_page.go:49-66 | A:108 | asserts-oracle | produces-oracle | asserts-oracle 0.73 | diverges 0.31 | 🔴 violation | escalate (violation) |
| AC-07 | Open from the Command Palette | "Switch agent" opens the pop-up | palette.go:41, frame_actions.go:63-64 | A:122 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.75 | ✅ conforms | recheck |
| AC-08 | Close without choosing | esc closes the pop-up; lead still focused in its tile | agent_switcher.go:113-114 | A:132 | asserts-oracle | produces-oracle | asserts-oracle 0.81 | produces-oracle 0.84 | ✅ conforms | recheck |
| AC-09 | No agents | the pop-up says "No agents" | agent_switcher.go:177-178 | A:146 | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.93 | ✅ conforms | accept |
| AC-10 | Agents are listed under the agent that started them | lead, core, api, api-test, web, docs in order; core/api/web/docs branches of lead, api-test of api | shown_agents.go:78-104, agent_tree.go:51-80, agent_switcher.go:61-81 | A:165 | asserts-oracle | produces-oracle | asserts-oracle 0.71 | produces-oracle 0.27 | ✅ conforms | escalate (low confidence) |
| AC-11 | The shown Board comes first | search's agents above release's though release was opened first | board_tabs_domain.go:149-157 | A:181 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.95 | ✅ conforms | accept |
| AC-12 | The starter works on another Board | audit under release, top level, "by lead" | shown_agents.go:97-99 | A:202 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.53 | ✅ conforms | escalate (low confidence) |
| AC-13 | Where an agent is now | lead "current", core "on screen", web no mark; status words as in tile titles | agent_switcher.go:45-52, shown_agents.go:92-95 | A:218 | asserts-oracle | produces-oracle | asserts-oracle 0.43 | produces-oracle 0.75 | ✅ conforms | escalate (low confidence) |
| AC-14 | The starter is no longer listed | api stopped by lead: api-test drawn as a branch of lead | agent_tree.go:29-36, shown_agents.go:63-69 | A:244 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.77 | ✅ conforms | recheck |
| AC-15 | More agents than rows | 80 × 24, 25 agents: the last one, highlighted, is visible | agent_switcher.go:182-184 | A:262 | asserts-oracle | produces-oracle | shallow 0.44 | produces-oracle 0.64 | 🟠 mis-asserted | escalate (disagree) |
| AC-16 | The team changes while the list is open | bench appears; highlight stays on web | agent_switcher.go:134-143, frame.go:186-190 | A:284 | asserts-oracle | produces-oracle | asserts-oracle 0.81 | produces-oracle 0.16 | ✅ conforms | escalate (low confidence) |
| AC-17 | Filter by name | "test": api-test listed and highlighted; lead, api muted; web not listed | agent_switcher.go:201-217, 36-40 | A:303 | asserts-oracle | produces-oracle | asserts-oracle 0.77 | produces-oracle 0.40 | ✅ conforms | escalate (low confidence) |
| AC-18 | The highlight skips agents that are only there for context | up keeps api-test highlighted | agent_switcher.go:115-118, 146-148 | A:317 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.55 | ✅ conforms | escalate (low confidence) |
| AC-19 | Filter by Board | "release": pack, notes, audit; nothing of search | agent_switcher.go:207, pop_up.go:26-34 | A:334 | asserts-oracle | produces-oracle | asserts-oracle 0.35 | diverges 0.27 | 🔴 violation | escalate (violation) |
| AC-20 | Nothing matches | "No matching agents"; stays open after enter | agent_switcher.go:119-122, 179-180 | A:345 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.95 | ✅ conforms | accept |
| AC-21 | The agent has no tile | web fills lead's tile and is focused; lead has no tile and runs | tile_layout.go:121-134, agents_page.go:58-61 | A:366 | asserts-oracle | produces-oracle | asserts-oracle 0.69 | produces-oracle 0.60 | ✅ conforms | recheck |
| AC-22 | The agent has a tile | core focused; no tile moves | tile_layout.go:121-134 | A:379 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.59 | ✅ conforms | escalate (low confidence) |
| AC-23 | A tile is zoomed | web fills the page zoomed; after z, web has lead's tile | tile_layout.go:121-134 | A:392 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.68 | ✅ conforms | recheck |
| AC-24 | The agent is on another Board | release shown, audit focused | agents_page.go:52-56 | A:409 | asserts-oracle | produces-oracle | asserts-oracle 0.36 | produces-oracle 0.21 | ✅ conforms | escalate (low confidence) |
| AC-25 | Typing starts only when asked | web does not get "z"; after z and enter, typing goes into web | agents_page.go:49-66 | A:420 | asserts-oracle | produces-oracle | asserts-oracle 0.55 | unclear 0.49 | ❔ unclear | escalate (disagree) |
| AC-26 | Going to an agent from the messages follows the same rule | web fills core's tile and is focused | frame_actions.go:142, 167-170 | A:440 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.48 | ✅ conforms | escalate (low confidence) |
| AC-27 | Agents without a tile are not listed below the tiles | tiles reach the bottom line; web, docs not named | tile_layout.go:164, agents_page_view.go | A:462 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.21 | ✅ conforms | escalate (low confidence) |
| AC-28 | tab does not switch any more | tiles unchanged; typing goes to lead | agents_page_keys.go:36-84 | A:475 | asserts-oracle | produces-oracle | asserts-oracle 0.52 | produces-oracle 0.39 | ✅ conforms | escalate (low confidence) |
| AC-29 | The key is shown | bottom line "alt+0 agents" / "opt+0 agents"; key list names it, no "strip" | key_scope.go:84-99, bottom_line.go:88-95 | A:488 | asserts-oracle | produces-oracle | asserts-oracle 0.75 | produces-oracle 0.75 | ✅ conforms | recheck |
| AC-30 | An agent stops its Sub-agent | core's tile closes without a key; core not listed | shown_agents.go:63-75 | A:509 | asserts-oracle | produces-oracle | asserts-oracle 0.81 | produces-oracle 0.76 | ✅ conforms | recheck |
| AC-31 | The Developer stops an agent with x | core keeps its tile with its last screen, ended; listed with the same status word | agents_page_keys.go:124-125 | A:521 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.32 | ✅ conforms | escalate (low confidence) |
| AC-32 | Closing the tile of an agent the Developer stopped | x again closes it; core not listed | agents_page_keys.go:120-123 | A:544 | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.60 | ✅ conforms | recheck |
| AC-33 | An agent ends by itself | core keeps its tile showing "EXIT 3" | window/dto.go:116-120 | A:560 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | diverges 0.16 | 🔴 violation | escalate (violation) |
| AC-34 | The agent being typed into is stopped by another agent | tile closes, typing ends, a message says so; no other agent stopped | agents_page.go:143-150, frame.go:89-92, live_terminals.go:108-111 | A:573 | asserts-oracle | produces-oracle | asserts-oracle 0.63 | produces-oracle 0.61 | ✅ conforms | recheck |
| AC-35 | Keys work again after a pause | after one second without a key, alt+0 opens the pop-up | page/key_pause.go:19-25 | A:602 | asserts-oracle | produces-oracle | asserts-oracle 0.76 | unclear 0.13 | ❔ unclear | escalate (disagree) |
| AC-36 | The focused agent is stopped by another agent while the Developer navigates | x right after the tile closed stops nobody; x works again after one second | agents_page.go:147-149 | A:617 | asserts-oracle | produces-oracle | asserts-oracle 0.43 | produces-oracle 0.49 | ✅ conforms | escalate (low confidence) |
| AC-37 | The stopped agent was zoomed | the page shows the other agents' tiles again | tile_layout.go:157-159 | A:638 | asserts-oracle | produces-oracle | asserts-oracle 0.45 | produces-oracle 0.69 | ✅ conforms | escalate (low confidence) |
| BR-1 | Listed agents | every Board of the Current Project, minus agents ended before the window opened, closed tiles, and agents somebody else stopped | shown_agents.go:63-69, 78-89 | R:22 | asserts-oracle | produces-oracle | asserts-oracle 0.24 | produces-oracle 0.59 | ✅ conforms | escalate (low confidence) |
| BR-2 | Tree | closest listed agent above on the same Board; else "by <name>" of the closest listed one on another Board | agent_tree.go:29-36, shown_agents.go:97-99 | R:54, R:68 | asserts-oracle | produces-oracle | asserts-oracle 0.83 | produces-oracle 0.36 | ✅ conforms | escalate (low confidence) |
| BR-3 | Order | shown Board, then tab order; tree top to bottom, siblings in start order; empty Board not named | board_tabs_domain.go:149-157, window/domain.go:224, agent_switcher.go:166-169 | R:33 | asserts-oracle | produces-oracle | asserts-oracle 0.49 | produces-oracle 0.59 | ✅ conforms | escalate (low confidence) |
| BR-4 | Filter | every word in the name or the Board's name, any case | pop_up.go:26-34, agent_switcher.go:207 | R:84 | asserts-oracle | produces-oracle | asserts-oracle 0.72 | produces-oracle 0.93 | ✅ conforms | recheck |
| BR-5 | Stopped by somebody else | another agent, closing its Board, another window, command line, remote device → tile closes; failed start, ended by itself, restart → tile stays | shown_agents.go:71-75, window/dto.go:116-120 | R:192-271 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.92 | ✅ conforms | accept |
| BR-6 | Stopped by the Developer in this window | x or "Stop agent" keeps the tile; a failed stop does not count | agents_page_keys.go:124-132, agents_page.go:116-118 | U:549, R:216 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.68 | ✅ conforms | recheck |
| BR-7 | Pause after the focused tile closed by itself | whenever the focused tile closes without the Developer's key, no key (ctrl+c too) does anything until one second without a key; a tile without the focus holds nothing back | agents_page.go:147-149, frame.go:89-92 | R:287, R:299, A:617 | asserts-oracle | **diverges** | asserts-oracle 0.61 | produces-oracle 0.28 | ✅ conforms | escalate (disagree) |
| EC-1 | The highlighted agent leaves the list | highlight goes to the agent now at its place, or the last one | agent_switcher.go:134-143 | R:102 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.69 | ✅ conforms | recheck |
| EC-2 | The last agent of the page is stopped | the page says there are no agents | agents_page_view.go | R:273 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.43 | ✅ conforms | escalate (low confidence) |
| EC-3 | A swapped tile's agent is stopped | the layout forgets the swap | tile_layout.go:154-156 | R:174 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.89 | ✅ conforms | accept |
| NFR-1 | Compatibility | opt+0 (also "º") on macOS, alt+0 elsewhere; windows from 60 × 15 | key_scope.go:76-80, agent_switcher.go:160-185 | R:120, A:44 | asserts-oracle | produces-oracle | asserts-oracle 0.32 | produces-oracle 0.20 | ✅ conforms | escalate (low confidence) |
| NFR-2 | Security | names from agents are shown without control characters | window/dto.go:44-47, 105-108; agent_switcher.go:37-43 | R:133 | asserts-oracle | produces-oracle | shallow 0.65 | produces-oracle 0.97 | 🟠 mis-asserted | escalate (disagree) |

### Notes on the clauses Jev escalated or disputed

- **BR-7 (shadow: diverges).** The pause begins only when the focused agent was *stopped by somebody else*
  (`agents_page.go:147`). The focused tile also closes by itself in other ways, and then no key is held back. Proven with
  temporary unit probes (removed): (1) the Developer brought web into core's tile with the Agent Switcher; lead stops
  core, which has no tile; the layout forgets the swap (EC-3), web loses its tile, the focus jumps to lead, and an `x`
  pressed at once stops **lead**. (2) The focused agent had ended by itself on Board release; another agent closes
  release; the page shows search and an `x` meant to close the finished tile stops lead. (3) A newly started agent
  that sorts earlier in the tree pushes the focused agent off its tile; `x` stops lead. Jev's `conforms` stands as
  returned; the counterexample is `REVIEW-REPORT.md` R1-1.
- **AC-06, AC-19, AC-33 (Jev: diverges at 0.31, 0.27, 0.16).** Re-read; the shadow verdict holds. AC-06: `goToAgent`
  switches to the Boards page with the target, `Show` focuses core (it has a tile). AC-19: the filter text is the name
  plus the Board name, so "release" matches every agent of release and none of search. AC-33: an exit of the program by
  itself has the reason `process_exited`, which `WasStopped` does not count, so the tile stays; the unit test "An agent
  that ended in another way keeps its tile" passes. Status left as returned.
- **AC-25, AC-35 (Jev: unclear).** `Show` never begins typing (`agents_page.go:49-66`); the pause ends one second after
  the last held key (`key_pause.go:19-25`, `frame.go:89-92`). Corroborated by the unit tests in `TestAgentSwitcher_GoToAgent`
  and `TestAgentsPage_FocusedTileCloses`.
- **AC-15 (Jev: shallow).** `waitHighlighted("a25")` reads the highlighted row from the drawn pop-up, so a highlighted
  but scrolled-off row would fail it; the test does pin visibility. Status left as returned.
- **NFR-2 (Jev: shallow).** The test checks that "evil" is drawn and that the top bar survived `ESC[2J`; a raw ESC that
  reached the terminal would clear it. The test skips if the Daemon refuses such a name; `AC-REPORT.md` lists it as
  passed, not skipped. Status left as returned.
- **Low confidence elsewhere.** Every other escalation is Jev's low confidence on an agreeing verdict; the code paths
  were re-read and the mapped unit tests pass.

## Round 2 — clauses changed or added by the PRD at eb11cf0

The PRD gained four scenarios (41 in all), changed the pause rule, added the rule "The focused agent keeps its tile" and
rewrote one edge case and added another. Only these were audited again; the round-1 rows above stand, with their line
references as of 906350a. New IDs follow the old ones so that the old rows keep theirs.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-38 | A pop-up of the page is open | with the Review page's list of worktrees open, alt+0 leaves that list open; no agent list | key_scope.go:158-162, frame.go:398-421 | A:107 | asserts-oracle | produces-oracle | asserts-oracle 0.75 | produces-oracle 0.87 | ✅ conforms | recheck |
| AC-39 | The agent that was replaced is stopped | web, chosen into core's tile, still has a tile and is focused after lead stops core; x stops web and nobody else | tile_layout.go:165-182, tile_seating.go:30-42, agents_page.go:155-163 | A:481 | asserts-oracle | produces-oracle | mis-asserted 0.32 | produces-oracle 0.39 | 🟠 mis-asserted | escalate (disagree) |
| AC-40 | A new agent starts while there is no room | api, focused with every tile taken, still has a tile and is focused after core starts core-test | tile_layout.go:165-182, tile_seating.go:30-42 | A:504 | asserts-oracle | produces-oracle | asserts-oracle 0.73 | produces-oracle 0.40 | ✅ conforms | escalate (low confidence) |
| AC-41 | The Board of a focused finished agent is closed from elsewhere | search shown, an x pressed at once stops nobody; x works after one second | agents_page.go:110-119 | A:704 | asserts-oracle | produces-oracle | asserts-oracle 0.57 | produces-oracle 0.41 | ✅ conforms | escalate (low confidence) |
| BR-7 | Pause after the focused tile closed by itself (rewritten) | whenever the focused tile closes and no key of this window's Developer closed it, no key (ctrl+c too) does anything until one second without a key; a tile without the focus holds nothing back | agents_page.go:110-119, frame.go:89-92 | R:325-361, A:683, A:704, U:674-790 | asserts-oracle | produces-oracle | asserts-oracle 0.40 | diverges 0.55 | 🔴 violation | escalate (violation) |
| BR-8 | The focused agent keeps its tile | while listed on the shown Board, only the Developer's keys take the focused agent's tile away: not a new agent, not the end of the agent it replaced, not a smaller window; another agent waits | tile_seating.go:36-39 | R:211, U:TestAgentsPage_FocusedAgentKeepsItsTile | asserts-oracle | produces-oracle | mis-asserted 0.59 | produces-oracle 0.51 | 🟠 mis-asserted | escalate (disagree) |
| EC-3 | An agent that gave its tile to a chosen one is stopped (rewritten) | the chosen one keeps a tile while it is focused | tile_seating.go:30-42 | A:481, R:197 | asserts-oracle | produces-oracle | asserts-oracle 0.28 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) |
| EC-4 | A pop-up of a page counts as an open pop-up for alt+0 | the Review worktrees and the Terminals choice stay open; alt+0 opens no agent list there | frame.go:409-421, key_scope.go:158-162 | R:155, A:107 | asserts-oracle | produces-oracle | asserts-oracle 0.77 | produces-oracle 0.84 | ✅ conforms | recheck |

### Notes on round 2

- **Moved code (52f80f5).** Choosing a tile and keeping the focused agent's tile moved from `TileLayoutDomain.Arrange`
  to `TileSeatingDomain` (`tui/agents/tile_seating.go`); the places in the round-2 rows point there. Behaviour is
  unchanged (see `REVIEW-REPORT.md` round 3), so no verdict changed.

- **BR-7 (Jev: diverges 0.55; shadow: produces-oracle).** Re-read every way the focus can leave an agent. The page begins
  the pause when a refresh, while the page is visible, moves the focus off an agent (`agents_page.go:110-119`). Keys of
  the Developer that move or close (`x` on a finished tile, `z`, `[` `]`, going to an agent, `Show`) run outside a
  refresh. A window resize cannot take the focused tile any more (BR-8). The only refresh-time exception, "the project
  changed and the old one still exists", can only come from the Developer's own choice: `WindowDomain.Apply` changes the
  current project by itself only when it is gone (`window/domain.go:96-107`), and then the pause does begin. A hidden page
  holds nothing, and its focus has already moved when it is shown again. BR-7 was the round-1 violation (R1-1). Its
  three proven cases now hold keys back or keep the tile, as the unit tests in `TestAgentsPage_FocusedTileCloses` and
  `TestAgentsPage_FocusedAgentKeepsItsTile` and the acceptance tests AC-39 to AC-41 show. Status left as returned.
- **AC-39, BR-8 (Jev: mis-asserted).** AC-39: `waitFocus("web")` reads the amber frame of web's tile, so it proves
  both "has a tile" and "is focused"; `x` then stops web and `requireOthersRunning` proves nobody else. BR-8: the
  smaller-window test proves the focused agent keeps a tile (`waitFocus`) while the page has fewer tiles (another
  agent waits); the other two causes are AC-39 and AC-40. Status left as returned.
- **The tile model at random.** A temporary property test (removed) ran 3,000 random sequences of 40 steps on
  `TileLayoutDomain` (agents added and removed, window sizes, going to agents, zoom on and off, the focus moved). After
  every `Arrange`: every agent was either in a tile or waiting, exactly once, and no tile was empty. The focused agent
  always had a tile, and a second `Arrange` with the same inputs gave the same layout.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| `bottom_line.go:88-95` | A truncating bottom line now drops page keys from the end so that the first global key (`alt+0 agents`) fits; this changes the bottom line of the Terminals and Review pages too | undocumented (serves AC-29; ARCH §10 names the risk, not the change to other pages) |
| `palette.go:123` | The Command Palette names every `alt+` key `opt+` on a Mac | undocumented, consistent with AC-29 |
| `agents_page_keys.go:16` | The stop now waits up to 15 s (was the common action timeout) before it counts as failed | undocumented; supports BR-6 |
| `removal_prompt.go` | The removal question's one-second wait now uses `page.KeyPauseDomain`; same behaviour | refactor named in ARCH §5 |
| Out of Scope check | No pop-up while typing; no start, stop or rename from the pop-up | none found |

## Summary

Round 2 (eb11cf0), the eight clauses audited again:

- Shadow verdict: 8/8 conform; BR-7 no longer diverges
- As Jev returned them: 5 conform, BR-7 violation, AC-39 and BR-8 mis-asserted (all three re-read and found
  conforming, see Notes on round 2)
- Jev: ran on 8 clauses
- Needs the owner: BR-7 (Jev violation), AC-39, BR-8 (disagree); AC-40, AC-41, EC-3 (low confidence)

Round 1 (906350a):

- Conforms: 41/49 clauses ✅ (84 %), as Jev returned them
- Violations: AC-06, AC-19, AC-33 (Jev only; the re-read finds them conforming, see Notes)
- Mis-asserted: AC-15, NFR-2 (Jev only; see Notes)
- Partial: none
- Gaps: none
- Unclear: AC-25, AC-35 (Jev only; corroborated by unit tests)
- Orphans: 4 (none out of scope)
- Shadow verdict: 48 conform, **BR-7 diverges** (proven by a failing scenario, see Notes and `REVIEW-REPORT.md` R1-1)
- Jev: ran on 49 clauses (model jev-latest)
- Needs the owner: AC-05, AC-10, AC-12, AC-13, AC-16, AC-17, AC-18, AC-22, AC-24, AC-26, AC-27, AC-28, AC-31, AC-36, AC-37,
  BR-1, BR-2, BR-3, EC-2, NFR-1 (low confidence); AC-06, AC-19, AC-33 (Jev violation); AC-15, AC-25, AC-35, BR-7, NFR-2
  (disagree). Of these only BR-7 is a real divergence.
