package daemon

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockStopRequester is a testify mock of IStopRequester.
type MockStopRequester struct {
	mock.Mock
}

func (m *MockStopRequester) RequestStop() {
	m.Called()
}

// MockDaemonControlProxy is a testify mock of IDaemonControlProxy.
type MockDaemonControlProxy struct {
	mock.Mock
}

func (m *MockDaemonControlProxy) Check(ctx context.Context, socketPath string) (int, error) {
	args := m.Called(ctx, socketPath)
	return args.Int(0), args.Error(1)
}

func (m *MockDaemonControlProxy) StopDaemon(ctx context.Context, socketPath string) (int, error) {
	args := m.Called(ctx, socketPath)
	return args.Int(0), args.Error(1)
}

// MockDetachedProcessProxy is a testify mock of IDetachedProcessProxy.
type MockDetachedProcessProxy struct {
	mock.Mock
}

func (m *MockDetachedProcessProxy) Start(launch DetachedLaunchVo) (IDetachedProcess, error) {
	args := m.Called(launch)
	started, _ := args.Get(0).(IDetachedProcess)
	return started, args.Error(1)
}

func (m *MockDetachedProcessProxy) IsAlive(processID int) bool {
	return m.Called(processID).Bool(0)
}

// MockDetachedProcess is a testify mock of IDetachedProcess.
type MockDetachedProcess struct {
	mock.Mock
}

func (m *MockDetachedProcess) ProcessID() int {
	return m.Called().Int(0)
}

func (m *MockDetachedProcess) Exited() <-chan int {
	exited, _ := m.Called().Get(0).(<-chan int)
	return exited
}

func (m *MockDetachedProcess) NewOutput() string {
	return m.Called().String(0)
}

func (m *MockDetachedProcess) Terminate() {
	m.Called()
}

func (m *MockDetachedProcess) Kill() {
	m.Called()
}
