# feat(tui): go to any agent with alt+0 and close the tiles of stopped agents

## Risk: High (by size)

- More than 800 changed lines: 3,940 added and 624 removed, most of them tests. Production code: about 55 files, all under `tui/`.
- No Sensitive path, no protocol, data schema or dependency changes. The Daemon is untouched.
- Owners required: none found (no code-owners file).

## Summary

With many agents the window squeezed those without room into one line of names. Now one key goes to any of them.

- **`alt+0`** (`opt+0` on a Mac, also when the terminal types `º`) opens a pop-up with the agents of every Board as a tree of who started whom, the Board on screen first. Type to find an agent by its name or its Board; `enter` gives it the focused tile. A zoomed page stays zoomed.
- It opens only while navigating. While the Developer types to an agent the key goes to the agent; while another pop-up is open it does nothing.
- **Removed:** the line of agent names below the tiles, and `tab` to switch agents.
- **The tile of an agent that somebody else stopped closes by itself** instead of showing `EXIT 143`. An agent the Developer stopped with `x` keeps its tile until a second `x`, and one that ended by itself keeps it too.
- **No key reaches the wrong agent:** the focused agent keeps its tile when others come and go. When its tile closes without a key of the Developer, keys are held back until none was pressed for one second.

Also in this branch:

- The rules of the last refactoring and the code style are written down in `.claude/rules/`, and the playbook names `/ac-prep`.
- Acceptance tests write each stand-in program once per run. macOS checks every new program file at its first start, so tests running side by side could time out.
- `docs/progress.md` is ready for v1.7.0; the version itself is the tag, set after the merge.

Spec: `.sdd/2026-12-24-agent-switcher/`.

## Testing

On macOS:

- `go build`, `go vet`, `golangci-lint`, `tools/singleuse`: clean. Unit tests: pass, the window's also with `-race`.
- Acceptance: all 41 scenarios and 21 further cases of this feature, and the whole suite: 199 of 199 test functions at `52f80f5`.
- Spec conformance: every clause conforms by the reviewer's reading. A second model disagreed on several; `CONTRACT.md` says why each was judged conforming.
- Independent review by another model (Claude Opus 5.5): PASS in round 3. One Important finding, a key that could stop the wrong agent, is fixed; no security finding.
- Tried in a real terminal with stand-in agents, before the repairs of the review: open, find, choose, `º`, typing, stopping with `x` and from outside.

## How to revert

Revert the commits of this branch. No stored data changes.

## Where to look first

1. `tui/agents/agents_page.go`, `Update`, the case `SnapshotChangedMsg` — when keys are held back after the focused tile closed.
2. `tui/agents/tile_seating.go` — who gets which tile; the focused agent never loses its own.
3. `tui/key_scope.go`, `Resolve` — where `alt+0` counts and where it goes to the agent.

## Known issues

- The last screen of an agent that somebody else stopped can no longer be read in the window.
- Closing a Board counts as stopped by somebody else, so keys may be held for a second afterwards, also those for an open pop-up.
- The random test of the tiles is one seeded walk, not a table as `testing.md` asks for.
