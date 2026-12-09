package attach

import (
	"context"
	"errors"
	"io"
	"slices"
)

// AttachUseCase makes the Developer's terminal the terminal of one running agent until the Developer detaches,
// the agent exits, the daemon is lost or attach is told to quit.
type AttachUseCase struct {
	terminal ITerminalProxy
	sessions IAgentSessionProxy
}

// NewAttachUseCase creates the use case around the Developer's terminal and the daemon's agent sessions.
func NewAttachUseCase(terminal ITerminalProxy, sessions IAgentSessionProxy) *AttachUseCase {
	return &AttachUseCase{terminal: terminal, sessions: sessions}
}

// Attach returns how attach ended. The terminal is back to its original settings on every way out, and the agent is
// never stopped. The goroutine that reads keystrokes may stay blocked in the terminal after Attach returns; the
// process is about to exit.
func (u *AttachUseCase) Attach(ctx context.Context, dto AttachDto) (AttachResultDto, error) {
	if !u.terminal.IsTerminal() {
		return AttachResultDto{}, ErrNotATerminal
	}
	state, err := u.sessions.Describe(ctx, dto.AgentID)
	if err != nil {
		return AttachResultDto{}, err
	}
	restore, err := u.terminal.MakeRaw()
	if err != nil {
		return AttachResultDto{}, err
	}
	defer func() { _ = restore() }()

	watchContext, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := u.sessions.Watch(watchContext, dto.AgentID)
	if err != nil {
		return AttachResultDto{}, err
	}
	defer func() { _ = stream.Close() }()

	if !state.Exited {
		size, err := u.terminal.Size()
		if err != nil {
			return AttachResultDto{}, err
		}
		if err := u.sessions.Resize(watchContext, dto.AgentID, size); err != nil && !errors.Is(err, ErrAgentNotRunning) {
			return AttachResultDto{}, err
		}
	}

	outputEnded := make(chan error, 1)
	detached := make(chan struct{}, 1)
	go u.showOutput(stream, outputEnded)
	go u.forwardKeystrokes(watchContext, dto.AgentID, detached)
	go u.followWindowSize(watchContext, dto.AgentID)

	select {
	case <-detached:
		return AttachResultDto{Ending: AttachEndingDetached}, nil
	case <-ctx.Done():
		return AttachResultDto{Ending: AttachEndingInterrupted}, nil
	case endedWith := <-outputEnded:
		if ctx.Err() != nil {
			return AttachResultDto{Ending: AttachEndingInterrupted}, nil
		}
		if errors.Is(endedWith, ErrTerminalWriteFailed) {
			return AttachResultDto{}, ErrTerminalWriteFailed
		}
		if !errors.Is(endedWith, io.EOF) {
			return AttachResultDto{}, ErrConnectionLost
		}
		// The agent's record says exited before its output stream ends, so one look is enough.
		final, err := u.sessions.Describe(context.WithoutCancel(ctx), dto.AgentID)
		if err != nil {
			return AttachResultDto{}, err
		}
		return AttachResultDto{Ending: AttachEndingAgentExited, ExitCode: final.ExitCode}, nil
	}
}

// showOutput copies the agent's output to the terminal and reports why it stopped.
func (u *AttachUseCase) showOutput(stream IOutputStream, ended chan<- error) {
	for {
		data, err := stream.Receive()
		if err != nil {
			ended <- err
			return
		}
		if _, err := u.terminal.Write(data); err != nil {
			ended <- errors.Join(ErrTerminalWriteFailed, err)
			return
		}
	}
}

// forwardKeystrokes sends every keystroke before the detach key to the agent and signals the detach key.
// Keystrokes for an agent that just exited are dropped.
func (u *AttachUseCase) forwardKeystrokes(ctx context.Context, agentID string, detached chan<- struct{}) {
	filter := NewKeystrokeFilterDomain()
	buffer := make([]byte, 4096)
	for {
		count, err := u.terminal.Read(buffer)
		if count > 0 {
			forward, detach := filter.Filter(buffer[:count])
			if len(forward) > 0 {
				_ = u.sessions.SendInput(ctx, agentID, slices.Clone(forward))
			}
			if detach {
				detached <- struct{}{}
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// followWindowSize gives the agent the new size every time the Developer's window changes.
func (u *AttachUseCase) followWindowSize(ctx context.Context, agentID string) {
	for size := range u.terminal.Resizes(ctx) {
		// An agent that just exited takes no size; the session ends through its output.
		_ = u.sessions.Resize(ctx, agentID, size)
	}
}
