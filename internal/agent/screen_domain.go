package agent

import (
	"log/slog"
	"strings"
	"sync"
	"time"
)

const (
	// RecentOutputLines is the most lines of an agent's output a look shows.
	RecentOutputLines = 100
	// comparisonDelay is how long after output arrived the screen is compared with what it showed before. An agent
	// that prints nothing costs no comparison.
	comparisonDelay = time.Second
	pasteStart      = "\x1b[200~"
	pasteEnd        = "\x1b[201~"
	escape          = "\x1b"
)

// AgentScreenDomain is one agent's screen as text, and how long it has been quiet. A fault while drawing never reaches
// the agent: its recent output and its quiet time are unavailable from then on, nothing else. It is safe for concurrent
// use.
type AgentScreenDomain struct {
	agentID string

	mutex sync.Mutex
	// screen is nil once the agent has ended or drawing failed.
	screen        IScreen
	drawingFailed bool
	quiet         QuietDomain
	// comparisonDue is true while a comparison is due.
	comparisonDue bool
	// lastOutput holds the recent output of an agent that has ended.
	lastOutput []string
}

// NewAgentScreenDomain opens a screen of the size for the agent.
func NewAgentScreenDomain(screens IScreenProxy, agentID string, size TerminalSizeVo) *AgentScreenDomain {
	return &AgentScreenDomain{agentID: agentID, screen: screens.Open(size), quiet: NewQuietDomain(time.Now())}
}

// drawLocked does something with the open screen and reports whether it was done; a panic closes the screen for good.
// The caller holds the mutex.
func (s *AgentScreenDomain) drawLocked(action func(screen IScreen)) (done bool) {
	screen := s.screen
	if screen == nil {
		return false
	}
	defer func() {
		if fault := recover(); fault != nil {
			slog.Error("draw an agent's screen", "agent", s.agentID, "error", fault)
			s.screen, s.drawingFailed, done = nil, true, false
			screen.Close()
		}
	}()
	action(screen)
	return true
}

// compareSoonLocked arms the comparison unless one is due already. The caller holds the mutex.
func (s *AgentScreenDomain) compareSoonLocked() {
	if s.comparisonDue || s.screen == nil {
		return
	}
	s.comparisonDue = true
	time.AfterFunc(comparisonDelay, func() {
		s.mutex.Lock()
		defer s.mutex.Unlock()
		s.comparisonDue = false
		s.drawLocked(func(screen IScreen) { s.quiet.Observe(screen.Shown(), time.Now()) })
	})
}

// Write draws the program's output.
func (s *AgentScreenDomain) Write(output []byte) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.drawLocked(func(screen IScreen) { screen.Write(output) })
	s.compareSoonLocked()
}

// Resize gives the screen the terminal's new size.
func (s *AgentScreenDomain) Resize(size TerminalSizeVo) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.quiet.Resize(time.Now())
	s.drawLocked(func(screen IScreen) { screen.Resize(size) })
	s.compareSoonLocked()
}

// Freeze stops counting quiet time.
func (s *AgentScreenDomain) Freeze() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.quiet.Freeze(time.Now())
}

// Thaw goes on counting quiet time.
func (s *AgentScreenDomain) Thaw() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.quiet.Thaw(time.Now())
}

// Quiet is how long the screen has not changed, counted from the moment given when that is later than the last change,
// and when that spell began; known is false once the agent has ended or drawing failed.
func (s *AgentScreenDomain) Quiet(notBefore time.Time) (quietFor time.Duration, since time.Time, known bool) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	since = s.quiet.SpellSince(notBefore)
	return s.quiet.QuietFor(since, time.Now()), since, s.screen != nil
}

// HasStoodStill reports whether the screen has not changed for the time given, counted from the moment given at the
// earliest. Output not compared yet counts as a change, and a screen that cannot be read never stands still.
func (s *AgentScreenDomain) HasStoodStill(notBefore time.Time, stillness time.Duration) bool {
	quietFor, _, known := s.Quiet(notBefore)
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return known && !s.comparisonDue && quietFor >= stillness
}

// recentLocked is the newest RecentOutputLines lines without the blank ones at the end. The caller holds the mutex.
func (s *AgentScreenDomain) recentLocked() (lines []string, known bool) {
	known = s.drawLocked(func(screen IScreen) {
		lines = screen.Lines()
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		lines = lines[max(len(lines)-RecentOutputLines, 0):]
	})
	return lines, known
}

// RecentOutput is the newest output as plain text, at most RecentOutputLines lines, also after the agent ended; known
// is false when drawing failed.
func (s *AgentScreenDomain) RecentOutput() (lines []string, known bool) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.screen == nil {
		return s.lastOutput, !s.drawingFailed
	}
	return s.recentLocked()
}

// Encode is the text as the program expects it typed: several lines arrive as one paste when the program asked for
// that, else each line ends with Enter as it would when typed.
func (s *AgentScreenDomain) Encode(text string) []byte {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.ContainsAny(text, "\r\n") {
		return []byte(text)
	}
	takesPastes := false
	s.drawLocked(func(screen IScreen) { takesPastes = screen.TakesPastes() })
	if takesPastes {
		// Without its escape characters the text cannot end the paste itself.
		return []byte(pasteStart + strings.ReplaceAll(text, escape, "") + pasteEnd)
	}
	return []byte(strings.ReplaceAll(text, "\n", "\r"))
}

// End keeps the recent output as text and gives the screen back.
func (s *AgentScreenDomain) End() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.lastOutput, _ = s.recentLocked()
	s.drawLocked(func(screen IScreen) { screen.Close() })
	s.screen = nil
}
