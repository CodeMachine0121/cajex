package orchestrator

import (
	"context"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
)

const bearerPrefix = "Bearer "

// Deps is everything Register needs from the composition root.
type Deps struct {
	TokenKey                AgentTokenKeyDomain
	ProjectReader           IProjectReader
	WorktreeProvisioner     IWorktreeProvisioner
	WorktreeChangeCounter   IWorktreeChangeCounter
	AgentRunner             IAgentRunner
	ProgramSessionRecorder  IProgramSessionRecorder
	MessageRepository       IMessageRepository
	AgentWorktreeRepository IAgentWorktreeRepository
	ProgramChooser          IAgentProgramChooser
	ProgramReporter         IProgramReporter
	// AgentTreeReader and MergeTargetReader tell which agents are in a caller's Agent Subtree.
	AgentTreeReader   authorization.IAgentTreeReader
	MergeTargetReader authorization.IMergeTargetReader
	Limits            GuardrailLimitsVo
}

// Handler serves the Connect-RPC orchestrator service; every call must carry an Agent Token.
type Handler struct {
	useCase *OrchestratorUseCase
	look    *LookUseCase
	typing  *TypeUseCase
}

// NewHandler creates the handler around its use cases.
func NewHandler(useCase *OrchestratorUseCase, look *LookUseCase, typing *TypeUseCase) *Handler {
	return &Handler{useCase: useCase, look: look, typing: typing}
}

// ToProto is the wire form of a team member.
func (d TeamAgentDto) ToProto() *orchestratorv1.TeamAgent {
	return &orchestratorv1.TeamAgent{
		AgentId:            d.AgentID,
		Name:               d.Name,
		Role:               d.Role,
		Status:             d.Status,
		ParentAgentId:      d.ParentAgentID,
		SpawnDepth:         uint32(d.SpawnDepth),
		Branch:             d.Branch,
		BaseBranch:         d.BaseBranch,
		WorkingDirectory:   d.WorkingDirectory,
		CreatedAtUnixMilli: d.CreatedAt.UnixMilli(),
		QueuePosition:      uint32(d.QueuePosition),
		WorktreeId:         d.WorktreeID,
		Model:              d.Model,
		Program:            d.Program,
		PermissionLevel:    d.PermissionLevel,
		TurnReminder:       d.TurnReminder,
		Repository:         d.Repository,
		Board:              d.Board,
	}
}

var protoMessageKinds = map[MessageKind]orchestratorv1.MessageKind{
	MessageKindMessage:      orchestratorv1.MessageKind_MESSAGE_KIND_MESSAGE,
	MessageKindResultReport: orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT,
	MessageKindQuietNotice:  orchestratorv1.MessageKind_MESSAGE_KIND_QUIET_NOTICE,
}

// ToProto is the wire form of an inbox message.
func (d InboxMessageDto) ToProto() *orchestratorv1.InboxMessage {
	return &orchestratorv1.InboxMessage{
		MessageId:       d.MessageID,
		SenderAgentId:   d.SenderAgentID,
		SenderName:      d.SenderName,
		Kind:            protoMessageKinds[d.Kind],
		Body:            d.Body,
		SentAtUnixMilli: d.SentAt.UnixMilli(),
	}
}

// authenticate reads the Agent Token from "Authorization: Bearer <token>" (anything else reads as no token) and checks
// it against the caller the authorization guard identified.
func (h *Handler) authenticate(ctx context.Context, header http.Header) (AgentTokenClaimsVo, error) {
	raw := ""
	if value := header.Get("Authorization"); strings.HasPrefix(value, bearerPrefix) {
		raw = strings.TrimPrefix(value, bearerPrefix)
	}
	return h.useCase.Authenticate(ctx, raw, authorization.CallerFromContext(ctx))
}

// SpawnAgent spawns a Sub-agent for the caller.
func (h *Handler) SpawnAgent(ctx context.Context, request *connect.Request[orchestratorv1.SpawnAgentRequest]) (*connect.Response[orchestratorv1.SpawnAgentResponse], error) {
	claims, err := h.authenticate(ctx, request.Header())
	if err != nil {
		return nil, err
	}
	message := request.Msg
	spawned, err := h.useCase.SpawnAgent(ctx, claims, SpawnAgentDto{
		Name: message.GetName(), Role: message.GetRole(), TaskPrompt: message.GetTaskPrompt(), Workspace: message.GetWorkspace(),
		BaseBranch: message.GetBaseBranch(), ShareWithAgentID: message.GetShareWithAgentId(), Model: message.GetModel(),
		Program: message.GetProgram(), PermissionLevel: message.GetPermissionLevel(),
		Place: message.GetPlace(), Branch: message.GetBranch(), Board: message.GetBoard(),
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&orchestratorv1.SpawnAgentResponse{Agent: spawned.ToProto(), Reminders: spawned.Reminders}), nil
}

// ListAgents lists the agents of the caller's project.
func (h *Handler) ListAgents(ctx context.Context, request *connect.Request[orchestratorv1.ListAgentsRequest]) (*connect.Response[orchestratorv1.ListAgentsResponse], error) {
	claims, err := h.authenticate(ctx, request.Header())
	if err != nil {
		return nil, err
	}
	team, err := h.useCase.ListAgents(ctx, claims)
	if err != nil {
		return nil, err
	}
	agents := make([]*orchestratorv1.TeamAgent, 0, len(team))
	for _, member := range team {
		agents = append(agents, member.ToProto())
	}
	return connect.NewResponse(&orchestratorv1.ListAgentsResponse{Agents: agents}), nil
}

// SendMessage sends a message to another agent of the caller's project.
func (h *Handler) SendMessage(ctx context.Context, request *connect.Request[orchestratorv1.SendMessageRequest]) (*connect.Response[orchestratorv1.SendMessageResponse], error) {
	claims, err := h.authenticate(ctx, request.Header())
	if err != nil {
		return nil, err
	}
	messageID, err := h.useCase.SendMessage(ctx, claims, request.Msg.GetTargetAgentId(), request.Msg.GetBody())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&orchestratorv1.SendMessageResponse{MessageId: messageID}), nil
}

// hookOrigin extracts the hook protocol and calling process lineage from the request context.
func (h *Handler) hookOrigin(ctx context.Context, protocol string) agent.HookOriginVo {
	caller := authorization.CallerFromContext(ctx)
	lineage := authorization.LineageFromContext(ctx)
	return agent.HookOriginVo{
		Protocol:        protocol,
		FromAgentWork:   caller.Source == authorization.CallerSourceAgentWork,
		CallerProcessID: lineage.ProcessID,
		Ancestors:       lineage.Ancestors,
	}
}

// ReadInbox hands out the caller's unread messages.
func (h *Handler) ReadInbox(ctx context.Context, request *connect.Request[orchestratorv1.ReadInboxRequest]) (*connect.Response[orchestratorv1.ReadInboxResponse], error) {
	claims, err := h.authenticate(ctx, request.Header())
	if err != nil {
		return nil, err
	}
	inbox, err := h.useCase.ReadInbox(ctx, claims, h.hookOrigin(ctx, request.Msg.GetHookProtocol()))
	if err != nil {
		return nil, err
	}
	messages := make([]*orchestratorv1.InboxMessage, 0, len(inbox))
	for _, message := range inbox {
		messages = append(messages, message.ToProto())
	}
	return connect.NewResponse(&orchestratorv1.ReadInboxResponse{Messages: messages}), nil
}

// ReportResult reports the caller's finished work to its Parent Agent.
func (h *Handler) ReportResult(ctx context.Context, request *connect.Request[orchestratorv1.ReportResultRequest]) (*connect.Response[orchestratorv1.ReportResultResponse], error) {
	claims, err := h.authenticate(ctx, request.Header())
	if err != nil {
		return nil, err
	}
	reported, err := h.useCase.ReportResult(ctx, claims, request.Msg.GetSummary())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&orchestratorv1.ReportResultResponse{
		MessageId:     reported.MessageID,
		ParentAgentId: reported.ParentAgentID,
		Stats: &orchestratorv1.DiffStats{
			FilesChanged: uint32(reported.Stats.FilesChanged),
			Insertions:   uint32(reported.Stats.Insertions),
			Deletions:    uint32(reported.Stats.Deletions),
		},
	}), nil
}

// ReportProgramSession records the Program Session reported by the caller's own program hook.
func (h *Handler) ReportProgramSession(ctx context.Context, request *connect.Request[orchestratorv1.ReportProgramSessionRequest]) (*connect.Response[orchestratorv1.ReportProgramSessionResponse], error) {
	claims, err := h.authenticate(ctx, request.Header())
	if err != nil {
		return nil, err
	}
	recorded, err := h.useCase.ReportProgramSession(ctx, claims, ProgramSessionReportDto{
		ProgramSessionID: request.Msg.GetProgramSessionId(),
		Seq:              request.Msg.GetSeq(),
		Origin:           h.hookOrigin(ctx, request.Msg.GetHookProtocol()),
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&orchestratorv1.ReportProgramSessionResponse{Recorded: recorded}), nil
}

// Register mounts the orchestrator service (for agents) and the message service (for the Developer) on the mux and
// returns the use case, which tells the authorization guard whose Agent Token a call carries and whom a worktree was
// cut for.
func Register(mux *http.ServeMux, deps Deps) *OrchestratorUseCase {
	useCase := NewOrchestratorUseCase(deps.TokenKey, deps.ProjectReader, deps.WorktreeProvisioner, deps.WorktreeChangeCounter, deps.AgentRunner,
		deps.ProgramSessionRecorder, deps.MessageRepository, deps.AgentWorktreeRepository, deps.ProgramChooser, deps.ProgramReporter, deps.Limits, time.Now)
	reach := authorization.NewReachUseCase(deps.AgentTreeReader, useCase, deps.MergeTargetReader)
	interceptors := connect.WithInterceptors(rpcerror.NewErrorMappingInterceptor())
	path, handler := orchestratorv1connect.NewOrchestratorServiceHandler(NewHandler(useCase, NewLookUseCase(deps.AgentRunner, deps.MessageRepository, reach), NewTypeUseCase(deps.AgentRunner, reach)), interceptors)
	mux.Handle(path, handler)
	messagePath, messageHandler := orchestratorv1connect.NewMessageServiceHandler(NewMessageHandler(useCase), interceptors)
	mux.Handle(messagePath, messageHandler)
	return useCase
}
