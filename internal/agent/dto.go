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
	// ParentAgentID, SpawnDepth and Role are set only by the orchestrator; a root agent leaves them empty.
	ParentAgentID string
	SpawnDepth    int
	Role          string
	// Model is set only by the orchestrator: the model the spawning agent chose, already in Arguments; recorded only.
	Model string
	// QueueWhenFull is set only by the orchestrator: a full project makes the agent wait instead of refusing it.
	QueueWhenFull bool
}

// FreezeDto names what to freeze or thaw: one project (id or name) or all of them, never both.
type FreezeDto struct {
	ProjectReference string
	All              bool
}

// FreezeResultDto says which projects were frozen or thawed and how many agents changed state.
type FreezeResultDto struct {
	ProjectIDs []string
	AgentCount int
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
	ParentAgentID    string
	SpawnDepth       int
	Role             string
	// QueuePosition is the 1-based place in the Spawn Queue; 0 unless the agent is queued.
	QueuePosition int
	// Model is the model the spawning agent chose; empty when it chose none.
	Model string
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

// LaunchDto tells the launch preparer which agent is about to start.
type LaunchDto struct {
	AgentID    string
	ProjectID  string
	SpawnDepth int
	Command    string
	// WorkingDirectory is the folder the agent starts in.
	WorkingDirectory string
	// Environment is the agent's own extra settings, which its program sees on top of the Daemon's environment.
	Environment map[string]string
}

// LaunchAdditionsDto is what the launch preparer adds to a start: settings overlaid on the agent's environment and
// arguments placed before the agent's own. Additions are never stored with the agent.
type LaunchAdditionsDto struct {
	Environment map[string]string
	Arguments   []string
}
