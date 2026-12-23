package agent

import (
	"slices"
	"sync"
)

// EndedOutputVo is what is kept of an ended agent's output: the raw newest output and its screen as text.
type EndedOutputVo struct {
	Scrollback *ScrollbackDomain
	Screen     *AgentScreenDomain
}

// EndedOutputsDomain keeps the output of the most recently ended agents only, so a long-running daemon does not grow
// without limit. It is not safe for concurrent use; its owner guards it.
type EndedOutputsDomain struct {
	capacity int
	// order lists the kept agents oldest ended first.
	order []string
	byID  map[string]EndedOutputVo
}

// NewEndedOutputsDomain keeps the output of at most capacity ended agents.
func NewEndedOutputsDomain(capacity int) *EndedOutputsDomain {
	return &EndedOutputsDomain{capacity: capacity, byID: map[string]EndedOutputVo{}}
}

// Keep remembers the output of an agent that just ended and drops the oldest kept outputs beyond the capacity.
func (e *EndedOutputsDomain) Keep(id string, output EndedOutputVo) {
	if _, kept := e.byID[id]; kept {
		e.order = slices.DeleteFunc(e.order, func(candidate string) bool { return candidate == id })
	}
	e.byID[id] = output
	e.order = append(e.order, id)
	for len(e.order) > e.capacity {
		delete(e.byID, e.order[0])
		e.order = e.order[1:]
	}
}

// Find returns the kept output of an ended agent.
func (e *EndedOutputsDomain) Find(id string) (EndedOutputVo, bool) {
	output, kept := e.byID[id]
	return output, kept
}

// ScrollbackDomain keeps the newest output of one agent and fans live output out to its watchers.
type ScrollbackDomain struct {
	mutex    sync.Mutex
	capacity int
	ring     []byte
	start    int
	watchers map[*WatchDomain]struct{}
	closed   bool
}

// NewScrollbackDomain creates an empty scrollback that keeps at most capacity bytes.
func NewScrollbackDomain(capacity int) *ScrollbackDomain {
	return &ScrollbackDomain{capacity: capacity, watchers: map[*WatchDomain]struct{}{}}
}

// Write keeps the output (dropping the oldest bytes past capacity) and hands a copy to every watcher.
// A watcher whose buffer is full is disconnected with ErrWatcherTooSlow instead of slowing the others.
func (s *ScrollbackDomain) Write(p []byte) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.closed {
		return
	}
	switch room := s.capacity - len(s.ring); {
	case len(p) >= s.capacity:
		s.ring = append(s.ring[:0], p[len(p)-s.capacity:]...)
		s.start = 0
	case room >= len(p):
		s.ring = append(s.ring, p...)
	default:
		s.ring = append(s.ring, p[:room]...)
		overflow := p[room:]
		copied := copy(s.ring[s.start:], overflow)
		copy(s.ring, overflow[copied:])
		s.start = (s.start + len(overflow)) % s.capacity
	}
	for watcher := range s.watchers {
		chunk := append([]byte(nil), p...)
		select {
		case watcher.output <- chunk:
		default:
			watcher.err = ErrWatcherTooSlow
			close(watcher.output)
			delete(s.watchers, watcher)
		}
	}
}

// Watch returns the output kept so far and a watcher for what comes next, with no gap and no duplicate between them.
// Watching a closed scrollback returns the replay and an already ended watcher.
func (s *ScrollbackDomain) Watch() ([]byte, *WatchDomain) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	replay := append(append([]byte(nil), s.ring[s.start:]...), s.ring[:s.start]...)
	watcher := &WatchDomain{scrollback: s, output: make(chan []byte, watcherBufferChunks)}
	if s.closed {
		close(watcher.output)
		return replay, watcher
	}
	s.watchers[watcher] = struct{}{}
	return replay, watcher
}

// Close ends every watcher; the kept output stays available for later watchers.
func (s *ScrollbackDomain) Close() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	for watcher := range s.watchers {
		close(watcher.output)
		delete(s.watchers, watcher)
	}
}

// WatchDomain is one watcher following an agent's live output.
type WatchDomain struct {
	scrollback *ScrollbackDomain
	output     chan []byte
	err        error
}

// Output delivers live chunks and is closed when the agent exits, the watcher stops or it falls behind.
func (w *WatchDomain) Output() <-chan []byte {
	return w.output
}

// Err explains why Output was closed: ErrWatcherTooSlow, or nil for a normal end. Read it after Output is closed.
func (w *WatchDomain) Err() error {
	w.scrollback.mutex.Lock()
	defer w.scrollback.mutex.Unlock()
	return w.err
}

// Stop leaves the watch; it never affects the agent.
func (w *WatchDomain) Stop() {
	w.scrollback.mutex.Lock()
	defer w.scrollback.mutex.Unlock()
	if _, watching := w.scrollback.watchers[w]; watching {
		delete(w.scrollback.watchers, w)
		close(w.output)
	}
}
