package agents

import (
	"context"

	"github.com/CodeMachine0121/cajex/tui/window"
)

// IAgentProxy follows, types into, sizes and stops the agents the Agents page shows, and counts their worktrees' changes.
type IAgentProxy interface {
	StopAgent(ctx context.Context, agentID string) error
	ResumeAgent(ctx context.Context, agentID string) error
	// StreamOutput calls onOutput for every chunk until the stream ends, ctx is cancelled or an error occurs.
	StreamOutput(ctx context.Context, agentID string, onOutput func([]byte)) error
	// SendInput types data into the agent's terminal.
	SendInput(ctx context.Context, agentID string, data []byte) error
	// ResizeAgent gives the agent's terminal a new size.
	ResizeAgent(ctx context.Context, agentID string, columns, rows int) error
	// ChangeCounts totals each worktree's Changes (committed, uncommitted and new files); a worktree that fails is left
	// out of the result.
	ChangeCounts(ctx context.Context, projectID string, worktreeIDs []string) (map[string]window.ChangeCountsVo, error)
}
