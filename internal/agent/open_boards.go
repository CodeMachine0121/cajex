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

// openBoards opens and closes Boards one at a time, so that a Board an agent is about to join cannot close unnoticed. Its
// mutex is always taken before the one that guards the live agents.
type openBoards struct {
	mutex      sync.Mutex
	repository IBoardRepository
	agents     IAgentRepository
}

func newOpenBoards(repository IBoardRepository, agents IAgentRepository) *openBoards {
	return &openBoards{repository: repository, agents: agents}
}

// boardPlanVo is the Board an in-flight start intends to join: an open one by its identifier, or one to open by its name.
type boardPlanVo struct {
	projectID string
	boardID   string
	name      BoardNameVo
}

// List lists the Project's Boards in the order they were opened.
func (b *openBoards) List(ctx context.Context, dto ListBoardsDto) ([]BoardDto, error) {
	list := b.repository.ListOpenByProject
	if dto.IncludeClosed {
		list = b.repository.ListByProject
	}
	records, err := list(ctx, dto.ProjectID)
	if err != nil {
		return nil, err
	}
	dtos := make([]BoardDto, 0, len(records))
	for index := range records {
		dtos = append(dtos, records[index].ToDto())
	}
	return dtos, nil
}

// Open opens a new Board; a name another open Board has is refused with ErrBoardNameTaken.
func (b *openBoards) Open(ctx context.Context, projectID string, name BoardNameVo) (BoardDomain, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	_, err := b.repository.FindOpenByKey(ctx, projectID, name.Key())
	switch {
	case err == nil:
		return BoardDomain{}, ErrBoardNameTaken
	case !errors.Is(err, ErrBoardNotFound):
		return BoardDomain{}, err
	}
	return b.createLocked(ctx, projectID, name)
}

// Plan resolves the Board a start intends to join without opening one yet, so a start that fails or is refused never
// opens a Board. A parent whose Board is already closed is refused immediately with ErrBoardClosed; a Root Agent that
// names no Board, or a Sub-agent whose parent is on no Board, is refused with ErrBoardRequired.
func (b *openBoards) Plan(ctx context.Context, projectID, rawName, parentAgentID string) (boardPlanVo, error) {
	if strings.TrimSpace(rawName) == "" {
		if parentAgentID == "" {
			return boardPlanVo{}, ErrBoardRequired
		}
		b.mutex.Lock()
		defer b.mutex.Unlock()
		parent, err := b.agents.FindByID(ctx, parentAgentID)
		if err != nil {
			return boardPlanVo{}, err
		}
		if parent.BoardID == "" {
			return boardPlanVo{}, ErrBoardRequired
		}
		board, err := b.findOpenLocked(ctx, parent.BoardID)
		return boardPlanVo{projectID: projectID, boardID: board.ID()}, err
	}

	name, err := NewBoardNameVo(rawName)
	if err != nil {
		return boardPlanVo{}, err
	}
	b.mutex.Lock()
	defer b.mutex.Unlock()
	existing, err := b.repository.FindOpenByKey(ctx, projectID, name.Key())
	switch {
	case err == nil:
		return boardPlanVo{projectID: projectID, boardID: existing.ID}, nil
	case errors.Is(err, ErrBoardNotFound):
		return boardPlanVo{projectID: projectID, name: name}, nil
	default:
		return boardPlanVo{}, err
	}
}

// Find returns an open Board; ErrBoardClosed when it is closed or missing, or when boardID is empty.
func (b *openBoards) Find(ctx context.Context, boardID string) (BoardDomain, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.findOpenLocked(ctx, boardID)
}

// Hold keeps every Board as it is while use runs, so a Board either closes before (and commit refuses with
// ErrBoardClosed) or its closing sees whatever use did. use calls commit once it needs the planned Board, which is
// verified or opened then; a Board opened for a use that fails is removed again.
func (b *openBoards) Hold(ctx context.Context, plan boardPlanVo, use func(commit func() (BoardDomain, error)) error) error {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	openedID := ""
	err := use(func() (BoardDomain, error) {
		if plan.boardID != "" {
			return b.findOpenLocked(ctx, plan.boardID)
		}
		existing, err := b.repository.FindOpenByKey(ctx, plan.projectID, plan.name.Key())
		if err == nil {
			return existing.ToDomain(), nil
		}
		if !errors.Is(err, ErrBoardNotFound) {
			return BoardDomain{}, err
		}
		opened, err := b.createLocked(ctx, plan.projectID, plan.name)
		openedID = opened.ID()
		return opened, err
	})
	if err != nil && openedID != "" {
		if deleteErr := b.repository.Delete(context.WithoutCancel(ctx), openedID); deleteErr != nil {
			slog.Error("remove board after failed start", "board", openedID, "error", deleteErr)
		}
	}
	return err
}

// Close closes an open Board (by BoardID when set, else by Name) and returns it with the agents ever on it. For an agent
// caller, the Board must have at least one agent and every one of them must be in its reach, or nothing changes.
func (b *openBoards) Close(ctx context.Context, dto CloseBoardDto) (BoardDomain, RecordedAgentsDomain, error) {
	find := func() (BoardDomain, error) {
		board, err := b.findOpenLocked(ctx, dto.BoardID)
		if errors.Is(err, ErrBoardClosed) || (err == nil && board.ProjectID() != dto.ProjectID) {
			return BoardDomain{}, ErrBoardNotFound
		}
		return board, err
	}
	if dto.BoardID == "" {
		name, err := NewBoardNameVo(dto.Name)
		if err != nil {
			return BoardDomain{}, RecordedAgentsDomain{}, err
		}
		find = func() (BoardDomain, error) {
			record, err := b.repository.FindOpenByKey(ctx, dto.ProjectID, name.Key())
			if err != nil {
				return BoardDomain{}, err
			}
			return record.ToDomain(), nil
		}
	}

	b.mutex.Lock()
	defer b.mutex.Unlock()
	board, err := find()
	if err != nil {
		return BoardDomain{}, RecordedAgentsDomain{}, err
	}
	agents, err := b.agents.FindAll(ctx, dto.ProjectID)
	if err != nil {
		return BoardDomain{}, RecordedAgentsDomain{}, err
	}
	// An agent may not close an empty Board either (only the Developer reaches everything).
	members := NewRecordedAgentsDomain(agents).OnBoard(board.ID())
	if !members.AreWithin(dto.Reach) {
		return BoardDomain{}, RecordedAgentsDomain{}, authorization.ErrOutsideReach
	}
	board.Close(time.Now())
	closed := board.ToEntity()
	return board, members, b.repository.Update(ctx, &closed)
}

// AttachNames fills BoardName on every agent from one query, and clears Resumable for any agent whose Board is closed or
// that is on no Board (an agent started before Boards became flat: kept in the record, never shown on a Board and never
// resumed).
func (b *openBoards) AttachNames(ctx context.Context, dtos []AgentDto) error {
	ids := []string{}
	for index := range dtos {
		if dtos[index].BoardID == "" {
			dtos[index].Resumable = false
			continue
		}
		if !slices.Contains(ids, dtos[index].BoardID) {
			ids = append(ids, dtos[index].BoardID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	records, err := b.repository.FindByIDs(ctx, ids)
	if err != nil {
		return err
	}
	boardsByID := make(map[string]BoardDomain, len(records))
	for index := range records {
		boardsByID[records[index].ID] = records[index].ToDomain()
	}
	for index := range dtos {
		if dtos[index].BoardID != "" {
			board, found := boardsByID[dtos[index].BoardID]
			dtos[index].BoardName = board.Name()
			if !found || board.IsClosed() {
				dtos[index].Resumable = false
			}
		}
	}
	return nil
}

// findOpenLocked looks up a Board by id and returns ErrBoardClosed when it is closed or missing, or when there is no id,
// as for an agent started before Boards became flat. The caller holds the mutex.
func (b *openBoards) findOpenLocked(ctx context.Context, boardID string) (BoardDomain, error) {
	if boardID == "" {
		return BoardDomain{}, ErrBoardClosed
	}
	records, err := b.repository.FindByIDs(ctx, []string{boardID})
	if err != nil {
		return BoardDomain{}, err
	}
	for index := range records {
		if board := records[index].ToDomain(); board.ID() == boardID && !board.IsClosed() {
			return board, nil
		}
	}
	return BoardDomain{}, ErrBoardClosed
}

// createLocked creates and records a new Board. The caller holds the mutex.
func (b *openBoards) createLocked(ctx context.Context, projectID string, name BoardNameVo) (BoardDomain, error) {
	board, err := NewBoardDomain(projectID, name, time.Now())
	if err != nil {
		return BoardDomain{}, err
	}
	record := board.ToEntity()
	if err := b.repository.Create(ctx, &record); err != nil {
		return BoardDomain{}, err
	}
	return board, nil
}
