package agent

import (
	"context"

	"connectrpc.com/connect"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// ToProto turns the client-facing Board shape into the wire message.
func (dto BoardDto) ToProto() *agentv1.Board {
	message := &agentv1.Board{
		BoardId:            dto.ID,
		ProjectId:          dto.ProjectID,
		Name:               dto.Name,
		CreatedAtUnixMilli: dto.CreatedAt.UnixMilli(),
	}
	if dto.ClosedAt != nil {
		message.ClosedAtUnixMilli = dto.ClosedAt.UnixMilli()
	}
	return message
}

// resolveBoardProject resolves the target project for a Board RPC, defaulting to the caller agent's own project when
// omitted and enforcing the caller's reach.
func (h *Handler) resolveBoardProject(ctx context.Context, requestedProject string, reach authorization.ReachDomain) (string, error) {
	projectRef := requestedProject
	if projectRef == "" {
		caller := authorization.CallerFromContext(ctx)
		if caller.Kind == authorization.CallerKindAgent && caller.AgentID != "" {
			member, err := h.useCase.Get(ctx, caller.AgentID)
			if err != nil {
				return "", err
			}
			projectRef = member.ProjectID
		}
	}
	if projectRef == "" {
		return "", ErrProjectRequired
	}
	resolved, err := h.useCase.ProjectIDOf(ctx, projectRef)
	if err != nil {
		if !reach.IncludesProject(projectRef) {
			return "", authorization.ErrOutsideReach
		}
		return "", err
	}
	if !reach.IncludesProject(resolved) {
		return "", authorization.ErrOutsideReach
	}
	return resolved, nil
}

// ListBoards lists the Project's Boards in the order they were opened.
func (h *Handler) ListBoards(ctx context.Context, request *connect.Request[agentv1.ListBoardsRequest]) (*connect.Response[agentv1.ListBoardsResponse], error) {
	reach, err := authorization.AgentReachFromContext(ctx)
	if err != nil {
		return nil, err
	}
	projectID, err := h.resolveBoardProject(ctx, request.Msg.GetProjectId(), reach)
	if err != nil {
		return nil, err
	}
	dtos, err := h.useCase.ListBoards(ctx, ListBoardsDto{ProjectID: projectID, IncludeClosed: request.Msg.GetIncludeClosed()})
	if err != nil {
		return nil, err
	}
	boards := make([]*agentv1.Board, 0, len(dtos))
	for _, dto := range dtos {
		boards = append(boards, dto.ToProto())
	}
	return connect.NewResponse(&agentv1.ListBoardsResponse{Boards: boards}), nil
}

// OpenBoard opens a new Board in a Project (Developer only).
func (h *Handler) OpenBoard(ctx context.Context, request *connect.Request[agentv1.OpenBoardRequest]) (*connect.Response[agentv1.OpenBoardResponse], error) {
	projectRef := request.Msg.GetProjectId()
	if projectRef == "" {
		return nil, ErrProjectRequired
	}
	projectID, err := h.useCase.ProjectIDOf(ctx, projectRef)
	if err != nil {
		return nil, err
	}
	opened, err := h.useCase.OpenBoard(ctx, OpenBoardDto{ProjectID: projectID, Name: request.Msg.GetName()})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&agentv1.OpenBoardResponse{Board: opened.ToProto()}), nil
}

// CloseBoard closes a Board and stops every agent still alive or queued on it.
func (h *Handler) CloseBoard(ctx context.Context, request *connect.Request[agentv1.CloseBoardRequest]) (*connect.Response[agentv1.CloseBoardResponse], error) {
	reach, err := authorization.AgentReachFromContext(ctx)
	if err != nil {
		return nil, err
	}
	projectID, err := h.resolveBoardProject(ctx, request.Msg.GetProjectId(), reach)
	if err != nil {
		return nil, err
	}
	caller := authorization.CallerFromContext(ctx)
	result, err := h.useCase.CloseBoard(ctx, CloseBoardDto{
		ProjectID:     projectID,
		Name:          request.Msg.GetName(),
		BoardID:       request.Msg.GetBoardId(),
		Reach:         reach,
		CallerAgentID: caller.AgentID,
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&agentv1.CloseBoardResponse{StoppedAgentIds: result.StoppedAgentIDs}), nil
}
