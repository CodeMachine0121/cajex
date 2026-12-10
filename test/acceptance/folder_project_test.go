//go:build acceptance

package acceptance

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	shellv1 "github.com/CodeMachine0121/cajex/gen/cajex/shell/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/shell/v1/shellv1connect"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
)

// Folder Projects: any folder is a Project, its repositories are found by themselves, and worktrees are cut at a place,
// on a branch, and kept under the Worktree Home. The screen scenarios of US-09 are covered by the window's unit tests
// (tui/window, tui/review, tui/terminals, tui); their data (the repository of each agent and worktree, the
// repositories of a Project) is checked here through the RPCs.

// ---- rig ---------------------------------------------------------------------------------------

type folderRig struct {
	*orchRig
	worktrees worktreev1connect.WorktreeServiceClient
	changes   changev1connect.ChangeServiceClient
	shells    shellv1connect.ShellServiceClient
}

// newFolderRig starts a Daemon with the fake `claude`, /bin/sh as the Terminal shell, and the extra settings given.
func newFolderRig(t *testing.T, extraEnv ...string) *folderRig {
	t.Helper()
	return newFolderRigOn(t, NewTempHome(t), []string{"--database", "file::memory:"}, extraEnv...)
}

// newFolderRigOn starts the Daemon of newFolderRig in the given Cajex Home with the given start-up options.
func newFolderRigOn(t *testing.T, home string, options []string, extraEnv ...string) *folderRig {
	t.Helper()
	binDir := NewTempHome(t)
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "claude"), []byte(fakeClaudeScript), 0o755))
	dump := NewTempHome(t)
	env := append([]string{"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"), "CAJEX_DUMP_DIR=" + dump, "SHELL=/bin/sh"}, extraEnv...)
	d := StartDaemon(t, WithHome(home), WithEnv(env...), WithArgs(append([]string{"daemon", "--home", home}, options...)...))
	return &folderRig{
		orchRig: &orchRig{
			daemon: d, orch: NewClient(d, orchestratorv1connect.NewOrchestratorServiceClient), agents: NewClient(d, agentv1connect.NewAgentServiceClient),
			projects: NewClient(d, projectv1connect.NewProjectServiceClient), dump: dump, binDir: binDir, repos: map[string]string{}, ids: map[string]string{},
		},
		worktrees: NewClient(d, worktreev1connect.NewWorktreeServiceClient),
		changes:   NewClient(d, changev1connect.NewChangeServiceClient),
		shells:    NewClient(d, shellv1connect.NewShellServiceClient),
	}
}

// worktreeHome is where the Daemon keeps worktrees when the Developer chose no place: under its Cajex Home.
func (r *folderRig) worktreeHome(t *testing.T) string {
	t.Helper()
	return filepath.Join(realPath(t, r.daemon.Home), "worktrees")
}

// folderProject registers the folder as the Project name and opens it; its agents are stopped on cleanup.
func (r *folderRig) folderProject(t *testing.T, name, folder string) string {
	t.Helper()
	registered := mustRegister(t, r.projects, folder, strPtr(name))
	_, err := openProject(r.projects, name)
	require.NoError(t, err)
	r.repos[name] = folder
	r.ids[name] = registered.GetProjectId()
	t.Cleanup(func() { r.stopAll(registered.GetProjectId()) })
	return registered.GetProjectId()
}

func (r *folderRig) repositories(t *testing.T, project string) []*projectv1.ProjectRepository {
	t.Helper()
	res, err := r.projects.ListProjectRepositories(projectCtx(), connect.NewRequest(&projectv1.ListProjectRepositoriesRequest{Project: project}))
	require.NoError(t, err)
	return res.Msg.GetRepositories()
}

func placesOf(repositories []*projectv1.ProjectRepository) []string {
	places := []string{}
	for _, repository := range repositories {
		places = append(places, repository.GetPlace())
	}
	return places
}

func (r *folderRig) listWorktrees(t *testing.T, project string) []*worktreev1.Worktree {
	t.Helper()
	res, err := r.worktrees.ListWorktrees(projectCtx(), connect.NewRequest(&worktreev1.ListWorktreesRequest{Project: project}))
	require.NoError(t, err)
	return res.Msg.GetWorktrees()
}

func (r *folderRig) worktreeOf(t *testing.T, project, worktreeID string) *worktreev1.Worktree {
	t.Helper()
	for _, listed := range r.listWorktrees(t, project) {
		if listed.GetWorktreeId() == worktreeID {
			return listed
		}
	}
	t.Fatalf("worktree %s of %s is not listed", worktreeID, project)
	return nil
}

func (r *folderRig) createWorktree(folder, owner, branch, base string) (*worktreev1.Worktree, error) {
	res, err := r.worktrees.CreateWorktree(projectCtx(), connect.NewRequest(&worktreev1.CreateWorktreeRequest{
		RepositoryPath: folder, OwnerName: owner, Branch: branch, BaseBranch: base,
	}))
	if err != nil {
		return nil, err
	}
	return res.Msg.GetWorktree(), nil
}

// spawnAt spawns a Sub-agent into a new worktree at the place, on the branch, and waits until it runs.
func (r *folderRig) spawnAt(t *testing.T, caller agentHandle, name, place, branch, base string) (agentHandle, *orchestratorv1.TeamAgent) {
	t.Helper()
	team, err := r.trySpawn(caller.Token, &orchestratorv1.SpawnAgentRequest{
		Name: name, Role: "coder", TaskPrompt: "work", Place: place, Branch: branch, BaseBranch: base,
	})
	require.NoError(t, err)
	dumpDir := r.waitDump(t, team.WorkingDirectory)
	return agentHandle{ID: team.AgentId, Name: name, Directory: team.WorkingDirectory, Token: readDumpFile(t, dumpDir, "token")}, team
}

func (r *folderRig) agentCount(t *testing.T, project string) int {
	t.Helper()
	res, err := r.agents.ListAgents(agentCtx(), connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: r.ids[project]}))
	require.NoError(t, err)
	return len(res.Msg.Agents)
}

// ---- folders ----------------------------------------------------------------------------------

// git runs git in the folder with a fixed identity and fails the test on error.
func git(t *testing.T, folder string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-c", "user.name=Cajex Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	command.Dir = folder
	out, err := command.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

// initRepository makes folder a repository on main with one commit holding README and src/app.txt.
func initRepository(t *testing.T, folder string) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "src"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "README"), []byte(filepath.Base(folder)+"\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "src", "app.txt"), []byte("app\n"), 0o644))
	git(t, folder, "init", "-q", "-b", "main")
	git(t, folder, "add", ".")
	git(t, folder, "commit", "-q", "-m", "initial")
	return folder
}

// newPlainFolder makes an empty folder called name and returns it with links resolved.
func newPlainFolder(t *testing.T, name string) string {
	t.Helper()
	folder := filepath.Join(realPath(t, NewTempHome(t)), name)
	require.NoError(t, os.MkdirAll(folder, 0o755))
	return folder
}

// newWorkspace makes ~/workspace: a folder that is not a repository, holding the repositories backend and frontend.
func newWorkspace(t *testing.T) string {
	t.Helper()
	workspace := newPlainFolder(t, "workspace")
	initRepository(t, filepath.Join(workspace, "backend"))
	initRepository(t, filepath.Join(workspace, "frontend"))
	return workspace
}

func refusedWith(t *testing.T, err error, message string) {
	t.Helper()
	require.Error(t, err)
	assert.Contains(t, err.Error(), message)
}

// ---- US-01 Register any folder as a Project ----------------------------------------------------

func TestFolderProject_RegisterAnyFolder(t *testing.T) {
	t.Run("A folder with no repository becomes a Project", func(t *testing.T) {
		rig := newFolderRig(t)
		notes := newPlainFolder(t, "notes")

		registered, err := registerProject(t, rig.projects, notes, nil)

		require.NoError(t, err)
		assert.Equal(t, "notes", registered.GetName())
		assert.Equal(t, notes, registered.GetRootPath())
		assert.Empty(t, rig.repositories(t, "notes"))
	})
	t.Run("A folder holding several repositories becomes one Project", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)

		registered, err := registerProject(t, rig.projects, workspace, nil)

		require.NoError(t, err)
		assert.Equal(t, "workspace", registered.GetName())
		assert.Equal(t, workspace, registered.GetRootPath())
		assert.Equal(t, []string{"backend", "frontend"}, placesOf(rig.repositories(t, "workspace")))
	})
	t.Run("A folder inside a repository is kept as chosen", func(t *testing.T) {
		rig := newFolderRig(t)
		shop := initRepository(t, newPlainFolder(t, "shop"))

		registered, err := registerProject(t, rig.projects, filepath.Join(shop, "src"), nil)

		require.NoError(t, err)
		assert.Equal(t, filepath.Join(shop, "src"), registered.GetRootPath())
		for _, listed := range listProjects(t, rig.projects) {
			assert.NotEqual(t, shop, listed.GetRootPath())
		}
	})
	t.Run("A repository's top folder is registered as before", func(t *testing.T) {
		rig := newFolderRig(t)
		shop := initRepository(t, newPlainFolder(t, "shop"))

		registered, err := registerProject(t, rig.projects, shop, nil)

		require.NoError(t, err)
		assert.Equal(t, "shop", registered.GetName())
		assert.Equal(t, shop, registered.GetRootPath())
		repositories := rig.repositories(t, "shop")
		require.Len(t, repositories, 1)
		assert.Equal(t, ".", repositories[0].GetPlace())
		assert.Equal(t, shop, repositories[0].GetFolder())
	})
	t.Run("A Project name that cannot name a folder is refused", func(t *testing.T) {
		for _, name := range []string{"api/web", `api\web`, ".", ".."} {
			t.Run(name, func(t *testing.T) {
				rig := newFolderRig(t)

				_, err := registerProject(t, rig.projects, newWorkspace(t), strPtr(name))

				requireRefusal(t, err, connect.CodeInvalidArgument, "project name must be usable as a folder name")
				assert.Empty(t, listProjects(t, rig.projects))
			})
		}
	})
	t.Run("A folder that does not exist cannot be registered", func(t *testing.T) {
		rig := newFolderRig(t)

		_, err := registerProject(t, rig.projects, filepath.Join(NewTempHome(t), "missing"), nil)

		requireRefusal(t, err, connect.CodeInvalidArgument, "folder does not exist")
		assert.Empty(t, listProjects(t, rig.projects))
	})
}

// ---- US-02 Projects' folders never contain one another -------------------------------------------

func TestFolderProject_FoldersNeverContainOneAnother(t *testing.T) {
	t.Run("A folder inside an existing Project is refused", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		mustRegister(t, rig.projects, workspace, nil)

		_, err := registerProject(t, rig.projects, filepath.Join(workspace, "backend"), nil)

		refusedWith(t, err, "lies inside the Project workspace")
		assert.Equal(t, []string{"workspace"}, projectNames(t, rig.projects))
	})
	t.Run("A folder holding an existing Project is refused", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		mustRegister(t, rig.projects, filepath.Join(workspace, "backend"), nil)

		_, err := registerProject(t, rig.projects, workspace, nil)

		refusedWith(t, err, "holds the Project backend")
		assert.Equal(t, []string{"backend"}, projectNames(t, rig.projects))
	})
	t.Run("The same folder cannot be registered twice", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		mustRegister(t, rig.projects, workspace, nil)

		_, err := registerProject(t, rig.projects, workspace, strPtr("again"))

		refusedWith(t, err, "already registered")
	})
	t.Run("Folders sharing the start of their name do not contain one another", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		mustRegister(t, rig.projects, workspace, nil)
		sibling := filepath.Join(filepath.Dir(workspace), "workspace-v2")
		require.NoError(t, os.MkdirAll(sibling, 0o755))

		registered, err := registerProject(t, rig.projects, sibling, nil)

		require.NoError(t, err)
		assert.Equal(t, sibling, registered.GetRootPath())
	})
}

// ---- US-03 A Project's repositories are found by themselves --------------------------------------

func TestFolderProject_RepositoriesAreFound(t *testing.T) {
	t.Run("A repository deep inside the folder is found", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		initRepository(t, filepath.Join(workspace, "services", "api"))
		mustRegister(t, rig.projects, workspace, nil)

		assert.Contains(t, placesOf(rig.repositories(t, "workspace")), "services/api")
	})
	t.Run("A repository created after registration is found", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		registered := mustRegister(t, rig.projects, workspace, nil)
		initRepository(t, filepath.Join(workspace, "docs-site"))

		assert.Contains(t, placesOf(rig.repositories(t, "workspace")), "docs-site")
		require.Len(t, listProjects(t, rig.projects), 1)
		assert.Equal(t, registered.GetProjectId(), listProjects(t, rig.projects)[0].GetProjectId(), "the Project was not registered again")
	})
	t.Run("Worktrees are never taken for repositories", func(t *testing.T) {
		workspace := newWorkspace(t)
		rig := newFolderRig(t, "CAJEX_WORKTREE_HOME="+filepath.Join(workspace, ".trees"))
		mustRegister(t, rig.projects, workspace, nil)
		_, err := rig.createWorktree(filepath.Join(workspace, "backend"), "keeper", "", "")
		require.NoError(t, err)
		require.DirExists(t, filepath.Join(workspace, ".trees", "workspace", "backend", "cajex", "keeper"))

		assert.Equal(t, []string{"backend", "frontend"}, placesOf(rig.repositories(t, "workspace")))
	})
	t.Run("Hidden folders and installed-dependency folders are not searched", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		initRepository(t, filepath.Join(workspace, "frontend", "node_modules", "some-package"))
		initRepository(t, filepath.Join(workspace, ".cache", "tool"))
		initRepository(t, filepath.Join(workspace, "tools", "node_modules", "dependency"))
		mustRegister(t, rig.projects, workspace, nil)

		places := placesOf(rig.repositories(t, "workspace"))

		assert.NotContains(t, places, "frontend/node_modules/some-package")
		assert.NotContains(t, places, ".cache/tool")
		assert.NotContains(t, places, "tools/node_modules/dependency")
		assert.Equal(t, []string{"backend", "frontend"}, places)
	})
	t.Run("No search goes inside a repository already found", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		initRepository(t, filepath.Join(workspace, "backend", "vendor", "lib"))
		initRepository(t, filepath.Join(workspace, "backend", "nested", "lib"))
		mustRegister(t, rig.projects, workspace, nil)

		places := placesOf(rig.repositories(t, "workspace"))

		assert.Contains(t, places, "backend")
		assert.NotContains(t, places, "backend/vendor/lib")
		assert.NotContains(t, places, "backend/nested/lib")
	})
	t.Run("The repository holding a Project's folder belongs to the Project", func(t *testing.T) {
		rig := newFolderRig(t)
		shop := initRepository(t, newPlainFolder(t, "shop"))
		mustRegister(t, rig.projects, filepath.Join(shop, "src"), nil)

		repositories := rig.repositories(t, "src")

		require.Len(t, repositories, 1)
		assert.Equal(t, ".", repositories[0].GetPlace())
	})
}

// ---- US-04 A worktree is cut from the repository at the place asked for ----------------------------

// workspaceTeam is the Project "workspace" with a lead started in the given folder inside it.
func workspaceTeam(t *testing.T, rig *folderRig, leadFolder string) (string, agentHandle) {
	t.Helper()
	workspace := newWorkspace(t)
	rig.folderProject(t, "workspace", workspace)
	lead := rig.startRootIn(t, rig.ids["workspace"], "lead", filepath.Join(workspace, leadFolder))
	return workspace, lead
}

// isWorktreeOf reports whether git lists the folder as a worktree of the repository.
func isWorktreeOf(t *testing.T, repository, folder string) bool {
	t.Helper()
	return slices.Contains(worktreeFolders(t, repository), realPath(t, folder))
}

func TestFolderProject_WorktreeAtAPlace(t *testing.T) {
	t.Run("With no place named, the worktree is of the lead's own repository", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, "backend")

		agent, team := rig.spawnAt(t, lead, "api-dev", "", "", "")

		assert.True(t, isWorktreeOf(t, filepath.Join(workspace, "backend"), agent.Directory))
		assert.Equal(t, "backend", team.GetRepository())
	})
	t.Run("The lead names another repository of the Project", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, "backend")

		agent, team := rig.spawnAt(t, lead, "ui-dev", "frontend", "", "")

		assert.True(t, isWorktreeOf(t, filepath.Join(workspace, "frontend"), agent.Directory))
		assert.Equal(t, "frontend", team.GetRepository())
	})
	t.Run("A lead in no repository names a repository", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, ".")

		agent, _ := rig.spawnAt(t, lead, "api-dev", "backend", "", "")

		assert.True(t, isWorktreeOf(t, filepath.Join(workspace, "backend"), agent.Directory))
	})
	t.Run("Naming a folder inside a repository starts the agent in that folder", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, ".")

		agent, _ := rig.spawnAt(t, lead, "api-dev", "backend/src", "", "")

		assert.Equal(t, "src", filepath.Base(agent.Directory))
		checkout := filepath.Dir(agent.Directory)
		assert.True(t, isWorktreeOf(t, filepath.Join(workspace, "backend"), checkout))
		assert.FileExists(t, filepath.Join(checkout, "README"), "the worktree holds the whole of backend")
		assert.Equal(t, realPath(t, agent.Directory), strings.TrimSpace(readDumpFile(t, rig.dumpDirOf(agent.Directory), "pwd")))
	})
	t.Run("A lead in no Project Repository must name one", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, ".")
		before := rig.agentCount(t, "workspace")

		_, err := rig.trySpawn(lead.Token, &orchestratorv1.SpawnAgentRequest{Name: "W", Role: "coder", TaskPrompt: "t"})

		refusedWith(t, err, "this place is not in a repository; name one")
		assert.Equal(t, before, rig.agentCount(t, "workspace"), "no agent is started")
		assert.Len(t, worktreeFolders(t, filepath.Join(workspace, "backend")), 1, "no worktree is cut")
		assert.Len(t, worktreeFolders(t, filepath.Join(workspace, "frontend")), 1)
	})
	t.Run("A Project with no repository has no worktrees", func(t *testing.T) {
		rig := newFolderRig(t)
		notes := newPlainFolder(t, "notes")
		rig.folderProject(t, "notes", notes)
		lead := rig.startRootIn(t, rig.ids["notes"], "lead", notes)
		before := rig.agentCount(t, "notes")

		_, err := rig.trySpawn(lead.Token, &orchestratorv1.SpawnAgentRequest{Name: "W", Role: "coder", TaskPrompt: "t"})

		refusedWith(t, err, "this Project has no repository")
		assert.Equal(t, before, rig.agentCount(t, "notes"))
	})
	t.Run("An agent in a Project with no repository can still work in its folder", func(t *testing.T) {
		rig := newFolderRig(t)
		notes := newPlainFolder(t, "notes")
		rig.folderProject(t, "notes", notes)
		lead := rig.startRootIn(t, rig.ids["notes"], "lead", notes)

		team, err := rig.trySpawn(lead.Token, &orchestratorv1.SpawnAgentRequest{Name: "Writer", Role: "researcher", TaskPrompt: "t", Workspace: "project_folder"})

		require.NoError(t, err)
		assert.Equal(t, notes, realPath(t, team.WorkingDirectory))
	})
	t.Run("A place outside the Project is refused", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, "backend")
		elsewhere := initRepository(t, newPlainFolder(t, "elsewhere"))
		before := rig.agentCount(t, "workspace")

		_, err := rig.trySpawn(lead.Token, &orchestratorv1.SpawnAgentRequest{Name: "W", Role: "coder", TaskPrompt: "t", Place: elsewhere})

		refusedWith(t, err, "outside the Project")
		assert.Equal(t, before, rig.agentCount(t, "workspace"))
		assert.Len(t, worktreeFolders(t, elsewhere), 1)
		assert.Len(t, worktreeFolders(t, filepath.Join(workspace, "backend")), 1)
	})
	t.Run("A place that leads outside the Project through a link is refused", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, "backend")
		repo := initRepository(t, filepath.Join(newPlainFolder(t, "elsewhere"), "repo"))
		require.NoError(t, os.Symlink(repo, filepath.Join(workspace, "ext")))

		_, err := rig.trySpawn(lead.Token, &orchestratorv1.SpawnAgentRequest{Name: "W", Role: "coder", TaskPrompt: "t", Place: "ext"})

		refusedWith(t, err, "outside the Project")
		assert.Len(t, worktreeFolders(t, repo), 1)
	})
	t.Run("The Developer cuts a worktree at a place the same way", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		rig.folderProject(t, "workspace", workspace)

		created, err := rig.createWorktree(filepath.Join(workspace, "frontend"), "ui-dev", "feature/login", "")

		require.NoError(t, err)
		assert.Equal(t, "frontend", created.GetRepositoryPlace())
		assert.Equal(t, "feature/login", created.GetBranch())
		assert.True(t, isWorktreeOf(t, filepath.Join(workspace, "frontend"), created.GetCheckoutPath()))
		assert.Equal(t, "feature/login", git(t, created.GetCheckoutPath(), "branch", "--show-current"))
	})
}

// ---- US-05 A worktree is asked for by branch ---------------------------------------------------------

func TestFolderProject_WorktreeByBranch(t *testing.T) {
	t.Run("A branch that does not exist is started from the base", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		backend := filepath.Join(workspace, "backend")
		git(t, backend, "checkout", "-q", "-b", "develop")
		git(t, backend, "commit", "-q", "--allow-empty", "-m", "develop work")
		developTip := git(t, backend, "rev-parse", "develop")
		rig.folderProject(t, "workspace", workspace)
		lead := rig.startRootIn(t, rig.ids["workspace"], "lead", backend)

		agent, team := rig.spawnAt(t, lead, "api-dev", "backend", "feature/login", "")

		assert.Equal(t, developTip, git(t, backend, "rev-parse", "feature/login"))
		assert.Equal(t, "feature/login", git(t, agent.Directory, "branch", "--show-current"))
		assert.Equal(t, "started", rig.worktreeOf(t, "workspace", team.GetWorktreeId()).GetBranchOrigin())
	})
	t.Run("A branch that exists on this machine is taken over as it is", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, "backend")
		backend := filepath.Join(workspace, "backend")
		git(t, backend, "branch", "feature/login")
		git(t, backend, "commit", "-q", "--allow-empty", "-m", "main moves on")
		changeC := git(t, backend, "rev-parse", "feature/login")
		branchesBefore := git(t, backend, "branch", "--list")

		agent, team := rig.spawnAt(t, lead, "api-dev", "backend", "feature/login", "")

		assert.Equal(t, "feature/login", git(t, agent.Directory, "branch", "--show-current"))
		assert.Equal(t, changeC, git(t, agent.Directory, "rev-parse", "HEAD"))
		assert.Equal(t, strings.Count(branchesBefore, "\n"), strings.Count(git(t, backend, "branch", "--list"), "\n"), "no new branch is started")
		assert.Equal(t, "taken_over", rig.worktreeOf(t, "workspace", team.GetWorktreeId()).GetBranchOrigin())
	})
	t.Run("A branch only on the shared remote becomes a local branch following it", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, "backend")
		backend := filepath.Join(workspace, "backend")
		shared := filepath.Join(NewTempHome(t), "shared.git")
		git(t, backend, "clone", "-q", "--bare", backend, shared)
		other := filepath.Join(NewTempHome(t), "other")
		git(t, backend, "clone", "-q", shared, other)
		git(t, other, "checkout", "-q", "-b", "feature/login")
		git(t, other, "commit", "-q", "--allow-empty", "-m", "remote work")
		git(t, other, "push", "-q", "origin", "feature/login")
		changeR := git(t, other, "rev-parse", "HEAD")
		git(t, backend, "remote", "add", "origin", shared)
		git(t, backend, "fetch", "-q", "origin")

		agent, team := rig.spawnAt(t, lead, "api-dev", "backend", "feature/login", "")

		assert.Equal(t, changeR, git(t, backend, "rev-parse", "refs/heads/feature/login"))
		assert.Equal(t, "origin/feature/login", git(t, backend, "rev-parse", "--abbrev-ref", "feature/login@{upstream}"))
		assert.Equal(t, "feature/login", git(t, agent.Directory, "branch", "--show-current"))
		assert.Equal(t, "taken_over", rig.worktreeOf(t, "workspace", team.GetWorktreeId()).GetBranchOrigin())
	})
	t.Run("A branch in use in the repository's own folder is refused", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, ".")
		backend := filepath.Join(workspace, "backend")
		git(t, backend, "checkout", "-q", "-b", "feature/login")
		before := rig.agentCount(t, "workspace")

		_, err := rig.trySpawn(lead.Token, &orchestratorv1.SpawnAgentRequest{Name: "W", Role: "coder", TaskPrompt: "t", Place: "backend", Branch: "feature/login"})

		refusedWith(t, err, "feature/login is in use in "+backend)
		assert.Equal(t, before, rig.agentCount(t, "workspace"))
		assert.Len(t, worktreeFolders(t, backend), 1)
	})
	t.Run("A branch in use in another worktree is refused", func(t *testing.T) {
		rig := newFolderRig(t)
		_, lead := workspaceTeam(t, rig, ".")
		first, _ := rig.spawnAt(t, lead, "api-dev", "backend", "feature/login", "")

		_, err := rig.trySpawn(lead.Token, &orchestratorv1.SpawnAgentRequest{Name: "W", Role: "coder", TaskPrompt: "t", Place: "backend", Branch: "feature/login"})

		refusedWith(t, err, "feature/login is in use in "+realPath(t, first.Directory))
	})
	t.Run("Joining the worktree that already has the branch", func(t *testing.T) {
		rig := newFolderRig(t)
		_, lead := workspaceTeam(t, rig, ".")
		apiDev, _ := rig.spawnAt(t, lead, "api-dev", "backend", "feature/login", "")

		team, err := rig.trySpawn(lead.Token, &orchestratorv1.SpawnAgentRequest{
			Name: "Pair", Role: "tester", TaskPrompt: "t", Workspace: "shared_worktree", ShareWithAgentId: apiDev.ID,
		})

		require.NoError(t, err)
		assert.Equal(t, realPath(t, apiDev.Directory), realPath(t, team.WorkingDirectory))
	})
	t.Run("With no branch named, Cajex makes up a new branch", func(t *testing.T) {
		rig := newFolderRig(t)
		_, lead := workspaceTeam(t, rig, ".")

		_, team := rig.spawnAt(t, lead, "api-dev", "backend", "", "")

		assert.True(t, strings.HasPrefix(team.GetBranch(), "cajex/"), team.GetBranch())
		assert.Equal(t, "started", rig.worktreeOf(t, "workspace", team.GetWorktreeId()).GetBranchOrigin())
	})
	t.Run("A branch name that is not valid is refused", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, ".")
		before := rig.agentCount(t, "workspace")

		_, err := rig.trySpawn(lead.Token, &orchestratorv1.SpawnAgentRequest{Name: "W", Role: "coder", TaskPrompt: "t", Place: "backend", Branch: "feature..login"})

		refusedWith(t, err, "not a valid branch name")
		assert.Equal(t, before, rig.agentCount(t, "workspace"))
		assert.Len(t, worktreeFolders(t, filepath.Join(workspace, "backend")), 1)
	})
	t.Run("A branch name that would lead outside the Worktree Home is refused", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, ".")
		home := rig.worktreeHome(t)
		outside := filepath.Join(filepath.Dir(home), "escaped")

		_, err := rig.trySpawn(lead.Token, &orchestratorv1.SpawnAgentRequest{
			Name: "W", Role: "coder", TaskPrompt: "t", Place: "backend", Branch: "../../../escaped",
		})

		refusedWith(t, err, "not a valid branch name")
		assert.NoDirExists(t, outside)
		assert.Len(t, worktreeFolders(t, filepath.Join(workspace, "backend")), 1)
	})
	t.Run("A lead on no branch starts from the branch the repository is on", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, ".")
		backend := filepath.Join(workspace, "backend")
		git(t, backend, "checkout", "-q", "-b", "develop")
		git(t, backend, "commit", "-q", "--allow-empty", "-m", "develop work")
		developTip := git(t, backend, "rev-parse", "develop")

		_, team := rig.spawnAt(t, lead, "api-dev", "backend", "feature/login", "")

		assert.Equal(t, developTip, git(t, backend, "rev-parse", "feature/login"))
		assert.Equal(t, "develop", team.GetBaseBranch())
	})
	t.Run("A named base wins", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, "backend")
		backend := filepath.Join(workspace, "backend")
		mainTip := git(t, backend, "rev-parse", "main")
		git(t, backend, "checkout", "-q", "-b", "develop")
		git(t, backend, "commit", "-q", "--allow-empty", "-m", "develop work")

		_, team := rig.spawnAt(t, lead, "api-dev", "backend", "feature/login", "main")

		assert.Equal(t, mainTip, git(t, backend, "rev-parse", "feature/login"))
		assert.Equal(t, "main", team.GetBaseBranch())
	})
	t.Run("A taken-over branch shows its Changes against its base", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		backend := filepath.Join(workspace, "backend")
		git(t, backend, "checkout", "-q", "-b", "develop")
		require.NoError(t, os.WriteFile(filepath.Join(backend, "develop.txt"), []byte("on develop\n"), 0o644))
		git(t, backend, "add", ".")
		git(t, backend, "commit", "-q", "-m", "develop work")
		git(t, backend, "checkout", "-q", "-b", "feature/login")
		require.NoError(t, os.WriteFile(filepath.Join(backend, "login.txt"), []byte("login\n"), 0o644))
		git(t, backend, "add", ".")
		git(t, backend, "commit", "-q", "-m", "login work")
		git(t, backend, "checkout", "-q", "main")
		rig.folderProject(t, "workspace", workspace)

		created, err := rig.createWorktree(backend, "api-dev", "feature/login", "develop")
		require.NoError(t, err)
		require.Equal(t, "taken_over", created.GetBranchOrigin())
		listed, err := rig.changes.ListChanges(projectCtx(), connect.NewRequest(&changev1.ListChangesRequest{
			Project: "workspace", WorktreeId: created.GetWorktreeId(), Range: changev1.ChangeRange_CHANGE_RANGE_ALL,
		}))

		require.NoError(t, err)
		paths := []string{}
		for _, file := range listed.Msg.GetFiles() {
			paths = append(paths, file.GetPath())
		}
		assert.Equal(t, []string{"login.txt"}, paths)
	})
}

// ---- US-06 Worktrees are kept together, outside the user's repositories --------------------------------

func TestFolderProject_WorktreeHome(t *testing.T) {
	t.Run("By default worktrees are kept under the Cajex Home", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		backend := filepath.Join(workspace, "backend")
		rig.folderProject(t, "workspace", workspace)
		excludeBefore, _ := os.ReadFile(filepath.Join(backend, ".git", "info", "exclude"))

		created, err := rig.createWorktree(backend, "api-dev", "feature/login", "")

		require.NoError(t, err)
		assert.Equal(t, filepath.Join(rig.worktreeHome(t), "workspace", "backend", "feature", "login"), realPath(t, created.GetCheckoutPath()))
		excludeAfter, _ := os.ReadFile(filepath.Join(backend, ".git", "info", "exclude"))
		assert.Equal(t, string(excludeBefore), string(excludeAfter), "the private ignore list is untouched")
		assert.Empty(t, git(t, backend, "status", "--porcelain", "--ignored"), "nothing is added inside backend")
		assert.NoDirExists(t, filepath.Join(backend, ".worktrees"))
	})
	t.Run("A repository deeper in the Project keeps its place in the path", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		api := initRepository(t, filepath.Join(workspace, "services", "api"))
		rig.folderProject(t, "workspace", workspace)

		created, err := rig.createWorktree(api, "api-dev", "fix-1", "")

		require.NoError(t, err)
		assert.Equal(t, filepath.Join(rig.worktreeHome(t), "workspace", "services", "api", "fix-1"), realPath(t, created.GetCheckoutPath()))
	})
	t.Run("The Developer chooses the Worktree Home", func(t *testing.T) {
		trees := filepath.Join(realPath(t, NewTempHome(t)), "trees")
		rig := newFolderRigOn(t, NewTempHome(t), []string{"--database", "file::memory:", "--worktree-home", trees})
		workspace := newWorkspace(t)
		mustRegister(t, rig.projects, workspace, nil)

		created, err := rig.createWorktree(filepath.Join(workspace, "backend"), "api-dev", "feature/login", "")

		require.NoError(t, err)
		assert.Equal(t, filepath.Join(trees, "workspace", "backend", "feature", "login"), realPath(t, created.GetCheckoutPath()))
	})
	t.Run("Worktrees made before the Worktree Home changed stay where they are", func(t *testing.T) {
		home := NewTempHome(t)
		firstTrees := filepath.Join(realPath(t, NewTempHome(t)), "trees")
		otherTrees := filepath.Join(realPath(t, NewTempHome(t)), "other-trees")
		start := func(trees string) *folderRig {
			return newFolderRigOn(t, home, []string{"--database", filepath.Join(home, "cajex.db"), "--worktree-home", trees})
		}
		workspace := newWorkspace(t)
		first := start(firstTrees)
		registered := mustRegister(t, first.projects, workspace, nil)
		created, err := first.createWorktree(filepath.Join(workspace, "backend"), "api-dev", "feature/login", "")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(created.GetCheckoutPath(), "login.txt"), []byte("login\n"), 0o644))
		require.Equal(t, 0, first.daemon.Stop(t))

		second := start(otherTrees)
		_, err = openProject(second.projects, "workspace")
		require.NoError(t, err)

		listed := second.worktreeOf(t, registered.GetProjectId(), created.GetWorktreeId())
		assert.Equal(t, filepath.Join(firstTrees, "workspace", "backend", "feature", "login"), realPath(t, listed.GetCheckoutPath()))
		changes, err := second.changes.ListChanges(projectCtx(), connect.NewRequest(&changev1.ListChangesRequest{
			Project: "workspace", WorktreeId: created.GetWorktreeId(), Range: changev1.ChangeRange_CHANGE_RANGE_ALL,
		}))
		require.NoError(t, err)
		require.Len(t, changes.Msg.GetFiles(), 1)
		assert.Equal(t, "login.txt", changes.Msg.GetFiles()[0].GetPath())
		opened, err := second.shells.OpenShell(agentCtx(), connect.NewRequest(&shellv1.OpenShellRequest{
			ProjectId: registered.GetProjectId(), WorktreeId: created.GetWorktreeId(),
		}))
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(firstTrees, "workspace", "backend", "feature", "login"), realPath(t, opened.Msg.GetShell().GetWorkingDirectory()))
		_, _ = second.shells.CloseShell(agentCtx(), connect.NewRequest(&shellv1.CloseShellRequest{ShellId: opened.Msg.GetShell().GetShellId()}))
	})
}

// ---- US-07 Cajex never deletes a branch it did not start ---------------------------------------------

func branchExists(t *testing.T, repository, branch string) bool {
	t.Helper()
	return git(t, repository, "branch", "--list", branch) != ""
}

func TestFolderProject_OnlyStartedBranchesAreDeleted(t *testing.T) {
	t.Run("Clean-up deletes a started branch whose work is on its base", func(t *testing.T) {
		rig := newFolderRig(t, "CAJEX_WORKTREE_GC_INTERVAL=200ms")
		workspace := newWorkspace(t)
		backend := filepath.Join(workspace, "backend")
		rig.folderProject(t, "workspace", workspace)
		created, err := rig.createWorktree(backend, "api-dev", "feature/started", "")
		require.NoError(t, err)

		require.NoError(t, os.RemoveAll(created.GetCheckoutPath()))

		pollUntil(t, 10*time.Second, "the worktree to be forgotten", func() bool { return len(rig.listWorktrees(t, "workspace")) == 0 })
		pollUntil(t, 10*time.Second, "the started branch to be deleted", func() bool { return !branchExists(t, backend, "feature/started") })
	})
	t.Run("Clean-up keeps a taken-over branch", func(t *testing.T) {
		rig := newFolderRig(t, "CAJEX_WORKTREE_GC_INTERVAL=200ms")
		workspace := newWorkspace(t)
		backend := filepath.Join(workspace, "backend")
		git(t, backend, "branch", "feature/login")
		rig.folderProject(t, "workspace", workspace)
		created, err := rig.createWorktree(backend, "api-dev", "feature/login", "")
		require.NoError(t, err)

		require.NoError(t, os.RemoveAll(created.GetCheckoutPath()))

		pollUntil(t, 10*time.Second, "the worktree to be forgotten", func() bool { return len(rig.listWorktrees(t, "workspace")) == 0 })
		time.Sleep(time.Second)
		assert.True(t, branchExists(t, backend, "feature/login"))
	})
	t.Run("Removing a worktree on a taken-over branch keeps the branch", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		backend := filepath.Join(workspace, "backend")
		git(t, backend, "branch", "feature/login")
		rig.folderProject(t, "workspace", workspace)
		created, err := rig.createWorktree(backend, "api-dev", "feature/login", "")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(created.GetCheckoutPath(), "login.txt"), []byte("login\n"), 0o644))
		git(t, created.GetCheckoutPath(), "add", ".")
		git(t, created.GetCheckoutPath(), "commit", "-q", "-m", "login work")
		tip := git(t, created.GetCheckoutPath(), "rev-parse", "HEAD")

		_, err = rig.worktrees.RemoveWorktree(projectCtx(), connect.NewRequest(&worktreev1.RemoveWorktreeRequest{WorktreeId: created.GetWorktreeId()}))

		require.NoError(t, err)
		assert.NoDirExists(t, created.GetCheckoutPath())
		assert.True(t, branchExists(t, backend, "feature/login"))
		assert.Equal(t, tip, git(t, backend, "rev-parse", "feature/login"), "the branch keeps all its changes")
	})
	t.Run("Clean-up never reclaims a taken-over branch, even under the Cajex branch prefix", func(t *testing.T) {
		rig := newFolderRig(t, "CAJEX_WORKTREE_GC_INTERVAL=200ms")
		workspace := newWorkspace(t)
		backend := filepath.Join(workspace, "backend")
		git(t, backend, "branch", "cajex/spike")
		rig.folderProject(t, "workspace", workspace)
		created, err := rig.createWorktree(backend, "api-dev", "cajex/spike", "")
		require.NoError(t, err)
		require.Equal(t, "taken_over", created.GetBranchOrigin())
		_, err = rig.worktrees.RemoveWorktree(projectCtx(), connect.NewRequest(&worktreev1.RemoveWorktreeRequest{WorktreeId: created.GetWorktreeId()}))
		require.NoError(t, err)
		require.Equal(t, git(t, backend, "rev-parse", "main"), git(t, backend, "rev-parse", "cajex/spike"), "its work is already on the Default Branch")

		time.Sleep(1500 * time.Millisecond)

		assert.True(t, branchExists(t, backend, "cajex/spike"))
	})
	t.Run("A worktree can be cut where a removed worktree left an empty folder", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		backend := filepath.Join(workspace, "backend")
		rig.folderProject(t, "workspace", workspace)
		nested, err := rig.createWorktree(backend, "api-dev", "feature/login", "")
		require.NoError(t, err)
		_, err = rig.worktrees.RemoveWorktree(projectCtx(), connect.NewRequest(&worktreev1.RemoveWorktreeRequest{WorktreeId: nested.GetWorktreeId()}))
		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Dir(nested.GetCheckoutPath()), "the empty branch-prefix folder goes with the worktree")

		created, err := rig.createWorktree(backend, "api-dev", "feature", "")

		require.NoError(t, err)
		assert.Equal(t, filepath.Join(rig.worktreeHome(t), "workspace", "backend", "feature"), realPath(t, created.GetCheckoutPath()))
	})
	t.Run("Removing a worktree on a started branch deletes the branch as before", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		backend := filepath.Join(workspace, "backend")
		rig.folderProject(t, "workspace", workspace)
		created, err := rig.createWorktree(backend, "api-dev", "", "")
		require.NoError(t, err)

		_, err = rig.worktrees.RemoveWorktree(projectCtx(), connect.NewRequest(&worktreev1.RemoveWorktreeRequest{WorktreeId: created.GetWorktreeId()}))

		require.NoError(t, err)
		assert.NoDirExists(t, created.GetCheckoutPath())
		assert.False(t, branchExists(t, backend, created.GetBranch()))
	})
}

// ---- US-08 Agents of one Project work together across repositories -------------------------------------

func TestFolderProject_AgentsWorkTogether(t *testing.T) {
	t.Run("A message reaches an agent working in another repository", func(t *testing.T) {
		rig := newFolderRig(t)
		_, lead := workspaceTeam(t, rig, ".")
		apiDev, _ := rig.spawnAt(t, lead, "api-dev", "backend", "feature/api", "")
		uiDev, _ := rig.spawnAt(t, lead, "ui-dev", "frontend", "feature/ui", "")

		require.NoError(t, rig.send(apiDev.Token, uiDev.ID, "the login response now has a token field"))

		assert.Equal(t, []string{"the login response now has a token field"}, inboxBodies(rig.read(t, uiDev.Token)))
	})
	t.Run("The team list shows every agent of the Project with its repository", func(t *testing.T) {
		rig := newFolderRig(t)
		_, lead := workspaceTeam(t, rig, ".")
		apiDev, _ := rig.spawnAt(t, lead, "api-dev", "backend", "feature/api", "")
		uiDev, _ := rig.spawnAt(t, lead, "ui-dev", "frontend", "feature/ui", "")

		repositories := map[string]string{}
		for _, member := range rig.list(t, lead.Token) {
			repositories[member.AgentId] = member.GetRepository()
		}

		assert.Equal(t, map[string]string{apiDev.ID: "backend", uiDev.ID: "frontend", lead.ID: ""}, repositories)
	})
	t.Run("Agents of another Project stay unknown", func(t *testing.T) {
		rig := newFolderRig(t)
		_, lead := workspaceTeam(t, rig, ".")
		apiDev, _ := rig.spawnAt(t, lead, "api-dev", "backend", "feature/api", "")
		notes := newPlainFolder(t, "notes")
		rig.folderProject(t, "notes", notes)
		other := rig.startRootIn(t, rig.ids["notes"], "other", notes)

		err := rig.send(apiDev.Token, other.ID, "hello")

		requireRefusal(t, err, connect.CodeNotFound, "agent not found")
	})
}

// ---- US-10 Existing Projects and worktrees keep working ----------------------------------------------

// legacyProject and legacyWorktree are the records exactly as Cajex stored them before folder Projects: a Project was
// a repository's top folder and a worktree lived in <repository>/.worktrees/<id> with no Project of its own.
type legacyProject struct {
	ProjectID string `gorm:"primaryKey"`
	Name      string `gorm:"uniqueIndex;not null"`
	RootPath  string `gorm:"uniqueIndex;not null"`
	CreatedAt time.Time
}

func (legacyProject) TableName() string { return "projects" }

type legacyWorktree struct {
	ID             string `gorm:"primaryKey"`
	RepositoryPath string `gorm:"index"`
	OwnerName      string
	Branch         string
	BaseBranch     string
	CheckoutPath   string
	CreatedAt      time.Time
}

func (legacyWorktree) TableName() string { return "worktrees" }

// legacyShop is a record store written before this change: the Project shop and, when withWorktree, the worktree
// wt-legacy of api-dev on cajex/api-dev inside the repository, holding one committed file. It returns the Cajex Home.
func legacyShop(t *testing.T, shop string, withWorktree bool) string {
	t.Helper()
	home := NewTempHome(t)
	store, err := gorm.Open(sqlite.Open(filepath.Join(home, "cajex.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, store.AutoMigrate(&legacyProject{}, &legacyWorktree{}))
	require.NoError(t, store.Create(&legacyProject{ProjectID: "id-shop", Name: "shop", RootPath: shop, CreatedAt: time.Now()}).Error)
	if withWorktree {
		checkout := filepath.Join(shop, ".worktrees", "wt-legacy")
		git(t, shop, "worktree", "add", "-q", "-b", "cajex/api-dev", checkout, "main")
		require.NoError(t, os.WriteFile(filepath.Join(shop, ".git", "info", "exclude"), []byte(".worktrees/\n"), 0o644))
		require.NoError(t, store.Create(&legacyWorktree{
			ID: "wt-legacy", RepositoryPath: shop, OwnerName: "api-dev", Branch: "cajex/api-dev", BaseBranch: "main", CheckoutPath: checkout, CreatedAt: time.Now(),
		}).Error)
	}
	sqlDB, err := store.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
	return home
}

// upgraded starts today's Daemon on a record store written before this change.
func upgraded(t *testing.T, home string, extraEnv ...string) *folderRig {
	t.Helper()
	return newFolderRigOn(t, home, []string{"--database", filepath.Join(home, "cajex.db")}, extraEnv...)
}

func TestFolderProject_ExistingProjectsKeepWorking(t *testing.T) {
	t.Run("An existing Project keeps its folder and name", func(t *testing.T) {
		shop := initRepository(t, newPlainFolder(t, "shop"))
		rig := upgraded(t, legacyShop(t, shop, false))

		opened, err := openProject(rig.projects, "shop")

		require.NoError(t, err)
		assert.Equal(t, shop, opened.GetRootPath())
		assert.Equal(t, "shop", opened.GetName())
		repositories := rig.repositories(t, "shop")
		require.Len(t, repositories, 1)
		assert.Equal(t, ".", repositories[0].GetPlace())
	})
	t.Run("An existing worktree inside its repository keeps working", func(t *testing.T) {
		shop := initRepository(t, newPlainFolder(t, "shop"))
		home := legacyShop(t, shop, true)
		checkout := filepath.Join(shop, ".worktrees", "wt-legacy")
		require.NoError(t, os.WriteFile(filepath.Join(checkout, "login.txt"), []byte("login\n"), 0o644))
		git(t, checkout, "add", ".")
		git(t, checkout, "commit", "-q", "-m", "login work")
		rig := upgraded(t, home)
		_, err := openProject(rig.projects, "shop")
		require.NoError(t, err)
		rig.repos["shop"], rig.ids["shop"] = shop, "id-shop"
		t.Cleanup(func() { rig.stopAll("id-shop") })

		changes, err := rig.changes.ListChanges(projectCtx(), connect.NewRequest(&changev1.ListChangesRequest{
			Project: "shop", WorktreeId: "wt-legacy", Range: changev1.ChangeRange_CHANGE_RANGE_ALL,
		}))
		require.NoError(t, err)
		require.Len(t, changes.Msg.GetFiles(), 1)
		assert.Equal(t, "login.txt", changes.Msg.GetFiles()[0].GetPath())

		opened, err := rig.shells.OpenShell(agentCtx(), connect.NewRequest(&shellv1.OpenShellRequest{ProjectId: "id-shop", WorktreeId: "wt-legacy"}))
		require.NoError(t, err)
		assert.Equal(t, checkout, realPath(t, opened.Msg.GetShell().GetWorkingDirectory()))
		_, _ = rig.shells.CloseShell(agentCtx(), connect.NewRequest(&shellv1.CloseShellRequest{ShellId: opened.Msg.GetShell().GetShellId()}))

		apiDev := rig.startRootIn(t, "id-shop", "api-dev", checkout)
		lead := rig.startRootIn(t, "id-shop", "lead", shop)
		team, err := rig.trySpawn(lead.Token, &orchestratorv1.SpawnAgentRequest{
			Name: "Pair", Role: "tester", TaskPrompt: "t", Workspace: "shared_worktree", ShareWithAgentId: apiDev.ID,
		})
		require.NoError(t, err)
		assert.Equal(t, checkout, realPath(t, team.WorkingDirectory))
	})
	t.Run("Clean-up still handles worktrees kept inside repositories", func(t *testing.T) {
		shop := initRepository(t, newPlainFolder(t, "shop"))
		home := legacyShop(t, shop, true)
		require.NoError(t, os.RemoveAll(filepath.Join(shop, ".worktrees", "wt-legacy")))
		rig := upgraded(t, home, "CAJEX_WORKTREE_GC_INTERVAL=200ms")

		pollUntil(t, 10*time.Second, "the worktree to be forgotten", func() bool { return len(rig.listWorktrees(t, "shop")) == 0 })
		pollUntil(t, 10*time.Second, "its branch to be deleted", func() bool { return !branchExists(t, shop, "cajex/api-dev") })
	})
	t.Run("New worktrees of an existing Project go to the Worktree Home", func(t *testing.T) {
		shop := initRepository(t, newPlainFolder(t, "shop"))
		rig := upgraded(t, legacyShop(t, shop, false))
		_, err := openProject(rig.projects, "shop")
		require.NoError(t, err)

		created, err := rig.createWorktree(shop, "fixer", "fix-2", "")

		require.NoError(t, err)
		assert.Equal(t, filepath.Join(rig.worktreeHome(t), "shop", "fix-2"), realPath(t, created.GetCheckoutPath()))
	})
	t.Run("Removing a Project leaves its worktrees", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		rig.folderProject(t, "workspace", workspace)
		created, err := rig.createWorktree(filepath.Join(workspace, "backend"), "api-dev", "feature/login", "")
		require.NoError(t, err)
		_, err = rig.projects.CloseProject(projectCtx(), connect.NewRequest(&projectv1.CloseProjectRequest{Project: "workspace"}))
		require.NoError(t, err)

		require.NoError(t, unregisterProject(rig.projects, "workspace"))

		assert.Empty(t, listProjects(t, rig.projects))
		assert.DirExists(t, created.GetCheckoutPath())
	})
}

// ---- Review follow-ups (beyond the PRD's scenarios) ----------------------------------------------------

func TestFolderProject_ReviewFollowUps(t *testing.T) {
	t.Run("A repository the Project does not list cannot be a place to cut from", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace, lead := workspaceTeam(t, rig, ".")
		nested := initRepository(t, filepath.Join(workspace, "backend", "vendor", "lib"))

		_, err := rig.trySpawn(lead.Token, &orchestratorv1.SpawnAgentRequest{Name: "W", Role: "coder", TaskPrompt: "t", Place: "backend/vendor/lib"})

		refusedWith(t, err, "this place is not in a repository; name one")
		assert.Len(t, worktreeFolders(t, nested), 1)
	})
	t.Run("A Project registered again adopts the worktrees it holds", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		rig.folderProject(t, "workspace", workspace)
		created, err := rig.createWorktree(filepath.Join(workspace, "backend"), "api-dev", "feature/login", "")
		require.NoError(t, err)
		_, err = rig.projects.CloseProject(projectCtx(), connect.NewRequest(&projectv1.CloseProjectRequest{Project: "workspace"}))
		require.NoError(t, err)
		require.NoError(t, unregisterProject(rig.projects, "workspace"))

		again := mustRegister(t, rig.projects, workspace, nil)

		listed := rig.worktreeOf(t, again.GetProjectId(), created.GetWorktreeId())
		assert.Equal(t, "backend", listed.GetRepositoryPlace())
	})
	t.Run("An owner name that makes no branch is fine when the branch is named", func(t *testing.T) {
		rig := newFolderRig(t)
		workspace := newWorkspace(t)
		rig.folderProject(t, "workspace", workspace)

		created, err := rig.createWorktree(filepath.Join(workspace, "backend"), "小明", "fix-1", "")

		require.NoError(t, err)
		assert.Equal(t, "fix-1", created.GetBranch())
	})
}
