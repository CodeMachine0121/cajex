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
	done, err := u.live.Accept()
	if err != nil {
		return ResumeProjectDto{}, err
	}
	defer done()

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
		entry, handled, err := u.resumeOne(ctx, domain)
		if err != nil {
			return ResumeProjectDto{}, err
		}
		if handled {
			result.Agents = append(result.Agents, entry)
		}
	}
	return result, nil
}

// resumeOne resumes one interrupted agent, or tells why it cannot be; handled is false for an agent that is left alone. It
// is a method of its own because it holds the agent exclusively while it works and lets go of it with defer.
func (u *AgentUseCase) resumeOne(ctx context.Context, domain *AgentDomain) (resumed ResumedAgentDto, handled bool, err error) {
	// An agent on no Board (started before Boards became flat) is neither resumed nor offered, like one whose Board is
	// closed.
	board, err := u.boards.Find(ctx, domain.BoardID())
	if errors.Is(err, ErrBoardClosed) {
		return ResumedAgentDto{}, false, nil
	}
	if err != nil {
		return ResumedAgentDto{}, false, err
	}
	before := domain.ToDto()
	before.BoardName = board.Name()
	if !domain.IsResumable() {
		return ResumedAgentDto{Agent: before, Outcome: ResumeOutcomeNotResumable, Reason: domain.NotResumableReason()}, true, nil
	}
	if !u.folders.Exists(domain.WorkingDirectory()) {
		return ResumedAgentDto{Agent: before, Outcome: ResumeOutcomeNotResumable, Reason: "its folder is gone"}, true, nil
	}

	admission, endClaim, err := u.live.ClaimResume(domain)
	switch {
	case errors.Is(err, errAlreadyLive):
		return ResumedAgentDto{}, false, nil
	case errors.Is(err, ErrDaemonStopping):
		return ResumedAgentDto{}, false, err
	case errors.Is(err, ErrAgentNotResumable):
		return ResumedAgentDto{Agent: before, Outcome: ResumeOutcomeNotResumable, Reason: domain.NotResumableReason()}, true, nil
	case err != nil:
		return ResumedAgentDto{Agent: before, Outcome: ResumeOutcomeFailed, Reason: err.Error()}, true, nil
	}
	defer endClaim()

	plan := boardPlanVo{projectID: domain.ProjectID(), boardID: domain.BoardID()}
	if admission == AdmissionQueue {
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
			return ResumedAgentDto{Agent: before, Outcome: ResumeOutcomeFailed, Reason: err.Error()}, true, nil
		case err != nil:
			return ResumedAgentDto{}, false, err
		}
		go u.startWaiting(queued.ProjectID)
		return ResumedAgentDto{Agent: queued, Outcome: ResumeOutcomeQueued}, true, nil
	}

	started, err := u.launch(ctx, domain, plan)
	if err != nil {
		u.live.Release(before.ProjectID)
		if errors.Is(err, ErrBoardClosed) {
			return ResumedAgentDto{}, false, nil
		}
		return ResumedAgentDto{Agent: before, Outcome: ResumeOutcomeFailed, Reason: err.Error()}, true, nil
	}
	return ResumedAgentDto{Agent: started, Outcome: ResumeOutcomeResumed}, true, nil
}
