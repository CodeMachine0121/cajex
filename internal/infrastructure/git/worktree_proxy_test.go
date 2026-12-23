package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	proxy := NewWorktreeProxy(t.TempDir())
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
	t.Run("a branch named in other letters' case is another branch, even where file names ignore case", func(t *testing.T) {
		runGit(t, repository, "branch", "cajex/lower")

		exists, err := proxy.BranchExists(ctx, repository, "CAJEX/LOWER")
		require.NoError(t, err)
		assert.False(t, exists)

		exists, err = proxy.BranchExists(ctx, repository, "cajex/lower")
		require.NoError(t, err)
		assert.True(t, exists)

		exists, err = proxy.BranchExists(ctx, repository, "cajex")
		require.NoError(t, err)
		assert.False(t, exists, "a folder of branches is not a branch")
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

func TestWorktreeProxy_Folders(t *testing.T) {
	proxy := NewWorktreeProxy(t.TempDir())
	ctx := context.Background()
	base := t.TempDir()
	empty := filepath.Join(base, "empty")
	require.NoError(t, os.Mkdir(empty, 0o755))
	full := filepath.Join(base, "full")
	require.NoError(t, os.MkdirAll(filepath.Join(full, "x"), 0o755))
	file := filepath.Join(base, "file")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o644))

	t.Run("an empty folder or nothing is free; a file or a folder with anything is taken", func(t *testing.T) {
		assert.False(t, proxy.FolderIsTaken(ctx, empty))
		assert.False(t, proxy.FolderIsTaken(ctx, filepath.Join(base, "missing")))
		assert.True(t, proxy.FolderIsTaken(ctx, full))
		assert.True(t, proxy.FolderIsTaken(ctx, file))
	})
	t.Run("a folder that cannot be read is taken", func(t *testing.T) {
		locked := filepath.Join(base, "locked")
		require.NoError(t, os.Mkdir(locked, 0o000))
		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

		assert.True(t, proxy.FolderIsTaken(ctx, locked))
	})
	t.Run("empty folders are removed up to the first that is not empty", func(t *testing.T) {
		deep := filepath.Join(full, "a", "b")
		require.NoError(t, os.MkdirAll(deep, 0o755))

		proxy.RemoveEmptyFolders(ctx, []string{deep, filepath.Join(full, "a"), full, base})

		assert.NoDirExists(t, filepath.Join(full, "a"))
		assert.DirExists(t, full, "a folder with something in it stays, and the ones above it too")
		assert.DirExists(t, base)
	})
}

func TestWorktreeProxy_IsValidBranchName(t *testing.T) {
	proxy := NewWorktreeProxy(t.TempDir())
	tests := []struct {
		branch   string
		expected bool
	}{
		{branch: "feature/login", expected: true},
		{branch: "fix-1", expected: true},
		{branch: "feature..login", expected: false},
		{branch: "../escape", expected: false},
		{branch: "-rf", expected: false},
		{branch: "", expected: false},
		{branch: "has space", expected: false},
		{branch: "ends.lock", expected: false},
	}
	for _, tt := range tests {
		t.Run(tt.branch, func(t *testing.T) {
			valid, err := proxy.IsValidBranchName(context.Background(), tt.branch)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, valid)
		})
	}
	t.Run("git that cannot run fails the check", func(t *testing.T) {
		t.Setenv("PATH", "")

		_, err := proxy.IsValidBranchName(context.Background(), "feature/login")

		assert.Error(t, err)
	})
}

func TestWorktreeProxy_RemoteBranch(t *testing.T) {
	proxy := NewWorktreeProxy(t.TempDir())
	ctx := context.Background()
	shared := newRepository(t)
	runGit(t, shared, "branch", "feature/login")
	runGit(t, shared, "branch", "only-upstream")
	repository := newRepository(t)
	runGit(t, repository, "remote", "add", "upstream", shared)
	runGit(t, repository, "fetch", "-q", "upstream")
	runGit(t, repository, "remote", "add", "origin", shared)
	runGit(t, repository, "fetch", "-q", "origin", "feature/login:refs/remotes/origin/feature/login")

	tests := []struct {
		name          string
		branch        string
		expectedRef   string
		expectedFound bool
	}{
		{name: "origin wins when several remotes have the branch", branch: "feature/login", expectedRef: "origin/feature/login", expectedFound: true},
		{name: "another remote's branch is found", branch: "only-upstream", expectedRef: "upstream/only-upstream", expectedFound: true},
		{name: "a branch on no remote is not found", branch: "missing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reference, found, err := proxy.RemoteBranch(ctx, repository, tt.branch)

			require.NoError(t, err)
			assert.Equal(t, tt.expectedFound, found)
			assert.Equal(t, tt.expectedRef, reference)
		})
	}
	t.Run("a folder that is not a repository fails", func(t *testing.T) {
		_, _, err := proxy.RemoteBranch(ctx, t.TempDir(), "main")

		assert.Error(t, err)
	})
	t.Run("remote branches that cannot be read fail", func(t *testing.T) {
		broken := newRepository(t)
		runGit(t, broken, "remote", "add", "origin", shared)
		require.NoError(t, os.WriteFile(filepath.Join(broken, ".git", "packed-refs"), []byte("not a ref line\n"), 0o644))

		_, _, err := proxy.RemoteBranch(ctx, broken, "feature/login")

		assert.Error(t, err)
	})
}

func TestWorktreeProxy_AddWorktreeModes(t *testing.T) {
	proxy := NewWorktreeProxy(t.TempDir())
	ctx := context.Background()
	shared := newRepository(t)
	runGit(t, shared, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--allow-empty", "-m", "remote work")
	runGit(t, shared, "branch", "feature/remote")
	repository := newRepository(t)
	runGit(t, repository, "remote", "add", "origin", shared)
	runGit(t, repository, "fetch", "-q", "origin")
	runGit(t, repository, "branch", "feature/local")
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	t.Run("start makes a new branch from the base in a new nested folder", func(t *testing.T) {
		checkout := filepath.Join(home, "workspace", "backend", "feature", "start")

		require.NoError(t, proxy.AddWorktree(ctx, worktree.AddWorktreeDto{
			RepositoryPath: repository, CheckoutPath: checkout, Branch: "feature/start", Mode: worktree.AddWorktreeModeStart, BaseBranch: "main",
		}))

		assert.Equal(t, "feature/start", strings.TrimSpace(runGit(t, checkout, "branch", "--show-current")))
	})
	t.Run("checkout takes the existing branch over as it is", func(t *testing.T) {
		checkout := filepath.Join(home, "local")
		tip := strings.TrimSpace(runGit(t, repository, "rev-parse", "feature/local"))

		require.NoError(t, proxy.AddWorktree(ctx, worktree.AddWorktreeDto{
			RepositoryPath: repository, CheckoutPath: checkout, Branch: "feature/local", Mode: worktree.AddWorktreeModeCheckout,
		}))

		assert.Equal(t, "feature/local", strings.TrimSpace(runGit(t, checkout, "branch", "--show-current")))
		assert.Equal(t, tip, strings.TrimSpace(runGit(t, checkout, "rev-parse", "HEAD")))
	})
	t.Run("track makes a local branch following the remote one", func(t *testing.T) {
		checkout := filepath.Join(home, "remote")
		remoteTip := strings.TrimSpace(runGit(t, repository, "rev-parse", "origin/feature/remote"))

		require.NoError(t, proxy.AddWorktree(ctx, worktree.AddWorktreeDto{
			RepositoryPath: repository, CheckoutPath: checkout, Branch: "feature/remote", Mode: worktree.AddWorktreeModeTrack,
			RemoteRef: "origin/feature/remote",
		}))

		assert.Equal(t, remoteTip, strings.TrimSpace(runGit(t, checkout, "rev-parse", "HEAD")))
		assert.Equal(t, "origin/feature/remote", strings.TrimSpace(runGit(t, repository, "rev-parse", "--abbrev-ref", "feature/remote@{upstream}")))
	})
	t.Run("checking out a branch in use elsewhere fails", func(t *testing.T) {
		err := proxy.AddWorktree(ctx, worktree.AddWorktreeDto{
			RepositoryPath: repository, CheckoutPath: filepath.Join(home, "again"), Branch: "main", Mode: worktree.AddWorktreeModeCheckout,
		})

		assert.Error(t, err)
	})
}

func TestWorktreeProxy_WorktreeLifecycle(t *testing.T) {
	proxy := NewWorktreeProxy(t.TempDir())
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
	t.Run("every file with uncommitted changes is listed", func(t *testing.T) {
		other := filepath.Join(repository, ".worktrees", "wt-files")
		require.NoError(t, proxy.AddWorktree(ctx, worktree.AddWorktreeDto{RepositoryPath: repository, CheckoutPath: other, Branch: "cajex/files", BaseBranch: "main"}))
		clean, err := proxy.UncommittedFiles(ctx, other)
		require.NoError(t, err)
		assert.Empty(t, clean)

		require.NoError(t, os.WriteFile(filepath.Join(other, "kept.txt"), []byte("one\n"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(other, "old name.txt"), []byte("same content\n"), 0o644))
		runGit(t, other, "add", "-A")
		runGit(t, other, "commit", "-q", "-m", "files")
		require.NoError(t, os.WriteFile(filepath.Join(other, "kept.txt"), []byte("two\n"), 0o644))
		runGit(t, other, "mv", "old name.txt", "新.txt")
		require.NoError(t, os.MkdirAll(filepath.Join(other, "new"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(other, "new", "a.go"), []byte("x"), 0o644))

		paths, err := proxy.UncommittedFiles(ctx, other)

		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"kept.txt", "old name.txt", "新.txt", "new/a.go"}, paths)
	})
	t.Run("a missing folder has no list", func(t *testing.T) {
		_, err := proxy.UncommittedFiles(ctx, filepath.Join(repository, "missing"))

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
	t.Run("adding a branch git already has is refused as an existing branch", func(t *testing.T) {
		runGit(t, repository, "branch", "cajex/taken")

		err := proxy.AddWorktree(ctx, worktree.AddWorktreeDto{
			RepositoryPath: repository, CheckoutPath: filepath.Join(repository, ".worktrees", "wt-4"), Branch: "cajex/taken", BaseBranch: "main",
		})

		assert.ErrorIs(t, err, worktree.ErrWorktreeBranchExists)
	})
	t.Run("adding onto an unknown base fails", func(t *testing.T) {
		err := proxy.AddWorktree(ctx, worktree.AddWorktreeDto{
			RepositoryPath: repository, CheckoutPath: filepath.Join(repository, ".worktrees", "wt-3"), Branch: "cajex/carol", BaseBranch: "nope",
		})

		assert.Error(t, err)
	})
}

// commitFile writes the file in dir and saves it as one change.
func commitFile(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	runGit(t, dir, "add", name)
	runGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-m", "add "+name)
}

func addWorktree(t *testing.T, proxy *WorktreeProxy, repository, name string) string {
	t.Helper()
	checkout := filepath.Join(repository, ".worktrees", name)
	require.NoError(t, proxy.AddWorktree(context.Background(), worktree.AddWorktreeDto{
		RepositoryPath: repository, CheckoutPath: checkout, Branch: "cajex/" + name, BaseBranch: "main",
	}))
	return checkout
}

func TestWorktreeProxy_MergeTree(t *testing.T) {
	proxy := NewWorktreeProxy(t.TempDir())
	ctx := context.Background()

	t.Run("a clean merge returns the tree and no conflicts", func(t *testing.T) {
		repository := newRepository(t)
		checkout := addWorktree(t, proxy, repository, "alice")
		commitFile(t, checkout, "a.txt", "a\n")
		commitFile(t, repository, "c.txt", "c\n")

		merge, err := proxy.MergeTree(ctx, repository, "main", "cajex/alice")

		require.NoError(t, err)
		assert.False(t, merge.HasConflicts())
		files := runGit(t, repository, "ls-tree", "--name-only", merge.TreeID())
		assert.Equal(t, "a.txt\nc.txt\n", files)
	})
	t.Run("every conflicting file is listed and no ref moves", func(t *testing.T) {
		repository := newRepository(t)
		commitFile(t, repository, "one.txt", "base\n")
		commitFile(t, repository, "two.txt", "base\n")
		checkout := addWorktree(t, proxy, repository, "alice")
		commitFile(t, checkout, "one.txt", "theirs\n")
		commitFile(t, checkout, "two.txt", "theirs\n")
		commitFile(t, repository, "one.txt", "mine\n")
		commitFile(t, repository, "two.txt", "mine\n")
		before := runGit(t, repository, "rev-parse", "main")

		merge, err := proxy.MergeTree(ctx, repository, "main", "cajex/alice")

		require.NoError(t, err)
		assert.Equal(t, []string{"one.txt", "two.txt"}, merge.ConflictingPaths())
		assert.Equal(t, before, runGit(t, repository, "rev-parse", "main"))
		assert.Empty(t, runGit(t, repository, "status", "--porcelain", "--untracked-files=no"))
	})
	t.Run("merging against a change id ignores what the branch gained after it", func(t *testing.T) {
		repository := newRepository(t)
		checkout := addWorktree(t, proxy, repository, "alice")
		commitFile(t, checkout, "a.txt", "a\n")
		pinned := strings.TrimSpace(runGit(t, repository, "rev-parse", "main"))
		commitFile(t, repository, "c.txt", "c\n")

		merge, err := proxy.MergeTree(ctx, repository, pinned, "cajex/alice")

		require.NoError(t, err)
		assert.Equal(t, "a.txt\n", runGit(t, repository, "ls-tree", "--name-only", merge.TreeID()))
	})
	t.Run("work landed as one new change is already contained, later work is not", func(t *testing.T) {
		repository := newRepository(t)
		checkout := addWorktree(t, proxy, repository, "alice")
		commitFile(t, checkout, "a.txt", "a\n")
		tip, err := proxy.BranchTip(ctx, repository, "main")
		require.NoError(t, err)
		landing, err := proxy.MergeTree(ctx, repository, tip.CommitID(), "cajex/alice")
		require.NoError(t, err)
		landed, err := proxy.CommitTree(ctx, worktree.CommitTreeDto{RepositoryPath: repository, TreeID: landing.TreeID(), ParentCommitID: tip.CommitID(), Message: "land"})
		require.NoError(t, err)
		require.NoError(t, proxy.UpdateBranch(ctx, repository, "main", landed, tip.CommitID()))

		landedTip, err := proxy.BranchTip(ctx, repository, "main")
		require.NoError(t, err)
		again, err := proxy.MergeTree(ctx, repository, landedTip.CommitID(), "cajex/alice")
		require.NoError(t, err)
		assert.True(t, landedTip.AlreadyContains(again), "the branch's own change is not an ancestor of main, yet main holds it")

		commitFile(t, checkout, "b.txt", "b\n")
		later, err := proxy.MergeTree(ctx, repository, landedTip.CommitID(), "cajex/alice")
		require.NoError(t, err)
		assert.False(t, landedTip.AlreadyContains(later))
	})
	t.Run("an unknown branch fails", func(t *testing.T) {
		_, err := proxy.MergeTree(ctx, newRepository(t), "main", "nope")

		assert.Error(t, err)
	})
}

func TestWorktreeProxy_BranchTipAndCommit(t *testing.T) {
	proxy := NewWorktreeProxy(t.TempDir())
	ctx := context.Background()
	repository := newRepository(t)
	checkout := addWorktree(t, proxy, repository, "alice")
	commitFile(t, checkout, "a.txt", "a\n")

	t.Run("the tip names the latest change and its tree", func(t *testing.T) {
		tip, err := proxy.BranchTip(ctx, repository, "cajex/alice")

		require.NoError(t, err)
		assert.Equal(t, strings.TrimSpace(runGit(t, repository, "rev-parse", "cajex/alice")), tip.CommitID())
		assert.Equal(t, strings.TrimSpace(runGit(t, repository, "rev-parse", "cajex/alice^{tree}")), tip.TreeID())
	})
	t.Run("an unknown branch has no tip", func(t *testing.T) {
		_, err := proxy.BranchTip(ctx, repository, "nope")

		assert.Error(t, err)
	})
	t.Run("a change is written on top of the parent with the message", func(t *testing.T) {
		mainTip, err := proxy.BranchTip(ctx, repository, "main")
		require.NoError(t, err)
		aliceTip, err := proxy.BranchTip(ctx, repository, "cajex/alice")
		require.NoError(t, err)

		commitID, err := proxy.CommitTree(ctx, worktree.CommitTreeDto{
			RepositoryPath: repository, TreeID: aliceTip.TreeID(), ParentCommitID: mainTip.CommitID(), Message: "add a",
		})

		require.NoError(t, err)
		assert.Equal(t, mainTip.CommitID(), strings.TrimSpace(runGit(t, repository, "log", "-1", "--format=%P", commitID)))
		assert.Equal(t, "add a", strings.TrimSpace(runGit(t, repository, "log", "-1", "--format=%s", commitID)))
	})
	t.Run("a bad tree fails", func(t *testing.T) {
		_, err := proxy.CommitTree(ctx, worktree.CommitTreeDto{RepositoryPath: repository, TreeID: "nope", ParentCommitID: "nope", Message: "x"})

		assert.Error(t, err)
	})
}

func TestWorktreeProxy_CheckoutOfBranch(t *testing.T) {
	proxy := NewWorktreeProxy(t.TempDir())
	ctx := context.Background()

	t.Run("the repository folder is found when the branch is open there", func(t *testing.T) {
		repository := newRepository(t)

		folder, found, err := proxy.CheckoutOfBranch(ctx, repository, "main")

		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, repository, folder)
	})
	t.Run("another worktree is found when the branch was switched there", func(t *testing.T) {
		repository := newRepository(t)
		runGit(t, repository, "switch", "-c", "develop")
		first := addWorktree(t, proxy, repository, "alice")
		runGit(t, first, "switch", "main")
		addWorktree(t, proxy, repository, "bob")

		folder, found, err := proxy.CheckoutOfBranch(ctx, repository, "main")

		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, first, folder)
	})
	t.Run("a branch open nowhere is not found", func(t *testing.T) {
		repository := newRepository(t)
		runGit(t, repository, "branch", "develop")

		_, found, err := proxy.CheckoutOfBranch(ctx, repository, "develop")

		require.NoError(t, err)
		assert.False(t, found)
	})
	t.Run("a worktree whose folder is gone does not count", func(t *testing.T) {
		repository := newRepository(t)
		runGit(t, repository, "switch", "-c", "develop")
		gone := addWorktree(t, proxy, repository, "alice")
		runGit(t, gone, "switch", "main")
		require.NoError(t, os.RemoveAll(gone))

		_, found, err := proxy.CheckoutOfBranch(ctx, repository, "main")

		require.NoError(t, err)
		assert.False(t, found)
	})
	t.Run("a folder that is not a repository fails", func(t *testing.T) {
		_, _, err := proxy.CheckoutOfBranch(ctx, t.TempDir(), "main")

		assert.Error(t, err)
	})
}

func TestWorktreeProxy_MovingTheBaseBranch(t *testing.T) {
	proxy := NewWorktreeProxy(t.TempDir())
	ctx := context.Background()
	// prepare cuts a worktree with one saved file and returns the repository, the base tip and the merged change.
	prepare := func(t *testing.T) (repository string, tip worktree.BranchTipVo, merged string) {
		repository = newRepository(t)
		checkout := addWorktree(t, proxy, repository, "alice")
		commitFile(t, checkout, "a.txt", "theirs\n")
		merge, err := proxy.MergeTree(ctx, repository, "main", "cajex/alice")
		require.NoError(t, err)
		tip, err = proxy.BranchTip(ctx, repository, "main")
		require.NoError(t, err)
		merged, err = proxy.CommitTree(ctx, worktree.CommitTreeDto{RepositoryPath: repository, TreeID: merge.TreeID(), ParentCommitID: tip.CommitID(), Message: "merge"})
		require.NoError(t, err)
		return repository, tip, merged
	}

	t.Run("update moves the branch while it is unchanged", func(t *testing.T) {
		repository, tip, merged := prepare(t)

		require.NoError(t, proxy.UpdateBranch(ctx, repository, "main", merged, tip.CommitID()))

		assert.Equal(t, merged, strings.TrimSpace(runGit(t, repository, "rev-parse", "main")))
	})
	t.Run("update is refused when the branch moved meanwhile", func(t *testing.T) {
		repository, tip, merged := prepare(t)
		commitFile(t, repository, "c.txt", "c\n")
		moved := runGit(t, repository, "rev-parse", "main")

		err := proxy.UpdateBranch(ctx, repository, "main", merged, tip.CommitID())

		assert.ErrorIs(t, err, worktree.ErrBaseBranchMoved)
		assert.Equal(t, moved, runGit(t, repository, "rev-parse", "main"))
	})
	t.Run("update fails for another reason", func(t *testing.T) {
		assert.Error(t, proxy.UpdateBranch(ctx, t.TempDir(), "main", "a", "b"))
	})
	t.Run("fast-forward brings the files of an open folder along", func(t *testing.T) {
		repository, _, merged := prepare(t)

		require.NoError(t, proxy.FastForwardCheckout(ctx, repository, merged))

		assert.FileExists(t, filepath.Join(repository, "a.txt"))
		changed, err := proxy.HasUncommittedTrackedChanges(ctx, repository)
		require.NoError(t, err)
		assert.False(t, changed)
	})
	t.Run("fast-forward keeps an untracked file the merge does not touch", func(t *testing.T) {
		repository, _, merged := prepare(t)
		require.NoError(t, os.WriteFile(filepath.Join(repository, "notes.txt"), []byte("mine"), 0o644))

		require.NoError(t, proxy.FastForwardCheckout(ctx, repository, merged))

		assert.FileExists(t, filepath.Join(repository, "notes.txt"))
	})
	t.Run("fast-forward refuses to overwrite an untracked file", func(t *testing.T) {
		repository, tip, merged := prepare(t)
		require.NoError(t, os.WriteFile(filepath.Join(repository, "a.txt"), []byte("mine"), 0o644))

		err := proxy.FastForwardCheckout(ctx, repository, merged)

		assert.ErrorIs(t, err, worktree.ErrUntrackedFileWouldBeOverwritten)
		assert.Equal(t, tip.CommitID(), strings.TrimSpace(runGit(t, repository, "rev-parse", "main")))
		content, readErr := os.ReadFile(filepath.Join(repository, "a.txt"))
		require.NoError(t, readErr)
		assert.Equal(t, "mine", string(content))
	})
	t.Run("fast-forward refuses when the branch is no longer behind the change", func(t *testing.T) {
		repository, _, merged := prepare(t)
		commitFile(t, repository, "c.txt", "c\n")

		err := proxy.FastForwardCheckout(ctx, repository, merged)

		assert.ErrorIs(t, err, worktree.ErrBaseBranchMoved)
	})
	t.Run("fast-forward fails for another reason", func(t *testing.T) {
		assert.Error(t, proxy.FastForwardCheckout(ctx, t.TempDir(), "abc"))
	})
	t.Run("an edit to a tracked file counts, an untracked file does not", func(t *testing.T) {
		repository := newRepository(t)
		commitFile(t, repository, "README", "x\n")
		require.NoError(t, os.WriteFile(filepath.Join(repository, "notes.txt"), []byte("n"), 0o644))
		clean, err := proxy.HasUncommittedTrackedChanges(ctx, repository)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(repository, "README"), []byte("y\n"), 0o644))
		dirty, err := proxy.HasUncommittedTrackedChanges(ctx, repository)
		require.NoError(t, err)

		assert.False(t, clean)
		assert.True(t, dirty)
	})
	t.Run("the tracked-change check fails outside a repository", func(t *testing.T) {
		_, err := proxy.HasUncommittedTrackedChanges(ctx, t.TempDir())

		assert.Error(t, err)
	})
}

func TestWorktreeProxy_DiffStat(t *testing.T) {
	proxy := NewWorktreeProxy(t.TempDir())
	ctx := context.Background()

	t.Run("each file lists its added and removed lines and base work is left out", func(t *testing.T) {
		repository := newRepository(t)
		commitFile(t, repository, "README", "one\n")
		checkout := addWorktree(t, proxy, repository, "alice")
		commitFile(t, checkout, "a.txt", "1\n2\n3\n")
		commitFile(t, checkout, "README", "uno\n")
		commitFile(t, repository, "c.txt", "c\n")

		changes, err := proxy.DiffStat(ctx, repository, "main", "cajex/alice")

		require.NoError(t, err)
		assert.Equal(t, []worktree.FileChangeDto{
			{Path: "README", AddedLines: 1, RemovedLines: 1},
			{Path: "a.txt", AddedLines: 3},
		}, changes)
	})
	t.Run("a binary file counts as zero lines", func(t *testing.T) {
		repository := newRepository(t)
		checkout := addWorktree(t, proxy, repository, "alice")
		require.NoError(t, os.WriteFile(filepath.Join(checkout, "blob.bin"), []byte{0, 1, 2, 0}, 0o644))
		runGit(t, checkout, "add", "blob.bin")
		runGit(t, checkout, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-m", "blob")

		changes, err := proxy.DiffStat(ctx, repository, "main", "cajex/alice")

		require.NoError(t, err)
		assert.Equal(t, []worktree.FileChangeDto{{Path: "blob.bin", Binary: true}}, changes)
	})
	t.Run("no saved work is an empty list", func(t *testing.T) {
		repository := newRepository(t)
		addWorktree(t, proxy, repository, "alice")

		changes, err := proxy.DiffStat(ctx, repository, "main", "cajex/alice")

		require.NoError(t, err)
		assert.Empty(t, changes)
	})
	t.Run("an unknown branch fails", func(t *testing.T) {
		_, err := proxy.DiffStat(ctx, newRepository(t), "main", "nope")

		assert.Error(t, err)
	})
}

func TestWorktreeProxy_DiffStats(t *testing.T) {
	proxy := NewWorktreeProxy(t.TempDir())
	ctx := context.Background()
	commit := func(t *testing.T, dir, message string) {
		t.Helper()
		runGit(t, dir, "add", "-A")
		runGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-m", message)
	}
	// branchCheckout returns a linked checkout on a new branch cut from main.
	branchCheckout := func(t *testing.T) (repository, checkout string) {
		t.Helper()
		repository = newRepository(t)
		checkout = filepath.Join(repository, ".worktrees", "wt-1")
		require.NoError(t, proxy.AddWorktree(ctx, worktree.AddWorktreeDto{
			RepositoryPath: repository, CheckoutPath: checkout, Branch: "cajex/helper", BaseBranch: "main",
		}))
		return repository, checkout
	}

	t.Run("a checkout with no changes counts zero", func(t *testing.T) {
		_, checkout := branchCheckout(t)

		stats, err := proxy.DiffStats(ctx, checkout, "main")

		require.NoError(t, err)
		assert.Equal(t, worktree.DiffStatsDto{}, stats)
	})
	t.Run("a new uncommitted file of 3 lines counts 1 file and 3 insertions", func(t *testing.T) {
		_, checkout := branchCheckout(t)
		require.NoError(t, os.WriteFile(filepath.Join(checkout, "login.txt"), []byte("a\nb\nc\n"), 0o644))

		stats, err := proxy.DiffStats(ctx, checkout, "main")

		require.NoError(t, err)
		assert.Equal(t, worktree.DiffStatsDto{FilesChanged: 1, Insertions: 3, Deletions: 0}, stats)
	})
	t.Run("committed, uncommitted and removed lines all count; ignored files do not", func(t *testing.T) {
		repository := newRepository(t)
		require.NoError(t, os.WriteFile(filepath.Join(repository, "base.txt"), []byte("one\ntwo\n"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(repository, ".gitignore"), []byte("*.log\n"), 0o644))
		commit(t, repository, "base files")
		checkout := filepath.Join(repository, ".worktrees", "wt-1")
		require.NoError(t, proxy.AddWorktree(ctx, worktree.AddWorktreeDto{
			RepositoryPath: repository, CheckoutPath: checkout, Branch: "cajex/helper", BaseBranch: "main",
		}))
		require.NoError(t, os.WriteFile(filepath.Join(checkout, "committed.txt"), []byte("x\n"), 0o644))
		commit(t, checkout, "work")
		require.NoError(t, os.WriteFile(filepath.Join(checkout, "base.txt"), []byte("one\n"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(checkout, "debug.log"), []byte("noise\nnoise\n"), 0o644))

		stats, err := proxy.DiffStats(ctx, checkout, "main")

		require.NoError(t, err)
		assert.Equal(t, worktree.DiffStatsDto{FilesChanged: 2, Insertions: 1, Deletions: 1}, stats)
	})
	t.Run("counting leaves the checkout's own staging area alone", func(t *testing.T) {
		_, checkout := branchCheckout(t)
		require.NoError(t, os.WriteFile(filepath.Join(checkout, "login.txt"), []byte("a\n"), 0o644))

		_, err := proxy.DiffStats(ctx, checkout, "main")

		require.NoError(t, err)
		assert.Equal(t, "?? login.txt\n", runGit(t, checkout, "status", "--porcelain"))
	})
	t.Run("a base branch that does not exist is refused", func(t *testing.T) {
		_, checkout := branchCheckout(t)

		_, err := proxy.DiffStats(ctx, checkout, "nope")

		assert.ErrorIs(t, err, worktree.ErrBaseBranchNotFound)
	})
	t.Run("a cancelled call reports the cancellation", func(t *testing.T) {
		_, checkout := branchCheckout(t)
		cancelled, cancel := context.WithCancel(ctx)
		cancel()

		_, err := proxy.DiffStats(cancelled, checkout, "main")

		assert.ErrorIs(t, err, context.Canceled)
	})
}

func TestWorktreeProxy_DefaultBranch(t *testing.T) {
	proxy := NewWorktreeProxy(t.TempDir())
	ctx := context.Background()
	tests := []struct {
		name          string
		prepare       func(t *testing.T, repository string)
		expected      string
		expectedError error
	}{
		{
			name:     "main when there is no remote",
			prepare:  func(*testing.T, string) {},
			expected: "main",
		},
		{
			name: "the branch origin/HEAD names comes first",
			prepare: func(t *testing.T, repository string) {
				runGit(t, repository, "branch", "trunk")
				runGit(t, repository, "update-ref", "refs/remotes/origin/trunk", "HEAD")
				runGit(t, repository, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk")
			},
			expected: "trunk",
		},
		{
			name: "master when there is no main",
			prepare: func(t *testing.T, repository string) {
				runGit(t, repository, "branch", "-m", "main", "master")
			},
			expected: "master",
		},
		{
			name: "the branch checked out in the repository folder when there is neither",
			prepare: func(t *testing.T, repository string) {
				runGit(t, repository, "branch", "-m", "main", "develop")
			},
			expected: "develop",
		},
		{
			name: "none when the repository folder is detached",
			prepare: func(t *testing.T, repository string) {
				runGit(t, repository, "branch", "-m", "main", "develop")
				runGit(t, repository, "checkout", "--detach")
			},
			expectedError: worktree.ErrBaseBranchNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := newRepository(t)
			tt.prepare(t, repository)

			branch, err := proxy.DefaultBranch(ctx, repository)

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expected, branch)
		})
	}
}

// An option-shaped revision must reach git as a revision: git then refuses it as unknown instead of obeying it. Each
// case would make git write the file named in --output if the revision were read as an option.
func TestWorktreeProxy_RevisionsAreNeverReadAsOptions(t *testing.T) {
	proxy := NewWorktreeProxy(t.TempDir())
	ctx := context.Background()
	repository := newRepository(t)
	checkout := addWorktree(t, proxy, repository, "alice")
	commitFile(t, checkout, "a.txt", "a\n")
	outputFile := filepath.Join(t.TempDir(), "written")
	optionShaped := "--output=" + outputFile

	tests := []struct {
		name string
		call func() error
	}{
		{"diff stat against an option-shaped base", func() error {
			_, err := proxy.DiffStat(ctx, repository, optionShaped, "cajex/alice")
			return err
		}},
		{"diff stat of an option-shaped branch", func() error {
			_, err := proxy.DiffStat(ctx, repository, "main", optionShaped)
			return err
		}},
		{"diff stats against an option-shaped base", func() error {
			_, err := proxy.DiffStats(ctx, checkout, optionShaped)
			return err
		}},
		{"merge tree onto an option-shaped base", func() error {
			_, err := proxy.MergeTree(ctx, repository, optionShaped, "cajex/alice")
			return err
		}},
		{"merge tree of an option-shaped branch", func() error {
			_, err := proxy.MergeTree(ctx, repository, "main", optionShaped)
			return err
		}},
		{"fast-forward to an option-shaped change", func() error {
			return proxy.FastForwardCheckout(ctx, repository, optionShaped)
		}},
		{"commit an option-shaped tree", func() error {
			_, err := proxy.CommitTree(ctx, worktree.CommitTreeDto{RepositoryPath: repository, TreeID: optionShaped, ParentCommitID: "main", Message: "m"})
			return err
		}},
		{"branch tip of an option-shaped branch", func() error {
			_, err := proxy.BranchTip(ctx, repository, optionShaped)
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call()

			assert.Error(t, err)
			assert.NoFileExists(t, outputFile)
		})
	}
}
