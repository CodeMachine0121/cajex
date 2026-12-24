package review

// LoadDomain is one kind of question to the Daemon of which only the latest answer counts.
type LoadDomain struct {
	generation int
	running    bool
}

// Begin counts a new question, which makes the answers to all earlier ones stale; the answer carries the generation.
func (l *LoadDomain) Begin() int {
	l.generation++
	l.running = true
	return l.generation
}

// IsLatest is true for the generation of the latest question.
func (l *LoadDomain) IsLatest(generation int) bool { return generation == l.generation }

// End takes the answer to a question; false when it is stale.
func (l *LoadDomain) End(generation int) bool {
	if !l.IsLatest(generation) {
		return false
	}
	l.running = false
	return true
}

// Cancel makes the answer that is on its way stale.
func (l *LoadDomain) Cancel() {
	l.generation++
	l.running = false
}

// IsRunning is true while the latest question has no answer.
func (l *LoadDomain) IsRunning() bool { return l.running }
