package terminals

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockShellProxy is a testify mock of IShellProxy.
type MockShellProxy struct {
	mock.Mock
}

func (m *MockShellProxy) ListShells(ctx context.Context, projectID string) ([]ShellDto, []TerminalTabVo, error) {
	args := m.Called(ctx, projectID)
	shells, _ := args.Get(0).([]ShellDto)
	tabs, _ := args.Get(1).([]TerminalTabVo)
	return shells, tabs, args.Error(2)
}

func (m *MockShellProxy) RenameShell(ctx context.Context, shellID, name string) (ShellDto, error) {
	args := m.Called(ctx, shellID, name)
	shell, _ := args.Get(0).(ShellDto)
	return shell, args.Error(1)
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
