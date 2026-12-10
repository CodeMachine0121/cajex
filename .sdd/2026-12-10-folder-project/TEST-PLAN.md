# Test Plan — Folder Projects

Mode: code-first. Oracle pinned from `PRD.md` §3 before the build; every expected value below comes from the PRD text.
Acceptance tests (one per Gherkin scenario) are in `test/acceptance/folder_project_test.go`; results in `AC-REPORT.md`.

| Case | Scenario / rule | Expected outcome (from the PRD) | Unit test (component) | Status |
|---|---|---|---|---|
| C1 | Any folder becomes a Project | registered as chosen, links resolved; name = folder name | `project.TestProjectUseCase_Register` | done |
| C2 | Missing folder | refused "folder does not exist" | same | done |
| C3 | Containment | "folder lies inside the Project <n>", "folder holds the Project <n>", "folder already registered"; `workspace-v2` apart | same, `TestProjectFolderDomain_RelationTo` | done |
| C4 | Open needs only the folder | "the Project's folder is missing" | `TestProjectUseCase_OpenCloseListUnregister` | done |
| C5 | Repositories found | `.` when the folder is in a repository, else every repository below, ordered by place | `TestProjectUseCase_Repositories` | done |
| C6 | Search rules | hidden, dependency folders, Worktree Home, inside a repository, links, linked worktrees skipped | `git.TestRepositoryProxy_FindRepositories` | done |
| C7 | Locate a place | repository + sub-folder; refused outside (links followed), in the Worktree Home, in no repository, Project with no repository | `TestProjectUseCase_Locate` | done |
| C8 | Branch plan | missing → started; local → taken over; remote-only → tracked; in use → "<b> is in use in <folder>" | `TestBranchPlanDomain`, `TestWorktreeUseCase_Create` | done |
| C9 | Branch name | invalid or climbing out of the Worktree Home → "not a valid branch name" | `TestWorktreeHomeDomain_CheckoutPath`, `TestWorktreeProxy_IsValidBranchName` | done |
| C10 | Worktree Home layout | `<home>/<project>/<place>/<branch>`, `.` adds nothing; nothing written in the repository | `TestWorktreeHomeDomain_CheckoutPath`, `TestWorktreeUseCase_Create` | done |
| C11 | Only started branches deleted | remove / rollback / Clean-up keep a taken-over branch | `TestWorktreeUseCase_Remove_KeepsATakenOverBranch`, `..._CollectGarbage_FolderProjects`, `TestWorktreeDomain_OwnsBranch` | done |
| C12 | Base default | caller's branch only in the same repository, else the repository's branch; named base wins | `TestOrchestratorUseCase_SpawnAgent_AtAPlace`, `TestSpawnPlanDomain_WorktreeRequest` | done |
| C13 | Spawn place / sub-folder | worktree of the named repository; agent starts in the matching folder | same | done |
| C14 | Team list repository | worktree's place, else the repository holding the folder, else empty | `TestOrchestratorUseCase_ListAgents` | done |
| C15 | Terminal places | project folder, repository folder (by place), worktree | `TestShellUseCase_Open`, `TestShellUseCase_ProjectOpened…` | done |
| C16 | Changes by Project | a worktree of another Project is unknown | `change.TestChangeUseCase_Resolve` | done |
| C17 | Legacy adoption | record with no Project gets the Project whose folder is its repository, place `.` | `TestWorktreeUseCase_AdoptLegacy` | done |
| C18 | Worktree Home setting | `--worktree-home` > `CAJEX_WORKTREE_HOME` > `<home>/worktrees` (owner-only) | `daemon.TestHomeDomain_WorktreeHome`, `cmd.TestPrepareWorktreeHome` | done |
| C19 | Screens (US-09) | tile "frontend · feature/login"; no repository → no repository, no branch; picker headings; chooser rows; "this agent works in no repository" | `tui/window`, `tui/review`, `tui/terminals`, `tui.TestAgentsPage_StartAndReview` | done |
