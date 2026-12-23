package worktree

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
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

func (m *MockWorktreeRepository) ListByProject(ctx context.Context, projectID string) ([]Worktree, error) {
	args := m.Called(ctx, projectID)
	records, _ := args.Get(0).([]Worktree)
	return records, args.Error(1)
}

func (m *MockWorktreeRepository) UpdateProject(ctx context.Context, worktreeID, projectID, repositoryPlace string) error {
	return m.Called(ctx, worktreeID, projectID, repositoryPlace).Error(0)
}

func (m *MockWorktreeRepository) UpdateBaseBranch(ctx context.Context, worktreeID, baseBranch string) error {
	return m.Called(ctx, worktreeID, baseBranch).Error(0)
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

func (m *MockWorktreeProxy) DefaultBranch(ctx context.Context, repositoryPath string) (string, error) {
	args := m.Called(ctx, repositoryPath)
	return args.String(0), args.Error(1)
}

func (m *MockWorktreeProxy) FolderIsTaken(ctx context.Context, path string) bool {
	return m.Called(ctx, path).Bool(0)
}

func (m *MockWorktreeProxy) RemoveEmptyFolders(ctx context.Context, folders []string) {
	m.Called(ctx, folders)
}

func (m *MockWorktreeProxy) IsValidBranchName(ctx context.Context, branch string) (bool, error) {
	args := m.Called(ctx, branch)
	return args.Bool(0), args.Error(1)
}

func (m *MockWorktreeProxy) RemoteBranch(ctx context.Context, repositoryPath, branch string) (string, bool, error) {
	args := m.Called(ctx, repositoryPath, branch)
	return args.String(0), args.Bool(1), args.Error(2)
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

func (m *MockWorktreeProxy) UncommittedFiles(ctx context.Context, checkoutPath string) ([]string, error) {
	args := m.Called(ctx, checkoutPath)
	paths, _ := args.Get(0).([]string)
	return paths, args.Error(1)
}

func (m *MockWorktreeProxy) RemoveWorktree(ctx context.Context, repositoryPath, checkoutPath string) error {
	return m.Called(ctx, repositoryPath, checkoutPath).Error(0)
}

func (m *MockWorktreeProxy) DeleteBranch(ctx context.Context, repositoryPath, branch string) error {
	return m.Called(ctx, repositoryPath, branch).Error(0)
}

func (m *MockWorktreeProxy) BranchTip(ctx context.Context, repositoryPath, branch string) (BranchTipVo, error) {
	args := m.Called(ctx, repositoryPath, branch)
	tip, _ := args.Get(0).(BranchTipVo)
	return tip, args.Error(1)
}

func (m *MockWorktreeProxy) MergeTree(ctx context.Context, repositoryPath, baseRevision, branch string) (MergeTreeVo, error) {
	args := m.Called(ctx, repositoryPath, baseRevision, branch)
	merge, _ := args.Get(0).(MergeTreeVo)
	return merge, args.Error(1)
}

func (m *MockWorktreeProxy) CommitTree(ctx context.Context, dto CommitTreeDto) (string, error) {
	args := m.Called(ctx, dto)
	return args.String(0), args.Error(1)
}

func (m *MockWorktreeProxy) CheckoutOfBranch(ctx context.Context, repositoryPath, branch string) (string, bool, error) {
	args := m.Called(ctx, repositoryPath, branch)
	return args.String(0), args.Bool(1), args.Error(2)
}

func (m *MockWorktreeProxy) HasUncommittedTrackedChanges(ctx context.Context, checkoutPath string) (bool, error) {
	args := m.Called(ctx, checkoutPath)
	return args.Bool(0), args.Error(1)
}

func (m *MockWorktreeProxy) FastForwardCheckout(ctx context.Context, checkoutPath, commitID string) error {
	return m.Called(ctx, checkoutPath, commitID).Error(0)
}

func (m *MockWorktreeProxy) UpdateBranch(ctx context.Context, repositoryPath, branch, newCommitID, oldCommitID string) error {
	return m.Called(ctx, repositoryPath, branch, newCommitID, oldCommitID).Error(0)
}

func (m *MockWorktreeProxy) DiffStat(ctx context.Context, repositoryPath, baseBranch, branch string) ([]FileChangeDto, error) {
	args := m.Called(ctx, repositoryPath, baseBranch, branch)
	changes, _ := args.Get(0).([]FileChangeDto)
	return changes, args.Error(1)
}

func (m *MockWorktreeProxy) DiffStats(ctx context.Context, checkoutPath, baseBranch string) (DiffStatsDto, error) {
	args := m.Called(ctx, checkoutPath, baseBranch)
	stats, _ := args.Get(0).(DiffStatsDto)
	return stats, args.Error(1)
}

type MockAgentPresenceReader struct {
	mock.Mock
}

func (m *MockAgentPresenceReader) NamesWorkingIn(ctx context.Context, folder string) ([]string, error) {
	args := m.Called(ctx, folder)
	names, _ := args.Get(0).([]string)
	return names, args.Error(1)
}

// MockAgentReader is the testify double of IAgentReader.
type MockAgentReader struct {
	mock.Mock
}

func (m *MockAgentReader) Get(ctx context.Context, agentID string) (agent.AgentDto, error) {
	args := m.Called(ctx, agentID)
	found, _ := args.Get(0).(agent.AgentDto)
	return found, args.Error(1)
}

type MockWorktreeRemovalListener struct {
	mock.Mock
}

func (m *MockWorktreeRemovalListener) WorktreeRemoved(ctx context.Context, worktreeID string) {
	m.Called(ctx, worktreeID)
}

type MockProjectLister struct {
	mock.Mock
}

func (m *MockProjectLister) List(ctx context.Context) ([]project.ProjectDto, error) {
	args := m.Called(ctx)
	projects, _ := args.Get(0).([]project.ProjectDto)
	return projects, args.Error(1)
}

// MockProjectReader is a testify mock of IProjectReader.
type MockProjectReader struct {
	mock.Mock
}

func (m *MockProjectReader) Get(ctx context.Context, reference string) (project.ProjectDto, error) {
	args := m.Called(ctx, reference)
	return args.Get(0).(project.ProjectDto), args.Error(1)
}

func (m *MockProjectReader) ContainingProject(ctx context.Context, folder string) (project.ProjectDto, error) {
	args := m.Called(ctx, folder)
	return args.Get(0).(project.ProjectDto), args.Error(1)
}

func (m *MockProjectReader) Locate(ctx context.Context, dto project.LocatePlaceDto) (project.ProjectPlaceDto, error) {
	args := m.Called(ctx, dto)
	return args.Get(0).(project.ProjectPlaceDto), args.Error(1)
}
