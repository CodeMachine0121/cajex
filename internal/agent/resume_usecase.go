package agent

import "context"

// Resume relaunches a Resumable Agent into its remembered Program Session as the same agent record. Refused when the
// Daemon is stopping, the agent is not resumable (including already running/starting/resuming), its Project is closed,
// its folder no longer exists, or its Project is frozen or at its Concurrency Cap. A refused or failed resume leaves
// the stored record resumable.
func (u *AgentUseCase) Resume(ctx context.Context, id string) (AgentDto, error) {
	u.mutex.Lock()
	if u.stopping {
		u.mutex.Unlock()
		return AgentDto{}, ErrDaemonStopping
	}
	u.inFlight.Add(1)
	u.mutex.Unlock()
	defer u.inFlight.Done()

	record, err := u.repository.FindByID(ctx, id)
	if err != nil {
		return AgentDto{}, err
	}
	domain := record.ToDomain()

	u.mutex.Lock()
	_, isRunning := u.running[id]
	_, isResuming := u.resuming[id]
	if isRunning || u.isStartingLocked(id) || isResuming {
		u.mutex.Unlock()
		return AgentDto{}, domain.notResumableError()
	}
	if err := domain.Resume(); err != nil {
		u.mutex.Unlock()
		return AgentDto{}, err
	}
	u.resuming[id] = struct{}{}
	u.mutex.Unlock()
	defer func() {
		u.mutex.Lock()
		delete(u.resuming, id)
		u.mutex.Unlock()
	}()

	owner, err := u.projects.Get(ctx, domain.ProjectID())
	if err != nil {
		return AgentDto{}, err
	}
	if !owner.IsOpen {
		return AgentDto{}, ErrProjectNotOpen.Reworded("the project is not open")
	}
	if !u.folders.Exists(domain.WorkingDirectory()) {
		return AgentDto{}, ErrAgentFolderGone
	}

	u.mutex.Lock()
	if err := u.queue.AdmitUnlessFull(domain.ProjectID()); err != nil {
		u.mutex.Unlock()
		return AgentDto{}, err
	}
	u.mutex.Unlock()

	started, err := u.launch(ctx, domain, false)
	if err != nil {
		u.mutex.Lock()
		u.queue.Release(domain.ProjectID())
		u.mutex.Unlock()
		return AgentDto{}, err
	}
	return started, nil
}
