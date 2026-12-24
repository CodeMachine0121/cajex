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

func (m *MockWindowProxy) Overview(ctx context.Context) (window.WindowOverviewDto, error) {
	args := m.Called(ctx)
	return args.Get(0).(window.WindowOverviewDto), args.Error(1)
}

func (m *MockWindowProxy) ProjectDetails(ctx context.Context, projectID string) (window.ProjectDetailsDto, error) {
	args := m.Called(ctx, projectID)
	return args.Get(0).(window.ProjectDetailsDto), args.Error(1)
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

func (m *MockWindowProxy) UnregisterProject(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockWindowProxy) ResumeProject(ctx context.Context, projectID string) (window.ResumeProjectDto, error) {
	args := m.Called(ctx, projectID)
	result, _ := args.Get(0).(window.ResumeProjectDto)
	return result, args.Error(1)
}

func (m *MockWindowProxy) StartAgent(ctx context.Context, request window.StartAgentDto) error {
	return m.Called(ctx, request).Error(0)
}

func (m *MockWindowProxy) ListAgentPrograms(ctx context.Context) ([]window.AgentProgramDto, error) {
	args := m.Called(ctx)
	programs, _ := args.Get(0).([]window.AgentProgramDto)
	return programs, args.Error(1)
}

func (m *MockWindowProxy) AnswerRemoval(ctx context.Context, requestID string, approved bool) error {
	return m.Called(ctx, requestID, approved).Error(0)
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

func (m *MockWindowProxy) OpenBoard(ctx context.Context, projectID, name string) (window.BoardDto, error) {
	args := m.Called(ctx, projectID, name)
	board, _ := args.Get(0).(window.BoardDto)
	return board, args.Error(1)
}

func (m *MockWindowProxy) CloseBoard(ctx context.Context, projectID, boardID string) error {
	return m.Called(ctx, projectID, boardID).Error(0)
}

// MockRemoteProxy is a testify mock of IRemoteProxy.
type MockRemoteProxy struct {
	mock.Mock
}

func (m *MockRemoteProxy) GetRemoteStatus(ctx context.Context) (window.RemoteStatusDto, error) {
	args := m.Called(ctx)
	return args.Get(0).(window.RemoteStatusDto), args.Error(1)
}

func (m *MockRemoteProxy) EnableRemote(ctx context.Context) (window.RemoteStatusDto, error) {
	args := m.Called(ctx)
	return args.Get(0).(window.RemoteStatusDto), args.Error(1)
}

func (m *MockRemoteProxy) DisableRemote(ctx context.Context) (window.RemoteStatusDto, error) {
	args := m.Called(ctx)
	return args.Get(0).(window.RemoteStatusDto), args.Error(1)
}

func (m *MockRemoteProxy) CreatePairingCode(ctx context.Context, ttlSeconds uint32) (window.PairingCodeDto, error) {
	args := m.Called(ctx, ttlSeconds)
	return args.Get(0).(window.PairingCodeDto), args.Error(1)
}

func (m *MockRemoteProxy) ListPairedDevices(ctx context.Context) ([]window.PairedDeviceDto, error) {
	args := m.Called(ctx)
	devices, _ := args.Get(0).([]window.PairedDeviceDto)
	return devices, args.Error(1)
}

func (m *MockRemoteProxy) RevokePairedDevice(ctx context.Context, deviceID string) error {
	return m.Called(ctx, deviceID).Error(0)
}

func (m *MockRemoteProxy) RevokeAllPairedDevices(ctx context.Context) (uint32, error) {
	args := m.Called(ctx)
	return args.Get(0).(uint32), args.Error(1)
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
