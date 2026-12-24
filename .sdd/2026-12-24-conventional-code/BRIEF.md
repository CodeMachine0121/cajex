# Brief — Conventional Code

**Status:** agreed with the owner on 2026-12-24

## Goal

Every line of Cajex is read once and brought to one conventional way of expression: names whose verb, noun and object
fit together, functions that do at most five things, and behaviour that lives with the data it works on.
**Nothing a user or an agent sees changes.**

## Decisions of the owner

| Question | Decision |
|---|---|
| What is "one thing"? | A step that has a name ("store the message"). Validation, error handling and logging do not count. At most five per function |
| Private methods | One that is used in a single place is not kept, except to frame a lock. Splitting a long function into single-use private methods is not a solution; making them public to get around the rule is not either |
| The same code in two places | A public method on the DTO or Domain Model when it needs only that data; else a private method shared by both callers; a new object only when it has state and a responsibility of its own |
| Tests | Names and style are tidied too; the limit of five does not apply; expected values never change |
| Names seen from outside (CLI, MCP tools and their JSON, proto, stored columns, hook protocol, environment variables, log keys) | Not changed. Those that read badly are listed for the owner |
| Delivery | One pull request with many small commits, never squashed |

The rules are in `.claude/rules/architecture.md`, `naming.md` and `architecture/go-package-by-feature.md`.

## Example

`CloseBoard` (`internal/agent/board_usecase.go`) is 111 lines long and unlocks by hand in eight places. "Stop these agents at
the same time" and "answer the caller first, stop it last" are written there and again in `StopWithTeam`: they become
private methods both share. Which members to stop is asked of the data ("the members except the caller").

## Size, measured on 7ee2ce1

- 295 production files, about 41,000 lines, 1,987 functions; 244 test files, about 76,500 lines.
- 204 functions with more than five outermost steps (a rough count by a tool: a list to look at, not a verdict).
- 538 private functions, about 212 of them used once, more than half of those in `tui`.
- Candidates to judge one by one: 209 bool fields, 61 functions that answer yes or no, 59 with a bool parameter, 15 with
  more than five parameters, 11 nested four levels or deeper.

## Areas

| Area | Folders |
|---|---|
| `agents` | `internal/agent`, `internal/orchestrator` |
| `core` | every other package of `internal/` except `internal/infrastructure` |
| `edges` | `internal/infrastructure`, `cmd/cajex` |
| `tui-frame` | `tui` itself, `tui/client`, `tui/window`, `tui/agents`, `tui/page`, `tui/tuitest` |
| `tui-pages` | `tui/review`, `tui/terminals`, `tui/screen`, `tui/canvas` |

## Phases

1. **Design**: every area is read line by line and gets `design/<area>.md`. No code changes.
2. **Agree**: the lead brings the five designs together and settles names used by more than one area.
3. **Move behaviour**, then 4. **rename**: separate commits, each one green.
5. **Review** by another model: behaviour unchanged, no expected value of a test changed. Then the pull request.
