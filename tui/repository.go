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

// IShellProxy reads and changes the terminals the Daemon keeps for the Developer.
type IShellProxy interface {
	// ListShells lists the project's terminals, oldest first.
	ListShells(ctx context.Context, projectID string) ([]ShellDto, error)
	OpenShell(ctx context.Context, request OpenShellDto) (ShellDto, error)
	CloseShell(ctx context.Context, shellID string) error
	// SendShellInput types data into the shell.
	SendShellInput(ctx context.Context, shellID string, data []byte) error
	ResizeShell(ctx context.Context, shellID string, columns, rows int) error
	// StreamShellOutput calls onOutput for every chunk until the stream ends, ctx is cancelled or an error occurs.
	StreamShellOutput(ctx context.Context, shellID string, onOutput func([]byte)) error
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

// IChangeProxy reads a Worktree's Changes and stores Viewed Marks.
type IChangeProxy interface {
	ListChanges(ctx context.Context, query ChangeQueryDto) (ChangeListDto, error)
	// GetFileChange returns the file's Changed Sections; Lines are withheld for a Large File unless IncludeLarge.
	GetFileChange(ctx context.Context, query FileChangeQueryDto) (FileChangeDto, error)
	// GetNewVersion returns every line of the file's new version, each with its new number and, for unchanged lines,
	// its old number.
	GetNewVersion(ctx context.Context, query FileChangeQueryDto) ([]DiffLineDto, error)
	MarkViewed(ctx context.Context, query ViewedQueryDto) error
	UnmarkViewed(ctx context.Context, query ViewedQueryDto) error
}

// IInputCapture is implemented by a page that sometimes owns a text input; while it does, every key except alt+1-3
// and ctrl+c goes to the page.
type IInputCapture interface {
	CapturesInput() bool
}

// ITextCursor is implemented by a page that types into a terminal; while it does, the window's cursor sits where that
// terminal's cursor is, so an input method composes text in place.
type ITextCursor interface {
	// TextCursor is the cell within the page, and false when no cursor should be shown.
	TextCursor() (CursorPositionVo, bool)
}

// IMouseWheel is implemented by a page that scrolls with the mouse wheel.
type IMouseWheel interface {
	// HandleWheel handles a turn of the wheel at a cell of the page, counted from the page's top left corner.
	HandleWheel(wheel tea.MouseWheelMsg) tea.Cmd
}

// IMousePointer is implemented by a page that the left mouse button acts on: a press, the drag that follows and the
// release, each at a cell counted from the page's top left corner (a drag may lie outside the page).
type IMousePointer interface {
	HandleMousePress(press tea.MouseClickMsg) tea.Cmd
	HandleMouseMotion(motion tea.MouseMotionMsg) tea.Cmd
	HandleMouseRelease(release tea.MouseReleaseMsg) tea.Cmd
}

// ISelectableText is a pane's text as the mouse selects it: lines of content (a screen's scrollback and the screen
// below it, a document's rows) and a view of them that scrolls.
type ISelectableText interface {
	// ViewTop is the content line on the view's first row.
	ViewTop() int
	// LineCount is how many lines the content has.
	LineCount() int
	// ScrollView moves the view by lines, negative toward the content's start, never past either end.
	ScrollView(lines int)
	// PlainLine is a content line as text without styles, one cell per column ("" past the content).
	PlainLine(index int) string
}

// HintPolicyVo is how a page wants the global hints (ctrl+p projects · …) after its own on the bottom line.
type HintPolicyVo int

// The policies: the default cuts a long line with an ellipsis.
const (
	HintsTruncate HintPolicyVo = iota
	// HintsAppendIfFit adds the global hints only when the whole line fits; otherwise it ends after the page's own.
	HintsAppendIfFit
	// HintsOnly shows the page's own hints alone.
	HintsOnly
)

// IHintPolicy is implemented by a page that wants another bottom line than the default.
type IHintPolicy interface {
	HintPolicy() HintPolicyVo
}
