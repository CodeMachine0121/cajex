package change

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// MockWorktreeProxy is the testify double of IWorktreeProxy.
type MockWorktreeProxy struct {
	mock.Mock
}

func (m *MockWorktreeProxy) PathExists(ctx context.Context, path string) bool {
	return m.Called(ctx, path).Bool(0)
}

func (m *MockWorktreeProxy) ListChangedFiles(ctx context.Context, query GitChangeQueryDto) ([]ChangedFileDto, error) {
	args := m.Called(ctx, query)
	files, _ := args.Get(0).([]ChangedFileDto)
	return files, args.Error(1)
}

func (m *MockWorktreeProxy) ReadFileDiff(ctx context.Context, query GitFileQueryDto) (FileDiffDto, error) {
	args := m.Called(ctx, query)
	diff, _ := args.Get(0).(FileDiffDto)
	return diff, args.Error(1)
}

func (m *MockWorktreeProxy) Fingerprints(ctx context.Context, checkoutPath string, paths []string) (map[string]string, error) {
	args := m.Called(ctx, checkoutPath, paths)
	fingerprints, _ := args.Get(0).(map[string]string)
	return fingerprints, args.Error(1)
}

// MockViewedMarkRepository is the testify double of IViewedMarkRepository.
type MockViewedMarkRepository struct {
	mock.Mock
}

func (m *MockViewedMarkRepository) Save(ctx context.Context, mark *ViewedMark) error {
	return m.Called(ctx, mark).Error(0)
}

func (m *MockViewedMarkRepository) Delete(ctx context.Context, worktreeID, path string) error {
	return m.Called(ctx, worktreeID, path).Error(0)
}

func (m *MockViewedMarkRepository) ListByWorktree(ctx context.Context, worktreeID string) ([]ViewedMark, error) {
	args := m.Called(ctx, worktreeID)
	marks, _ := args.Get(0).([]ViewedMark)
	return marks, args.Error(1)
}

// MockWorktreeReader is the testify double of IWorktreeReader.
type MockWorktreeReader struct {
	mock.Mock
}

func (m *MockWorktreeReader) Get(ctx context.Context, worktreeID string) (worktree.WorktreeDto, error) {
	args := m.Called(ctx, worktreeID)
	dto, _ := args.Get(0).(worktree.WorktreeDto)
	return dto, args.Error(1)
}

// MockProjectReader is the testify double of IProjectReader.
type MockProjectReader struct {
	mock.Mock
}

func (m *MockProjectReader) Get(ctx context.Context, reference string) (project.ProjectDto, error) {
	args := m.Called(ctx, reference)
	dto, _ := args.Get(0).(project.ProjectDto)
	return dto, args.Error(1)
}

// MockAgentReader is a testify mock of IAgentReader.
type MockAgentReader struct {
	mock.Mock
}

func (m *MockAgentReader) Get(ctx context.Context, agentID string) (agent.AgentDto, error) {
	args := m.Called(ctx, agentID)
	found, _ := args.Get(0).(agent.AgentDto)
	return found, args.Error(1)
}
