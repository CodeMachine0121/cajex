package agent

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// boardPlanVo captures the Board an in-flight Start intends to join so the Board is verified open (or created) only
// when the agent commits under boardMutex.
type boardPlanVo struct {
	boardID         string
	boardName       string
	name            BoardNameVo
	createIfMissing bool
}

// ListBoards lists the Project's Boards: Main first, then persisted Boards in the order they were opened.
func (u *AgentUseCase) ListBoards(ctx context.Context, dto ListBoardsDto) ([]BoardDto, error) {
	if dto.ProjectID == "" {
		return nil, ErrProjectRequired
	}
	records, err := u.boards.ListByProject(ctx, dto.ProjectID, dto.IncludeClosed)
	if err != nil {
		return nil, err
	}
	result := make([]BoardDto, 0, len(records)+1)
	result = append(result, NewMainBoardDomain(dto.ProjectID).ToDto())
	for index := range records {
		result = append(result, records[index].ToDto())
	}
	return result, nil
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
	if name.IsMain() {
		return BoardDto{}, ErrBoardNameTaken
	}

	u.boardMutex.Lock()
	defer u.boardMutex.Unlock()

	_, err = u.boards.FindOpenByKey(ctx, dto.ProjectID, name.Key())
	switch {
	case err == nil:
		return BoardDto{}, ErrBoardNameTaken
	case !errors.Is(err, ErrBoardNotFound):
		return BoardDto{}, err
	}
	return u.createBoardLocked(ctx, dto.ProjectID, name)
}

// CloseBoard closes an open Board (by BoardID when set, else by Name) and stops every agent on it that has not ended
// (queued ones included) in parallel on a context detached from the caller. Main cannot be closed. For an agent caller,
// the Board must have at least one agent and every agent ever on it must be in its Agent Subtree, or nothing changes.
// When the caller itself is on the Board, it is stopped last after closerStopDelay so this call is answered first.
func (u *AgentUseCase) CloseBoard(ctx context.Context, dto CloseBoardDto) (CloseBoardResultDto, error) {
	if dto.ProjectID == "" {
		return CloseBoardResultDto{}, ErrProjectRequired
	}
	var targetName BoardNameVo
	if dto.BoardID == "" {
		var err error
		targetName, err = NewBoardNameVo(dto.Name)
		if err != nil {
			return CloseBoardResultDto{}, err
		}
		if targetName.IsMain() {
			return CloseBoardResultDto{}, ErrMainBoardNotClosable
		}
	}

	u.boardMutex.Lock()
	var record *Board
	var err error
	if dto.BoardID != "" {
		record, err = u.findOpenBoardLocked(ctx, dto.BoardID)
		if errors.Is(err, ErrBoardClosed) || (err == nil && record.ProjectID != dto.ProjectID) {
			u.boardMutex.Unlock()
			return CloseBoardResultDto{}, ErrBoardNotFound
		}
		if err != nil {
			u.boardMutex.Unlock()
			return CloseBoardResultDto{}, err
		}
	} else {
		record, err = u.boards.FindOpenByKey(ctx, dto.ProjectID, targetName.Key())
		if err != nil {
			u.boardMutex.Unlock()
			return CloseBoardResultDto{}, err
		}
	}

	agents, err := u.repository.FindAll(ctx, dto.ProjectID)
	if err != nil {
		u.boardMutex.Unlock()
		return CloseBoardResultDto{}, err
	}
	memberCount := 0
	otherToStop := []string{}
	callerOnBoard := false
	for index := range agents {
		member := agents[index]
		if member.BoardID != record.ID {
			continue
		}
		memberCount++
		if !dto.Reach.IncludesAgent(member.ID) {
			u.boardMutex.Unlock()
			return CloseBoardResultDto{}, authorization.ErrOutsideReach
		}
		if AgentStatus(member.Status) == AgentStatusExited {
			continue
		}
		if dto.CallerAgentID != "" && member.ID == dto.CallerAgentID {
			callerOnBoard = true
		} else {
			otherToStop = append(otherToStop, member.ID)
		}
	}
	// An agent may not close an empty Board (only the Developer reaches everything).
	if memberCount == 0 && !dto.Reach.IncludesAgent("") {
		u.boardMutex.Unlock()
		return CloseBoardResultDto{}, authorization.ErrOutsideReach
	}

	board := record.ToDomain()
	if err := board.Close(time.Now()); err != nil {
		u.boardMutex.Unlock()
		return CloseBoardResultDto{}, err
	}
	closed := board.ToEntity()
	if err := u.boards.Update(ctx, &closed); err != nil {
		u.boardMutex.Unlock()
		return CloseBoardResultDto{}, err
	}
	u.boardMutex.Unlock()

	// Every stop runs to completion on a detached context and in parallel so a caller timeout or a stubborn agent
	// never leaves another member running or queued on the closed Board.
	stopCtx := context.WithoutCancel(ctx)
	stoppedFlags := make([]bool, len(otherToStop))
	var group sync.WaitGroup
	for index, agentID := range otherToStop {
		group.Go(func() {
			if _, stopErr := u.Stop(stopCtx, agentID); stopErr != nil {
				slog.Error("stop agent while closing board", "board", record.Name, "agent", agentID, "error", stopErr)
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
				slog.Error("stop board closer", "board", record.Name, "agent", callerID, "error", stopErr)
			}
		}()
	}
	return CloseBoardResultDto{StoppedAgentIDs: stoppedIDs}, nil
}

// planBoard validates and resolves the intended Board without creating a new Board yet, so a start that fails or is
// refused never opens a Board. A parent whose Board is already closed is refused immediately with ErrBoardClosed.
func (u *AgentUseCase) planBoard(ctx context.Context, projectID, rawName, parentAgentID string) (boardPlanVo, error) {
	if strings.TrimSpace(rawName) == "" {
		if parentAgentID == "" {
			return boardPlanVo{boardName: MainBoardName}, nil
		}
		u.boardMutex.Lock()
		defer u.boardMutex.Unlock()
		parent, err := u.repository.FindByID(ctx, parentAgentID)
		if err != nil {
			return boardPlanVo{}, err
		}
		if parent.BoardID == "" {
			return boardPlanVo{boardName: MainBoardName}, nil
		}
		board, err := u.findOpenBoardLocked(ctx, parent.BoardID)
		if err != nil {
			return boardPlanVo{}, err
		}
		return boardPlanVo{boardID: board.ID, boardName: board.Name}, nil
	}

	name, err := NewBoardNameVo(rawName)
	if err != nil {
		return boardPlanVo{}, err
	}
	if name.IsMain() {
		return boardPlanVo{boardName: MainBoardName}, nil
	}

	u.boardMutex.Lock()
	defer u.boardMutex.Unlock()
	existing, err := u.boards.FindOpenByKey(ctx, projectID, name.Key())
	switch {
	case err == nil:
		return boardPlanVo{boardID: existing.ID, boardName: existing.Name}, nil
	case errors.Is(err, ErrBoardNotFound):
		return boardPlanVo{name: name, createIfMissing: true}, nil
	default:
		return boardPlanVo{}, err
	}
}

// commitBoardLocked verifies that a planned Board is still open (refusing with ErrBoardClosed if it was closed while
// the agent was starting), or creates a new Board if the plan named one that did not exist. When a new Board is
// created, createdBoardID is its identifier so the caller can roll it back if the start fails before completing.
// Caller must hold u.boardMutex.
func (u *AgentUseCase) commitBoardLocked(ctx context.Context, projectID string, plan boardPlanVo) (boardID, boardName, createdBoardID string, err error) {
	if plan.boardID != "" {
		board, err := u.findOpenBoardLocked(ctx, plan.boardID)
		if err != nil {
			return "", "", "", err
		}
		return board.ID, board.Name, "", nil
	}
	if plan.createIfMissing {
		existing, err := u.boards.FindOpenByKey(ctx, projectID, plan.name.Key())
		switch {
		case err == nil:
			return existing.ID, existing.Name, "", nil
		case !errors.Is(err, ErrBoardNotFound):
			return "", "", "", err
		}
		created, err := u.createBoardLocked(ctx, projectID, plan.name)
		if err != nil {
			return "", "", "", err
		}
		return created.ID, created.Name, created.ID, nil
	}
	return "", MainBoardName, "", nil
}

// rollbackBoardLocked deletes a Board that commitBoardLocked just created when the accompanying Start fails or is
// refused before completing. Caller must hold u.boardMutex.
func (u *AgentUseCase) rollbackBoardLocked(ctx context.Context, boardID string) {
	if boardID == "" {
		return
	}
	if err := u.boards.Delete(context.WithoutCancel(ctx), boardID); err != nil {
		slog.Error("remove board after failed start", "board", boardID, "error", err)
	}
}

// findOpenBoardLocked looks up a Board by id and returns ErrBoardClosed when it is closed or missing. Caller must hold
// u.boardMutex.
func (u *AgentUseCase) findOpenBoardLocked(ctx context.Context, boardID string) (*Board, error) {
	records, err := u.boards.FindByIDs(ctx, []string{boardID})
	if err != nil {
		return nil, err
	}
	for index := range records {
		if records[index].ID == boardID {
			if records[index].ClosedAt != nil {
				return nil, ErrBoardClosed
			}
			return &records[index], nil
		}
	}
	return nil, ErrBoardClosed
}

// createBoardLocked creates and persists a new Board; caller must hold u.boardMutex.
func (u *AgentUseCase) createBoardLocked(ctx context.Context, projectID string, name BoardNameVo) (BoardDto, error) {
	board, err := NewBoardDomain(projectID, name, time.Now())
	if err != nil {
		return BoardDto{}, err
	}
	record := board.ToEntity()
	if err := u.boards.Create(ctx, &record); err != nil {
		return BoardDto{}, err
	}
	return board.ToDto(), nil
}

// attachBoardNames fills BoardName on every AgentDto from one FindByIDs query (none when all agents are on Main),
// and clears Resumable for any agent whose Board is closed.
func (u *AgentUseCase) attachBoardNames(ctx context.Context, dtos []AgentDto) error {
	ids := []string{}
	for index := range dtos {
		if dtos[index].BoardID == "" {
			dtos[index].BoardName = MainBoardName
			continue
		}
		if !slices.Contains(ids, dtos[index].BoardID) {
			ids = append(ids, dtos[index].BoardID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	records, err := u.boards.FindByIDs(ctx, ids)
	if err != nil {
		return err
	}
	boardsByID := make(map[string]Board, len(records))
	for index := range records {
		boardsByID[records[index].ID] = records[index]
	}
	for index := range dtos {
		if dtos[index].BoardID != "" {
			board, found := boardsByID[dtos[index].BoardID]
			dtos[index].BoardName = board.Name
			if !found || board.ClosedAt != nil {
				dtos[index].Resumable = false
			}
		}
	}
	return nil
}
