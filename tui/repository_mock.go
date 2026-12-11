package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// MockWindowProxy is a testify mock of IWindowProxy.
type MockWindowProxy struct {
	mock.Mock
}

func (m *MockWindowProxy) Snapshot(ctx context.Context, projectID string) (window.WindowSnapshotDto, error) {
	args := m.Called(ctx, projectID)
	return args.Get(0).(window.WindowSnapshotDto), args.Error(1)
}

func (m *MockWindowProxy) RegisterProject(ctx context.Context, request window.RegisterProjectDto) error {
	return m.Called(ctx, request).Error(0)
}

func (m *MockWindowProxy) OpenProject(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockWindowProxy) CloseProject(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockWindowProxy) StartAgent(ctx context.Context, request window.StartAgentDto) error {
	return m.Called(ctx, request).Error(0)
}

func (m *MockWindowProxy) ListAgentPrograms(ctx context.Context) ([]window.AgentProgramDto, error) {
	args := m.Called(ctx)
	programs, _ := args.Get(0).([]window.AgentProgramDto)
	return programs, args.Error(1)
}

func (m *MockWindowProxy) Freeze(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockWindowProxy) Thaw(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockWindowProxy) ListMessages(ctx context.Context, projectID string) ([]window.MessageDto, error) {
	args := m.Called(ctx, projectID)
	messages, _ := args.Get(0).([]window.MessageDto)
	return messages, args.Error(1)
}

func (m *MockWindowProxy) ClearRateLimitWarning(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockWindowProxy) MergeWorktree(ctx context.Context, worktreeID string) (window.MergeOutcomeDto, error) {
	args := m.Called(ctx, worktreeID)
	return args.Get(0).(window.MergeOutcomeDto), args.Error(1)
}

// MockPage is a mock IPage.
type MockPage struct {
	mock.Mock
}

func (m *MockPage) Title() string { return m.Called().String(0) }

func (m *MockPage) Show(target page.TargetVo) tea.Cmd { return cmdOf(m.Called(target)) }

func (m *MockPage) Hide() tea.Cmd { return cmdOf(m.Called()) }

func (m *MockPage) Update(msg tea.Msg) tea.Cmd { return cmdOf(m.Called(msg)) }

func (m *MockPage) HandleKey(key tea.KeyPressMsg) tea.Cmd { return cmdOf(m.Called(key)) }

func (m *MockPage) HandlePaste(text string) tea.Cmd { return cmdOf(m.Called(text)) }

func (m *MockPage) Typing() (string, bool) {
	args := m.Called()
	return args.String(0), args.Bool(1)
}

func (m *MockPage) StopTyping() tea.Cmd { return cmdOf(m.Called()) }

func (m *MockPage) RunAction(id string) (tea.Cmd, bool) {
	args := m.Called(id)
	return cmdOf(args), args.Bool(1)
}

func (m *MockPage) KeyHints() []page.KeyHintVo { return m.Called().Get(0).([]page.KeyHintVo) }

func (m *MockPage) HelpKeys() []page.KeyHintVo { return m.Called().Get(0).([]page.KeyHintVo) }

func (m *MockPage) View(width, height int) string { return m.Called(width, height).String(0) }

// cmdOf is the command a mocked call returns first; nil when it returns none.
func cmdOf(args mock.Arguments) tea.Cmd {
	if cmd, isCmd := args.Get(0).(tea.Cmd); isCmd {
		return cmd
	}
	return nil
}

// MockCursorVisibility is a testify mock of ICursorVisibility.
type MockCursorVisibility struct {
	mock.Mock
}

func (m *MockCursorVisibility) CursorHidden() bool {
	return m.Called().Bool(0)
}
