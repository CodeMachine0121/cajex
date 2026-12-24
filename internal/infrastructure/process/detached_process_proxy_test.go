package process

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/daemon"
)

// shellLaunch runs the script with /bin/sh, its output to a log in a fresh folder.
func shellLaunch(t *testing.T, script string) daemon.DetachedLaunchVo {
	t.Helper()
	directory := t.TempDir()
	return daemon.DetachedLaunchVo{
		ProgramPath: "/bin/sh", Arguments: []string{"-c", script}, Environment: []string{"KEPT=yes", "CAJEX_AGENT_TOKEN=secret"},
		LogPath: filepath.Join(directory, "daemon.log"), RotatedLogPath: filepath.Join(directory, "daemon.log.1"), RotateAtBytes: 1 << 20,
	}
}

func waitExit(t *testing.T, started daemon.IDetachedProcess) int {
	t.Helper()
	select {
	case code := <-started.Exited():
		return code
	case <-time.After(10 * time.Second):
		t.Fatal("the program did not end")
		return 0
	}
}

func TestDetachedProcessProxy_Start(t *testing.T) {
	t.Run("the program leads its own session, reads nothing, logs owner-only, and never gets the Agent Token", func(t *testing.T) {
		launch := shellLaunch(t, `echo "pgid=$(ps -o pgid= -p $$ | tr -d ' ') pid=$$"
if [ /dev/stdin -ef /dev/null ]; then echo "stdin=null"; fi
echo "kept=$KEPT token=${CAJEX_AGENT_TOKEN:-none}"
exit 3`)
		// The starter's own input is a pipe, so a program that inherited it would not read from the null device.
		pipeReader, pipeWriter, err := os.Pipe()
		require.NoError(t, err)
		ownInput := os.Stdin
		os.Stdin = pipeReader
		t.Cleanup(func() {
			os.Stdin = ownInput
			_ = pipeReader.Close()
			_ = pipeWriter.Close()
		})

		started, err := NewDetachedProcessProxy().Start(launch)

		require.NoError(t, err)
		assert.Equal(t, 3, waitExit(t, started))
		output := started.NewOutput()
		processID := strconv.Itoa(started.ProcessID())
		assert.Contains(t, output, "pgid="+processID+" pid="+processID)
		assert.Contains(t, output, "stdin=null")
		assert.Contains(t, output, "kept=yes token=none")
		info, err := os.Stat(launch.LogPath)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	})

	t.Run("an existing log is appended to, made owner-only, and its old text is not new output", func(t *testing.T) {
		launch := shellLaunch(t, "echo second")
		require.NoError(t, os.WriteFile(launch.LogPath, []byte("first\n"), 0o644)) // #nosec G306 -- the test checks the mode is narrowed

		started, err := NewDetachedProcessProxy().Start(launch)

		require.NoError(t, err)
		assert.Equal(t, 0, waitExit(t, started))
		assert.Equal(t, "second\n", started.NewOutput())
		content, err := os.ReadFile(launch.LogPath)
		require.NoError(t, err)
		assert.Equal(t, "first\nsecond\n", string(content))
		info, err := os.Stat(launch.LogPath)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	})

	t.Run("a log at the rotate size is kept aside and a new one begun", func(t *testing.T) {
		launch := shellLaunch(t, "echo new")
		launch.RotateAtBytes = 4
		require.NoError(t, os.WriteFile(launch.LogPath, []byte("old\n"), 0o600))
		require.NoError(t, os.WriteFile(launch.RotatedLogPath, []byte("older\n"), 0o600))

		started, err := NewDetachedProcessProxy().Start(launch)

		require.NoError(t, err)
		waitExit(t, started)
		rotated, err := os.ReadFile(launch.RotatedLogPath)
		require.NoError(t, err)
		assert.Equal(t, "old\n", string(rotated))
		current, err := os.ReadFile(launch.LogPath)
		require.NoError(t, err)
		assert.Equal(t, "new\n", string(current))
	})

	t.Run("refusals", func(t *testing.T) {
		tests := []struct {
			name     string
			change   func(launch *daemon.DetachedLaunchVo)
			fragment string
		}{
			{name: "a log that cannot be kept aside", change: func(launch *daemon.DetachedLaunchVo) {
				require.NoError(t, os.WriteFile(launch.LogPath, []byte("old\n"), 0o600))
				launch.RotateAtBytes = 1
				launch.RotatedLogPath = filepath.Join(launch.RotatedLogPath, "missing", "daemon.log.1")
			}, fragment: "cannot keep the log aside"},
			{name: "a log that cannot be opened", change: func(launch *daemon.DetachedLaunchVo) {
				launch.LogPath = filepath.Join(launch.LogPath, "missing", "daemon.log")
			}, fragment: "cannot open the log"},
			{name: "a program that cannot be started", change: func(launch *daemon.DetachedLaunchVo) {
				launch.ProgramPath = filepath.Join(t.TempDir(), "missing")
			}, fragment: "cannot start"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				launch := shellLaunch(t, "true")
				tt.change(&launch)

				_, err := NewDetachedProcessProxy().Start(launch)

				assert.ErrorContains(t, err, tt.fragment)
			})
		}
	})
}

func TestDetachedProcess_EndedBySignal(t *testing.T) {
	tests := []struct {
		name         string
		end          func(started daemon.IDetachedProcess)
		expectedCode int
	}{
		{name: "terminate ends it with the terminate signal", end: func(started daemon.IDetachedProcess) { started.Terminate() }, expectedCode: 128 + 15},
		{name: "kill ends it by force", end: func(started daemon.IDetachedProcess) { started.Kill() }, expectedCode: 128 + 9},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxy := NewDetachedProcessProxy()
			started, err := proxy.Start(shellLaunch(t, "exec sleep 30"))
			require.NoError(t, err)
			assert.True(t, proxy.IsAlive(started.ProcessID()))

			tt.end(started)

			assert.Equal(t, tt.expectedCode, waitExit(t, started))
			assert.Eventually(t, func() bool { return !proxy.IsAlive(started.ProcessID()) }, 5*time.Second, 10*time.Millisecond,
				"an ended program is reaped, so it is no longer alive")
		})
	}
}

func TestDetachedProcessProxy_Alive(t *testing.T) {
	proxy := NewDetachedProcessProxy()

	assert.True(t, proxy.IsAlive(os.Getpid()), "the running test")
	assert.True(t, proxy.IsAlive(1), "a process of someone else")
}

func TestDetachedProcess_NewOutputOfALogGone(t *testing.T) {
	launch := shellLaunch(t, "true")
	started, err := NewDetachedProcessProxy().Start(launch)
	require.NoError(t, err)
	waitExit(t, started)
	require.NoError(t, os.Remove(launch.LogPath))

	assert.Empty(t, strings.TrimSpace(started.NewOutput()))
}
