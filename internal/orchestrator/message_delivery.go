package orchestrator

import (
	"context"

	"connectrpc.com/connect"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
)

const (
	defaultMessageListLimit = 200
	maximumMessageListLimit = 1000
)

// MessageHandler serves the Developer's view of a project's messages. It takes no Agent Token: the daemon socket
// is owner-only, like every other service meant for the Developer.
type MessageHandler struct {
	useCase *OrchestratorUseCase
}

// NewMessageHandler creates the handler around the orchestrator use case.
func NewMessageHandler(useCase *OrchestratorUseCase) *MessageHandler {
	return &MessageHandler{useCase: useCase}
}

// ToProto is the wire form of a rate-limit warning.
func (d RateLimitWarningDto) ToProto() *orchestratorv1.RateLimitWarning {
	return &orchestratorv1.RateLimitWarning{
		ProjectId:              d.ProjectID,
		RefusedCount:           uint32(d.RefusedCount),
		LastRefusedAtUnixMilli: d.LastRefusedAt.UnixMilli(),
		LimitPerMinute:         uint32(d.LimitPerMinute),
	}
}

// ToProto is the wire form of a project message.
func (d ProjectMessageDto) ToProto() *orchestratorv1.ProjectMessage {
	return &orchestratorv1.ProjectMessage{
		MessageId:        d.MessageID,
		SenderAgentId:    d.SenderAgentID,
		SenderName:       d.SenderName,
		RecipientAgentId: d.RecipientAgentID,
		RecipientName:    d.RecipientName,
		Kind:             protoMessageKinds[d.Kind],
		Body:             d.Body,
		SentAtUnixMilli:  d.SentAt.UnixMilli(),
		Read:             d.Read,
		ReplyTo:          d.ReplyToMessageID,
	}
}

// ListMessages lists a project's messages and result reports, oldest first, with its rate-limit warning.
func (h *MessageHandler) ListMessages(ctx context.Context, request *connect.Request[orchestratorv1.ListMessagesRequest]) (*connect.Response[orchestratorv1.ListMessagesResponse], error) {
	limit := int(request.Msg.GetLimit())
	if limit == 0 {
		limit = defaultMessageListLimit
	}
	listed, err := h.useCase.ListProjectMessages(ctx, request.Msg.GetProject(), min(limit, maximumMessageListLimit))
	if err != nil {
		return nil, err
	}
	response := &orchestratorv1.ListMessagesResponse{Messages: make([]*orchestratorv1.ProjectMessage, 0, len(listed.Messages))}
	for _, message := range listed.Messages {
		response.Messages = append(response.Messages, message.ToProto())
	}
	if listed.Warning != nil {
		response.Warning = listed.Warning.ToProto()
	}
	return connect.NewResponse(response), nil
}

// ListRateLimitWarnings lists the projects that hit the message rate limit.
func (h *MessageHandler) ListRateLimitWarnings(_ context.Context, _ *connect.Request[orchestratorv1.ListRateLimitWarningsRequest]) (*connect.Response[orchestratorv1.ListRateLimitWarningsResponse], error) {
	warnings := h.useCase.RateLimitWarnings()
	response := &orchestratorv1.ListRateLimitWarningsResponse{Warnings: make([]*orchestratorv1.RateLimitWarning, 0, len(warnings))}
	for _, warning := range warnings {
		response.Warnings = append(response.Warnings, warning.ToProto())
	}
	return connect.NewResponse(response), nil
}

// ClearRateLimitWarning removes a project's warning.
func (h *MessageHandler) ClearRateLimitWarning(ctx context.Context, request *connect.Request[orchestratorv1.ClearRateLimitWarningRequest]) (*connect.Response[orchestratorv1.ClearRateLimitWarningResponse], error) {
	if err := h.useCase.ClearRateLimitWarning(ctx, request.Msg.GetProject()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&orchestratorv1.ClearRateLimitWarningResponse{}), nil
}
