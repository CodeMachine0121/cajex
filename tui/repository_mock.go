package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/workspace"
)

// MockWorkspaceProxy is a testify mock of IWorkspaceProxy.
type MockWorkspaceProxy struct {
	mock.Mock
}

func (m *MockWorkspaceProxy) Snapshot(ctx context.Context, repositoryPath string) (workspace.WorkspaceSnapshotDto, error) {
	args := m.Called(ctx, repositoryPath)
	return args.Get(0).(workspace.WorkspaceSnapshotDto), args.Error(1)
}

func (m *MockWorkspaceProxy) RegisterProject(ctx context.Context, request workspace.RegisterProjectDto) error {
	return m.Called(ctx, request).Error(0)
}

func (m *MockWorkspaceProxy) OpenProject(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockWorkspaceProxy) CloseProject(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockWorkspaceProxy) StartAgent(ctx context.Context, request workspace.StartAgentDto) error {
	return m.Called(ctx, request).Error(0)
}

func (m *MockWorkspaceProxy) Freeze(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockWorkspaceProxy) Thaw(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockWorkspaceProxy) ListMessages(ctx context.Context, projectID string) ([]workspace.MessageDto, error) {
	args := m.Called(ctx, projectID)
	messages, _ := args.Get(0).([]workspace.MessageDto)
	return messages, args.Error(1)
}

func (m *MockWorkspaceProxy) ClearRateLimitWarning(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockWorkspaceProxy) MergeWorktree(ctx context.Context, worktreeID string) (workspace.MergeOutcomeDto, error) {
	args := m.Called(ctx, worktreeID)
	return args.Get(0).(workspace.MergeOutcomeDto), args.Error(1)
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
