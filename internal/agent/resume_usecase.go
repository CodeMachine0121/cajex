package agent

import (
	"context"
	"errors"
	"log/slog"
	"slices"
)

// ResumeProject resumes every Resumable Agent of an open Project in parent-first order (lower Spawn Depth first, then
// oldest first). Agents beyond the Concurrency Cap wait in the Spawn Queue and continue their conversations once a
// place frees. Interrupted agents that cannot be resumed (non-resumable program, no recorded conversation, or missing
// folder) are skipped and reported with the reason; running, frozen, waiting, Developer-stopped and naturally ended
// agents are left alone. Concurrent calls resume each agent at most once.
func (u *AgentUseCase) ResumeProject(ctx context.Context, projectReference string) (ResumeProjectDto, error) {
	if projectReference == "" {
		return ResumeProjectDto{}, ErrProjectRequired
	}
	u.mutex.Lock()
	if u.stopping {
		u.mutex.Unlock()
		return ResumeProjectDto{}, ErrDaemonStopping
	}
	u.inFlight.Add(1)
	u.mutex.Unlock()
	defer u.inFlight.Done()

	owner, err := u.projects.Get(ctx, projectReference)
	if err != nil {
		return ResumeProjectDto{}, err
	}
	if !owner.IsOpen {
		return ResumeProjectDto{}, ErrProjectNotOpen.Reworded("the project is not open")
	}

	records, err := u.repository.FindAll(ctx, owner.ProjectID)
	if err != nil {
		return ResumeProjectDto{}, err
	}
	candidates := make([]*AgentDomain, 0, len(records))
	for _, record := range records {
		domain := record.ToDomain()
		if domain.IsInterrupted() {
			candidates = append(candidates, domain)
		}
	}
	slices.SortFunc(candidates, func(a, b *AgentDomain) int { return a.CompareResumeOrder(b) })

	result := ResumeProjectDto{Agents: []ResumedAgentDto{}}
	for _, domain := range candidates {
		entry, handled, err := u.resumeOne(ctx, owner.ProjectID, domain)
		if err != nil {
			return ResumeProjectDto{}, err
		}
		if handled {
			result.Agents = append(result.Agents, entry)
		}
	}
	return result, nil
}

func (u *AgentUseCase) resumeOne(ctx context.Context, projectID string, domain *AgentDomain) (ResumedAgentDto, bool, error) {
	// An agent on no Board (started before Boards became flat) is neither resumed nor offered, like one whose Board is
	// closed.
	if domain.BoardID() == "" {
		return ResumedAgentDto{}, false, nil
	}
	u.boardMutex.Lock()
	board, boardErr := u.findOpenBoardLocked(ctx, domain.BoardID())
	u.boardMutex.Unlock()
	if errors.Is(boardErr, ErrBoardClosed) {
		return ResumedAgentDto{}, false, nil
	}
	if boardErr != nil {
		return ResumedAgentDto{}, false, boardErr
	}
	boardName := board.Name
	if !domain.IsResumable() {
		notResumable := domain.ToDto()
		notResumable.BoardName = boardName
		return ResumedAgentDto{
			Agent:   notResumable,
			Outcome: ResumeOutcomeNotResumable,
			Reason:  domain.NotResumableReason(),
		}, true, nil
	}
	if !u.folders.Exists(domain.WorkingDirectory()) {
		gone := domain.ToDto()
		gone.BoardName = boardName
		return ResumedAgentDto{
			Agent:   gone,
			Outcome: ResumeOutcomeNotResumable,
			Reason:  "its folder is gone",
		}, true, nil
	}

	id := domain.ID()
	beforeDto := domain.ToDto()
	beforeDto.BoardName = boardName

	u.mutex.Lock()
	if u.stopping {
		u.mutex.Unlock()
		return ResumedAgentDto{}, false, ErrDaemonStopping
	}
	_, isRunning := u.running[id]
	_, isResuming := u.resuming[id]
	if isRunning || u.isStartingLocked(id) || u.queue.Position(projectID, id) > 0 || isResuming {
		u.mutex.Unlock()
		return ResumedAgentDto{}, false, nil
	}
	admission, err := u.queue.Admit(projectID, true)
	if err != nil {
		u.mutex.Unlock()
		return ResumedAgentDto{Agent: beforeDto, Outcome: ResumeOutcomeFailed, Reason: err.Error()}, true, nil
	}
	if err := domain.Resume(); err != nil {
		if admission == AdmissionStart {
			u.queue.Release(projectID)
		}
		u.mutex.Unlock()
		return ResumedAgentDto{Agent: beforeDto, Outcome: ResumeOutcomeNotResumable, Reason: domain.NotResumableReason()}, true, nil
	}
	u.resuming[id] = struct{}{}
	defer func() {
		u.mutex.Lock()
		delete(u.resuming, id)
		u.mutex.Unlock()
	}()

	if admission == AdmissionQueue {
		u.mutex.Unlock()
		u.boardMutex.Lock()
		if domain.BoardID() != "" {
			if _, boardErr := u.findOpenBoardLocked(ctx, domain.BoardID()); errors.Is(boardErr, ErrBoardClosed) {
				u.boardMutex.Unlock()
				return ResumedAgentDto{}, false, nil
			} else if boardErr != nil {
				u.boardMutex.Unlock()
				return ResumedAgentDto{}, false, boardErr
			}
		}
		u.mutex.Lock()
		if u.stopping {
			u.mutex.Unlock()
			u.boardMutex.Unlock()
			return ResumedAgentDto{}, false, ErrDaemonStopping
		}
		domain.MarkQueued(u.nextQueuedAtLocked())
		position := u.queue.Enqueue(projectID, domain)
		queued := domain.ToDto()
		queued.QueuePosition = position
		queued.BoardName = boardName
		staged := u.records.stage(domain, false)
		u.mutex.Unlock()

		writeErr := u.records.write(ctx, staged)
		u.boardMutex.Unlock()
		if writeErr != nil {
			u.mutex.Lock()
			removed := u.queue.Remove(projectID, id)
			u.mutex.Unlock()
			if removed {
				return ResumedAgentDto{Agent: beforeDto, Outcome: ResumeOutcomeFailed, Reason: writeErr.Error()}, true, nil
			}
			slog.Error("record queued resumed agent", "agent", id, "error", writeErr)
		}
		go u.startWaiting(projectID)
		return ResumedAgentDto{Agent: queued, Outcome: ResumeOutcomeQueued}, true, nil
	}
	u.mutex.Unlock()

	started, err := u.launch(ctx, domain, false, boardPlanVo{boardID: domain.BoardID()})
	if err != nil {
		u.mutex.Lock()
		u.queue.Release(projectID)
		u.mutex.Unlock()
		if errors.Is(err, ErrBoardClosed) {
			return ResumedAgentDto{}, false, nil
		}
		return ResumedAgentDto{Agent: beforeDto, Outcome: ResumeOutcomeFailed, Reason: err.Error()}, true, nil
	}
	return ResumedAgentDto{Agent: started, Outcome: ResumeOutcomeResumed}, true, nil
}
