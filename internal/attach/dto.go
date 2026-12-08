package attach

// AttachDto is what a caller gives to attach to an agent.
type AttachDto struct {
	AgentID string
}

// AgentStateDto is what attach needs to know about the agent: whether it ended, and with which code.
type AgentStateDto struct {
	Exited   bool
	ExitCode *int
}

// AttachEnding tells why attach ended.
type AttachEnding int

const (
	// AttachEndingDetached means the Developer pressed the detach key; the agent keeps running.
	AttachEndingDetached AttachEnding = iota + 1
	// AttachEndingAgentExited means the agent's output ended because it exited.
	AttachEndingAgentExited
	// AttachEndingInterrupted means attach was told to quit; the agent keeps running.
	AttachEndingInterrupted
)

// AttachResultDto is how attach ended. ExitCode is set only for AttachEndingAgentExited, when the code is known.
type AttachResultDto struct {
	Ending   AttachEnding
	ExitCode *int
}
