package tui

import (
	"context"
	"errors"
	"os/exec"
)

// ErrDaemonUnreachable means the Daemon could not be reached at all.
var ErrDaemonUnreachable = errors.New("cannot reach the daemon")

// IDaemonProxy reads and changes the workspace held by the Daemon.
type IDaemonProxy interface {
	// Snapshot lists all projects, all agents, and the worktrees of repositoryPath ("" lists none).
	Snapshot(ctx context.Context, repositoryPath string) (WorkspaceSnapshotDto, error)
	RegisterProject(ctx context.Context, request RegisterProjectDto) error
	OpenProject(ctx context.Context, projectID string) error
	CloseProject(ctx context.Context, projectID string) error
	StartAgent(ctx context.Context, request StartAgentDto) error
	StopAgent(ctx context.Context, agentID string) error
	// Freeze pauses every agent of the project; an empty projectID freezes all projects. Thaw undoes it.
	Freeze(ctx context.Context, projectID string) error
	Thaw(ctx context.Context, projectID string) error
	// ListMessages lists the project's messages and result reports, oldest first, without marking them read.
	ListMessages(ctx context.Context, projectID string) ([]MessageDto, error)
	ClearRateLimitWarning(ctx context.Context, projectID string) error
	// StreamOutput calls onOutput for every chunk until the stream ends, ctx is cancelled or an error occurs.
	StreamOutput(ctx context.Context, agentID string, onOutput func([]byte)) error
}

// ICajexCommandProxy hands work to the cajex binary itself.
type ICajexCommandProxy interface {
	// AttachCommand is the command that opens an agent's full terminal, for tea.ExecProcess.
	AttachCommand(agentID string) *exec.Cmd
	// Merge merges a worktree and runs to completion.
	Merge(ctx context.Context, worktreeID string) (MergeResultDto, error)
}
