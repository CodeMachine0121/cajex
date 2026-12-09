package terminal

import (
	"context"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/term"

	"github.com/CodeMachine0121/cajex/internal/attach"
)

// openTerminal returns both ends of a pseudo terminal; the proxy works on the slave end.
func openTerminal(t *testing.T) (master, slave *os.File) {
	t.Helper()
	master, slave, err := pty.Open()
	require.NoError(t, err)
	t.Cleanup(func() { _ = master.Close(); _ = slave.Close() })
	return master, slave
}

func TestTerminalProxy_IsTerminal(t *testing.T) {
	_, slave := openTerminal(t)
	file, err := os.CreateTemp(t.TempDir(), "input")
	require.NoError(t, err)
	defer func() { _ = file.Close() }()

	assert.True(t, NewTerminalProxy(slave, slave).IsTerminal())
	assert.False(t, NewTerminalProxy(file, file).IsTerminal())
}

func TestTerminalProxy_RawMode(t *testing.T) {
	_, slave := openTerminal(t)
	proxy := NewTerminalProxy(slave, slave)
	before, err := term.GetState(int(slave.Fd()))
	require.NoError(t, err)

	restore, err := proxy.MakeRaw()
	require.NoError(t, err)
	raw, err := term.GetState(int(slave.Fd()))
	require.NoError(t, err)
	assert.NotEqual(t, before, raw)

	require.NoError(t, restore())
	require.NoError(t, restore())
	after, err := term.GetState(int(slave.Fd()))
	require.NoError(t, err)
	assert.Equal(t, before, after)

	t.Run("leaving tells the terminal to return to its plain keyboard mode, once", func(t *testing.T) {
		master, slave := openTerminal(t)
		proxy := NewTerminalProxy(slave, slave)
		restore, err := proxy.MakeRaw()
		require.NoError(t, err)

		require.NoError(t, restore())
		require.NoError(t, restore())

		buffer := make([]byte, 64)
		count, err := master.Read(buffer)
		require.NoError(t, err)
		assert.Equal(t, "\x1b[<99u\x1b[>4;0m", string(buffer[:count]))
	})

	t.Run("a file that is not a terminal cannot go raw", func(t *testing.T) {
		file, err := os.CreateTemp(t.TempDir(), "input")
		require.NoError(t, err)
		defer func() { _ = file.Close() }()

		_, err = NewTerminalProxy(file, file).MakeRaw()

		assert.Error(t, err)
	})
}

func TestTerminalProxy_Size(t *testing.T) {
	master, slave := openTerminal(t)
	require.NoError(t, pty.Setsize(master, &pty.Winsize{Cols: 100, Rows: 30}))

	size, err := NewTerminalProxy(slave, slave).Size()

	require.NoError(t, err)
	assert.Equal(t, attach.TerminalSizeVo{Columns: 100, Rows: 30}, size)

	t.Run("a file that is not a terminal has no size", func(t *testing.T) {
		file, err := os.CreateTemp(t.TempDir(), "input")
		require.NoError(t, err)
		defer func() { _ = file.Close() }()

		_, err = NewTerminalProxy(file, file).Size()

		assert.Error(t, err)
	})
}

func TestTerminalProxy_Resizes(t *testing.T) {
	master, slave := openTerminal(t)
	require.NoError(t, pty.Setsize(master, &pty.Winsize{Cols: 100, Rows: 30}))
	ctx, cancel := context.WithCancel(context.Background())
	resizes := NewTerminalProxy(slave, slave).Resizes(ctx)

	require.NoError(t, pty.Setsize(master, &pty.Winsize{Cols: 120, Rows: 40}))
	require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGWINCH))

	select {
	case size := <-resizes:
		assert.Equal(t, attach.TerminalSizeVo{Columns: 120, Rows: 40}, size)
	case <-time.After(5 * time.Second):
		t.Fatal("no resize arrived")
	}
	cancel()
	select {
	case _, open := <-resizes:
		assert.False(t, open)
	case <-time.After(5 * time.Second):
		t.Fatal("the channel stayed open after the context ended")
	}
}

func TestTerminalProxy_ReadAndWrite(t *testing.T) {
	master, slave := openTerminal(t)
	proxy := NewTerminalProxy(slave, slave)
	restore, err := proxy.MakeRaw()
	require.NoError(t, err)
	defer func() { _ = restore() }()

	_, err = master.Write([]byte("typed"))
	require.NoError(t, err)
	buffer := make([]byte, 16)
	count, err := proxy.Read(buffer)
	require.NoError(t, err)
	assert.Equal(t, "typed", string(buffer[:count]))

	_, err = proxy.Write([]byte("shown"))
	require.NoError(t, err)
	count, err = master.Read(buffer)
	require.NoError(t, err)
	assert.Equal(t, "shown", string(buffer[:count]))
}
