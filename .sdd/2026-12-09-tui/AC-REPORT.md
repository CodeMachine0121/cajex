# AC Report — Terminal UI

Command: `go test -tags acceptance ./test/acceptance/...` (full suite, all features) at HEAD ddcba5c — all pass (57 top-level tests, 262 passing subtests, 0 skip, 0 fail); of these all 34 TUI scenarios pass.
Tests: `test/acceptance/tui_test.go` (black-box via `tui.New`, teatest v2, vt emulator screen).

| Story | Scenario | Result |
|---|---|---|
| US-01 | An open project shows its live agent count | PASS |
| US-01 | A closed project without agents shows zero | PASS |
| US-01 | No projects registered | PASS |
| US-02 | Adding a repository folder registers it | PASS |
| US-02 | Opening a closed project | PASS |
| US-02 | Closing an open project | PASS |
| US-02 | Adding a folder that is not a repository is refused | PASS |
| US-03 | Only the selected project's agents are listed | PASS |
| US-03 | A project without agents | PASS |
| US-03 | Agents that record who started them are shown as a tree | PASS (root p1 spawns c1 via OrchestratorService; c1 directly below p1, indented further) |
| US-03 | Agents without a recorded starter are listed flat, oldest first | PASS |
| US-03 | The selected project's worktrees are listed | PASS |
| US-04 | Starting an agent in an open project | PASS |
| US-04 | Leaving the program empty starts the Claude Code agent | PASS |
| US-04 | Starting an agent in a closed project is refused by the window | PASS |
| US-04 | Starting an agent in a missing folder is refused | PASS |
| US-04 | Stopping a running agent | PASS |
| US-05 | The preview shows live output | PASS |
| US-05 | Switching agents switches the preview | PASS |
| US-05 | An exited agent's output stays visible | PASS |
| US-05 | Nothing selected | PASS |
| US-06 | Attaching hands the terminal to the agent and comes back | PASS |
| US-06 | Merging a worktree reports its outcome | PASS |
| US-06 | A failed merge is reported | PASS |
| US-06 | Attach or merge not available yet | PASS |
| US-07 | The palette filters as the Developer types | PASS |
| US-07 | Choosing an action runs it and closes the palette | PASS |
| US-07 | Text matching nothing | PASS |
| US-07 | An action that cannot run explains why | PASS |
| US-08 | Opening the window without a Daemon | PASS |
| US-08 | The window recovers when the Daemon starts | PASS |
| US-08 | The Daemon stops while the window is in use | PASS |
| US-09 | Five projects and fifteen agents | PASS |
| US-10 | Leaving the window | PASS |

## Test-side changes
- Emulator is put in line-feed/newline mode (`\x1b[20h`) because the renderer emits bare LF.
- Removed the obsolete skeleton scenario "The terminal UI command is not available yet" (superseded by this feature).
