//go:build acceptance

package acceptance

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
)

var worktreeIDPattern = regexp.MustCompile(`^wt-[0-9a-f]{8}$`)

// ---- helpers (all prefixed to avoid clashing with other acceptance files) ----

func wtGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoErrorf(t, err, "git %v in %s: %s", args, dir, out)
	return strings.TrimSpace(string(out))
}

func wtResolve(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	require.NoError(t, err)
	return resolved
}

func wtExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func wtBranchExists(t *testing.T, repo, branch string) bool {
	t.Helper()
	return wtGit(t, repo, "branch", "--list", branch) != ""
}

func wtCommitFile(t *testing.T, repo, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(repo, name), []byte(content), 0o644))
	wtGit(t, repo, "add", name)
	wtGit(t, repo, "commit", "-m", "add "+name)
}

func wtClient(d *Daemon) worktreev1connect.WorktreeServiceClient {
	return NewClient(d, worktreev1connect.NewWorktreeServiceClient)
}

func wtCreate(t *testing.T, c worktreev1connect.WorktreeServiceClient, repo, owner, base string) *worktreev1.Worktree {
	t.Helper()
	res, err := c.CreateWorktree(context.Background(), connect.NewRequest(&worktreev1.CreateWorktreeRequest{
		RepositoryPath: repo, OwnerName: owner, BaseBranch: base,
	}))
	require.NoError(t, err)
	require.NotNil(t, res.Msg.Worktree)
	return res.Msg.Worktree
}

func wtTryCreate(c worktreev1connect.WorktreeServiceClient, repo, owner, base string) error {
	_, err := c.CreateWorktree(context.Background(), connect.NewRequest(&worktreev1.CreateWorktreeRequest{
		RepositoryPath: repo, OwnerName: owner, BaseBranch: base,
	}))
	return err
}

func wtList(t *testing.T, c worktreev1connect.WorktreeServiceClient, repo string) []*worktreev1.Worktree {
	t.Helper()
	res, err := c.ListWorktrees(context.Background(), connect.NewRequest(&worktreev1.ListWorktreesRequest{RepositoryPath: repo}))
	require.NoError(t, err)
	return res.Msg.Worktrees
}

func wtRemove(c worktreev1connect.WorktreeServiceClient, id string, force bool) error {
	_, err := c.RemoveWorktree(context.Background(), connect.NewRequest(&worktreev1.RemoveWorktreeRequest{WorktreeId: id, Force: force}))
	return err
}

func wtRequireRefusal(t *testing.T, err error, code connect.Code, message string) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, code, connect.CodeOf(err), "error: %v", err)
	var connectErr *connect.Error
	require.ErrorAs(t, err, &connectErr)
	assert.Contains(t, connectErr.Message(), message)
}

func wtListedIDs(worktrees []*worktreev1.Worktree) []string {
	ids := make([]string, 0, len(worktrees))
	for _, w := range worktrees {
		ids = append(ids, w.WorktreeId)
	}
	return ids
}

func wtCLIEnv(d *Daemon) []string { return []string{"CAJEX_HOME=" + d.Home} }

func wtExcludePath(repo string) string { return filepath.Join(repo, ".git", "info", "exclude") }

// wtRegister registers the folder as a Project of the daemon.
func wtRegister(t *testing.T, d *Daemon, folder string) {
	t.Helper()
	_, err := NewClient(d, projectv1connect.NewProjectServiceClient).RegisterProject(context.Background(),
		connect.NewRequest(&projectv1.RegisterProjectRequest{Path: folder}))
	require.NoError(t, err)
}

// wtKeptAt is where the daemon keeps a worktree of the repository registered as its own Project, on the branch: the
// Worktree Home under the Cajex Home, then the Project (named after the repository's folder), then the branch.
func wtKeptAt(t *testing.T, d *Daemon, repo, branch string) string {
	t.Helper()
	return filepath.Join(wtResolve(t, d.Home), "worktrees", filepath.Base(repo), branch)
}

// wtStart starts an in-memory daemon with a fresh repository registered as a Project: worktrees are cut from the
// repositories of a Project.
func wtStart(t *testing.T, opts ...DaemonOption) (*Daemon, worktreev1connect.WorktreeServiceClient, string) {
	t.Helper()
	d := StartDaemon(t, opts...)
	repo := NewGitRepo(t)
	wtRegister(t, d, repo)
	return d, wtClient(d), repo
}

// ---- US-01 ----

func TestWorktree_US01_Create(t *testing.T) {
	t.Run("A Worktree is created from the current branch", func(t *testing.T) {
		d, c, repo := wtStart(t)
		started := time.Now()
		w := wtCreate(t, c, repo, "Coder 1", "")
		elapsed := time.Since(started)

		assert.Regexp(t, worktreeIDPattern, w.WorktreeId)
		assert.Equal(t, wtKeptAt(t, d, repo, "cajex/coder-1"), w.CheckoutPath)
		assert.Equal(t, "cajex/coder-1", w.Branch)
		assert.Equal(t, "main", w.BaseBranch)
		assert.Less(t, elapsed, time.Second)

		assert.Equal(t, "cajex/coder-1", wtGit(t, w.CheckoutPath, "rev-parse", "--abbrev-ref", "HEAD"))
		assert.Equal(t, wtGit(t, repo, "rev-parse", "main"), wtGit(t, w.CheckoutPath, "rev-parse", "HEAD"))
	})

	t.Run("A Worktree is created from a named Base Branch", func(t *testing.T) {
		_, c, repo := wtStart(t)
		wtGit(t, repo, "checkout", "-b", "develop")
		wtCommitFile(t, repo, "dev.txt", "dev")
		wtGit(t, repo, "checkout", "main")

		w := wtCreate(t, c, repo, "api", "develop")
		assert.Equal(t, "cajex/api", w.Branch)
		assert.Equal(t, "develop", w.BaseBranch)
		assert.Equal(t, wtGit(t, repo, "rev-parse", "develop"), wtGit(t, w.CheckoutPath, "rev-parse", "HEAD"))
		assert.NotEqual(t, wtGit(t, repo, "rev-parse", "main"), wtGit(t, w.CheckoutPath, "rev-parse", "HEAD"))
	})

	t.Run("The owner name is turned into a slug for the branch", func(t *testing.T) {
		_, c, repo := wtStart(t)
		w := wtCreate(t, c, repo, "  --Fix__Login!!  ", "")
		assert.Equal(t, "cajex/fix-login", w.Branch)
		assert.Equal(t, "cajex/fix-login", wtGit(t, w.CheckoutPath, "rev-parse", "--abbrev-ref", "HEAD"))
	})

	t.Run("An owner name with nothing usable is refused", func(t *testing.T) {
		_, c, repo := wtStart(t)
		err := wtTryCreate(c, repo, "!!!", "")
		wtRequireRefusal(t, err, connect.CodeInvalidArgument, "owner name is not usable")
		assert.False(t, wtExists(filepath.Join(repo, ".worktrees")) && dirHasEntries(t, filepath.Join(repo, ".worktrees")))
		assert.Empty(t, wtGit(t, repo, "branch", "--list", "cajex/*"))
	})

	t.Run("An empty owner name is refused", func(t *testing.T) {
		_, c, repo := wtStart(t)
		err := wtTryCreate(c, repo, "", "")
		wtRequireRefusal(t, err, connect.CodeInvalidArgument, "owner name is not usable")
	})

	t.Run("A folder that is not a repository is refused", func(t *testing.T) {
		d := StartDaemon(t)
		c := wtClient(d)
		plain := NewTempHome(t)
		wtRegister(t, d, plain)
		err := wtTryCreate(c, plain, "api", "")
		wtRequireRefusal(t, err, connect.CodeFailedPrecondition, "this Project has no repository")
	})

	t.Run("A folder in no Project is refused", func(t *testing.T) {
		d := StartDaemon(t)
		err := wtTryCreate(wtClient(d), NewGitRepo(t), "api", "")
		wtRequireRefusal(t, err, connect.CodeFailedPrecondition, "folder is not inside a Project")
	})

	t.Run("An unknown Base Branch is refused", func(t *testing.T) {
		_, c, repo := wtStart(t)
		err := wtTryCreate(c, repo, "api", "nope")
		wtRequireRefusal(t, err, connect.CodeNotFound, "base branch not found")
		assert.False(t, wtBranchExists(t, repo, "cajex/api"))
	})

	t.Run("A repository on no branch needs a named Base Branch", func(t *testing.T) {
		_, c, repo := wtStart(t)
		wtGit(t, repo, "checkout", "--detach")
		err := wtTryCreate(c, repo, "api", "")
		wtRequireRefusal(t, err, connect.CodeFailedPrecondition, "repository has no current branch; name a base branch")
	})

	t.Run("A second Worktree for the same branch is refused", func(t *testing.T) {
		_, c, repo := wtStart(t)
		wtCreate(t, c, repo, "api", "")
		err := wtTryCreate(c, repo, "api", "")
		wtRequireRefusal(t, err, connect.CodeAlreadyExists, "worktree branch already exists")
		assert.Len(t, wtList(t, c, repo), 1)
	})

	t.Run("Two Worktrees in one repository get different identifiers", func(t *testing.T) {
		_, c, repo := wtStart(t)
		a := wtCreate(t, c, repo, "a", "")
		b := wtCreate(t, c, repo, "b", "")
		assert.NotEqual(t, a.WorktreeId, b.WorktreeId)
		assert.NotEqual(t, a.CheckoutPath, b.CheckoutPath)
	})

	t.Run("A folder inside the repository stands for the repository", func(t *testing.T) {
		d, c, repo := wtStart(t)
		sub := filepath.Join(repo, "src")
		require.NoError(t, os.MkdirAll(sub, 0o755))
		w := wtCreate(t, c, sub, "api", "")
		assert.Equal(t, wtKeptAt(t, d, repo, "cajex/api"), w.CheckoutPath)
		assert.Equal(t, wtResolve(t, repo), w.RepositoryPath)
	})
}

func dirHasEntries(t *testing.T, dir string) bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	return len(entries) > 0
}

// ---- US-02 ----

func TestWorktree_US02_IgnoreLine(t *testing.T) {
	// Worktrees are kept under the Worktree Home now: nothing is ever written to the repository's private ignore list.
	t.Run("The private ignore list is left untouched on create", func(t *testing.T) {
		_, c, repo := wtStart(t)
		require.NoError(t, os.MkdirAll(filepath.Dir(wtExcludePath(repo)), 0o755))
		require.NoError(t, os.WriteFile(wtExcludePath(repo), []byte("*.log"), 0o644))

		wtCreate(t, c, repo, "a", "")
		wtCreate(t, c, repo, "b", "")

		content, err := os.ReadFile(wtExcludePath(repo))
		require.NoError(t, err)
		assert.Equal(t, "*.log", string(content))
		assert.Empty(t, wtGit(t, repo, "status", "--porcelain"))
	})

	t.Run("A missing private ignore list stays missing", func(t *testing.T) {
		_, c, repo := wtStart(t)
		require.NoError(t, os.RemoveAll(wtExcludePath(repo)))

		wtCreate(t, c, repo, "api", "")

		assert.False(t, wtExists(wtExcludePath(repo)))
	})
}

// ---- US-03 ----

func TestWorktree_US03_List(t *testing.T) {
	t.Run("Worktrees are listed oldest first with their details", func(t *testing.T) {
		_, c, repo := wtStart(t)
		a := wtCreate(t, c, repo, "a", "")
		time.Sleep(20 * time.Millisecond)
		b := wtCreate(t, c, repo, "b", "")

		listed := wtList(t, c, repo)
		require.Len(t, listed, 2)
		assert.Equal(t, []string{a.WorktreeId, b.WorktreeId}, wtListedIDs(listed))
		for i, want := range []*worktreev1.Worktree{a, b} {
			assert.Equal(t, want.WorktreeId, listed[i].WorktreeId)
			assert.Equal(t, want.OwnerName, listed[i].OwnerName)
			assert.Equal(t, want.Branch, listed[i].Branch)
			assert.Equal(t, want.BaseBranch, listed[i].BaseBranch)
			assert.Equal(t, want.CheckoutPath, listed[i].CheckoutPath)
		}
		assert.Equal(t, "a", listed[0].OwnerName)
		assert.Equal(t, "b", listed[1].OwnerName)
	})

	t.Run("A repository with no Worktrees lists nothing", func(t *testing.T) {
		_, c, repo := wtStart(t)
		assert.Empty(t, wtList(t, c, repo))
	})

	t.Run("Only the named repository's Worktrees are listed", func(t *testing.T) {
		d, c, r1 := wtStart(t)
		r2 := NewGitRepo(t)
		wtRegister(t, d, r2)
		wtCreate(t, c, r1, "a", "")
		wtCreate(t, c, r2, "b", "")

		listed := wtList(t, c, r1)
		require.Len(t, listed, 1)
		assert.Equal(t, "a", listed[0].OwnerName)
	})
}

// ---- US-04 ----

func TestWorktree_US04_Remove(t *testing.T) {
	t.Run("A clean Worktree is removed with its branch", func(t *testing.T) {
		_, c, repo := wtStart(t)
		w := wtCreate(t, c, repo, "api", "")

		require.NoError(t, wtRemove(c, w.WorktreeId, false))

		assert.False(t, wtExists(w.CheckoutPath))
		assert.False(t, wtBranchExists(t, repo, w.Branch))
		assert.Empty(t, wtList(t, c, repo))
	})

	t.Run("A changed tracked file blocks removal", func(t *testing.T) {
		_, c, repo := wtStart(t)
		wtCommitFile(t, repo, "a.txt", "one")
		w := wtCreate(t, c, repo, "api", "")
		require.NoError(t, os.WriteFile(filepath.Join(w.CheckoutPath, "a.txt"), []byte("changed"), 0o644))

		err := wtRemove(c, w.WorktreeId, false)

		wtRequireRefusal(t, err, connect.CodeFailedPrecondition, "worktree has uncommitted changes")
		assert.True(t, wtExists(w.CheckoutPath))
		assert.True(t, wtBranchExists(t, repo, w.Branch))
		assert.Equal(t, []string{w.WorktreeId}, wtListedIDs(wtList(t, c, repo)))
	})

	t.Run("A new untracked file blocks removal", func(t *testing.T) {
		_, c, repo := wtStart(t)
		w := wtCreate(t, c, repo, "api", "")
		require.NoError(t, os.WriteFile(filepath.Join(w.CheckoutPath, "new.txt"), []byte("new"), 0o644))

		err := wtRemove(c, w.WorktreeId, false)

		wtRequireRefusal(t, err, connect.CodeFailedPrecondition, "worktree has uncommitted changes")
		assert.True(t, wtExists(w.CheckoutPath))
	})

	t.Run("A forced removal discards unsaved edits", func(t *testing.T) {
		_, c, repo := wtStart(t)
		w := wtCreate(t, c, repo, "api", "")
		require.NoError(t, os.WriteFile(filepath.Join(w.CheckoutPath, "new.txt"), []byte("new"), 0o644))

		require.NoError(t, wtRemove(c, w.WorktreeId, true))

		assert.False(t, wtExists(w.CheckoutPath))
		assert.False(t, wtBranchExists(t, repo, w.Branch))
		assert.Empty(t, wtList(t, c, repo))
	})

	t.Run("A Worktree whose folder was deleted by hand is still removed", func(t *testing.T) {
		_, c, repo := wtStart(t)
		w := wtCreate(t, c, repo, "api", "")
		require.NoError(t, os.RemoveAll(w.CheckoutPath))

		require.NoError(t, wtRemove(c, w.WorktreeId, false))

		assert.False(t, wtBranchExists(t, repo, w.Branch))
		assert.Empty(t, wtList(t, c, repo))
	})

	t.Run("An unknown identifier is refused", func(t *testing.T) {
		_, c, _ := wtStart(t)
		err := wtRemove(c, "wt-unknown", false)
		wtRequireRefusal(t, err, connect.CodeNotFound, "worktree not found")
	})
}

// ---- US-05 ----

func TestWorktree_US05_BackgroundCleanUp(t *testing.T) {
	t.Run("A Worktree whose folder disappeared is forgotten", func(t *testing.T) {
		_, c, repo := wtStart(t, WithEnv("CAJEX_WORKTREE_GC_INTERVAL=200ms"))
		w := wtCreate(t, c, repo, "api", "")
		require.NoError(t, os.RemoveAll(w.CheckoutPath))

		require.Eventually(t, func() bool {
			res, err := c.ListWorktrees(context.Background(), connect.NewRequest(&worktreev1.ListWorktreesRequest{RepositoryPath: repo}))
			return err == nil && len(res.Msg.Worktrees) == 0
		}, 5*time.Second, 100*time.Millisecond)

		require.Eventually(t, func() bool {
			return !strings.Contains(wtGit(t, repo, "worktree", "list", "--porcelain"), w.CheckoutPath)
		}, 5*time.Second, 100*time.Millisecond)
	})

	t.Run("A Worktree whose folder still exists is kept", func(t *testing.T) {
		_, c, repo := wtStart(t, WithEnv("CAJEX_WORKTREE_GC_INTERVAL=200ms"))
		w := wtCreate(t, c, repo, "api", "")

		time.Sleep(time.Second)

		assert.Equal(t, []string{w.WorktreeId}, wtListedIDs(wtList(t, c, repo)))
		assert.True(t, wtExists(w.CheckoutPath))
	})

	t.Run("An interval of zero turns clean-up off", func(t *testing.T) {
		_, c, repo := wtStart(t, WithEnv("CAJEX_WORKTREE_GC_INTERVAL=0"))
		w := wtCreate(t, c, repo, "api", "")
		require.NoError(t, os.RemoveAll(w.CheckoutPath))

		time.Sleep(time.Second)

		assert.Equal(t, []string{w.WorktreeId}, wtListedIDs(wtList(t, c, repo)))
	})

	t.Run("The master switch turns all background work off", func(t *testing.T) {
		_, c, repo := wtStart(t, WithEnv("CAJEX_BACKGROUND_JOBS=off", "CAJEX_WORKTREE_GC_INTERVAL=200ms"))
		w := wtCreate(t, c, repo, "api", "")
		require.NoError(t, os.RemoveAll(w.CheckoutPath))

		time.Sleep(time.Second)

		assert.Equal(t, []string{w.WorktreeId}, wtListedIDs(wtList(t, c, repo)))
	})
}

// ---- US-06 ----

func TestWorktree_US06_Remembered(t *testing.T) {
	t.Run("Worktrees survive a restart with records on disk", func(t *testing.T) {
		home := NewTempHome(t)
		repo := NewGitRepo(t)
		first := StartDaemon(t, WithHome(home), WithFileDatabase())
		wtRegister(t, first, repo)
		w := wtCreate(t, wtClient(first), repo, "api", "")
		require.Equal(t, 0, first.Stop(t))

		second := StartDaemon(t, WithHome(home), WithFileDatabase())
		listed := wtList(t, wtClient(second), repo)
		require.Len(t, listed, 1)
		assert.Equal(t, w.WorktreeId, listed[0].WorktreeId)
		assert.Equal(t, "api", listed[0].OwnerName)
	})

	t.Run("A throwaway Daemon forgets its Worktrees on restart", func(t *testing.T) {
		home := NewTempHome(t)
		repo := NewGitRepo(t)
		first := StartDaemon(t, WithHome(home))
		wtRegister(t, first, repo)
		wtCreate(t, wtClient(first), repo, "api", "")
		require.Equal(t, 0, first.Stop(t))

		second := StartDaemon(t, WithHome(home))
		assert.Empty(t, wtList(t, wtClient(second), repo))
	})
}

// ---- US-07 ----

func TestWorktree_US07_CommandLine(t *testing.T) {
	t.Run("The create command reports the new Worktree", func(t *testing.T) {
		d, c, repo := wtStart(t)
		res := RunCLI(t, wtCLIEnv(d), "worktree", "create", repo, "api")

		require.Equal(t, 0, res.ExitCode, res.Stderr)
		listed := wtList(t, c, repo)
		require.Len(t, listed, 1)
		assert.Contains(t, res.Stdout, listed[0].WorktreeId)
		assert.Contains(t, res.Stdout, listed[0].CheckoutPath)
		assert.Contains(t, res.Stdout, "cajex/api")
		assert.True(t, wtExists(listed[0].CheckoutPath))
	})

	t.Run("The create command accepts a Base Branch", func(t *testing.T) {
		d, _, repo := wtStart(t)
		wtGit(t, repo, "branch", "develop")
		res := RunCLI(t, wtCLIEnv(d), "worktree", "create", repo, "api", "--base", "develop")

		require.Equal(t, 0, res.ExitCode, res.Stderr)
		assert.Contains(t, res.Stdout, "develop")
	})

	t.Run("The list command shows the Worktrees", func(t *testing.T) {
		d, c, repo := wtStart(t)
		w := wtCreate(t, c, repo, "api", "")
		res := RunCLI(t, wtCLIEnv(d), "worktree", "list", repo)

		require.Equal(t, 0, res.ExitCode, res.Stderr)
		found := false
		for _, line := range strings.Split(res.Stdout, "\n") {
			if strings.Contains(line, w.WorktreeId) && strings.Contains(line, "api") && strings.Contains(line, "cajex/api") {
				found = true
			}
		}
		assert.True(t, found, "no matching line in %q", res.Stdout)
	})

	t.Run("The remove command removes the Worktree", func(t *testing.T) {
		d, c, repo := wtStart(t)
		w := wtCreate(t, c, repo, "api", "")
		res := RunCLI(t, wtCLIEnv(d), "worktree", "remove", w.WorktreeId)

		require.Equal(t, 0, res.ExitCode, res.Stderr)
		assert.Contains(t, res.Stdout, "removed")
		assert.False(t, wtExists(w.CheckoutPath))
	})

	t.Run("The remove command shows a refusal", func(t *testing.T) {
		d, c, repo := wtStart(t)
		w := wtCreate(t, c, repo, "api", "")
		require.NoError(t, os.WriteFile(filepath.Join(w.CheckoutPath, "new.txt"), []byte("new"), 0o644))
		res := RunCLI(t, wtCLIEnv(d), "worktree", "remove", w.WorktreeId)

		assert.Equal(t, 1, res.ExitCode)
		assert.Contains(t, res.Stderr, "worktree has uncommitted changes")
		assert.True(t, wtExists(w.CheckoutPath))
	})

	t.Run("The remove command with force discards edits", func(t *testing.T) {
		d, c, repo := wtStart(t)
		w := wtCreate(t, c, repo, "api", "")
		require.NoError(t, os.WriteFile(filepath.Join(w.CheckoutPath, "new.txt"), []byte("new"), 0o644))
		res := RunCLI(t, wtCLIEnv(d), "worktree", "remove", w.WorktreeId, "--force")

		require.Equal(t, 0, res.ExitCode, res.Stderr)
		assert.False(t, wtExists(w.CheckoutPath))
	})

	t.Run("No running Daemon is reported", func(t *testing.T) {
		repo := NewGitRepo(t)
		res := RunCLI(t, []string{"CAJEX_HOME=" + NewTempHome(t)}, "worktree", "list", repo)

		assert.Equal(t, 1, res.ExitCode)
		assert.Contains(t, res.Stderr, "cannot reach the cajex daemon")
	})

	t.Run("A missing owner name shows the usage", func(t *testing.T) {
		repo := NewGitRepo(t)
		res := RunCLI(t, []string{"CAJEX_HOME=" + NewTempHome(t)}, "worktree", "create", repo)

		assert.Equal(t, 2, res.ExitCode)
		assert.Contains(t, res.Stderr, "usage: cajex worktree")
	})
}
