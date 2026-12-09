package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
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
