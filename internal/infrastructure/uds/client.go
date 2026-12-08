package uds

import (
	"context"
	"net"
	"net/http"
)

// NewHTTPClient returns an HTTP client that reaches the daemon's private socket, speaking HTTP/2 without TLS.
func NewHTTPClient(socketPath string) *http.Client {
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	return &http.Client{Transport: &http.Transport{
		Protocols: protocols,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", socketPath)
		},
	}}
}
