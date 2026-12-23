package agent

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// ProjectIDOf resolves a project reference (identifier or name) through the project reader; an unknown one is
// project.ErrProjectNotFound.
func (u *AgentUseCase) ProjectIDOf(ctx context.Context, projectReference string) (string, error) {
	project, err := u.projects.Get(ctx, projectReference)
	if err != nil {
		return "", err
	}
	return project.ProjectID, nil
}

// List returns the agents oldest first, queued ones with their place in line; an empty projectID lists every project.
func (u *AgentUseCase) List(ctx context.Context, projectID string) ([]AgentDto, error) {
	records, err := u.repository.FindAll(ctx, projectID)
	if err != nil {
		return nil, err
	}
	dtos := make([]AgentDto, 0, len(records))
	for index := range records {
		dtos = append(dtos, u.withQueuePosition(records[index].ToDomain().ToDto()))
	}
	if err := u.attachBoardNames(ctx, dtos); err != nil {
		return nil, err
	}
	return dtos, nil
}

// HasProgramEnded reports whether the agent's program has ended while the agent is still live (its exit being
// recorded); an agent that is queued, running, frozen, unknown, or recorded as exited and gone from the live set has
// not — its record answers for it then.
func (u *AgentUseCase) HasProgramEnded(id string) bool {
	live, found := u.liveAgent(id)
	return found && !live.isProgramRunning()
}

func (u *AgentUseCase) withQueuePosition(dto AgentDto) AgentDto {
	if dto.Status == AgentStatusQueued {
		u.mutex.Lock()
		dto.QueuePosition = u.queue.Position(dto.ProjectID, dto.ID)
		u.mutex.Unlock()
	}
	return dto
}

// Get returns one agent or ErrAgentNotFound.
func (u *AgentUseCase) Get(ctx context.Context, id string) (AgentDto, error) {
	record, err := u.repository.FindByID(ctx, id)
	if err != nil {
		return AgentDto{}, err
	}
	dtos := []AgentDto{u.withQueuePosition(record.ToDomain().ToDto())}
	if err := u.attachBoardNames(ctx, dtos); err != nil {
		return AgentDto{}, err
	}
	return dtos[0], nil
}

// Watch returns the recent output and a watcher for what comes next. Watching one of the most recently ended agents
// replays its output and ends; for an agent that ended earlier, or before a restart, the replay is empty.
func (u *AgentUseCase) Watch(ctx context.Context, id string) ([]byte, *WatchDomain, error) {
	u.mutex.Lock()
	live, isLive := u.running[id]
	kept, isKept := u.endedOutputs.Find(id)
	u.mutex.Unlock()
	if isLive {
		replay, watcher := live.scrollback.Watch()
		return replay, watcher, nil
	}
	if !isKept {
		if _, err := u.repository.FindByID(ctx, id); err != nil {
			return nil, nil, err
		}
		kept.Scrollback = NewScrollbackDomain(u.scrollbackCapacity)
		kept.Scrollback.Close()
	}
	replay, watcher := kept.Scrollback.Watch()
	return replay, watcher, nil
}

// NamesWorkingIn returns the names, oldest first, of the agents that have not ended and start in the folder or in a
// folder inside it.
func (u *AgentUseCase) NamesWorkingIn(ctx context.Context, folder string) ([]string, error) {
	workers, err := u.activeWorkingIn(ctx, folder)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(workers))
	for _, worker := range workers {
		names = append(names, worker.ToDto().Name)
	}
	return names, nil
}

// LiveAgentIDsWorkingIn returns the identifiers, oldest first, of the agents of any project that have not exited and
// start in the folder or in a folder inside it.
func (u *AgentUseCase) LiveAgentIDsWorkingIn(ctx context.Context, folder string) ([]string, error) {
	workers, err := u.activeWorkingIn(ctx, folder)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(workers))
	for _, worker := range workers {
		ids = append(ids, worker.ID())
	}
	return ids, nil
}

// activeWorkingIn returns the agents that have not ended and start in the folder or in a folder inside it.
func (u *AgentUseCase) activeWorkingIn(ctx context.Context, folder string) ([]*AgentDomain, error) {
	records, err := u.repository.FindActive(ctx)
	if err != nil {
		return nil, err
	}
	workers := []*AgentDomain{}
	for index := range records {
		if domain := records[index].ToDomain(); domain.WorksIn(folder) {
			workers = append(workers, domain)
		}
	}
	return workers, nil
}

// ProjectAgentsOf returns every agent, whatever its status, of the project the agent belongs to, as the agent tree
// knows them; an unknown agent is ErrAgentNotFound.
func (u *AgentUseCase) ProjectAgentsOf(ctx context.Context, agentID string) ([]authorization.AgentNodeVo, error) {
	owner, err := u.repository.FindByID(ctx, agentID)
	if err != nil {
		return nil, err
	}
	records, err := u.repository.FindAll(ctx, owner.ProjectID)
	if err != nil {
		return nil, err
	}
	nodes := make([]authorization.AgentNodeVo, 0, len(records))
	for index := range records {
		nodes = append(nodes, records[index].ToAgentNode())
	}
	return nodes, nil
}

// RecoverAfterRestart restores agent state after a Daemon restart: every agent recorded as starting, running or frozen
// becomes exited (interrupted by the restart) and its launch files are removed; every agent recorded as queued is put
// back into its project's Spawn Queue in the order it originally entered the queue, ready to start once its project opens.
func (u *AgentUseCase) RecoverAfterRestart(ctx context.Context) error {
	records, err := u.repository.FindActive(ctx)
	if err != nil {
		return err
	}
	now := time.Now()
	var waiting []*AgentDomain
	for index := range records {
		domain := records[index].ToDomain()
		if domain.IsQueued() {
			waiting = append(waiting, domain)
			continue
		}
		domain.MarkInterrupted(now)
		record := domain.ToEntity()
		if err := u.repository.Update(ctx, &record); err != nil {
			return err
		}
		if err := u.preparer.Release(ctx, domain.LaunchRequest()); err != nil {
			slog.Error("remove agent launch files", "agent", record.ID, "error", err)
		}
	}
	slices.SortFunc(waiting, func(a, b *AgentDomain) int { return a.CompareQueueOrder(b) })
	u.mutex.Lock()
	for _, domain := range waiting {
		u.queue.Enqueue(domain.ProjectID(), domain)
		if domain.queuedAt != nil && domain.queuedAt.After(u.lastQueuedAt) {
			u.lastQueuedAt = *domain.queuedAt
		}
	}
	u.mutex.Unlock()
	return nil
}

// LiveAgentByProcessIDs returns the agent whose program has one of the process identifiers and has not ended:
// running, frozen or being launched. Queued and exited agents have no program.
func (u *AgentUseCase) LiveAgentByProcessIDs(ids []int) (string, bool) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	for _, id := range ids {
		if agentID, found := u.starting[id]; found {
			return agentID, true
		}
	}
	for agentID, live := range u.running {
		if live.isProgramRunning() && slices.Contains(ids, live.process.ProcessID()) {
			return agentID, true
		}
	}
	return "", false
}

func (u *AgentUseCase) liveAgent(id string) (*runningAgent, bool) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	live, found := u.running[id]
	return live, found
}
