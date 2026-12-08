package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/worktree"
)

func runGit(t *testing.T, dir string, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", dir}, arguments...)...)
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
	return string(output)
}

// newRepository makes a throwaway repository on branch main with one commit; its path has symlinks resolved.
func newRepository(t *testing.T) string {
	t.Helper()
	directory, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	runGit(t, directory, "init", "-b", "main")
	runGit(t, directory, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--allow-empty", "-m", "initial")
	return directory
}

func TestWorktreeProxy_Repository(t *testing.T) {
	proxy := NewWorktreeProxy()
	ctx := context.Background()
	repository := newRepository(t)
	require.NoError(t, os.MkdirAll(filepath.Join(repository, "sub"), 0o755))

	t.Run("the root of a folder inside the repository is the top folder", func(t *testing.T) {
		root, err := proxy.RepositoryRoot(ctx, filepath.Join(repository, "sub"))

		require.NoError(t, err)
		assert.Equal(t, repository, root)
	})
	t.Run("a folder outside any repository is refused", func(t *testing.T) {
		_, err := proxy.RepositoryRoot(ctx, t.TempDir())

		assert.ErrorIs(t, err, worktree.ErrNotARepository)
	})
	t.Run("a missing folder is refused", func(t *testing.T) {
		_, err := proxy.RepositoryRoot(ctx, filepath.Join(repository, "missing"))

		assert.ErrorIs(t, err, worktree.ErrNotARepository)
	})
	t.Run("a cancelled call reports the cancellation", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()

		_, err := proxy.RepositoryRoot(cancelled, repository)

		assert.ErrorIs(t, err, context.Canceled)
	})
	t.Run("the current branch is reported", func(t *testing.T) {
		branch, err := proxy.CurrentBranch(ctx, repository)

		require.NoError(t, err)
		assert.Equal(t, "main", branch)
	})
	t.Run("a detached HEAD has no current branch", func(t *testing.T) {
		detached := newRepository(t)
		runGit(t, detached, "checkout", "--detach")

		_, err := proxy.CurrentBranch(ctx, detached)

		assert.ErrorIs(t, err, worktree.ErrNoCurrentBranch)
	})
	t.Run("branch existence is told apart", func(t *testing.T) {
		exists, err := proxy.BranchExists(ctx, repository, "main")
		require.NoError(t, err)
		assert.True(t, exists)

		exists, err = proxy.BranchExists(ctx, repository, "nope")
		require.NoError(t, err)
		assert.False(t, exists)
	})
	t.Run("a folder that is not a repository fails the branch lookup", func(t *testing.T) {
		_, err := proxy.BranchExists(ctx, t.TempDir(), "main")

		assert.Error(t, err)
	})
	t.Run("path existence is told apart", func(t *testing.T) {
		assert.True(t, proxy.PathExists(ctx, repository))
		assert.False(t, proxy.PathExists(ctx, filepath.Join(repository, "missing")))
	})
}

func TestWorktreeProxy_ExcludeList(t *testing.T) {
	proxy := NewWorktreeProxy()
	ctx := context.Background()

	t.Run("a missing list reads as empty and is created on write", func(t *testing.T) {
		repository := newRepository(t)
		require.NoError(t, os.RemoveAll(filepath.Join(repository, ".git", "info")))

		content, err := proxy.ReadExcludeList(ctx, repository)
		require.NoError(t, err)
		assert.Equal(t, "", content)

		require.NoError(t, proxy.WriteExcludeList(ctx, repository, ".worktrees/\n"))
		content, err = proxy.ReadExcludeList(ctx, repository)
		require.NoError(t, err)
		assert.Equal(t, ".worktrees/\n", content)
	})
	t.Run("a folder that is not a repository fails", func(t *testing.T) {
		_, readErr := proxy.ReadExcludeList(ctx, t.TempDir())
		writeErr := proxy.WriteExcludeList(ctx, t.TempDir(), "x")

		assert.Error(t, readErr)
		assert.Error(t, writeErr)
	})
}

func TestWorktreeProxy_WorktreeLifecycle(t *testing.T) {
	proxy := NewWorktreeProxy()
	ctx := context.Background()
	repository := newRepository(t)
	checkout := filepath.Join(repository, ".worktrees", "wt-1")

	require.NoError(t, proxy.AddWorktree(ctx, worktree.AddWorktreeDto{
		RepositoryPath: repository, CheckoutPath: checkout, Branch: "cajex/alice", BaseBranch: "main",
	}))
	assert.True(t, proxy.PathExists(ctx, checkout))
	assert.Contains(t, runGit(t, repository, "worktree", "list", "--porcelain"), checkout)

	t.Run("a clean worktree has no changes", func(t *testing.T) {
		changed, err := proxy.HasUncommittedChanges(ctx, checkout)

		require.NoError(t, err)
		assert.False(t, changed)
	})
	t.Run("an untracked file counts as a change", func(t *testing.T) {
		require.NoError(t, os.WriteFile(filepath.Join(checkout, "notes.txt"), []byte("x"), 0o644))

		changed, err := proxy.HasUncommittedChanges(ctx, checkout)

		require.NoError(t, err)
		assert.True(t, changed)
	})
	t.Run("a missing folder fails the change check", func(t *testing.T) {
		_, err := proxy.HasUncommittedChanges(ctx, filepath.Join(repository, "missing"))

		assert.Error(t, err)
	})
	t.Run("removal forces past the unsaved file, then the branch goes", func(t *testing.T) {
		require.NoError(t, proxy.RemoveWorktree(ctx, repository, checkout))
		assert.False(t, proxy.PathExists(ctx, checkout))

		require.NoError(t, proxy.DeleteBranch(ctx, repository, "cajex/alice"))
		exists, err := proxy.BranchExists(ctx, repository, "cajex/alice")
		require.NoError(t, err)
		assert.False(t, exists)
	})
	t.Run("deleting a branch that is already gone is fine", func(t *testing.T) {
		assert.NoError(t, proxy.DeleteBranch(ctx, repository, "cajex/alice"))
	})
	t.Run("a worktree whose folder was deleted by hand is pruned away", func(t *testing.T) {
		handmade := filepath.Join(repository, ".worktrees", "wt-2")
		require.NoError(t, proxy.AddWorktree(ctx, worktree.AddWorktreeDto{
			RepositoryPath: repository, CheckoutPath: handmade, Branch: "cajex/bob", BaseBranch: "main",
		}))
		require.NoError(t, os.RemoveAll(handmade))

		require.NoError(t, proxy.RemoveWorktree(ctx, repository, handmade))

		assert.NotContains(t, runGit(t, repository, "worktree", "list", "--porcelain"), handmade)
	})
	t.Run("a branch lookup failure surfaces from the branch deletion", func(t *testing.T) {
		assert.Error(t, proxy.DeleteBranch(ctx, t.TempDir(), "cajex/alice"))
	})
	t.Run("adding onto an unknown base fails", func(t *testing.T) {
		err := proxy.AddWorktree(ctx, worktree.AddWorktreeDto{
			RepositoryPath: repository, CheckoutPath: filepath.Join(repository, ".worktrees", "wt-3"), Branch: "cajex/carol", BaseBranch: "nope",
		})

		assert.Error(t, err)
	})
}
