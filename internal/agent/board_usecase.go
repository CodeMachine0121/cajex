package agent

import (
	"context"
	"log/slog"
)

// ListBoards lists the Project's Boards in the order they were opened; a Project may have none.
func (u *AgentUseCase) ListBoards(ctx context.Context, dto ListBoardsDto) ([]BoardDto, error) {
	if dto.ProjectID == "" {
		return nil, ErrProjectRequired
	}
	return u.boards.List(ctx, dto)
}

// OpenBoard opens a new Board in the Project; an invalid, blank, or already-taken name is refused without changing
// anything.
func (u *AgentUseCase) OpenBoard(ctx context.Context, dto OpenBoardDto) (BoardDto, error) {
	if dto.ProjectID == "" {
		return BoardDto{}, ErrProjectRequired
	}
	name, err := NewBoardNameVo(dto.Name)
	if err != nil {
		return BoardDto{}, err
	}
	board, err := u.boards.Open(ctx, dto.ProjectID, name)
	if err != nil {
		return BoardDto{}, err
	}
	return board.ToDto(), nil
}

// CloseBoard closes an open Board (by BoardID when set, else by Name) and stops every agent on it that has not ended
// (queued ones included) in parallel on a context detached from the caller. For an agent caller,
// the Board must have at least one agent and every agent ever on it must be in its Agent Subtree, or nothing changes.
// When the caller itself is on the Board, it is stopped last after closerStopDelay so this call is answered first.
func (u *AgentUseCase) CloseBoard(ctx context.Context, dto CloseBoardDto) (CloseBoardResultDto, error) {
	if dto.ProjectID == "" {
		return CloseBoardResultDto{}, ErrProjectRequired
	}
	board, members, err := u.boards.Close(ctx, dto)
	if err != nil {
		return CloseBoardResultDto{}, err
	}
	// A caller timeout must not leave a member running or queued on the closed Board.
	ctx = context.WithoutCancel(ctx)
	log := slog.With("board", board.Name())
	unended := members.Unended()
	stopped := u.stopTogether(ctx, unended.Except(dto.CallerAgentID).ToDtos(), func(agentID string, stopErr error) {
		log.Error("stop agent while closing board", "agent", agentID, "error", stopErr)
	})
	result := CloseBoardResultDto{StoppedAgentIDs: []string{}}
	for _, ended := range stopped {
		result.StoppedAgentIDs = append(result.StoppedAgentIDs, ended.ID)
	}
	if unended.Includes(dto.CallerAgentID) {
		result.StoppedAgentIDs = append(result.StoppedAgentIDs, dto.CallerAgentID)
		u.stopLast(ctx, dto.CallerAgentID, func(agentID string, stopErr error) {
			log.Error("stop board closer", "agent", agentID, "error", stopErr)
		})
	}
	return result, nil
}
