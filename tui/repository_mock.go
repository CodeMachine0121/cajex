package tui

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockDaemonProxy is a testify mock of IDaemonProxy.
type MockDaemonProxy struct {
	mock.Mock
}

func (m *MockDaemonProxy) Snapshot(ctx context.Context, repositoryPath string) (WorkspaceSnapshotDto, error) {
	args := m.Called(ctx, repositoryPath)
	return args.Get(0).(WorkspaceSnapshotDto), args.Error(1)
}

func (m *MockDaemonProxy) RegisterProject(ctx context.Context, request RegisterProjectDto) error {
	return m.Called(ctx, request).Error(0)
}

func (m *MockDaemonProxy) OpenProject(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockDaemonProxy) CloseProject(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockDaemonProxy) StartAgent(ctx context.Context, request StartAgentDto) error {
	return m.Called(ctx, request).Error(0)
}

func (m *MockDaemonProxy) StopAgent(ctx context.Context, agentID string) error {
	return m.Called(ctx, agentID).Error(0)
}

func (m *MockDaemonProxy) Freeze(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockDaemonProxy) Thaw(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockDaemonProxy) ListMessages(ctx context.Context, projectID string) ([]MessageDto, error) {
	args := m.Called(ctx, projectID)
	messages, _ := args.Get(0).([]MessageDto)
	return messages, args.Error(1)
}

func (m *MockDaemonProxy) ClearRateLimitWarning(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockDaemonProxy) StreamOutput(ctx context.Context, agentID string, onOutput func([]byte)) error {
	return m.Called(ctx, agentID, onOutput).Error(0)
}

func (m *MockDaemonProxy) SendInput(ctx context.Context, agentID string, data []byte) error {
	return m.Called(ctx, agentID, data).Error(0)
}

func (m *MockDaemonProxy) ResizeAgent(ctx context.Context, agentID string, columns, rows int) error {
	return m.Called(ctx, agentID, columns, rows).Error(0)
}

func (m *MockDaemonProxy) ChangeCounts(ctx context.Context, worktreeIDs []string) (map[string]ChangeCountsVo, error) {
	args := m.Called(ctx, worktreeIDs)
	counts, _ := args.Get(0).(map[string]ChangeCountsVo)
	return counts, args.Error(1)
}

// MockCajexCommandProxy is a testify mock of ICajexCommandProxy.
type MockCajexCommandProxy struct {
	mock.Mock
}

func (m *MockCajexCommandProxy) Merge(ctx context.Context, worktreeID string) (MergeResultDto, error) {
	args := m.Called(ctx, worktreeID)
	return args.Get(0).(MergeResultDto), args.Error(1)
}

// MockChangeProxy is a testify mock of IChangeProxy.
type MockChangeProxy struct {
	mock.Mock
}

func (m *MockChangeProxy) ListChanges(ctx context.Context, query ChangeQueryDto) (ChangeListDto, error) {
	args := m.Called(ctx, query)
	return args.Get(0).(ChangeListDto), args.Error(1)
}

func (m *MockChangeProxy) GetFileChange(ctx context.Context, query FileChangeQueryDto) (FileChangeDto, error) {
	args := m.Called(ctx, query)
	return args.Get(0).(FileChangeDto), args.Error(1)
}

func (m *MockChangeProxy) GetNewVersion(ctx context.Context, query FileChangeQueryDto) ([]DiffLineDto, error) {
	args := m.Called(ctx, query)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]DiffLineDto), args.Error(1)
}

func (m *MockChangeProxy) MarkViewed(ctx context.Context, query ViewedQueryDto) error {
	return m.Called(ctx, query).Error(0)
}

func (m *MockChangeProxy) UnmarkViewed(ctx context.Context, query ViewedQueryDto) error {
	return m.Called(ctx, query).Error(0)
}

// MockShellProxy is a testify mock of IShellProxy.
type MockShellProxy struct {
	mock.Mock
}

func (m *MockShellProxy) ListShells(ctx context.Context, projectID string) ([]ShellDto, error) {
	args := m.Called(ctx, projectID)
	shells, _ := args.Get(0).([]ShellDto)
	return shells, args.Error(1)
}

func (m *MockShellProxy) OpenShell(ctx context.Context, request OpenShellDto) (ShellDto, error) {
	args := m.Called(ctx, request)
	shell, _ := args.Get(0).(ShellDto)
	return shell, args.Error(1)
}

func (m *MockShellProxy) CloseShell(ctx context.Context, shellID string) error {
	return m.Called(ctx, shellID).Error(0)
}

func (m *MockShellProxy) SendShellInput(ctx context.Context, shellID string, data []byte) error {
	return m.Called(ctx, shellID, data).Error(0)
}

func (m *MockShellProxy) ResizeShell(ctx context.Context, shellID string, columns, rows int) error {
	return m.Called(ctx, shellID, columns, rows).Error(0)
}

func (m *MockShellProxy) StreamShellOutput(ctx context.Context, shellID string, onOutput func([]byte)) error {
	return m.Called(ctx, shellID, onOutput).Error(0)
}
