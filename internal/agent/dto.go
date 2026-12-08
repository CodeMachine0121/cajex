package agent

import "time"

// StartAgentDto is what a client asks for when starting an agent.
type StartAgentDto struct {
	ProjectID        string
	Name             string
	WorkingDirectory string
	Command          string
	Arguments        []string
	Environment      map[string]string
	// Size is nil when the client did not choose one.
	Size *TerminalSizeVo
}

// AgentDto is the agent as clients see it.
type AgentDto struct {
	ID               string
	ProjectID        string
	Name             string
	WorkingDirectory string
	Command          string
	Arguments        []string
	Status           AgentStatus
	ExitCode         *int
	ExitReason       ExitReason
	CreatedAt        time.Time
	ExitedAt         *time.Time
}

// ProcessSpecDto is what the process proxy needs to start a program.
type ProcessSpecDto struct {
	Command          string
	Arguments        []string
	WorkingDirectory string
	// Environment holds the extra settings only; the proxy adds them to the daemon's own environment.
	Environment map[string]string
	Size        TerminalSizeVo
}
