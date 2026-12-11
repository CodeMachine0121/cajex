package daemon

import (
	"context"
	"net/http"

	"connectrpc.com/connect"

	daemonv1 "github.com/CodeMachine0121/cajex/gen/cajex/daemon/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/daemon/v1/daemonv1connect"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
)

// Deps is everything Register needs from the composition root.
type Deps struct {
	StopRequester IStopRequester
	// ProcessID is the Daemon's own process.
	ProcessID int
}

// Handler serves the Connect-RPC Daemon service.
type Handler struct {
	stopUseCase *DaemonStopUseCase
}

// NewHandler creates the handler around its use case.
func NewHandler(stopUseCase *DaemonStopUseCase) *Handler {
	return &Handler{stopUseCase: stopUseCase}
}

// StopDaemon begins the Daemon's stop and answers with its process id.
func (h *Handler) StopDaemon(ctx context.Context, _ *connect.Request[daemonv1.StopDaemonRequest]) (*connect.Response[daemonv1.StopDaemonResponse], error) {
	dto := h.stopUseCase.Stop(ctx)
	return connect.NewResponse(&daemonv1.StopDaemonResponse{ProcessId: int32(dto.ProcessID)}), nil // #nosec G115 -- a process id fits in 32 bits
}

// Register mounts the Daemon service on the mux.
func Register(mux *http.ServeMux, deps Deps) {
	path, handler := daemonv1connect.NewDaemonServiceHandler(NewHandler(NewDaemonStopUseCase(deps.StopRequester, deps.ProcessID)),
		connect.WithInterceptors(rpcerror.NewErrorMappingInterceptor()))
	mux.Handle(path, handler)
}
