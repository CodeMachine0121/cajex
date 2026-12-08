package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
		{name: "unknown flag", args: []string{"list", "/repo", "--nope"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := runWorktree(tt.args, &stdout, &stderr)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout.String())
			assert.True(t, strings.HasPrefix(stderr.String(), "usage: cajex worktree <create|list|remove>"))
		})
	}
}

func TestRunWorktree_NoDaemon(t *testing.T) {
	home := shortHome(t)
	for _, args := range [][]string{
		{"create", "/repo", "alice", "--home", home},
		{"list", "/repo", "--home", home},
		{"remove", "wt-1", "--home", home},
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
		exit <- runDaemon([]string{"--home", home, "--database", "file::memory:", "--background-jobs", "off"}, &daemonStderr)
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

	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, runWorktree([]string{"create", repository, "Alice", "--home", home}, &stdout, &stderr), stderr.String())
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	require.Len(t, lines, 4)
	identifier := strings.TrimPrefix(lines[0], "worktree ")
	assert.Equal(t, "folder "+filepath.Join(repository, ".worktrees", identifier), lines[1])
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
		assert.Equal(t, strings.Join([]string{identifier, "Alice", "cajex/alice", "main", filepath.Join(repository, ".worktrees", identifier)}, "\t")+"\n", out)
	})
	t.Run("create accepts the base branch before the positionals", func(t *testing.T) {
		gitIn(t, repository, "branch", "develop")

		code, out, _ := run("create", "--base", "develop", repository, "Bob")

		assert.Equal(t, 0, code)
		assert.Contains(t, out, "base develop\n")
	})
	t.Run("create shows a refusal", func(t *testing.T) {
		code, out, errOut := run("create", repository, "Alice")

		assert.Equal(t, 1, code)
		assert.Empty(t, out)
		assert.Equal(t, "cajex worktree: worktree branch already exists\n", errOut)
	})
	t.Run("remove is blocked by an unsaved file, then forced", func(t *testing.T) {
		require.NoError(t, os.WriteFile(filepath.Join(repository, ".worktrees", identifier, "notes.txt"), []byte("x"), 0o644))

		code, _, errOut := run("remove", identifier)
		assert.Equal(t, 1, code)
		assert.Equal(t, "cajex worktree: worktree has uncommitted changes\n", errOut)

		code, out, _ := run("remove", identifier, "--force")
		assert.Equal(t, 0, code)
		assert.Equal(t, "removed "+identifier+"\n", out)
	})
	t.Run("remove of an unknown identifier shows the refusal", func(t *testing.T) {
		code, _, errOut := run("remove", "wt-missing")

		assert.Equal(t, 1, code)
		assert.Equal(t, "cajex worktree: worktree not found\n", errOut)
	})
}
