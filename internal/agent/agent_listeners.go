package agent

import (
	"context"
	"slices"
	"sync"
	"time"
)

// agentListeners are those told what happens to agents. Its mutex is free again before anyone is told, and whoever tells
// holds no other lock either, so a listener may call back.
type agentListeners struct {
	mutex    sync.Mutex
	end      []IAgentEndListener
	activity []IAgentActivityListener
}

// AddEnd adds a listener for agents that end by themselves.
func (l *agentListeners) AddEnd(listener IAgentEndListener) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.end = append(l.end, listener)
}

// AddActivity adds a listener for whatever decides whether an agent can be woken.
func (l *agentListeners) AddActivity(listener IAgentActivityListener) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.activity = append(l.activity, listener)
}

// Ended tells that an agent ended by itself.
func (l *agentListeners) Ended(ctx context.Context, ended EndedAgentDto) {
	l.mutex.Lock()
	listeners := slices.Clone(l.end)
	l.mutex.Unlock()
	for _, listener := range listeners {
		listener.AgentEnded(ctx, ended)
	}
}

// tellActivity tells every activity listener something.
func (l *agentListeners) tellActivity(tell func(listener IAgentActivityListener)) {
	l.mutex.Lock()
	listeners := slices.Clone(l.activity)
	l.mutex.Unlock()
	for _, listener := range listeners {
		tell(listener)
	}
}

// Thawed tells that the programs of these agents run again after a freeze.
func (l *agentListeners) Thawed(ctx context.Context, thawed []AgentDto) {
	l.tellActivity(func(listener IAgentActivityListener) {
		for _, dto := range thawed {
			listener.AgentThawed(ctx, dto)
		}
	})
}

// CameToRest tells that the agent waits, which began to show at the moment given.
func (l *agentListeners) CameToRest(ctx context.Context, resting AgentDto, since time.Time) {
	l.tellActivity(func(listener IAgentActivityListener) { listener.AgentCameToRest(ctx, resting, since) })
}

// Gone tells that the agent has ended, by itself or not.
func (l *agentListeners) Gone(agentID string) {
	l.tellActivity(func(listener IAgentActivityListener) { listener.AgentGone(agentID) })
}
