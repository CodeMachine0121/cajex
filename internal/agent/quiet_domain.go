package agent

import "time"

// resizeSettles is how long after a resize a different screen is taken for the program drawing itself anew at the new
// size, not for activity.
const resizeSettles = 2 * time.Second

// QuietDomain tells since when what an agent's screen shows has not changed. It is measured on the text shown, so a
// program that keeps drawing the same content is quiet, and one that only counts a timer up is not. Time the agent
// spent frozen does not count. Its owner guards it.
type QuietDomain struct {
	content   string
	changedAt time.Time
	resizedAt time.Time
	// frozenAt is when the agent was frozen; zero while it is not.
	frozenAt time.Time
	// pauses are the times it was frozen and thawed again since the last change.
	pauses []pauseVo
}

// pauseVo is one time an agent was frozen.
type pauseVo struct {
	from, to time.Time
}

// NewQuietDomain begins with an empty screen at the moment given.
func NewQuietDomain(at time.Time) QuietDomain {
	return QuietDomain{changedAt: at}
}

// Observe takes what the screen shows at the moment given. A difference is activity, unless a resize explains it.
func (q *QuietDomain) Observe(content string, at time.Time) {
	if content == q.content {
		return
	}
	q.content = content
	if !q.resizedAt.IsZero() && at.Sub(q.resizedAt) <= resizeSettles {
		return
	}
	q.changedAt, q.pauses = at, nil
	if !q.frozenAt.IsZero() {
		// Output of just before the freeze, seen only now: the agent has been frozen since.
		q.frozenAt = at
	}
}

// Resize notes that the terminal changed its size at the moment given.
func (q *QuietDomain) Resize(at time.Time) {
	q.resizedAt = at
}

// Freeze stops the counting.
func (q *QuietDomain) Freeze(at time.Time) {
	q.frozenAt = at
}

// Thaw goes on counting where Freeze stopped.
func (q *QuietDomain) Thaw(at time.Time) {
	if !q.frozenAt.IsZero() {
		q.pauses = append(q.pauses, pauseVo{from: q.frozenAt, to: at})
		q.frozenAt = time.Time{}
	}
}

// SpellSince is when the quiet spell began: the last change of the screen, or the moment given when that is later.
func (q *QuietDomain) SpellSince(moment time.Time) time.Time {
	if moment.After(q.changedAt) {
		return moment
	}
	return q.changedAt
}

// QuietFor is how long the screen has not changed since the beginning of a spell, without the time spent frozen.
func (q *QuietDomain) QuietFor(since, now time.Time) time.Duration {
	if !q.frozenAt.IsZero() {
		now = q.frozenAt
	}
	quiet := now.Sub(since)
	for _, pause := range q.pauses {
		if pause.to.After(since) {
			quiet -= min(pause.to.Sub(pause.from), pause.to.Sub(since))
		}
	}
	return max(quiet, 0)
}
