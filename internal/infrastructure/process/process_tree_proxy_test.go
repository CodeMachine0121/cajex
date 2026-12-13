package process

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

const (
	// dialEnvironment names the socket a re-run of this test binary dials when it plays a child process.
	dialEnvironment = "CAJEX_PROCESS_TEST_DIAL"
	// handOffEnvironment makes the child hand its connection to a sleeping program and end at once.
	handOffEnvironment = "CAJEX_PROCESS_TEST_HAND_OFF"
)

// TestHelperDial is not a test: run as a child process it dials the socket, then waits for its stdin to close.
func TestHelperDial(t *testing.T) {
	socketPath := os.Getenv(dialEnvironment)
	if socketPath == "" {
		t.Skip("only runs as a child process")
	}
	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		os.Exit(3)
	}
	// Every path below ends in os.Exit, which closes conn with the process; a deferred Close would never run.
	if os.Getenv(handOffEnvironment) != "" {
		file, err := conn.(*net.UnixConn).File()
		if err != nil {
			os.Exit(4)
		}
		keeper := exec.Command("/bin/sleep", "30")
		keeper.ExtraFiles = []*os.File{file}
		if err := keeper.Start(); err != nil {
			os.Exit(5)
		}
		_, _ = os.Stdout.WriteString(strconv.Itoa(keeper.Process.Pid))
		os.Exit(0)
	}
	_, _ = os.Stdin.Read(make([]byte, 1))
	os.Exit(0)
}

// socketPair listens on a fresh Unix socket and returns its path with the accepted side of each dial, one by one.
func socketPair(t *testing.T) (string, <-chan net.Conn) {
	t.Helper()
	directory, err := os.MkdirTemp("/tmp", "proc")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	socketPath := filepath.Join(directory, "s.sock")
	listener, err := net.Listen("unix", socketPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	accepted := make(chan net.Conn, 1)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { _ = conn.Close() })
			accepted <- conn
		}
	}()
	return socketPath, accepted
}

func acceptedConn(t *testing.T, accepted <-chan net.Conn) net.Conn {
	t.Helper()
	select {
	case conn := <-accepted:
		return conn
	case <-time.After(10 * time.Second):
		require.FailNow(t, "nobody dialed")
		return nil
	}
}

// mockSyscallConn is a connection whose raw descriptor cannot be reached.
type mockSyscallConn struct {
	net.Conn
	mock.Mock
}

func (m *mockSyscallConn) SyscallConn() (syscall.RawConn, error) {
	args := m.Called()
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(syscall.RawConn), args.Error(1)
}

func TestProcessTreeProxy_Lineage(t *testing.T) {
	proxy := NewProcessTreeProxy()

	t.Run("a dial from this process names this process, its group, its session and its parent", func(t *testing.T) {
		socketPath, accepted := socketPair(t)
		client, err := net.Dial("unix", socketPath)
		require.NoError(t, err)
		t.Cleanup(func() { _ = client.Close() })

		lineage := proxy.Lineage(acceptedConn(t, accepted))

		sessionID, err := unix.Getsid(0)
		require.NoError(t, err)
		assert.True(t, lineage.Known)
		assert.Equal(t, os.Getpid(), lineage.ProcessID)
		assert.Equal(t, syscall.Getpgrp(), lineage.ProcessGroupID)
		assert.Equal(t, sessionID, lineage.SessionID)
		if os.Getppid() > 1 {
			require.NotEmpty(t, lineage.AncestorIDs)
			assert.Equal(t, os.Getppid(), lineage.AncestorIDs[0])
		}
		assert.NotContains(t, lineage.AncestorIDs, 1)
	})
	t.Run("a dial from a grandchild lists its parent and this process among its ancestors", func(t *testing.T) {
		socketPath, accepted := socketPair(t)
		testBinary, err := os.Executable()
		require.NoError(t, err)
		shell := exec.Command("/bin/sh", "-c", `"$0" -test.run='^TestHelperDial$'; true`, testBinary)
		shell.Env = append(os.Environ(), dialEnvironment+"="+socketPath)
		stdin, err := shell.StdinPipe()
		require.NoError(t, err)
		require.NoError(t, shell.Start())
		t.Cleanup(func() {
			_ = stdin.Close()
			_ = shell.Wait()
		})

		lineage := proxy.Lineage(acceptedConn(t, accepted))

		assert.True(t, lineage.Known)
		assert.NotEqual(t, os.Getpid(), lineage.ProcessID)
		require.GreaterOrEqual(t, len(lineage.AncestorIDs), 2)
		assert.Equal(t, shell.Process.Pid, lineage.AncestorIDs[0])
		assert.Equal(t, os.Getpid(), lineage.AncestorIDs[1])
		require.GreaterOrEqual(t, len(lineage.Ancestors), 2)
		assert.Equal(t, shell.Process.Pid, lineage.Ancestors[0].ProcessID)
		assert.Equal(t, os.Getpid(), lineage.Ancestors[1].ProcessID)
		resolvedSelf, err := filepath.EvalSymlinks(testBinary)
		require.NoError(t, err)
		assert.Equal(t, filepath.Clean(resolvedSelf), lineage.Ancestors[1].Executable)
		assert.NotEqual(t, lineage.Ancestors[0].Executable, lineage.Ancestors[1].Executable)
	})
	t.Run("a script stand-in matches a nested copy of itself while a hook shell does not", func(t *testing.T) {
		socketPath, accepted := socketPair(t)
		testBinary, err := os.Executable()
		require.NoError(t, err)
		scriptPath := filepath.Join(t.TempDir(), "standin")
		script := "#!/bin/sh\nif [ \"$1\" = \"nested\" ]; then\n  /bin/sh -c '\"$0\" -test.run=\"^TestHelperDial$\"; true' \"" + testBinary + "\"\nelse\n  \"$0\" nested\nfi\n"
		require.NoError(t, os.WriteFile(scriptPath, []byte(script), 0o700)) // #nosec G306 -- test executable

		outer := exec.Command(scriptPath) // #nosec G204 -- test script
		outer.Env = append(os.Environ(), dialEnvironment+"="+socketPath)
		stdin, err := outer.StdinPipe()
		require.NoError(t, err)
		require.NoError(t, outer.Start())
		t.Cleanup(func() {
			_ = stdin.Close()
			_ = outer.Wait()
		})

		lineage := proxy.Lineage(acceptedConn(t, accepted))

		require.True(t, lineage.Known)
		require.GreaterOrEqual(t, len(lineage.Ancestors), 3)
		// Ancestors[0] is /bin/sh -c ..., Ancestors[1] is nested standin, Ancestors[2] is outer standin.
		assert.Equal(t, outer.Process.Pid, lineage.Ancestors[2].ProcessID)
		assert.NotEqual(t, lineage.Ancestors[0].Executable, lineage.Ancestors[2].Executable, "hook shell sh -c must not match script stand-in")
		assert.Equal(t, lineage.Ancestors[1].Executable, lineage.Ancestors[2].Executable, "nested copy of the script must match outer script")
	})
	t.Run("a peer that hung up is unknown", func(t *testing.T) {
		socketPath, accepted := socketPair(t)
		testBinary, err := os.Executable()
		require.NoError(t, err)
		child := exec.Command(testBinary, "-test.run=^TestHelperDial$")
		child.Env = append(os.Environ(), dialEnvironment+"="+socketPath)
		stdin, err := child.StdinPipe()
		require.NoError(t, err)
		require.NoError(t, child.Start())
		conn := acceptedConn(t, accepted)
		require.NoError(t, stdin.Close())
		require.NoError(t, child.Wait())

		assert.False(t, proxy.Lineage(conn).Known)
	})
	t.Run("a dialer that is gone while another program keeps its connection is unknown", func(t *testing.T) {
		socketPath, accepted := socketPair(t)
		testBinary, err := os.Executable()
		require.NoError(t, err)
		child := exec.Command(testBinary, "-test.run=^TestHelperDial$")
		child.Env = append(os.Environ(), dialEnvironment+"="+socketPath, handOffEnvironment+"=1")
		output, err := child.Output()
		require.NoError(t, err)
		keeperID, err := strconv.Atoi(string(output))
		require.NoError(t, err, "child said %q", output)
		t.Cleanup(func() { _ = syscall.Kill(keeperID, syscall.SIGKILL) })

		assert.False(t, proxy.Lineage(acceptedConn(t, accepted)).Known)
	})
	t.Run("a connection that is not a Unix socket is unknown", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		t.Cleanup(func() { _ = listener.Close() })
		client, err := net.Dial("tcp", listener.Addr().String())
		require.NoError(t, err)
		t.Cleanup(func() { _ = client.Close() })

		assert.False(t, proxy.Lineage(client).Known)
	})
	t.Run("a connection without a descriptor is unknown", func(t *testing.T) {
		left, right := net.Pipe()
		t.Cleanup(func() { _ = left.Close(); _ = right.Close() })

		assert.False(t, proxy.Lineage(left).Known)
	})
	t.Run("a connection whose descriptor cannot be reached is unknown", func(t *testing.T) {
		conn := new(mockSyscallConn)
		conn.On("SyscallConn").Return(nil, errors.New("no descriptor"))

		assert.False(t, proxy.Lineage(conn).Known)
	})
	t.Run("a closed connection is unknown", func(t *testing.T) {
		socketPath, accepted := socketPair(t)
		client, err := net.Dial("unix", socketPath)
		require.NoError(t, err)
		t.Cleanup(func() { _ = client.Close() })
		conn := acceptedConn(t, accepted)
		require.NoError(t, conn.Close())

		assert.False(t, proxy.Lineage(conn).Known)
	})
}
