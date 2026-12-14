package agent

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/CodeMachine0121/cajex/internal/authorization"
)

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

// CloseBoard closes an open Board and stops every agent on it that has not ended (queued ones included). Main cannot
// be closed. For an agent caller, every agent ever on the Board must be in its Agent Subtree, or nothing changes. When
// the caller itself is on the Board, it is stopped last after closerStopDelay so this call is answered first.
func (u *AgentUseCase) CloseBoard(ctx context.Context, dto CloseBoardDto) (CloseBoardResultDto, error) {
	if dto.ProjectID == "" {
		return CloseBoardResultDto{}, ErrProjectRequired
	}
	name, err := NewBoardNameVo(dto.Name)
	if err != nil {
		return CloseBoardResultDto{}, err
	}
	if name.IsMain() {
		return CloseBoardResultDto{}, ErrMainBoardNotClosable
	}

	u.boardMutex.Lock()
	record, err := u.boards.FindOpenByKey(ctx, dto.ProjectID, name.Key())
	if err != nil {
		u.boardMutex.Unlock()
		return CloseBoardResultDto{}, err
	}
	agents, err := u.repository.FindAll(ctx, dto.ProjectID)
	if err != nil {
		u.boardMutex.Unlock()
		return CloseBoardResultDto{}, err
	}
	otherToStop := []string{}
	callerOnBoard := false
	for index := range agents {
		member := agents[index]
		if member.BoardID != record.ID {
			continue
		}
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

	stoppedIDs := make([]string, 0, len(otherToStop)+1)
	for _, agentID := range otherToStop {
		if _, err := u.Stop(ctx, agentID); err != nil {
			slog.Error("stop agent while closing board", "board", record.Name, "agent", agentID, "error", err)
			continue
		}
		stoppedIDs = append(stoppedIDs, agentID)
	}
	if callerOnBoard {
		stoppedIDs = append(stoppedIDs, dto.CallerAgentID)
		delay := u.closerStopDelay
		callerID := dto.CallerAgentID
		go func() {
			time.Sleep(delay)
			if _, err := u.Stop(context.Background(), callerID); err != nil {
				slog.Error("stop board closer", "board", record.Name, "agent", callerID, "error", err)
			}
		}()
	}
	return CloseBoardResultDto{StoppedAgentIDs: stoppedIDs}, nil
}

// resolveBoard picks or opens the Board for a new agent. Non-blank names join an open Board (case-insensitively) or
// open a new one; "main" picks Main. Blank names inherit the parent agent's Board, or Main for a Root Agent.
func (u *AgentUseCase) resolveBoard(ctx context.Context, projectID, rawName, parentAgentID string) (string, string, error) {
	if strings.TrimSpace(rawName) == "" {
		if parentAgentID == "" {
			return "", MainBoardName, nil
		}
		parent, err := u.repository.FindByID(ctx, parentAgentID)
		if err != nil {
			return "", "", err
		}
		if parent.BoardID == "" {
			return "", MainBoardName, nil
		}
		names, err := u.boardNamesByID(ctx, []string{parent.BoardID})
		if err != nil {
			return "", "", err
		}
		return parent.BoardID, names[parent.BoardID], nil
	}
	name, err := NewBoardNameVo(rawName)
	if err != nil {
		return "", "", err
	}
	if name.IsMain() {
		return "", MainBoardName, nil
	}
	u.boardMutex.Lock()
	defer u.boardMutex.Unlock()

	existing, err := u.boards.FindOpenByKey(ctx, projectID, name.Key())
	switch {
	case err == nil:
		return existing.ID, existing.Name, nil
	case !errors.Is(err, ErrBoardNotFound):
		return "", "", err
	}
	created, err := u.createBoardLocked(ctx, projectID, name)
	if err != nil {
		return "", "", err
	}
	return created.ID, created.Name, nil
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

// attachBoardNames fills BoardName on every AgentDto from one FindByIDs query (none when all agents are on Main).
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
	names, err := u.boardNamesByID(ctx, ids)
	if err != nil {
		return err
	}
	for index := range dtos {
		if dtos[index].BoardID != "" {
			dtos[index].BoardName = names[dtos[index].BoardID]
		}
	}
	return nil
}

func (u *AgentUseCase) boardNamesByID(ctx context.Context, ids []string) (map[string]string, error) {
	records, err := u.boards.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(records))
	for index := range records {
		names[records[index].ID] = records[index].Name
	}
	return names, nil
}
