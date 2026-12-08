//go:build acceptance

package acceptance

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	healthv1 "github.com/CodeMachine0121/cajex/gen/cajex/health/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/health/v1/healthv1connect"
)

func checkHealth(d *Daemon) (*connect.Response[healthv1.CheckResponse], error) {
	client := NewClient(d, healthv1connect.NewHealthServiceClient)
	return client.Check(context.Background(), connect.NewRequest(&healthv1.CheckRequest{}))
}

func requireServing(t *testing.T, d *Daemon) {
	t.Helper()
	res, err := checkHealth(d)
	require.NoError(t, err)
	assert.Equal(t, healthv1.ServingStatus_SERVING_STATUS_SERVING, res.Msg.Status)
}

func requireSocket(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := os.Lstat(path)
	require.NoError(t, err)
	require.NotZero(t, info.Mode()&os.ModeSocket, "%s should be a socket", path)
	return info
}

func TestSkeleton_US01_Commands(t *testing.T) {
	notImplemented := []struct{ scenario, command string }{
		{"The terminal UI command is not available yet", "tui"},
		{"The attach command is not available yet", "attach"},
		{"The agent bridge command is not available yet", "mcp"},
	}
	for _, tc := range notImplemented {
		t.Run(tc.scenario, func(t *testing.T) {
			res := RunCLI(t, nil, tc.command)
			assert.Contains(t, res.Stderr, tc.command+": not implemented yet")
			assert.NotEqual(t, 0, res.ExitCode)
		})
	}

	usage := []struct {
		scenario string
		args     []string
	}{
		{"An unknown command shows the command list", []string{"frobnicate"}},
		{"No command shows the command list", nil},
	}
	for _, tc := range usage {
		t.Run(tc.scenario, func(t *testing.T) {
			res := RunCLI(t, nil, tc.args...)
			for _, name := range []string{"daemon", "tui", "attach", "mcp"} {
				assert.Contains(t, res.Stderr, name)
			}
			assert.NotEqual(t, 0, res.ExitCode)
		})
	}
}

func TestSkeleton_US02_HomeFolder(t *testing.T) {
	t.Run("The default home folder is the hidden Cajex folder in the user's home", func(t *testing.T) {
		userHome := NewTempHome(t)
		d := StartDaemon(t,
			WithHome(filepath.Join(userHome, ".cajex")),
			WithEnv("HOME="+userHome),
			WithArgs("daemon", "--database", "file::memory:"),
		)
		requireSocket(t, filepath.Join(userHome, ".cajex", "cajex.sock"))
		requireServing(t, d)
	})

	t.Run("The environment chooses the home folder", func(t *testing.T) {
		homeA := NewTempHome(t)
		d := StartDaemon(t,
			WithHome(homeA),
			WithEnv("CAJEX_HOME="+homeA),
			WithArgs("daemon", "--database", "file::memory:"),
		)
		requireSocket(t, filepath.Join(homeA, "cajex.sock"))
		requireServing(t, d)
	})

	t.Run("A start-up choice wins over the environment", func(t *testing.T) {
		homeA := filepath.Join(NewTempHome(t), "a")
		homeB := NewTempHome(t)
		d := StartDaemon(t,
			WithHome(homeB),
			WithEnv("CAJEX_HOME="+homeA),
			WithArgs("daemon", "--home", homeB, "--database", "file::memory:"),
		)
		requireSocket(t, filepath.Join(homeB, "cajex.sock"))
		requireServing(t, d)
		_, err := os.Stat(homeA)
		assert.True(t, os.IsNotExist(err), "folder A must not be created")
	})

	t.Run("A missing home folder is created for the owner only", func(t *testing.T) {
		homeA := filepath.Join(NewTempHome(t), "missing")
		StartDaemon(t, WithHome(homeA))
		info, err := os.Stat(homeA)
		require.NoError(t, err)
		assert.True(t, info.IsDir())
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	})
}

func TestSkeleton_US03_Health(t *testing.T) {
	t.Run("A running Daemon answers that it is serving", func(t *testing.T) {
		d := StartDaemon(t)
		res, err := checkHealth(d)
		require.NoError(t, err)
		assert.Equal(t, healthv1.ServingStatus_SERVING_STATUS_SERVING, res.Msg.Status)

		version := RunCLI(t, nil, "version")
		require.Equal(t, 0, version.ExitCode)
		assert.Equal(t, strings.TrimSpace(version.Stdout), "cajex "+res.Msg.Version)
	})

	t.Run("No Daemon, no answer", func(t *testing.T) {
		d := NewDaemonHandle(NewTempHome(t))
		_, err := checkHealth(d)
		require.Error(t, err)
		assert.Equal(t, connect.CodeUnavailable, connect.CodeOf(err))
	})
}

func TestSkeleton_US04_OwnerOnly(t *testing.T) {
	t.Run("The private address is owner-only", func(t *testing.T) {
		d := StartDaemon(t)
		info := requireSocket(t, d.SocketPath)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	})

	t.Run("The Daemon opens no network address", func(t *testing.T) {
		if _, err := exec.LookPath("lsof"); err != nil {
			t.Skip("lsof not installed")
		}
		d := StartDaemon(t)
		// lsof exits 1 when nothing matches; -i selects only network sockets.
		out, _ := exec.Command("lsof", "-a", "-p", strconv.Itoa(d.PID), "-i").CombinedOutput()
		assert.Empty(t, strings.TrimSpace(string(out)))
	})
}

func TestSkeleton_US05_OneDaemonPerHome(t *testing.T) {
	t.Run("A second Daemon on the same home folder is refused", func(t *testing.T) {
		homeA := NewTempHome(t)
		first := StartDaemon(t, WithHome(homeA))
		res := RunCLI(t, nil, "daemon", "--home", homeA, "--database", "file::memory:")
		assert.Contains(t, res.Stderr, "a cajex daemon is already running")
		assert.NotEqual(t, 0, res.ExitCode)
		requireServing(t, first)
	})

	t.Run("A Daemon that is still stopping keeps its home folder", func(t *testing.T) {
		homeA := NewTempHome(t)
		first := StartDaemon(t, WithHome(homeA))

		// Hold an unfinished request open: headers promise a body that never arrives.
		held, err := net.Dial("unix", first.SocketPath)
		require.NoError(t, err)
		defer held.Close()
		_, err = held.Write([]byte("POST /cajex.health.v1.HealthService/Check HTTP/1.1\r\n" +
			"Host: cajex\r\nContent-Type: application/proto\r\nContent-Length: 10\r\n\r\n"))
		require.NoError(t, err)

		// The server gives no signal when it has read the request, so give it a
		// moment to mark the connection active before asking it to stop.
		time.Sleep(300 * time.Millisecond)

		require.NoError(t, first.cmd.Process.Signal(syscall.SIGTERM))
		// Wait until the first Daemon has stopped accepting new connections,
		// which proves it is in its stopping phase while still alive.
		require.Eventually(t, func() bool {
			conn, dialErr := net.Dial("unix", first.SocketPath)
			if dialErr != nil {
				return true
			}
			_ = conn.Close()
			return false
		}, 3*time.Second, 20*time.Millisecond, "daemon should stop accepting new connections")
		select {
		case <-first.done:
			t.Fatalf("first daemon ended before the unfinished request was released; cannot exercise stopping phase")
		default:
		}

		res := RunCLI(t, nil, "daemon", "--home", homeA, "--database", "file::memory:")
		assert.Contains(t, res.Stderr, "a cajex daemon is already running")
		assert.NotEqual(t, 0, res.ExitCode)

		_ = held.Close()
		select {
		case <-first.done:
		case <-time.After(10 * time.Second):
			t.Fatalf("first daemon did not end after the unfinished request was released")
		}
		restarted := StartDaemon(t, WithHome(homeA))
		requireServing(t, restarted)
	})

	t.Run("A leftover address from a crashed Daemon does not block a start", func(t *testing.T) {
		homeA := NewTempHome(t)
		crashed := StartDaemon(t, WithHome(homeA))
		crashed.Kill(t)
		_, err := os.Lstat(crashed.SocketPath)
		require.NoError(t, err, "a killed daemon leaves its socket file behind")

		restarted := StartDaemon(t, WithHome(homeA))
		requireServing(t, restarted)
	})

	t.Run("Daemons on different home folders run side by side", func(t *testing.T) {
		first := StartDaemon(t)
		second := StartDaemon(t)
		requireServing(t, first)
		requireServing(t, second)
	})
}

func TestSkeleton_US06_Stop(t *testing.T) {
	t.Run("Asked to stop, the Daemon exits successfully and removes its address", func(t *testing.T) {
		d := StartDaemon(t)
		assert.Equal(t, 0, d.Stop(t))
		_, err := os.Lstat(d.SocketPath)
		assert.True(t, os.IsNotExist(err), "socket must be removed")
	})

	t.Run("Records survive a clean restart", func(t *testing.T) {
		homeA := NewTempHome(t)
		first := StartDaemon(t, WithHome(homeA), WithFileDatabase())
		databasePath := filepath.Join(homeA, "cajex.db")
		before, err := os.Stat(databasePath)
		require.NoError(t, err)
		require.Equal(t, 0, first.Stop(t))

		second := StartDaemon(t, WithHome(homeA), WithFileDatabase())
		requireServing(t, second)
		after, err := os.Stat(databasePath)
		require.NoError(t, err)
		assert.True(t, os.SameFile(before, after), "record store must be the same file as before")
	})
}

func TestSkeleton_US07_RecordStore(t *testing.T) {
	t.Run("A fresh home folder gets a record store", func(t *testing.T) {
		homeA := NewTempHome(t)
		StartDaemon(t, WithHome(homeA), WithFileDatabase())
		info, err := os.Stat(filepath.Join(homeA, "cajex.db"))
		require.NoError(t, err)
		assert.False(t, info.IsDir())
	})

	t.Run("A throwaway Daemon keeps records only in memory", func(t *testing.T) {
		d := StartDaemon(t)
		requireServing(t, d)
		_, err := os.Stat(filepath.Join(d.Home, "cajex.db"))
		assert.True(t, os.IsNotExist(err), "no record store file may exist in memory mode")
	})
}

func TestSkeleton_US08_TestKit(t *testing.T) {
	t.Run("Two throwaway Daemons in parallel tests reach only themselves", func(t *testing.T) {
		var mu sync.Mutex
		homes := map[string]bool{}
		t.Run("parallel", func(t *testing.T) {
			for _, name := range []string{"first", "second"} {
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					d := StartDaemon(t)
					requireServing(t, d)
					mu.Lock()
					homes[d.Home] = true
					mu.Unlock()
				})
			}
		})
		assert.Len(t, homes, 2, "each Daemon must have its own home folder")
	})

	t.Run("A throwaway repository is ready to use", func(t *testing.T) {
		repo := NewGitRepo(t)
		count, err := exec.Command("git", "-C", repo, "rev-list", "--count", "HEAD").Output()
		require.NoError(t, err)
		assert.Equal(t, "1", strings.TrimSpace(string(count)))
		branch, err := exec.Command("git", "-C", repo, "rev-parse", "--abbrev-ref", "HEAD").Output()
		require.NoError(t, err)
		assert.Equal(t, "main", strings.TrimSpace(string(branch)))
	})
}
