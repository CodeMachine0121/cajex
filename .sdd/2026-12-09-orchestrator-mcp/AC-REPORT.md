# AC Report — Orchestrator for Agents

**Command:** `go test -tags acceptance -count=1 ./test/acceptance/...` (whole suite)
**Result:** PASS — 222 passed, 0 failed (HEAD after `bafed4c`)

## Scenario results

| Story | Scenario | Result |
| :--- | :--- | :--- |
| US-01 | A started agent receives its Agent Token and the Cajex Home | PASS |
| US-01 | Each agent receives its own Agent Token | PASS |
| US-01 | A request without an Agent Token is refused | PASS |
| US-01 | An altered Agent Token is refused | PASS |
| US-02 | An agent is started for an open project named by its Display Name | PASS |
| US-02 | An agent for an unknown project is refused | PASS |
| US-02 | An agent for a closed project is refused | PASS |
| US-03 | A root agent spawns a Sub-agent from the current branch | PASS |
| US-03 | Without a Base Branch a Sub-agent's Sub-agent starts from its parent's branch | PASS |
| US-03 | A named Base Branch is used | PASS |
| US-03 | An unknown role is refused | PASS |
| US-03 | An empty task is refused | PASS |
| US-03 | An empty name is refused | PASS |
| US-03 | A name whose branch already exists is refused | PASS |
| US-03 | An unknown Base Branch is refused | PASS |
| US-03 | Spawning in a closed project is refused | PASS |
| US-03 | The Developer's extra start options reach spawned Claude Code agents | PASS |
| US-03 | The Developer can choose the program for spawned agents | PASS |
| US-04 | Listing shows the caller's project only | PASS |
| US-05 | A message reaches the target's Inbox | PASS |
| US-05 | A read message is not handed out again | PASS |
| US-05 | Messages arrive oldest first | PASS |
| US-05 | A message to another project's agent is refused as unknown | PASS |
| US-05 | A message to an unknown agent is refused | PASS |
| US-05 | An empty message is refused | PASS |
| US-06 | A Sub-agent reports with its change counts | PASS |
| US-06 | A Sub-agent that changed nothing reports zero changes | PASS |
| US-06 | A root agent cannot report | PASS |
| US-07 | A Claude Code agent is started with the bridge and the turn reminders | PASS |
| US-07 | A spawned Claude Code agent is wired the same way | PASS |
| US-07 | A program that is not Claude Code only gets its Agent Token | PASS |
| US-07 | Unread messages are shown when a turn begins | PASS |
| US-07 | Unread messages hold back an agent that is about to stop | PASS |
| US-07 | Nothing is shown when there is no unread message | PASS |
| US-08 | The bridge answers tool calls for the agent holding the Agent Token | PASS |
| US-08 | The bridge command without an Agent Token stops at once | PASS |
| US-08 | Commands spawn, list, send and report by hand | PASS |
| US-08 | A command-line refusal ends unsuccessfully | PASS |

Scenarios not covered by acceptance tests (unit-only per ARCH section 6):

- US-01 An expired Agent Token is refused
- US-01 An Agent Token six days old is still accepted

## Test corrections made during this run

- `skeleton_test.go`: removed the case "The agent bridge command is not available yet" (`mcp`). First run failed with
  `"cajex mcp: CAJEX_AGENT_TOKEN is not set" does not contain "mcp: not implemented yet"`. `mcp` is now implemented
  (ARCH section 4.6 removes it from the not-implemented list), so this was a stale test, not a code bug.
- `agent_test.go`: agents now start for registered, open projects (spec change from US-02).

## Code bugs found

None.
