//go:build acceptance

package acceptance

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
)

// ---- helpers (prefixed mg to avoid clashing with other acceptance files) ----

// mgStart starts a daemon and a repository whose "main" already holds README, shared.txt, one.txt, two.txt.
func mgStart(t *testing.T) (*Daemon, worktreev1connect.WorktreeServiceClient, string) {
	t.Helper()
	d, c, repo := wtStart(t)
	for name, content := range map[string]string{
		"README":     "readme\n",
		"shared.txt": "line1\nline2\nline3\n",
		"one.txt":    "line1\nline2\nline3\n",
		"two.txt":    "line1\nline2\nline3\n",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(repo, name), []byte(content), 0o644))
	}
	wtGit(t, repo, "add", ".")
	wtGit(t, repo, "commit", "-m", "seed")
	return d, c, repo
}

func mgWrite(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
}

func mgRead(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err)
	return string(data)
}

func mgCommit(t *testing.T, dir, name, content string) {
	t.Helper()
	mgWrite(t, dir, name, content)
	wtGit(t, dir, "add", name)
	wtGit(t, dir, "commit", "-m", "change "+name)
}

func mgMerge(c worktreev1connect.WorktreeServiceClient, id, message string, remove bool) (*worktreev1.MergeWorktreeResponse, error) {
	res, err := c.MergeWorktree(context.Background(), connect.NewRequest(&worktreev1.MergeWorktreeRequest{
		WorktreeId: id, Message: message, Remove: remove,
	}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func mgMustMerge(t *testing.T, c worktreev1connect.WorktreeServiceClient, id, message string, remove bool) *worktreev1.MergeWorktreeResponse {
	t.Helper()
	res, err := mgMerge(c, id, message, remove)
	require.NoError(t, err)
	return res
}

func mgDiff(c worktreev1connect.WorktreeServiceClient, id string) ([]*worktreev1.FileChange, error) {
	res, err := c.DiffWorktree(context.Background(), connect.NewRequest(&worktreev1.DiffWorktreeRequest{WorktreeId: id}))
	if err != nil {
		return nil, err
	}
	return res.Msg.Files, nil
}

func mgTrackedFiles(t *testing.T, repo, ref string) []string {
	t.Helper()
	return strings.Fields(wtGit(t, repo, "ls-tree", "-r", "--name-only", ref))
}

func mgLeaveBase(t *testing.T, repo string) {
	t.Helper()
	wtGit(t, repo, "switch", "-c", "scratch")
}

func mgIsListed(t *testing.T, c worktreev1connect.WorktreeServiceClient, repo, id string) bool {
	t.Helper()
	for _, w := range wtList(t, c, repo) {
		if w.WorktreeId == id {
			return true
		}
	}
	return false
}

// mgConflict makes "shared.txt" conflict between main (repository folder) and the worktree.
func mgConflict(t *testing.T, repo string, w *worktreev1.Worktree) {
	t.Helper()
	mgCommit(t, repo, "shared.txt", "main version\nline2\nline3\n")
	mgCommit(t, w.CheckoutPath, "shared.txt", "worktree version\nline2\nline3\n")
}

// ---- US-01 ----

func TestMerge_US01_MergeCleanWorktree(t *testing.T) {
	t.Run("A clean Worktree is merged as one change with the given message", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "Coder 1", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")
		mgCommit(t, w.CheckoutPath, "b.txt", "b\n")
		mgLeaveBase(t, repo)
		previous := wtGit(t, repo, "rev-parse", "main")

		res := mgMustMerge(t, c, w.WorktreeId, "add a and b", false)

		assert.Equal(t, worktreev1.MergeOutcome_MERGE_OUTCOME_MERGED, res.Outcome)
		assert.NotEmpty(t, res.MergedCommit)
		assert.Equal(t, res.MergedCommit, wtGit(t, repo, "rev-parse", "main"))
		assert.Equal(t, previous, wtGit(t, repo, "log", "-1", "--format=%P", "main"))
		assert.Equal(t, "add a and b", wtGit(t, repo, "log", "-1", "--format=%s", "main"))
		files := mgTrackedFiles(t, repo, "main")
		assert.Contains(t, files, "a.txt")
		assert.Contains(t, files, "b.txt")
	})

	t.Run("Without a message the merged change names the owner", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "Coder 1", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")

		mgMustMerge(t, c, w.WorktreeId, "", false)

		assert.Equal(t, "Merge work of Coder 1 (cajex/coder-1)", wtGit(t, repo, "log", "-1", "--format=%s", "main"))
	})

	t.Run("Work added to the Base Branch meanwhile is kept", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")
		mgCommit(t, repo, "c.txt", "c\n")

		mgMustMerge(t, c, w.WorktreeId, "", false)

		files := mgTrackedFiles(t, repo, "main")
		assert.Contains(t, files, "c.txt")
		assert.Contains(t, files, "a.txt")
	})

	t.Run("A Worktree with nothing new is refused", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		before := wtGit(t, repo, "rev-parse", "main")

		_, err := mgMerge(c, w.WorktreeId, "", false)

		wtRequireRefusal(t, err, connect.CodeFailedPrecondition, "nothing to merge")
		assert.Equal(t, before, wtGit(t, repo, "rev-parse", "main"))
	})

	t.Run("A Worktree merged once has nothing new the second time", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")
		mgMustMerge(t, c, w.WorktreeId, "", false)

		_, err := mgMerge(c, w.WorktreeId, "", false)

		wtRequireRefusal(t, err, connect.CodeFailedPrecondition, "nothing to merge")
	})

	t.Run("A Worktree with unsaved edits is refused", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")
		mgWrite(t, w.CheckoutPath, "README", "edited\n")
		mainBefore := wtGit(t, repo, "rev-parse", "main")
		branchBefore := wtGit(t, w.CheckoutPath, "rev-parse", "HEAD")
		statusBefore := wtGit(t, w.CheckoutPath, "status", "--porcelain")

		_, err := mgMerge(c, w.WorktreeId, "", false)

		wtRequireRefusal(t, err, connect.CodeFailedPrecondition, "worktree has uncommitted changes")
		assert.Equal(t, mainBefore, wtGit(t, repo, "rev-parse", "main"))
		assert.Equal(t, branchBefore, wtGit(t, w.CheckoutPath, "rev-parse", "HEAD"))
		assert.Equal(t, statusBefore, wtGit(t, w.CheckoutPath, "status", "--porcelain"))
		assert.Equal(t, "edited\n", mgRead(t, w.CheckoutPath, "README"))
	})

	t.Run("A Worktree with a new untracked file is refused", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")
		mgWrite(t, w.CheckoutPath, "untracked.txt", "x\n")

		_, err := mgMerge(c, w.WorktreeId, "", false)

		wtRequireRefusal(t, err, connect.CodeFailedPrecondition, "worktree has uncommitted changes")
	})

	t.Run("A deleted Base Branch falls back to the branch it was cut from", func(t *testing.T) {
		_, c, repo := mgStart(t)
		wtGit(t, repo, "branch", "develop")
		w := wtCreate(t, c, repo, "api", "develop")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")
		wtGit(t, repo, "branch", "-D", "develop")

		merged := mgMustMerge(t, c, w.WorktreeId, "", false)

		assert.Equal(t, "main", merged.BaseBranch)
		assert.Equal(t, "a", wtGit(t, repo, "show", "main:a.txt"))
		for _, listed := range wtList(t, c, repo) {
			if listed.WorktreeId == w.WorktreeId {
				assert.Equal(t, "main", listed.BaseBranch)
			}
		}
	})

	t.Run("An unknown Worktree cannot be merged", func(t *testing.T) {
		_, c, _ := mgStart(t)

		_, err := mgMerge(c, "wt-00000000", "", false)

		wtRequireRefusal(t, err, connect.CodeNotFound, "worktree not found")
	})
}

// ---- US-02 ----

func TestMerge_US02_Conflicts(t *testing.T) {
	t.Run("A conflict changes nothing and lists the file", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgConflict(t, repo, w)
		mainBefore := wtGit(t, repo, "rev-parse", "main")
		branchBefore := wtGit(t, w.CheckoutPath, "rev-parse", "HEAD")

		res := mgMustMerge(t, c, w.WorktreeId, "", false)

		assert.Equal(t, worktreev1.MergeOutcome_MERGE_OUTCOME_CONFLICT, res.Outcome)
		assert.Equal(t, []string{"shared.txt"}, res.ConflictingPaths)
		assert.Empty(t, res.MergedCommit)
		assert.Equal(t, mainBefore, wtGit(t, repo, "rev-parse", "main"))
		assert.Equal(t, "", wtGit(t, repo, "status", "--porcelain"))
		assert.Equal(t, "main version\nline2\nline3\n", mgRead(t, repo, "shared.txt"))
		assert.Equal(t, branchBefore, wtGit(t, w.CheckoutPath, "rev-parse", "HEAD"))
		assert.Equal(t, "cajex/api", wtGit(t, w.CheckoutPath, "rev-parse", "--abbrev-ref", "HEAD"))
		assert.Equal(t, "", wtGit(t, w.CheckoutPath, "status", "--porcelain"))
		assert.Equal(t, "worktree version\nline2\nline3\n", mgRead(t, w.CheckoutPath, "shared.txt"))
	})

	t.Run("Every conflicting file is listed", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, repo, "one.txt", "main one\nline2\nline3\n")
		mgCommit(t, repo, "two.txt", "main two\nline2\nline3\n")
		mgCommit(t, w.CheckoutPath, "one.txt", "wt one\nline2\nline3\n")
		mgCommit(t, w.CheckoutPath, "two.txt", "wt two\nline2\nline3\n")

		res := mgMustMerge(t, c, w.WorktreeId, "", false)

		assert.Equal(t, worktreev1.MergeOutcome_MERGE_OUTCOME_CONFLICT, res.Outcome)
		assert.ElementsMatch(t, []string{"one.txt", "two.txt"}, res.ConflictingPaths)
	})

	t.Run("A conflict never removes the Worktree", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgConflict(t, repo, w)

		res := mgMustMerge(t, c, w.WorktreeId, "", true)

		assert.Equal(t, worktreev1.MergeOutcome_MERGE_OUTCOME_CONFLICT, res.Outcome)
		assert.False(t, res.Removed)
		assert.True(t, mgIsListed(t, c, repo, w.WorktreeId))
		assert.True(t, wtExists(w.CheckoutPath))
	})
}

// ---- US-03 ----

func TestMerge_US03_OpenFolders(t *testing.T) {
	t.Run("The repository folder shows the merge when the Base Branch is open there", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")

		mgMustMerge(t, c, w.WorktreeId, "", false)

		assert.True(t, wtExists(filepath.Join(repo, "a.txt")))
		assert.Equal(t, "", wtGit(t, repo, "status", "--porcelain"))
	})

	t.Run("Unsaved edits in an open folder block the merge", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")
		mgWrite(t, repo, "README", "edited\n")
		before := wtGit(t, repo, "rev-parse", "main")

		_, err := mgMerge(c, w.WorktreeId, "", false)

		require.Error(t, err)
		assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
		var connectErr *connect.Error
		require.ErrorAs(t, err, &connectErr)
		assert.Contains(t, connectErr.Message(), "uncommitted changes")
		assert.True(t,
			strings.Contains(connectErr.Message(), repo) || strings.Contains(connectErr.Message(), wtResolve(t, repo)),
			"message should name the repository folder: %s", connectErr.Message())
		assert.Equal(t, before, wtGit(t, repo, "rev-parse", "main"))
		assert.Equal(t, "edited\n", mgRead(t, repo, "README"))
	})

	t.Run("An untracked file in an open folder that the merge does not touch is kept", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")
		mgWrite(t, repo, "notes.txt", "notes\n")

		res := mgMustMerge(t, c, w.WorktreeId, "", false)

		assert.Equal(t, worktreev1.MergeOutcome_MERGE_OUTCOME_MERGED, res.Outcome)
		assert.True(t, wtExists(filepath.Join(repo, "a.txt")))
		assert.Equal(t, "notes\n", mgRead(t, repo, "notes.txt"))
	})

	t.Run("An untracked file the merge would overwrite blocks the merge", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "theirs")
		mgWrite(t, repo, "a.txt", "mine")
		before := wtGit(t, repo, "rev-parse", "main")

		_, err := mgMerge(c, w.WorktreeId, "", false)

		require.Error(t, err)
		assert.Equal(t, before, wtGit(t, repo, "rev-parse", "main"))
		assert.Equal(t, "mine", mgRead(t, repo, "a.txt"))
	})

	t.Run("A Base Branch open nowhere is merged without touching other folders", func(t *testing.T) {
		_, c, repo := mgStart(t)
		wtGit(t, repo, "branch", "develop")
		w := wtCreate(t, c, repo, "api", "develop")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")
		mgWrite(t, repo, "README", "edited\n")

		res := mgMustMerge(t, c, w.WorktreeId, "", false)

		assert.Equal(t, worktreev1.MergeOutcome_MERGE_OUTCOME_MERGED, res.Outcome)
		assert.Equal(t, res.MergedCommit, wtGit(t, repo, "rev-parse", "develop"))
		assert.Equal(t, "main", wtGit(t, repo, "rev-parse", "--abbrev-ref", "HEAD"))
		assert.Equal(t, "edited\n", mgRead(t, repo, "README"))
	})

	t.Run("A Base Branch open in another Worktree is kept in step there", func(t *testing.T) {
		_, c, repo := mgStart(t)
		a := wtCreate(t, c, repo, "A", "main")
		mgCommit(t, a.CheckoutPath, "a.txt", "a\n")
		wtGit(t, repo, "switch", "-c", "develop")
		b := wtCreate(t, c, repo, "B", "develop")
		wtGit(t, b.CheckoutPath, "switch", "main")

		mgMustMerge(t, c, a.WorktreeId, "", false)

		assert.True(t, wtExists(filepath.Join(b.CheckoutPath, "a.txt")))
		assert.Equal(t, "", wtGit(t, b.CheckoutPath, "status", "--porcelain"))
	})
}

// ---- US-04 ----

func TestMerge_US04_RemoveAfterMerge(t *testing.T) {
	t.Run("A merged Worktree is removed when asked", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")

		res := mgMustMerge(t, c, w.WorktreeId, "", true)

		assert.Equal(t, worktreev1.MergeOutcome_MERGE_OUTCOME_MERGED, res.Outcome)
		assert.True(t, res.Removed)
		assert.False(t, mgIsListed(t, c, repo, w.WorktreeId))
		assert.False(t, wtExists(w.CheckoutPath))
		assert.False(t, wtBranchExists(t, repo, w.Branch))
	})

	t.Run("A merged Worktree stays without removal", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")

		res := mgMustMerge(t, c, w.WorktreeId, "", false)

		assert.Equal(t, worktreev1.MergeOutcome_MERGE_OUTCOME_MERGED, res.Outcome)
		assert.False(t, res.Removed)
		assert.True(t, mgIsListed(t, c, repo, w.WorktreeId))
		assert.True(t, wtExists(w.CheckoutPath))
		assert.True(t, wtBranchExists(t, repo, w.Branch))
	})
}

// ---- US-05 ----

func TestMerge_US05_DiffSummary(t *testing.T) {
	t.Run("The summary lists each changed file with lines added and removed", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgWrite(t, w.CheckoutPath, "a.txt", "1\n2\n3\n")
		mgWrite(t, w.CheckoutPath, "README", "readme changed\n")
		wtGit(t, w.CheckoutPath, "add", ".")
		wtGit(t, w.CheckoutPath, "commit", "-m", "work")

		files, err := mgDiff(c, w.WorktreeId)

		require.NoError(t, err)
		require.Len(t, files, 2)
		byPath := map[string]*worktreev1.FileChange{}
		for _, f := range files {
			byPath[f.Path] = f
		}
		require.Contains(t, byPath, "a.txt")
		require.Contains(t, byPath, "README")
		assert.EqualValues(t, 3, byPath["a.txt"].AddedLines)
		assert.EqualValues(t, 0, byPath["a.txt"].RemovedLines)
		assert.EqualValues(t, 1, byPath["README"].AddedLines)
		assert.EqualValues(t, 1, byPath["README"].RemovedLines)
	})

	t.Run("A Worktree with no saved work has an empty summary", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")

		files, err := mgDiff(c, w.WorktreeId)

		require.NoError(t, err)
		assert.Empty(t, files)
	})

	t.Run("Work added to the Base Branch meanwhile is not in the summary", func(t *testing.T) {
		_, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")
		mgCommit(t, repo, "c.txt", "c\n")

		files, err := mgDiff(c, w.WorktreeId)

		require.NoError(t, err)
		paths := make([]string, 0, len(files))
		for _, f := range files {
			paths = append(paths, f.Path)
		}
		assert.Contains(t, paths, "a.txt")
		assert.NotContains(t, paths, "c.txt")
	})

	t.Run("An unknown Worktree has no summary", func(t *testing.T) {
		_, c, _ := mgStart(t)

		_, err := mgDiff(c, "wt-00000000")

		wtRequireRefusal(t, err, connect.CodeNotFound, "worktree not found")
	})
}

// ---- US-06 ----

func TestMerge_US06_CommandLine(t *testing.T) {
	t.Run("The merge command reports the merged change", func(t *testing.T) {
		d, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")

		res := RunCLI(t, wtCLIEnv(d), "worktree", "merge", w.WorktreeId, "--message", "add a")

		require.Equal(t, 0, res.ExitCode, res.Stderr)
		merged := wtGit(t, repo, "rev-parse", "main")
		assert.Contains(t, res.Stdout, fmt.Sprintf("merged %s into main as %s", w.WorktreeId, merged[:12]))
		assert.Equal(t, "add a", wtGit(t, repo, "log", "-1", "--format=%s", "main"))
	})

	t.Run("The merge command removes the Worktree when asked", func(t *testing.T) {
		d, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "a\n")

		res := RunCLI(t, wtCLIEnv(d), "worktree", "merge", w.WorktreeId, "--remove")

		require.Equal(t, 0, res.ExitCode, res.Stderr)
		assert.Contains(t, res.Stdout, "merged "+w.WorktreeId+" into main as ")
		assert.Contains(t, res.Stdout, "removed "+w.WorktreeId)
		assert.False(t, mgIsListed(t, c, repo, w.WorktreeId))
	})

	t.Run("The merge command lists conflicts", func(t *testing.T) {
		d, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgConflict(t, repo, w)

		res := RunCLI(t, wtCLIEnv(d), "worktree", "merge", w.WorktreeId)

		assert.NotEqual(t, 0, res.ExitCode)
		combined := res.Stdout + "\n" + res.Stderr
		assert.Contains(t, combined, "conflict: nothing was merged")
		found := false
		for _, line := range strings.Split(combined, "\n") {
			if strings.TrimSpace(line) == "shared.txt" {
				found = true
			}
		}
		assert.True(t, found, "no line shared.txt in %q", combined)
	})

	t.Run("The merge command shows a refusal", func(t *testing.T) {
		d, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")

		res := RunCLI(t, wtCLIEnv(d), "worktree", "merge", w.WorktreeId)

		assert.NotEqual(t, 0, res.ExitCode)
		assert.Contains(t, res.Stderr, "cajex worktree: nothing to merge")
	})

	t.Run("The diff command shows the summary", func(t *testing.T) {
		d, c, repo := mgStart(t)
		w := wtCreate(t, c, repo, "api", "main")
		mgCommit(t, w.CheckoutPath, "a.txt", "1\n2\n3\n")

		res := RunCLI(t, wtCLIEnv(d), "worktree", "diff", w.WorktreeId)

		require.Equal(t, 0, res.ExitCode, res.Stderr)
		lines := strings.Split(strings.TrimSpace(res.Stdout), "\n")
		found := false
		for _, line := range lines {
			if fields := strings.Fields(line); len(fields) == 3 && fields[0] == "3" && fields[1] == "0" && fields[2] == "a.txt" {
				found = true
			}
		}
		assert.True(t, found, "no file line in %q", res.Stdout)
		assert.Equal(t, "1 file changed, 3 insertions(+), 0 deletions(-)", strings.TrimSpace(lines[len(lines)-1]))
	})

	t.Run("The merge command without an identifier shows the usage", func(t *testing.T) {
		d, _, _ := mgStart(t)

		res := RunCLI(t, wtCLIEnv(d), "worktree", "merge")

		assert.Equal(t, 2, res.ExitCode)
		assert.Contains(t, res.Stderr, "usage: cajex worktree")
	})
}
