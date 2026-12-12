package uds

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"
)

// shutdownTimeout bounds the graceful stop; connections still open after it are closed by force.
var shutdownTimeout = 5 * time.Second

const (
	// readHeaderTimeout bounds slow-header connections on both UDS and embedded Tailscale listeners.
	readHeaderTimeout = 10 * time.Second
)

// Serve serves handler on listener over HTTP/1 and unencrypted HTTP/2 until ctx ends, then shuts down gracefully, forcing
// connections closed once the grace period ends. connContext, when not nil, derives each connection's context.
func Serve(ctx context.Context, listener net.Listener, handler http.Handler, connContext func(context.Context, net.Conn) context.Context) error {
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	server := &http.Server{
		Handler:           handler,
		Protocols:         protocols,
		ConnContext:       connContext,
		ReadHeaderTimeout: readHeaderTimeout,
	}

	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()

	select {
	case err := <-served:
		return err
	case <-ctx.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		err := server.Shutdown(shutdownContext)
		if errors.Is(err, context.DeadlineExceeded) {
			// Clients still connected after the grace period are cut off; that is a clean stop, not a failure.
			err = server.Close()
		}
		if serveErr := <-served; !errors.Is(serveErr, http.ErrServerClosed) {
			err = errors.Join(err, serveErr)
		}
		return err
	}
}
