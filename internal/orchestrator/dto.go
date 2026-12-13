package orchestrator

import (
	"time"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// SpawnAgentDto is what an agent asks for when it spawns a Sub-agent.
type SpawnAgentDto struct {
	Name       string
	Role       string
	TaskPrompt string
	// Workspace is new_worktree (also when empty), shared_worktree or project_folder.
	Workspace string
	// BaseBranch is only for a new worktree and may be empty: the caller's branch when the caller works in a worktree of
	// the same repository, else the branch the repository is on.
	BaseBranch string
	// Place is only for a new worktree and may be empty (where the caller works): a folder inside the Project, absolute
	// or relative to the Project Folder, whose repository the worktree is cut from.
	Place string
	// Branch is only for a new worktree and may be empty (a branch made up under "cajex/").
	Branch string
	// ShareWithAgentID is only for a shared worktree: the agent of the same project whose worktree the Sub-agent joins.
	ShareWithAgentID string
	// Model is optional: one of the Allowed Models of the chosen Agent Program; empty keeps the Developer's options.
	Model string
	// Program is optional: the Agent Program's id; empty is the Default Agent Program.
	Program string
	// PermissionLevel is optional: empty is the program's highest level above neither auto nor the caller's own.
	PermissionLevel string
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
	// Repository is the Repository Place of the repository the agent works in; empty when it works in none.
	Repository string
	// Program is the Agent Program's id; PermissionLevel the level the agent runs at.
	Program         string
	PermissionLevel string
	// TurnReminder is false for a Degraded Agent.
	TurnReminder bool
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
	// TrustFolders marks each agent's starting folder trusted, for every Agent Program that asks, before it starts.
	TrustFolders bool
}

// ProgramLaunchDto is what an Agent Program's proxy needs to turn one agent's launch into what its program takes.
type ProgramLaunchDto struct {
	AgentID string
	// Token is the agent's Agent Token: it may reach the program only through its environment or owner-only files.
	Token string
	// CajexProgram is the absolute place of the running cajex program (its "mcp" and "inbox --hook" commands).
	CajexProgram string
	CajexHome    string
	// AgentFilesFolder is the agent's own owner-only folder (<home>/agents/<id>/), removed when the agent ends.
	AgentFilesFolder string
	WorkingDirectory string
	// Environment is the agent's own extra settings, which its program sees on top of the Daemon's environment.
	Environment map[string]string
	// Options are the agent's own options: the Developer's options for its program, then a Root Agent's own.
	Options         []string
	Model           string
	PermissionLevel agentprogram.PermissionLevel
	// Task is a Sub-agent's first message; empty for a Root Agent.
	Task string
	// TrustFolders asks the proxy to mark the working directory trusted when its program asks about folder trust.
	TrustFolders bool
	// ProgramSessionID is the remembered conversation identifier of a Resumable program; empty on first launch.
	ProgramSessionID string
	// Resume is true when continuing ProgramSessionID without repeating Task.
	Resume bool
}

// ProgramLaunchAdditionsDto is what a proxy makes of the start: the program's whole argument list (the agent's options
// in the program's frame), settings overlaid on the environment and, for a Resumable program, its ProgramSessionID.
type ProgramLaunchAdditionsDto struct {
	Arguments        []string
	Environment      map[string]string
	ProgramSessionID string
}

// ProgramSessionFindingStatus is what an Agent Program proxy reports when asked for an agent's discovered session.
type ProgramSessionFindingStatus string

const (
	ProgramSessionNotYet    ProgramSessionFindingStatus = "not_yet"
	ProgramSessionFound     ProgramSessionFindingStatus = "found"
	ProgramSessionAmbiguous ProgramSessionFindingStatus = "ambiguous"
)

// ProgramSessionFindingVo is the answer of IAgentProgramProxy.FindSession.
type ProgramSessionFindingVo struct {
	Status    ProgramSessionFindingStatus
	SessionID string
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
