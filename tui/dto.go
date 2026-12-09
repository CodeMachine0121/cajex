package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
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
	// CurrentBranch is the branch checked out in the project folder; empty when unknown or detached.
	CurrentBranch string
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
	// WorkingDirectory is the folder the agent works in: the project folder or one of its worktrees.
	WorkingDirectory string
	// ExitedAtUnixMilli is 0 while the agent has not exited.
	ExitedAtUnixMilli int64
}

// StatusWord is the status as a tile title shows it: RUN, START, QUEUE #n, FROZEN, EXIT n (EXIT when the code is unknown).
func (a AgentDto) StatusWord() string {
	switch a.Status {
	case AgentStatusRunning:
		return "RUN"
	case AgentStatusStarting:
		return "START"
	case AgentStatusQueued:
		return fmt.Sprintf("QUEUE #%d", a.QueuePosition)
	case AgentStatusFrozen:
		return "FROZEN"
	}
	if a.ExitCode == nil {
		return "EXIT"
	}
	return fmt.Sprintf("EXIT %d", *a.ExitCode)
}

// StatusStyle is the colour of the status word: emerald running, amber starting or queued, cyan frozen, rose for a
// failing exit, muted for a clean one.
func (a AgentDto) StatusStyle() lipgloss.Style {
	switch a.Status {
	case AgentStatusRunning:
		return styleEmerald
	case AgentStatusStarting, AgentStatusQueued:
		return styleAmber
	case AgentStatusFrozen:
		return styleCyan
	}
	if a.ExitCode != nil && *a.ExitCode != 0 {
		return styleRose
	}
	return styleMuted
}

// StatusDot is ● in the status colour, ○ once the agent ended.
func (a AgentDto) StatusDot() string {
	if a.Status == AgentStatusExited {
		return styleMuted.Render("○")
	}
	return a.StatusStyle().Render("●")
}

// WorktreeDto is one worktree of the current project.
type WorktreeDto struct {
	WorktreeID   string
	Branch       string
	CheckoutPath string
	// OwnerName is the agent the worktree was made for; BaseBranch the branch it was made from.
	OwnerName  string
	BaseBranch string
}

// ChangeCountsVo is how many lines a worktree's saved work added and removed.
type ChangeCountsVo struct {
	Added   int
	Removed int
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
	var sanitizer terminaltext.TerminalTextSanitizer
	return strings.Split(ansi.Wrap(sanitizer.Sanitize(m.Body), max(width, 1), ""), "\n")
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

// DisplayName is the project's name made safe to draw: escape and control sequences are dropped so a name can never
// repaint the window.
func (p ProjectDto) DisplayName() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(p.Name)
}

// DisplayName is the agent's name made safe to draw: escape and control sequences are dropped so a name can never
// repaint the window.
func (a AgentDto) DisplayName() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(a.Name)
}

// SenderDisplayName is the sender's name made safe to draw.
func (m MessageDto) SenderDisplayName() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(m.SenderName)
}

// RecipientDisplayName is the recipient's name made safe to draw.
func (m MessageDto) RecipientDisplayName() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(m.RecipientName)
}

// ShellDto is one terminal of a project: a shell the Developer owns, kept by the Daemon.
type ShellDto struct {
	ShellID   string
	ProjectID string
	// Name is the Terminal Name: "main", "auth-worker", "main (2)".
	Name string
	// WorktreeID is empty for a terminal in the project folder.
	WorktreeID       string
	WorkingDirectory string
	Exited           bool
}

// OpenShellDto is the input of opening a terminal; an empty WorktreeID opens it in the project folder.
type OpenShellDto struct {
	ProjectID  string
	WorktreeID string
	Columns    int
	Rows       int
}

// DisplayName is the terminal's name made safe to draw: escape and control sequences are dropped so a name can never
// repaint the window.
func (s ShellDto) DisplayName() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(s.Name)
}

// TabLabel is what the terminal's tab reads: its name, and "· exited" once its shell ended.
func (s ShellDto) TabLabel() string {
	if s.Exited {
		return s.DisplayName() + " · exited"
	}
	return s.DisplayName()
}
