package agent

import "context"

// FrozenProjectIDs lists the projects that are frozen right now, sorted.
func (u *AgentUseCase) FrozenProjectIDs() []string {
	return u.live.FrozenProjectIDs()
}

// IsProjectFrozen reports whether the project is frozen right now.
func (u *AgentUseCase) IsProjectFrozen(projectID string) bool {
	return u.live.IsFrozen(projectID)
}

// Freeze pauses every live agent of one project, or of every project that has agents, and keeps the project from
// admitting new agents until it is thawed. Freezing a project without agents only marks it.
func (u *AgentUseCase) Freeze(ctx context.Context, dto FreezeDto) (FreezeResultDto, error) {
	projectIDs, err := u.targetProjects(ctx, dto, u.live.ProjectIDsWithAgents)
	if err != nil {
		return FreezeResultDto{}, err
	}
	return FreezeResultDto{ProjectIDs: projectIDs, AgentCount: u.live.Freeze(ctx, projectIDs)}, nil
}

// Thaw resumes the frozen agents of one project, or of every frozen project, and lets their Spawn Queues run.
func (u *AgentUseCase) Thaw(ctx context.Context, dto FreezeDto) (FreezeResultDto, error) {
	projectIDs, err := u.targetProjects(ctx, dto, u.live.FrozenProjectIDs)
	if err != nil {
		return FreezeResultDto{}, err
	}
	thawed := u.live.Thaw(ctx, projectIDs)
	for _, projectID := range projectIDs {
		u.startWaiting(projectID)
	}
	u.listeners.Thawed(ctx, thawed)
	return FreezeResultDto{ProjectIDs: projectIDs, AgentCount: len(thawed)}, nil
}

// targetProjects resolves what a freeze or thaw names: exactly one project (found through the project reader), or
// those allProjects lists.
func (u *AgentUseCase) targetProjects(ctx context.Context, dto FreezeDto, allProjects func() []string) ([]string, error) {
	if (dto.ProjectReference != "") == dto.AllProjects {
		return nil, ErrFreezeTargetRequired
	}
	if dto.AllProjects {
		return allProjects(), nil
	}
	projectID, err := u.ProjectIDOf(ctx, dto.ProjectReference)
	if err != nil {
		return nil, err
	}
	return []string{projectID}, nil
}
