package agent

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"
)

// unendedBelow lists, oldest first, the agents the given one started, directly or through others, that have not ended.
func (u *AgentUseCase) unendedBelow(ctx context.Context, top AgentDto) ([]AgentDto, error) {
	records, err := u.repository.FindAll(ctx, top.ProjectID)
	if err != nil {
		return nil, err
	}
	return NewRecordedAgentsDomain(records).Below(top.ID).Unended().ToDtos(), nil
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
	failed := func(agentID string, stopErr error) {
		slog.Error("stop agent with its team", "agent", agentID, "error", stopErr)
	}
	attempted := map[string]bool{}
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
			attempted[candidate.ID] = true
			if candidate.Status == AgentStatusQueued {
				waiting = append(waiting, candidate)
			} else {
				others = append(others, candidate)
			}
		}
		result = result.WithStopped(u.stopTogether(ctx, waiting, failed))
		result = result.WithStopped(u.stopTogether(ctx, others, failed))
	}
	result.StillRunning, err = u.unendedBelow(ctx, top)
	if id == callerAgentID {
		result.Stopped = append(result.Stopped, top)
		u.stopLast(ctx, id, func(agentID string, stopErr error) {
			slog.Error("stop agent after its team", "agent", agentID, "error", stopErr)
		})
	}
	return result, err
}

// stopTogether stops the agents at the same time and returns those it stopped, in the order given; failed is told of the
// others.
func (u *AgentUseCase) stopTogether(ctx context.Context, targets []AgentDto, failed func(agentID string, stopErr error)) []AgentDto {
	outcomes := make([]*AgentDto, len(targets))
	group := sync.WaitGroup{}
	for index, target := range targets {
		group.Go(func() {
			ended, err := u.Stop(ctx, target.ID)
			if err != nil {
				failed(target.ID, err)
				return
			}
			outcomes[index] = &ended
		})
	}
	group.Wait()
	stopped := []AgentDto{}
	for _, ended := range outcomes {
		if ended != nil {
			stopped = append(stopped, *ended)
		}
	}
	return stopped
}

// stopLast stops the agent that asked for a stop which includes itself, a moment later, so that it is answered first.
func (u *AgentUseCase) stopLast(ctx context.Context, callerAgentID string, failed func(agentID string, stopErr error)) {
	delay := u.closerStopDelay
	go func() {
		time.Sleep(delay)
		if _, err := u.Stop(ctx, callerAgentID); err != nil {
			failed(callerAgentID, err)
		}
	}()
}
