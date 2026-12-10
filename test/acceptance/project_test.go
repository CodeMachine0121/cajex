//go:build acceptance

package acceptance

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
)

// ---- helpers (project feature) ----

func projectCtx() context.Context { return context.Background() }

func strPtr(s string) *string { return &s }

// newNamedRepo creates a git repository whose top folder is called name and
// returns its symlink-resolved path.
func newNamedRepo(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(NewTempHome(t), name)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"config", "user.name", "Cajex Test"},
		{"config", "user.email", "test@example.com"},
		{"config", "commit.gpgsign", "false"},
		{"commit", "--allow-empty", "-m", "initial"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "git %v: %s", args, out)
	}
	resolved, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	return resolved
}

func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

func startProjectDaemon(t *testing.T) (*Daemon, projectv1connect.ProjectServiceClient) {
	t.Helper()
	d := StartDaemon(t)
	return d, NewClient(d, projectv1connect.NewProjectServiceClient)
}

func registerProject(t *testing.T, c projectv1connect.ProjectServiceClient, path string, name *string) (*projectv1.Project, error) {
	t.Helper()
	res, err := c.RegisterProject(projectCtx(), connect.NewRequest(&projectv1.RegisterProjectRequest{Path: path, Name: name}))
	if err != nil {
		return nil, err
	}
	return res.Msg.GetProject(), nil
}

func mustRegister(t *testing.T, c projectv1connect.ProjectServiceClient, path string, name *string) *projectv1.Project {
	t.Helper()
	p, err := registerProject(t, c, path, name)
	require.NoError(t, err)
	return p
}

func listProjects(t *testing.T, c projectv1connect.ProjectServiceClient) []*projectv1.Project {
	t.Helper()
	res, err := c.ListProjects(projectCtx(), connect.NewRequest(&projectv1.ListProjectsRequest{}))
	require.NoError(t, err)
	return res.Msg.GetProjects()
}

func getProject(t *testing.T, c projectv1connect.ProjectServiceClient, ref string) *projectv1.Project {
	t.Helper()
	res, err := c.GetProject(projectCtx(), connect.NewRequest(&projectv1.GetProjectRequest{Project: ref}))
	require.NoError(t, err)
	return res.Msg.GetProject()
}

func openProject(c projectv1connect.ProjectServiceClient, ref string) (*projectv1.Project, error) {
	res, err := c.OpenProject(projectCtx(), connect.NewRequest(&projectv1.OpenProjectRequest{Project: ref}))
	if err != nil {
		return nil, err
	}
	return res.Msg.GetProject(), nil
}

func closeProject(c projectv1connect.ProjectServiceClient, ref string) (*projectv1.Project, error) {
	res, err := c.CloseProject(projectCtx(), connect.NewRequest(&projectv1.CloseProjectRequest{Project: ref}))
	if err != nil {
		return nil, err
	}
	return res.Msg.GetProject(), nil
}

func unregisterProject(c projectv1connect.ProjectServiceClient, ref string) error {
	_, err := c.UnregisterProject(projectCtx(), connect.NewRequest(&projectv1.UnregisterProjectRequest{Project: ref}))
	return err
}

func requireRefusal(t *testing.T, err error, code connect.Code, message string) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, code, connect.CodeOf(err), "connect code, error: %v", err)
	assert.Contains(t, err.Error(), message)
}

func cliEnv(d *Daemon) []string { return []string{"CAJEX_HOME=" + d.Home} }

func findByName(projects []*projectv1.Project, name string) *projectv1.Project {
	for _, p := range projects {
		if p.GetName() == name {
			return p
		}
	}
	return nil
}

// runCLIIn runs the cajex binary with the given working directory.
func runCLIIn(t *testing.T, dir string, env []string, args ...string) CLIResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(BinaryPath, args...)
	cmd.Dir = dir
	cmd.Env = cleanEnv(isolateClaudeConfig(t, env))
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return CLIResult{ExitCode: exitCodeOf(err), Stdout: stdout.String(), Stderr: stderr.String()}
}

// ---- US-01 ----

func TestProject_Register(t *testing.T) {
	t.Run("Registering a repository's top folder creates a closed Project named after it", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		repo := newNamedRepo(t, "shop")

		p := mustRegister(t, c, repo, nil)

		assert.Equal(t, "shop", p.GetName())
		assert.Equal(t, repo, p.GetRootPath())
		assert.NotEmpty(t, p.GetProjectId())
		assert.False(t, p.GetOpen())
		assert.Len(t, listProjects(t, c), 1)
	})

	t.Run("Registering a folder inside a repository keeps the folder as chosen", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		repo := newNamedRepo(t, "shop")
		inner := filepath.Join(repo, "src", "api")
		require.NoError(t, os.MkdirAll(inner, 0o755))

		p := mustRegister(t, c, inner, nil)

		assert.Equal(t, "api", p.GetName())
		assert.Equal(t, inner, p.GetRootPath())
	})

	t.Run("A plain folder can be registered", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		plain := realPath(t, NewTempHome(t))

		p, err := registerProject(t, c, plain, nil)

		require.NoError(t, err)
		assert.Equal(t, plain, p.GetRootPath())
		assert.Empty(t, p.GetCurrentBranch(), "a folder in no repository shows no branch")
	})

	t.Run("A folder that does not exist cannot be registered", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		missing := filepath.Join(NewTempHome(t), "does-not-exist")

		_, err := registerProject(t, c, missing, nil)

		requireRefusal(t, err, connect.CodeInvalidArgument, "folder does not exist")
	})

	t.Run("A folder is required to register", func(t *testing.T) {
		_, c := startProjectDaemon(t)

		_, err := registerProject(t, c, "", nil)

		requireRefusal(t, err, connect.CodeInvalidArgument, "folder is required")
	})
}

// ---- US-02 ----

func TestProject_Uniqueness(t *testing.T) {
	t.Run("A folder inside a registered Project is refused", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		repo := newNamedRepo(t, "shop")
		inner := filepath.Join(repo, "src")
		require.NoError(t, os.MkdirAll(inner, 0o755))
		mustRegister(t, c, repo, nil)

		_, err := registerProject(t, c, inner, nil)

		requireRefusal(t, err, connect.CodeAlreadyExists, "folder lies inside the Project shop")
		assert.Len(t, listProjects(t, c), 1)
	})

	t.Run("A repository reached through a link is still the same repository", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		repo := newNamedRepo(t, "shop")
		mustRegister(t, c, repo, nil)
		link := filepath.Join(NewTempHome(t), "shop")
		require.NoError(t, os.Symlink(repo, link))

		_, err := registerProject(t, c, link, nil)

		requireRefusal(t, err, connect.CodeAlreadyExists, "already registered")
	})

	t.Run("The Developer can choose the display name", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		repo := newNamedRepo(t, "shop")

		p := mustRegister(t, c, repo, strPtr("storefront"))

		assert.Equal(t, "storefront", p.GetName())
		assert.Equal(t, repo, p.GetRootPath())
	})

	t.Run("A default name that is already taken is refused", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		mustRegister(t, c, newNamedRepo(t, "shop"), nil)
		other := newNamedRepo(t, "shop")

		_, err := registerProject(t, c, other, nil)

		requireRefusal(t, err, connect.CodeAlreadyExists, "name already taken")
	})

	t.Run("A different name resolves a name clash", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		mustRegister(t, c, newNamedRepo(t, "shop"), nil)
		other := newNamedRepo(t, "shop")

		p := mustRegister(t, c, other, strPtr("shop-x"))

		assert.Equal(t, "shop-x", p.GetName())
		assert.Equal(t, other, p.GetRootPath())
	})

	t.Run("A blank name is refused", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		repo := newNamedRepo(t, "shop")

		_, err := registerProject(t, c, repo, strPtr("   "))

		requireRefusal(t, err, connect.CodeInvalidArgument, "name must not be blank")
	})
}

// ---- US-03 ----

func TestProject_Find(t *testing.T) {
	t.Run("Listing shows every Project with its open state, ordered by name", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		shopRepo := newNamedRepo(t, "shop")
		blogRepo := newNamedRepo(t, "blog")
		mustRegister(t, c, shopRepo, nil)
		mustRegister(t, c, blogRepo, nil)
		_, err := openProject(c, "shop")
		require.NoError(t, err)

		projects := listProjects(t, c)

		require.Len(t, projects, 2)
		assert.Equal(t, "blog", projects[0].GetName())
		assert.Equal(t, "shop", projects[1].GetName())
		assert.Equal(t, blogRepo, projects[0].GetRootPath())
		assert.Equal(t, shopRepo, projects[1].GetRootPath())
		assert.False(t, projects[0].GetOpen())
		assert.True(t, projects[1].GetOpen())
	})

	t.Run("Listing with no Projects is empty", func(t *testing.T) {
		_, c := startProjectDaemon(t)

		assert.Empty(t, listProjects(t, c))
	})

	t.Run("A Project can be looked up by its identifier", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		repo := newNamedRepo(t, "shop")
		registered := mustRegister(t, c, repo, nil)

		p := getProject(t, c, registered.GetProjectId())

		assert.Equal(t, "shop", p.GetName())
		assert.Equal(t, repo, p.GetRootPath())
	})

	t.Run("Looking up an unknown identifier is refused", func(t *testing.T) {
		_, c := startProjectDaemon(t)

		_, err := c.GetProject(projectCtx(), connect.NewRequest(&projectv1.GetProjectRequest{Project: "no-such-project"}))

		requireRefusal(t, err, connect.CodeNotFound, "project not found")
	})

	t.Run("A Project can be referred to by its name", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		mustRegister(t, c, newNamedRepo(t, "shop"), nil)

		p, err := openProject(c, "shop")

		require.NoError(t, err)
		assert.Equal(t, "shop", p.GetName())
		assert.True(t, p.GetOpen())
	})
}

// ---- US-04 ----

func TestProject_OpenClose(t *testing.T) {
	t.Run("Opening a closed Project gives it a Project Context", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		registered := mustRegister(t, c, newNamedRepo(t, "shop"), nil)

		p, err := openProject(c, "shop")

		require.NoError(t, err)
		assert.True(t, p.GetOpen())
		require.NotNil(t, p.GetOpenedAt())
		assert.False(t, p.GetOpenedAt().AsTime().IsZero())
		looked := getProject(t, c, registered.GetProjectId())
		assert.True(t, looked.GetOpen())
		assert.True(t, looked.GetOpenedAt().AsTime().Equal(p.GetOpenedAt().AsTime()))
	})

	t.Run("Opening an open Project again changes nothing", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		mustRegister(t, c, newNamedRepo(t, "shop"), nil)
		first, err := openProject(c, "shop")
		require.NoError(t, err)

		second, err := openProject(c, "shop")

		require.NoError(t, err)
		assert.True(t, second.GetOpen())
		assert.True(t, second.GetOpenedAt().AsTime().Equal(first.GetOpenedAt().AsTime()))
	})

	t.Run("Closing an open Project drops its Project Context", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		registered := mustRegister(t, c, newNamedRepo(t, "shop"), nil)
		_, err := openProject(c, "shop")
		require.NoError(t, err)

		p, err := closeProject(c, "shop")

		require.NoError(t, err)
		assert.False(t, p.GetOpen())
		assert.False(t, getProject(t, c, registered.GetProjectId()).GetOpen())
	})

	t.Run("Closing a closed Project changes nothing", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		mustRegister(t, c, newNamedRepo(t, "shop"), nil)

		p, err := closeProject(c, "shop")

		require.NoError(t, err)
		assert.False(t, p.GetOpen())
		assert.False(t, findByName(listProjects(t, c), "shop").GetOpen())
	})

	t.Run("Opening an unknown Project is refused", func(t *testing.T) {
		_, c := startProjectDaemon(t)

		_, err := openProject(c, "ghost")

		requireRefusal(t, err, connect.CodeNotFound, "project not found")
	})

	t.Run("A Project whose folder is gone cannot be opened", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		repo := newNamedRepo(t, "shop")
		registered := mustRegister(t, c, repo, nil)
		require.NoError(t, os.RemoveAll(repo))

		_, err := openProject(c, "shop")

		requireRefusal(t, err, connect.CodeFailedPrecondition, "the Project's folder is missing")
		assert.False(t, getProject(t, c, registered.GetProjectId()).GetOpen())
	})

	t.Run("Closing one Project leaves other Projects open", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		mustRegister(t, c, newNamedRepo(t, "shop"), nil)
		mustRegister(t, c, newNamedRepo(t, "blog"), nil)
		_, err := openProject(c, "shop")
		require.NoError(t, err)
		_, err = openProject(c, "blog")
		require.NoError(t, err)

		_, err = closeProject(c, "shop")

		require.NoError(t, err)
		projects := listProjects(t, c)
		assert.False(t, findByName(projects, "shop").GetOpen())
		assert.True(t, findByName(projects, "blog").GetOpen())
	})
}

// ---- US-05 ----

func TestProject_Remove(t *testing.T) {
	t.Run("Removing a closed Project forgets it and leaves the repository alone", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		repo := newNamedRepo(t, "shop")
		mustRegister(t, c, repo, nil)
		headBefore := gitOutput(t, repo, "rev-parse", "HEAD")
		countBefore := gitOutput(t, repo, "rev-list", "--count", "HEAD")

		err := unregisterProject(c, "shop")

		require.NoError(t, err)
		assert.Nil(t, findByName(listProjects(t, c), "shop"))
		_, statErr := os.Stat(repo)
		assert.NoError(t, statErr)
		assert.Equal(t, headBefore, gitOutput(t, repo, "rev-parse", "HEAD"))
		assert.Equal(t, countBefore, gitOutput(t, repo, "rev-list", "--count", "HEAD"))
		assert.Empty(t, gitOutput(t, repo, "status", "--porcelain"))
	})

	t.Run("An open Project cannot be removed", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		mustRegister(t, c, newNamedRepo(t, "shop"), nil)
		_, err := openProject(c, "shop")
		require.NoError(t, err)

		err = unregisterProject(c, "shop")

		requireRefusal(t, err, connect.CodeFailedPrecondition, "close the project first")
		listed := findByName(listProjects(t, c), "shop")
		require.NotNil(t, listed)
		assert.True(t, listed.GetOpen())
	})

	t.Run("Removing an unknown Project is refused", func(t *testing.T) {
		_, c := startProjectDaemon(t)

		err := unregisterProject(c, "ghost")

		requireRefusal(t, err, connect.CodeNotFound, "project not found")
	})

	t.Run("A removed repository can be registered again", func(t *testing.T) {
		_, c := startProjectDaemon(t)
		repo := newNamedRepo(t, "shop")
		first := mustRegister(t, c, repo, nil)
		require.NoError(t, unregisterProject(c, "shop"))

		second := mustRegister(t, c, repo, nil)

		assert.Equal(t, "shop", second.GetName())
		assert.NotEqual(t, first.GetProjectId(), second.GetProjectId())
	})
}

// ---- US-06 ----

func TestProject_Restart(t *testing.T) {
	t.Run("After a restart every Project is still registered and closed", func(t *testing.T) {
		home := NewTempHome(t)
		first := StartDaemon(t, WithHome(home), WithFileDatabase())
		c1 := NewClient(first, projectv1connect.NewProjectServiceClient)
		repo := newNamedRepo(t, "shop")
		registered := mustRegister(t, c1, repo, nil)
		_, err := openProject(c1, "shop")
		require.NoError(t, err)

		require.Equal(t, 0, first.Stop(t))
		second := StartDaemon(t, WithHome(home), WithFileDatabase())
		c2 := NewClient(second, projectv1connect.NewProjectServiceClient)

		projects := listProjects(t, c2)
		require.Len(t, projects, 1)
		assert.Equal(t, registered.GetProjectId(), projects[0].GetProjectId())
		assert.Equal(t, "shop", projects[0].GetName())
		assert.Equal(t, repo, projects[0].GetRootPath())
		assert.False(t, projects[0].GetOpen())
	})
}

// ---- US-07 ----

func TestProject_CommandLine(t *testing.T) {
	projectListNames := func(t *testing.T, res CLIResult) {
		t.Helper()
		for _, action := range []string{"add", "list", "open", "close", "remove"} {
			assert.Contains(t, res.Stderr, action)
		}
	}

	t.Run("The command line adds a Project", func(t *testing.T) {
		d, c := startProjectDaemon(t)
		repo := newNamedRepo(t, "shop")

		res := RunCLI(t, cliEnv(d), "project", "add", repo)

		assert.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		projects := listProjects(t, c)
		require.Len(t, projects, 1)
		assert.Contains(t, res.Stdout, "shop")
		assert.Contains(t, res.Stdout, projects[0].GetProjectId())
		assert.Contains(t, res.Stdout, repo)
	})

	t.Run("The command line adds a Project with a chosen name", func(t *testing.T) {
		d, _ := startProjectDaemon(t)
		repo := newNamedRepo(t, "shop")

		res := RunCLI(t, cliEnv(d), "project", "add", repo, "--name", "storefront")

		assert.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		assert.Contains(t, res.Stdout, "storefront")
	})

	t.Run("The command line takes a relative folder from where the Developer stands", func(t *testing.T) {
		d, c := startProjectDaemon(t)
		repo := newNamedRepo(t, "shop")
		inner := filepath.Join(repo, "src")
		require.NoError(t, os.MkdirAll(inner, 0o755))

		res := runCLIIn(t, inner, cliEnv(d), "project", "add", ".")

		assert.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		p := findByName(listProjects(t, c), "src")
		require.NotNil(t, p)
		assert.Equal(t, inner, p.GetRootPath())
	})

	t.Run("The command line lists Projects with their open state", func(t *testing.T) {
		d, c := startProjectDaemon(t)
		repo := newNamedRepo(t, "shop")
		mustRegister(t, c, repo, nil)
		_, err := openProject(c, "shop")
		require.NoError(t, err)

		res := RunCLI(t, cliEnv(d), "project", "list")

		assert.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		var found bool
		for _, line := range strings.Split(res.Stdout, "\n") {
			if strings.Contains(line, "shop") && strings.Contains(line, repo) && strings.Contains(line, "open") {
				found = true
			}
		}
		assert.True(t, found, "no line with name, top folder and open in: %q", res.Stdout)
	})

	t.Run("The command line opens, closes and removes a Project by name or identifier", func(t *testing.T) {
		d, c := startProjectDaemon(t)
		registered := mustRegister(t, c, newNamedRepo(t, "shop"), nil)
		env := cliEnv(d)

		res := RunCLI(t, env, "project", "open", "shop")
		assert.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		assert.True(t, getProject(t, c, registered.GetProjectId()).GetOpen())

		res = RunCLI(t, env, "project", "close", registered.GetProjectId())
		assert.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		assert.False(t, getProject(t, c, registered.GetProjectId()).GetOpen())

		res = RunCLI(t, env, "project", "remove", "shop")
		assert.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		assert.Nil(t, findByName(listProjects(t, c), "shop"))
	})

	t.Run("The command line reports a refusal and ends unsuccessfully", func(t *testing.T) {
		d, c := startProjectDaemon(t)
		mustRegister(t, c, newNamedRepo(t, "shop"), nil)
		_, err := openProject(c, "shop")
		require.NoError(t, err)

		res := RunCLI(t, cliEnv(d), "project", "remove", "shop")

		assert.NotEqual(t, 0, res.ExitCode)
		assert.Contains(t, res.Stderr, "close the project first")
	})

	t.Run("The command line says when the Daemon cannot be reached", func(t *testing.T) {
		emptyHome := NewTempHome(t)

		res := RunCLI(t, []string{"CAJEX_HOME=" + emptyHome}, "project", "list")

		assert.NotEqual(t, 0, res.ExitCode)
		assert.Contains(t, res.Stderr, "cannot reach the cajex daemon")
	})

	t.Run("An unknown project action shows the project command list", func(t *testing.T) {
		res := RunCLI(t, []string{"CAJEX_HOME=" + NewTempHome(t)}, "project", "frobnicate")

		assert.NotEqual(t, 0, res.ExitCode)
		projectListNames(t, res)
	})

	t.Run("No project action shows the project command list", func(t *testing.T) {
		res := RunCLI(t, []string{"CAJEX_HOME=" + NewTempHome(t)}, "project")

		assert.NotEqual(t, 0, res.ExitCode)
		projectListNames(t, res)
	})
}
