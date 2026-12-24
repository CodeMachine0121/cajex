package main

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/gen/cajex/daemon/v1/daemonv1connect"
)

func TestDaemonService_IsForTheDeveloperOnly(t *testing.T) {
	assert.NotContains(t, agentServices, daemonv1connect.DaemonServiceName)
	assert.False(t, slices.Contains(subtreeProcedures, daemonv1connect.DaemonServiceStopDaemonProcedure))
}

// cajexCommand runs cajex with the arguments and returns the exit code and both outputs.
func cajexCommand(arguments ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(arguments, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestDaemonStartAndStop(t *testing.T) {
	t.Setenv(runCajexEnvironment, "1")
	t.Setenv("CAJEX_AGENT_TOKEN", "")
	home := filepath.Join(shortHome(t), "home")
	settings := []string{"--home", home, "--database", "file::memory:", "--background-jobs", "off"}
	t.Cleanup(func() { _, _, _ = cajexCommand("daemon", "stop", "--home", home) })

	code, stdout, stderr := cajexCommand(append([]string{"daemon", "start"}, settings...)...)
	require.Equal(t, 0, code, stderr)
	started := regexp.MustCompile(`^cajex daemon started \(pid (\d+), home (.+), log (.+)\)\n$`).FindStringSubmatch(stdout)
	require.NotNil(t, started, stdout)
	assert.Equal(t, home, started[2])
	assert.Equal(t, filepath.Join(home, "daemon.log"), started[3])
	processID, err := strconv.Atoi(started[1])
	require.NoError(t, err)

	code, stdout, _ = cajexCommand(append([]string{"daemon", "start"}, settings...)...)
	assert.Equal(t, 0, code)
	assert.Equal(t, fmt.Sprintf("cajex daemon is already running (home %s)\n", home), stdout)

	code, stdout, stderr = cajexCommand("daemon", "stop", "--home", home)
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, fmt.Sprintf("cajex daemon stopped (home %s)\n", home), stdout)
	assert.ErrorIs(t, syscall.Kill(processID, 0), syscall.ESRCH, "the Daemon has ended when the stop returns")

	code, stdout, _ = cajexCommand("daemon", "stop", "--home", home)
	assert.Equal(t, 0, code)
	assert.Equal(t, fmt.Sprintf("cajex daemon is not running (home %s)\n", home), stdout)
}

func TestDaemonStart_ADaemonThatCannotComeUp(t *testing.T) {
	t.Setenv(runCajexEnvironment, "1")
	home := shortHome(t)
	logPath := filepath.Join(home, "daemon.log")

	t.Run("cajex daemon start shows the Daemon's own error and names the log", func(t *testing.T) {
		code, stdout, stderr := cajexCommand("daemon", "start", "--home", home, "--database", filepath.Join(home, "missing", "x.db"))

		assert.Equal(t, 1, code)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "cajex daemon: the daemon did not start (exit 1); log "+logPath+"\n")
		assert.Contains(t, stderr, "record store")
	})

	t.Run("what the Daemon logged reaches the terminal without control sequences", func(t *testing.T) {
		code, _, stderr := cajexCommand("daemon", "start", "--home", home, "--database", "file::memory:", "--worktree-home", "relative\x1b[2J")

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr, "worktree home relative must be an absolute path")
		assert.NotContains(t, stderr, "\x1b")
	})

	t.Run("cajex tui does the same without opening the UI", func(t *testing.T) {
		t.Setenv("CAJEX_DATABASE", filepath.Join(home, "missing", "x.db"))

		code, _, stderr := cajexCommand("tui", "--home", home)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr, "cajex tui: the daemon did not start (exit 1); log "+logPath+"\n")
		assert.Contains(t, stderr, "record store")
	})
}

func TestDaemonStart_AHomeThatCannotBeCreated(t *testing.T) {
	blocker := filepath.Join(shortHome(t), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	for _, command := range [][]string{{"daemon", "start"}, {"tui"}} {
		code, _, stderr := cajexCommand(append(command, "--home", filepath.Join(blocker, "home"))...)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr, "cannot create home")
	}
}

func TestDaemonStartAndStop_ADaemonWhoseAnswerBreaksOff(t *testing.T) {
	for _, action := range []string{"start", "stop"} {
		t.Run(action, func(t *testing.T) {
			home := shortHome(t)
			listener, err := net.Listen("unix", filepath.Join(home, "cajex.sock"))
			require.NoError(t, err)
			t.Cleanup(func() { _ = listener.Close() })
			go func() {
				for {
					connection, err := listener.Accept()
					if err != nil {
						return
					}
					_, _ = connection.Read(make([]byte, 64<<10))
					_ = connection.Close()
				}
			}()

			code, stdout, stderr := cajexCommand("daemon", action, "--home", home)

			assert.Equal(t, 1, code)
			assert.Empty(t, stdout)
			assert.Equal(t, "cajex daemon: connection to the cajex daemon was lost; it may still be running\n", stderr)
		})
	}
}
