package agent

import (
	"context"
	"log/slog"
)

// ProjectOpened starts any agents waiting in the project's Spawn Queue (project.IProjectOpenListener).
func (u *AgentUseCase) ProjectOpened(_ context.Context, projectID string) {
	go u.startWaiting(projectID)
}

// ProjectUnregistered forgets every agent record of a Project that has just been forgotten
// (project.IProjectUnregisterListener). Failures are only logged.
func (u *AgentUseCase) ProjectUnregistered(ctx context.Context, projectID string) {
	if err := u.repository.DeleteByProject(ctx, projectID); err != nil {
		slog.Error("forget the agents of an unregistered project", "project", projectID, "error", err)
	}
}

// CountActive counts the project's active agents (queued, starting, running or frozen), including any launches
// currently in flight before their record is written (project.IActiveAgentCounter).
func (u *AgentUseCase) CountActive(ctx context.Context, projectID string) (int, error) {
	records, err := u.repository.FindActive(ctx)
	if err != nil {
		return 0, err
	}
	stored := 0
	for index := range records {
		if records[index].ProjectID == projectID && records[index].ToDomain().IsActive() {
			stored++
		}
	}
	u.live.mutex.Lock()
	inMemory := u.live.queue.LiveOrWaitingCount(projectID)
	u.live.mutex.Unlock()
	return max(stored, inMemory), nil
}
