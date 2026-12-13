package agents

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/tui/window"
)

// MockAgentProxy is a mock IAgentProxy.
type MockAgentProxy struct {
	mock.Mock
}

func (m *MockAgentProxy) StopAgent(ctx context.Context, agentID string) error {
	return m.Called(ctx, agentID).Error(0)
}

func (m *MockAgentProxy) ResumeAgent(ctx context.Context, agentID string) error {
	return m.Called(ctx, agentID).Error(0)
}

func (m *MockAgentProxy) StreamOutput(ctx context.Context, agentID string, onOutput func([]byte)) error {
	return m.Called(ctx, agentID, onOutput).Error(0)
}

func (m *MockAgentProxy) SendInput(ctx context.Context, agentID string, data []byte) error {
	return m.Called(ctx, agentID, data).Error(0)
}

func (m *MockAgentProxy) ResizeAgent(ctx context.Context, agentID string, columns, rows int) error {
	return m.Called(ctx, agentID, columns, rows).Error(0)
}

func (m *MockAgentProxy) ChangeCounts(ctx context.Context, projectID string, worktreeIDs []string) (map[string]window.ChangeCountsVo, error) {
	args := m.Called(ctx, projectID, worktreeIDs)
	counts, _ := args.Get(0).(map[string]window.ChangeCountsVo)
	return counts, args.Error(1)
}
