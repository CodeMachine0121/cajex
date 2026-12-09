package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"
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
	// SendInput types data into the agent's terminal.
	SendInput(ctx context.Context, agentID string, data []byte) error
	// ResizeAgent gives the agent's terminal a new size.
	ResizeAgent(ctx context.Context, agentID string, columns, rows int) error
	// ChangeCounts sums each worktree's Diff Summary; a worktree that fails is left out of the result.
	ChangeCounts(ctx context.Context, worktreeIDs []string) (map[string]ChangeCountsVo, error)
}

// ICajexCommandProxy hands work to the cajex binary itself.
type ICajexCommandProxy interface {
	// Merge merges a worktree and runs to completion.
	Merge(ctx context.Context, worktreeID string) (MergeResultDto, error)
}

// PageTargetVo says why a page was opened: the worktree and agent the Developer was looking at. The zero value is a
// plain page switch.
type PageTargetVo struct {
	WorktreeID string
	AgentID    string
}

// IPage is one page of the window: the frame owns the top bar, the bottom line, the overlays and key routing; a page
// owns everything between the top bar and the bottom line.
type IPage interface {
	// Title is the page's name in the top bar.
	Title() string
	// Show makes the page visible.
	Show(target PageTargetVo) tea.Cmd
	// Hide makes the page stop being visible; typing ends.
	Hide() tea.Cmd
	// Update handles every message that is not a key: workspace changes, window size and the page's own messages.
	Update(msg tea.Msg) tea.Cmd
	// HandleKey handles keys that belong to the page, and keys typed into an agent while the page is typing.
	HandleKey(key tea.KeyPressMsg) tea.Cmd
	// HandlePaste handles pasted text while the page is typing.
	HandlePaste(text string) tea.Cmd
	// Typing says whether every key goes to an agent, and which one.
	Typing() (name string, typing bool)
	// StopTyping ends typing; the agent keeps running.
	StopTyping() tea.Cmd
	// RunAction runs a command-palette entry that acts on the page's focus; false when the page has no such action.
	RunAction(id string) (tea.Cmd, bool)
	// KeyHints are the keys that work right now on this page.
	KeyHints() []KeyHintVo
	// HelpKeys are all keys of the page.
	HelpKeys() []KeyHintVo
	// View draws exactly width × height cells.
	View(width, height int) string
}
