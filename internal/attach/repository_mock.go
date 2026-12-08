package attach

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockTerminalProxy is the testify double of ITerminalProxy.
type MockTerminalProxy struct {
	mock.Mock
}

func (m *MockTerminalProxy) IsTerminal() bool {
	return m.Called().Bool(0)
}

func (m *MockTerminalProxy) MakeRaw() (func() error, error) {
	args := m.Called()
	restore, _ := args.Get(0).(func() error)
	return restore, args.Error(1)
}

func (m *MockTerminalProxy) Size() (TerminalSizeVo, error) {
	args := m.Called()
	size, _ := args.Get(0).(TerminalSizeVo)
	return size, args.Error(1)
}

func (m *MockTerminalProxy) Resizes(ctx context.Context) <-chan TerminalSizeVo {
	resizes, _ := m.Called(ctx).Get(0).(<-chan TerminalSizeVo)
	return resizes
}

func (m *MockTerminalProxy) Read(p []byte) (int, error) {
	args := m.Called(p)
	return args.Int(0), args.Error(1)
}

func (m *MockTerminalProxy) Write(p []byte) (int, error) {
	args := m.Called(p)
	return args.Int(0), args.Error(1)
}

// MockOutputStream is the testify double of IOutputStream.
type MockOutputStream struct {
	mock.Mock
}

func (m *MockOutputStream) Receive() ([]byte, error) {
	args := m.Called()
	data, _ := args.Get(0).([]byte)
	return data, args.Error(1)
}

func (m *MockOutputStream) Close() error {
	return m.Called().Error(0)
}

// MockAgentSessionProxy is the testify double of IAgentSessionProxy.
type MockAgentSessionProxy struct {
	mock.Mock
}

func (m *MockAgentSessionProxy) Describe(ctx context.Context, agentID string) (AgentStateDto, error) {
	args := m.Called(ctx, agentID)
	state, _ := args.Get(0).(AgentStateDto)
	return state, args.Error(1)
}

func (m *MockAgentSessionProxy) Watch(ctx context.Context, agentID string) (IOutputStream, error) {
	args := m.Called(ctx, agentID)
	stream, _ := args.Get(0).(IOutputStream)
	return stream, args.Error(1)
}

func (m *MockAgentSessionProxy) SendInput(ctx context.Context, agentID string, data []byte) error {
	return m.Called(ctx, agentID, data).Error(0)
}

func (m *MockAgentSessionProxy) Resize(ctx context.Context, agentID string, size TerminalSizeVo) error {
	return m.Called(ctx, agentID, size).Error(0)
}
