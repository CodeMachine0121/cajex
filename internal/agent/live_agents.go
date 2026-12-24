package agent

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
)

// liveAgents is the bookkeeping of every agent that has not ended: those that run, those being launched, and the line of
// those that wait for a place. One mutex guards it together with the agents' states; records are written after it is
// released, in each agent's own order (orderedRecords), and listeners are told after it is released.
type liveAgents struct {
	mutex   sync.Mutex
	running map[string]*runningAgent
	// starting maps the program of an agent being launched to its agent, until it is in running (or the launch failed).
	starting map[int]string
	// resuming tracks agents currently in the middle of Resume so concurrent double-resumes are refused.
	resuming     map[string]struct{}
	queue        *SpawnQueueDomain
	endedOutputs *EndedOutputsDomain
	// stopping is set once StopAll begins; from then on no new start is accepted.
	stopping bool
	// inFlight counts the starts accepted before stopping began and not yet registered, so StopAll can wait for them.
	inFlight  sync.WaitGroup
	records   *orderedRecords
	listeners *agentListeners
}

func newLiveAgents(repository IAgentRepository, concurrencyCap int, listeners *agentListeners) *liveAgents {
	return &liveAgents{
		running: map[string]*runningAgent{}, starting: map[int]string{}, resuming: map[string]struct{}{},
		queue: NewSpawnQueueDomain(concurrencyCap), endedOutputs: NewEndedOutputsDomain(KeptEndedOutputCount),
		records: newOrderedRecords(repository), listeners: listeners,
	}
}

// isStartingLocked reports whether an agent with id is currently between process start and entering the live set. The
// caller holds the mutex.
func (l *liveAgents) isStartingLocked(id string) bool {
	for _, startingID := range l.starting {
		if startingID == id {
			return true
		}
	}
	return false
}

// verifiedLocked returns a live agent whose own program made the hook call. The caller holds the mutex.
func (l *liveAgents) verifiedLocked(agentID string, origin HookOriginVo) (*runningAgent, error) {
	live, found := l.running[agentID]
	if !found || !live.isProgramRunning() {
		return nil, ErrAgentNotRunning.Reworded(fmt.Sprintf("agent %s is not running", agentID))
	}
	return live, live.domain.CheckHookOrigin(origin, live.process.ProcessID())
}

// Announce makes the process known as the program of an agent being launched, so that its calls are matched to the agent,
// until forget is called.
func (l *liveAgents) Announce(processID int, agentID string) (forget func()) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.starting[processID] = agentID
	return func() {
		l.mutex.Lock()
		defer l.mutex.Unlock()
		delete(l.starting, processID)
	}
}

// Change changes an agent's state and records it.
func (l *liveAgents) Change(ctx context.Context, domain *AgentDomain, change func()) error {
	l.mutex.Lock()
	change()
	staged := l.records.stage(domain)
	l.mutex.Unlock()
	return l.records.write(ctx, staged)
}

// Enter makes a launched agent live and returns it as it is then; in a frozen project it is paused at once, which
// recordFreeze records.
func (l *liveAgents) Enter(live *runningAgent) (entered AgentDto, recordFreeze func(ctx context.Context)) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.running[live.domain.ID()] = live
	paused := []stagedRecord{}
	if l.queue.IsFrozen(live.domain.ProjectID()) {
		live.Pause()
		paused = append(paused, l.records.stage(live.domain))
	}
	return live.domain.ToDto(), func(ctx context.Context) { l.records.writeAll(ctx, paused, "record agent freeze") }
}

// AwaitProgramEnd returns how the program ended, once it has. The agent's place is free from then on: collecting its last
// output must not delay the next agent.
func (l *liveAgents) AwaitProgramEnd(live *runningAgent) programExitVo {
	code := live.process.Wait()
	live.programState.CompareAndSwap(int32(programRunning), int32(programEnded))
	l.Release(live.domain.ProjectID())
	return programExitVo{code: code, reason: exitReasons[programState(live.programState.Load())]}
}

// Retire collects the last output of an agent whose program has ended, records its exit, and lets go of the agent but
// keeps its output. byItself is false for an agent that was stopped, and for every agent while the Daemon stops.
func (l *liveAgents) Retire(live *runningAgent, exit programExitVo) (ended EndedAgentDto, byItself bool) {
	live.CollectRest()
	id := live.domain.ID()
	err := l.Change(context.Background(), live.domain, func() { live.domain.MarkExited(exit.code, exit.reason, time.Now()) })
	if err != nil {
		slog.Error("record agent exit", "agent", id, "error", err)
	}
	live.screen.End()

	// The agent stays live until its exit is recorded, so it is never "running" in the store while unknown here.
	l.mutex.Lock()
	delete(l.running, id)
	l.endedOutputs.Keep(id, EndedOutputVo{Scrollback: live.scrollback, Screen: live.screen})
	ended = EndedAgentDto{Agent: live.domain.ToDto(), WorkGivenAt: live.workGivenAt}
	byItself = exit.reason == ExitReasonProcessExited && !l.stopping
	l.mutex.Unlock()

	l.listeners.Gone(id)
	live.scrollback.Close()
	return ended, byItself
}

// Lookup returns the agent when it is live, else nil, and whether it is being launched. Both are read together: an agent
// enters the live set before it stops launching.
func (l *liveAgents) Lookup(id string) (live *runningAgent, launching bool) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.running[id], l.isStartingLocked(id)
}

// FindOutput returns the agent when it is live, else nil, and the output kept of one that has ended.
func (l *liveAgents) FindOutput(id string) (live *runningAgent, kept EndedOutputVo, isKept bool) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	kept, isKept = l.endedOutputs.Find(id)
	return l.running[id], kept, isKept
}

// FindByProcessIDs returns the agent whose program has one of the process identifiers and has not ended: running, frozen
// or being launched.
func (l *liveAgents) FindByProcessIDs(ids []int) (string, bool) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	for _, id := range ids {
		if agentID, found := l.starting[id]; found {
			return agentID, true
		}
	}
	for agentID, live := range l.running {
		if live.isProgramRunning() && slices.Contains(ids, live.process.ProcessID()) {
			return agentID, true
		}
	}
	return "", false
}

// RunningProgram tells which process the agent's program is, or ErrAgentNotRunning.
func (l *liveAgents) RunningProgram(id string) (RunningProgramDto, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	live, found := l.running[id]
	if !found || !live.isProgramRunning() {
		return RunningProgramDto{}, ErrAgentNotRunning
	}
	request := live.domain.LaunchRequest()
	return RunningProgramDto{
		ProcessID: live.process.ProcessID(), Executable: live.domain.command, WorkingDirectory: request.WorkingDirectory,
		Environment: request.Environment, ProgramSessionID: request.ProgramSessionID, Resumed: live.resumed,
	}, nil
}

// CheckHookOrigin checks that a hook call came from the agent's own Agent Program process.
func (l *liveAgents) CheckHookOrigin(agentID string, origin HookOriginVo) error {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	_, err := l.verifiedLocked(agentID, origin)
	return err
}

// TakeSession takes the conversation a hook call of the agent's own program names, and reports whether it did: a report
// whose sequence is not newer than the last one taken is ignored. The record is written only when the conversation
// changes.
func (l *liveAgents) TakeSession(ctx context.Context, dto ProgramSessionReportDto, sessionID ProgramSessionIDVo) (bool, error) {
	l.mutex.Lock()
	live, err := l.verifiedLocked(dto.AgentID, dto.Origin)
	if err != nil || dto.Sequence <= live.lastReportSequence {
		l.mutex.Unlock()
		return false, err
	}
	staged := []stagedRecord{}
	if live.domain.AcceptProgramSession(sessionID, dto.Sequence, live.lastReportSequence) {
		staged = append(staged, l.records.stage(live.domain))
	}
	live.lastReportSequence = dto.Sequence
	l.mutex.Unlock()
	l.records.writeAll(ctx, staged, "record agent session")
	return true, nil
}

// WatchForRest tells the activity listeners when the program's screen comes to a stand from now on, for a program that
// has no hook to tell it by itself. A newer watch replaces it; so does the end of the agent or of the patience.
func (l *liveAgents) WatchForRest(live *runningAgent, patience time.Duration) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if !live.domain.HidesIdleness() {
		return
	}
	live.restWatch++
	watch, since := live.restWatch, time.Now()
	go func() {
		ticker := time.NewTicker(restCheckInterval)
		defer ticker.Stop()
		for waited := time.Duration(0); waited < patience; {
			select {
			case <-live.done:
				return
			case <-ticker.C:
			}
			l.mutex.Lock()
			current, resting := live.restWatch == watch, live.domain.ToDto()
			l.mutex.Unlock()
			if !current {
				return
			}
			if resting.Status == AgentStatusFrozen {
				continue
			}
			waited += restCheckInterval
			if live.screen.HasStoodStill(since, restStillness) {
				l.listeners.CameToRest(context.Background(), resting, since)
				return
			}
		}
	}()
}

// RememberWorkGiven remembers that the Parent Agent just gave the agent work: a new quiet spell begins with it.
func (l *liveAgents) RememberWorkGiven(id string) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if live, found := l.running[id]; found {
		live.workGivenAt = time.Now()
	}
}

// QuietSubAgents lists, by identifier, the running Sub-agents that have been quiet for at least the time given in a
// spell that is not settled yet. Frozen agents and those being stopped are not among them.
func (l *liveAgents) QuietSubAgents(atLeast time.Duration) []QuietAgentDto {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	quiet := []QuietAgentDto{}
	for _, live := range l.running {
		if live.domain.ParentAgentID() == "" || live.domain.IsFrozen() || programState(live.programState.Load()) != programRunning {
			continue
		}
		quietFor, since, known := live.screen.Quiet(live.workGivenAt)
		if known && quietFor >= atLeast && !since.Equal(live.settledSpell) {
			quiet = append(quiet, QuietAgentDto{Agent: live.domain.ToDto(), QuietFor: quietFor, Since: since, WorkGivenAt: live.workGivenAt})
		}
	}
	slices.SortFunc(quiet, func(a, b QuietAgentDto) int { return strings.Compare(a.Agent.ID, b.Agent.ID) })
	return quiet
}

// SettleQuietSpell remembers that nobody has to be told about the agent's quiet spell that began at the moment given.
func (l *liveAgents) SettleQuietSpell(id string, since time.Time) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if live, found := l.running[id]; found {
		live.settledSpell = since
	}
}
