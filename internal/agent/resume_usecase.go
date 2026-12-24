package agent

import (
	"context"
	"errors"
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
	u.live.mutex.Lock()
	if u.live.stopping {
		u.live.mutex.Unlock()
		return ResumeProjectDto{}, ErrDaemonStopping
	}
	u.live.inFlight.Add(1)
	u.live.mutex.Unlock()
	defer u.live.inFlight.Done()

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
	board, boardErr := u.boards.Find(ctx, domain.BoardID())
	if errors.Is(boardErr, ErrBoardClosed) {
		return ResumedAgentDto{}, false, nil
	}
	if boardErr != nil {
		return ResumedAgentDto{}, false, boardErr
	}
	boardName := board.Name()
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

	u.live.mutex.Lock()
	if u.live.stopping {
		u.live.mutex.Unlock()
		return ResumedAgentDto{}, false, ErrDaemonStopping
	}
	_, isRunning := u.live.running[id]
	_, isResuming := u.live.resuming[id]
	if isRunning || u.live.isStartingLocked(id) || u.live.queue.Position(projectID, id) > 0 || isResuming {
		u.live.mutex.Unlock()
		return ResumedAgentDto{}, false, nil
	}
	admission, err := u.live.queue.Admit(projectID, true)
	if err != nil {
		u.live.mutex.Unlock()
		return ResumedAgentDto{Agent: beforeDto, Outcome: ResumeOutcomeFailed, Reason: err.Error()}, true, nil
	}
	if err := domain.Resume(); err != nil {
		if admission == AdmissionStart {
			u.live.queue.Release(projectID)
		}
		u.live.mutex.Unlock()
		return ResumedAgentDto{Agent: beforeDto, Outcome: ResumeOutcomeNotResumable, Reason: domain.NotResumableReason()}, true, nil
	}
	u.live.resuming[id] = struct{}{}
	defer func() {
		u.live.mutex.Lock()
		delete(u.live.resuming, id)
		u.live.mutex.Unlock()
	}()

	plan := boardPlanVo{projectID: projectID, boardID: domain.BoardID()}
	if admission == AdmissionQueue {
		u.live.mutex.Unlock()
		queued := AgentDto{}
		err := u.boards.Hold(ctx, plan, func(commit func() (BoardDomain, error)) (err error) {
			queued, err = u.waitInLine(ctx, domain, commit)
			return err
		})
		unrecorded := unrecordedError{}
		switch {
		case errors.Is(err, ErrBoardClosed):
			return ResumedAgentDto{}, false, nil
		case errors.As(err, &unrecorded):
			return ResumedAgentDto{Agent: beforeDto, Outcome: ResumeOutcomeFailed, Reason: err.Error()}, true, nil
		case err != nil:
			return ResumedAgentDto{}, false, err
		}
		go u.startWaiting(projectID)
		return ResumedAgentDto{Agent: queued, Outcome: ResumeOutcomeQueued}, true, nil
	}
	u.live.mutex.Unlock()

	started, err := u.launch(ctx, domain, plan)
	if err != nil {
		u.live.mutex.Lock()
		u.live.queue.Release(projectID)
		u.live.mutex.Unlock()
		if errors.Is(err, ErrBoardClosed) {
			return ResumedAgentDto{}, false, nil
		}
		return ResumedAgentDto{Agent: beforeDto, Outcome: ResumeOutcomeFailed, Reason: err.Error()}, true, nil
	}
	return ResumedAgentDto{Agent: started, Outcome: ResumeOutcomeResumed}, true, nil
}
