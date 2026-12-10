# Acceptance Report — Folder Projects

Run: `go test -tags acceptance ./test/acceptance/... -count=1 -v` on `55afc4f` (round 3), macOS, 2026-12-11. Whole suite: **ok** (784 subtests passed, 0 failed).

Scenarios are taken one by one from `PRD.md` §3; each maps to one subtest of the same name in
`test/acceptance/folder_project_test.go`, which drives only the public entry points of `ARCH.md` §7 (a real Daemon,
in-memory or file SQLite, real git in temporary folders, the agent tools over Connect with Agent Tokens, `ShellService`,
`ChangeService`). US-09 is a screen story: as `ARCH.md` §7 says, its scenarios are verified by the window's unit tests,
named below; the data they draw (repository per agent and worktree, a Project's repositories) is checked here through the RPCs.

| Story | Scenario | Test | Result |
|---|---|---|---|
| US-01 | A folder with no repository becomes a Project | `TestFolderProject_RegisterAnyFolder` | PASS (0.05s) |
| US-01 | A folder holding several repositories becomes one Project | `TestFolderProject_RegisterAnyFolder` | PASS (0.12s) |
| US-01 | A folder inside a repository is kept as chosen | `TestFolderProject_RegisterAnyFolder` | PASS (0.09s) |
| US-01 | A repository's top folder is registered as before | `TestFolderProject_RegisterAnyFolder` | PASS (0.09s) |
| US-01 | A folder that does not exist cannot be registered | `TestFolderProject_RegisterAnyFolder` | PASS (0.03s) |
| US-01 | A Project name that cannot name a folder is refused | `TestFolderProject_RegisterAnyFolder` | PASS (0.40s) |
| US-01 | ↳ example `api/web` | same, subtest `api/web` | PASS (0.10s) |
| US-01 | ↳ example `api\web` | same, subtest `api\web` | PASS (0.10s) |
| US-01 | ↳ example `.` | same, subtest `.` | PASS (0.10s) |
| US-01 | ↳ example `..` | same, subtest `..` | PASS (0.10s) |
| US-02 | A folder inside an existing Project is refused | `TestFolderProject_FoldersNeverContainOneAnother` | PASS (0.13s) |
| US-02 | A folder holding an existing Project is refused | `TestFolderProject_FoldersNeverContainOneAnother` | PASS (0.12s) |
| US-02 | The same folder cannot be registered twice | `TestFolderProject_FoldersNeverContainOneAnother` | PASS (0.11s) |
| US-02 | Folders sharing the start of their name do not contain one another | `TestFolderProject_FoldersNeverContainOneAnother` | PASS (0.13s) |
| US-03 | A repository deep inside the folder is found | `TestFolderProject_RepositoriesAreFound` | PASS (0.16s) |
| US-03 | A repository created after registration is found | `TestFolderProject_RepositoriesAreFound` | PASS (0.17s) |
| US-03 | Worktrees are never taken for repositories | `TestFolderProject_RepositoriesAreFound` | PASS (0.18s) |
| US-03 | Hidden folders and installed-dependency folders are not searched | `TestFolderProject_RepositoriesAreFound` | PASS (0.24s) |
| US-03 | No search goes inside a repository already found | `TestFolderProject_RepositoriesAreFound` | PASS (0.19s) |
| US-03 | The repository holding a Project's folder belongs to the Project | `TestFolderProject_RepositoriesAreFound` | PASS (0.09s) |
| US-04 | With no place named, the worktree is of the lead's own repository | `TestFolderProject_WorktreeAtAPlace` | PASS (0.41s) |
| US-04 | The lead names another repository of the Project | `TestFolderProject_WorktreeAtAPlace` | PASS (0.45s) |
| US-04 | A lead in no repository names a repository | `TestFolderProject_WorktreeAtAPlace` | PASS (0.42s) |
| US-04 | Naming a folder inside a repository starts the agent in that folder | `TestFolderProject_WorktreeAtAPlace` | PASS (0.41s) |
| US-04 | A lead in no Project Repository must name one | `TestFolderProject_WorktreeAtAPlace` | PASS (0.34s) |
| US-04 | A Project with no repository has no worktrees | `TestFolderProject_WorktreeAtAPlace` | PASS (0.23s) |
| US-04 | An agent in a Project with no repository can still work in its folder | `TestFolderProject_WorktreeAtAPlace` | PASS (0.22s) |
| US-04 | A place outside the Project is refused | `TestFolderProject_WorktreeAtAPlace` | PASS (0.33s) |
| US-04 | A place that leads outside the Project through a link is refused | `TestFolderProject_WorktreeAtAPlace` | PASS (0.36s) |
| US-04 | The Developer cuts a worktree at a place the same way | `TestFolderProject_WorktreeAtAPlace` | PASS (0.23s) |
| US-05 | A branch that does not exist is started from the base | `TestFolderProject_WorktreeByBranch` | PASS (0.47s) |
| US-05 | A branch that exists on this machine is taken over as it is | `TestFolderProject_WorktreeByBranch` | PASS (0.47s) |
| US-05 | A branch only on the shared remote becomes a local branch following it | `TestFolderProject_WorktreeByBranch` | PASS (0.61s) |
| US-05 | A branch in use in the repository's own folder is refused | `TestFolderProject_WorktreeByBranch` | PASS (0.38s) |
| US-05 | A branch in use in another worktree is refused | `TestFolderProject_WorktreeByBranch` | PASS (0.48s) |
| US-05 | Joining the worktree that already has the branch | `TestFolderProject_WorktreeByBranch` | PASS (0.45s) |
| US-05 | With no branch named, Cajex makes up a new branch | `TestFolderProject_WorktreeByBranch` | PASS (0.41s) |
| US-05 | A branch name that is not valid is refused | `TestFolderProject_WorktreeByBranch` | PASS (0.34s) |
| US-05 | A branch name that would lead outside the Worktree Home is refused | `TestFolderProject_WorktreeByBranch` | PASS (0.34s) |
| US-05 | A lead on no branch starts from the branch the repository is on | `TestFolderProject_WorktreeByBranch` | PASS (0.46s) |
| US-05 | A named base wins | `TestFolderProject_WorktreeByBranch` | PASS (0.46s) |
| US-05 | A taken-over branch shows its Changes against its base | `TestFolderProject_WorktreeByBranch` | PASS (0.35s) |
| US-06 | By default worktrees are kept under the Cajex Home | `TestFolderProject_WorktreeHome` | PASS (0.22s) |
| US-06 | A repository deeper in the Project keeps its place in the path | `TestFolderProject_WorktreeHome` | PASS (0.26s) |
| US-06 | The Developer chooses the Worktree Home | `TestFolderProject_WorktreeHome` | PASS (0.19s) |
| US-06 | Worktrees made before the Worktree Home changed stay where they are | `TestFolderProject_WorktreeHome` | PASS (0.33s) |
| US-07 | Clean-up deletes a started branch whose work is on its base | `TestFolderProject_OnlyStartedBranchesAreDeleted` | PASS (0.32s) |
| US-07 | Clean-up keeps a taken-over branch | `TestFolderProject_OnlyStartedBranchesAreDeleted` | PASS (1.29s) |
| US-07 | Removing a worktree on a taken-over branch keeps the branch | `TestFolderProject_OnlyStartedBranchesAreDeleted` | PASS (0.28s) |
| US-07 | Clean-up never reclaims a taken-over branch, even under the Cajex branch prefix | `TestFolderProject_OnlyStartedBranchesAreDeleted` | PASS (1.77s) |
| US-07 | Removing a worktree on a started branch deletes the branch as before | `TestFolderProject_OnlyStartedBranchesAreDeleted` | PASS (0.22s) |
| US-08 | A message reaches an agent working in another repository | `TestFolderProject_AgentsWorkTogether` | PASS (0.53s) |
| US-08 | The team list shows every agent of the Project with its repository | `TestFolderProject_AgentsWorkTogether` | PASS (0.55s) |
| US-08 | Agents of another Project stay unknown | `TestFolderProject_AgentsWorkTogether` | PASS (0.48s) |
| US-09 | An Agent Tile names its Project Repository | window unit tests (below) | PASS |
| US-09 | An agent in no repository shows no repository | window unit tests (below) | PASS |
| US-09 | The Worktree Picker groups worktrees by repository | window unit tests (below) | PASS |
| US-09 | A Terminal can be opened in the Project Folder, a Project Repository's folder or a worktree | window unit tests (below) | PASS |
| US-09 | A Project with no repository offers only its folder | window unit tests (below) | PASS |
| US-09 | Review is not offered where there is no repository | window unit tests (below) | PASS |
| US-10 | An existing Project keeps its folder and name | `TestFolderProject_ExistingProjectsKeepWorking` | PASS (0.09s) |
| US-10 | An existing worktree inside its repository keeps working | `TestFolderProject_ExistingProjectsKeepWorking` | PASS (0.47s) |
| US-10 | Clean-up still handles worktrees kept inside repositories | `TestFolderProject_ExistingProjectsKeepWorking` | PASS (0.40s) |
| US-10 | New worktrees of an existing Project go to the Worktree Home | `TestFolderProject_ExistingProjectsKeepWorking` | PASS (0.16s) |
| US-10 | Removing a Project leaves its worktrees | `TestFolderProject_ExistingProjectsKeepWorking` | PASS (0.22s) |

Review follow-ups (guards beyond the PRD):

| Guard | Result |
|---|---|
| A worktree can be cut where a removed worktree left an empty folder | PASS (0.33s) |
| A Project registered again adopts the worktrees it holds | PASS (0.26s) |
| A repository the Project does not list cannot be a place to cut from | PASS (0.37s) |
| An owner name that makes no branch is fine when the branch is named | PASS (0.21s) |

## Performance (NFR: ≤ 1 s for a Project Folder of 10,000 searched folders)

Not a gate (a wall-clock assertion would flake on CI): `go test -run '^$' -bench TenThousand ./internal/infrastructure/git/`
runs `BenchmarkProjectRepositories_TenThousandFolders` — `ProjectUseCase.Repositories` with the real proxy over 100 × 100
folders holding two repositories. Result on the author's machine (macOS, Apple silicon): **~0.17 s per search**
(172,653,842 ns/op); the reviewer measured 0.15–0.21 s.

US-09 screen scenarios (unit tests, `go test ./tui/...`, all passing):

| Scenario | Test |
|---|---|
| An Agent Tile names its Project Repository | `tui.TestAgentsPage_StartAndReview/An_Agent_Tile_names_its_Project_Repository_before_its_branch`, `tui/window.TestWindowDomain_TileTitle_Repositories` (Tile Layout unchanged: `tui/agents.TestTileLayout*`) |
| An agent in no repository shows no repository | `tui/window.TestWindowDomain_TileTitle_Repositories/An_agent_in_no_repository_shows_no_repository_and_no_branch` |
| The Worktree Picker groups worktrees by repository | `tui/review.TestWorktreePickerDomain/The_Worktree_Picker_groups_worktrees_by_repository` |
| A Terminal can be opened in the Project Folder, a Project Repository's folder or a worktree | `tui/terminals.TestPlaceChooserDomain_Repositories/A_Terminal_can_be_opened_in_the_Project_Folder,_...`; opening at a repository's place: `internal/shell.TestShellUseCase_Open`, `tui/client.TestShellProxy_Commands` |
| A Project with no repository offers only its folder | `tui/terminals.TestPlaceChooserDomain_Repositories/A_Project_with_no_repository_offers_only_its_folder` |
| Review is not offered where there is no repository | `tui.TestAgentsPage_StartAndReview/Review_is_not_offered_where_there_is_no_repository` |

## Earlier acceptance tests changed by this feature

Old scenarios whose behaviour this feature changes on purpose were updated to the new rules (the old PRDs carry a
"superseded in part" note): `TestProject_Register` (a folder inside a repository is kept as chosen; a plain folder
can be registered; "folder does not exist"), `TestProject_Uniqueness` ("folder lies inside the Project shop"),
`TestProject_OpenClose` ("the Project's folder is missing"), `TestProject_CommandLine` (relative folder kept as
chosen), `TestWorktree_US01_Create` (worktree folder under the Worktree Home; a folder in no Project or in a Project
with no repository is refused), `TestWorktree_US02_IgnoreLine` (the private ignore list is left untouched), and the
worktree, merge and Clean-up helpers now register the repository as a Project first (worktrees are cut from Project
Repositories). All pass in the run above.
