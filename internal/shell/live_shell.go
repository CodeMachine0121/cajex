package shell

import (
	"context"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

const (
	outputReadBytes = 32 * 1024
	// drainWindow bounds how long the end of a shell waits for its last output to be collected.
	drainWindow = time.Second
	// killWait bounds how long closing a shell waits for its end once it was forced to end.
	killWait = 3 * drainWindow
)

// liveShell is a shell the Daemon holds: the record, its program and its kept output. The record is read and changed
// only by heldShells, under its lock; only what never changes (its identifier, Project and place) may be read elsewhere.
type liveShell struct {
	domain     *ShellDomain
	process    agent.IRunningProcess
	scrollback *agent.ScrollbackDomain
	done       chan struct{}
	// dropped is closed when the shell's tab is closed, which ends the wait before a shell's own end is forgotten.
	dropped chan struct{}
}

// newLiveShell wraps a shell whose program has just started.
func newLiveShell(domain *ShellDomain, process agent.IRunningProcess, scrollbackCapacity int) *liveShell {
	return &liveShell{
		domain: domain, process: process, scrollback: agent.NewScrollbackDomain(scrollbackCapacity),
		done: make(chan struct{}), dropped: make(chan struct{}),
	}
}

// WaitUntilEnded pumps the shell's output into its scrollback until its program has ended, and returns the exit code
// once the end may be recorded: after forgetDelay, or as soon as the shell's tab is closed or stopBegun is.
func (s *liveShell) WaitUntilEnded(forgetDelay time.Duration, stopBegun <-chan struct{}) int {
	pumped := make(chan struct{})
	go func() {
		defer close(pumped)
		buffer := make([]byte, outputReadBytes)
		for {
			count, err := s.process.Read(buffer)
			if count > 0 {
				s.scrollback.Write(buffer[:count])
			}
			if err != nil {
				return
			}
		}
	}()

	code := s.process.Wait()
	// The shell is gone, as its terminal soon will be: whatever its session still holds is hung up, right away, while
	// the session's number is still the shell's (a job that missed the shell's own hang-up ends; a nohup job lives on).
	s.process.HangUpSession()
	select {
	case <-pumped:
	case <-time.After(drainWindow):
	}
	// Releasing the terminal waits for a reader that is still blocked (a job may hold the terminal open), so it must
	// not hold up recording that the shell ended.
	released := make(chan struct{})
	go func() {
		defer close(released)
		_ = s.process.Close()
	}()
	select {
	case <-released:
	case <-time.After(drainWindow):
	}
	// The end is only taken as the shell's own after a short wait, which a closed tab cuts short: a system shutdown ends
	// the shells a moment before the Daemon is told to stop, and those must come back.
	select {
	case <-time.After(forgetDelay):
	case <-s.dropped:
	case <-stopBegun:
	}
	return code
}

// LetWatchersGo ends the output for those who watch the shell, and the wait of those who end it.
func (s *liveShell) LetWatchersGo() {
	s.scrollback.Close()
	close(s.done)
}

// End hangs the shell up (its programs end with it) and forces it to end when it is still alive after the grace period
// or once the caller goes away. The terminal itself is released by the shell's own waiter once the shell has ended.
func (s *liveShell) End(ctx context.Context, gracePeriod time.Duration) {
	// Hang up first: an interactive shell passes the hang-up on to its jobs, so background programs end with it.
	_ = s.process.Signal(agent.ProcessSignalHangUp)
	select {
	case <-s.done:
		return
	case <-time.After(gracePeriod):
	case <-ctx.Done():
	}
	_ = s.process.Signal(agent.ProcessSignalKill)
	select {
	case <-s.done:
	case <-time.After(killWait):
	}
}
