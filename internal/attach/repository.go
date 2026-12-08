package attach

import "context"

// ITerminalProxy is the Developer's own terminal.
type ITerminalProxy interface {
	IsTerminal() bool
	// MakeRaw passes every key through untouched; restore puts the terminal back and may be called more than once.
	MakeRaw() (restore func() error, err error)
	Size() (TerminalSizeVo, error)
	// Resizes sends one size per window resize until the context ends, then closes the channel.
	Resizes(ctx context.Context) <-chan TerminalSizeVo
	// Read reads the Developer's keystrokes.
	Read(p []byte) (int, error)
	// Write shows output on the terminal.
	Write(p []byte) (int, error)
}

// IOutputStream is the live output of one agent.
type IOutputStream interface {
	// Receive returns io.EOF when the agent's output ended normally.
	Receive() ([]byte, error)
	Close() error
}

// IAgentSessionProxy is the daemon's view of one agent's terminal session.
type IAgentSessionProxy interface {
	// Describe returns ErrAgentNotFound for an unknown agent and ErrDaemonUnreachable when the daemon is away.
	Describe(ctx context.Context, agentID string) (AgentStateDto, error)
	// Watch replays the recent output, then follows the live output.
	Watch(ctx context.Context, agentID string) (IOutputStream, error)
	// SendInput and Resize return ErrAgentNotRunning once the agent has exited.
	SendInput(ctx context.Context, agentID string, data []byte) error
	Resize(ctx context.Context, agentID string, size TerminalSizeVo) error
}
