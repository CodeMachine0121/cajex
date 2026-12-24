package agentprogram

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockExecutableLocatorProxy is a testify mock of IExecutableLocatorProxy.
type MockExecutableLocatorProxy struct {
	mock.Mock
}

func (m *MockExecutableLocatorProxy) Find(name string) (string, error) {
	args := m.Called(name)
	return args.String(0), args.Error(1)
}

func (m *MockExecutableLocatorProxy) Check(place string) error {
	return m.Called(place).Error(0)
}

// MockProgramReportProxy is a testify mock of IProgramReportProxy.
type MockProgramReportProxy struct {
	mock.Mock
}

func (m *MockProgramReportProxy) Models(ctx context.Context, executable string) ([]string, error) {
	args := m.Called(ctx, executable)
	names, _ := args.Get(0).([]string)
	return names, args.Error(1)
}

func (m *MockProgramReportProxy) Allowance(ctx context.Context, executable string) (AllowanceVo, error) {
	args := m.Called(ctx, executable)
	return args.Get(0).(AllowanceVo), args.Error(1)
}

// MockProgramVersionProxy is a testify mock of IProgramVersionProxy.
type MockProgramVersionProxy struct {
	mock.Mock
}

func (m *MockProgramVersionProxy) Version(ctx context.Context, executable string) (string, error) {
	args := m.Called(ctx, executable)
	return args.String(0), args.Error(1)
}
