package attach

import (
	"context"
	"errors"
	"slices"
)

// attachedAgent is the agent the Developer's terminal stands for, with the stream of its output.
type attachedAgent struct {
	agentID  string
	terminal ITerminalProxy
	sessions IAgentSessionProxy
	stream   IOutputStream
}

// FitWindow gives the agent the size of the Developer's window; an agent that just exited takes none.
func (a attachedAgent) FitWindow(ctx context.Context) error {
	size, err := a.terminal.Size()
	if err != nil {
		return err
	}
	if err := a.sessions.Resize(ctx, a.agentID, size); !errors.Is(err, ErrAgentNotRunning) {
		return err
	}
	return nil
}

// ShowOutput copies the agent's output to the terminal and returns why it stopped.
func (a attachedAgent) ShowOutput() error {
	for {
		data, err := a.stream.Receive()
		if err != nil {
			return err
		}
		if _, err := a.terminal.Write(data); err != nil {
			return errors.Join(ErrTerminalWriteFailed, err)
		}
	}
}

// ForwardKeystrokes sends every keystroke before the detach key to the agent; it returns true at the detach key, false
// when the terminal has no more keystrokes. Keystrokes for an agent that just exited are dropped.
func (a attachedAgent) ForwardKeystrokes(ctx context.Context) (detached bool) {
	filter := NewKeystrokeFilterDomain()
	buffer := make([]byte, 4096)
	for {
		count, err := a.terminal.Read(buffer)
		if count > 0 {
			forward, detach := filter.Filter(buffer[:count])
			if len(forward) > 0 {
				_ = a.sessions.SendInput(ctx, a.agentID, slices.Clone(forward))
			}
			if detach {
				return true
			}
		}
		if err != nil {
			return false
		}
	}
}

// FollowWindowSize gives the agent the new size every time the Developer's window changes.
func (a attachedAgent) FollowWindowSize(ctx context.Context) {
	for size := range a.terminal.Resizes(ctx) {
		// An agent that just exited takes no size; the session ends through its output.
		_ = a.sessions.Resize(ctx, a.agentID, size)
	}
}
