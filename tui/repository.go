package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// ErrDaemonUnreachable means the Daemon could not be reached at all; every proxy of the window wraps it then.
var ErrDaemonUnreachable = rpcerror.ErrUnreachable

// IWindowProxy reads and changes what the window shows of the Daemon: projects, agents, worktrees and messages.
type IWindowProxy interface {
	// Overview lists all projects and agents, and what waits for the Developer in any project.
	Overview(ctx context.Context) (window.WindowOverviewDto, error)
	// ProjectDetails lists the Boards, worktrees and repositories of the project.
	ProjectDetails(ctx context.Context, projectID string) (window.ProjectDetailsDto, error)
	RegisterProject(ctx context.Context, request window.RegisterProjectDto) error
	OpenProject(ctx context.Context, projectID string) error
	CloseProject(ctx context.Context, projectID string) error
	UnregisterProject(ctx context.Context, projectID string) error
	ResumeProject(ctx context.Context, projectID string) (window.ResumeProjectDto, error)
	StartAgent(ctx context.Context, request window.StartAgentDto) error
	// ListAgentPrograms lists the supported Agent Programs in picker order, with whether each is installed.
	ListAgentPrograms(ctx context.Context) ([]window.AgentProgramDto, error)
	// Freeze pauses every agent of the project; an empty projectID freezes all projects. Thaw undoes it.
	Freeze(ctx context.Context, projectID string) error
	Thaw(ctx context.Context, projectID string) error
	// ListMessages lists the project's messages and result reports, oldest first, without marking them read.
	ListMessages(ctx context.Context, projectID string) ([]window.MessageDto, error)
	ClearRateLimitWarning(ctx context.Context, projectID string) error
	// MergeWorktree merges a worktree into its base branch as one change; a conflict is an outcome, not an error.
	MergeWorktree(ctx context.Context, worktreeID string) (window.MergeOutcomeDto, error)
	// AnswerRemoval approves or refuses a worktree removal an agent asked for.
	AnswerRemoval(ctx context.Context, requestID string, approved bool) error
	// OpenBoard opens a new Board in the project and returns it.
	OpenBoard(ctx context.Context, projectID, name string) (window.BoardDto, error)
	// CloseBoard closes the exact open Board identified by boardID in the project and stops every live or queued agent on it.
	CloseBoard(ctx context.Context, projectID, boardID string) error
}

// IRemoteProxy reads and changes Tailscale remote access, one-time pairing codes, and paired devices on the Daemon.
type IRemoteProxy interface {
	GetRemoteStatus(ctx context.Context) (window.RemoteStatusDto, error)
	EnableRemote(ctx context.Context) (window.RemoteStatusDto, error)
	DisableRemote(ctx context.Context) (window.RemoteStatusDto, error)
	CreatePairingCode(ctx context.Context, ttlSeconds uint32) (window.PairingCodeDto, error)
	ListPairedDevices(ctx context.Context) ([]window.PairedDeviceDto, error)
	RevokePairedDevice(ctx context.Context, deviceID string) error
	RevokeAllPairedDevices(ctx context.Context) (uint32, error)
}

// IPage is one page of the window: the frame owns the top bar, the bottom line, the pop-ups and key routing; a page
// owns everything between the top bar and the bottom line.
type IPage interface {
	// Title is the page's name in the top bar.
	Title() string
	// Show makes the page visible.
	Show(target page.TargetVo) tea.Cmd
	// Hide makes the page stop being visible; typing ends.
	Hide() tea.Cmd
	// Update handles every message that is not a key: window changes, window size and the page's own messages.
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
	KeyHints() []page.KeyHintVo
	// HelpKeys are all keys of the page.
	HelpKeys() []page.KeyHintVo
	// View draws exactly width × height cells.
	View(width, height int) string
}

// IPopUp is what is open over the page. It gets what it does as functions when it is made.
type IPopUp interface {
	// Focus says which keys still work everywhere while it is open.
	Focus() FocusVo
	// KeyHints are the keys that work right now in it.
	KeyHints() []page.KeyHintVo
	// HandleKey handles a key and says whether it answered the pop-up, which then closes.
	HandleKey(key tea.KeyPressMsg) (page.PopUpAnswerVo, tea.Cmd)
	// View draws it for a page of width x height cells.
	View(width, height int) []string
}

// IPopUpPaste is implemented by a pop-up with a text input.
type IPopUpPaste interface {
	HandlePaste(paste tea.PasteMsg) tea.Cmd
}

// IPopUpPlacement is implemented by a pop-up that is not drawn in the middle of the page.
type IPopUpPlacement interface {
	Placement() canvas.PlacementVo
}

// IPopUpFollower is implemented by a pop-up that shows what a refresh brings.
type IPopUpFollower interface {
	Follow(boards []window.BoardDto, messages []window.MessageDto)
}

// IPopUpPointer is implemented by a pop-up the mouse acts on, at cells counted from the top left corner of the page.
type IPopUpPointer interface {
	// HandleMousePress handles a press while the page is width x height cells.
	HandleMousePress(press tea.MouseClickMsg, width, height int) tea.Cmd
	HandleMouseMotion(motion tea.MouseMotionMsg) tea.Cmd
	HandleMouseRelease(release tea.MouseReleaseMsg) tea.Cmd
}

// IClosable is implemented by a page that holds resources (streams, emulators) the window releases when it quits.
type IClosable interface {
	Close()
}

// IInputCapture is implemented by a page that sometimes owns a text input; while it does, every key except alt+1-3
// and ctrl+c goes to the page.
type IInputCapture interface {
	CapturesInput() bool
}

// IPopUpOwner is implemented by a page that shows pop-ups of its own; while one is open the frame opens none over it.
type IPopUpOwner interface {
	HasPopUpOpen() bool
}

// ITextCursor is implemented by a page that types into a terminal; while it does, the window's cursor sits where that
// terminal's cursor is, so an input method composes text in place.
type ITextCursor interface {
	// TextCursor is the cell within the page and whether the terminal hid its cursor there, and false when there is no
	// cell to put the window's cursor on.
	TextCursor() (canvas.TextCursorVo, bool)
}

// ICursorVisibility says whether the window's cursor, placed on the cell a terminal's input method composes at, has
// to stay hidden because the program in that terminal draws a cursor of its own.
type ICursorVisibility interface {
	CursorHidden() bool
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

// IHintPolicy is implemented by a page that wants another bottom line than the default.
type IHintPolicy interface {
	HintPolicy() page.HintPolicyVo
}

// IBoardPage is the page that shows the Boards; the frame reads the shown one, adds a new one and lists the agents to go
// to.
type IBoardPage interface {
	IPage
	ShownBoard() (window.BoardDto, bool)
	AddAndShowBoard(board window.BoardDto) tea.Cmd
	// AgentChoices are the agents of every Board, each Board from top to bottom of its tree, the shown Board first.
	AgentChoices() []window.AgentChoiceDto
}
