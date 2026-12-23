package worktree

import (
	"context"
	"crypto/rand"
	"slices"
	"sync"
	"time"
)

// RemovalPatience is how long a removal request waits for the Developer.
const RemovalPatience = 5 * time.Minute

// waitingRemoval is a removal request and where its answer goes; the channel holds one answer, so answering never waits.
type waitingRemoval struct {
	request RemovalRequestDto
	answer  chan error
}

// RemovalRequestUseCase removes worktrees for agents, each only after the Developer approved exactly that removal. The
// requests live in memory, as long as the agent's call that waits for them.
type RemovalRequestUseCase struct {
	worktrees *WorktreeUseCase
	agents    IAgentReader
	patience  time.Duration

	mutex   sync.Mutex
	waiting []waitingRemoval
	stopped bool
}

// NewRemovalRequestUseCase creates the use case; an unanswered request ends after patience.
func NewRemovalRequestUseCase(worktrees *WorktreeUseCase, agents IAgentReader, patience time.Duration) *RemovalRequestUseCase {
	return &RemovalRequestUseCase{worktrees: worktrees, agents: agents, patience: patience}
}

// Remove asks the Developer, waits for the answer and removes the worktree when it is approved. What would be refused
// anyway is refused without asking, and nothing is removed when the worktree would by then lose something else than
// the Developer saw.
func (u *RemovalRequestUseCase) Remove(ctx context.Context, dto AskRemovalDto) error {
	asked, loss, err := u.worktrees.PrepareRemoval(ctx, RemoveWorktreeDto{WorktreeID: dto.WorktreeID, Force: dto.Force})
	if err != nil {
		return err
	}
	asker, err := u.agents.Get(ctx, dto.AgentID)
	if err != nil {
		return err
	}
	removal := waitingRemoval{
		request: RemovalRequestDto{
			RequestID: rand.Text(), Worktree: asked, AgentID: asker.ID, AgentName: asker.Name, Loss: loss, RequestedAt: time.Now(),
		},
		answer: make(chan error, 1),
	}
	if err := u.enqueue(removal); err != nil {
		return err
	}
	if err := u.await(ctx, removal); err != nil {
		return err
	}
	// An approved removal is finished even when the agent goes away meanwhile, so no half of it is left behind.
	return u.worktrees.Remove(context.WithoutCancel(ctx), RemoveWorktreeDto{WorktreeID: dto.WorktreeID, Force: dto.Force, ApprovedLoss: &loss})
}

func (u *RemovalRequestUseCase) enqueue(removal waitingRemoval) error {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if u.stopped {
		return ErrRemovalDaemonStopping
	}
	if slices.ContainsFunc(u.waiting, func(other waitingRemoval) bool {
		return other.request.Worktree.WorktreeID == removal.request.Worktree.WorktreeID
	}) {
		return ErrRemovalAlreadyAsked
	}
	u.waiting = append(u.waiting, removal)
	return nil
}

// await returns nil once the Developer approved. A request that ends without an answer waits no longer; an answer given
// at that very moment counts.
func (u *RemovalRequestUseCase) await(ctx context.Context, removal waitingRemoval) error {
	patience := time.NewTimer(u.patience)
	defer patience.Stop()
	select {
	case answer := <-removal.answer:
		return answer
	case <-ctx.Done():
	case <-patience.C:
	}
	if _, withdrawn := u.take(removal.request.RequestID); !withdrawn {
		return <-removal.answer
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrRemovalUnanswered
}

// take ends the waiting of a request; false when it no longer waits.
func (u *RemovalRequestUseCase) take(requestID string) (waitingRemoval, bool) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	index := slices.IndexFunc(u.waiting, func(removal waitingRemoval) bool { return removal.request.RequestID == requestID })
	if index < 0 {
		return waitingRemoval{}, false
	}
	removal := u.waiting[index]
	u.waiting = slices.Delete(u.waiting, index, index+1)
	return removal, true
}

// Waiting lists the requests that wait for the Developer, oldest first.
func (u *RemovalRequestUseCase) Waiting() []RemovalRequestDto {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	requests := make([]RemovalRequestDto, 0, len(u.waiting))
	for _, removal := range u.waiting {
		requests = append(requests, removal.request)
	}
	return requests
}

// Answer gives the Developer's answer to a waiting request, or returns ErrRemovalRequestNotFound.
func (u *RemovalRequestUseCase) Answer(dto AnswerRemovalDto) error {
	removal, found := u.take(dto.RequestID)
	if !found {
		return ErrRemovalRequestNotFound
	}
	if dto.Approved {
		removal.answer <- nil
	} else {
		removal.answer <- ErrRemovalRefused
	}
	return nil
}

// Merge merges for an agent. The removal it may ask for comes after the merge and waits for the Developer, so the merge
// itself never does; like the Developer's, such a merge is refused up front while an agent works in the worktree.
func (u *RemovalRequestUseCase) Merge(ctx context.Context, agentID string, dto MergeWorktreeDto) (MergeResultDto, error) {
	remove := dto.Remove
	if remove {
		if err := u.worktrees.RefuseInUse(ctx, dto.WorktreeID); err != nil {
			return MergeResultDto{}, err
		}
	}
	dto.Remove = false
	result, err := u.worktrees.Merge(ctx, dto)
	if err != nil || !remove || result.Outcome != MergeOutcomeMerged {
		return result, err
	}
	if err := u.Remove(ctx, AskRemovalDto{WorktreeID: dto.WorktreeID, AgentID: agentID}); err != nil {
		return result, result.NotRemoved(err)
	}
	result.Removed = true
	return result, nil
}

// Stop ends every waiting request, and any later one, without removing anything.
func (u *RemovalRequestUseCase) Stop() {
	u.mutex.Lock()
	waiting := u.waiting
	u.waiting, u.stopped = nil, true
	u.mutex.Unlock()
	for _, removal := range waiting {
		removal.answer <- ErrRemovalDaemonStopping
	}
}
