package attach

import (
	"context"
	"errors"
	"io"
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

	attached := attachedAgent{agentID: dto.AgentID, terminal: u.terminal, sessions: u.sessions, stream: stream}
	if !state.Exited {
		if err := attached.FitWindow(watchContext); err != nil {
			return AttachResultDto{}, err
		}
	}

	outputEnded := make(chan error, 1)
	detached := make(chan struct{}, 1)
	go func() { outputEnded <- attached.ShowOutput() }()
	go func() {
		if attached.ForwardKeystrokes(watchContext) {
			detached <- struct{}{}
		}
	}()
	go attached.FollowWindowSize(watchContext)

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
