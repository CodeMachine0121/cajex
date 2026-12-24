// Package waitingline wakes agents whose program keeps a command waiting: the command ends when its agent is to work.
package waitingline

import (
	"context"
	"errors"
	"sync"

	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

// ErrNobodyWaits means the agent's program has no command waiting, so there is nothing to wake it with.
var ErrNobodyWaits = errors.New("the agent's program has no command waiting")

// waiter is one waiting call; it is told once how it ends.
type waiter chan orchestrator.WakeCallVo

// WaitingLineWakeProxy implements orchestrator.IWaitingLine and, by letting a waiting call go, orchestrator.IAgentWakeProxy.
type WaitingLineWakeProxy struct {
	mutex   sync.Mutex
	waiters map[string]waiter
	closed  bool
}

// NewWaitingLineWakeProxy creates the proxy.
func NewWaitingLineWakeProxy() *WaitingLineWakeProxy {
	return &WaitingLineWakeProxy{waiters: map[string]waiter{}}
}

// Await holds the call until its agent is woken; a newer call of the same agent takes its place. When ctx ends the call
// leaves the line.
func (p *WaitingLineWakeProxy) Await(ctx context.Context, agentID string) (orchestrator.WakeCallVo, error) {
	replaced := orchestrator.WakeCallVo{Outcome: orchestrator.WakeCallReplaced}
	own := make(waiter, 1)
	p.mutex.Lock()
	if p.closed {
		p.mutex.Unlock()
		return replaced, nil
	}
	if older, found := p.waiters[agentID]; found {
		older <- replaced
	}
	p.waiters[agentID] = own
	p.mutex.Unlock()
	select {
	case call := <-own:
		return call, nil
	case <-ctx.Done():
	}
	p.mutex.Lock()
	defer p.mutex.Unlock()
	if p.waiters[agentID] == own {
		delete(p.waiters, agentID)
	}
	return orchestrator.WakeCallVo{}, ctx.Err()
}

// Wake lets the agent's waiting call go with the text.
func (p *WaitingLineWakeProxy) Wake(_ context.Context, dto orchestrator.WakeAgentDto) error {
	if !p.release(dto.AgentID, orchestrator.WakeCallVo{Outcome: orchestrator.WakeCallWake, Text: dto.Text}) {
		return ErrNobodyWaits
	}
	return nil
}

// Dismiss lets the call of an agent that has ended go.
func (p *WaitingLineWakeProxy) Dismiss(agentID string) {
	p.release(agentID, orchestrator.WakeCallVo{Outcome: orchestrator.WakeCallReplaced})
}

// Close lets every call go, now and from now on.
func (p *WaitingLineWakeProxy) Close() {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.closed = true
	for agentID, waiting := range p.waiters {
		waiting <- orchestrator.WakeCallVo{Outcome: orchestrator.WakeCallReplaced}
		delete(p.waiters, agentID)
	}
}

// release ends the agent's waiting call and reports whether there was one. It is shared by Wake and Dismiss.
func (p *WaitingLineWakeProxy) release(agentID string, call orchestrator.WakeCallVo) bool {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	waiting, found := p.waiters[agentID]
	if found {
		waiting <- call
		delete(p.waiters, agentID)
	}
	return found
}
