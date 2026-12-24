package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runFreezeCommand(name string, args ...string) (int, string, string) {
	var stdout, stderr lockedBuffer
	run := runFreeze
	if name == "thaw" {
		run = runThaw
	}
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRunFreeze_NeedsExactlyOneTarget(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "neither a project nor all", args: nil},
		{name: "both a project and all", args: []string{"--project", "shop", "--all"}},
		{name: "a stray word", args: []string{"--all", "shop"}},
		{name: "a bad flag", args: []string{"--nope"}},
	}
	for _, command := range []string{"freeze", "thaw"} {
		for _, tt := range tests {
			t.Run(command+": "+tt.name, func(t *testing.T) {
				code, stdout, stderr := runFreezeCommand(command, tt.args...)

				assert.Equal(t, 2, code)
				assert.Empty(t, stdout)
				assert.Contains(t, stderr, "usage: cajex freeze")
			})
		}
	}
}

func TestRunFreeze_WithoutADaemon(t *testing.T) {
	home := filepath.Join(shortHome(t), "nothing")
	for _, command := range []string{"freeze", "thaw"} {
		code, stdout, stderr := runFreezeCommand(command, "--all", "--home", home)

		assert.Equal(t, 1, code)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "cajex "+command+": cannot reach the cajex daemon at "+filepath.Join(home, "cajex.sock"))
	}
}

func TestRunFreeze_AgainstADaemon(t *testing.T) {
	home := startTestDaemon(t)
	folder := t.TempDir()
	projectID := openProject(t, home, "shop")
	openProject(t, home, "blog")
	code, _, stderr := runAgentCommand("start", "--home", home, "--project", "shop", "--dir", folder, "--name", "napper", "--board", "work", "--", "claude", "sleep", "30")
	require.Equal(t, 0, code, stderr)

	t.Run("freezing a project reports how many agents were frozen and the list shows them", func(t *testing.T) {
		code, stdout, stderr := runFreezeCommand("freeze", "--project", "shop", "--home", home)

		require.Equal(t, 0, code, stderr)
		assert.Equal(t, "frozen 1 agent(s) in 1 project(s)\n", stdout)
		_, listed, _ := runAgentCommand("list", "--home", home, "--project", projectID)
		assert.Contains(t, listed, "frozen")
	})
	t.Run("a frozen project accepts no new agent", func(t *testing.T) {
		code, _, stderr := runAgentCommand("start", "--home", home, "--project", "shop", "--dir", folder, "--board", "work", "--", "claude", "sleep", "30")

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr, "project is frozen")
	})
	t.Run("thawing resumes the agent", func(t *testing.T) {
		code, stdout, stderr := runFreezeCommand("thaw", "--project", "shop", "--home", home)

		require.Equal(t, 0, code, stderr)
		assert.Equal(t, "thawed 1 agent(s) in 1 project(s)\n", stdout)
		_, listed, _ := runAgentCommand("list", "--home", home, "--project", projectID)
		assert.Contains(t, listed, "running")
	})
	t.Run("freezing all projects reaches every project with agents; thawing all undoes it", func(t *testing.T) {
		code, stdout, stderr := runFreezeCommand("freeze", "--all", "--home", home)
		require.Equal(t, 0, code, stderr)
		assert.Equal(t, "frozen 1 agent(s) in 1 project(s)\n", stdout)

		code, stdout, stderr = runFreezeCommand("thaw", "--all", "--home", home)
		require.Equal(t, 0, code, stderr)
		assert.Equal(t, "thawed 1 agent(s) in 1 project(s)\n", stdout)

		code, stdout, _ = runFreezeCommand("thaw", "--all", "--home", home)
		assert.Equal(t, 0, code)
		assert.Equal(t, "thawed 0 agent(s) in 0 project(s)\n", stdout)
	})
	t.Run("an unknown project is refused", func(t *testing.T) {
		code, stdout, stderr := runFreezeCommand("freeze", "--project", "ghost", "--home", home)

		assert.Equal(t, 1, code)
		assert.Empty(t, stdout)
		assert.Equal(t, "cajex freeze: project not found\n", stderr)
	})
}

func TestServeDaemon_Guardrails(t *testing.T) {
	start := func(t *testing.T, arguments ...string) (string, *lockedBuffer, chan int) {
		home := filepath.Join(shortHome(t), "home")
		var stderr lockedBuffer
		exit := make(chan int, 1)
		go func() {
			exit <- serveDaemon(append([]string{"--home", home, "--database", "file::memory:"}, arguments...), &stderr)
		}()
		return home, &stderr, exit
	}
	stop := func(t *testing.T, home string, exit chan int) {
		require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(home, "cajex.sock")); return err == nil }, 5*time.Second, 10*time.Millisecond)
		require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))
		assert.Equal(t, 0, <-exit)
	}

	t.Run("the defaults are logged", func(t *testing.T) {
		home, stderr, exit := start(t)
		require.Eventually(t, func() bool { return strings.Contains(stderr.String(), "guardrails") }, 5*time.Second, 10*time.Millisecond)
		stop(t, home, exit)

		assert.Contains(t, stderr.String(), "max_spawn_depth=2 project_concurrency=24 message_rate_per_minute=20")
	})
	t.Run("a start option wins over the environment and 0 removes a limit", func(t *testing.T) {
		t.Setenv("CAJEX_MAX_SPAWN_DEPTH", "1")
		t.Setenv("CAJEX_MESSAGE_RATE", "7")
		home, stderr, exit := start(t, "--max-spawn-depth", "3", "--project-concurrency", "0")
		require.Eventually(t, func() bool { return strings.Contains(stderr.String(), "guardrails") }, 5*time.Second, 10*time.Millisecond)
		stop(t, home, exit)

		assert.Contains(t, stderr.String(), "max_spawn_depth=3 project_concurrency=0 message_rate_per_minute=7")
	})
	t.Run("a setting that is not a whole number stops the daemon naming the setting", func(t *testing.T) {
		for value, setting := range map[string]string{"-1": "project concurrency", "many": "project concurrency"} {
			_, stderr, exit := start(t, "--project-concurrency", value)

			assert.Equal(t, 2, <-exit)
			assert.Contains(t, stderr.String(), "cajex daemon: invalid "+setting)
		}
	})
}
