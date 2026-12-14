package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/attach"
)

// terminalScreen is a pseudo terminal whose master side is read in the background so tests can wait for text.
type terminalScreen struct {
	master, slave *os.File
	mutex         sync.Mutex
	shown         bytes.Buffer
}

func newTerminalScreen(t *testing.T) *terminalScreen {
	t.Helper()
	master, slave, err := pty.Open()
	require.NoError(t, err)
	require.NoError(t, pty.Setsize(master, &pty.Winsize{Cols: 80, Rows: 24}))
	screen := &terminalScreen{master: master, slave: slave}
	go func() {
		buffer := make([]byte, 4096)
		for {
			count, err := master.Read(buffer)
			screen.mutex.Lock()
			screen.shown.Write(buffer[:count])
			screen.mutex.Unlock()
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() { _ = master.Close(); _ = slave.Close() })
	return screen
}

func (s *terminalScreen) text() string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.shown.String()
}

func (s *terminalScreen) waitFor(t *testing.T, text string) {
	t.Helper()
	require.Eventually(t, func() bool { return strings.Contains(s.text(), text) }, 5*time.Second, 10*time.Millisecond, "screen: %q", s.text())
}

func (s *terminalScreen) typeKeys(t *testing.T, keys string) {
	t.Helper()
	_, err := io.WriteString(s.master, keys)
	require.NoError(t, err)
}

// startAgentIn starts an agent through the CLI and returns its identifier.
func startAgentIn(t *testing.T, home string, program ...string) string {
	t.Helper()
	project := openProject(t, home, fmt.Sprintf("p%d", time.Now().UnixNano()))
	code, stdout, stderr := runAgentCommand(append([]string{"start", "--home", home, "--project", project, "--dir", t.TempDir(), "--board", "work", "--", "claude"}, program...)...)
	require.Equal(t, 0, code, stderr)
	return strings.TrimSpace(stdout)
}

// attachInBackground attaches the screen to the agent and returns the exit code once attach ends.
func attachInBackground(screen *terminalScreen, home, agentID string, stderr io.Writer) <-chan int {
	exit := make(chan int, 1)
	go func() { exit <- runAttach([]string{agentID, "--home", home}, screen.slave, screen.slave, stderr) }()
	return exit
}

func waitForExit(t *testing.T, exit <-chan int) int {
	t.Helper()
	select {
	case code := <-exit:
		return code
	case <-time.After(10 * time.Second):
		t.Fatal("attach did not end")
		return 0
	}
}

func TestRunAttach_UsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "no agent", args: nil},
		{name: "two agents", args: []string{"a", "b"}},
		{name: "unknown flag", args: []string{"a", "--nope"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer

			code := runAttach(tt.args, os.Stdin, os.Stdout, &stderr)

			assert.Equal(t, 2, code)
			assert.Equal(t, "usage: cajex attach <agent-id> [--home <dir>]\n", stderr.String())
		})
	}
}

func TestRunAttach_Refusals(t *testing.T) {
	t.Run("without a daemon", func(t *testing.T) {
		home := filepath.Join(shortHome(t), "nothing")
		screen := newTerminalScreen(t)
		var stderr bytes.Buffer

		code := runAttach([]string{"agent-1", "--home", home}, screen.slave, screen.slave, &stderr)

		assert.Equal(t, 1, code)
		assert.Equal(t, "cajex attach: cannot reach the cajex daemon at "+filepath.Join(home, "cajex.sock")+"\n", stderr.String())
	})
	t.Run("an unknown agent", func(t *testing.T) {
		home := startTestDaemon(t)
		screen := newTerminalScreen(t)
		var stderr bytes.Buffer

		code := runAttach([]string{"000000000000", "--home", home}, screen.slave, screen.slave, &stderr)

		assert.Equal(t, 1, code)
		assert.Equal(t, "cajex attach: agent not found\n", stderr.String())
	})
	t.Run("input that is not a terminal", func(t *testing.T) {
		home := startTestDaemon(t)
		agentID := startAgentIn(t, home, "cat")
		input, err := os.CreateTemp(t.TempDir(), "input")
		require.NoError(t, err)
		defer func() { _ = input.Close() }()
		var stderr bytes.Buffer

		code := runAttach([]string{agentID, "--home", home}, input, input, &stderr)

		assert.Equal(t, 1, code)
		assert.Equal(t, "cajex attach: standard input is not a terminal\n", stderr.String())
	})
}

func TestRunAttach_Session(t *testing.T) {
	home := startTestDaemon(t)

	t.Run("the agent's output is shown, keys reach it, and ctrl+] detaches", func(t *testing.T) {
		agentID := startAgentIn(t, home, "cat")
		screen := newTerminalScreen(t)
		var stderr lockedBuffer
		exit := attachInBackground(screen, home, agentID, &stderr)

		screen.typeKeys(t, "hello\r")
		screen.waitFor(t, "hello")
		screen.typeKeys(t, "\x1d")

		assert.Equal(t, 0, waitForExit(t, exit))
		assert.Equal(t, "\r\ndetached from agent "+agentID+"; it keeps running\n", stderr.String())
		code, stdout, _ := runAgentCommand("list", "--home", home)
		assert.Equal(t, 0, code)
		assert.Regexp(t, agentID+`\s+\S+\s+claude\s+running`, stdout)
	})
	t.Run("the agent takes the size of the window, and again when it changes", func(t *testing.T) {
		agentID := startAgentIn(t, home, "sh", writeTestScript(t, "while read l; do stty size; done"))
		screen := newTerminalScreen(t)
		require.NoError(t, pty.Setsize(screen.master, &pty.Winsize{Cols: 100, Rows: 30}))
		var stderr lockedBuffer
		exit := attachInBackground(screen, home, agentID, &stderr)

		require.Eventually(t, func() bool {
			screen.typeKeys(t, "\r")
			return strings.Contains(screen.text(), "30 100")
		}, 5*time.Second, 50*time.Millisecond, "screen: %q", screen.text())
		screen.typeKeys(t, "\x1d")

		assert.Equal(t, 0, waitForExit(t, exit))
	})
	t.Run("an agent that exits ends attach with its exit code", func(t *testing.T) {
		agentID := startAgentIn(t, home, "sh", writeTestScript(t, "read l; exit 3"))
		screen := newTerminalScreen(t)
		var stderr lockedBuffer
		exit := attachInBackground(screen, home, agentID, &stderr)

		screen.typeKeys(t, "go\r")

		assert.Equal(t, 0, waitForExit(t, exit))
		assert.Equal(t, "\r\nagent "+agentID+" exited with code 3\n", stderr.String())
	})
	t.Run("an agent that exited earlier still shows its output", func(t *testing.T) {
		agentID := startAgentIn(t, home, "sh", writeTestScript(t, "echo bye"))
		require.Eventually(t, func() bool {
			_, stdout, _ := runAgentCommand("list", "--home", home)
			return strings.Contains(stdout, agentID) && strings.Contains(stdout, "exited")
		}, 5*time.Second, 20*time.Millisecond)
		screen := newTerminalScreen(t)
		var stderr lockedBuffer

		code := <-attachInBackground(screen, home, agentID, &stderr)

		assert.Equal(t, 0, code)
		screen.waitFor(t, "bye")
		assert.Equal(t, "\r\nagent "+agentID+" exited with code 0\n", stderr.String())
	})
}

func TestReportEnding(t *testing.T) {
	tests := []struct {
		name         string
		result       attach.AttachResultDto
		expectedCode int
		expectedNote string
	}{
		{name: "detached", result: attach.AttachResultDto{Ending: attach.AttachEndingDetached}, expectedNote: "\r\ndetached from agent agent-1; it keeps running\n"},
		{name: "agent exited with a code", result: attach.AttachResultDto{Ending: attach.AttachEndingAgentExited, ExitCode: new(0)}, expectedNote: "\r\nagent agent-1 exited with code 0\n"},
		{name: "agent exited without a known code", result: attach.AttachResultDto{Ending: attach.AttachEndingAgentExited}, expectedNote: "\r\nagent agent-1 exited\n"},
		{name: "told to quit", result: attach.AttachResultDto{Ending: attach.AttachEndingInterrupted}, expectedCode: 1, expectedNote: "\r\ncajex attach: interrupted; agent agent-1 keeps running\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer

			code := reportEnding(&stderr, "agent-1", tt.result)

			assert.Equal(t, tt.expectedCode, code)
			assert.Equal(t, tt.expectedNote, stderr.String())
		})
	}
}
