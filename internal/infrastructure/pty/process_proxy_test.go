package pty

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

func readAll(t *testing.T, process agent.IRunningProcess) string {
	t.Helper()
	var output bytes.Buffer
	buffer := make([]byte, 4096)
	for {
		count, err := process.Read(buffer)
		output.Write(buffer[:count])
		if err != nil {
			require.ErrorIs(t, err, io.EOF)
			return output.String()
		}
	}
}

func spec(t *testing.T, command string, arguments ...string) agent.ProcessSpecDto {
	t.Helper()
	return agent.ProcessSpecDto{Command: command, Arguments: arguments, WorkingDirectory: t.TempDir(), Size: agent.DefaultTerminalSize}
}

func TestProcessProxy_Start(t *testing.T) {
	missingDirectory := spec(t, "echo")
	missingDirectory.WorkingDirectory += "/missing"
	unknownProgram := spec(t, "no-such-program-xyz")
	sized := spec(t, "stty", "size")
	sized.Size = agent.TerminalSizeVo{Columns: 120, Rows: 40}
	extras := spec(t, "sh", "-c", "echo $GREETING-$TERM")
	extras.Environment = map[string]string{"GREETING": "hi"}
	overridden := spec(t, "sh", "-c", "echo $TERM")
	overridden.Environment = map[string]string{"TERM": "dumb"}
	t.Setenv("CAJEX_INHERITED_CLEAR", "outer-value")
	cleared := spec(t, "sh", "-c", `if [ "${CAJEX_INHERITED_CLEAR+set}" = "set" ]; then echo present; else echo unset; fi`)
	cleared.Environment = map[string]string{"CAJEX_INHERITED_CLEAR": ""}

	tests := []struct {
		name           string
		spec           agent.ProcessSpecDto
		expectedOutput string
		expectedError  error
	}{
		{name: "Success: short-lived program output is kept", spec: spec(t, "echo", "hello"), expectedOutput: "hello"},
		{name: "Success: default size is 80 by 24", spec: spec(t, "stty", "size"), expectedOutput: "24 80"},
		{name: "Success: chosen size is used", spec: sized, expectedOutput: "40 120"},
		{name: "Success: extra settings and terminal type reach the program", spec: extras, expectedOutput: "hi-xterm-256color"},
		{name: "Success: extra settings win over the terminal type", spec: overridden, expectedOutput: "dumb"},
		{name: "Success: empty extra setting removes an inherited variable", spec: cleared, expectedOutput: "unset"},
		{name: "Fail: missing working directory", spec: missingDirectory, expectedError: agent.ErrWorkingDirectoryMissing},
		{name: "Fail: unknown program", spec: unknownProgram, expectedError: agent.ErrCannotStart},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			process, err := NewProcessProxy().Start(tt.spec)
			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			output := readAll(t, process)
			assert.Equal(t, 0, process.Wait())
			require.NoError(t, process.Close())
			assert.Contains(t, output, tt.expectedOutput)
		})
	}
}

func TestRunningProcess_ExitCodes(t *testing.T) {
	tests := []struct {
		name         string
		arguments    []string
		stop         agent.ProcessSignal
		expectedCode int
	}{
		{name: "Success: exit zero", arguments: []string{"-c", "exit 0"}, expectedCode: 0},
		{name: "Success: exit with a failure code", arguments: []string{"-c", "exit 3"}, expectedCode: 3},
		{name: "Success: polite stop reads as 143", arguments: []string{"-c", "sleep 30"}, stop: agent.ProcessSignalTerminate, expectedCode: 143},
		{name: "Success: forced stop reads as 137", arguments: []string{"-c", "sleep 30"}, stop: agent.ProcessSignalKill, expectedCode: 137},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			process, err := NewProcessProxy().Start(spec(t, "sh", tt.arguments...))
			require.NoError(t, err)
			if tt.stop != 0 {
				require.NoError(t, process.Signal(tt.stop))
			}
			assert.Equal(t, tt.expectedCode, process.Wait())
			assert.NoError(t, process.Signal(agent.ProcessSignalKill), "signalling a finished group is not an error")
			require.NoError(t, process.Close())
		})
	}
}

func TestRunningProcess_SignalReachesHelpers(t *testing.T) {
	process, err := NewProcessProxy().Start(spec(t, "sh", "-c", "trap \"\" HUP; sleep 300 & echo $!; wait"))
	require.NoError(t, err)
	buffer := make([]byte, 64)
	count, err := process.Read(buffer)
	require.NoError(t, err)
	var helper int
	_, err = fmt.Sscan(strings.TrimSpace(string(buffer[:count])), &helper)
	require.NoError(t, err)
	require.NoError(t, syscall.Kill(helper, 0), "helper is alive")

	require.NoError(t, process.Signal(agent.ProcessSignalTerminate))
	process.Wait()
	require.Eventually(t, func() bool { return errors.Is(syscall.Kill(helper, 0), syscall.ESRCH) }, 5*time.Second, 20*time.Millisecond)
	require.NoError(t, process.Close())
}

func TestRunningProcess_InputAndResize(t *testing.T) {
	process, err := NewProcessProxy().Start(spec(t, "sh", "-c", "read line; echo got-$line; stty size"))
	require.NoError(t, err)
	require.NoError(t, process.Resize(agent.TerminalSizeVo{Columns: 100, Rows: 30}))
	_, err = process.Write([]byte("hello\n"))
	require.NoError(t, err)
	output := readAll(t, process)
	assert.Equal(t, 0, process.Wait())
	require.NoError(t, process.Close())
	assert.Contains(t, output, "got-hello")
	assert.Contains(t, output, "30 100")
}

func TestRunningProcess_ReleasedTerminalMeansNotRunning(t *testing.T) {
	process, err := NewProcessProxy().Start(spec(t, "sh", "-c", "exit 0"))
	require.NoError(t, err)
	process.Wait()
	require.NoError(t, process.Close())

	_, writeErr := process.Write([]byte("x"))
	resizeErr := process.Resize(agent.TerminalSizeVo{Columns: 100, Rows: 30})

	assert.ErrorIs(t, writeErr, agent.ErrAgentNotRunning)
	assert.ErrorIs(t, resizeErr, agent.ErrAgentNotRunning)
}

func TestRunningProcess_PauseStopsTheProgramAndResumeLetsItRunAgain(t *testing.T) {
	counterFile := t.TempDir() + "/counter"
	process, err := NewProcessProxy().Start(spec(t, "sh", "-c", "while true; do echo x >> "+counterFile+"; sleep 0.05; done"))
	require.NoError(t, err)
	go func() { _, _ = io.Copy(io.Discard, process) }()
	size := func() int64 {
		info, statErr := os.Stat(counterFile)
		if statErr != nil {
			return 0
		}
		return info.Size()
	}
	require.Eventually(t, func() bool { return size() > 0 }, 5*time.Second, 20*time.Millisecond)

	require.NoError(t, process.Signal(agent.ProcessSignalPause))
	time.Sleep(200 * time.Millisecond) // anything already written settles
	paused := size()
	time.Sleep(500 * time.Millisecond)
	assert.Equal(t, paused, size(), "a paused program makes no progress")

	require.NoError(t, process.Signal(agent.ProcessSignalResume))
	require.Eventually(t, func() bool { return size() > paused }, 5*time.Second, 20*time.Millisecond, "a resumed program makes progress again")

	require.NoError(t, process.Signal(agent.ProcessSignalKill))
	process.Wait()
	require.NoError(t, process.Close())
}

func TestRunningProcess_HangUpReachesTheProgram(t *testing.T) {
	process, err := NewProcessProxy().Start(spec(t, "sh", "-c", "trap 'echo hung-up; exit 7' HUP; echo ready; while :; do sleep 0.05; done"))
	require.NoError(t, err)
	buffer := make([]byte, 64)
	_, err = process.Read(buffer)
	require.NoError(t, err)

	require.NoError(t, process.Signal(agent.ProcessSignalHangUp))

	output := readAll(t, process)
	assert.Equal(t, 7, process.Wait())
	require.NoError(t, process.Close())
	assert.Contains(t, output, "hung-up")
}

func TestRunningProcess_ProcessID(t *testing.T) {
	process, err := NewProcessProxy().Start(spec(t, "sh", "-c", "echo $$; read line"))
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = process.Signal(agent.ProcessSignalKill)
		process.Wait()
		_ = process.Close()
	})
	buffer := make([]byte, 64)
	count, err := process.Read(buffer)
	require.NoError(t, err)
	var announced int
	_, err = fmt.Sscan(strings.TrimSpace(string(buffer[:count])), &announced)
	require.NoError(t, err)

	processID := process.ProcessID()

	assert.Equal(t, announced, processID)
	sessionID, err := unix.Getsid(processID)
	require.NoError(t, err)
	assert.Equal(t, processID, sessionID, "the program leads its own session")
	processGroupID, err := unix.Getpgid(processID)
	require.NoError(t, err)
	assert.Equal(t, processID, processGroupID, "the program leads its own process group")
}
