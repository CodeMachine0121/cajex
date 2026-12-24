package daemonclient

import (
	"context"
	"errors"
	"net"

	"connectrpc.com/connect"

	daemonv1 "github.com/CodeMachine0121/cajex/gen/cajex/daemon/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/daemon/v1/daemonv1connect"
	healthv1 "github.com/CodeMachine0121/cajex/gen/cajex/health/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/health/v1/healthv1connect"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
)

// BaseURL is the base URL every call over the socket uses; the host is never looked up.
const BaseURL = "http://cajex"

// DaemonControlProxy implements daemon.IDaemonControlProxy over the Daemon's Health and Daemon services.
type DaemonControlProxy struct{}

// NewDaemonControlProxy creates the proxy.
func NewDaemonControlProxy() *DaemonControlProxy {
	return &DaemonControlProxy{}
}

// Check asks the Daemon on the socket for a Health Check and returns the answering Daemon's process id.
func (p *DaemonControlProxy) Check(ctx context.Context, socketPath string) (int, error) {
	client := healthv1connect.NewHealthServiceClient(uds.NewHTTPClient(socketPath), BaseURL)
	response, err := client.Check(ctx, connect.NewRequest(&healthv1.CheckRequest{}))
	if err != nil {
		return 0, controlError(err)
	}
	return int(response.Msg.GetProcessId()), nil
}

// StopDaemon asks the Daemon on the socket to stop and returns its process id.
func (p *DaemonControlProxy) StopDaemon(ctx context.Context, socketPath string) (int, error) {
	client := daemonv1connect.NewDaemonServiceClient(uds.NewHTTPClient(socketPath), BaseURL)
	response, err := client.StopDaemon(ctx, connect.NewRequest(&daemonv1.StopDaemonRequest{}))
	if err != nil {
		return 0, controlError(err)
	}
	return int(response.Msg.GetProcessId()), nil
}

// controlError turns a failed call into the error the daemon feature understands: nobody listening on the socket is
// daemon.ErrDaemonUnreachable, a connection that broke off once it was made is daemon.ErrDaemonConnectionLost; a refusal
// keeps its kind and the Daemon's reason. nil stays nil.
func controlError(err error) error {
	var failure *net.OpError
	if errors.As(err, &failure) && failure.Op == "dial" {
		return daemon.ErrDaemonUnreachable
	}
	translated := rpcerror.FromClient(err)
	if errors.Is(translated, rpcerror.ErrUnreachable) {
		return daemon.ErrDaemonConnectionLost
	}
	return translated
}
