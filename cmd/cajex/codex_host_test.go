package main

import (
	"bufio"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Variables that make the test program a stand-in for Codex: the folder it writes to, and how its two halves behave.
const (
	codexStandInFolder = "CAJEX_TEST_CODEX_FOLDER"
	codexStandInServer = "CAJEX_TEST_CODEX_SERVER"
	codexStandInUI     = "CAJEX_TEST_CODEX_UI"
)

// runCodexStandIn is what the stand-in does; both halves write "<half> <process id> <arguments>" to the calls file.
// The server listens on its socket until it is told to end ("listen"), only for a moment ("listen shortly"), ends at
// once ("refuse"), or neither listens nor ends ("ignore"). The UI ends with a code ("exit 7"), waits ("wait"),
// or refuses its arguments like an older Codex ("only shared").
func runCodexStandIn(folder string, args []string) int {
	half, behaviour := "ui", os.Getenv(codexStandInUI)
	if len(args) > 0 && args[0] == "app-server" {
		half, behaviour = "server", os.Getenv(codexStandInServer)
	}
	calls, err := os.OpenFile(filepath.Join(folder, "calls"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) // #nosec G304 G703 -- the test's own folder
	if err != nil {
		return 99
	}
	if behaviour == "ignore" {
		signal.Ignore(syscall.SIGTERM)
	}
	_, _ = calls.WriteString(half + " " + strconv.Itoa(os.Getpid()) + " " + strings.Join(args, " ") + "\n")
	switch behaviour {
	case "listen", "listen shortly":
		listener, err := net.Listen("unix", strings.TrimPrefix(args[2], "unix://"))
		if err != nil {
			return 98
		}
		if behaviour == "listen shortly" {
			if _, err := listener.Accept(); err != nil {
				return 97
			}
			time.Sleep(200 * time.Millisecond)
			return 0
		}
	case "refuse", "only shared":
		return 2
	case "exit 7":
		return 7
	}
	time.Sleep(time.Minute)
	return 0
}

// codexCall is one start of the stand-in.
type codexCall struct {
	half      string
	processID int
	arguments string
}

func codexCalls(t *testing.T, folder string) []codexCall {
	t.Helper()
	file, err := os.Open(filepath.Join(folder, "calls")) // #nosec G304 -- the test's own file
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	calls := []codexCall{}
	for lines := bufio.NewScanner(file); lines.Scan(); {
		fields := strings.SplitN(lines.Text(), " ", 3)
		processID, err := strconv.Atoi(fields[1])
		require.NoError(t, err)
		calls = append(calls, codexCall{half: fields[0], processID: processID, arguments: fields[2]})
	}
	return calls
}

// requireAllEnded checks that no process of the stand-in is left.
func requireAllEnded(t *testing.T, calls []codexCall) {
	t.Helper()
	for _, call := range calls {
		assert.ErrorIs(t, syscall.Kill(call.processID, 0), syscall.ESRCH, "%s still runs", call.half)
	}
}

// standInCodex prepares the stand-in and returns its place, a folder and the socket in it.
func standInCodex(t *testing.T, server, ui string) (program, folder, socket string) {
	t.Helper()
	program, err := os.Executable()
	require.NoError(t, err)
	folder = shortHome(t)
	t.Setenv(codexStandInFolder, folder)
	t.Setenv(codexStandInServer, server)
	t.Setenv(codexStandInUI, ui)
	return program, folder, filepath.Join(folder, "codex.sock")
}

func TestRunCodexHost(t *testing.T) {
	arguments := []string{"-c", `hooks.Stop=[]`, "--dangerously-bypass-hook-trust", "-s", "read-only", "--", "--dangerously-bypass-hook-trust"}
	t.Run("the UI is connected to the agent's own server; it decides the exit code, and nothing is left", func(t *testing.T) {
		program, folder, socket := standInCodex(t, "listen", "exit 7")
		require.NoError(t, os.WriteFile(socket, []byte("left by an earlier run"), 0o600))
		var stderr lockedBuffer

		code := runCodexHost(append([]string{"--socket", socket, program}, arguments...), &stderr)

		assert.Equal(t, 7, code)
		assert.Empty(t, stderr.String())
		calls := codexCalls(t, folder)
		require.Len(t, calls, 2)
		assert.Equal(t, "app-server --listen unix://"+socket+" -c hooks.Stop=[] --dangerously-bypass-hook-trust", calls[0].arguments, "the server runs the hooks; the permissions and the task are the UI's")
		assert.Equal(t, "--remote unix://"+socket+" "+strings.Join(arguments, " "), calls[1].arguments)
		requireAllEnded(t, calls)
		log, err := os.Stat(filepath.Join(folder, "codex-server.log"))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), log.Mode().Perm())
	})
	t.Run("when the server ends, so does the UI", func(t *testing.T) {
		program, folder, socket := standInCodex(t, "listen shortly", "wait")
		var stderr lockedBuffer

		code := runCodexHost([]string{"--socket", socket, program}, &stderr)

		assert.Equal(t, 128+int(syscall.SIGTERM), code)
		requireAllEnded(t, codexCalls(t, folder))
	})
	t.Run("a request to end that reaches only the host is passed on", func(t *testing.T) {
		program, folder, socket := standInCodex(t, "listen", "wait")
		var stderr lockedBuffer
		ended := make(chan int, 1)
		go func() { ended <- runCodexHost([]string{"--socket", socket, program}, &stderr) }()
		require.Eventually(t, func() bool {
			return slices.ContainsFunc(codexCalls(t, folder), func(call codexCall) bool { return call.half == "ui" })
		}, 10*time.Second, 5*time.Millisecond)

		require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGINT), "an interrupt key is the UI's own")
		require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))

		assert.Equal(t, 128+int(syscall.SIGTERM), <-ended)
		requireAllEnded(t, codexCalls(t, folder))
	})
	t.Run("a Codex without a usable server runs all the same and says what is missing", func(t *testing.T) {
		program, folder, socket := standInCodex(t, "refuse", "exit 7")
		require.NoError(t, os.MkdirAll(filepath.Join(folder, "taken", "inside"), 0o700))
		for _, place := range []string{socket, filepath.Join(folder, "taken"), filepath.Join(folder, "missing", "codex.sock")} {
			var stderr lockedBuffer
			before := len(codexCalls(t, folder))

			code := runCodexHost([]string{"--socket", place, program, "--search"}, &stderr)

			assert.Equal(t, 7, code)
			assert.Contains(t, stderr.String(), "cajex: this agent cannot be woken: ")
			calls := codexCalls(t, folder)[before:]
			assert.Equal(t, "--no-daemon --search", calls[len(calls)-1].arguments, "never on the server all sessions share")
		}
	})
	t.Run("a resumed conversation goes on with a server and without one; why there is none stays in the log", func(t *testing.T) {
		for server, expected := range map[string]string{"listen": "resume --remote unix://%s --search s1", "refuse": "resume --no-daemon --search s1"} {
			program, folder, socket := standInCodex(t, server, "exit 7")
			var stderr lockedBuffer

			code := runCodexHost([]string{"--socket", socket, program, "resume", "--search", "s1"}, &stderr)

			assert.Equal(t, 7, code)
			assert.Equal(t, strings.ReplaceAll(expected, "%s", socket), codexCalls(t, folder)[1].arguments)
			log, err := os.ReadFile(filepath.Join(folder, "codex-server.log")) // #nosec G304 -- the test's own file
			require.NoError(t, err)
			assert.Equal(t, server == "refuse", strings.Contains(string(log), "this agent cannot be woken: the server of Codex ended at once"))
		}
	})
	t.Run("settings for the server reach it last, and the UI not at all", func(t *testing.T) {
		program, folder, socket := standInCodex(t, "listen", "exit 7")
		var stderr lockedBuffer

		code := runCodexHost([]string{"--socket", socket, "-c", `sandbox_mode="read-only"`, "-c", `approval_policy="on-request"`, program, "-c", "a=1", "-s", "read-only"}, &stderr)

		assert.Equal(t, 7, code)
		calls := codexCalls(t, folder)
		require.Len(t, calls, 2)
		assert.Equal(t, "app-server --listen unix://"+socket+` -c a=1 -c sandbox_mode="read-only" -c approval_policy="on-request"`, calls[0].arguments)
		assert.Equal(t, "--remote unix://"+socket+" -c a=1 -s read-only", calls[1].arguments)
	})
	t.Run("a Codex that cannot stay off the shared server does not run at all", func(t *testing.T) {
		program, folder, socket := standInCodex(t, "refuse", "only shared")
		var stderr lockedBuffer

		code := runCodexHost([]string{"--socket", socket, program, "--search"}, &stderr)

		assert.Equal(t, 2, code)
		calls := codexCalls(t, folder)
		require.Len(t, calls, 2, "the server and one try of the UI, no second one without the option")
		assert.Equal(t, "--no-daemon --search", calls[1].arguments)
	})
	t.Run("a program that is gone", func(t *testing.T) {
		folder := shortHome(t)
		var stderr lockedBuffer

		code := runCodexHost([]string{"--socket", filepath.Join(folder, "codex.sock"), filepath.Join(folder, "nothing")}, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), "cajex: cannot run "+filepath.Join(folder, "nothing"))
	})
	t.Run("a call without a socket and a program shows the usage", func(t *testing.T) {
		for _, args := range [][]string{nil, {"--socket", "/s"}, {"/s", "codex", "x"}} {
			var stdout, stderr lockedBuffer

			assert.Equal(t, 2, run(append([]string{"codex-host"}, args...), &stdout, &stderr))
			assert.Equal(t, codexHostUsage, stderr.String())
		}
	})
}

func TestCodexServer_Start_GivesUpOnAServerThatDoesNotListen(t *testing.T) {
	program, folder, socket := standInCodex(t, "ignore", "")

	_, err := codexServer{socket: socket, program: program, patience: time.Second}.Start(nil)

	assert.EqualError(t, err, "the server of Codex did not start in time")
	calls := codexCalls(t, folder)
	require.Len(t, calls, 1)
	requireAllEnded(t, calls)
	assert.IsType(t, &exec.Error{}, func() error {
		_, err := codexServer{socket: socket, program: "no-such-codex", patience: time.Second}.Start(nil)
		return err
	}())
}
