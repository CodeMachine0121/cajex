package health

import (
	"context"
	"net/http"

	"connectrpc.com/connect"

	healthv1 "github.com/CodeMachine0121/cajex/gen/cajex/health/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/health/v1/healthv1connect"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
)

// protoStatuses maps the business status to the wire enum; an unmapped status reads as unspecified.
var protoStatuses = map[HealthStatus]healthv1.ServingStatus{
	HealthStatusServing: healthv1.ServingStatus_SERVING_STATUS_SERVING,
}

// Deps is everything Register needs from the composition root.
type Deps struct {
	Version string
}

// Handler serves the Connect-RPC health service.
type Handler struct {
	useCase *HealthUseCase
}

// NewHandler creates the handler around its use case.
func NewHandler(useCase *HealthUseCase) *Handler {
	return &Handler{useCase: useCase}
}

// Check answers whether the daemon is alive.
func (h *Handler) Check(ctx context.Context, _ *connect.Request[healthv1.CheckRequest]) (*connect.Response[healthv1.CheckResponse], error) {
	dto := h.useCase.Check(ctx)
	return connect.NewResponse(&healthv1.CheckResponse{Status: protoStatuses[dto.Status], Version: dto.Version}), nil
}

// Register mounts the health service on the mux.
func Register(mux *http.ServeMux, deps Deps) {
	useCase := NewHealthUseCase(deps.Version)
	path, handler := healthv1connect.NewHealthServiceHandler(NewHandler(useCase),
		connect.WithInterceptors(rpcerror.NewErrorMappingInterceptor()))
	mux.Handle(path, handler)
}
