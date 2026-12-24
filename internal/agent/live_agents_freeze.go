package agent

import "context"

// FrozenProjectIDs lists the projects that are frozen right now, sorted.
func (l *liveAgents) FrozenProjectIDs() []string {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.queue.FrozenProjectIDs()
}

// ProjectIDsWithAgents lists the projects that have live or waiting agents, sorted.
func (l *liveAgents) ProjectIDsWithAgents() []string {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.queue.ProjectIDsWithAgents()
}

// IsFrozen reports whether the project is frozen right now.
func (l *liveAgents) IsFrozen(projectID string) bool {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.queue.IsFrozen(projectID)
}

// IsPaused reports whether the agent's program is paused right now.
func (l *liveAgents) IsPaused(live *runningAgent) bool {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return live.domain.IsFrozen()
}

// Freeze keeps the projects from admitting new agents, pauses their live ones and returns how many it paused.
func (l *liveAgents) Freeze(ctx context.Context, projectIDs []string) int {
	paused := []stagedRecord{}
	l.mutex.Lock()
	for _, projectID := range projectIDs {
		l.queue.Freeze(projectID)
		for _, live := range l.running {
			if live.domain.ProjectID() == projectID && !live.domain.IsExited() && !live.domain.IsFrozen() {
				live.Pause()
				paused = append(paused, l.records.stage(live.domain))
			}
		}
	}
	l.mutex.Unlock()
	// The programs are paused already, so a record that cannot be written is only logged.
	l.records.writeAll(ctx, paused, "record agent freeze state")
	return len(paused)
}

// Thaw lets the projects admit agents again, continues their paused agents and returns those.
func (l *liveAgents) Thaw(ctx context.Context, projectIDs []string) []AgentDto {
	continued, thawed := []stagedRecord{}, []AgentDto{}
	l.mutex.Lock()
	for _, projectID := range projectIDs {
		l.queue.Thaw(projectID)
		for _, live := range l.running {
			if live.domain.ProjectID() == projectID && live.domain.IsFrozen() {
				live.Continue()
				continued = append(continued, l.records.stage(live.domain))
				thawed = append(thawed, live.domain.ToDto())
			}
		}
	}
	l.mutex.Unlock()
	// The programs run again already, so a record that cannot be written is only logged.
	l.records.writeAll(ctx, continued, "record agent freeze state")
	return thawed
}
