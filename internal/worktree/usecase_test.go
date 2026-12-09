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

	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

var errBoom = errors.New("boom")

// nobodyWorking is an agent presence reader for which no agent works anywhere.
func nobodyWorking() *MockAgentPresenceReader {
	agents := new(MockAgentPresenceReader)
	agents.On("NamesWorkingIn", mock.Anything, mock.Anything).Return([]string{}, nil).Maybe()
	return agents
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
			useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking())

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
			useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking())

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

			dtos, err := NewWorktreeUseCase(repository, proxy, nobodyWorking()).List(context.Background(), tt.input)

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
			repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
			tt.setup(repository, proxy)

			err := NewWorktreeUseCase(repository, proxy, nobodyWorking()).Remove(context.Background(), RemoveWorktreeDto{WorktreeID: "wt-1", Force: tt.force})

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				assert.NoError(t, err)
			}
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
			if tt.expectedError != nil {
				repository.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
			}
		})
	}
}

func TestWorktreeUseCase_CollectGarbage(t *testing.T) {
	vanished := Worktree{ID: "wt-1", RepositoryPath: "/a", OwnerName: "api", Branch: "cajex/api", BaseBranch: "main", CheckoutPath: "/a/.worktrees/wt-1"}
	present := Worktree{ID: "wt-2", RepositoryPath: "/a", OwnerName: "web", Branch: "cajex/web", BaseBranch: "main", CheckoutPath: "/a/.worktrees/wt-2"}
	elsewhere := Worktree{ID: "wt-3", RepositoryPath: "/b", OwnerName: "cli", Branch: "cajex/cli", BaseBranch: "main", CheckoutPath: "/b/.worktrees/wt-3"}
	// forgettable arms a vanished worktree of a reachable repository whose base exists.
	forgettable := func(proxy *MockWorktreeProxy, record Worktree) {
		proxy.On("PathExists", mock.Anything, record.RepositoryPath).Return(true)
		proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(false)
		proxy.On("BranchExists", mock.Anything, record.RepositoryPath, record.BaseBranch).Return(true, nil)
	}
	// judged arms the check of the branch against its base's tip: mergedTree equal to "tip-tree" means merging would
	// change nothing.
	judged := func(proxy *MockWorktreeProxy, record Worktree, mergedTree string, conflicts []string) {
		proxy.On("BranchExists", mock.Anything, record.RepositoryPath, record.Branch).Return(true, nil)
		proxy.On("BranchTip", mock.Anything, record.RepositoryPath, "main").Return(NewBranchTipVo("tip", "tip-tree"), nil)
		proxy.On("MergeTree", mock.Anything, record.RepositoryPath, "tip", record.Branch).Return(NewMergeTreeVo(mergedTree, conflicts), nil)
	}
	removable := func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy, record Worktree) {
		proxy.On("RemoveWorktree", mock.Anything, record.RepositoryPath, record.CheckoutPath).Return(nil)
		proxy.On("DeleteBranch", mock.Anything, record.RepositoryPath, record.Branch).Return(nil)
		repository.On("ListByRepository", mock.Anything, record.RepositoryPath).Return([]Worktree{record}, nil)
		repository.On("Delete", mock.Anything, record.ID).Return(nil)
	}
	tests := []struct {
		name          string
		setup         func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy)
		expectedCount int
		expectedError error
	}{
		{
			name: "Success: a vanished worktree without unmerged work is forgotten with its branch",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{vanished, present}, nil)
				forgettable(proxy, vanished)
				proxy.On("PathExists", mock.Anything, present.CheckoutPath).Return(true)
				judged(proxy, vanished, "tip-tree", nil)
				removable(repository, proxy, vanished)
			},
			expectedCount: 1,
		},
		{
			name: "Success: a vanished worktree whose branch is already gone is forgotten",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{vanished}, nil)
				forgettable(proxy, vanished)
				proxy.On("BranchExists", mock.Anything, "/a", "cajex/api").Return(false, nil)
				removable(repository, proxy, vanished)
			},
			expectedCount: 1,
		},
		{
			name: "Success: a vanished worktree whose branch would conflict with its base is kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{vanished}, nil)
				forgettable(proxy, vanished)
				judged(proxy, vanished, "tip-tree", []string{"a.txt"})
			},
			expectedCount: 0,
		},
		{
			name: "Success: a vanished worktree with unmerged work is kept, and that is no failure",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{vanished}, nil)
				forgettable(proxy, vanished)
				judged(proxy, vanished, "merged-tree", nil)
			},
			expectedCount: 0,
		},
		{
			name: "Success: the worktrees of an unreachable repository are kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{vanished}, nil)
				proxy.On("PathExists", mock.Anything, "/a").Return(false)
			},
			expectedCount: 0,
		},
		{
			name: "Success: a worktree whose folder exists is kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{present}, nil)
				proxy.On("PathExists", mock.Anything, "/a").Return(true)
				proxy.On("PathExists", mock.Anything, present.CheckoutPath).Return(true)
			},
			expectedCount: 0,
		},
		{
			name: "Success: unmerged work is judged against the base the worktree falls back to",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				child := Worktree{ID: "wt-4", RepositoryPath: "/a", OwnerName: "child", Branch: "cajex/child", BaseBranch: "cajex/gone", CheckoutPath: "/a/.worktrees/wt-4"}
				repository.On("ListAll", mock.Anything).Return([]Worktree{child}, nil)
				proxy.On("PathExists", mock.Anything, "/a").Return(true)
				proxy.On("PathExists", mock.Anything, child.CheckoutPath).Return(false)
				proxy.On("BranchExists", mock.Anything, "/a", "cajex/gone").Return(false, nil)
				repository.On("ListByRepository", mock.Anything, "/a").Return([]Worktree{child}, nil)
				proxy.On("DefaultBranch", mock.Anything, "/a").Return("main", nil)
				repository.On("UpdateBaseBranch", mock.Anything, "wt-4", "main").Return(nil)
				proxy.On("BranchExists", mock.Anything, "/a", "cajex/child").Return(true, nil)
				proxy.On("BranchTip", mock.Anything, "/a", "main").Return(NewBranchTipVo("tip", "tip-tree"), nil)
				proxy.On("MergeTree", mock.Anything, "/a", "tip", "cajex/child").Return(NewMergeTreeVo("merged-tree", nil), nil)
			},
			expectedCount: 0,
		},
		{
			name: "Fail: no base can be found, so the worktree is kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				child := Worktree{ID: "wt-4", RepositoryPath: "/a", OwnerName: "child", Branch: "cajex/child", BaseBranch: "cajex/gone", CheckoutPath: "/a/.worktrees/wt-4"}
				repository.On("ListAll", mock.Anything).Return([]Worktree{child}, nil)
				proxy.On("PathExists", mock.Anything, "/a").Return(true)
				proxy.On("PathExists", mock.Anything, child.CheckoutPath).Return(false)
				proxy.On("BranchExists", mock.Anything, "/a", "cajex/gone").Return(false, nil)
				repository.On("ListByRepository", mock.Anything, "/a").Return([]Worktree{child}, nil)
				proxy.On("DefaultBranch", mock.Anything, "/a").Return("", ErrBaseBranchNotFound)
			},
			expectedCount: 0,
			expectedError: ErrBaseBranchNotFound,
		},
		{
			name: "Fail: the branch cannot be looked up, so the worktree is kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{vanished}, nil)
				forgettable(proxy, vanished)
				proxy.On("BranchExists", mock.Anything, "/a", "cajex/api").Return(false, errBoom)
			},
			expectedCount: 0,
			expectedError: errBoom,
		},
		{
			name: "Fail: the base's tip cannot be read, so the worktree is kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{vanished}, nil)
				forgettable(proxy, vanished)
				proxy.On("BranchExists", mock.Anything, "/a", "cajex/api").Return(true, nil)
				proxy.On("BranchTip", mock.Anything, "/a", "main").Return(nil, errBoom)
			},
			expectedCount: 0,
			expectedError: errBoom,
		},
		{
			name: "Fail: the merge cannot be tried, so the worktree is kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{vanished}, nil)
				forgettable(proxy, vanished)
				proxy.On("BranchExists", mock.Anything, "/a", "cajex/api").Return(true, nil)
				proxy.On("BranchTip", mock.Anything, "/a", "main").Return(NewBranchTipVo("tip", "tip-tree"), nil)
				proxy.On("MergeTree", mock.Anything, "/a", "tip", "cajex/api").Return(nil, errBoom)
			},
			expectedCount: 0,
			expectedError: errBoom,
		},
		{
			name: "Fail: listing breaks",
			setup: func(repository *MockWorktreeRepository, _ *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: one worktree fails, the others are still cleaned",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{vanished, elsewhere}, nil)
				forgettable(proxy, vanished)
				forgettable(proxy, elsewhere)
				judged(proxy, vanished, "tip-tree", nil)
				judged(proxy, elsewhere, "tip-tree", nil)
				proxy.On("RemoveWorktree", mock.Anything, "/a", vanished.CheckoutPath).Return(errBoom)
				removable(repository, proxy, elsewhere)
			},
			expectedCount: 1,
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
			tt.setup(repository, proxy)

			result, err := NewWorktreeUseCase(repository, proxy, nobodyWorking()).CollectGarbage(context.Background())

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.expectedCount, result.ForgottenCount)
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
			if tt.expectedCount == 0 {
				repository.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
				proxy.AssertNotCalled(t, "DeleteBranch", mock.Anything, mock.Anything, mock.Anything)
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

			err := tt.act(NewWorktreeUseCase(repository, proxy, agents))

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

		result, err := NewWorktreeUseCase(repository, proxy, agents).Merge(context.Background(), MergeWorktreeDto{WorktreeID: "wt-1", Message: "m"})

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

			_, err := NewWorktreeUseCase(repository, proxy, nobodyWorking()).Create(ctx, CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice"})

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
	useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking())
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

func TestWorktreeUseCase_Merge(t *testing.T) {
	record := &Worktree{ID: "wt-1", RepositoryPath: "/repo", OwnerName: "Coder 1", Branch: "cajex/coder-1", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1"}
	tip := NewBranchTipVo("tip-commit", "tip-tree")
	cleanMerge := NewMergeTreeVo("merged-tree", nil)
	commitDto := func(message string) CommitTreeDto {
		return CommitTreeDto{RepositoryPath: "/repo", TreeID: "merged-tree", ParentCommitID: "tip-commit", Message: message}
	}
	// ready arms everything up to (not including) the open-folder check.
	ready := func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
		repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
		proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
		proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(false, nil)
		proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
		proxy.On("MergeTree", mock.Anything, "/repo", "tip-commit", "cajex/coder-1").Return(cleanMerge, nil)
		proxy.On("BranchTip", mock.Anything, "/repo", "main").Return(tip, nil)
	}
	removalSucceeds := func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
		proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(nil)
		proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/coder-1").Return(nil)
		repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record}, nil)
		repository.On("Delete", mock.Anything, "wt-1").Return(nil)
	}
	longCommit := "0123456789abcdef0123456789abcdef01234567"

	tests := []struct {
		name           string
		input          MergeWorktreeDto
		setup          func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy)
		expected       MergeResultDto
		expectedError  error
		expectedDetail string
	}{
		{
			name:  "Success: base branch open nowhere is moved with a compare-and-swap",
			input: MergeWorktreeDto{WorktreeID: "wt-1", Message: "add a and b"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				ready(repository, proxy)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, nil)
				proxy.On("CommitTree", mock.Anything, commitDto("add a and b")).Return("new-commit", nil)
				proxy.On("UpdateBranch", mock.Anything, "/repo", "main", "new-commit", "tip-commit").Return(nil)
			},
			expected: MergeResultDto{Outcome: MergeOutcomeMerged, BaseBranch: "main", MergedCommitID: "new-commit"},
		},
		{
			name:  "Success: a merge allowed into its base branch writes there",
			input: MergeWorktreeDto{WorktreeID: "wt-1", Message: "m", ApprovedBaseBranch: "main"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				ready(repository, proxy)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, nil)
				proxy.On("CommitTree", mock.Anything, commitDto("m")).Return("new-commit", nil)
				proxy.On("UpdateBranch", mock.Anything, "/repo", "main", "new-commit", "tip-commit").Return(nil)
			},
			expected: MergeResultDto{Outcome: MergeOutcomeMerged, BaseBranch: "main", MergedCommitID: "new-commit"},
		},
		{
			name:  "Fail: a merge allowed into another base branch is refused once the lock is held",
			input: MergeWorktreeDto{WorktreeID: "wt-1", ApprovedBaseBranch: "cajex/approved"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
				proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(false, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
			},
			expectedError:  ErrMergeBaseChanged,
			expectedDetail: "main",
		},
		{
			name:  "Success: the record is read again once the lock is held",
			input: MergeWorktreeDto{WorktreeID: "wt-1", Message: "m"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				stale := *record
				stale.BaseBranch = "cajex/removed"
				repository.On("FindByID", mock.Anything, "wt-1").Return(&stale, nil).Once()
				ready(repository, proxy)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, nil)
				proxy.On("CommitTree", mock.Anything, commitDto("m")).Return("new-commit", nil)
				proxy.On("UpdateBranch", mock.Anything, "/repo", "main", "new-commit", "tip-commit").Return(nil)
			},
			expected: MergeResultDto{Outcome: MergeOutcomeMerged, BaseBranch: "main", MergedCommitID: "new-commit"},
		},
		{
			name:  "Fail: a record gone once the lock is held",
			input: MergeWorktreeDto{WorktreeID: "wt-1"},
			setup: func(repository *MockWorktreeRepository, _ *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil).Once()
				repository.On("FindByID", mock.Anything, "wt-1").Return(nil, ErrWorktreeNotFound).Once()
			},
			expectedError: ErrWorktreeNotFound,
		},
		{
			name:  "Success: no message names the owner",
			input: MergeWorktreeDto{WorktreeID: "wt-1"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				ready(repository, proxy)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, nil)
				proxy.On("CommitTree", mock.Anything, commitDto("Merge work of Coder 1 (cajex/coder-1)")).Return("new-commit", nil)
				proxy.On("UpdateBranch", mock.Anything, "/repo", "main", "new-commit", "tip-commit").Return(nil)
			},
			expected: MergeResultDto{Outcome: MergeOutcomeMerged, BaseBranch: "main", MergedCommitID: "new-commit"},
		},
		{
			name:  "Success: base branch open in a clean folder is fast-forwarded there",
			input: MergeWorktreeDto{WorktreeID: "wt-1", Message: "m"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				ready(repository, proxy)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("/repo", true, nil)
				proxy.On("HasUncommittedTrackedChanges", mock.Anything, "/repo").Return(false, nil)
				proxy.On("CommitTree", mock.Anything, commitDto("m")).Return("new-commit", nil)
				proxy.On("FastForwardCheckout", mock.Anything, "/repo", "new-commit").Return(nil)
			},
			expected: MergeResultDto{Outcome: MergeOutcomeMerged, BaseBranch: "main", MergedCommitID: "new-commit"},
		},
		{
			name:  "Success: removal is done when asked",
			input: MergeWorktreeDto{WorktreeID: "wt-1", Message: "m", Remove: true},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				ready(repository, proxy)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, nil)
				proxy.On("CommitTree", mock.Anything, commitDto("m")).Return("new-commit", nil)
				proxy.On("UpdateBranch", mock.Anything, "/repo", "main", "new-commit", "tip-commit").Return(nil)
				removalSucceeds(repository, proxy)
			},
			expected: MergeResultDto{Outcome: MergeOutcomeMerged, BaseBranch: "main", MergedCommitID: "new-commit", Removed: true},
		},
		{
			name:  "Success: a worktree folder that is gone is not checked for edits",
			input: MergeWorktreeDto{WorktreeID: "wt-1", Message: "m"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(false)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
				proxy.On("MergeTree", mock.Anything, "/repo", "tip-commit", "cajex/coder-1").Return(cleanMerge, nil)
				proxy.On("BranchTip", mock.Anything, "/repo", "main").Return(tip, nil)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, nil)
				proxy.On("CommitTree", mock.Anything, commitDto("m")).Return("new-commit", nil)
				proxy.On("UpdateBranch", mock.Anything, "/repo", "main", "new-commit", "tip-commit").Return(nil)
			},
			expected: MergeResultDto{Outcome: MergeOutcomeMerged, BaseBranch: "main", MergedCommitID: "new-commit"},
		},
		{
			name:  "Conflict: the files come back and nothing else is called",
			input: MergeWorktreeDto{WorktreeID: "wt-1", Remove: true},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
				proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(false, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
				proxy.On("BranchTip", mock.Anything, "/repo", "main").Return(tip, nil)
				proxy.On("MergeTree", mock.Anything, "/repo", "tip-commit", "cajex/coder-1").Return(NewMergeTreeVo("t", []string{"two.txt", "one.txt"}), nil)
			},
			expected: MergeResultDto{Outcome: MergeOutcomeConflict, BaseBranch: "main", ConflictingPaths: []string{"one.txt", "two.txt"}},
		},
		{
			name:  "Fail: unknown worktree",
			input: MergeWorktreeDto{WorktreeID: "wt-1"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(nil, ErrWorktreeNotFound)
			},
			expectedError: ErrWorktreeNotFound,
		},
		{
			name:  "Fail: unsaved edits in the worktree",
			input: MergeWorktreeDto{WorktreeID: "wt-1"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
				proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(true, nil)
			},
			expectedError: ErrWorktreeHasUncommittedChanges,
		},
		{
			name:  "Fail: the edit check fails",
			input: MergeWorktreeDto{WorktreeID: "wt-1"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
				proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Success: a deleted base branch falls back to the default branch, which receives the merge",
			input: MergeWorktreeDto{WorktreeID: "wt-1", Message: "m"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
				proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(false, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(false, nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record}, nil)
				proxy.On("DefaultBranch", mock.Anything, "/repo").Return("trunk", nil)
				repository.On("UpdateBaseBranch", mock.Anything, "wt-1", "trunk").Return(nil)
				proxy.On("BranchTip", mock.Anything, "/repo", "trunk").Return(tip, nil)
				proxy.On("MergeTree", mock.Anything, "/repo", "tip-commit", "cajex/coder-1").Return(cleanMerge, nil)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "trunk").Return("", false, nil)
				proxy.On("CommitTree", mock.Anything, commitDto("m")).Return("new-commit", nil)
				proxy.On("UpdateBranch", mock.Anything, "/repo", "trunk", "new-commit", "tip-commit").Return(nil)
			},
			expected: MergeResultDto{Outcome: MergeOutcomeMerged, BaseBranch: "trunk", MergedCommitID: "new-commit"},
		},
		{
			name:  "Fail: base branch deleted and the repository has no default branch",
			input: MergeWorktreeDto{WorktreeID: "wt-1"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
				proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(false, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(false, nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record}, nil)
				proxy.On("DefaultBranch", mock.Anything, "/repo").Return("", ErrBaseBranchNotFound)
			},
			expectedError: ErrBaseBranchNotFound,
		},
		{
			name:  "Fail: the base branch lookup fails",
			input: MergeWorktreeDto{WorktreeID: "wt-1"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
				proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(false, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: the dry run fails",
			input: MergeWorktreeDto{WorktreeID: "wt-1"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
				proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(false, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
				proxy.On("BranchTip", mock.Anything, "/repo", "main").Return(tip, nil)
				proxy.On("MergeTree", mock.Anything, "/repo", "tip-commit", "cajex/coder-1").Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: the base tip cannot be read",
			input: MergeWorktreeDto{WorktreeID: "wt-1"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
				proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(false, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
				proxy.On("BranchTip", mock.Anything, "/repo", "main").Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: nothing new to merge",
			input: MergeWorktreeDto{WorktreeID: "wt-1"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
				proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(false, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
				proxy.On("MergeTree", mock.Anything, "/repo", "tip-commit", "cajex/coder-1").Return(NewMergeTreeVo("tip-tree", nil), nil)
				proxy.On("BranchTip", mock.Anything, "/repo", "main").Return(tip, nil)
			},
			expectedError: ErrNothingToMerge,
		},
		{
			name:  "Fail: the open-folder lookup fails",
			input: MergeWorktreeDto{WorktreeID: "wt-1"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				ready(repository, proxy)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: unsaved edits in the open folder name that folder",
			input: MergeWorktreeDto{WorktreeID: "wt-1"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				ready(repository, proxy)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("/repo", true, nil)
				proxy.On("HasUncommittedTrackedChanges", mock.Anything, "/repo").Return(true, nil)
			},
			expectedError:  ErrBaseCheckoutHasUncommittedChanges,
			expectedDetail: "base branch is checked out with uncommitted changes: /repo",
		},
		{
			name:  "Fail: the open folder edit check fails",
			input: MergeWorktreeDto{WorktreeID: "wt-1"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				ready(repository, proxy)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("/repo", true, nil)
				proxy.On("HasUncommittedTrackedChanges", mock.Anything, "/repo").Return(false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: writing the change fails",
			input: MergeWorktreeDto{WorktreeID: "wt-1", Message: "m"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				ready(repository, proxy)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, nil)
				proxy.On("CommitTree", mock.Anything, commitDto("m")).Return("", errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: the base branch moved meanwhile",
			input: MergeWorktreeDto{WorktreeID: "wt-1", Message: "m", Remove: true},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				ready(repository, proxy)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, nil)
				proxy.On("CommitTree", mock.Anything, commitDto("m")).Return("new-commit", nil)
				proxy.On("UpdateBranch", mock.Anything, "/repo", "main", "new-commit", "tip-commit").Return(ErrBaseBranchMoved)
			},
			expectedError: ErrBaseBranchMoved,
		},
		{
			name:  "Fail: an untracked file would be overwritten in the open folder",
			input: MergeWorktreeDto{WorktreeID: "wt-1", Message: "m"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				ready(repository, proxy)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("/repo", true, nil)
				proxy.On("HasUncommittedTrackedChanges", mock.Anything, "/repo").Return(false, nil)
				proxy.On("CommitTree", mock.Anything, commitDto("m")).Return("new-commit", nil)
				proxy.On("FastForwardCheckout", mock.Anything, "/repo", "new-commit").Return(ErrUntrackedFileWouldBeOverwritten)
			},
			expectedError: ErrUntrackedFileWouldBeOverwritten,
		},
		{
			name:  "Fail: removal after the merge fails and the merge stands",
			input: MergeWorktreeDto{WorktreeID: "wt-1", Message: "m", Remove: true},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				ready(repository, proxy)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, nil)
				proxy.On("CommitTree", mock.Anything, commitDto("m")).Return(longCommit, nil)
				proxy.On("UpdateBranch", mock.Anything, "/repo", "main", longCommit, "tip-commit").Return(nil)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(errBoom)
			},
			expected:       MergeResultDto{Outcome: MergeOutcomeMerged, BaseBranch: "main", MergedCommitID: longCommit},
			expectedError:  ErrMergedButNotRemoved,
			expectedDetail: "merged but the worktree could not be removed: 0123456789ab",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
			tt.setup(repository, proxy)

			result, err := NewWorktreeUseCase(repository, proxy, nobodyWorking()).Merge(context.Background(), tt.input)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				if tt.expectedDetail != "" {
					assert.Contains(t, err.Error(), tt.expectedDetail)
				}
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.expected, result)
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
		})
	}
}

func TestWorktreeUseCase_Diff(t *testing.T) {
	record := &Worktree{ID: "wt-1", RepositoryPath: "/repo", Branch: "cajex/alice", BaseBranch: "main"}
	changes := []FileChangeDto{{Path: "a.txt", AddedLines: 3}, {Path: "README", AddedLines: 1, RemovedLines: 1}}
	tests := []struct {
		name          string
		setup         func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy)
		expected      []FileChangeDto
		expectedError error
	}{
		{
			name: "Success: the files the branch changed",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
				proxy.On("DiffStat", mock.Anything, "/repo", "main", "cajex/alice").Return(changes, nil)
			},
			expected: changes,
		},
		{
			name: "Fail: unknown worktree",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(nil, ErrWorktreeNotFound)
			},
			expectedError: ErrWorktreeNotFound,
		},
		{
			name: "Success: a deleted base branch falls back to the default branch",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(false, nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record}, nil)
				proxy.On("DefaultBranch", mock.Anything, "/repo").Return("trunk", nil)
				repository.On("UpdateBaseBranch", mock.Anything, "wt-1", "trunk").Return(nil)
				proxy.On("DiffStat", mock.Anything, "/repo", "trunk", "cajex/alice").Return(changes, nil)
			},
			expected: changes,
		},
		{
			name: "Fail: base branch deleted and the repository has no default branch",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(false, nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record}, nil)
				proxy.On("DefaultBranch", mock.Anything, "/repo").Return("", ErrBaseBranchNotFound)
			},
			expectedError: ErrBaseBranchNotFound,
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

			result, err := NewWorktreeUseCase(repository, proxy, nobodyWorking()).Diff(context.Background(), "wt-1")

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.expected, result)
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
		})
	}
}

func TestWorktreeUseCase_DiffStats(t *testing.T) {
	record := &Worktree{ID: "wt-1", RepositoryPath: "/repo", CheckoutPath: "/repo/.worktrees/wt-1", BaseBranch: "main"}
	tests := []struct {
		name          string
		setup         func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy)
		expected      DiffStatsDto
		expectedError error
	}{
		{
			name: "Success: counts come from the checkout against its base branch",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
				proxy.On("DiffStats", mock.Anything, "/repo/.worktrees/wt-1", "main").Return(DiffStatsDto{FilesChanged: 1, Insertions: 3}, nil)
			},
			expected: DiffStatsDto{BaseBranch: "main", FilesChanged: 1, Insertions: 3},
		},
		{
			name: "Fail: unknown worktree",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(nil, ErrWorktreeNotFound)
			},
			expectedError: ErrWorktreeNotFound,
		},
		{
			name: "Fail: the counting fails",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
				proxy.On("DiffStats", mock.Anything, mock.Anything, mock.Anything).Return(DiffStatsDto{}, ErrBaseBranchNotFound)
			},
			expectedError: ErrBaseBranchNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
			tt.setup(repository, proxy)

			stats, err := NewWorktreeUseCase(repository, proxy, nobodyWorking()).DiffStats(context.Background(), "wt-1")

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expected, stats)
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
		})
	}
}

func TestWorktreeUseCase_DiffStats_DeletedBaseBranch(t *testing.T) {
	// coder-b was cut from coder-a, coder-a from coder-x, coder-x from develop.
	coderB := Worktree{ID: "wt-b", RepositoryPath: "/repo", Branch: "cajex/coder-b", BaseBranch: "cajex/coder-a", CheckoutPath: "/repo/.worktrees/wt-b"}
	coderA := Worktree{ID: "wt-a", RepositoryPath: "/repo", Branch: "cajex/coder-a", BaseBranch: "cajex/coder-x"}
	coderX := Worktree{ID: "wt-x", RepositoryPath: "/repo", Branch: "cajex/coder-x", BaseBranch: "develop"}
	counted := DiffStatsDto{FilesChanged: 2, Insertions: 5}
	tests := []struct {
		name          string
		setup         func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy)
		expected      DiffStatsDto
		expectedError error
	}{
		{
			name: "Success: falls back to the branch the deleted base was cut from",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{coderA, coderB, coderX}, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/coder-a").Return(false, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/coder-x").Return(true, nil)
				repository.On("UpdateBaseBranch", mock.Anything, "wt-b", "cajex/coder-x").Return(nil)
				proxy.On("DiffStats", mock.Anything, "/repo/.worktrees/wt-b", "cajex/coder-x").Return(counted, nil)
			},
			expected: DiffStatsDto{BaseBranch: "cajex/coder-x", FilesChanged: 2, Insertions: 5},
		},
		{
			name: "Success: walks the chain past every deleted branch",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{coderA, coderB, coderX}, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/coder-a").Return(false, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/coder-x").Return(false, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "develop").Return(true, nil)
				repository.On("UpdateBaseBranch", mock.Anything, "wt-b", "develop").Return(nil)
				proxy.On("DiffStats", mock.Anything, "/repo/.worktrees/wt-b", "develop").Return(counted, nil)
			},
			expected: DiffStatsDto{BaseBranch: "develop", FilesChanged: 2, Insertions: 5},
		},
		{
			name: "Success: a deleted base with no recorded worktree falls back to the default branch",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{coderB}, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/coder-a").Return(false, nil)
				proxy.On("DefaultBranch", mock.Anything, "/repo").Return("main", nil)
				repository.On("UpdateBaseBranch", mock.Anything, "wt-b", "main").Return(nil)
				proxy.On("DiffStats", mock.Anything, "/repo/.worktrees/wt-b", "main").Return(counted, nil)
			},
			expected: DiffStatsDto{BaseBranch: "main", FilesChanged: 2, Insertions: 5},
		},
		{
			name: "Success: a chain that loops back on itself ends at the default branch",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				looped := Worktree{ID: "wt-a", RepositoryPath: "/repo", Branch: "cajex/coder-a", BaseBranch: "cajex/coder-b"}
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{looped, coderB}, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/coder-a").Return(false, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/coder-b").Return(false, nil)
				proxy.On("DefaultBranch", mock.Anything, "/repo").Return("main", nil)
				repository.On("UpdateBaseBranch", mock.Anything, "wt-b", "main").Return(nil)
				proxy.On("DiffStats", mock.Anything, "/repo/.worktrees/wt-b", "main").Return(counted, nil)
			},
			expected: DiffStatsDto{BaseBranch: "main", FilesChanged: 2, Insertions: 5},
		},
		{
			name: "Fail: no branch of the chain exists and there is no default branch",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{coderB}, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/coder-a").Return(false, nil)
				proxy.On("DefaultBranch", mock.Anything, "/repo").Return("", ErrBaseBranchNotFound)
			},
			expectedError: ErrBaseBranchNotFound,
		},
		{
			name: "Fail: the recorded worktrees cannot be listed",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListByRepository", mock.Anything, "/repo").Return(nil, errBoom)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/coder-a").Return(false, nil)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: a branch of the chain cannot be looked up",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{coderA, coderB}, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/coder-a").Return(false, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/coder-x").Return(false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: the corrected base cannot be stored",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{coderB}, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/coder-a").Return(false, nil)
				proxy.On("DefaultBranch", mock.Anything, "/repo").Return("main", nil)
				repository.On("UpdateBaseBranch", mock.Anything, "wt-b", "main").Return(errBoom)
			},
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
			record := coderB
			repository.On("FindByID", mock.Anything, "wt-b").Return(&record, nil)
			tt.setup(repository, proxy)

			stats, err := NewWorktreeUseCase(repository, proxy, nobodyWorking()).DiffStats(context.Background(), "wt-b")

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expected, stats)
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
		})
	}
}

func TestWorktreeUseCase_DiffStats_NoRecordedBaseBranch(t *testing.T) {
	record := &Worktree{ID: "wt-1", RepositoryPath: "/repo", Branch: "cajex/alice", CheckoutPath: "/repo/.worktrees/wt-1"}
	repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
	repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
	proxy.On("BranchExists", mock.Anything, "/repo", "").Return(false, nil)
	repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record}, nil)
	proxy.On("DefaultBranch", mock.Anything, "/repo").Return("main", nil)
	repository.On("UpdateBaseBranch", mock.Anything, "wt-1", "main").Return(nil)
	proxy.On("DiffStats", mock.Anything, "/repo/.worktrees/wt-1", "main").Return(DiffStatsDto{}, nil)

	stats, err := NewWorktreeUseCase(repository, proxy, nobodyWorking()).DiffStats(context.Background(), "wt-1")

	require.NoError(t, err)
	assert.Equal(t, DiffStatsDto{BaseBranch: "main"}, stats)
	repository.AssertExpectations(t)
	proxy.AssertExpectations(t)
}

func TestWorktreeUseCase_MergeTargetOf(t *testing.T) {
	child := Worktree{ID: "wt-g", RepositoryPath: "/repo", Branch: "cajex/g", BaseBranch: "cajex/h2", CheckoutPath: "/repo/.worktrees/wt-g"}
	sibling := Worktree{ID: "wt-h2", RepositoryPath: "/repo", Branch: "cajex/h2", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-h2"}
	onMain := Worktree{ID: "wt-h1", RepositoryPath: "/repo", Branch: "cajex/h1", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-h1"}
	tests := []struct {
		name           string
		worktreeID     string
		mockSetup      func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy)
		expectedTarget authorization.MergeTargetVo
		expectedError  error
	}{
		{
			name: "Success: a base branch that is another worktree's branch names that worktree", worktreeID: "wt-g",
			mockSetup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-g").Return(&child, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/h2").Return(true, nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{onMain, sibling, child}, nil)
			},
			expectedTarget: authorization.MergeTargetVo{BaseBranch: "cajex/h2", WorktreeID: "wt-h2"},
		},
		{
			name: "Success: a base branch no worktree owns names none", worktreeID: "wt-h1",
			mockSetup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-h1").Return(&onMain, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{onMain, sibling, child}, nil)
			},
			expectedTarget: authorization.MergeTargetVo{BaseBranch: "main"},
		},
		{
			name: "Success: a base branch spelled in other letters' case still names its worktree", worktreeID: "wt-c",
			mockSetup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				shouting := Worktree{ID: "wt-c", RepositoryPath: "/repo", Branch: "cajex/c", BaseBranch: "CAJEX/H2", CheckoutPath: "/repo/.worktrees/wt-c"}
				repository.On("FindByID", mock.Anything, "wt-c").Return(&shouting, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "CAJEX/H2").Return(true, nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{onMain, sibling, shouting}, nil)
			},
			expectedTarget: authorization.MergeTargetVo{BaseBranch: "CAJEX/H2", WorktreeID: "wt-h2"},
		},
		{
			name: "Fail: an unknown worktree", worktreeID: "wt-x",
			mockSetup: func(repository *MockWorktreeRepository, _ *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-x").Return(nil, ErrWorktreeNotFound)
			},
			expectedError: ErrWorktreeNotFound,
		},
		{
			name: "Fail: a base that cannot be checked", worktreeID: "wt-g",
			mockSetup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-g").Return(&child, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/h2").Return(false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: records that cannot be listed", worktreeID: "wt-g",
			mockSetup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("FindByID", mock.Anything, "wt-g").Return(&child, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/h2").Return(true, nil)
				repository.On("ListByRepository", mock.Anything, "/repo").Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
			tt.mockSetup(repository, proxy)

			target, err := NewWorktreeUseCase(repository, proxy, nobodyWorking()).MergeTargetOf(context.Background(), tt.worktreeID)

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expectedTarget, target)
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
		})
	}
}
