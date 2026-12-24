package agentprogram

import (
	"context"
	"net/http"

	"connectrpc.com/connect"

	agentprogramv1 "github.com/CodeMachine0121/cajex/gen/cajex/agentprogram/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agentprogram/v1/agentprogramv1connect"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
)

// Deps is everything Register needs from the composition root.
type Deps struct {
	UseCase *AgentProgramUseCase
}

// Handler serves the Connect-RPC Agent Program service.
type Handler struct {
	useCase *AgentProgramUseCase
}

// NewHandler creates the handler around its use case.
func NewHandler(useCase *AgentProgramUseCase) *Handler {
	return &Handler{useCase: useCase}
}

// ToProto turns the list into the wire message.
func (dto AgentProgramsDto) ToProto() *agentprogramv1.ListAgentProgramsResponse {
	response := &agentprogramv1.ListAgentProgramsResponse{HighestPermissionLevel: string(dto.HighestLevel)}
	for _, program := range dto.Programs {
		levels := make([]string, 0, len(program.OfferedLevels))
		for _, level := range program.OfferedLevels {
			levels = append(levels, string(level))
		}
		response.Programs = append(response.Programs, &agentprogramv1.AgentProgram{
			Id: string(program.ID), DisplayName: program.DisplayName, Installed: program.Installed, OfferedLevels: levels,
			TurnReminder: program.ReceivesTurnReminders, ReceivesTurnReminders: program.ReceivesTurnReminders,
			IsDefault: program.IsDefault, Default: program.IsDefault, Wake: string(program.Wake),
			WasWakeTried: program.WasWakeTried, WakeTried: program.WasWakeTried,
		})
	}
	return response
}

// ListAgentPrograms lists the supported Agent Programs and whether each is installed.
func (h *Handler) ListAgentPrograms(context.Context, *connect.Request[agentprogramv1.ListAgentProgramsRequest]) (*connect.Response[agentprogramv1.ListAgentProgramsResponse], error) {
	return connect.NewResponse(h.useCase.List().ToProto()), nil
}

// Register mounts the Agent Program service on the mux.
func Register(mux *http.ServeMux, deps Deps) {
	path, handler := agentprogramv1connect.NewAgentProgramServiceHandler(NewHandler(deps.UseCase),
		connect.WithInterceptors(rpcerror.NewErrorMappingInterceptor()))
	mux.Handle(path, handler)
}
