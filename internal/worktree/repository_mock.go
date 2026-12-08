package worktree

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockWorktreeRepository is the testify double of IWorktreeRepository.
type MockWorktreeRepository struct {
	mock.Mock
}

func (m *MockWorktreeRepository) Create(ctx context.Context, record *Worktree) error {
	return m.Called(ctx, record).Error(0)
}

func (m *MockWorktreeRepository) FindByID(ctx context.Context, worktreeID string) (*Worktree, error) {
	args := m.Called(ctx, worktreeID)
	record, _ := args.Get(0).(*Worktree)
	return record, args.Error(1)
}

func (m *MockWorktreeRepository) ListByRepository(ctx context.Context, repositoryPath string) ([]Worktree, error) {
	args := m.Called(ctx, repositoryPath)
	records, _ := args.Get(0).([]Worktree)
	return records, args.Error(1)
}

func (m *MockWorktreeRepository) ListAll(ctx context.Context) ([]Worktree, error) {
	args := m.Called(ctx)
	records, _ := args.Get(0).([]Worktree)
	return records, args.Error(1)
}

func (m *MockWorktreeRepository) Delete(ctx context.Context, worktreeID string) error {
	return m.Called(ctx, worktreeID).Error(0)
}

// MockWorktreeProxy is the testify double of IWorktreeProxy.
type MockWorktreeProxy struct {
	mock.Mock
}

func (m *MockWorktreeProxy) RepositoryRoot(ctx context.Context, path string) (string, error) {
	args := m.Called(ctx, path)
	return args.String(0), args.Error(1)
}

func (m *MockWorktreeProxy) CurrentBranch(ctx context.Context, repositoryPath string) (string, error) {
	args := m.Called(ctx, repositoryPath)
	return args.String(0), args.Error(1)
}

func (m *MockWorktreeProxy) BranchExists(ctx context.Context, repositoryPath, branch string) (bool, error) {
	args := m.Called(ctx, repositoryPath, branch)
	return args.Bool(0), args.Error(1)
}

func (m *MockWorktreeProxy) ReadExcludeList(ctx context.Context, repositoryPath string) (string, error) {
	args := m.Called(ctx, repositoryPath)
	return args.String(0), args.Error(1)
}

func (m *MockWorktreeProxy) WriteExcludeList(ctx context.Context, repositoryPath, content string) error {
	return m.Called(ctx, repositoryPath, content).Error(0)
}

func (m *MockWorktreeProxy) AddWorktree(ctx context.Context, dto AddWorktreeDto) error {
	return m.Called(ctx, dto).Error(0)
}

func (m *MockWorktreeProxy) PathExists(ctx context.Context, path string) bool {
	return m.Called(ctx, path).Bool(0)
}

func (m *MockWorktreeProxy) HasUncommittedChanges(ctx context.Context, checkoutPath string) (bool, error) {
	args := m.Called(ctx, checkoutPath)
	return args.Bool(0), args.Error(1)
}

func (m *MockWorktreeProxy) RemoveWorktree(ctx context.Context, repositoryPath, checkoutPath string) error {
	return m.Called(ctx, repositoryPath, checkoutPath).Error(0)
}

func (m *MockWorktreeProxy) DeleteBranch(ctx context.Context, repositoryPath, branch string) error {
	return m.Called(ctx, repositoryPath, branch).Error(0)
}

func (m *MockWorktreeProxy) Prune(ctx context.Context, repositoryPath string) error {
	return m.Called(ctx, repositoryPath).Error(0)
}
