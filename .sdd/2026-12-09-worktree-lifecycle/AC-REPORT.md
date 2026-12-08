# AC Report — Worktree Lifecycle

HEAD: `fca6716` (fix: keep a created worktree recorded when the client cancels)

Command: `go test -tags acceptance -count=1 ./test/acceptance/...` — **PASS** (all scenarios, no failures). `go vet -tags acceptance` clean.

Worktree scenarios: 38 / 38 passed.

| Story | Scenario | Result | Time |
| :--- | :--- | :--- | :--- |
| US01 | A Worktree is created from the current branch | pass | 0.15s |
| US01 | A Worktree is created from a named Base Branch | pass | 0.20s |
| US01 | The owner name is turned into a slug for the branch | pass | 0.14s |
| US01 | An owner name with nothing usable is refused | pass | 0.10s |
| US01 | An empty owner name is refused | pass | 0.08s |
| US01 | A folder that is not a repository is refused | pass | 0.04s |
| US01 | An unknown Base Branch is refused | pass | 0.09s |
| US01 | A repository on no branch needs a named Base Branch | pass | 0.10s |
| US01 | A second Worktree for the same branch is refused | pass | 0.16s |
| US01 | Two Worktrees in one repository get different identifiers | pass | 0.17s |
| US01 | A folder inside the repository stands for the repository | pass | 0.13s |
| US02 | The ignore line is added on create | pass | 0.14s |
| US02 | The ignore line is never duplicated | pass | 0.17s |
| US02 | Other ignore lines are kept | pass | 0.13s |
| US02 | A missing private ignore list is created | pass | 0.13s |
| US03 | Worktrees are listed oldest first with their details | pass | 0.20s |
| US03 | A repository with no Worktrees lists nothing | pass | 0.08s |
| US03 | Only the named repository's Worktrees are listed | pass | 0.24s |
| US04 | A clean Worktree is removed with its branch | pass | 0.18s |
| US04 | A changed tracked file blocks removal | pass | 0.18s |
| US04 | A new untracked file blocks removal | pass | 0.14s |
| US04 | A forced removal discards unsaved edits | pass | 0.17s |
| US04 | A Worktree whose folder was deleted by hand is still removed | pass | 0.17s |
| US04 | An unknown identifier is refused | pass | 0.07s |
| US05 | A Worktree whose folder disappeared is forgotten | pass | 0.24s |
| US05 | A Worktree whose folder still exists is kept | pass | 1.15s |
| US05 | An interval of zero turns clean-up off | pass | 1.19s |
| US05 | The master switch turns all background work off | pass | 1.28s |
| US06 | Worktrees survive a restart with records on disk | pass | 0.18s |
| US06 | A throwaway Daemon forgets its Worktrees on restart | pass | 0.17s |
| US07 | The create command reports the new Worktree | pass | 0.15s |
| US07 | The create command accepts a Base Branch | pass | 0.15s |
| US07 | The list command shows the Worktrees | pass | 0.31s |
| US07 | The remove command removes the Worktree | pass | 0.22s |
| US07 | The remove command shows a refusal | pass | 0.15s |
| US07 | The remove command with force discards edits | pass | 0.18s |
| US07 | No running Daemon is reported | pass | 0.06s |
| US07 | A missing owner name shows the usage | pass | 0.06s |

No code bugs or test mistakes found; no test was modified.
