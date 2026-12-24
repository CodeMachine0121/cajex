package orchestrator

import (
	"context"

	"connectrpc.com/connect"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
)

// ToProto is the wire form of an agent as another agent sees it.
func (d AgentViewDto) ToProto() *orchestratorv1.LookAtAgentResponse {
	response := &orchestratorv1.LookAtAgentResponse{
		AgentId: d.AgentID, Name: d.Name, Status: d.Status, ExitReason: d.ExitReason, Task: d.Task,
		LastReport: d.LastReport, OutputState: string(d.OutputState), Output: d.Output, Wake: string(d.Wake),
	}
	if !d.LastReportAt.IsZero() {
		response.LastReportAtUnixMilli = d.LastReportAt.UnixMilli()
	}
	if d.QuietFor != nil {
		response.QuietMilli = new(d.QuietFor.Milliseconds())
	}
	return response
}

// LookAtAgent shows the caller an agent of its project.
func (h *Handler) LookAtAgent(ctx context.Context, request *connect.Request[orchestratorv1.LookAtAgentRequest]) (*connect.Response[orchestratorv1.LookAtAgentResponse], error) {
	claims, err := h.authenticate(ctx, request.Header())
	if err != nil {
		return nil, err
	}
	dto := LookAtAgentDto{AgentID: request.Msg.GetAgentId()}
	if request.Msg.Lines != nil {
		dto.Lines = new(int(request.Msg.GetLines()))
	}
	view, err := h.look.Look(ctx, claims, dto)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(view.ToProto()), nil
}

// TypeToAgent types to an agent below the caller.
func (h *Handler) TypeToAgent(ctx context.Context, request *connect.Request[orchestratorv1.TypeToAgentRequest]) (*connect.Response[orchestratorv1.TypeToAgentResponse], error) {
	claims, err := h.authenticate(ctx, request.Header())
	if err != nil {
		return nil, err
	}
	if err := h.typing.Type(ctx, claims, TypeToAgentDto{AgentID: request.Msg.GetAgentId(), Text: request.Msg.GetText(), Submit: request.Msg.GetSubmit()}); err != nil {
		return nil, err
	}
	return connect.NewResponse(&orchestratorv1.TypeToAgentResponse{}), nil
}
