package tui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// AgentStatus is the lifecycle state of an agent as the window shows it.
type AgentStatus string

// The lifecycle states an agent moves through.
const (
	AgentStatusStarting AgentStatus = "starting"
	AgentStatusRunning  AgentStatus = "running"
	AgentStatusExited   AgentStatus = "exited"
	AgentStatusQueued   AgentStatus = "queued"
	AgentStatusFrozen   AgentStatus = "frozen"
)

// ProjectDto is one registered project.
type ProjectDto struct {
	ProjectID string
	Name      string
	RootPath  string
	Open      bool
}

// AgentDto is one agent. ParentAgentID is empty while the Daemon does not record who started an agent.
type AgentDto struct {
	AgentID            string
	ProjectID          string
	ParentAgentID      string
	Name               string
	Status             AgentStatus
	ExitCode           *int
	CreatedAtUnixMilli int64
	// QueuePosition is the 1-based place in the project's Spawn Queue; 0 unless the agent is queued.
	QueuePosition int
}

// WorktreeDto is one worktree of the selected project.
type WorktreeDto struct {
	WorktreeID string
	Branch     string
}

// WorkspaceSnapshotDto is everything one refresh learns from the Daemon.
type WorkspaceSnapshotDto struct {
	// RepositoryPath is the repository the worktrees were listed for ("" when none were asked for).
	RepositoryPath string
	Projects       []ProjectDto
	Agents         []AgentDto
	Worktrees      []WorktreeDto
	// FrozenProjectIDs are the projects that are frozen right now.
	FrozenProjectIDs []string
	// Warnings are the projects whose agents hit the message rate limit.
	Warnings []RateLimitWarningDto
}

// RateLimitWarningDto says that a project's agents hit the message rate limit.
type RateLimitWarningDto struct {
	ProjectID    string
	RefusedCount int
}

// MessageDto is one message or result report between two agents of a project.
type MessageDto struct {
	SenderName      string
	RecipientName   string
	IsReport        bool
	Body            string
	SentAtUnixMilli int64
}

// BodyLines is the message text made safe and wrapped to the width: control and escape sequences an agent put in
// the text are dropped so it can never repaint the window.
func (m MessageDto) BodyLines(width int) []string {
	printable := strings.Map(func(character rune) rune {
		switch {
		case character == '\n':
			return character
		case character == '\t':
			return ' '
		case unicode.IsControl(character):
			return -1
		}
		return character
	}, ansi.Strip(m.Body))
	return strings.Split(ansi.Wrap(printable, max(width, 1), ""), "\n")
}

// RegisterProjectDto is the input of adding a project.
type RegisterProjectDto struct {
	Path string
	Name string
}

// StartAgentDto is the input of starting an agent.
type StartAgentDto struct {
	ProjectID        string
	WorkingDirectory string
	Command          string
	Args             []string
}

// MergeResultDto is the outcome of merging a worktree.
type MergeResultDto struct {
	Succeeded bool
	Message   string
}
