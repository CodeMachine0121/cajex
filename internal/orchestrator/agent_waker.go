package orchestrator

import (
	"context"
	"log/slog"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

// agentWaker makes idle agents begin a turn, each the way its Agent Program takes it. Whoever calls it with the wake state
// of an agent holds that state.
type agentWaker struct {
	agents   IAgentRunner
	programs IWakeOutlookReader
	proxies  map[agentprogram.AgentProgramKind]IAgentWakeProxy
	settings AgentWakeSettingsVo
	clock    func() time.Time
	// waking ends every try still being handed over when the Daemon stops.
	waking context.Context
	stop   context.CancelFunc
}

// Stop gives up on the tries still being handed over.
func (w *agentWaker) Stop() {
	w.stop()
}

// IsReachable reports whether the agent's program runs and is not paused.
func (w *agentWaker) IsReachable(recipient agent.AgentDto) bool {
	return recipient.Status == agent.AgentStatusRunning && !w.agents.IsProjectFrozen(recipient.ProjectID) && !w.agents.HasProgramEnded(recipient.ID)
}

// CanBeWoken reports whether Agent Wake is on and the agent's program, as installed, can be woken.
func (w *agentWaker) CanBeWoken(recipient agent.AgentDto) bool {
	return w.settings.Enabled && !recipient.UnsupportedProgram && w.programs.WakeOutlook(recipient.Program) == agentprogram.WakeOutlookWoken
}

// Wake begins a series of tries for an idle agent that runs and can be woken, when something that wakes is unread.
func (w *agentWaker) Wake(ctx context.Context, agentID string, wakeState *agentWakeState) {
	if !w.settings.Retries && wakeState.current.WithTimeWaited(w.clock()).HasTryFailed(w.settings.WakeWait) {
		// Nobody checks on the tries, so one that came to nothing is noticed only here.
		wakeState.current = wakeState.current.AtRest()
	}
	if !wakeState.current.IsIdle() {
		return
	}
	recipient, err := w.agents.Get(ctx, agentID)
	if err != nil {
		slog.Error("wake an agent", "agent", agentID, "error", err)
		return
	}
	if w.IsReachable(recipient) && w.CanBeWoken(recipient) {
		w.Try(recipient, wakeState)
	}
}

// Try begins the next try. It is handed over on the side: a sender never waits for the recipient's program.
func (w *agentWaker) Try(recipient agent.AgentDto, wakeState *agentWakeState) {
	wakeState.current = wakeState.current.WithTry(w.clock())
	serial := wakeState.current.Serial()
	handOver := func(ctx context.Context) error {
		proxy, found := w.proxies[recipient.Program]
		if !found {
			return ErrNoWayToWake
		}
		running, err := w.agents.RunningProgram(recipient.ID)
		if err != nil {
			return err
		}
		return proxy.Wake(ctx, WakeAgentDto{AgentID: recipient.ID, Program: running, Text: WakeNudge})
	}
	go func() {
		bounded, cancel := context.WithTimeout(w.waking, w.settings.WakeWait)
		defer cancel()
		err := handOver(bounded)
		if err == nil || w.waking.Err() != nil {
			return
		}
		slog.Warn("wake an agent", "agent", recipient.ID, "program", recipient.Program, "error", err)
		wakeState.mutex.Lock()
		defer wakeState.mutex.Unlock()
		wakeState.current = wakeState.current.WithTryRefused(serial)
	}()
}
