package agent

import (
	"context"
	"log/slog"
	"sync"
	"time"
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
	unended := members.Unended()
	callerOnBoard := unended.Includes(dto.CallerAgentID)
	otherToStop := []string{}
	for _, other := range unended.Except(dto.CallerAgentID).ToDtos() {
		otherToStop = append(otherToStop, other.ID)
	}

	// Every stop runs to completion on a detached context and in parallel so a caller timeout or a stubborn agent
	// never leaves another member running or queued on the closed Board.
	stopCtx := context.WithoutCancel(ctx)
	stoppedFlags := make([]bool, len(otherToStop))
	var group sync.WaitGroup
	for index, agentID := range otherToStop {
		group.Go(func() {
			if _, stopErr := u.Stop(stopCtx, agentID); stopErr != nil {
				slog.Error("stop agent while closing board", "board", board.Name(), "agent", agentID, "error", stopErr)
				return
			}
			stoppedFlags[index] = true
		})
	}
	group.Wait()

	stoppedIDs := make([]string, 0, len(otherToStop)+1)
	for index, agentID := range otherToStop {
		if stoppedFlags[index] {
			stoppedIDs = append(stoppedIDs, agentID)
		}
	}
	if callerOnBoard {
		stoppedIDs = append(stoppedIDs, dto.CallerAgentID)
		delay := u.closerStopDelay
		callerID := dto.CallerAgentID
		go func() {
			time.Sleep(delay)
			if _, stopErr := u.Stop(context.Background(), callerID); stopErr != nil {
				slog.Error("stop board closer", "board", board.Name(), "agent", callerID, "error", stopErr)
			}
		}()
	}
	return CloseBoardResultDto{StoppedAgentIDs: stoppedIDs}, nil
}
