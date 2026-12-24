package orchestrator

import "time"

// maximumWakeTries is how many tries to wake an agent may fail in a row before it counts as one that cannot be woken.
const maximumWakeTries = 3

type wakePhase int

const (
	// wakePhaseWorking is also the phase of an agent nothing is known about yet, such as one that is starting.
	wakePhaseWorking wakePhase = iota
	wakePhaseIdle
	wakePhaseWaking
)

// AgentWakeDomain is what is known about waking one agent: whether it works, waits, or is being woken, and whether it
// turned out that it cannot be. The zero value is an agent that is starting.
type AgentWakeDomain struct {
	phase wakePhase
	// tries counts the tries of the present series, the running one included.
	tries int
	// serial tells one try from every other, so that a late answer never counts for a newer try.
	serial int
	// tryRefused is true once the running try could not even be handed over.
	tryRefused bool
	// waited is how long the running try has waited for a turn to begin, as counted up to countedTo.
	waited    time.Duration
	countedTo time.Time
	// turnBegunAt is when the agent was last seen to begin, or to go on with, its work.
	turnBegunAt time.Time
	// wakingGivenUp is true from the third failed try until a turn begins.
	wakingGivenUp bool
}

// WithTurnBegun is the agent once it works, since the moment given: tries and mark are gone.
func (w AgentWakeDomain) WithTurnBegun(at time.Time) AgentWakeDomain {
	return AgentWakeDomain{serial: w.serial, turnBegunAt: at}
}

// HasWorkedSince reports whether a turn began after the moment given.
func (w AgentWakeDomain) HasWorkedSince(moment time.Time) bool { return w.turnBegunAt.After(moment) }

// WithTurnEnded is the agent after a turn that left it nothing to go on with.
func (w AgentWakeDomain) WithTurnEnded() AgentWakeDomain {
	return AgentWakeDomain{phase: wakePhaseIdle, serial: w.serial, turnBegunAt: w.turnBegunAt}
}

// AtRest is the agent once it is known to wait without having worked: a mark stays.
func (w AgentWakeDomain) AtRest() AgentWakeDomain {
	return AgentWakeDomain{phase: wakePhaseIdle, serial: w.serial, turnBegunAt: w.turnBegunAt, wakingGivenUp: w.wakingGivenUp}
}

// IsIdle reports whether the agent waits and nobody is waking it.
func (w AgentWakeDomain) IsIdle() bool { return w.phase == wakePhaseIdle }

// IsWaking reports whether a try to wake the agent is running.
func (w AgentWakeDomain) IsWaking() bool { return w.phase == wakePhaseWaking }

// CannotBeWoken reports whether three tries in a row failed and no turn has begun since.
func (w AgentWakeDomain) CannotBeWoken() bool { return w.wakingGivenUp }

// Serial identifies the newest try.
func (w AgentWakeDomain) Serial() int { return w.serial }

// WithTry is the agent with the next try begun at the moment given.
func (w AgentWakeDomain) WithTry(now time.Time) AgentWakeDomain {
	return AgentWakeDomain{phase: wakePhaseWaking, tries: w.tries + 1, serial: w.serial + 1, countedTo: now, turnBegunAt: w.turnBegunAt, wakingGivenUp: w.wakingGivenUp}
}

// WithTryRefused is the agent after the try with the serial could not be handed over; an answer about an earlier try, or
// about an agent that works by now, changes nothing.
func (w AgentWakeDomain) WithTryRefused(serial int) AgentWakeDomain {
	w.tryRefused = w.tryRefused || (w.IsWaking() && w.serial == serial)
	return w
}

// WithHandOutRefused is the agent after its conversation did not take what was handed out: that is a failed try. before is
// the agent as it was when the messages were handed out, so that no turn begun in between starts the count anew: the try
// that led to the turn is the one that failed. An agent already given up on is not tried again by itself.
func (w AgentWakeDomain) WithHandOutRefused(before AgentWakeDomain, now time.Time) AgentWakeDomain {
	refused := before
	switch {
	case before.IsWaking():
	case before.wakingGivenUp:
		refused = before.WithWakingGivenUp()
	default:
		refused = before.WithTry(now)
	}
	refused.tryRefused = refused.IsWaking()
	refused.serial = w.serial + 1
	refused.turnBegunAt = w.turnBegunAt
	return refused
}

// WithTimeWaited counts the time up to now for the running try.
func (w AgentWakeDomain) WithTimeWaited(now time.Time) AgentWakeDomain {
	w.waited += now.Sub(w.countedTo)
	return w.WithTimeSkipped(now)
}

// WithTimeSkipped leaves the time up to now out, in which the agent could not have begun a turn.
func (w AgentWakeDomain) WithTimeSkipped(now time.Time) AgentWakeDomain {
	w.countedTo = now
	return w
}

// HasTryFailed reports whether the running try was refused, or has waited as long as it may.
func (w AgentWakeDomain) HasTryFailed(wakeWait time.Duration) bool {
	return w.IsWaking() && (w.tryRefused || w.waited >= wakeWait)
}

// HasTriesLeft reports whether another try may follow the running one.
func (w AgentWakeDomain) HasTriesLeft() bool { return w.tries < maximumWakeTries }

// WithWakingGivenUp is the agent after its last try failed: it waits, and counts as one that cannot be woken.
func (w AgentWakeDomain) WithWakingGivenUp() AgentWakeDomain {
	return AgentWakeDomain{phase: wakePhaseIdle, serial: w.serial, turnBegunAt: w.turnBegunAt, wakingGivenUp: true}
}
