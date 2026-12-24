package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/daemonclient"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
)

// registerShop registers the repository as the Project "shop" with the daemon at home and returns the folder its
// worktrees are kept in.
func registerShop(t *testing.T, home, repository string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, runProject([]string{"add", repository, "--name", "shop", "--home", home}, &stdout, &stderr), stderr.String())
	resolvedHome, err := filepath.EvalSymlinks(home)
	require.NoError(t, err)
	return filepath.Join(resolvedHome, "worktrees", "shop")
}

func gitIn(t *testing.T, dir string, arguments ...string) {
	t.Helper()
	output, err := exec.Command("git", append([]string{"-C", dir}, arguments...)...).CombinedOutput()
	require.NoError(t, err, string(output))
}

func TestRunWorktree_UsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "no sub-command", args: nil},
		{name: "unknown sub-command", args: []string{"frobnicate"}},
		{name: "create without an owner name", args: []string{"create", "/repo"}},
		{name: "create with too many positionals", args: []string{"create", "/repo", "alice", "extra"}},
		{name: "list without a repository", args: []string{"list"}},
		{name: "remove without an identifier", args: []string{"remove"}},
		{name: "merge without an identifier", args: []string{"merge"}},
		{name: "diff without an identifier", args: []string{"diff"}},
		{name: "merge with too many positionals", args: []string{"merge", "wt-1", "wt-2"}},
		{name: "unknown flag", args: []string{"list", "/repo", "--nope"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := runWorktree(tt.args, &stdout, &stderr)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout.String())
			assert.True(t, strings.HasPrefix(stderr.String(), "usage: cajex worktree <create|list|remove|merge|diff>"))
		})
	}
}

func TestRunWorktree_NoDaemon(t *testing.T) {
	home := shortHome(t)
	for _, args := range [][]string{
		{"create", "/repo", "alice", "--home", home},
		{"list", "/repo", "--home", home},
		{"remove", "wt-1", "--home", home},
		{"merge", "wt-1", "--home", home},
		{"diff", "wt-1", "--home", home},
	} {
		t.Run(args[0], func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := runWorktree(args, &stdout, &stderr)

			assert.Equal(t, 1, code)
			assert.Equal(t, "cajex worktree: cannot reach the cajex daemon at "+filepath.Join(home, "cajex.sock")+"\n", stderr.String())
		})
	}
}

func TestRunWorktree_AgainstDaemon(t *testing.T) {
	home := shortHome(t)
	var daemonStderr lockedBuffer
	exit := make(chan int, 1)
	go func() {
		exit <- serveDaemon([]string{"--home", home, "--database", "file::memory:", "--background-jobs", "off"}, &daemonStderr)
	}()
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(home, "cajex.sock")); return err == nil }, 5*time.Second, 10*time.Millisecond)
	t.Cleanup(func() {
		require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))
		assert.Equal(t, 0, <-exit)
	})

	repository, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	gitIn(t, repository, "init", "-b", "main")
	gitIn(t, repository, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--allow-empty", "-m", "initial")
	kept := registerShop(t, home, repository)

	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, runWorktree([]string{"create", repository, "Alice", "--home", home}, &stdout, &stderr), stderr.String())
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	require.Len(t, lines, 4)
	identifier := strings.TrimPrefix(lines[0], "worktree ")
	aliceFolder := filepath.Join(kept, "cajex", "alice")
	assert.Equal(t, "folder "+aliceFolder, lines[1])
	assert.Equal(t, "branch cajex/alice", lines[2])
	assert.Equal(t, "base main", lines[3])

	run := func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := runWorktree(append(args, "--home", home), &out, &errOut)
		return code, out.String(), errOut.String()
	}

	t.Run("list shows the worktree as one tab-separated line", func(t *testing.T) {
		code, out, _ := run("list", repository)

		assert.Equal(t, 0, code)
		assert.Equal(t, strings.Join([]string{identifier, "Alice", "cajex/alice", "main", aliceFolder}, "\t")+"\n", out)
	})
	t.Run("create accepts the base branch before the positionals", func(t *testing.T) {
		gitIn(t, repository, "branch", "develop")

		code, out, _ := run("create", "--base", "develop", repository, "Bob")

		assert.Equal(t, 0, code)
		assert.Contains(t, out, "base develop\n")
	})
	t.Run("create takes over a branch that exists", func(t *testing.T) {
		gitIn(t, repository, "branch", "feature/login")

		code, out, errOut := run("create", repository, "Carol", "--branch", "feature/login")

		assert.Equal(t, 0, code, errOut)
		assert.Contains(t, out, "folder "+filepath.Join(kept, "feature", "login")+"\n")
		assert.Contains(t, out, "branch feature/login\n")
	})
	t.Run("create refuses a folder outside every Project", func(t *testing.T) {
		code, _, errOut := run("create", t.TempDir(), "Dave")

		assert.Equal(t, 1, code)
		assert.Equal(t, "cajex worktree: folder is not inside a Project\n", errOut)
	})
	t.Run("create shows a refusal", func(t *testing.T) {
		code, out, errOut := run("create", repository, "Alice")

		assert.Equal(t, 1, code)
		assert.Empty(t, out)
		assert.Equal(t, "cajex worktree: worktree branch already exists\n", errOut)
	})
	t.Run("remove is blocked by an unsaved file, then forced", func(t *testing.T) {
		require.NoError(t, os.WriteFile(filepath.Join(aliceFolder, "notes.txt"), []byte("x"), 0o644))

		code, _, errOut := run("remove", identifier)
		assert.Equal(t, 1, code)
		assert.Equal(t, "cajex worktree: worktree has uncommitted changes: notes.txt\n", errOut)

		code, out, _ := run("remove", identifier, "--force")
		assert.Equal(t, 0, code)
		assert.Equal(t, "removed "+identifier+"\n", out)
	})
	t.Run("remove of an unknown identifier shows the refusal", func(t *testing.T) {
		code, _, errOut := run("remove", "wt-missing")

		assert.Equal(t, 1, code)
		assert.Equal(t, "cajex worktree: worktree not found\n", errOut)
	})

	t.Run("diff of an unknown worktree shows the refusal", func(t *testing.T) {
		code, _, errOut := run("diff", "wt-missing")

		assert.Equal(t, 1, code)
		assert.Equal(t, "cajex worktree: worktree not found\n", errOut)
	})
	t.Run("merge of an unknown worktree shows the refusal", func(t *testing.T) {
		code, _, errOut := run("merge", "wt-missing")

		assert.Equal(t, 1, code)
		assert.Equal(t, "cajex worktree: worktree not found\n", errOut)
	})
}

func TestRunWorktree_ShowsNoTerminalSequences(t *testing.T) {
	home := startTestDaemon(t)
	parent, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	repository := filepath.Join(parent, "sh\x1b[2Kop")
	require.NoError(t, os.Mkdir(repository, 0o755))
	gitIn(t, repository, "init", "-b", "main")
	gitIn(t, repository, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--allow-empty", "-m", "initial")
	registerShop(t, home, repository)
	run := func(args ...string) string {
		var out, errOut bytes.Buffer
		require.Equal(t, 0, runWorktree(append(args, "--home", home), &out, &errOut), errOut.String())
		return out.String()
	}
	created := run("create", repository, "Al\x1b[31mice")
	identifier := strings.TrimPrefix(strings.Split(created, "\n")[0], "worktree ")
	listed := run("list", repository)
	client := worktreev1connect.NewWorktreeServiceClient(uds.NewHTTPClient(filepath.Join(home, "cajex.sock")), daemonclient.BaseURL)
	worktrees, err := client.ListWorktrees(context.Background(), connect.NewRequest(&worktreev1.ListWorktreesRequest{RepositoryPath: repository}))
	require.NoError(t, err)
	folder := worktrees.Msg.GetWorktrees()[0].GetCheckoutPath()
	require.NoError(t, os.WriteFile(filepath.Join(folder, "a\x1b[1A.txt"), []byte("x\t\x1b[31my\n"), 0o644))
	gitIn(t, folder, "add", "-A")
	gitIn(t, folder, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-m", "add a")

	assert.Contains(t, listed, "\tAlice\t")
	assert.Equal(t, "1\t0\ta.txt\n1 file changed, 1 insertion(+), 0 deletions(-)\n", run("diff", identifier))
	assert.Equal(t, "added\t1\t0\ta.txt\n@@ -0,0 +1,1 @@\n\t1\t+x\ty\n", run("changes", "shop", identifier, "--file", "a\x1b[1A.txt"))
	assert.Equal(t, "viewed a.txt\n", run("viewed", "shop", identifier, "a\x1b[1A.txt"))
	assert.Equal(t, "unmarked a.txt\n", run("viewed", "shop", identifier, "a\x1b[1A.txt", "--unmark"))
	assert.NotContains(t, created+listed, "\x1b")
	require.NoError(t, os.WriteFile(filepath.Join(folder, "b\x1b[1A.txt"), nil, 0o644))
	var stdout, stderr bytes.Buffer
	assert.Equal(t, 1, runWorktree([]string{"remove", identifier, "--home", home}, &stdout, &stderr))
	assert.Equal(t, "cajex worktree: worktree has uncommitted changes: b.txt\n", stderr.String())
}

func TestRunWorktree_MergeAndDiffAgainstDaemon(t *testing.T) {
	home := shortHome(t)
	var daemonStderr lockedBuffer
	exit := make(chan int, 1)
	go func() {
		exit <- serveDaemon([]string{"--home", home, "--database", "file::memory:", "--background-jobs", "off"}, &daemonStderr)
	}()
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(home, "cajex.sock")); return err == nil }, 5*time.Second, 10*time.Millisecond)
	t.Cleanup(func() {
		require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))
		assert.Equal(t, 0, <-exit)
	})

	repository, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	gitIn(t, repository, "init", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(repository, "shared.txt"), []byte("base\n"), 0o644))
	gitIn(t, repository, "add", "shared.txt")
	gitIn(t, repository, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-m", "initial")
	registerShop(t, home, repository)

	run := func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := runWorktree(append(args, "--home", home), &out, &errOut)
		return code, out.String(), errOut.String()
	}
	newWorktree := func(t *testing.T, owner string) (identifier, folder string) {
		code, out, errOut := run("create", repository, owner)
		require.Equal(t, 0, code, errOut)
		lines := strings.Split(strings.TrimSpace(out), "\n")
		return strings.TrimPrefix(lines[0], "worktree "), strings.TrimPrefix(lines[1], "folder ")
	}
	save := func(t *testing.T, folder, name, content string) {
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), []byte(content), 0o644))
		gitIn(t, folder, "add", name)
		gitIn(t, folder, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-m", "add "+name)
	}

	t.Run("diff prints a line per file and the totals", func(t *testing.T) {
		identifier, folder := newWorktree(t, "Diffy")
		save(t, folder, "a.txt", "1\n2\n3\n")

		code, out, _ := run("diff", identifier)

		assert.Equal(t, 0, code)
		assert.Equal(t, "3\t0\ta.txt\n1 file changed, 3 insertions(+), 0 deletions(-)\n", out)
	})
	t.Run("diff of a worktree without saved work prints nothing", func(t *testing.T) {
		identifier, _ := newWorktree(t, "Idle")

		code, out, _ := run("diff", identifier)

		assert.Equal(t, 0, code)
		assert.Empty(t, out)
	})
	t.Run("diff marks a binary file and uses the singular", func(t *testing.T) {
		identifier, folder := newWorktree(t, "Binary")
		save(t, folder, "blob.bin", "\x00\x01")
		save(t, folder, "one.txt", "x\n")

		_, out, _ := run("diff", identifier)

		assert.Equal(t, "-\t-\tblob.bin\n1\t0\tone.txt\n2 files changed, 1 insertion(+), 0 deletions(-)\n", out)
	})
	t.Run("merge reports the merged change and can remove the worktree", func(t *testing.T) {
		identifier, folder := newWorktree(t, "Merger")
		save(t, folder, "m.txt", "m\n")

		code, out, errOut := run("merge", identifier, "--message", "add m", "--remove")

		assert.Equal(t, 0, code, errOut)
		lines := strings.Split(strings.TrimSpace(out), "\n")
		require.Len(t, lines, 2)
		assert.Regexp(t, "^merged "+identifier+" into main as [0-9a-f]{12}$", lines[0])
		assert.Equal(t, "removed "+identifier, lines[1])
		_, statErr := os.Stat(folder)
		assert.True(t, os.IsNotExist(statErr))
	})
	t.Run("merge refuses when there is nothing new", func(t *testing.T) {
		identifier, _ := newWorktree(t, "Nothing")

		code, out, errOut := run("merge", identifier)

		assert.Equal(t, 1, code)
		assert.Empty(t, out)
		assert.Equal(t, "cajex worktree: nothing to merge\n", errOut)
	})
	conflicts := []struct {
		name         string
		owner        string
		fileName     string
		expectedLine string
	}{
		{name: "merge lists the conflicting files and exits unsuccessfully", owner: "Clash", fileName: "shared.txt", expectedLine: "shared.txt"},
		{name: "merge lists a conflicting file without the terminal sequences in its name", owner: "Escape", fileName: "x\x1b]52;c;aGk=\a.txt", expectedLine: "x.txt"},
	}
	for _, tt := range conflicts {
		t.Run(tt.name, func(t *testing.T) {
			identifier, folder := newWorktree(t, tt.owner)
			save(t, folder, tt.fileName, "theirs\n")
			save(t, repository, tt.fileName, "mine\n")

			code, out, _ := run("merge", identifier)

			assert.Equal(t, 1, code)
			assert.Equal(t, "conflict: nothing was merged\n"+tt.expectedLine+"\n", out)
		})
	}
}
