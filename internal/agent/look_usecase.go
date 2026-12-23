package agent

import (
	"context"
	"slices"
	"strings"
	"time"
)

// Look shows one agent as it is now: its record, how long it has been quiet and its newest output, which for an ended
// agent is there only while its output is kept. Who may see the output is the caller's to decide.
func (u *AgentUseCase) Look(ctx context.Context, id string) (AgentLookDto, error) {
	found, err := u.Get(ctx, id)
	if err != nil {
		return AgentLookDto{}, err
	}
	look := AgentLookDto{Agent: found}
	u.mutex.Lock()
	live, isLive := u.running[id]
	kept, isKept := u.endedOutputs.Find(id)
	u.mutex.Unlock()
	switch {
	case isLive:
		if quietFor, _, known := live.screen.Quiet(); known && live.isProgramRunning() {
			look.QuietFor = &quietFor
		}
		look.Output, look.OutputKept = live.screen.RecentOutput()
	case isKept:
		look.Output, look.OutputKept = kept.Screen.RecentOutput()
	case found.Status == AgentStatusQueued:
		// It has printed nothing yet, which is all there is to show.
		look.OutputKept = true
	}
	return look, nil
}

// QuietSubAgents lists, by identifier, the running Sub-agents whose screen has not changed for at least the time given.
// Frozen agents and those being stopped are not among them.
func (u *AgentUseCase) QuietSubAgents(atLeast time.Duration) []QuietAgentDto {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	quiet := []QuietAgentDto{}
	for _, live := range u.running {
		if live.domain.ParentAgentID() == "" || live.domain.IsFrozen() || live.programState.Load() != programRunning {
			continue
		}
		if quietFor, changedAt, known := live.screen.Quiet(); known && quietFor >= atLeast {
			quiet = append(quiet, QuietAgentDto{Agent: live.domain.ToDto(), QuietFor: quietFor, ChangedAt: changedAt, TypedAt: live.typedAt})
		}
	}
	slices.SortFunc(quiet, func(a, b QuietAgentDto) int { return strings.Compare(a.Agent.ID, b.Agent.ID) })
	return quiet
}
