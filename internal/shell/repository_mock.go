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

func (m *MockWorktreeLister) ListByProject(ctx context.Context, projectID string) ([]worktree.WorktreeDto, error) {
	args := m.Called(ctx, projectID)
	dtos, _ := args.Get(0).([]worktree.WorktreeDto)
	return dtos, args.Error(1)
}

// MockShellRepository is a testify mock of IShellRepository.
type MockShellRepository struct {
	mock.Mock
}

func (m *MockShellRepository) Save(ctx context.Context, record Shell) error {
	return m.Called(ctx, record).Error(0)
}

func (m *MockShellRepository) Delete(ctx context.Context, shellID string) error {
	return m.Called(ctx, shellID).Error(0)
}

func (m *MockShellRepository) ListByProject(ctx context.Context, projectID string) ([]Shell, error) {
	args := m.Called(ctx, projectID)
	records, _ := args.Get(0).([]Shell)
	return records, args.Error(1)
}

func (m *MockShellRepository) DeleteByProject(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockProjectReader) Repositories(ctx context.Context, reference string) ([]project.ProjectRepositoryDto, error) {
	args := m.Called(ctx, reference)
	repositories, _ := args.Get(0).([]project.ProjectRepositoryDto)
	return repositories, args.Error(1)
}

// MockShellTabRepository is a testify mock of IShellTabRepository.
type MockShellTabRepository struct {
	mock.Mock
}

func (m *MockShellTabRepository) Save(ctx context.Context, record ShellTab) error {
	return m.Called(ctx, record).Error(0)
}

func (m *MockShellTabRepository) Delete(ctx context.Context, tabID string) error {
	return m.Called(ctx, tabID).Error(0)
}

func (m *MockShellTabRepository) ListByProject(ctx context.Context, projectID string) ([]ShellTab, error) {
	args := m.Called(ctx, projectID)
	records, _ := args.Get(0).([]ShellTab)
	return records, args.Error(1)
}

func (m *MockShellTabRepository) DeleteByProject(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}
