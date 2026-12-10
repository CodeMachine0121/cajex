# Contract Traceability Matrix — Folder Projects

Contract: PRD.md (v1.0)
Design map: ARCH.md
Implementation: branch `cajex/folder-imple`, HEAD `ed44e1a` (reviewed by a different model from the author)
Oracle: Acceptance Criteria (59 scenarios) plus Core Business Rules (6), NFR (2) and Edge Cases (3) = 70 clauses

## Method and ceiling

Static conformance audit. For each clause the expected outcome was written from the PRD text first; then the acceptance test (or the unit test AC-REPORT.md names for the US-09 screen scenarios) was read to see whether its assertions pin that outcome, and the production path was read to see whether it produces it. The full suite was run once only as a sanity check (`go build`, `go vet`, `go test ./...`, `go test -race` on worktree/project/orchestrator/shell, `golangci-lint`, `gosec` outside `gen/`: all clean); no verdict rests on pass/fail. No new probes were written.

Jev (external decision model): **not run**. The audit would send project source to an outside service, which this project's privacy rule forbids without the owner's explicit ask. Jev columns read `not run`; Status comes from the shadow verdict.

Test audit / Code audit are the shadow verdict. Acceptance file: `test/acceptance/folder_project_test.go` (`folder_project_test.go` below).

## Clauses

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-01.1 | A folder with no repository becomes a Project | Project "notes" exists with folder ~/notes and no repository | project/usecase.go:37-70; place_usecase.go:23-42 | folder_project_test.go RegisterAnyFolder/no-repository (asserts name, root, empty repos) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-01.2 | A folder holding several repositories becomes one Project | Project "workspace"; repositories backend, frontend | usecase.go Register; git/repository_proxy.go:77-110 | folder_project_test.go RegisterAnyFolder/several (asserts exact place list) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-01.3 | A folder inside a repository is kept as chosen | Project at ~/work/shop/src; none at ~/work/shop | usecase.go:47 ResolveFolder (no TopLevel widening) | folder_project_test.go RegisterAnyFolder/inside-repository (asserts root and no shop Project) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-01.4 | A repository's top folder is registered as before | Project shop; one repository, the folder itself | place_usecase.go:24-27 | folder_project_test.go RegisterAnyFolder/top-folder (asserts place "." and folder) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-01.5 | A folder that does not exist cannot be registered | Refused "folder does not exist"; no Project | git/repository_proxy.go:58-67; domain.go:15 | folder_project_test.go RegisterAnyFolder/missing (asserts code, text, empty list) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-02.1 | A folder inside an existing Project is refused | Refused "lies inside the Project workspace"; only workspace remains | usecase.go:55-63; folder_domain.go:34-46 | folder_project_test.go FoldersNeverContain/inside (text + names) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-02.2 | A folder holding an existing Project is refused | Refused "holds the Project backend"; only backend remains | usecase.go:55-63 | folder_project_test.go FoldersNeverContain/holds (text + names) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-02.3 | The same folder cannot be registered twice | Refused "already registered" | usecase.go:57-58 | folder_project_test.go FoldersNeverContain/same (text) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-02.4 | Folders sharing the start of their name do not contain one another | ~/workspace-v2 registers | folder_domain.go:68-75 (separator-terminated prefix) | folder_project_test.go FoldersNeverContain/sharing-start (asserts success + root) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-03.1 | A repository deep inside the folder is found | services/api listed | git/repository_proxy.go:77-110 | folder_project_test.go RepositoriesAreFound/deep | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-03.2 | A repository created after registration is found | docs-site listed; same Project id | place_usecase.go:14-20 (no cache) | folder_project_test.go RepositoriesAreFound/after-registration (asserts id unchanged) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-03.3 | Worktrees are never taken for repositories | repositories backend, frontend only, with a worktree kept in ~/workspace/.trees | repository_proxy.go:96-103 (hidden, excluded folder) + isOwnRepository:119-129 | folder_project_test.go RepositoriesAreFound/worktrees (exact list) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-03.4 | Hidden folders and installed-dependency folders are not searched | neither node_modules/some-package nor .cache/tool listed | search_vo.go:4; repository_proxy.go:96-99 | folder_project_test.go RepositoriesAreFound/hidden (NotContains x3 + exact list) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-03.5 | No search goes inside a repository already found | backend listed; backend/vendor/lib not | repository_proxy.go:101-104 (SkipDir after find) | folder_project_test.go RepositoriesAreFound/no-search-inside | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-03.6 | The repository holding a Project's folder belongs to the Project | one repository at the folder itself | place_usecase.go:24-27 | folder_project_test.go RepositoriesAreFound/holding (Len 1, place ".") | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-04.1 | With no place named, the worktree is of the lead's own repository | new agent in a worktree of backend | orchestrator/usecase.go:107-135; place_usecase.go:46-95 | folder_project_test.go WorktreeAtAPlace/no-place (git worktree list + team repository) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-04.2 | The lead names another repository of the Project | worktree of frontend | usecase.go:119-125 | folder_project_test.go WorktreeAtAPlace/another | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-04.3 | A lead in no repository names a repository | worktree of backend | place_usecase.go:46-70 | folder_project_test.go WorktreeAtAPlace/no-repo-lead | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-04.4 | Naming a folder inside a repository starts the agent in that folder | whole backend in worktree; agent starts in src | place_usecase.go:91-93; orchestrator/usecase.go:137 | folder_project_test.go WorktreeAtAPlace/folder-inside (README present, cwd == src via dump) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-04.5 | A lead in no Project Repository must name one | refused "this place is not in a repository; name one"; no agent, no worktree | place_usecase.go:72-82 | folder_project_test.go WorktreeAtAPlace/must-name (text + agent count + both repos' worktree lists) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-04.6 | A Project with no repository has no worktrees | refused "this Project has no repository"; no agent | place_usecase.go:74-80 | folder_project_test.go WorktreeAtAPlace/no-repository (text + count) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-04.7 | An agent in a Project with no repository can still work in its folder | new agent works in ~/notes | orchestrator/usecase.go:103 | folder_project_test.go WorktreeAtAPlace/project-folder | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-04.8 | A place outside the Project is refused | refused "outside the Project"; none started; nothing cut | place_usecase.go:66-68 | folder_project_test.go WorktreeAtAPlace/outside (text + count + both repos) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-04.9 | A place that leads outside the Project through a link is refused | refused "outside the Project" | place_usecase.go:61-68 (resolve before bounds) | folder_project_test.go WorktreeAtAPlace/link (text + target repo untouched) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-04.10 | The Developer cuts a worktree at a place the same way | worktree of frontend on feature/login | worktree/usecase.go:51-70 | folder_project_test.go WorktreeAtAPlace/developer (place, branch, git worktree list, HEAD branch) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-05.1 | A branch that does not exist is started from the base | feature/login at develop's tip, worktree on it, origin started | usecase.go:170-216; branch_plan_domain.go:36-41 | folder_project_test.go WorktreeByBranch/start (tip equality + origin) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-05.2 | A branch that exists on this machine is taken over as it is | worktree on feature/login at C; no new branch; taken over | branch_plan_domain.go:35-36; git/worktree_proxy.go:197-206 | folder_project_test.go WorktreeByBranch/take-over (HEAD == C, branch count, origin) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-05.3 | A branch only on the shared remote becomes a local branch following it | local feature/login at R, upstream origin/..., taken over | worktree_proxy.go:170-195,203 | folder_project_test.go WorktreeByBranch/remote (tip, upstream, origin) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-05.4 | A branch in use in the repository's own folder is refused | refused "feature/login is in use in <backend>"; nothing started | usecase.go:226-231; branch_plan_domain.go:33-34 | folder_project_test.go WorktreeByBranch/in-use-folder (text with folder + count + worktree list) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-05.5 | A branch in use in another worktree is refused | refused, naming that worktree's folder | worktree_proxy.go:282-302 | folder_project_test.go WorktreeByBranch/in-use-worktree (text with folder) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-05.6 | Joining the worktree that already has the branch | new agent in the same worktree | orchestrator/usecase.go:139-160 | folder_project_test.go WorktreeByBranch/joining (directory equality) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-05.7 | With no branch named, Cajex makes up a new branch | branch starts "cajex/"; started | worktree/usecase.go:171-181; domain.go MadeUpBranch | folder_project_test.go WorktreeByBranch/made-up (prefix + origin) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-05.8 | A branch name that is not valid is refused | refused "not a valid branch name"; nothing started | git/worktree_proxy.go:157-168 | folder_project_test.go WorktreeByBranch/invalid (text + count + worktree list) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-05.9 | A branch name that would lead outside the Worktree Home is refused | refused "not a valid branch name"; nothing outside the home | git IsValidBranchName (".." is invalid) then home_domain.go:24-32 | folder_project_test.go WorktreeByBranch/escape (text + NoDirExists) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-05.10 | A lead on no branch starts from the branch the repository is on | feature/login at develop's tip; base develop | worktree/usecase.go:154-159 | folder_project_test.go WorktreeByBranch/no-branch-lead (tip + team base) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-05.11 | A named base wins | feature/login at main's tip | usecase.go:160-168 | folder_project_test.go WorktreeByBranch/named-base (tip + base) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-05.12 | A taken-over branch shows its Changes against its base | Changes = login.txt only | change/usecase.go:34; recorded BaseBranch | folder_project_test.go WorktreeByBranch/changes (exact path list) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-06.1 | By default worktrees are kept under the Cajex Home | <home>/worktrees/workspace/backend/feature/login; repo untouched incl. exclude list | home_domain.go:24-32; daemon.go:430-449 | folder_project_test.go WorktreeHome/default (path, exclude bytes, status --ignored, no .worktrees) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-06.2 | A repository deeper in the Project keeps its place in the path | <home>/workspace/services/api/fix-1 | home_domain.go:25 | folder_project_test.go WorktreeHome/deeper | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-06.3 | The Developer chooses the Worktree Home | ~/trees/workspace/backend/feature/login | daemon/domain.go:80-86; daemon.go:335 | folder_project_test.go WorktreeHome/chosen | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-06.4 | Worktrees made before the Worktree Home changed stay where they are | listed under old home; Changes shown; Terminal starts there | stored CheckoutPath (entity.go; sqlite ListByProject) | folder_project_test.go WorktreeHome/before-change (restart on file DB; list, changes, shell cwd) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-07.1 | Clean-up deletes a started branch whose work is on its base | worktree forgotten; branch deleted | garbage_collection_usecase.go:70-107 | folder_project_test.go OnlyStarted/cleanup-started (polls both) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-07.2 | Clean-up keeps a taken-over branch | worktree forgotten; branch exists | garbage_collection_usecase.go:71-74 | folder_project_test.go OnlyStarted/cleanup-taken-over (forgotten, then branch exists after 1 s) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-07.3 | Removing a worktree on a taken-over branch keeps the branch | folder gone; branch exists with all changes | worktree/usecase.go:346-353 | folder_project_test.go OnlyStarted/remove-taken-over (NoDirExists, branch, tip equality) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-07.4 | Removing a worktree on a started branch deletes the branch as before | folder and branch gone | usecase.go:350-354 | folder_project_test.go OnlyStarted/remove-started | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-08.1 | A message reaches an agent working in another repository | ui-dev reads the message | orchestrator SendMessage (unchanged Project scope) | folder_project_test.go AgentsWorkTogether/message (inbox bodies equal) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-08.2 | The team list shows every agent of the Project with its repository | api-dev backend, ui-dev frontend, lead none | orchestrator/usecase.go:230-262 | folder_project_test.go AgentsWorkTogether/team-list (exact map) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-08.3 | Agents of another Project stay unknown | refused as unknown agent | SendMessage project scope | folder_project_test.go AgentsWorkTogether/other-project (CodeNotFound, "agent not found") | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-09.1 | An Agent Tile names its Project Repository | title shows frontend before feature/login; layout by Root Agent | tui/window/domain.go:210-232; agents_page_view.go:79-84 | tui TestAgentsPage_StartAndReview/names-before-branch; window TestWindowDomain_TileTitle_Repositories (Repository+Branch struct); TestTileLayout* | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-09.2 | An agent in no repository shows no repository | no repository, no branch | window/domain.go:219-231 | window TestWindowDomain_TileTitle_Repositories/no-repository (TileTitleVo{Root:true}) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-09.3 | The Worktree Picker groups worktrees by repository | headings backend, frontend | review/picker.go:35-83 | review/file_list_test.go:230-250 (owners order + headings) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-09.4 | A Terminal can be opened in the Project Folder, a Project Repository's folder or a worktree | rows: project folder, backend, its worktrees, frontend, its worktrees | terminals/place_chooser.go:48-95; shell/usecase.go:104-124 | place_chooser_test.go:102-115 (exact rows); shell TestShellUseCase_Open | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-09.5 | A Project with no repository offers only its folder | only ~/notes | place_chooser.go | place_chooser_test.go:116-122 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-09.6 | Review is not offered where there is no repository | notice "this agent works in no repository" | window ErrNoRepository; tui d key | tui/agents_page_test.go:970-978 (bottom line) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-10.1 | An existing Project keeps its folder and name | opens with folder and name; one repository, itself | usecase.go:121-130; place_usecase.go | folder_project_test.go ExistingProjects/project (real pre-change schema) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-10.2 | An existing worktree inside its repository keeps working | Changes list the file; Terminal in folder; shared agent in same folder | worktree/usecase.go:255-283 AdoptLegacy; stored CheckoutPath; orchestrator worktreeOf | folder_project_test.go ExistingProjects/worktree (all three Thens) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-10.3 | Clean-up still handles worktrees kept inside repositories | forgotten and branch deleted | domain.go:OwnsBranch ("" = started) | folder_project_test.go ExistingProjects/cleanup | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-10.4 | New worktrees of an existing Project go to the Worktree Home | <home>/shop/fix-2 | home_domain.go:25 (place "." collapses) | folder_project_test.go ExistingProjects/new | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| AC-10.5 | Removing a Project leaves its worktrees | Project gone; folder still exists | Unregister (no worktree removal) | folder_project_test.go ExistingProjects/removing | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| BR-1 | Project Folder: any existing folder, kept as chosen; unique; none contains another (after following links) | as US-01/02 | usecase.go:47-63 | AC-01/02 tests | asserts-oracle (partial) | produces-oracle | not run | not run | 🟡 partial | accept (note) |
| BR-2 | Project Repositories: Project Folder itself when in a repository, plus repositories below; hidden/dependency folders skipped; no search inside a found repository; Worktree Home never searched | as US-03 | place_usecase.go:23-42; repository_proxy.go | AC-03 tests + repository_proxy_test.go | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| BR-3 | Place: inside the Project Folder after links; must belong to a repository to cut a worktree | as US-04 | place_usecase.go:46-95 | AC-04.8/.9 + place_usecase_test.go | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| BR-4 | Branch: valid name that keeps the worktree inside the Worktree Home; one branch in use in at most one place | as US-05 | usecase.go:128-139,191; home_domain.go | AC-05.4/.5/.8/.9 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| BR-5 | Deletion: only a Started Branch is ever deleted (worktree removal, Worktree Clean-up). A Taken-over Branch is never deleted | taken-over branch survives every removal path, now and later | usecase.go:350; garbage_collection_usecase.go:71,111-156 | AC-07.2/.3 | shallow (no test for the later round) | diverges | not run | not run | 🔴 violation | escalate (violation) |
| BR-6 | Collaboration boundary unchanged: the Project; Worktree Home chosen at Daemon start only; agents cannot choose it | as before | token claims ProjectID (usecase.go:97,123); --worktree-home flag only | AC-08.3 + orchestrator unit tests | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| NFR-1 | Performance: repositories of a folder with 10,000 folders in <= 1 s; screens show the last known list while a search runs | search <= 1 s | repository_proxy.go WalkDir; tui 30 s refresh | none (no benchmark or large-tree test) | no-test | produces-oracle | not run | not run | 🟡 partial | accept (note) |
| NFR-2 | Security: Developer Only registration and Worktree Home; agents name places only inside their Project after links; nothing created outside the Worktree Home from a branch name; Worktree Home owner-only | as stated | place_usecase.go:61-68; home_domain.go; daemon.go:430-449 | AC-04.8/.9, AC-05.9, cmd/cajex/daemon_test.go TestPrepareWorktreeHome | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| EC-1 | Project Folder disappears: opening refused "the Project's folder is missing"; nothing deleted | refusal text | usecase.go:128-130 | acceptance/project_test.go:405 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| EC-2 | Spawn fails after the worktree was cut: worktree and Started Branch removed; Taken-over Branch kept | as stated | orchestrator/usecase.go:165-188; worktree usecase.go:206-214,350 | worktree/usecase_test.go:274-295 (store failure); orchestrator/usecase_test.go (Remove Force) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |
| EC-3 | Repository disappears while a worktree exists: shown as unreachable and kept | worktree kept | garbage_collection_usecase.go:58-61 | garbage_collection_usecase_test.go:92 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | accept |

## Notes on non-trivial rows

- **AC-03.3** — The acceptance Home is a hidden folder, so the test also passes on the hidden-name rule alone; the excluded-folder rule is pinned by the unit test git/repository_proxy_test.go:142-185 (non-hidden `trees`).
- **AC-05.9** — The refusal in the acceptance run comes from git's name check; WorktreeHomeDomain's own prefix guard is exercised only by worktree/domain_test.go (defence in depth).
- **BR-1** — Containment is enforced at Register only. A pre-change database may hold nested Projects (two repositories, one inside the other); nothing flags or refuses them after the upgrade (REVIEW-REPORT N8).
- **BR-3** — Locate is broader than BR-2 (hidden, skipped, nested repositories are accepted as places); see REVIEW-REPORT N4.
- **BR-5** — Clean-up's second step reclaims any `cajex/`-prefixed branch with no worktree record whose content is on the default branch, whatever its origin. A branch taken over under `cajex/` loses its record (Remove or step 1) and is deleted by a later round (REVIEW-REPORT N1). ARCH §8 accepted this; PRD §4 says never. Owner decision needed.
- **NFR-1** — No test pins the 1 s target. ListAgents repeats the search per agent in no repository (REVIEW-REPORT N5).

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| `cmd/cajex/project.go` `repos` action, `ListProjectRepositories` RPC | Lists a Project's repositories from the CLI and the TUI | Not a PRD scenario, but named in ARCH §4 and the BRIEF's data needs; undocumented in PRD (add a clause or leave as ARCH-only) |
| `project/place_usecase.go:97-113` `ContainingProject` | Finds the Project holding a folder for `cajex worktree create` | ARCH-mapped (AC-04.10); fine |
| `worktree/home_domain.go:19` `Folder()` | Returns the Worktree Home | Used only by its own unit test (dead in production; REVIEW-REPORT N9) |
| `shell` ErrPlaceAmbiguous / ErrRepositoryNotInProject | Refusals for the Terminal at a repository place | Support AC-09.4; no Out-of-Scope item touched |

No orphan matches an Out of Scope item (no cross-repository merge, no moving of old worktrees, no rename of a Project, no one branch in two places beyond the in-use refusal).

## Summary

- Conforms: 67/70 clauses ✅ (96%)
- Violations: BR-5 🔴 (Clean-up reclaim of a taken-over `cajex/` branch; ARCH §8 accepted, PRD says never)
- Mis-asserted: none
- Partial: BR-1 🟡 (legacy nested Projects), NFR-1 🟡 (no test for the 1 s target)
- Gaps: none
- Unclear: none
- Orphans: 4 (none against Out of Scope)
- Jev: not run (external service; project code is private)
- Needs James: BR-5 (accept the documented `cajex/` namespace exception and amend the PRD, or stop reclaiming taken-over branches)

Acceptance scenarios alone: 59/59 conform (AC-09.x through unit tests, as ARCH §7 states).

---

# Round 2

Implementation: branch `cajex/folder-imple`, HEAD `963fafe` (code identical to `af86869`; docs-only after `dd44036` / `9f12633`). Reviewed by a different model from the author, over `git diff ed44e1a..HEAD`.
Oracle: PRD now has 60 Acceptance scenarios (one new: "Clean-up never reclaims a taken-over branch, even under the Cajex branch prefix"), 6 Business Rules, 2 NFR, 3 Edge Cases = **71 clauses**.

Method and ceiling as in Round 1 (static audit, oracle written from the PRD text before reading code or tests; Jev not run for the same privacy reason). Corroboration run: `go build ./...`, `go vet ./...`, `go test ./internal/... ./cmd/...` (all ok), `golangci-lint run` (0 issues), and the two acceptance tests mapped to the clauses below (`TestFolderProject_OnlyStartedBranchesAreDeleted`, `TestFolderProject_ReviewFollowUps`: ok). No verdict rests on pass/fail.

## Re-verified clauses

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev | Status | Route |
|----|--------|------------------------|------|------|------------|------------|-----|--------|-------|
| AC-07.5 (new) | Clean-up never reclaims a taken-over branch, even under the Cajex branch prefix: user's own `cajex/spike` taken over, worktree removed by the Developer, work already on the Default Branch; Clean-up runs; `cajex/spike` still exists | the branch survives a later Clean-up round after its record is gone | `worktree/garbage_collection_usecase.go` (no `DeleteBranch`, no prefix listing; it only visits repositories of recorded worktrees); `worktree/usecase.go:359` delete gated by `OwnsBranch()`; `BranchesWithPrefix` removed from proxy, interface and mock | `folder_project_test.go:822-838`: branch made with `git branch cajex/spike`, worktree cut on it (asserts `taken_over`), removed through `RemoveWorktree` (record gone), asserts `main` and `cajex/spike` tips are equal (so the Given "work already on the Default Branch" holds), Clean-up interval 200 ms via `CAJEX_WORKTREE_GC_INTERVAL` (the same variable the other Clean-up tests rely on), sleeps 1.5 s (about 7 rounds), asserts the branch exists. It would fail on the Round 1 code (the old second step deleted exactly this branch). Unit twin: `garbage_collection_usecase_test.go:257-290` (no `DeleteBranch` call, no `List` of Projects) | asserts-oracle | produces-oracle | not run | ✅ conforms | accept |
| BR-5 | Deletion: only a Started Branch is ever deleted (worktree removal, Worktree Clean-up). A Taken-over Branch is never deleted | taken-over branch survives every removal path, now and later | every `DeleteBranch` call site: `usecase.go:213` (rollback, gated by `OwnsBranch`), `usecase.go:359` (gated); Clean-up has none | AC-07.2/.3/.5 | asserts-oracle (the "later round" is now pinned by AC-07.5) | produces-oracle | not run | ✅ conforms | accept |
| BR-1 | Project Folder: any existing folder, kept as chosen; unique; none contains another (after following links) | as US-01/02; a Project made before the rule that nests another is flagged and resolves to the inner | `project/usecase.go:47-95` (Register refuses same / inside / holds); `place_usecase.go:124-148` (innermost wins), `:150-165` (`ReportNestedProjects` logs each outer/inner pair; called once at start, `cmd/cajex/daemon.go:246`) | `usecase_test.go` `TestProjectUseCase_ReportNestedProjects` (one warning for the nested pair, none for `shop-v2`), `place_usecase_test.go:356-374` (innermost whatever the listing order) | asserts-oracle | produces-oracle | not run | ✅ conforms (legacy nesting is tolerated by design, logged, and resolved to the inner Project) | accept |
| NFR-1 | Performance: repositories of a folder with 10,000 folders in <= 1 s; screens show the last known list while a search runs | search <= 1 s | `git/repository_proxy.go` WalkDir; `ListAgents` now does one search for the whole team (`orchestrator/usecase.go:249-274`, `RepositoryPlaces` `place_usecase.go:98-120`); `Locate` searches once per call (spawn path and CLI create only) | none: no test or benchmark pins the target | no-test | produces-oracle | not run | 🟡 partial | accept (note) |
| BR-3 | Place: inside the Project Folder after links; must belong to a repository to cut a worktree | a place the Project does not list (hidden, dependency, nested repository, linked worktree) is refused | `place_usecase.go:73-93` (`Locate` accepts only a top folder `Repositories` lists) | `folder_project_test.go` ReviewFollowUps "A repository the Project does not list cannot be a place to cut from" (asserts the refusal text and that the nested repository got no worktree); `place_usecase_test.go` | asserts-oracle | produces-oracle | not run | ✅ conforms (Round 1 note about a broader `Locate` is closed) | accept |

## Other clauses the Round 2 diff touches (re-read, unchanged verdict)

| ID | What changed | Result |
|----|--------------|--------|
| AC-04.1, AC-04.3, AC-04.5, AC-04.6, AC-04.10 | `Locate` now always runs the search (`place_usecase.go:73-93`); the order of refusals is kept: no repository in the Project, then place not in a repository | ✅ conforms; the oracle texts still come out (`ErrProjectHasNoRepository`, `ErrPlaceNotInRepository`) |
| AC-05.7 | Made-up branch computed only when no branch is named (`worktree/usecase.go:124-131`) | ✅ conforms; ReviewFollowUps "An owner name that makes no branch is fine when the branch is named" covers the other side |
| AC-06.x, AC-07.4 | Empty folders above a removed worktree go up to the Worktree Home (`home_domain.go` `FoldersAbove`, `git/worktree_proxy.go:217-224`); an empty folder is free for a new worktree (`:204-215`) | ✅ conforms; acceptance "A worktree can be cut where a removed worktree left an empty folder" asserts both |
| AC-08.2 | Team list gets each outside agent's repository from one `RepositoryPlaces` call (`orchestrator/usecase.go:249-274`) | ✅ conforms; `usecase_test.go:854-876` (success, empty, failing search) |
| AC-10.2, AC-10.5 | Adoption is by containment, also at every Project registration (`worktree/usecase.go:258-290`, `cmd/cajex/daemon.go:217`) | ✅ conforms; acceptance "A Project registered again adopts the worktrees it holds" |
| AC-01.x / AC-02.x | Project name must be a usable folder name (`project/domain.go:44-56`) | ✅ conforms; no scenario is against it (see REVIEW-REPORT N10 for the missing PRD line) |
| AC-07.1, AC-07.2, AC-10.3 | Clean-up visits only repositories with a recorded worktree | ✅ conforms |

## Orphans (Round 2)

| Code | Description | Verdict |
|------|-------------|---------|
| `worktree/home_domain.go` `Folder()` | removed in this round | closed |
| `project/domain.go:44-56` project name rule (no `/`, `\`, `.`, `..`) | refusal "project name must be usable as a folder name" | not in a PRD scenario or business rule (UL-MAP and ARCH describe it); matches no Out of Scope item; add a PRD line (REVIEW-REPORT N10) |
| `ProjectUseCase.ReportNestedProjects`, `IProjectRegisterListener`, `RepositoryPlaces` | support BR-1 legacy handling, AC-10.2, AC-08.2 | ARCH-mapped; fine |
| Round 1 orphans (`repos` action, `ContainingProject`, shell refusals) | unchanged | as Round 1 |

No orphan matches an Out of Scope item.

## Summary (Round 2, final)

- Conforms: 70/71 clauses ✅ (99%)
- Violations: none (BR-5 closed)
- Mis-asserted: none
- Partial: NFR-1 🟡 (the target holds when measured, no test pins it)
- Gaps: none
- Unclear: none
- Orphans: 1 open (project name rule missing from the PRD), none against Out of Scope
- Jev: not run (external service; project code is private)
- Needs James: none (the BR-5 decision was taken: no reclaim)
- Measured, not asserted: 10,100 folders under a Project Folder with 3 repositories, `cajex project repos` through a real Daemon, 0.15 to 0.21 s end to end (scratch copy, removed).

Acceptance scenarios alone: 60/60 conform (AC-09.x through unit tests, as ARCH §7 states).

# Round 3

Implementation: branch `cajex/folder-imple`, HEAD `215effc`. `git diff 963fafe..HEAD --stat` shows no production code changed (docs, one acceptance file, one benchmark in a unit-test file). Reviewed by a different model from the author. Scope: the new Scenario Outline, the name rule, NFR-1, the N10 docs, and the Round 2 orphan.
Oracle: PRD now has 61 Acceptance scenarios (the new one is an Outline with 4 examples), 7 Business Rules (Display Name added), 2 NFR, 3 Edge Cases = **73 clauses**.
Corroboration run: `go build ./...`, `go vet ./...` (also with the acceptance tag), `golangci-lint run` (0 issues), `go test -tags acceptance ./test/acceptance/ -run TestFolderProject_RegisterAnyFolder -v` (all four example subtests pass), `go test -run '^$' -bench TenThousand ./internal/infrastructure/git/` (0.204 s/op). No verdict rests on pass/fail.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Status |
|----|--------|------------------------|------|------|--------|
| AC-01.6 (new Outline) | Register "~/workspace" with name `api/web`, `api\web`, `.`, `..` | refused with "project name must be usable as a folder name"; no Project exists | `project/domain.go:44-56` (`.`/`..`/`ContainsAny(name, "/\\")` as a Go raw string, one backslash) | `folder_project_test.go:250-261`: one subtest per example; `newWorkspace` gives a real folder named `workspace`; `requireRefusal` asserts code InvalidArgument AND `Contains` the refusal text; then `assert.Empty(listProjects)`. The backslash example is a Go raw string, one backslash. Fresh rig per example, so "no Project exists" is meaningful. Unit twin `domain_test.go:23-27` covers the same four. | ✅ conforms |
| BR Display Name | name may not hold `/` or `\`, nor be `.`/`..`; chosen or taken from the folder | refused | PRD §4 text matches the code exactly | as above (folder-derived names are covered only by the domain rule, the same line) | ✅ conforms |
| NFR-1 | <= 1 s for 10,000 searched folders | holds; no gating wall-clock test (lead's decision) | `git/repository_proxy.go` walk | `BenchmarkProjectRepositories_TenThousandFolders` exists in `repository_proxy_test.go`, runs only with `-bench` (0 benchmark lines in `go test -v`), asserts only the result (2 repositories); AC-REPORT "Performance" records ~0.17 s and the PRD records 0.15-0.21 s; reviewer re-measured 0.204 s | ✅ conforms (measured, non-gating by decision) |
| N10 docs | UL-MAP row shows one backslash; PRD carries the rule | | `.sdd/UL-MAP.md:24` reads `\` | PRD §4 + Outline | ✅ closed |

Orphans (Round 3): the Round 2 orphan (name rule not in the PRD) is **closed**. None open.

## Summary (Round 3, final)

- Conforms: 73/73 clauses (100%)
- Violations: none. Mis-asserted: none. Partial: none (NFR-1 closed by measurement plus benchmark). Gaps: none. Unclear: none.
- Orphans: 0 open.
