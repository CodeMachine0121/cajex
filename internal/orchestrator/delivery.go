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
	// Inboxes puts Messages in and hands them out, and wakes whom they wake.
	Inboxes *AgentWakeUseCase
	// AgentTreeReader and MergeTargetReader tell which agents are in a caller's Agent Subtree.
	AgentTreeReader   authorization.IAgentTreeReader
	MergeTargetReader authorization.IMergeTargetReader
	Limits            GuardrailLimitsVo
}

// Handler serves the Connect-RPC orchestrator service; every call must carry an Agent Token.
type Handler struct {
	useCase *OrchestratorUseCase
	inboxes *AgentWakeUseCase
	look    *LookUseCase
	typing  *TypeUseCase
}

// NewHandler creates the handler around its use cases.
func NewHandler(useCase *OrchestratorUseCase, inboxes *AgentWakeUseCase, look *LookUseCase, typing *TypeUseCase) *Handler {
	return &Handler{useCase: useCase, inboxes: inboxes, look: look, typing: typing}
}

// ToProto is the wire form of a team member.
func (d TeamAgentDto) ToProto() *orchestratorv1.TeamAgent {
	return &orchestratorv1.TeamAgent{
		AgentId:               d.AgentID,
		Name:                  d.Name,
		Role:                  d.Role,
		Status:                d.Status,
		ParentAgentId:         d.ParentAgentID,
		SpawnDepth:            uint32(d.SpawnDepth),
		Branch:                d.Branch,
		BaseBranch:            d.BaseBranch,
		WorkingDirectory:      d.WorkingDirectory,
		CreatedAtUnixMilli:    d.CreatedAt.UnixMilli(),
		QueuePosition:         uint32(d.QueuePosition),
		WorktreeId:            d.WorktreeID,
		Model:                 d.Model,
		Program:               d.Program,
		PermissionLevel:       d.PermissionLevel,
		TurnReminder:          d.ReceivesTurnReminders,
		ReceivesTurnReminders: d.ReceivesTurnReminders,
		Repository:            d.Repository,
		Board:                 d.Board,
		Wake:                  string(d.Wake),
	}
}

var protoMessageKinds = map[MessageKind]orchestratorv1.MessageKind{
	MessageKindRequest:           orchestratorv1.MessageKind_MESSAGE_KIND_REQUEST,
	MessageKindReply:             orchestratorv1.MessageKind_MESSAGE_KIND_REPLY,
	MessageKindNote:              orchestratorv1.MessageKind_MESSAGE_KIND_NOTE,
	MessageKindResultReport:      orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT,
	MessageKindQuietNotice:       orchestratorv1.MessageKind_MESSAGE_KIND_QUIET_NOTICE,
	MessageKindWakeFailureNotice: orchestratorv1.MessageKind_MESSAGE_KIND_WAKE_FAILURE_NOTICE,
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
		ReplyTo:         d.ReplyToMessageID,
		ReplyToExcerpt:  d.ReplyToExcerpt,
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
	sent, err := h.useCase.SendMessage(ctx, claims, SendMessageDto{
		TargetAgentID: request.Msg.GetTargetAgentId(), Body: request.Msg.GetBody(), Kind: request.Msg.GetKind(), ReplyToMessageID: request.Msg.GetReplyTo(),
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&orchestratorv1.SendMessageResponse{MessageId: sent.MessageID, Notice: sent.Notice}), nil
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
	inbox, err := h.inboxes.HandOut(ctx, claims, HandOutDto{
		Origin: h.hookOrigin(ctx, request.Msg.GetHookProtocol()), Moment: TurnMoment(request.Msg.GetTurnMoment()),
	})
	if err != nil {
		return nil, err
	}
	messages := make([]*orchestratorv1.InboxMessage, 0, len(inbox))
	for _, message := range inbox {
		messages = append(messages, message.ToProto())
	}
	return connect.NewResponse(&orchestratorv1.ReadInboxResponse{Messages: messages}), nil
}

// AwaitWake holds the call of the caller's waiting command until the agent is to be woken.
func (h *Handler) AwaitWake(ctx context.Context, request *connect.Request[orchestratorv1.AwaitWakeRequest]) (*connect.Response[orchestratorv1.AwaitWakeResponse], error) {
	claims, err := h.authenticate(ctx, request.Header())
	if err != nil {
		return nil, err
	}
	call, err := h.inboxes.Await(ctx, claims, h.hookOrigin(ctx, request.Msg.GetHookProtocol()))
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&orchestratorv1.AwaitWakeResponse{Outcome: string(call.Outcome), Text: call.Text}), nil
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
	sequence := request.Msg.GetSequence()
	if sequence == 0 {
		// A hook command of an older Cajex.
		sequence = request.Msg.GetSeq()
	}
	recorded, err := h.useCase.ReportProgramSession(ctx, claims, ProgramSessionReportDto{
		ProgramSessionID: request.Msg.GetProgramSessionId(),
		Sequence:         sequence,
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
		deps.ProgramSessionRecorder, deps.MessageRepository, deps.Inboxes, deps.AgentWorktreeRepository, deps.ProgramChooser, deps.ProgramReporter, deps.Limits, time.Now)
	reach := authorization.NewReachUseCase(deps.AgentTreeReader, useCase, deps.MergeTargetReader)
	interceptors := connect.WithInterceptors(rpcerror.NewErrorMappingInterceptor())
	path, handler := orchestratorv1connect.NewOrchestratorServiceHandler(NewHandler(useCase, deps.Inboxes, NewLookUseCase(deps.AgentRunner, deps.Inboxes, reach), NewTypeUseCase(deps.AgentRunner, reach)), interceptors)
	mux.Handle(path, handler)
	messagePath, messageHandler := orchestratorv1connect.NewMessageServiceHandler(NewMessageHandler(useCase), interceptors)
	mux.Handle(messagePath, messageHandler)
	return useCase
}
