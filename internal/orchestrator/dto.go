package orchestrator

import (
	"time"

	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// SpawnAgentDto is what an agent asks for when it spawns a Sub-agent.
type SpawnAgentDto struct {
	Name       string
	Role       string
	TaskPrompt string
	// BaseBranch may be empty: the caller's branch, else the repository's current branch is used.
	BaseBranch string
}

// TeamAgentDto is an agent of the caller's project as the team sees it.
type TeamAgentDto struct {
	AgentID       string
	Name          string
	Role          string
	Status        string
	ParentAgentID string
	SpawnDepth    int
	// Branch and BaseBranch are empty unless the agent was spawned.
	Branch           string
	BaseBranch       string
	WorkingDirectory string
	CreatedAt        time.Time
}

// InboxMessageDto is one message handed to its recipient.
type InboxMessageDto struct {
	MessageID     string
	SenderAgentID string
	SenderName    string
	Kind          MessageKind
	Body          string
	SentAt        time.Time
}

// ReportResultDto is what a Sub-agent learns after reporting to its parent.
type ReportResultDto struct {
	MessageID     string
	ParentAgentID string
	Stats         worktree.DiffStatsDto
}

// LaunchSettingsVo says where the launch preparer finds the running Cajex program and keeps agent files.
type LaunchSettingsVo struct {
	ProgramPath         string
	HomeDirectory       string
	AgentFilesDirectory string
}
