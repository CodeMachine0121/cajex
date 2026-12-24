package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	healthv1 "github.com/CodeMachine0121/cajex/gen/cajex/health/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/health/v1/healthv1connect"
	"github.com/CodeMachine0121/cajex/internal/daemon"
)

type lockedBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.buffer.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.buffer.String()
}

func shortHome(t *testing.T) string {
	t.Helper()
	directory, err := os.MkdirTemp("", "cajex-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	return directory
}

func TestServeDaemon_ServesThenStopsCleanly(t *testing.T) {
	home := filepath.Join(shortHome(t), "home")
	var stderr lockedBuffer
	exit := make(chan int, 1)
	go func() { exit <- serveDaemon([]string{"--home", home, "--database", "file::memory:"}, &stderr) }()

	socketPath := filepath.Join(home, "cajex.sock")
	require.Eventually(t, func() bool { _, err := os.Stat(socketPath); return err == nil }, 5*time.Second, 10*time.Millisecond)
	info, err := os.Stat(home)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())

	client := healthv1connect.NewHealthServiceClient(&http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
		},
	}}, "http://cajex")
	response, err := client.Check(context.Background(), connect.NewRequest(&healthv1.CheckRequest{}))
	require.NoError(t, err)
	assert.Equal(t, healthv1.ServingStatus_SERVING_STATUS_SERVING, response.Msg.GetStatus())
	assert.Equal(t, version, response.Msg.GetVersion())
	assert.Contains(t, stderr.String(), "cajex daemon listening on "+socketPath)

	require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))
	select {
	case code := <-exit:
		assert.Equal(t, 0, code)
	case <-time.After(10 * time.Second):
		t.Fatal("daemon did not stop")
	}
	_, err = os.Stat(socketPath)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestServeDaemon_Refusals(t *testing.T) {
	t.Run("home that cannot be created", func(t *testing.T) {
		blocker := filepath.Join(shortHome(t), "file")
		require.NoError(t, os.WriteFile(blocker, nil, 0o600))
		var stderr bytes.Buffer

		code := serveDaemon([]string{"--home", filepath.Join(blocker, "home")}, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), "cannot create home")
	})

	t.Run("snapshots left by a crashed daemon that cannot be cleared", func(t *testing.T) {
		home := shortHome(t)
		stuck := filepath.Join(home, "snapshots", "snapshot-old")
		require.NoError(t, os.MkdirAll(stuck, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(stuck, "index"), nil, 0o600))
		require.NoError(t, os.Chmod(stuck, 0o500))
		t.Cleanup(func() { _ = os.Chmod(stuck, 0o700) })
		if os.Remove(filepath.Join(stuck, "index")) == nil {
			t.Skip("running with rights that ignore folder modes")
		}
		var stderr bytes.Buffer

		code := serveDaemon([]string{"--home", home, "--database", "file::memory:"}, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), "cannot clear "+filepath.Join(home, "snapshots"))
	})

	t.Run("record store that cannot be opened leaves no address behind", func(t *testing.T) {
		home := shortHome(t)
		var stderr bytes.Buffer

		code := serveDaemon([]string{"--home", home, "--database", filepath.Join(home, "missing", "x.db")}, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), "record store")
		_, err := os.Stat(filepath.Join(home, "cajex.sock"))
		assert.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("an unusable start-up setting is a usage error", func(t *testing.T) {
		tests := []struct {
			name     string
			args     []string
			fragment string
		}{
			{name: "switch", args: []string{"--background-jobs", "maybe"}, fragment: "invalid background jobs switch"},
			{name: "interval", args: []string{"--worktree-cleanup-interval", "soon"}, fragment: "invalid worktree clean-up interval"},
			{name: "allowed model", args: []string{"--program-models", "codex=o4,--dangerous"}, fragment: `allowed model "--dangerous" of codex is not a model name`},
			{name: "per-program setting without a program", args: []string{"--program-path", "/opt/codex"}, fragment: `--program-path "/opt/codex" must be <program>=<value>`},
			{name: "highest permission level", args: []string{"--highest-permission-level", "root"}, fragment: `highest permission level "root"`},
			{name: "default program", args: []string{"--default-program", "aider"}, fragment: `default agent program "aider"`},
			{name: "quiet time", args: []string{"--quiet-time", "-1m"}, fragment: `invalid quiet time "-1m"`},
			{name: "agent wake switch", args: []string{"--agent-wake", "maybe"}, fragment: `invalid agent wake "maybe" (use on or off)`},
			{name: "wake wait", args: []string{"--wake-wait", "0"}, fragment: `invalid wake wait "0" (use a duration such as 30s)`},
			{name: "folder trust switch", args: []string{"--folder-trust", "maybe"}, fragment: "invalid folder trust switch"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var stderr bytes.Buffer

				code := serveDaemon(append([]string{"--home", shortHome(t)}, tt.args...), &stderr)

				assert.Equal(t, 2, code)
				assert.Contains(t, stderr.String(), "cajex daemon: "+tt.fragment)
			})
		}
	})

	t.Run("socket path too long", func(t *testing.T) {
		long := filepath.Join(shortHome(t), "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
		var stderr bytes.Buffer

		code := serveDaemon([]string{"--home", long}, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), "too long")
	})

	t.Run("the environment chooses the home and the default database", func(t *testing.T) {
		home := shortHome(t)
		t.Setenv("CAJEX_HOME", home)
		t.Setenv("CAJEX_DATABASE", "file::memory:")
		exit := make(chan int, 1)
		var stderr lockedBuffer
		go func() { exit <- serveDaemon(nil, &stderr) }()
		require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(home, "cajex.sock")); return err == nil }, 5*time.Second, 10*time.Millisecond)
		_, err := os.Stat(filepath.Join(home, "cajex.db"))
		assert.ErrorIs(t, err, os.ErrNotExist)

		require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))
		assert.Equal(t, 0, <-exit)
	})
}

func TestStopStages_EveryHookHasItsOwnBudget(t *testing.T) {
	var order []string
	var orderMutex sync.Mutex
	record := func(event string) {
		orderMutex.Lock()
		defer orderMutex.Unlock()
		order = append(order, event)
	}
	// slow uses up its whole budget, as agents that ignore the polite request do.
	slow := stopHook{budget: 100 * time.Millisecond, stop: func(ctx context.Context) {
		<-ctx.Done()
		record("agents stopped")
	}}
	var terminalsLeft time.Duration
	terminals := stopHook{budget: time.Second, stop: func(ctx context.Context) {
		deadline, _ := ctx.Deadline()
		terminalsLeft = time.Until(deadline)
		record("terminals stopped")
	}}
	snapshots := stopHook{budget: time.Second, stop: func(ctx context.Context) {
		assert.NoError(t, ctx.Err())
		record("snapshots removed")
	}}

	stopStages{{slow, terminals}, {snapshots}}.run()

	assert.Greater(t, terminalsLeft, 500*time.Millisecond, "the terminals' budget is not shared with the agents'")
	assert.Equal(t, []string{"terminals stopped", "agents stopped", "snapshots removed"}, order,
		"a stage's hooks run side by side and the next stage waits for all of them")
}

func TestPrivateFolder_MakeResolved_WorktreeHome(t *testing.T) {
	makeWorktreeHome := func(folder string, isDefault bool) (string, error) {
		return privateFolder{label: "worktree home", path: folder, ownerOnly: isDefault}.MakeResolved()
	}
	t.Run("the default Worktree Home is made owner-only inside the Cajex Home", func(t *testing.T) {
		home := shortHome(t)

		folder, err := makeWorktreeHome(daemon.NewHomeDomain(home, "", "").WorktreeHome("", ""))

		require.NoError(t, err)
		resolved, err := filepath.EvalSymlinks(filepath.Join(home, "worktrees"))
		require.NoError(t, err)
		assert.Equal(t, resolved, folder)
		info, err := os.Stat(folder)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	})
	t.Run("a chosen Worktree Home is created and wins over the environment", func(t *testing.T) {
		chosen := filepath.Join(shortHome(t), "trees")

		folder, err := makeWorktreeHome(daemon.NewHomeDomain(shortHome(t), "", "").WorktreeHome(chosen, "/elsewhere/trees"))

		require.NoError(t, err)
		assert.DirExists(t, folder)
		assert.Equal(t, "trees", filepath.Base(folder))
	})
	t.Run("a default Worktree Home that cannot be made owner-only is refused", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("the owner of every folder can change it")
		}
		home := shortHome(t)
		require.NoError(t, os.Symlink("/", filepath.Join(home, "worktrees")))

		_, err := makeWorktreeHome(daemon.NewHomeDomain(home, "", "").WorktreeHome("", ""))

		assert.ErrorContains(t, err, "cannot restrict worktree home")
	})
	t.Run("a relative Worktree Home is refused", func(t *testing.T) {
		_, err := makeWorktreeHome(daemon.NewHomeDomain(shortHome(t), "", "").WorktreeHome("trees", ""))

		assert.ErrorContains(t, err, "must be an absolute path")
	})
	t.Run("a Worktree Home that cannot be made is refused", func(t *testing.T) {
		file := filepath.Join(shortHome(t), "file")
		require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))

		_, err := makeWorktreeHome(daemon.NewHomeDomain(shortHome(t), "", "").WorktreeHome(filepath.Join(file, "trees"), ""))

		assert.ErrorContains(t, err, "cannot create worktree home")
	})
}

func TestServeDaemon_RefusesARelativeWorktreeHome(t *testing.T) {
	var stderr lockedBuffer

	code := serveDaemon([]string{"--home", filepath.Join(shortHome(t), "home"), "--database", "file::memory:", "--worktree-home", "relative"}, &stderr)

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr.String(), "worktree home relative must be an absolute path")
}
