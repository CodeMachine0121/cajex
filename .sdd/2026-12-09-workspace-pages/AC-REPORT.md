# AC Report — Workspace Pages and the Agents Page

**HEAD:** 848dee9 · **Command:** `go test -tags acceptance -count=1 -timeout 40m ./test/acceptance/...`

## Result: PASS — 401 passing tests/subtests in the whole acceptance suite, 0 failing

Workspace-page scenarios (US-01 .. US-12), one row per PRD scenario:

| Test | Scenario | Result |
|---|---|---|
| TestAttach_US12_LeaveInEveryKeyboardEncoding | ctrl+] leaves attach as the plain control character | pass |
| TestAttach_US12_LeaveInEveryKeyboardEncoding | ctrl+] leaves attach as the kitty keyboard protocol form | pass |
| TestAttach_US12_LeaveInEveryKeyboardEncoding | ctrl+] leaves attach as the xterm modifyOtherKeys form | pass |
| TestAttach_US12_LeaveInEveryKeyboardEncoding | The leave key arriving in two parts still leaves | pass |
| TestAttach_US12_LeaveInEveryKeyboardEncoding | The terminal's keyboard mode is reset on leaving | pass |
| TestAttach_US12_LeaveInEveryKeyboardEncoding | Other keys still reach the agent | pass |
| TestWorkspace_US01_Frame | The window opens on the Agents page | pass |
| TestWorkspace_US01_Frame | alt+2 and alt+3 show pages that are not available yet | pass |
| TestWorkspace_US01_Frame | The running count counts only the current project's live agents | pass |
| TestWorkspace_US02_KeysActOnFocus | A key that belongs elsewhere does nothing on the Agents page | pass |
| TestWorkspace_US02_KeysActOnFocus | Adding a project is offered from the command palette | pass |
| TestWorkspace_US02_KeysActOnFocus | While typing, the window's keys go to the agent | pass |
| TestWorkspace_US02_KeysActOnFocus | Page keys still work while typing | pass |
| TestWorkspace_US02_KeysActOnFocus | The full key list of the current page | pass |
| TestWorkspace_US02_KeysActOnFocus | The bottom line follows the focus | pass |
| TestWorkspace_US03_CurrentProject | Only the current project's agents have tiles | pass |
| TestWorkspace_US03_CurrentProject | Switching project from the project switcher | pass |
| TestWorkspace_US03_CurrentProject | Choosing a closed project opens it | pass |
| TestWorkspace_US03_CurrentProject | A project without agents | pass |
| TestWorkspace_US03_CurrentProject | Adding a project from the project switcher | pass |
| TestWorkspace_US04_TileLayout | A single root agent fills the page | pass |
| TestWorkspace_US04_TileLayout | A root agent and the two agents it started | pass |
| TestWorkspace_US04_TileLayout | A newly started agent appears by itself | pass |
| TestWorkspace_US04_TileLayout | Agents that do not fit wait in the strip | pass |
| TestWorkspace_US04_TileLayout | A wide right half uses two columns | pass |
| TestWorkspace_US04_TileLayout | Two root agents form two groups side by side | pass |
| TestWorkspace_US04_TileLayout | Swapping an agent in from the strip | pass |
| TestWorkspace_US05_Zoom | Zooming the focused tile | pass |
| TestWorkspace_US05_Zoom | Restoring the layout | pass |
| TestWorkspace_US06_Typing | Starting to type into an agent | pass |
| TestWorkspace_US06_Typing | Leaving with ctrl+g | pass |
| TestWorkspace_US06_Typing | Leaving works in every keyboard encoding: ctrl+g as the plain control character | pass |
| TestWorkspace_US06_Typing | Leaving works in every keyboard encoding: ctrl+g as the kitty keyboard protocol form | pass |
| TestWorkspace_US06_Typing | Leaving works in every keyboard encoding: ctrl+g as the xterm modifyOtherKeys form | pass |
| TestWorkspace_US06_Typing | Leaving works in every keyboard encoding: ctrl+] as the plain control character | pass |
| TestWorkspace_US06_Typing | Leaving works in every keyboard encoding: ctrl+] as the kitty keyboard protocol form | pass |
| TestWorkspace_US06_Typing | Leaving works in every keyboard encoding: ctrl+] as the xterm modifyOtherKeys form | pass |
| TestWorkspace_US06_Typing | The agent ends while the Developer is typing | pass |
| TestWorkspace_US06_Typing | Typing into an agent that has ended is refused | pass |
| TestWorkspace_US07_AgentSize | A single agent gets the whole page's size | pass |
| TestWorkspace_US07_AgentSize | Agents side by side get half the width | pass |
| TestWorkspace_US07_AgentSize | A zoomed agent gets the zoomed size and gets its tile size back | pass |
| TestWorkspace_US07_AgentSize | Resizing the window resizes the agents | pass |
| TestWorkspace_US08_FinishedAgents | An agent that ends with code 0 keeps its tile | pass |
| TestWorkspace_US08_FinishedAgents | A failing exit code is shown in rose | pass |
| TestWorkspace_US08_FinishedAgents | Closing a finished tile | pass |
| TestWorkspace_US08_FinishedAgents | A closed finished tile stays closed after switching project and back | pass |
| TestWorkspace_US08_FinishedAgents | Stopping a running agent first | pass |
| TestWorkspace_US09_TileTitles | An agent working in a worktree | pass |
| TestWorkspace_US09_TileTitles | A root agent working in the project folder | pass |
| TestWorkspace_US09_TileTitles | An agent name with control characters is shown as plain text | pass (ran, not skipped: the daemon accepts the name) |
| TestWorkspace_US10_AgentActions | Starting a new root agent | pass |
| TestWorkspace_US10_AgentActions | Starting an agent in a closed project is refused | pass |
| TestWorkspace_US10_AgentActions | Reviewing an agent's worktree | pass |
| TestWorkspace_US10_AgentActions | Reviewing an agent without a worktree | pass |
| TestWorkspace_US11_DaemonAndGuardrails | Opening the window without a Daemon | pass |
| TestWorkspace_US11_DaemonAndGuardrails | The window recovers when the Daemon starts | pass |
| TestWorkspace_US11_DaemonAndGuardrails | The Daemon stops while the window is in use | pass |
| TestWorkspace_US11_DaemonAndGuardrails | Freezing the current project | pass |
| TestWorkspace_US11_DaemonAndGuardrails | Freezing all projects | pass |
| TestWorkspace_US11_DaemonAndGuardrails | Viewing the project's messages | pass |
| TestWorkspace_US11_DaemonAndGuardrails | A rate-limit warning shows and can be cleared | pass |
| TestWorkspace_US11_DaemonAndGuardrails | A queued agent | pass |

## First run (before test fixes)

The first full run had 14 failing subtests. All were mistakes in the tests, not in the code:

- **12 subtests** (US-02 *While typing…*, US-06 *Leaving works in every keyboard encoding* ×6, US-12): the raw-mode fake agent printed `BYTE` followed by `od`'s padded output on macOS (`BYTE           6b`), so the expected `BYTE 6b` never matched. Fixed the fake script to print `BYTE <hex>` with single spacing.
- **US-10 *Reviewing an agent's worktree*:** the test pressed `d` as soon as the tile of `a` showed, before the window had learned `a`'s worktree (the title still had no branch), so the window correctly answered `a has no worktree to review`. The test now waits for the title to show `cajex/a` first. Passed on two repeat runs.
- Requested change: the *two root agents* scenario now starts the second root with `StartAgent` in the SAME project folder (not a second repository).

No scenario failed because of the code.

## go.mod

No Go file uses `teatest` any more (the old `tui_test.go` was its only user; the new window tests run `tui.New` in a `tea.Program` with a raw byte pipe so the leave keys can be sent in every encoding). `go mod tidy` therefore drops `teatest` and promotes `colorprofile` to a direct dependency (used by the tests); that tidy result is committed.
