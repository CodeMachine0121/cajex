package worktree

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
	"github.com/CodeMachine0121/cajex/internal/project"
)

var errBoom = errors.New("boom")

// nobodyWorking is an agent presence reader for which no agent works anywhere.
func nobodyWorking() *MockAgentPresenceReader {
	agents := new(MockAgentPresenceReader)
	agents.On("NamesWorkingIn", mock.Anything, mock.Anything).Return([]string{}, nil).Maybe()
	return agents
}

// noProjects is a project lister with no project registered.
func noProjects() *MockProjectLister {
	projects := new(MockProjectLister)
	projects.On("List", mock.Anything).Return([]project.ProjectDto{}, nil).Maybe()
	return projects
}

func TestWorktreeUseCase_Create(t *testing.T) {
	addExpected := func(proxy *MockWorktreeProxy, base string) {
		proxy.On("AddWorktree", mock.Anything, mock.MatchedBy(func(dto AddWorktreeDto) bool {
			return dto.RepositoryPath == "/repo" && dto.Branch == "cajex/alice" && dto.BaseBranch == base
		})).Return(nil)
	}
	tests := []struct {
		name          string
		input         CreateWorktreeDto
		setup         func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy)
		expectedBase  string
		expectedError error
	}{
		{
			name:  "Success: base is the current branch",
			input: CreateWorktreeDto{RepositoryPath: "/repo/sub", OwnerName: "Alice"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo/sub").Return("/repo", nil)
				proxy.On("CurrentBranch", mock.Anything, "/repo").Return("main", nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(false, nil)
				proxy.On("ReadExcludeList", mock.Anything, "/repo").Return("*.log\n", nil)
				proxy.On("WriteExcludeList", mock.Anything, "/repo", "*.log\n.worktrees/\n").Return(nil)
				addExpected(proxy, "main")
				repository.On("Create", mock.Anything, mock.AnythingOfType("*worktree.Worktree")).Return(nil)
			},
			expectedBase: "main",
		},
		{
			name:  "Success: named base and the ignore line is already there",
			input: CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice", BaseBranch: "develop"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "develop").Return(true, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(false, nil)
				proxy.On("ReadExcludeList", mock.Anything, "/repo").Return(".worktrees/\n", nil)
				addExpected(proxy, "develop")
				repository.On("Create", mock.Anything, mock.Anything).Return(nil)
			},
			expectedBase: "develop",
		},
		{name: "Fail: relative repository path", input: CreateWorktreeDto{RepositoryPath: "repo", OwnerName: "Alice"}, setup: func(*MockWorktreeRepository, *MockWorktreeProxy) {}, expectedError: ErrRepositoryPathNotAbsolute},
		{name: "Fail: unusable owner name before any git call", input: CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "!!"}, setup: func(*MockWorktreeRepository, *MockWorktreeProxy) {}, expectedError: ErrOwnerNameNotUsable},
		{
			name:  "Fail: not a repository",
			input: CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice"},
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("", ErrNotARepository)
			},
			expectedError: ErrNotARepository,
		},
		{
			name:  "Fail: no current branch",
			input: CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice"},
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("CurrentBranch", mock.Anything, "/repo").Return("", ErrNoCurrentBranch)
			},
			expectedError: ErrNoCurrentBranch,
		},
		{
			name:  "Fail: unknown base branch",
			input: CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice", BaseBranch: "nope"},
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "nope").Return(false, nil)
			},
			expectedError: ErrBaseBranchNotFound,
		},
		{
			name:  "Fail: base branch lookup breaks",
			input: CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice", BaseBranch: "develop"},
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "develop").Return(false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: worktree branch already exists",
			input: CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice"},
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("CurrentBranch", mock.Anything, "/repo").Return("main", nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(true, nil)
			},
			expectedError: ErrWorktreeBranchExists,
		},
		{
			name:  "Fail: branch lookup breaks",
			input: CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice"},
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("CurrentBranch", mock.Anything, "/repo").Return("main", nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: exclude list cannot be read",
			input: CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice"},
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("CurrentBranch", mock.Anything, "/repo").Return("main", nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(false, nil)
				proxy.On("ReadExcludeList", mock.Anything, "/repo").Return("", errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: exclude list cannot be written",
			input: CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice"},
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("CurrentBranch", mock.Anything, "/repo").Return("main", nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(false, nil)
				proxy.On("ReadExcludeList", mock.Anything, "/repo").Return("", nil)
				proxy.On("WriteExcludeList", mock.Anything, "/repo", ".worktrees/\n").Return(errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: git cannot add the worktree",
			input: CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice"},
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("CurrentBranch", mock.Anything, "/repo").Return("main", nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(false, nil)
				proxy.On("ReadExcludeList", mock.Anything, "/repo").Return(".worktrees/\n", nil)
				proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: record cannot be stored, worktree and branch are rolled back",
			input: CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("CurrentBranch", mock.Anything, "/repo").Return("main", nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(false, nil)
				proxy.On("ReadExcludeList", mock.Anything, "/repo").Return(".worktrees/\n", nil)
				addExpected(proxy, "main")
				repository.On("Create", mock.Anything, mock.Anything).Return(errBoom)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", mock.Anything).Return(nil)
				proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/alice").Return(nil)
			},
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
			tt.setup(repository, proxy)
			useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects())

			dto, err := useCase.Create(context.Background(), tt.input)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				require.NoError(t, err)
				assert.Regexp(t, `^wt-[0-9a-f]{8}$`, dto.WorktreeID)
				assert.Equal(t, "/repo", dto.RepositoryPath)
				assert.Equal(t, "cajex/alice", dto.Branch)
				assert.Equal(t, tt.expectedBase, dto.BaseBranch)
				assert.Equal(t, "/repo/.worktrees/"+dto.WorktreeID, dto.CheckoutPath)
			}
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
		})
	}
}

func TestWorktreeUseCase_Get(t *testing.T) {
	record := &Worktree{ID: "wt-1", RepositoryPath: "/repo", OwnerName: "alice", Branch: "cajex/alice", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1"}
	tests := []struct {
		name          string
		setup         func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy)
		expected      WorktreeDto
		expectedError error
	}{
		{
			name: "Success: the record as a dto",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
			},
			expected: WorktreeDto{WorktreeID: "wt-1", RepositoryPath: "/repo", OwnerName: "alice", Branch: "cajex/alice", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1"},
		},
		{
			name: "Success: a deleted base branch is replaced by the default branch",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(false, nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record}, nil)
				proxy.On("DefaultBranch", mock.Anything, "/repo").Return("trunk", nil)
				repository.On("UpdateBaseBranch", mock.Anything, "wt-1", "trunk").Return(nil)
			},
			expected: WorktreeDto{WorktreeID: "wt-1", RepositoryPath: "/repo", OwnerName: "alice", Branch: "cajex/alice", BaseBranch: "trunk", CheckoutPath: "/repo/.worktrees/wt-1"},
		},
		{
			name: "Fail: unknown identifier",
			setup: func(repository *MockWorktreeRepository, _ *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(nil, ErrWorktreeNotFound)
			},
			expectedError: ErrWorktreeNotFound,
		},
		{
			name: "Fail: the base branch lookup fails",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(false, errBoom)
			},
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
			tt.setup(repository, proxy)
			useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects())

			dto, err := useCase.Get(context.Background(), "wt-1")

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expected, dto)
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
		})
	}
}

func TestWorktreeUseCase_List(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		setup         func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy)
		expectedIDs   []string
		expectedError error
	}{
		{
			name:  "Success: oldest first for the repository holding the path",
			input: "/repo/sub",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo/sub").Return("/repo", nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{{ID: "wt-1"}, {ID: "wt-2"}}, nil)
			},
			expectedIDs: []string{"wt-1", "wt-2"},
		},
		{
			name:  "Success: nothing to list",
			input: "/repo",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return(nil, nil)
			},
			expectedIDs: []string{},
		},
		{name: "Fail: relative path", input: "repo", setup: func(*MockWorktreeRepository, *MockWorktreeProxy) {}, expectedError: ErrRepositoryPathNotAbsolute},
		{
			name:  "Fail: not a repository",
			input: "/repo",
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("", ErrNotARepository)
			},
			expectedError: ErrNotARepository,
		},
		{
			name:  "Fail: store breaks",
			input: "/repo",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
			tt.setup(repository, proxy)

			dtos, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects()).List(context.Background(), tt.input)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				require.NoError(t, err)
				ids := []string{}
				for _, dto := range dtos {
					ids = append(ids, dto.WorktreeID)
				}
				assert.Equal(t, tt.expectedIDs, ids)
			}
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
		})
	}
}

func TestWorktreeUseCase_Remove(t *testing.T) {
	record := &Worktree{ID: "wt-1", RepositoryPath: "/repo", Branch: "cajex/alice", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1"}
	found := func(repository *MockWorktreeRepository) {
		repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
	}
	unrelated := Worktree{ID: "wt-2", RepositoryPath: "/repo", Branch: "cajex/bob", BaseBranch: "main"}
	tests := []struct {
		name          string
		force         bool
		setup         func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy)
		expectedError error
	}{
		{
			name: "Success: clean worktree",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				found(repository)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
				proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(false, nil)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(nil)
				proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/alice").Return(nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record, unrelated}, nil)
				repository.On("Delete", mock.Anything, "wt-1").Return(nil)
			},
		},
		{
			name:  "Success: forced removal skips the change check",
			force: true,
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				found(repository)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(nil)
				proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/alice").Return(nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record, unrelated}, nil)
				repository.On("Delete", mock.Anything, "wt-1").Return(nil)
			},
		},
		{
			name: "Success: folder already deleted by hand",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				found(repository)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(false)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(nil)
				proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/alice").Return(nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record, unrelated}, nil)
				repository.On("Delete", mock.Anything, "wt-1").Return(nil)
			},
		},
		{
			name:  "Success: worktrees cut from the removed branch are re-pointed to its base",
			force: true,
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				found(repository)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(nil)
				proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/alice").Return(nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{
					*record,
					unrelated,
					{ID: "wt-3", RepositoryPath: "/repo", Branch: "cajex/carol", BaseBranch: "cajex/alice"},
					{ID: "wt-4", RepositoryPath: "/repo", Branch: "cajex/dave", BaseBranch: "cajex/alice"},
				}, nil)
				repository.On("UpdateBaseBranch", mock.Anything, "wt-3", "main").Return(nil)
				repository.On("UpdateBaseBranch", mock.Anything, "wt-4", "main").Return(nil)
				repository.On("Delete", mock.Anything, "wt-1").Return(nil)
			},
		},
		{
			name:  "Fail: the worktrees cut from it cannot be listed, so the record is kept",
			force: true,
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				found(repository)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(nil)
				proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/alice").Return(nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: a re-pointing cannot be stored, so the record is kept",
			force: true,
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				found(repository)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(nil)
				proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/alice").Return(nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{
					{ID: "wt-3", RepositoryPath: "/repo", Branch: "cajex/carol", BaseBranch: "cajex/alice"},
				}, nil)
				repository.On("UpdateBaseBranch", mock.Anything, "wt-3", "main").Return(errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: unknown identifier",
			setup: func(repository *MockWorktreeRepository, _ *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(nil, ErrWorktreeNotFound)
			},
			expectedError: ErrWorktreeNotFound,
		},
		{
			name:  "Fail: the record cannot be deleted, so nobody is told it is gone",
			force: true,
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				found(repository)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(nil)
				proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/alice").Return(nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record}, nil)
				repository.On("Delete", mock.Anything, "wt-1").Return(errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: unsaved edits block removal",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				found(repository)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
				proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(true, nil)
			},
			expectedError: ErrWorktreeHasUncommittedChanges,
		},
		{
			name: "Fail: change check breaks",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				found(repository)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
				proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: git cannot remove the worktree",
			force: true,
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				found(repository)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: git cannot delete the branch",
			force: true,
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				found(repository)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(nil)
				proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/alice").Return(errBoom)
			},
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy, listener := new(MockWorktreeRepository), new(MockWorktreeProxy), new(MockWorktreeRemovalListener)
			tt.setup(repository, proxy)
			if tt.expectedError == nil {
				listener.On("WorktreeRemoved", mock.Anything, "wt-1").Once()
			}
			useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects())
			useCase.AddRemovalListener(listener)

			err := useCase.Remove(context.Background(), RemoveWorktreeDto{WorktreeID: "wt-1", Force: tt.force})

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				assert.NoError(t, err)
			}
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
			listener.AssertExpectations(t)
			if tt.expectedError != nil {
				listener.AssertNotCalled(t, "WorktreeRemoved", mock.Anything, mock.Anything)
			}
		})
	}
}

func TestWorktreeUseCase_RefusesAWorktreeInUse(t *testing.T) {
	record := &Worktree{ID: "wt-1", RepositoryPath: "/repo", OwnerName: "coder", Branch: "cajex/coder", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1"}
	tests := []struct {
		name            string
		act             func(useCase *WorktreeUseCase) error
		names           []string
		namesError      error
		expectedError   error
		expectedMessage string
	}{
		{
			name: "Fail: a forced removal is refused while an agent works in the worktree",
			act: func(useCase *WorktreeUseCase) error {
				return useCase.Remove(context.Background(), RemoveWorktreeDto{WorktreeID: "wt-1", Force: true})
			},
			names: []string{"coder"}, expectedError: ErrWorktreeInUse, expectedMessage: "worktree is in use by an agent: coder",
		},
		{
			name: "Fail: a removal names every agent working in the worktree",
			act: func(useCase *WorktreeUseCase) error {
				return useCase.Remove(context.Background(), RemoveWorktreeDto{WorktreeID: "wt-1"})
			},
			names: []string{"coder", "next"}, expectedError: ErrWorktreeInUse, expectedMessage: "worktree is in use by an agent: coder, next",
		},
		{
			name: "Fail: a merge with removal is refused before anything is merged",
			act: func(useCase *WorktreeUseCase) error {
				_, err := useCase.Merge(context.Background(), MergeWorktreeDto{WorktreeID: "wt-1", Remove: true})
				return err
			},
			names: []string{"coder"}, expectedError: ErrWorktreeInUse, expectedMessage: "worktree is in use by an agent: coder",
		},
		{
			name: "Fail: the agents cannot be asked, so nothing is removed",
			act: func(useCase *WorktreeUseCase) error {
				return useCase.Remove(context.Background(), RemoveWorktreeDto{WorktreeID: "wt-1", Force: true})
			},
			namesError: errBoom, expectedError: errBoom, expectedMessage: "boom",
		},
		{
			name: "Fail: the agents cannot be asked, so nothing is merged",
			act: func(useCase *WorktreeUseCase) error {
				_, err := useCase.Merge(context.Background(), MergeWorktreeDto{WorktreeID: "wt-1", Remove: true})
				return err
			},
			namesError: errBoom, expectedError: errBoom, expectedMessage: "boom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy, agents := new(MockWorktreeRepository), new(MockWorktreeProxy), new(MockAgentPresenceReader)
			repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
			agents.On("NamesWorkingIn", mock.Anything, record.CheckoutPath).Return(tt.names, tt.namesError)

			err := tt.act(NewWorktreeUseCase(repository, proxy, agents, noProjects()))

			assert.ErrorIs(t, err, tt.expectedError)
			assert.EqualError(t, err, tt.expectedMessage)
			var domainError *domainerror.Error
			if tt.namesError == nil {
				require.ErrorAs(t, err, &domainError)
				assert.Equal(t, domainerror.FailedPrecondition, domainError.Kind)
			}
			proxy.AssertNotCalled(t, "RemoveWorktree", mock.Anything, mock.Anything, mock.Anything)
			proxy.AssertNotCalled(t, "DeleteBranch", mock.Anything, mock.Anything, mock.Anything)
			proxy.AssertNotCalled(t, "CommitTree", mock.Anything, mock.Anything)
			proxy.AssertNotCalled(t, "UpdateBranch", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			repository.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
			agents.AssertExpectations(t)
		})
	}

	t.Run("Success: a merge without removal does not ask who works in the worktree", func(t *testing.T) {
		repository, proxy, agents := new(MockWorktreeRepository), new(MockWorktreeProxy), new(MockAgentPresenceReader)
		repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
		proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
		proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(false, nil)
		proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
		proxy.On("BranchTip", mock.Anything, "/repo", "main").Return(NewBranchTipVo("tip", "tree"), nil)
		proxy.On("MergeTree", mock.Anything, "/repo", "tip", "cajex/coder").Return(NewMergeTreeVo("merged", nil), nil)
		proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, nil)
		proxy.On("CommitTree", mock.Anything, mock.Anything).Return("new", nil)
		proxy.On("UpdateBranch", mock.Anything, "/repo", "main", "new", "tip").Return(nil)

		result, err := NewWorktreeUseCase(repository, proxy, agents, noProjects()).Merge(context.Background(), MergeWorktreeDto{WorktreeID: "wt-1", Message: "m"})

		require.NoError(t, err)
		assert.Equal(t, MergeOutcomeMerged, result.Outcome)
		assert.False(t, result.Removed)
		agents.AssertNotCalled(t, "NamesWorkingIn", mock.Anything, mock.Anything)
	})
}

// expectCreateUpToAdd sets the proxy answers every successful Create needs before git adds the worktree.
func expectCreateUpToAdd(proxy *MockWorktreeProxy) {
	proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
	proxy.On("CurrentBranch", mock.Anything, "/repo").Return("main", nil)
	proxy.On("BranchExists", mock.Anything, "/repo", mock.Anything).Return(false, nil)
	proxy.On("ReadExcludeList", mock.Anything, "/repo").Return(".worktrees/\n", nil)
}

func TestWorktreeUseCase_Create_ClientCancellationAfterAdd(t *testing.T) {
	stillLive := mock.MatchedBy(func(ctx context.Context) bool { return ctx.Err() == nil })
	tests := []struct {
		name          string
		insertError   error
		expectedError error
	}{
		{name: "the record is still inserted", insertError: nil},
		{name: "the rollback still runs when the insert fails", insertError: errBoom, expectedError: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			expectCreateUpToAdd(proxy)
			proxy.On("AddWorktree", mock.Anything, mock.Anything).Run(func(mock.Arguments) { cancel() }).Return(nil)
			repository.On("Create", stillLive, mock.Anything).Return(tt.insertError)
			if tt.insertError != nil {
				proxy.On("RemoveWorktree", stillLive, "/repo", mock.Anything).Return(nil)
				proxy.On("DeleteBranch", stillLive, "/repo", "cajex/alice").Return(nil)
			}

			_, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects()).Create(ctx, CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice"})

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				assert.NoError(t, err)
			}
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
		})
	}
}

func TestWorktreeUseCase_Create_SerializesPerRepository(t *testing.T) {
	repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
	var reachedBranchLookups atomic.Int32
	addStarted, releaseAdd := make(chan struct{}), make(chan struct{})
	proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
	proxy.On("CurrentBranch", mock.Anything, "/repo").Run(func(mock.Arguments) { reachedBranchLookups.Add(1) }).Return("main", nil)
	proxy.On("BranchExists", mock.Anything, "/repo", mock.Anything).Return(false, nil)
	proxy.On("ReadExcludeList", mock.Anything, "/repo").Return(".worktrees/\n", nil)
	proxy.On("AddWorktree", mock.Anything, mock.Anything).Run(func(mock.Arguments) {
		close(addStarted)
		<-releaseAdd
	}).Return(nil).Once()
	proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(nil).Once()
	repository.On("Create", mock.Anything, mock.Anything).Return(nil)
	useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects())
	results := make(chan error, 2)

	go func() {
		_, err := useCase.Create(context.Background(), CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice"})
		results <- err
	}()
	<-addStarted
	go func() {
		_, err := useCase.Create(context.Background(), CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Bob"})
		results <- err
	}()

	// The second create must still be waiting for the repository while the first one is inside git.
	time.Sleep(100 * time.Millisecond)
	assert.EqualValues(t, 1, reachedBranchLookups.Load())

	close(releaseAdd)
	for range 2 {
		assert.NoError(t, <-results)
	}
	assert.EqualValues(t, 2, reachedBranchLookups.Load())
}

func TestWorktreeUseCase_Remove_ListenersOutliveTheCaller(t *testing.T) {
	record := &Worktree{ID: "wt-1", RepositoryPath: "/repo", Branch: "cajex/alice", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1"}
	repository, proxy, listener := new(MockWorktreeRepository), new(MockWorktreeProxy), new(MockWorktreeRemovalListener)
	repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
	proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(nil)
	proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/alice").Return(nil)
	repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record}, nil)
	repository.On("Delete", mock.Anything, "wt-1").Return(nil)
	ctx, cancel := context.WithCancel(context.Background())
	listener.On("WorktreeRemoved", mock.Anything, "wt-1").Run(func(args mock.Arguments) {
		cancel() // the caller goes away while the listener works
		assert.NoError(t, args.Get(0).(context.Context).Err(), "the listener's context is not the caller's")
	}).Once()
	useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects())
	useCase.AddRemovalListener(listener)

	err := useCase.Remove(ctx, RemoveWorktreeDto{WorktreeID: "wt-1", Force: true})

	require.NoError(t, err)
	listener.AssertExpectations(t)
}
