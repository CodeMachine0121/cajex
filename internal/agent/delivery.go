package agent

import (
	"context"
	"net/http"
	"time"

	"connectrpc.com/connect"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
)

const (
	replayChunkBytes = 32 * 1024
	stopGracePeriod  = 5 * time.Second
	// callerStopDelay is how long CloseBoard waits before stopping a caller that is itself on the closed Board, so its
	// call is answered first.
	callerStopDelay = time.Second
)

var protoStatuses = map[AgentStatus]agentv1.AgentStatus{
	AgentStatusStarting: agentv1.AgentStatus_AGENT_STATUS_STARTING,
	AgentStatusRunning:  agentv1.AgentStatus_AGENT_STATUS_RUNNING,
	AgentStatusExited:   agentv1.AgentStatus_AGENT_STATUS_EXITED,
	AgentStatusQueued:   agentv1.AgentStatus_AGENT_STATUS_QUEUED,
	AgentStatusFrozen:   agentv1.AgentStatus_AGENT_STATUS_FROZEN,
}

var protoExitReasons = map[ExitReason]agentv1.ExitReason{
	ExitReasonProcessExited:        agentv1.ExitReason_EXIT_REASON_PROCESS_EXITED,
	ExitReasonStopped:              agentv1.ExitReason_EXIT_REASON_STOPPED,
	ExitReasonInterruptedByRestart: agentv1.ExitReason_EXIT_REASON_INTERRUPTED_BY_RESTART,
	ExitReasonStartFailed:          agentv1.ExitReason_EXIT_REASON_START_FAILED,
	ExitReasonDaemonStopped:        agentv1.ExitReason_EXIT_REASON_DAEMON_STOPPED,
}

var protoResumeOutcomes = map[ResumeOutcome]agentv1.ResumeOutcome{
	ResumeOutcomeResumed:      agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED,
	ResumeOutcomeQueued:       agentv1.ResumeOutcome_RESUME_OUTCOME_QUEUED,
	ResumeOutcomeNotResumable: agentv1.ResumeOutcome_RESUME_OUTCOME_NOT_RESUMABLE,
	ResumeOutcomeFailed:       agentv1.ResumeOutcome_RESUME_OUTCOME_FAILED,
}

// Deps is everything Register needs from the composition root.
type Deps struct {
	AgentRepository IAgentRepository
	BoardRepository IBoardRepository
	ProcessProxy    IProcessProxy
	ProjectReader   IProjectReader
	LaunchPreparer  IAgentLaunchPreparer
	ProgramChooser  IAgentProgramChooser
	FolderProxy     IFolderProxy
	ScreenProxy     IScreenProxy
	// ConcurrencyCap is the most live agents a project may have; 0 for no limit.
	ConcurrencyCap int
}

// Handler serves the Connect-RPC agent service.
type Handler struct {
	useCase *AgentUseCase
}

// NewHandler creates the handler around its use case.
func NewHandler(useCase *AgentUseCase) *Handler {
	return &Handler{useCase: useCase}
}

// ToProto turns the client-facing shape into the wire message.
func (dto AgentDto) ToProto() *agentv1.Agent {
	message := &agentv1.Agent{
		AgentId:               dto.ID,
		ProjectId:             dto.ProjectID,
		Name:                  dto.Name,
		WorkingDirectory:      dto.WorkingDirectory,
		Command:               dto.Command,
		Args:                  dto.Arguments,
		Status:                protoStatuses[dto.Status],
		ExitReason:            protoExitReasons[dto.ExitReason],
		CreatedAtUnixMilli:    dto.CreatedAt.UnixMilli(),
		ParentAgentId:         dto.ParentAgentID,
		SpawnDepth:            uint32(dto.SpawnDepth),
		Role:                  dto.Role,
		QueuePosition:         uint32(dto.QueuePosition),
		Program:               string(dto.Program),
		PermissionLevel:       string(dto.PermissionLevel),
		TurnReminder:          dto.ReceivesTurnReminders,
		ReceivesTurnReminders: dto.ReceivesTurnReminders,
		UnsupportedProgram:    dto.UnsupportedProgram,
		Model:                 dto.Model,
		Resumable:             dto.Resumable,
		BoardId:               dto.BoardID,
		BoardName:             dto.BoardName,
	}
	if dto.ExitCode != nil {
		code := int32(*dto.ExitCode)
		message.ExitCode = &code
	}
	if dto.ExitedAt != nil {
		message.ExitedAtUnixMilli = dto.ExitedAt.UnixMilli()
	}
	return message
}

// toProtoWithWake is the wire message of an agent together with whether it can be woken.
func (h *Handler) toProtoWithWake(dto AgentDto) *agentv1.Agent {
	message := dto.ToProto()
	message.Wake = string(h.useCase.WakeOutlook(dto))
	return message
}

// ToProto turns one resumed-agent outcome into the wire message.
func (dto ResumedAgentDto) ToProto() *agentv1.ResumedAgent {
	return &agentv1.ResumedAgent{
		Agent:   dto.Agent.ToProto(),
		Outcome: protoResumeOutcomes[dto.Outcome],
		Reason:  dto.Reason,
	}
}

// ToProto turns the project resume result into the wire response.
func (dto ResumeProjectDto) ToProto() *agentv1.ResumeProjectResponse {
	agents := make([]*agentv1.ResumedAgent, 0, len(dto.Agents))
	for _, entry := range dto.Agents {
		agents = append(agents, entry.ToProto())
	}
	return &agentv1.ResumeProjectResponse{Agents: agents}
}

// toTerminalSize validates a wire size; an absent size is invalid.
func toTerminalSize(size *agentv1.TerminalSize) (TerminalSizeVo, error) {
	return NewTerminalSizeVo(size.GetColumns(), size.GetRows())
}

// StartAgent starts a program as an agent.
func (h *Handler) StartAgent(ctx context.Context, request *connect.Request[agentv1.StartAgentRequest]) (*connect.Response[agentv1.StartAgentResponse], error) {
	message := request.Msg
	dto := StartAgentDto{
		ProjectID:        message.GetProjectId(),
		Name:             message.GetName(),
		WorkingDirectory: message.GetWorkingDirectory(),
		Command:          message.GetCommand(),
		Arguments:        message.GetArgs(),
		Environment:      message.GetEnv(),
		PermissionLevel:  message.GetPermissionLevel(),
		Board:            message.GetBoard(),
	}
	if message.GetSize() != nil {
		size, err := toTerminalSize(message.GetSize())
		if err != nil {
			return nil, err
		}
		dto.Size = &size
	}
	started, err := h.useCase.Start(ctx, dto)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&agentv1.StartAgentResponse{Agent: h.toProtoWithWake(started)}), nil
}

// projectWithinReach resolves a project reference (identifier or name) and refuses a project outside the reach. An agent
// is told a project it may not see is out of reach, whether it exists or not.
func (h *Handler) projectWithinReach(ctx context.Context, reference string, reach authorization.ReachDomain) (string, error) {
	projectID, err := h.useCase.ProjectIDOf(ctx, reference)
	if err != nil {
		if !reach.IncludesProject(reference) {
			return "", authorization.ErrOutsideReach
		}
		return "", err
	}
	if !reach.IncludesProject(projectID) {
		return "", authorization.ErrOutsideReach
	}
	return projectID, nil
}

// ListAgents lists agents, all or one project's (named by identifier or name; an unknown one is refused as not
// found); an agent sees only its Agent Subtree and may not look into another project.
func (h *Handler) ListAgents(ctx context.Context, request *connect.Request[agentv1.ListAgentsRequest]) (*connect.Response[agentv1.ListAgentsResponse], error) {
	reach, err := authorization.AgentReachFromContext(ctx)
	if err != nil {
		return nil, err
	}
	projectID := request.Msg.GetProjectId()
	if projectID != "" {
		projectID, err = h.projectWithinReach(ctx, projectID, reach)
		if err != nil {
			return nil, err
		}
	}
	dtos, err := h.useCase.List(ctx, projectID)
	if err != nil {
		return nil, err
	}
	agents := make([]*agentv1.Agent, 0, len(dtos))
	for _, dto := range dtos {
		if reach.IncludesAgent(dto.ID) {
			agents = append(agents, h.toProtoWithWake(dto))
		}
	}
	frozen := []string{}
	for _, frozenProjectID := range h.useCase.FrozenProjectIDs() {
		if reach.IncludesProject(frozenProjectID) {
			frozen = append(frozen, frozenProjectID)
		}
	}
	return connect.NewResponse(&agentv1.ListAgentsResponse{Agents: agents, FrozenProjectIds: frozen}), nil
}

// FreezeProjects pauses the agents of one project or all projects.
func (h *Handler) FreezeProjects(ctx context.Context, request *connect.Request[agentv1.FreezeProjectsRequest]) (*connect.Response[agentv1.FreezeProjectsResponse], error) {
	result, err := h.useCase.Freeze(ctx, FreezeDto{ProjectReference: request.Msg.GetProject(), AllProjects: request.Msg.GetAll()})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&agentv1.FreezeProjectsResponse{ProjectIds: result.ProjectIDs, AgentCount: uint32(result.AgentCount)}), nil
}

// ThawProjects resumes the agents of one project or all frozen projects.
func (h *Handler) ThawProjects(ctx context.Context, request *connect.Request[agentv1.ThawProjectsRequest]) (*connect.Response[agentv1.ThawProjectsResponse], error) {
	result, err := h.useCase.Thaw(ctx, FreezeDto{ProjectReference: request.Msg.GetProject(), AllProjects: request.Msg.GetAll()})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&agentv1.ThawProjectsResponse{ProjectIds: result.ProjectIDs, AgentCount: uint32(result.AgentCount)}), nil
}

// GetAgent returns one agent; an agent may see only its Agent Subtree.
func (h *Handler) GetAgent(ctx context.Context, request *connect.Request[agentv1.GetAgentRequest]) (*connect.Response[agentv1.GetAgentResponse], error) {
	if err := authorization.RequireAgentInReach(ctx, request.Msg.GetAgentId()); err != nil {
		return nil, err
	}
	dto, err := h.useCase.Get(ctx, request.Msg.GetAgentId())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&agentv1.GetAgentResponse{Agent: h.toProtoWithWake(dto)}), nil
}

// ToProto turns what a stop did into the wire response.
func (dto StopAgentResultDto) ToProto() *agentv1.StopAgentResponse {
	response := &agentv1.StopAgentResponse{Agent: dto.Agent.ToProto()}
	for _, stopped := range dto.Stopped {
		response.Stopped = append(response.Stopped, stopped.ToProto())
	}
	for _, running := range dto.StillRunning {
		response.StillRunning = append(response.StillRunning, running.ToProto())
	}
	return response
}

// StopAgent stops an agent, and every agent below it when asked; an agent may stop only its Agent Subtree.
func (h *Handler) StopAgent(ctx context.Context, request *connect.Request[agentv1.StopAgentRequest]) (*connect.Response[agentv1.StopAgentResponse], error) {
	if err := authorization.RequireAgentInReach(ctx, request.Msg.GetAgentId()); err != nil {
		return nil, err
	}
	stop := h.useCase.StopAlone
	if request.Msg.GetWithTeam() {
		stop = func(ctx context.Context, id string) (StopAgentResultDto, error) {
			return h.useCase.StopWithTeam(ctx, id, authorization.CallerFromContext(ctx).AgentID)
		}
	}
	result, err := stop(ctx, request.Msg.GetAgentId())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(result.ToProto()), nil
}

// ResumeProject resumes every Resumable Agent of an open Project; Developer-only (not in subtreeProcedures).
func (h *Handler) ResumeProject(ctx context.Context, request *connect.Request[agentv1.ResumeProjectRequest]) (*connect.Response[agentv1.ResumeProjectResponse], error) {
	result, err := h.useCase.ResumeProject(ctx, request.Msg.GetProject())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(result.ToProto()), nil
}

// SendInput sends raw keys to an agent; an agent may not type to itself.
func (h *Handler) SendInput(ctx context.Context, request *connect.Request[agentv1.SendInputRequest]) (*connect.Response[agentv1.SendInputResponse], error) {
	if err := authorization.RequireAgentInReach(ctx, request.Msg.GetAgentId()); err != nil {
		return nil, err
	}
	if caller := authorization.CallerFromContext(ctx); caller.AgentID != "" && caller.AgentID == request.Msg.GetAgentId() {
		return nil, ErrTypingToItself
	}
	if err := h.useCase.SendInput(ctx, request.Msg.GetAgentId(), request.Msg.GetData()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&agentv1.SendInputResponse{}), nil
}

// ResizeAgent changes an agent's terminal size.
func (h *Handler) ResizeAgent(ctx context.Context, request *connect.Request[agentv1.ResizeAgentRequest]) (*connect.Response[agentv1.ResizeAgentResponse], error) {
	if err := authorization.RequireAgentInReach(ctx, request.Msg.GetAgentId()); err != nil {
		return nil, err
	}
	size, err := toTerminalSize(request.Msg.GetSize())
	if err != nil {
		return nil, err
	}
	if err := h.useCase.Resize(ctx, request.Msg.GetAgentId(), size); err != nil {
		return nil, err
	}
	return connect.NewResponse(&agentv1.ResizeAgentResponse{}), nil
}

// StreamOutput sends the recent output, then live output until the agent exits or the client leaves.
func (h *Handler) StreamOutput(ctx context.Context, request *connect.Request[agentv1.StreamOutputRequest], stream *connect.ServerStream[agentv1.StreamOutputResponse]) error {
	if err := authorization.RequireAgentInReach(ctx, request.Msg.GetAgentId()); err != nil {
		return err
	}
	replay, watcher, err := h.useCase.Watch(ctx, request.Msg.GetAgentId())
	if err != nil {
		return err
	}
	defer watcher.Stop()

	for len(replay) > 0 {
		chunk := replay[:min(replayChunkBytes, len(replay))]
		replay = replay[len(chunk):]
		if err := stream.Send(&agentv1.StreamOutputResponse{Data: chunk}); err != nil {
			return err
		}
	}
	for {
		select {
		case chunk, open := <-watcher.Output():
			if !open {
				return watcher.Err()
			}
			if err := stream.Send(&agentv1.StreamOutputResponse{Data: chunk}); err != nil {
				return err
			}
		case <-ctx.Done():
			return nil
		}
	}
}

// Register recovers agents after a restart, mounts the agent service and returns the use case it builds
// (its StopAll is the hook that stops every running agent).
func Register(mux *http.ServeMux, deps Deps) (*AgentUseCase, error) {
	useCase := NewAgentUseCase(deps.AgentRepository, deps.BoardRepository, deps.ProcessProxy, deps.ProjectReader, deps.LaunchPreparer, deps.ProgramChooser, deps.FolderProxy, deps.ScreenProxy, stopGracePeriod, ScrollbackCapacity, deps.ConcurrencyCap)
	if err := useCase.RecoverAfterRestart(context.Background()); err != nil {
		return nil, err
	}
	path, handler := agentv1connect.NewAgentServiceHandler(NewHandler(useCase),
		connect.WithInterceptors(rpcerror.NewErrorMappingInterceptor()))
	mux.Handle(path, handler)
	return useCase, nil
}
