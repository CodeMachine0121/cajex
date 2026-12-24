package worktree

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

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
	// listed records the worktrees: all of them, and each repository's as read again under its lock.
	listed := func(repository *MockWorktreeRepository, records ...Worktree) {
		repository.On("ListAll", mock.Anything).Return(records, nil)
		byRepository := map[string][]Worktree{}
		for _, record := range records {
			byRepository[record.RepositoryPath] = append(byRepository[record.RepositoryPath], record)
		}
		for repositoryPath, recorded := range byRepository {
			repository.On("ListByRepository", mock.Anything, repositoryPath).Return(recorded, nil).Maybe()
		}
	}
	removable := func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy, record Worktree) {
		proxy.On("RemoveWorktree", mock.Anything, record.RepositoryPath, record.CheckoutPath).Return(nil)
		proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
		proxy.On("DeleteBranch", mock.Anything, record.RepositoryPath, record.Branch).Return(nil)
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
				listed(repository, vanished, present)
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
				listed(repository, vanished)
				forgettable(proxy, vanished)
				proxy.On("BranchExists", mock.Anything, "/a", "cajex/api").Return(false, nil)
				removable(repository, proxy, vanished)
			},
			expectedCount: 1,
		},
		{
			name: "Success: a vanished worktree whose branch would conflict with its base is kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				listed(repository, vanished)
				forgettable(proxy, vanished)
				judged(proxy, vanished, "tip-tree", []string{"a.txt"})
			},
			expectedCount: 0,
		},
		{
			name: "Success: a vanished worktree with unmerged work is kept, and that is no failure",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				listed(repository, vanished)
				forgettable(proxy, vanished)
				judged(proxy, vanished, "merged-tree", nil)
			},
			expectedCount: 0,
		},
		{
			name: "Success: the worktrees of an unreachable repository are kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				listed(repository, vanished)
				proxy.On("PathExists", mock.Anything, "/a").Return(false)
			},
			expectedCount: 0,
		},
		{
			name: "Success: a worktree whose folder exists is kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				listed(repository, present)
				proxy.On("PathExists", mock.Anything, "/a").Return(true)
				proxy.On("PathExists", mock.Anything, present.CheckoutPath).Return(true)
			},
			expectedCount: 0,
		},
		{
			name: "Success: unmerged work is judged against the base the worktree falls back to",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				child := Worktree{ID: "wt-4", RepositoryPath: "/a", OwnerName: "child", Branch: "cajex/child", BaseBranch: "cajex/gone", CheckoutPath: "/a/.worktrees/wt-4"}
				listed(repository, child)
				proxy.On("PathExists", mock.Anything, "/a").Return(true)
				proxy.On("PathExists", mock.Anything, child.CheckoutPath).Return(false)
				proxy.On("BranchExists", mock.Anything, "/a", "cajex/gone").Return(false, nil)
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
				listed(repository, child)
				proxy.On("PathExists", mock.Anything, "/a").Return(true)
				proxy.On("PathExists", mock.Anything, child.CheckoutPath).Return(false)
				proxy.On("BranchExists", mock.Anything, "/a", "cajex/gone").Return(false, nil)
				proxy.On("DefaultBranch", mock.Anything, "/a").Return("", ErrBaseBranchNotFound)
			},
			expectedCount: 0,
			expectedError: ErrBaseBranchNotFound,
		},
		{
			name: "Fail: the branch cannot be looked up, so the worktree is kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				listed(repository, vanished)
				forgettable(proxy, vanished)
				proxy.On("BranchExists", mock.Anything, "/a", "cajex/api").Return(false, errBoom)
			},
			expectedCount: 0,
			expectedError: errBoom,
		},
		{
			name: "Fail: the base's tip cannot be read, so the worktree is kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				listed(repository, vanished)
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
				listed(repository, vanished)
				forgettable(proxy, vanished)
				proxy.On("BranchExists", mock.Anything, "/a", "cajex/api").Return(true, nil)
				proxy.On("BranchTip", mock.Anything, "/a", "main").Return(NewBranchTipVo("tip", "tip-tree"), nil)
				proxy.On("MergeTree", mock.Anything, "/a", "tip", "cajex/api").Return(nil, errBoom)
			},
			expectedCount: 0,
			expectedError: errBoom,
		},
		{
			name: "Success: a worktree removed after the first listing is not cleaned up again",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{vanished}, nil)
				proxy.On("PathExists", mock.Anything, "/a").Return(true)
				repository.On("ListByRepository", mock.Anything, "/a").Return([]Worktree{}, nil)
			},
			expectedCount: 0,
		},
		{
			name: "Fail: the worktrees cannot be read again under the lock, so the repository is skipped",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{vanished}, nil)
				proxy.On("PathExists", mock.Anything, "/a").Return(true)
				repository.On("ListByRepository", mock.Anything, "/a").Return(nil, errBoom)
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
				listed(repository, vanished, elsewhere)
				forgettable(proxy, vanished)
				forgettable(proxy, elsewhere)
				judged(proxy, vanished, "tip-tree", nil)
				judged(proxy, elsewhere, "tip-tree", nil)
				proxy.On("RemoveWorktree", mock.Anything, "/a", vanished.CheckoutPath).Return(errBoom)
				proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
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

			result, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome).CollectGarbage(context.Background())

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

func TestWorktreeUseCase_CollectGarbage_FolderProjects(t *testing.T) {
	takenOver := Worktree{
		ID: "wt-1", ProjectID: "p1", RepositoryPath: "/w/backend", RepositoryPlace: "backend", OwnerName: "api", Branch: "feature/login",
		BranchOrigin: "taken_over", BaseBranch: "develop", CheckoutPath: "/trees/workspace/backend/feature/login",
	}
	t.Run("a vanished worktree on a taken-over branch is forgotten and its branch kept", func(t *testing.T) {
		repository, proxy, projects := new(MockWorktreeRepository), new(MockWorktreeProxy), new(MockProjectLister)
		repository.On("ListAll", mock.Anything).Return([]Worktree{takenOver}, nil)
		repository.On("ListByRepository", mock.Anything, "/w/backend").Return([]Worktree{takenOver}, nil)
		proxy.On("PathExists", mock.Anything, "/w/backend").Return(true)
		proxy.On("PathExists", mock.Anything, takenOver.CheckoutPath).Return(false)
		proxy.On("RemoveWorktree", mock.Anything, "/w/backend", takenOver.CheckoutPath).Return(nil)
		proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
		repository.On("Delete", mock.Anything, "wt-1").Return(nil)

		result, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), projects, new(MockProjectReader), testHome).CollectGarbage(context.Background())

		assert.NoError(t, err)
		assert.Equal(t, 1, result.ForgottenCount)
		proxy.AssertNotCalled(t, "DeleteBranch", mock.Anything, mock.Anything, mock.Anything)
		proxy.AssertNotCalled(t, "MergeTree", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		repository.AssertExpectations(t)
	})
	t.Run("a forgotten taken-over branch under cajex/ is not reclaimed in the same round", func(t *testing.T) {
		mine := takenOver
		mine.Branch = "cajex/mine"
		repository, proxy, projects := new(MockWorktreeRepository), new(MockWorktreeProxy), new(MockProjectLister)
		repository.On("ListAll", mock.Anything).Return([]Worktree{mine}, nil)
		repository.On("ListByRepository", mock.Anything, "/w/backend").Return([]Worktree{mine}, nil)
		proxy.On("PathExists", mock.Anything, "/w/backend").Return(true)
		proxy.On("PathExists", mock.Anything, mine.CheckoutPath).Return(false)
		proxy.On("RemoveWorktree", mock.Anything, "/w/backend", mine.CheckoutPath).Return(nil)
		proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
		repository.On("Delete", mock.Anything, "wt-1").Return(nil)

		_, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), projects, new(MockProjectReader), testHome).CollectGarbage(context.Background())

		assert.NoError(t, err)
		proxy.AssertNotCalled(t, "DeleteBranch", mock.Anything, mock.Anything, mock.Anything)
	})
	t.Run("a branch no worktree owns is never deleted, whatever its name", func(t *testing.T) {
		repository, proxy, projects := new(MockWorktreeRepository), new(MockWorktreeProxy), new(MockProjectLister)
		repository.On("ListAll", mock.Anything).Return([]Worktree{}, nil)

		result, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), projects, new(MockProjectReader), testHome).CollectGarbage(context.Background())

		assert.NoError(t, err)
		assert.Zero(t, result.ForgottenCount)
		proxy.AssertNotCalled(t, "DeleteBranch", mock.Anything, mock.Anything, mock.Anything)
		projects.AssertNotCalled(t, "List", mock.Anything)
	})
}

func TestWorktreeUseCase_CollectGarbage_AFailingRoundLeavesNoRepositoryLocked(t *testing.T) {
	recorded := []Worktree{
		{ID: "wt-1", RepositoryPath: "/gone", CheckoutPath: "/trees/wt-1"},
		{ID: "wt-2", RepositoryPath: "/unlisted", CheckoutPath: "/trees/wt-2"},
		{ID: "wt-3", RepositoryPath: "/broken", Branch: "feature/login", BranchOrigin: "taken_over", CheckoutPath: "/trees/wt-3"},
	}
	repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
	repository.On("ListAll", mock.Anything).Return(recorded, nil)
	repository.On("ListByRepository", mock.Anything, "/unlisted").Return(nil, errBoom)
	repository.On("ListByRepository", mock.Anything, "/broken").Return(recorded[2:], nil)
	proxy.On("PathExists", mock.Anything, "/gone").Return(false)
	proxy.On("PathExists", mock.Anything, "/unlisted").Return(true)
	proxy.On("PathExists", mock.Anything, "/broken").Return(true)
	proxy.On("PathExists", mock.Anything, "/trees/wt-3").Return(false)
	proxy.On("RemoveWorktree", mock.Anything, "/broken", "/trees/wt-3").Return(errBoom)
	useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome)

	// A second round would wait for ever for a repository the first one left locked.
	for range 2 {
		result, err := useCase.CollectGarbage(context.Background())

		assert.ErrorIs(t, err, errBoom)
		assert.Zero(t, result.ForgottenCount)
	}

	repository.AssertNumberOfCalls(t, "ListByRepository", 4)
	proxy.AssertNumberOfCalls(t, "RemoveWorktree", 2)
}
