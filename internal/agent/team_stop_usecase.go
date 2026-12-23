package agent

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// unendedBelow lists, oldest first, the agents the given one started, directly or through others, that have not ended.
func (u *AgentUseCase) unendedBelow(ctx context.Context, top AgentDto) ([]AgentDto, error) {
	records, err := u.repository.FindAll(ctx, top.ProjectID)
	if err != nil {
		return nil, err
	}
	nodes := make([]authorization.AgentNodeVo, 0, len(records))
	for index := range records {
		nodes = append(nodes, records[index].ToAgentNode())
	}
	team := authorization.NewReachDomain(top.ID, nodes)
	unended := []AgentDto{}
	for index := range records {
		if domain := records[index].ToDomain(); domain.IsActive() && domain.ID() != top.ID && team.IncludesAgent(domain.ID()) {
			unended = append(unended, domain.ToDto())
		}
	}
	return unended, nil
}

// StopAlone stops one agent (see Stop) and tells which agents below it still run.
func (u *AgentUseCase) StopAlone(ctx context.Context, id string) (StopAgentResultDto, error) {
	before, err := u.Get(ctx, id)
	if err != nil {
		return StopAgentResultDto{}, err
	}
	stopped, err := u.Stop(ctx, id)
	if err != nil {
		return StopAgentResultDto{}, err
	}
	result := StopAgentResultDto{Agent: stopped}
	if before.Status != AgentStatusExited {
		result.Stopped = []AgentDto{stopped}
	}
	result.StillRunning, err = u.unendedBelow(context.WithoutCancel(ctx), stopped)
	return result, err
}

// StopWithTeam stops an agent and every agent below it: those waiting in the Spawn Queue first, so that no freed place
// starts one of them, then the others at the same time, and again until none is left, for an agent may start another
// while it is being stopped. A caller that stops its own team is stopped last, after closerStopDelay, so that it is
// answered first. Every stop runs to its end even when the caller goes away.
func (u *AgentUseCase) StopWithTeam(ctx context.Context, id, callerAgentID string) (StopAgentResultDto, error) {
	top, err := u.Get(ctx, id)
	if err != nil {
		return StopAgentResultDto{}, err
	}
	ctx = context.WithoutCancel(ctx)
	result := StopAgentResultDto{Agent: top}
	attempted := map[string]bool{}
	stopEach := func(targets []AgentDto) {
		outcomes := make([]*AgentDto, len(targets))
		var group sync.WaitGroup
		for index, target := range targets {
			attempted[target.ID] = true
			group.Go(func() {
				ended, stopErr := u.Stop(ctx, target.ID)
				if stopErr != nil {
					slog.Error("stop agent with its team", "agent", target.ID, "error", stopErr)
					return
				}
				outcomes[index] = &ended
			})
		}
		group.Wait()
		for _, ended := range outcomes {
			if ended == nil {
				continue
			}
			result.Stopped = append(result.Stopped, *ended)
			if ended.ID == id {
				result.Agent = *ended
			}
		}
	}
	for {
		remaining, err := u.unendedBelow(ctx, top)
		if err != nil {
			return result, err
		}
		if id != callerAgentID && top.Status != AgentStatusExited {
			remaining = append([]AgentDto{top}, remaining...)
		}
		remaining = slices.DeleteFunc(remaining, func(candidate AgentDto) bool { return attempted[candidate.ID] })
		if len(remaining) == 0 {
			break
		}
		waiting, others := []AgentDto{}, []AgentDto{}
		for _, candidate := range remaining {
			if candidate.Status == AgentStatusQueued {
				waiting = append(waiting, candidate)
			} else {
				others = append(others, candidate)
			}
		}
		stopEach(waiting)
		stopEach(others)
	}
	result.StillRunning, err = u.unendedBelow(ctx, top)
	if id == callerAgentID {
		result.Stopped = append(result.Stopped, top)
		go func() {
			time.Sleep(u.closerStopDelay)
			if _, stopErr := u.Stop(ctx, id); stopErr != nil {
				slog.Error("stop agent after its team", "agent", id, "error", stopErr)
			}
		}()
	}
	return result, err
}
