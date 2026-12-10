package worktree

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/internal/project"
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
			// No branch is left behind unless a case says so.
			proxy.On("BranchesWithPrefix", mock.Anything, mock.Anything, "cajex/").Return([]string{}, nil).Maybe()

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

func TestWorktreeUseCase_CollectGarbage_ReclaimsLeftBranches(t *testing.T) {
	owned := Worktree{ID: "wt-2", RepositoryPath: "/a", OwnerName: "web", Branch: "cajex/web", BaseBranch: "main", CheckoutPath: "/a/.worktrees/wt-2"}
	// reachable arms repository /a with the worktree owned and the given branches under cajex/.
	reachable := func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy, branches ...string) {
		repository.On("ListAll", mock.Anything).Return([]Worktree{owned}, nil)
		proxy.On("PathExists", mock.Anything, "/a").Return(true)
		proxy.On("PathExists", mock.Anything, owned.CheckoutPath).Return(true)
		proxy.On("BranchesWithPrefix", mock.Anything, "/a", "cajex/").Return(append([]string{"cajex/web"}, branches...), nil)
		repository.On("ListByRepository", mock.Anything, "/a").Return([]Worktree{owned}, nil)
	}
	// onMain arms the default branch main with its tip.
	onMain := func(proxy *MockWorktreeProxy) {
		proxy.On("DefaultBranch", mock.Anything, "/a").Return("main", nil)
		proxy.On("BranchTip", mock.Anything, "/a", "main").Return(NewBranchTipVo("tip", "tip-tree"), nil)
	}
	// left arms one branch no worktree owns: checked out or not, and the tree merging it into main gives.
	left := func(proxy *MockWorktreeProxy, branch string, checkedOut bool, mergedTree string, conflicts []string) {
		proxy.On("CheckoutOfBranch", mock.Anything, "/a", branch).Return("", checkedOut, nil)
		if !checkedOut {
			proxy.On("MergeTree", mock.Anything, "/a", "tip", branch).Return(NewMergeTreeVo(mergedTree, conflicts), nil)
		}
	}
	tests := []struct {
		name          string
		projects      []project.ProjectDto
		setup         func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy)
		deleted       []string
		expectedError error
	}{
		{
			name: "Success: a left branch whose content is on the default branch is deleted",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				reachable(repository, proxy, "cajex/api")
				onMain(proxy)
				left(proxy, "cajex/api", false, "tip-tree", nil)
				proxy.On("DeleteBranch", mock.Anything, "/a", "cajex/api").Return(nil)
			},
			deleted: []string{"cajex/api"},
		},
		{
			name: "Success: a left branch with work the default branch lacks is kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				reachable(repository, proxy, "cajex/api")
				onMain(proxy)
				left(proxy, "cajex/api", false, "merged-tree", nil)
			},
		},
		{
			name: "Success: a left branch that would conflict is kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				reachable(repository, proxy, "cajex/api")
				onMain(proxy)
				left(proxy, "cajex/api", false, "tip-tree", []string{"a.txt"})
			},
		},
		{
			name: "Success: a left branch checked out in some folder is kept",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				reachable(repository, proxy, "cajex/api")
				onMain(proxy)
				left(proxy, "cajex/api", true, "", nil)
			},
		},
		{
			name: "Success: a branch whose worktree was cut after the listing is owned, not left",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{owned}, nil)
				proxy.On("PathExists", mock.Anything, "/a").Return(true)
				proxy.On("PathExists", mock.Anything, owned.CheckoutPath).Return(true)
				proxy.On("BranchesWithPrefix", mock.Anything, "/a", "cajex/").Return([]string{"cajex/web", "cajex/new"}, nil)
				cut := Worktree{ID: "wt-9", RepositoryPath: "/a", Branch: "cajex/new", BaseBranch: "main", CheckoutPath: "/a/.worktrees/wt-9"}
				repository.On("ListByRepository", mock.Anything, "/a").Return([]Worktree{owned, cut}, nil)
				proxy.On("PathExists", mock.Anything, cut.CheckoutPath).Return(true)
			},
		},
		{
			name: "Success: a repository without a default branch keeps every branch",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				reachable(repository, proxy, "cajex/api")
				proxy.On("DefaultBranch", mock.Anything, "/a").Return("", ErrBaseBranchNotFound)
			},
		},
		{
			name:     "Success: a Project Repository without worktrees is visited too",
			projects: []project.ProjectDto{{ProjectID: "p1", RootPath: "/w"}},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{}, nil)
				proxy.On("PathExists", mock.Anything, "/b").Return(true)
				proxy.On("BranchesWithPrefix", mock.Anything, "/b", "cajex/").Return([]string{"cajex/old"}, nil)
				repository.On("ListByRepository", mock.Anything, "/b").Return([]Worktree{}, nil)
				proxy.On("DefaultBranch", mock.Anything, "/b").Return("main", nil)
				proxy.On("BranchTip", mock.Anything, "/b", "main").Return(NewBranchTipVo("tip", "tip-tree"), nil)
				proxy.On("CheckoutOfBranch", mock.Anything, "/b", "cajex/old").Return("", false, nil)
				proxy.On("MergeTree", mock.Anything, "/b", "tip", "cajex/old").Return(NewMergeTreeVo("tip-tree", nil), nil)
				proxy.On("DeleteBranch", mock.Anything, "/b", "cajex/old").Return(nil)
			},
			deleted: []string{"cajex/old"},
		},
		{
			name: "Fail: one branch that cannot be deleted does not stop the others",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				reachable(repository, proxy, "cajex/api", "cajex/cli")
				onMain(proxy)
				left(proxy, "cajex/api", false, "tip-tree", nil)
				left(proxy, "cajex/cli", false, "tip-tree", nil)
				proxy.On("DeleteBranch", mock.Anything, "/a", "cajex/api").Return(errBoom)
				proxy.On("DeleteBranch", mock.Anything, "/a", "cajex/cli").Return(nil)
			},
			deleted:       []string{"cajex/cli"},
			expectedError: errBoom,
		},
		{
			name: "Fail: the branches cannot be listed",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				repository.On("ListAll", mock.Anything).Return([]Worktree{owned}, nil)
				proxy.On("PathExists", mock.Anything, "/a").Return(true)
				repository.On("ListByRepository", mock.Anything, "/a").Return([]Worktree{owned}, nil)
				proxy.On("PathExists", mock.Anything, owned.CheckoutPath).Return(true)
				proxy.On("BranchesWithPrefix", mock.Anything, "/a", "cajex/").Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: the default branch's tip cannot be read",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				reachable(repository, proxy, "cajex/api")
				proxy.On("DefaultBranch", mock.Anything, "/a").Return("main", nil)
				proxy.On("BranchTip", mock.Anything, "/a", "main").Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy, projects := new(MockWorktreeRepository), new(MockWorktreeProxy), new(MockProjectLister)
			projects.On("List", mock.Anything).Return(tt.projects, nil)
			// The Project at /w holds the repository /b.
			projects.On("Repositories", mock.Anything, "p1").Return([]project.ProjectRepositoryDto{{Place: "b", Folder: "/b"}}, nil).Maybe()
			tt.setup(repository, proxy)

			result, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), projects, new(MockProjectReader), testHome).CollectGarbage(context.Background())

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, len(tt.deleted), result.ReclaimedBranchCount)
			assert.Zero(t, result.ForgottenCount)
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
			if len(tt.deleted) == 0 && tt.expectedError == nil {
				proxy.AssertNotCalled(t, "DeleteBranch", mock.Anything, mock.Anything, mock.Anything)
			}
		})
	}
	t.Run("Fail: the projects cannot be listed", func(t *testing.T) {
		repository, proxy, projects := new(MockWorktreeRepository), new(MockWorktreeProxy), new(MockProjectLister)
		repository.On("ListAll", mock.Anything).Return([]Worktree{}, nil)
		projects.On("List", mock.Anything).Return(nil, errBoom)

		_, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), projects, new(MockProjectReader), testHome).CollectGarbage(context.Background())

		assert.ErrorIs(t, err, errBoom)
		proxy.AssertNotCalled(t, "DeleteBranch", mock.Anything, mock.Anything, mock.Anything)
	})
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
		projects.On("List", mock.Anything).Return([]project.ProjectDto{{ProjectID: "p1", RootPath: "/w"}}, nil)
		projects.On("Repositories", mock.Anything, "p1").Return([]project.ProjectRepositoryDto{{Place: "backend", Folder: "/w/backend"}}, nil)
		proxy.On("PathExists", mock.Anything, "/w/backend").Return(true)
		proxy.On("PathExists", mock.Anything, takenOver.CheckoutPath).Return(false)
		proxy.On("RemoveWorktree", mock.Anything, "/w/backend", takenOver.CheckoutPath).Return(nil)
		repository.On("Delete", mock.Anything, "wt-1").Return(nil)
		proxy.On("BranchesWithPrefix", mock.Anything, "/w/backend", "cajex/").Return([]string{}, nil)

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
		projects.On("List", mock.Anything).Return([]project.ProjectDto{}, nil)
		proxy.On("PathExists", mock.Anything, "/w/backend").Return(true)
		proxy.On("PathExists", mock.Anything, mine.CheckoutPath).Return(false)
		proxy.On("RemoveWorktree", mock.Anything, "/w/backend", mine.CheckoutPath).Return(nil)
		repository.On("Delete", mock.Anything, "wt-1").Return(nil)
		proxy.On("BranchesWithPrefix", mock.Anything, "/w/backend", "cajex/").Return([]string{"cajex/mine"}, nil)

		_, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), projects, new(MockProjectReader), testHome).CollectGarbage(context.Background())

		assert.NoError(t, err)
		proxy.AssertNotCalled(t, "DeleteBranch", mock.Anything, mock.Anything, mock.Anything)
	})
	t.Run("a Project whose repositories cannot be found is passed over", func(t *testing.T) {
		repository, proxy, projects := new(MockWorktreeRepository), new(MockWorktreeProxy), new(MockProjectLister)
		repository.On("ListAll", mock.Anything).Return([]Worktree{}, nil)
		projects.On("List", mock.Anything).Return([]project.ProjectDto{{ProjectID: "p1", RootPath: "/gone"}}, nil)
		projects.On("Repositories", mock.Anything, "p1").Return(nil, errBoom)

		result, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), projects, new(MockProjectReader), testHome).CollectGarbage(context.Background())

		assert.NoError(t, err)
		assert.Zero(t, result.ForgottenCount)
		proxy.AssertNotCalled(t, "PathExists", mock.Anything, mock.Anything)
	})
}
