package uds

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func shortDirectory(t *testing.T) string {
	t.Helper()
	directory, err := os.MkdirTemp("", "cajex-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	return directory
}

func TestListen(t *testing.T) {
	t.Run("creates an owner-only socket", func(t *testing.T) {
		directory := shortDirectory(t)

		listener, err := Listen(filepath.Join(directory, "s.sock"), filepath.Join(directory, "s.lock"))
		require.NoError(t, err)
		t.Cleanup(func() { _ = listener.Close() })

		info, err := os.Stat(filepath.Join(directory, "s.sock"))
		require.NoError(t, err)
		assert.Equal(t, os.ModeSocket, info.Mode()&os.ModeType)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	})

	t.Run("a second listener on the same lock is refused", func(t *testing.T) {
		directory := shortDirectory(t)
		first, err := Listen(filepath.Join(directory, "s.sock"), filepath.Join(directory, "s.lock"))
		require.NoError(t, err)
		t.Cleanup(func() { _ = first.Close() })

		_, err = Listen(filepath.Join(directory, "s.sock"), filepath.Join(directory, "s.lock"))

		assert.ErrorIs(t, err, ErrAlreadyRunning)
		_, statErr := os.Stat(filepath.Join(directory, "s.sock"))
		assert.NoError(t, statErr, "the running daemon's socket must stay")
	})

	t.Run("a stale socket file from a crash is reclaimed", func(t *testing.T) {
		directory := shortDirectory(t)
		require.NoError(t, os.WriteFile(filepath.Join(directory, "s.sock"), nil, 0o600))

		listener, err := Listen(filepath.Join(directory, "s.sock"), filepath.Join(directory, "s.lock"))

		require.NoError(t, err)
		t.Cleanup(func() { _ = listener.Close() })
	})

	t.Run("close removes the socket and releases the lock but keeps the lock file", func(t *testing.T) {
		directory := shortDirectory(t)
		listener, err := Listen(filepath.Join(directory, "s.sock"), filepath.Join(directory, "s.lock"))
		require.NoError(t, err)

		require.NoError(t, listener.Close())

		_, statErr := os.Stat(filepath.Join(directory, "s.sock"))
		assert.ErrorIs(t, statErr, os.ErrNotExist)
		_, lockErr := os.Stat(filepath.Join(directory, "s.lock"))
		assert.NoError(t, lockErr)
		again, err := Listen(filepath.Join(directory, "s.sock"), filepath.Join(directory, "s.lock"))
		require.NoError(t, err)
		require.NoError(t, again.Close())
	})

	t.Run("close after the server already closed the listener is clean", func(t *testing.T) {
		directory := shortDirectory(t)
		listener, err := Listen(filepath.Join(directory, "s.sock"), filepath.Join(directory, "s.lock"))
		require.NoError(t, err)
		require.NoError(t, listener.NetListener().Close())

		assert.NoError(t, listener.Close())
	})

	t.Run("close does not delete a socket created by someone else", func(t *testing.T) {
		directory := shortDirectory(t)
		socketPath := filepath.Join(directory, "s.sock")
		listener, err := Listen(socketPath, filepath.Join(directory, "s.lock"))
		require.NoError(t, err)
		require.NoError(t, os.Remove(socketPath))
		require.NoError(t, os.WriteFile(socketPath, []byte("not ours"), 0o600))

		require.NoError(t, listener.Close())

		content, readErr := os.ReadFile(socketPath)
		require.NoError(t, readErr)
		assert.Equal(t, "not ours", string(content))
	})

	t.Run("a too-long socket path is rejected", func(t *testing.T) {
		directory := shortDirectory(t)
		long := filepath.Join(directory, strings.Repeat("a", 120)+".sock")

		_, err := Listen(long, filepath.Join(directory, "s.lock"))

		assert.ErrorContains(t, err, "too long")
	})

	t.Run("an unwritable lock location is an error", func(t *testing.T) {
		directory := shortDirectory(t)

		_, err := Listen(filepath.Join(directory, "s.sock"), filepath.Join(directory, "missing", "s.lock"))

		assert.ErrorContains(t, err, "lock file")
	})

	t.Run("an unusable socket location is an error", func(t *testing.T) {
		directory := shortDirectory(t)

		_, err := Listen(filepath.Join(directory, "missing", "s.sock"), filepath.Join(directory, "s.lock"))

		assert.ErrorContains(t, err, "listen on")
	})

	t.Run("a socket path that is a non-empty directory cannot be reclaimed", func(t *testing.T) {
		directory := shortDirectory(t)
		socketPath := filepath.Join(directory, "s.sock")
		require.NoError(t, os.MkdirAll(filepath.Join(socketPath, "child"), 0o700))

		_, err := Listen(socketPath, filepath.Join(directory, "s.lock"))

		assert.ErrorContains(t, err, "remove stale socket")
	})
}

func TestServe(t *testing.T) {
	t.Run("serves HTTP/1 and cleartext HTTP/2 then shuts down on cancel", func(t *testing.T) {
		directory := shortDirectory(t)
		listener, err := Listen(filepath.Join(directory, "s.sock"), filepath.Join(directory, "s.lock"))
		require.NoError(t, err)
		t.Cleanup(func() { _ = listener.Close() })
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(r.Proto)) })
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- Serve(ctx, listener.NetListener(), handler, nil) }()

		for _, expected := range []string{"HTTP/1.1", "HTTP/2.0"} {
			protocols := new(http.Protocols)
			protocols.SetHTTP1(expected == "HTTP/1.1")
			protocols.SetUnencryptedHTTP2(expected == "HTTP/2.0")
			client := &http.Client{Transport: &http.Transport{
				Protocols: protocols,
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					return (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(directory, "s.sock"))
				},
			}}
			response, err := client.Get("http://cajex/")
			require.NoError(t, err)
			assert.Equal(t, expected, response.Proto)
			_ = response.Body.Close()
		}

		cancel()
		select {
		case err := <-done:
			assert.NoError(t, err)
		case <-time.After(10 * time.Second):
			t.Fatal("serve did not stop")
		}
	})

	t.Run("each connection's context comes from connContext", func(t *testing.T) {
		directory := shortDirectory(t)
		listener, err := Listen(filepath.Join(directory, "s.sock"), filepath.Join(directory, "s.lock"))
		require.NoError(t, err)
		t.Cleanup(func() { _ = listener.Close() })
		type connectionMark struct{}
		connContext := func(ctx context.Context, conn net.Conn) context.Context {
			return context.WithValue(ctx, connectionMark{}, conn.LocalAddr().Network())
		}
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mark, _ := r.Context().Value(connectionMark{}).(string)
			_, _ = w.Write([]byte(mark))
		})
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- Serve(ctx, listener.NetListener(), handler, connContext) }()
		t.Cleanup(func() {
			cancel()
			assert.NoError(t, <-done)
		})
		client := &http.Client{Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(directory, "s.sock"))
			},
		}}

		response, err := client.Get("http://cajex/")

		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		body, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		assert.Equal(t, "unix", string(body))
	})

	t.Run("a broken listener surfaces its error", func(t *testing.T) {
		directory := shortDirectory(t)
		listener, err := Listen(filepath.Join(directory, "s.sock"), filepath.Join(directory, "s.lock"))
		require.NoError(t, err)
		require.NoError(t, listener.NetListener().Close())

		err = Serve(context.Background(), listener.NetListener(), http.NotFoundHandler(), nil)

		assert.Error(t, err)
	})

	t.Run("a connection still busy after the grace period is cut off and the stop is clean", func(t *testing.T) {
		previous := shutdownTimeout
		shutdownTimeout = 100 * time.Millisecond
		t.Cleanup(func() { shutdownTimeout = previous })
		directory := shortDirectory(t)
		listener, err := Listen(filepath.Join(directory, "s.sock"), filepath.Join(directory, "s.lock"))
		require.NoError(t, err)
		t.Cleanup(func() { _ = listener.Close() })
		started := make(chan struct{})
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-r.Context().Done()
		})
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- Serve(ctx, listener.NetListener(), handler, nil) }()
		client := &http.Client{Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(directory, "s.sock"))
			},
		}}
		requestFailed := make(chan error, 1)
		go func() {
			response, err := client.Get("http://cajex/")
			if err == nil {
				_ = response.Body.Close()
			}
			requestFailed <- err
		}()
		<-started

		cancel()

		select {
		case err := <-done:
			assert.NoError(t, err)
		case <-time.After(10 * time.Second):
			t.Fatal("serve did not stop after the grace period")
		}
		assert.Error(t, <-requestFailed, "the busy request is cut off")
	})

	t.Run("lock and socket stay in place while the grace period runs", func(t *testing.T) {
		previous := shutdownTimeout
		shutdownTimeout = 3 * time.Second
		t.Cleanup(func() { shutdownTimeout = previous })
		directory := shortDirectory(t)
		socketPath, lockPath := filepath.Join(directory, "s.sock"), filepath.Join(directory, "s.lock")
		listener, err := Listen(socketPath, lockPath)
		require.NoError(t, err)
		t.Cleanup(func() { _ = listener.Close() })
		started := make(chan struct{})
		release := make(chan struct{})
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-release
		})
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- Serve(ctx, listener.NetListener(), handler, nil) }()
		client := &http.Client{Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
			},
		}}
		go func() {
			if response, err := client.Get("http://cajex/"); err == nil {
				_ = response.Body.Close()
			}
		}()
		<-started

		cancel()
		time.Sleep(300 * time.Millisecond) // the server is now inside its grace period

		_, err = Listen(socketPath, lockPath)
		assert.ErrorIs(t, err, ErrAlreadyRunning, "a second daemon must still be refused while the first is stopping")
		_, statErr := os.Stat(socketPath)
		assert.NoError(t, statErr, "the socket must stay until the explicit close")

		close(release)
		require.NoError(t, <-done)
		_, statErr = os.Stat(socketPath)
		assert.NoError(t, statErr, "serving ending must not release the socket either")
		require.NoError(t, listener.Close())
		_, statErr = os.Stat(socketPath)
		assert.ErrorIs(t, statErr, os.ErrNotExist)
	})
}
