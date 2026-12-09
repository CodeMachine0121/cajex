package shell

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// MockShellProcessProxy is a testify mock of IShellProcessProxy.
type MockShellProcessProxy struct {
	mock.Mock
}

func (m *MockShellProcessProxy) Start(spec agent.ProcessSpecDto) (agent.IRunningProcess, error) {
	args := m.Called(spec)
	process, _ := args.Get(0).(agent.IRunningProcess)
	return process, args.Error(1)
}

// MockProjectReader is a testify mock of IProjectReader.
type MockProjectReader struct {
	mock.Mock
}

func (m *MockProjectReader) Get(ctx context.Context, reference string) (project.ProjectDto, error) {
	args := m.Called(ctx, reference)
	dto, _ := args.Get(0).(project.ProjectDto)
	return dto, args.Error(1)
}

// MockWorktreeLister is a testify mock of IWorktreeLister.
type MockWorktreeLister struct {
	mock.Mock
}

func (m *MockWorktreeLister) List(ctx context.Context, repositoryPath string) ([]worktree.WorktreeDto, error) {
	args := m.Called(ctx, repositoryPath)
	dtos, _ := args.Get(0).([]worktree.WorktreeDto)
	return dtos, args.Error(1)
}
