package daemonclient

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	daemonv1 "github.com/CodeMachine0121/cajex/gen/cajex/daemon/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/daemon/v1/daemonv1connect"
	healthv1 "github.com/CodeMachine0121/cajex/gen/cajex/health/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/health/v1/healthv1connect"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/domainerror"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
)

// controlServer answers the Health and Daemon services with the error a test sets.
type controlServer struct {
	healthv1connect.UnimplementedHealthServiceHandler
	daemonv1connect.UnimplementedDaemonServiceHandler
	refusal error
}

func (s *controlServer) Check(context.Context, *connect.Request[healthv1.CheckRequest]) (*connect.Response[healthv1.CheckResponse], error) {
	if s.refusal != nil {
		return nil, s.refusal
	}
	return connect.NewResponse(&healthv1.CheckResponse{ProcessId: 4242}), nil
}

func (s *controlServer) StopDaemon(context.Context, *connect.Request[daemonv1.StopDaemonRequest]) (*connect.Response[daemonv1.StopDaemonResponse], error) {
	if s.refusal != nil {
		return nil, s.refusal
	}
	return connect.NewResponse(&daemonv1.StopDaemonResponse{ProcessId: 4242}), nil
}

// controlSocket serves the server on a socket in a fresh folder, or leaves no one answering when server is nil.
func controlSocket(t *testing.T, server *controlServer) string {
	t.Helper()
	directory, err := os.MkdirTemp("", "cajex-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	socketPath := filepath.Join(directory, "cajex.sock")
	if server == nil {
		return socketPath
	}
	listener, err := net.Listen("unix", socketPath)
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.Handle(healthv1connect.NewHealthServiceHandler(server))
	mux.Handle(daemonv1connect.NewDaemonServiceHandler(server))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = uds.Serve(ctx, listener, mux, nil) }()
	return socketPath
}

func TestDaemonControlProxy(t *testing.T) {
	refusal := connect.NewError(connect.CodePermissionDenied, errors.New("this action is for the Developer only"))
	tests := []struct {
		name              string
		server            *controlServer
		expectedProcessID int
		unreachable       bool
		expectedRefusal   string
	}{
		{name: "a Daemon answering is checked and stopped, naming its process", server: &controlServer{}, expectedProcessID: 4242},
		{name: "no one on the socket is an unreachable Daemon", server: nil, unreachable: true},
		{name: "a refusal keeps its kind and the Daemon's reason", server: &controlServer{refusal: refusal}, expectedRefusal: "this action is for the Developer only"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			socketPath := controlSocket(t, tt.server)
			proxy := NewDaemonControlProxy()

			checkedProcessID, checkErr := proxy.Check(context.Background(), socketPath)
			stoppedProcessID, stopErr := proxy.StopDaemon(context.Background(), socketPath)

			assert.Equal(t, tt.expectedProcessID, checkedProcessID)
			assert.Equal(t, tt.expectedProcessID, stoppedProcessID)
			for _, err := range []error{checkErr, stopErr} {
				switch {
				case tt.unreachable:
					assert.ErrorIs(t, err, daemon.ErrDaemonUnreachable)
				case tt.expectedRefusal != "":
					var refused *domainerror.Error
					require.ErrorAs(t, err, &refused)
					assert.Equal(t, domainerror.PermissionDenied, refused.Kind)
					assert.EqualError(t, err, tt.expectedRefusal)
				default:
					assert.NoError(t, err)
				}
			}
		})
	}
}

func TestDaemonControlProxy_AConnectionThatBreaksOffIsNoAbsentDaemon(t *testing.T) {
	const answerHead = "\x00\x00\x00\x04\x00\x00\x00\x00\x00"
	tests := []struct {
		name string
		// answer is what the Daemon still says before the connection ends.
		answer string
		// unread leaves the request in the socket, so that closing it resets the connection.
		unread bool
	}{
		{name: "before the answer"},
		{name: "within the answer", answer: answerHead + "\x00\x00"},
		{name: "with the request unread", unread: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			socketPath := controlSocket(t, nil)
			listener, err := net.Listen("unix", socketPath)
			require.NoError(t, err)
			t.Cleanup(func() { _ = listener.Close() })
			go func() {
				for {
					connection, err := listener.Accept()
					if err != nil {
						return
					}
					if !tt.unread {
						_, _ = connection.Read(make([]byte, 64<<10))
					}
					_, _ = connection.Write([]byte(tt.answer))
					_ = connection.Close()
				}
			}()
			proxy := NewDaemonControlProxy()

			_, checkErr := proxy.Check(context.Background(), socketPath)
			_, stopErr := proxy.StopDaemon(context.Background(), socketPath)

			assert.ErrorIs(t, checkErr, daemon.ErrDaemonConnectionLost)
			assert.ErrorIs(t, stopErr, daemon.ErrDaemonConnectionLost)
		})
	}
	t.Run("in the middle of a message", func(t *testing.T) {
		type connectionKey struct{}
		socketPath := controlSocket(t, nil)
		listener, err := net.Listen("unix", socketPath)
		require.NoError(t, err)
		ctx, stopServing := context.WithCancel(context.Background())
		t.Cleanup(stopServing)
		breakOff := func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			w.Header().Set("Content-Type", r.Header.Get("Content-Type"))
			_, _ = w.Write([]byte{8})
			_ = http.NewResponseController(w).Flush()
			_ = r.Context().Value(connectionKey{}).(net.Conn).Close()
		}
		go func() {
			_ = uds.Serve(ctx, listener, http.HandlerFunc(breakOff), func(ctx context.Context, connection net.Conn) context.Context {
				return context.WithValue(ctx, connectionKey{}, connection)
			})
		}()

		_, stopErr := NewDaemonControlProxy().StopDaemon(context.Background(), socketPath)

		assert.ErrorIs(t, stopErr, daemon.ErrDaemonConnectionLost)
	})
}

func TestDaemonControlProxy_ASocketNobodyListensOnIsAnAbsentDaemon(t *testing.T) {
	socketPath := controlSocket(t, nil)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socketPath, Net: "unix"})
	require.NoError(t, err)
	listener.SetUnlinkOnClose(false)
	require.NoError(t, listener.Close())

	_, err = NewDaemonControlProxy().StopDaemon(context.Background(), socketPath)

	assert.ErrorIs(t, err, daemon.ErrDaemonUnreachable)
}
