# AC Report — Review Page

**HEAD:** a19a8d0 · **Runs:** whole suite once (`go test -tags acceptance ./test/acceptance/...`: ok, 166 s); the Review tests three more times (all green each time, no flakiness).

Result: **all Review scenarios pass; no regression in any other feature.**

| Scenario (subtest) | Result |
| :--- | :--- |
| The picker shows by itself when nothing is chosen | PASS |
| Choosing a Worktree in the picker | PASS |
| w opens the picker again | PASS |
| d on an agent tile opens that agent's Worktree | PASS |
| A Worktree without Changes | PASS |
| Switching project clears the page | PASS |
| A project without Worktrees | PASS |
| The toolbar of a wide terminal | PASS |
| All Changes hold committed and uncommitted files | PASS |
| c shows committed Changes only, u uncommitted only | PASS |
| Split view at 160 columns | PASS |
| s switches to the unified view | PASS |
| 119 columns is unified automatically | PASS |
| 120 columns is split | PASS |
| The view follows a resize | PASS |
| Only the changed word carries the strong band | PASS |
| A Go file is coloured and the bands stay distinct | PASS |
| Line numbers on both sides and a blank side for an added line | PASS |
| A long unchanged stretch is folded | PASS |
| Enter expands a fold | PASS |
| A short unchanged stretch is not folded | PASS |
| Unchanged lines before the first change are folded | PASS |
| A long line is cut and can be scrolled sideways | PASS |
| Whitespace hidden turns a re-indented line into no change | PASS |
| n continues into the next file | PASS |
| n after the last change of the last file | PASS |
| ] and [ move between files | PASS |
| tab moves the focus between the file list and the changes | PASS |
| The bottom line lists the keys of the focused part | PASS |
| Searching marks every match | PASS |
| n and N move between matches | PASS |
| Keys type into the search line | PASS |
| esc closes the search | PASS |
| A search without matches | PASS |
| Each kind of change has its letter | PASS |
| v ticks the open file | PASS |
| An edit by the agent withdraws the tick | PASS |
| A large file needs confirming | PASS |
| Special files explain themselves | PASS |
| Lines added further down keep the reader's place | PASS |
| The open file is deleted by the agent | PASS |
| The open file leaves the Changes altogether | PASS |
| A new file appears unviewed | PASS |
| The page changes nothing | PASS |
| split view at 160 x 46 | PASS |
| unified view at 112 x 46 | PASS |

## History
- Round 3 (HEAD a19a8d0): whole suite ok again; Review tests green in 3 further runs.
- Round 2 (HEAD e41b6ea): whole suite ok again; Review tests green in 3 further runs.
- Round 1 (HEAD 0efdd5e): all green.
- Round 0 (HEAD fa71ce7): 44 pass, 4 fail — `n`/`N` lost key presses (3 scenarios) and the current search match's foreground (#ffffff vs #f1f5f9). Both fixed in 0efdd5e.
- Workspace tests that asserted the retired *Review is not available yet* placeholder were updated to the new page.
- Goldens cover the page area (rows 1..H−2); top bar and bottom line belong to the frame.
- Not asserted by any scenario: plain files show `plaintext` in the file bar (ARCH §4.4 says `text`).
