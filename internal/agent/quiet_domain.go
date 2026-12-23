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
	// frozenFor is how long the agent was frozen since the last change, in the times it was thawed again.
	frozenFor time.Duration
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
	q.changedAt, q.frozenFor = at, 0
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
		q.frozenFor += at.Sub(q.frozenAt)
		q.frozenAt = time.Time{}
	}
}

// ChangedAt is when the screen last changed; it names the quiet spell.
func (q *QuietDomain) ChangedAt() time.Time {
	return q.changedAt
}

// QuietFor is how long the screen has not changed, without the time spent frozen.
func (q *QuietDomain) QuietFor(now time.Time) time.Duration {
	if !q.frozenAt.IsZero() {
		now = q.frozenAt
	}
	return max(now.Sub(q.changedAt)-q.frozenFor, 0)
}
