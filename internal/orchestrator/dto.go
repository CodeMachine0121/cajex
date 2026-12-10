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
	// Workspace is new_worktree (also when empty), shared_worktree or project_folder.
	Workspace string
	// BaseBranch is only for a new worktree and may be empty: the caller's branch, else the repository's current branch
	// is used.
	BaseBranch string
	// ShareWithAgentID is only for a shared worktree: the agent of the same project whose worktree the Sub-agent joins.
	ShareWithAgentID string
	// Model is optional: one of the Developer's Allowed Models for the Sub-agent; empty keeps the Spawn Settings.
	Model string
}

// SpawnSettingsSourcesDto is where each Spawn Setting may come from when the Daemon starts: its start-up choice and
// its environment variable.
type SpawnSettingsSourcesDto struct {
	ChosenProgram        string
	EnvironmentProgram   string
	ChosenArguments      string
	EnvironmentArguments string
	// ChosenModels and EnvironmentModels are comma-separated Allowed Models.
	ChosenModels      string
	EnvironmentModels string
}

// TeamAgentDto is an agent of the caller's project as the team sees it.
type TeamAgentDto struct {
	AgentID       string
	Name          string
	Role          string
	Status        string
	ParentAgentID string
	SpawnDepth    int
	// Branch and BaseBranch are empty unless the agent was spawned into a worktree (its own or a shared one).
	Branch           string
	BaseBranch       string
	WorkingDirectory string
	// WorktreeID is the worktree the agent works in, its own or a shared one; empty for the project folder.
	WorktreeID string
	CreatedAt  time.Time
	// QueuePosition is the 1-based place in the Spawn Queue; 0 unless the agent is queued.
	QueuePosition int
	// Model is the model the spawning agent chose; empty when it chose none.
	Model string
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
	// TrustFolders marks each Claude Code agent's starting folder trusted in Claude Code's settings before it starts.
	TrustFolders bool
}

// GuardrailLimitsVo are the two limits the orchestrator enforces; 0 means no limit.
type GuardrailLimitsVo struct {
	MaxSpawnDepth        int
	MessageRatePerMinute int
}

// RateLimitWarningDto says that a project's agents hit the message rate limit.
type RateLimitWarningDto struct {
	ProjectID      string
	RefusedCount   int
	LastRefusedAt  time.Time
	LimitPerMinute int
}

// ProjectMessageDto is one message of a project as the Developer reads it.
type ProjectMessageDto struct {
	MessageID        string
	SenderAgentID    string
	SenderName       string
	RecipientAgentID string
	RecipientName    string
	Kind             MessageKind
	Body             string
	SentAt           time.Time
	Read             bool
}

// ProjectMessagesDto is a project's messages, oldest first, with its rate-limit warning when it has one.
type ProjectMessagesDto struct {
	ProjectID string
	Messages  []ProjectMessageDto
	Warning   *RateLimitWarningDto
}
