package authorization

import (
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
