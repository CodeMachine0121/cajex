package agent

import (
	"context"
	"slices"
)

// FrozenProjectIDs lists the projects that are frozen right now, sorted.
func (u *AgentUseCase) FrozenProjectIDs() []string {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	return u.queue.FrozenProjectIDs()
}

// IsProjectFrozen reports whether the project is frozen right now.
func (u *AgentUseCase) IsProjectFrozen(projectID string) bool {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	return u.queue.IsFrozen(projectID)
}

// Freeze pauses every live agent of one project, or of every project that has agents, and keeps the project from
// admitting new agents until it is thawed. Freezing a project without agents only marks it.
func (u *AgentUseCase) Freeze(ctx context.Context, dto FreezeDto) (FreezeResultDto, error) {
	projectIDs, err := u.targetProjects(ctx, dto, func() []string { return u.queue.ProjectIDsWithAgents() })
	if err != nil {
		return FreezeResultDto{}, err
	}
	changed := []stagedRecord{}
	u.mutex.Lock()
	for _, projectID := range projectIDs {
		u.queue.Freeze(projectID)
		for _, live := range u.running {
			if live.domain.ProjectID() == projectID && !live.domain.IsExited() && !live.domain.IsFrozen() {
				_ = live.process.Signal(ProcessSignalPause)
				live.domain.MarkFrozen()
				live.screen.Freeze()
				changed = append(changed, u.records.stage(live.domain, false))
			}
		}
	}
	u.mutex.Unlock()
	// The programs are paused already, so a record that cannot be written is only logged.
	u.records.writeAll(ctx, changed, "record agent freeze state")
	return FreezeResultDto{ProjectIDs: projectIDs, AgentCount: len(changed)}, nil
}

// Thaw resumes the frozen agents of one project, or of every frozen project, and lets their Spawn Queues run.
func (u *AgentUseCase) Thaw(ctx context.Context, dto FreezeDto) (FreezeResultDto, error) {
	projectIDs, err := u.targetProjects(ctx, dto, func() []string { return u.queue.FrozenProjectIDs() })
	if err != nil {
		return FreezeResultDto{}, err
	}
	changed, thawed := []stagedRecord{}, []AgentDto{}
	u.mutex.Lock()
	for _, projectID := range projectIDs {
		u.queue.Thaw(projectID)
		for _, live := range u.running {
			if live.domain.ProjectID() == projectID && live.domain.IsFrozen() {
				_ = live.process.Signal(ProcessSignalResume)
				live.domain.MarkThawed()
				live.screen.Thaw()
				changed = append(changed, u.records.stage(live.domain, false))
				thawed = append(thawed, live.domain.ToDto())
			}
		}
	}
	listeners := slices.Clone(u.activityListeners)
	u.mutex.Unlock()
	// The programs run again already, so a record that cannot be written is only logged.
	u.records.writeAll(ctx, changed, "record agent freeze state")
	for _, projectID := range projectIDs {
		u.startWaiting(projectID)
	}
	for _, listener := range listeners {
		for _, dto := range thawed {
			listener.AgentThawed(ctx, dto)
		}
	}
	return FreezeResultDto{ProjectIDs: projectIDs, AgentCount: len(changed)}, nil
}

// targetProjects resolves what a freeze or thaw names: exactly one project (found through the project reader), or
// the projects allProjects lists, which is asked while the lock is held.
func (u *AgentUseCase) targetProjects(ctx context.Context, dto FreezeDto, allProjects func() []string) ([]string, error) {
	if (dto.ProjectReference != "") == dto.All {
		return nil, ErrFreezeTargetRequired
	}
	if dto.All {
		u.mutex.Lock()
		defer u.mutex.Unlock()
		return allProjects(), nil
	}
	projectID, err := u.ProjectIDOf(ctx, dto.ProjectReference)
	if err != nil {
		return nil, err
	}
	return []string{projectID}, nil
}
