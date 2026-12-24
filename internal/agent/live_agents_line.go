package agent

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"time"
)

// errAlreadyLive says that an agent to resume runs, starts, waits or is being resumed already.
var errAlreadyLive = errors.New("the agent is live already")

// Accept lets a start begin unless the Daemon is stopping, which then waits until done is called.
func (l *liveAgents) Accept() (done func(), err error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if l.stopping {
		return nil, ErrDaemonStopping
	}
	l.inFlight.Add(1)
	return l.inFlight.Done, nil
}

// Admit takes a place in the project for a new agent, or tells that it must wait for one.
func (l *liveAgents) Admit(projectID string) (Admission, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.queue.Admit(projectID)
}

// AdmitNow takes a place in the project for a new agent that does not wait.
func (l *liveAgents) AdmitNow(projectID string) (Admission, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.queue.AdmitNow(projectID)
}

// AdmitAgain is Admit for an agent on its way into the line: a place may have become free, or the Daemon may be stopping
// by now.
func (l *liveAgents) AdmitAgain(projectID string) (Admission, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if l.stopping {
		return 0, ErrDaemonStopping
	}
	return l.queue.Admit(projectID)
}

// JoinLine puts the agent at the end of its project's line and records it as queued. An agent that cannot be recorded
// leaves the line again and is refused with an unrecordedError.
func (l *liveAgents) JoinLine(ctx context.Context, domain *AgentDomain) (AgentDto, error) {
	l.mutex.Lock()
	if l.stopping {
		l.mutex.Unlock()
		return AgentDto{}, ErrDaemonStopping
	}
	domain.MarkQueued(l.queue.NextQueuedAt())
	position := l.queue.Enqueue(domain.ProjectID(), domain)
	queued := domain.ToDto()
	queued.QueuePosition = position
	staged := l.records.stage(domain)
	l.mutex.Unlock()

	if err := l.records.write(ctx, staged); err != nil {
		l.mutex.Lock()
		removed := l.queue.Remove(queued.ProjectID, queued.ID)
		l.mutex.Unlock()
		if removed {
			return AgentDto{}, unrecordedError{cause: err}
		}
		// It was taken out of the line meanwhile and is starting.
		slog.Error("record queued agent", "agent", queued.ID, "error", err)
	}
	return queued, nil
}

// TakeNext hands out the agent at the head of the project's line when it may start; it has a place then, and a Daemon
// that begins to stop waits until done is called.
func (l *liveAgents) TakeNext(projectID string) (next *AgentDomain, done func(), found bool) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if l.stopping {
		return nil, nil, false
	}
	next, found = l.queue.NextToStart(projectID)
	if !found {
		return nil, nil, false
	}
	l.inFlight.Add(1)
	return next, l.inFlight.Done, true
}

// Release gives back the place of an agent that ended or never started.
func (l *liveAgents) Release(projectID string) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.queue.Release(projectID)
}

// AbandonStart gives back the place of an agent that was taken out of its line and does not start, and records how mark
// says it ended.
func (l *liveAgents) AbandonStart(ctx context.Context, domain *AgentDomain, mark func(now time.Time)) {
	l.mutex.Lock()
	l.queue.Release(domain.ProjectID())
	mark(time.Now())
	staged := l.records.stage(domain)
	l.mutex.Unlock()
	l.records.writeAll(ctx, []stagedRecord{staged}, "record agent start failure")
}

// ClaimResume turns an interrupted agent back into a starting one and admits it to its project. Until endClaim is called
// nobody else can resume it. An agent that is live already is refused with errAlreadyLive.
func (l *liveAgents) ClaimResume(domain *AgentDomain) (admission Admission, endClaim func(), err error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if l.stopping {
		return 0, nil, ErrDaemonStopping
	}
	id, projectID := domain.ID(), domain.ProjectID()
	_, isRunning := l.running[id]
	_, isResuming := l.resuming[id]
	if isRunning || isResuming || l.isStartingLocked(id) || l.queue.Position(projectID, id) > 0 {
		return 0, nil, errAlreadyLive
	}
	admission, err = l.queue.Admit(projectID)
	if err != nil {
		return 0, nil, err
	}
	if err := domain.Resume(); err != nil {
		if admission == AdmissionStart {
			l.queue.Release(projectID)
		}
		return 0, nil, err
	}
	l.resuming[id] = struct{}{}
	return admission, func() {
		l.mutex.Lock()
		defer l.mutex.Unlock()
		delete(l.resuming, id)
	}, nil
}

// WithQueuePosition is the agent with its place in line, when it waits.
func (l *liveAgents) WithQueuePosition(dto AgentDto) AgentDto {
	if dto.Status == AgentStatusQueued {
		l.mutex.Lock()
		defer l.mutex.Unlock()
		dto.QueuePosition = l.queue.Position(dto.ProjectID, dto.ID)
	}
	return dto
}

// CountLiveOrWaiting counts the project's agents that have a place or wait for one.
func (l *liveAgents) CountLiveOrWaiting(projectID string) int {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.queue.LiveOrWaitingCount(projectID)
}

// Recover puts agents that waited before a restart back into their lines, in the order given.
func (l *liveAgents) Recover(waiting []*AgentDomain) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	for _, domain := range waiting {
		l.queue.Enqueue(domain.ProjectID(), domain)
	}
}

// Withdraw takes a waiting agent out of its line and records it as stopped; it reports false when the agent did not wait
// any more. An agent whose stop cannot be recorded goes on waiting where it was, rather than stay "queued" in the store
// while no line holds it.
func (l *liveAgents) Withdraw(ctx context.Context, domain *AgentDomain) (bool, error) {
	l.mutex.Lock()
	waiting, arrival, removed := l.queue.Take(domain.ProjectID(), domain.ID())
	if !removed {
		l.mutex.Unlock()
		return false, nil
	}
	domain.MarkStoppedWhileQueued(time.Now())
	staged := l.records.stage(domain)
	l.mutex.Unlock()

	err := l.records.write(ctx, staged)
	if err != nil {
		l.mutex.Lock()
		defer l.mutex.Unlock()
		// A Daemon that began stopping meanwhile has drained the lines: its record is fixed by the next start's recovery.
		if !l.stopping {
			l.queue.Restore(domain.ProjectID(), waiting, arrival)
		}
	}
	return err == nil, err
}

// BeginStopping refuses every start from now on, empties the lines (in memory only, so those who waited stay queued for the
// next start of the Daemon), waits for the starts in progress and returns the agents that are live then.
func (l *liveAgents) BeginStopping() []*runningAgent {
	l.mutex.Lock()
	l.stopping = true
	l.queue.DrainAll()
	l.mutex.Unlock()
	l.inFlight.Wait()

	l.mutex.Lock()
	defer l.mutex.Unlock()
	return slices.Collect(maps.Values(l.running))
}
