package authorization

import (
	"context"
	"net"

	"github.com/stretchr/testify/mock"
)

// MockProcessTreeProxy is a testify mock of IProcessTreeProxy.
type MockProcessTreeProxy struct {
	mock.Mock
}

func (m *MockProcessTreeProxy) Lineage(conn net.Conn) ProcessLineageVo {
	return m.Called(conn).Get(0).(ProcessLineageVo)
}

// MockLiveAgentDirectory is a testify mock of ILiveAgentDirectory.
type MockLiveAgentDirectory struct {
	mock.Mock
}

func (m *MockLiveAgentDirectory) LiveAgentByProcessIDs(ids []int) (string, bool) {
	args := m.Called(ids)
	return args.String(0), args.Bool(1)
}

// MockLiveTerminalDirectory is a testify mock of ILiveTerminalDirectory.
type MockLiveTerminalDirectory struct {
	mock.Mock
}

func (m *MockLiveTerminalDirectory) HasLiveShellAmongProcessIDs(ids []int) bool {
	return m.Called(ids).Bool(0)
}

// MockAgentTreeReader is a testify mock of IAgentTreeReader.
type MockAgentTreeReader struct {
	mock.Mock
}

func (m *MockAgentTreeReader) ProjectAgentsOf(ctx context.Context, agentID string) ([]AgentNodeVo, error) {
	args := m.Called(ctx, agentID)
	nodes, _ := args.Get(0).([]AgentNodeVo)
	return nodes, args.Error(1)
}

func (m *MockAgentTreeReader) LiveAgentIDsWorkingIn(ctx context.Context, folder string) ([]string, error) {
	args := m.Called(ctx, folder)
	ids, _ := args.Get(0).([]string)
	return ids, args.Error(1)
}

// MockWorktreeCutReader is a testify mock of IWorktreeCutReader.
type MockWorktreeCutReader struct {
	mock.Mock
}

func (m *MockWorktreeCutReader) WorktreeCutFor(ctx context.Context, worktreeID string) (CutWorktreeVo, bool, error) {
	args := m.Called(ctx, worktreeID)
	return args.Get(0).(CutWorktreeVo), args.Bool(1), args.Error(2)
}

// MockAgentTokenReader is a testify mock of IAgentTokenReader.
type MockAgentTokenReader struct {
	mock.Mock
}

func (m *MockAgentTokenReader) FindAgentByToken(ctx context.Context, raw string, caller CallerVo) (string, error) {
	args := m.Called(ctx, raw, caller)
	return args.String(0), args.Error(1)
}

// MockMergeTargetReader is a testify mock of IMergeTargetReader.
type MockMergeTargetReader struct {
	mock.Mock
}

func (m *MockMergeTargetReader) MergeTargetOf(ctx context.Context, worktreeID string) (MergeTargetVo, error) {
	args := m.Called(ctx, worktreeID)
	return args.Get(0).(MergeTargetVo), args.Error(1)
}
