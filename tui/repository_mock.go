package tui

import (
	"context"
	"os/exec"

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

// MockCajexCommandProxy is a testify mock of ICajexCommandProxy.
type MockCajexCommandProxy struct {
	mock.Mock
}

func (m *MockCajexCommandProxy) AttachCommand(agentID string) *exec.Cmd {
	return m.Called(agentID).Get(0).(*exec.Cmd)
}

func (m *MockCajexCommandProxy) Merge(ctx context.Context, worktreeID string) (MergeResultDto, error) {
	args := m.Called(ctx, worktreeID)
	return args.Get(0).(MergeResultDto), args.Error(1)
}
