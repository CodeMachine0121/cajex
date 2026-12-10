package git

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/project"
)

func TestRepositoryProxy_TopLevel(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	repo := filepath.Join(base, "shop")
	require.NoError(t, os.MkdirAll(filepath.Join(repo, "src", "api"), 0o755))
	require.NoError(t, exec.Command("git", "init", "-q", repo).Run())
	plain := filepath.Join(base, "notes")
	require.NoError(t, os.Mkdir(plain, 0o755))
	link := filepath.Join(base, "link")
	require.NoError(t, os.Symlink(repo, link))

	tests := []struct {
		name        string
		path        string
		expected    string
		expectedErr error
	}{
		{name: "top folder itself", path: repo, expected: repo},
		{name: "folder inside the repository", path: filepath.Join(repo, "src", "api"), expected: repo},
		{name: "link leading to the repository", path: link, expected: repo},
		{name: "plain folder", path: plain, expectedErr: project.ErrNotARepository},
		{name: "missing folder", path: filepath.Join(base, "ghost"), expectedErr: project.ErrNotARepository},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			top, err := NewRepositoryProxy().TopLevel(context.Background(), tt.path)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, top)
		})
	}
}

func TestRepositoryProxy_TopLevel_GitMissing(t *testing.T) {
	t.Setenv("PATH", "")

	_, err := NewRepositoryProxy().TopLevel(context.Background(), t.TempDir())

	assert.Error(t, err)
	assert.NotErrorIs(t, err, project.ErrNotARepository)
}

func TestRepositoryProxy_CurrentBranch(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	run := func(dir string, args ...string) {
		command := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
	onBranch := filepath.Join(base, "onbranch")
	require.NoError(t, os.Mkdir(onBranch, 0o755))
	run(onBranch, "init", "-q", "-b", "trunk")
	run(onBranch, "commit", "-q", "--allow-empty", "-m", "first")
	detached := filepath.Join(base, "detached")
	require.NoError(t, os.Mkdir(detached, 0o755))
	run(detached, "init", "-q", "-b", "trunk")
	run(detached, "commit", "-q", "--allow-empty", "-m", "first")
	run(detached, "checkout", "-q", "--detach")
	plain := filepath.Join(base, "notes")
	require.NoError(t, os.Mkdir(plain, 0o755))

	tests := []struct {
		name      string
		path      string
		expected  string
		expectErr bool
	}{
		{name: "a checked out branch", path: onBranch, expected: "trunk"},
		{name: "a detached HEAD has no branch", path: detached},
		{name: "a plain folder is an error", path: plain, expectErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			branch, err := NewRepositoryProxy().CurrentBranch(context.Background(), tt.path)

			if tt.expectErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, branch)
		})
	}
}

func TestRepositoryProxy_ResolveFolder(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	folder := filepath.Join(base, "notes")
	require.NoError(t, os.Mkdir(folder, 0o755))
	link := filepath.Join(base, "link")
	require.NoError(t, os.Symlink(folder, link))
	file := filepath.Join(base, "file.txt")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o644))

	tests := []struct {
		name        string
		path        string
		expected    string
		expectedErr error
	}{
		{name: "a folder is itself", path: folder, expected: folder},
		{name: "a link leads to its folder", path: link, expected: folder},
		{name: "an unclean path is cleaned", path: folder + "/../notes/", expected: folder},
		{name: "a missing folder is refused", path: filepath.Join(base, "missing"), expectedErr: project.ErrFolderMissing},
		{name: "a file is not a folder", path: file, expectedErr: project.ErrFolderMissing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolved, err := NewRepositoryProxy().ResolveFolder(context.Background(), tt.path)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, resolved)
		})
	}
}

func TestRepositoryProxy_FindRepositories(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	workspace := filepath.Join(base, "workspace")
	initialise := func(relative string) string {
		folder := filepath.Join(workspace, relative)
		require.NoError(t, os.MkdirAll(folder, 0o755))
		require.NoError(t, exec.Command("git", "init", "-q", "-b", "main", folder).Run())
		require.NoError(t, exec.Command("git", "-C", folder, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "initial").Run())
		return folder
	}
	backend := initialise("backend")
	frontend := initialise("frontend")
	api := initialise(filepath.Join("services", "api"))
	initialise(filepath.Join("backend", "vendor", "lib"))
	initialise(filepath.Join("frontend", "node_modules", "some-package"))
	initialise(filepath.Join("tools", "node_modules", "dependency"))
	initialise(filepath.Join(".cache", "tool"))
	trees := filepath.Join(workspace, "trees")
	require.NoError(t, os.MkdirAll(trees, 0o755))
	require.NoError(t, exec.Command("git", "-C", backend, "worktree", "add", "-q", "-b", "feature/login", filepath.Join(trees, "backend", "feature", "login")).Run())
	initialise(filepath.Join("trees", "standalone"))
	linked := filepath.Join(workspace, "linked")
	require.NoError(t, exec.Command("git", "-C", frontend, "worktree", "add", "-q", "-b", "elsewhere", linked).Run())
	outside := filepath.Join(base, "outside")
	require.NoError(t, os.MkdirAll(outside, 0o755))
	require.NoError(t, exec.Command("git", "init", "-q", outside).Run())
	require.NoError(t, os.Symlink(outside, filepath.Join(workspace, "ext")))
	submoduleLike := filepath.Join(workspace, "pointer")
	require.NoError(t, os.MkdirAll(submoduleLike, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(submoduleLike, ".git"), []byte("gitdir: "+filepath.Join(outside, ".git")+"\n"), 0o644))

	found, err := NewRepositoryProxy().FindRepositories(context.Background(), project.NewRepositorySearchVo(workspace, trees))

	require.NoError(t, err)
	assert.Equal(t, []string{backend, frontend, submoduleLike, api}, found,
		"skipped: dependency and hidden folders, repositories inside one found, the excluded folder, linked worktrees and links")

	t.Run("a .git file that cannot be read is no repository", func(t *testing.T) {
		unreadable := filepath.Join(workspace, "unreadable")
		require.NoError(t, os.MkdirAll(unreadable, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(unreadable, ".git"), []byte("gitdir: /x\n"), 0o000))
		t.Cleanup(func() { _ = os.Remove(filepath.Join(unreadable, ".git")) })

		again, err := NewRepositoryProxy().FindRepositories(context.Background(), project.NewRepositorySearchVo(workspace, trees))

		require.NoError(t, err)
		assert.NotContains(t, again, unreadable)
	})
	t.Run("a missing start folder is refused", func(t *testing.T) {
		_, err := NewRepositoryProxy().FindRepositories(context.Background(), project.NewRepositorySearchVo(filepath.Join(base, "missing"), ""))

		assert.ErrorIs(t, err, project.ErrFolderMissing)
	})
	t.Run("a cancelled search stops", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := NewRepositoryProxy().FindRepositories(cancelled, project.NewRepositorySearchVo(workspace, ""))

		assert.ErrorIs(t, err, context.Canceled)
	})
	t.Run("a folder that cannot be read is passed over", func(t *testing.T) {
		locked := filepath.Join(workspace, "locked")
		require.NoError(t, os.MkdirAll(filepath.Join(locked, "inside"), 0o755))
		require.NoError(t, os.Chmod(locked, 0o000))
		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

		again, err := NewRepositoryProxy().FindRepositories(context.Background(), project.NewRepositorySearchVo(workspace, trees))

		require.NoError(t, err)
		assert.Equal(t, found, again)
	})
}

// TestRepositoryProxy_FindRepositories_TenThousandFolders pins the PRD's performance target: a Project's repositories
// are found within 1 s in a Project Folder of 10,000 searched folders. The best of three searches is measured, so a
// busy machine's one slow moment does not fail it.
func TestRepositoryProxy_FindRepositories_TenThousandFolders(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	workspace := filepath.Join(base, "workspace")
	for group := range 100 {
		for folder := range 100 {
			require.NoError(t, os.MkdirAll(filepath.Join(workspace, fmt.Sprintf("area-%03d", group), fmt.Sprintf("folder-%03d", folder)), 0o755))
		}
	}
	for _, place := range []string{"area-010/folder-005", "area-099/folder-099"} {
		require.NoError(t, os.Mkdir(filepath.Join(workspace, place, ".git"), 0o755))
	}
	repository := new(project.MockProjectRepository)
	repository.On("FindByID", mock.Anything, "id-workspace").Return(&project.Project{ProjectID: "id-workspace", Name: "workspace", RootPath: workspace}, nil)
	useCase := project.NewProjectUseCase(repository, NewRepositoryProxy(), project.NewProjectContextRegistry(), filepath.Join(base, "trees"))

	fastest := time.Hour
	for range 3 {
		started := time.Now()
		repositories, err := useCase.Repositories(context.Background(), "id-workspace")
		fastest = min(fastest, time.Since(started))

		require.NoError(t, err)
		require.Len(t, repositories, 2)
		assert.Equal(t, "area-010/folder-005", repositories[0].Place)
	}

	t.Logf("fastest search of 10,000 folders: %s", fastest)
	assert.Less(t, fastest, time.Second, "10,000 folders must be searched within 1 s")
}
