// Package waitingline wakes agents whose program keeps a command waiting: the command ends when its agent is to work.
package waitingline

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

// ErrNobodyWaits means the agent's program has no command waiting, so there is nothing to wake it with.
var ErrNobodyWaits = errors.New("the agent's program has no command waiting")

// waiterPatience is how long a wake waits for a command: an agent that starts, or just ended its turn, may tell so before
// its next command waits.
const waiterPatience = 2 * time.Second

// waiter is one waiting call: how it ends is handed to it, unless it has gone away by then.
type waiter struct {
	calls chan orchestrator.WakeCallVo
	gone  <-chan struct{}
}

// end hands the call its end and reports whether it was still there to take it.
func (w waiter) end(call orchestrator.WakeCallVo) bool {
	select {
	case w.calls <- call:
		return true
	case <-w.gone:
		return false
	}
}

// WaitingLineWakeProxy implements orchestrator.IWaitingLine and, by letting a waiting call go, orchestrator.IAgentWakeProxy.
type WaitingLineWakeProxy struct {
	mutex   sync.Mutex
	waiters map[string]waiter
	// joined closes, and is made anew, whenever a call joins the line.
	joined chan struct{}
	closed bool
}

// NewWaitingLineWakeProxy creates the proxy.
func NewWaitingLineWakeProxy() *WaitingLineWakeProxy {
	return &WaitingLineWakeProxy{waiters: map[string]waiter{}, joined: make(chan struct{})}
}

// Await holds the call until its agent is woken; a newer call of the same agent takes its place. When ctx ends the call
// leaves the line.
func (p *WaitingLineWakeProxy) Await(ctx context.Context, agentID string) (orchestrator.WakeCallVo, error) {
	replaced := orchestrator.WakeCallVo{Outcome: orchestrator.WakeCallReplaced}
	own := waiter{calls: make(chan orchestrator.WakeCallVo), gone: ctx.Done()}
	p.mutex.Lock()
	if p.closed {
		p.mutex.Unlock()
		return replaced, nil
	}
	if older, found := p.waiters[agentID]; found {
		older.end(replaced)
	}
	p.waiters[agentID] = own
	close(p.joined)
	p.joined = make(chan struct{})
	p.mutex.Unlock()
	select {
	case call := <-own.calls:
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

// Wake lets the agent's waiting call go with the text; when there is none it waits a little for one.
func (p *WaitingLineWakeProxy) Wake(ctx context.Context, dto orchestrator.WakeAgentDto) error {
	patience, stop := context.WithTimeout(ctx, waiterPatience)
	defer stop()
	for {
		released, joined := p.release(dto.AgentID, orchestrator.WakeCallVo{Outcome: orchestrator.WakeCallWake, Text: dto.Text})
		if released {
			return nil
		}
		select {
		case <-joined:
		case <-patience.Done():
			return ErrNobodyWaits
		}
	}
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
		waiting.end(orchestrator.WakeCallVo{Outcome: orchestrator.WakeCallReplaced})
		delete(p.waiters, agentID)
	}
}

// release ends the agent's waiting call and reports whether there was one to take it, and what closes when the next call
// joins the line. It is shared by Wake and Dismiss.
func (p *WaitingLineWakeProxy) release(agentID string, call orchestrator.WakeCallVo) (bool, <-chan struct{}) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	waiting, found := p.waiters[agentID]
	delete(p.waiters, agentID)
	return found && waiting.end(call), p.joined
}
