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

// testHome is the Worktree Home of the use cases under test.
var testHome = NewWorktreeHomeDomain("/trees")

// backendRequest asks for a worktree of the repository "backend" of the Project "workspace".
func backendRequest(branch, baseBranch string) CreateWorktreeDto {
	return CreateWorktreeDto{
		ProjectID: "id-workspace", ProjectName: "workspace", RepositoryPath: "/repo", RepositoryPlace: "backend",
		OwnerName: "Alice", Branch: branch, BaseBranch: baseBranch,
	}
}

func TestWorktreeUseCase_Create(t *testing.T) {
	type expectation struct {
		branch       string
		origin       string
		base         string
		checkoutPath string
		add          AddWorktreeDto
	}
	// upToBranch expects a create of /repo on main that reaches the branch decision.
	upToBranch := func(proxy *MockWorktreeProxy) {
		proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
		proxy.On("CurrentBranch", mock.Anything, "/repo").Return("main", nil)
	}
	stored := func(repository *MockWorktreeRepository, origin string) {
		repository.On("Create", mock.Anything, mock.MatchedBy(func(record *Worktree) bool {
			return record.ProjectID == "id-workspace" && record.RepositoryPlace == "backend" && record.BranchOrigin == origin
		})).Return(nil)
	}
	tests := []struct {
		name          string
		input         CreateWorktreeDto
		setup         func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy)
		expected      expectation
		expectedError error
	}{
		{
			name:  "Success: with no branch named, a branch is made up under cajex/ and started from the current branch",
			input: backendRequest("", ""),
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(false, nil)
				proxy.On("FolderIsTaken", mock.Anything, "/trees/workspace/backend/cajex/alice").Return(false)
				proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(nil)
				stored(repository, "started")
			},
			expected: expectation{
				branch: "cajex/alice", origin: "started", base: "main", checkoutPath: "/trees/workspace/backend/cajex/alice",
				add: AddWorktreeDto{RepositoryPath: "/repo", CheckoutPath: "/trees/workspace/backend/cajex/alice", Branch: "cajex/alice", Mode: AddWorktreeModeStart, BaseBranch: "main"},
			},
		},
		{
			name:  "Success: a branch that does not exist is started from the named base",
			input: backendRequest("feature/login", "develop"),
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("IsValidBranchName", mock.Anything, "feature/login").Return(true, nil)
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "develop").Return(true, nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "feature/login").Return(false, nil)
				proxy.On("RemoteBranch", mock.Anything, "/repo", "feature/login").Return("", false, nil)
				proxy.On("FolderIsTaken", mock.Anything, "/trees/workspace/backend/feature/login").Return(false)
				proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(nil)
				stored(repository, "started")
			},
			expected: expectation{
				branch: "feature/login", origin: "started", base: "develop", checkoutPath: "/trees/workspace/backend/feature/login",
				add: AddWorktreeDto{RepositoryPath: "/repo", CheckoutPath: "/trees/workspace/backend/feature/login", Branch: "feature/login", Mode: AddWorktreeModeStart, BaseBranch: "develop"},
			},
		},
		{
			name:  "Success: a branch that exists on this machine is taken over as it is, recording a base",
			input: backendRequest("feature/login", ""),
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("IsValidBranchName", mock.Anything, "feature/login").Return(true, nil)
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "feature/login").Return(true, nil)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "feature/login").Return("", false, nil)
				proxy.On("FolderIsTaken", mock.Anything, "/trees/workspace/backend/feature/login").Return(false)
				proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(nil)
				stored(repository, "taken_over")
			},
			expected: expectation{
				branch: "feature/login", origin: "taken_over", base: "main", checkoutPath: "/trees/workspace/backend/feature/login",
				add: AddWorktreeDto{RepositoryPath: "/repo", CheckoutPath: "/trees/workspace/backend/feature/login", Branch: "feature/login", Mode: AddWorktreeModeCheckout, BaseBranch: "main"},
			},
		},
		{
			name:  "Success: a branch only on the shared remote becomes a local branch following it",
			input: backendRequest("feature/login", ""),
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("IsValidBranchName", mock.Anything, "feature/login").Return(true, nil)
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "feature/login").Return(false, nil)
				proxy.On("RemoteBranch", mock.Anything, "/repo", "feature/login").Return("origin/feature/login", true, nil)
				proxy.On("FolderIsTaken", mock.Anything, "/trees/workspace/backend/feature/login").Return(false)
				proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(nil)
				stored(repository, "taken_over")
			},
			expected: expectation{
				branch: "feature/login", origin: "taken_over", base: "main", checkoutPath: "/trees/workspace/backend/feature/login",
				add: AddWorktreeDto{RepositoryPath: "/repo", CheckoutPath: "/trees/workspace/backend/feature/login", Branch: "feature/login", Mode: AddWorktreeModeTrack, BaseBranch: "main", RemoteRef: "origin/feature/login"},
			},
		},
		{
			name:  "Success: the repository at the Project Folder adds nothing to the path",
			input: CreateWorktreeDto{ProjectID: "id-workspace", ProjectName: "shop", RepositoryPath: "/repo", RepositoryPlace: ".", OwnerName: "Alice", Branch: "fix-2"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("IsValidBranchName", mock.Anything, "fix-2").Return(true, nil)
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "fix-2").Return(false, nil)
				proxy.On("RemoteBranch", mock.Anything, "/repo", "fix-2").Return("", false, nil)
				proxy.On("FolderIsTaken", mock.Anything, "/trees/shop/fix-2").Return(false)
				proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(nil)
				repository.On("Create", mock.Anything, mock.Anything).Return(nil)
			},
			expected: expectation{
				branch: "fix-2", origin: "started", base: "main", checkoutPath: "/trees/shop/fix-2",
				add: AddWorktreeDto{RepositoryPath: "/repo", CheckoutPath: "/trees/shop/fix-2", Branch: "fix-2", Mode: AddWorktreeModeStart, BaseBranch: "main"},
			},
		},
		{name: "Fail: relative repository path", input: CreateWorktreeDto{ProjectID: "p", ProjectName: "w", RepositoryPath: "repo", OwnerName: "Alice"}, setup: func(*MockWorktreeRepository, *MockWorktreeProxy) {}, expectedError: ErrRepositoryPathNotAbsolute},
		{name: "Fail: no Project", input: CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "Alice"}, setup: func(*MockWorktreeRepository, *MockWorktreeProxy) {}, expectedError: ErrNotInProject},
		{name: "Fail: unusable owner name before any git call", input: CreateWorktreeDto{ProjectID: "p", ProjectName: "w", RepositoryPath: "/repo", OwnerName: "!!"}, setup: func(*MockWorktreeRepository, *MockWorktreeProxy) {}, expectedError: ErrOwnerNameNotUsable},
		{
			name:  "Success: an owner name that makes no branch is fine when the branch is named",
			input: CreateWorktreeDto{ProjectID: "id-workspace", ProjectName: "workspace", RepositoryPath: "/repo", RepositoryPlace: "backend", OwnerName: "小明", Branch: "fix-1"},
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("IsValidBranchName", mock.Anything, "fix-1").Return(true, nil)
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "fix-1").Return(false, nil)
				proxy.On("RemoteBranch", mock.Anything, "/repo", "fix-1").Return("", false, nil)
				proxy.On("FolderIsTaken", mock.Anything, "/trees/workspace/backend/fix-1").Return(false)
				proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(nil)
				stored(repository, "started")
			},
			expected: expectation{
				branch: "fix-1", origin: "started", base: "main", checkoutPath: "/trees/workspace/backend/fix-1",
				add: AddWorktreeDto{RepositoryPath: "/repo", CheckoutPath: "/trees/workspace/backend/fix-1", Branch: "fix-1", Mode: AddWorktreeModeStart, BaseBranch: "main"},
			},
		},
		{
			name: "Fail: a branch name git refuses, before anything is created", input: backendRequest("feature..login", ""),
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("IsValidBranchName", mock.Anything, "feature..login").Return(false, nil)
			},
			expectedError: ErrBranchNameInvalid,
		},
		{
			name: "Fail: the branch name check breaks", input: backendRequest("feature/login", ""),
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("IsValidBranchName", mock.Anything, "feature/login").Return(false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: a branch that would climb out of the Worktree Home", input: CreateWorktreeDto{ProjectID: "p", ProjectName: "workspace", RepositoryPath: "/repo", RepositoryPlace: "..", OwnerName: "Alice", Branch: "x"},
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("IsValidBranchName", mock.Anything, "x").Return(true, nil)
			},
			expectedError: ErrBranchNameInvalid,
		},
		{
			name: "Fail: not a repository", input: backendRequest("", ""),
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("", ErrNotARepository)
			},
			expectedError: ErrNotARepository,
		},
		{
			name: "Fail: no current branch", input: backendRequest("", ""),
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("CurrentBranch", mock.Anything, "/repo").Return("", ErrNoCurrentBranch)
			},
			expectedError: ErrNoCurrentBranch,
		},
		{
			name: "Fail: unknown base branch", input: backendRequest("", "nope"),
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "nope").Return(false, nil)
			},
			expectedError: ErrBaseBranchNotFound,
		},
		{
			name: "Fail: base branch lookup breaks", input: backendRequest("", "develop"),
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "develop").Return(false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: the made-up branch already exists", input: backendRequest("", ""),
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(true, nil)
			},
			expectedError: ErrWorktreeBranchExists,
		},
		{
			name: "Fail: made-up branch lookup breaks", input: backendRequest("", ""),
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: a branch in use elsewhere is refused, naming where", input: backendRequest("feature/login", ""),
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("IsValidBranchName", mock.Anything, "feature/login").Return(true, nil)
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "feature/login").Return(true, nil)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "feature/login").Return("/home/workspace/backend", true, nil)
			},
			expectedError: ErrBranchInUse,
		},
		{
			name: "Fail: the named branch lookup breaks", input: backendRequest("feature/login", ""),
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("IsValidBranchName", mock.Anything, "feature/login").Return(true, nil)
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "feature/login").Return(false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: where the branch is checked out cannot be read", input: backendRequest("feature/login", ""),
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("IsValidBranchName", mock.Anything, "feature/login").Return(true, nil)
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "feature/login").Return(true, nil)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "feature/login").Return("", false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: the remote branch lookup breaks", input: backendRequest("feature/login", ""),
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("IsValidBranchName", mock.Anything, "feature/login").Return(true, nil)
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "feature/login").Return(false, nil)
				proxy.On("RemoteBranch", mock.Anything, "/repo", "feature/login").Return("", false, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: the worktree's folder already exists", input: backendRequest("", ""),
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(false, nil)
				proxy.On("FolderIsTaken", mock.Anything, "/trees/workspace/backend/cajex/alice").Return(true)
			},
			expectedError: ErrWorktreeFolderExists,
		},
		{
			name: "Fail: git cannot add the worktree", input: backendRequest("", ""),
			setup: func(_ *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(false, nil)
				proxy.On("FolderIsTaken", mock.Anything, mock.Anything).Return(false)
				proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: record cannot be stored, a started branch is rolled back with its worktree", input: backendRequest("", ""),
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(false, nil)
				proxy.On("FolderIsTaken", mock.Anything, mock.Anything).Return(false)
				proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(nil)
				repository.On("Create", mock.Anything, mock.Anything).Return(errBoom)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", "/trees/workspace/backend/cajex/alice").Return(nil)
				proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
				proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/alice").Return(nil)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: record cannot be stored, a taken-over branch is kept", input: backendRequest("feature/login", ""),
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				proxy.On("IsValidBranchName", mock.Anything, "feature/login").Return(true, nil)
				upToBranch(proxy)
				proxy.On("BranchExists", mock.Anything, "/repo", "feature/login").Return(true, nil)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "feature/login").Return("", false, nil)
				proxy.On("FolderIsTaken", mock.Anything, mock.Anything).Return(false)
				proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(nil)
				repository.On("Create", mock.Anything, mock.Anything).Return(errBoom)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", "/trees/workspace/backend/feature/login").Return(nil)
				proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
			},
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
			tt.setup(repository, proxy)
			useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome)

			dto, err := useCase.Create(context.Background(), tt.input)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				proxy.AssertNotCalled(t, "DeleteBranch", mock.Anything, mock.Anything, "feature/login")
			} else {
				require.NoError(t, err)
				assert.Regexp(t, `^wt-[0-9a-f]{8}$`, dto.WorktreeID)
				assert.Equal(t, "/repo", dto.RepositoryPath)
				assert.Equal(t, tt.input.RepositoryPlace, dto.RepositoryPlace)
				assert.Equal(t, "id-workspace", dto.ProjectID)
				assert.Equal(t, tt.expected.branch, dto.Branch)
				assert.Equal(t, tt.expected.origin, dto.BranchOrigin)
				assert.Equal(t, tt.expected.base, dto.BaseBranch)
				assert.Equal(t, tt.expected.checkoutPath, dto.CheckoutPath)
				proxy.AssertCalled(t, "AddWorktree", mock.Anything, tt.expected.add)
			}
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
		})
	}

	t.Run("a branch in use names where it is in use", func(t *testing.T) {
		repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
		proxy.On("IsValidBranchName", mock.Anything, "feature/login").Return(true, nil)
		upToBranch(proxy)
		proxy.On("BranchExists", mock.Anything, "/repo", "feature/login").Return(true, nil)
		proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "feature/login").Return("/home/workspace/backend", true, nil)

		_, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome).Create(context.Background(), backendRequest("feature/login", ""))

		assert.ErrorContains(t, err, "feature/login is in use in /home/workspace/backend")
	})
}

func TestWorktreeUseCase_ListByProject(t *testing.T) {
	t.Run("lists the Project's worktrees with their repository", func(t *testing.T) {
		repository := new(MockWorktreeRepository)
		repository.On("ListByProject", mock.Anything, "id-workspace").Return([]Worktree{
			{ID: "wt-1", ProjectID: "id-workspace", RepositoryPath: "/w/backend", RepositoryPlace: "backend", Branch: "feature/login", BranchOrigin: "taken_over"},
			{ID: "wt-2", ProjectID: "id-workspace", RepositoryPath: "/w/frontend", RepositoryPlace: "frontend", Branch: "cajex/ui"},
		}, nil)

		dtos, err := NewWorktreeUseCase(repository, new(MockWorktreeProxy), nobodyWorking(), noProjects(), new(MockProjectReader), testHome).ListByProject(context.Background(), "id-workspace")

		require.NoError(t, err)
		require.Len(t, dtos, 2)
		assert.Equal(t, "backend", dtos[0].RepositoryPlace)
		assert.Equal(t, "taken_over", dtos[0].BranchOrigin)
		assert.Equal(t, "frontend", dtos[1].RepositoryPlace)
		assert.Equal(t, "started", dtos[1].BranchOrigin, "a record made before origins were kept reads as started")
	})
	t.Run("a failing store passes through", func(t *testing.T) {
		repository := new(MockWorktreeRepository)
		repository.On("ListByProject", mock.Anything, "id-workspace").Return(nil, errBoom)

		_, err := NewWorktreeUseCase(repository, new(MockWorktreeProxy), nobodyWorking(), noProjects(), new(MockProjectReader), testHome).ListByProject(context.Background(), "id-workspace")

		assert.ErrorIs(t, err, errBoom)
	})
}

func TestWorktreeUseCase_AdoptLegacy(t *testing.T) {
	shop := project.ProjectDto{ProjectID: "id-shop", Name: "shop", RootPath: "/w/shop"}
	workspace := project.ProjectDto{ProjectID: "id-workspace", Name: "workspace", RootPath: "/w"}
	backend := project.ProjectPlaceDto{ProjectID: "id-workspace", RepositoryFolder: "/w/backend", RepositoryPlace: "backend"}
	tests := []struct {
		name    string
		records []Worktree
		setup   func(repository *MockWorktreeRepository, projects *MockProjectLister, places *MockProjectReader)
	}{
		{
			name: "a record with no Project gets the Project holding its repository, at the repository's place",
			records: []Worktree{
				{ID: "wt-old", RepositoryPath: "/w/backend"},
				{ID: "wt-new", ProjectID: "id-workspace", RepositoryPath: "/w/backend"},
			},
			setup: func(repository *MockWorktreeRepository, projects *MockProjectLister, places *MockProjectReader) {
				projects.On("List", mock.Anything).Return([]project.ProjectDto{workspace}, nil)
				places.On("ContainingProject", mock.Anything, "/w/backend").Return(workspace, nil).Once()
				places.On("Locate", mock.Anything, project.LocatePlaceDto{ProjectID: "id-workspace", Place: "/w/backend"}).Return(backend, nil).Once()
				repository.On("UpdateProject", mock.Anything, "wt-old", "id-workspace", "backend").Return(nil).Once()
			},
		},
		{
			name:    "a record of a Project that was removed is adopted by the Project holding it now",
			records: []Worktree{{ID: "wt-orphan", ProjectID: "id-gone", RepositoryPath: "/w/shop"}},
			setup: func(repository *MockWorktreeRepository, projects *MockProjectLister, places *MockProjectReader) {
				projects.On("List", mock.Anything).Return([]project.ProjectDto{shop}, nil)
				places.On("ContainingProject", mock.Anything, "/w/shop").Return(shop, nil)
				places.On("Locate", mock.Anything, mock.Anything).Return(project.ProjectPlaceDto{ProjectID: "id-shop", RepositoryPlace: "."}, nil)
				repository.On("UpdateProject", mock.Anything, "wt-orphan", "id-shop", ".").Return(nil).Once()
			},
		},
		{
			name:    "a record no Project holds, or of a repository the Project does not list, is left for later",
			records: []Worktree{{ID: "wt-a", RepositoryPath: "/elsewhere"}, {ID: "wt-b", RepositoryPath: "/w/backend/vendor/lib"}},
			setup: func(_ *MockWorktreeRepository, projects *MockProjectLister, places *MockProjectReader) {
				projects.On("List", mock.Anything).Return([]project.ProjectDto{workspace}, nil)
				places.On("ContainingProject", mock.Anything, "/elsewhere").Return(project.ProjectDto{}, project.ErrProjectNotFound)
				places.On("ContainingProject", mock.Anything, "/w/backend/vendor/lib").Return(workspace, nil)
				places.On("Locate", mock.Anything, mock.Anything).Return(project.ProjectPlaceDto{}, project.ErrPlaceNotInRepository)
			},
		},
		{
			name: "a failing listing of records adopts nothing",
			setup: func(repository *MockWorktreeRepository, _ *MockProjectLister, _ *MockProjectReader) {
				repository.ExpectedCalls = nil
				repository.On("List", mock.Anything).Return(nil, errBoom)
			},
		},
		{
			name: "a failing listing of Projects adopts nothing", records: []Worktree{{ID: "wt-old", RepositoryPath: "/w/shop"}},
			setup: func(_ *MockWorktreeRepository, projects *MockProjectLister, _ *MockProjectReader) {
				projects.On("List", mock.Anything).Return(nil, errBoom)
			},
		},
		{
			name: "a failing update does not stop the next record", records: []Worktree{{ID: "wt-old", RepositoryPath: "/w/shop"}, {ID: "wt-older", RepositoryPath: "/w/shop"}},
			setup: func(repository *MockWorktreeRepository, projects *MockProjectLister, places *MockProjectReader) {
				projects.On("List", mock.Anything).Return([]project.ProjectDto{shop}, nil)
				places.On("ContainingProject", mock.Anything, "/w/shop").Return(shop, nil)
				places.On("Locate", mock.Anything, mock.Anything).Return(project.ProjectPlaceDto{ProjectID: "id-shop", RepositoryPlace: "."}, nil)
				repository.On("UpdateProject", mock.Anything, "wt-old", "id-shop", ".").Return(errBoom)
				repository.On("UpdateProject", mock.Anything, "wt-older", "id-shop", ".").Return(nil).Once()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, projects, places := new(MockWorktreeRepository), new(MockProjectLister), new(MockProjectReader)
			repository.On("List", mock.Anything).Return(tt.records, nil)
			tt.setup(repository, projects, places)

			NewWorktreeUseCase(repository, new(MockWorktreeProxy), nobodyWorking(), projects, places, testHome).AdoptLegacy(context.Background())

			repository.AssertExpectations(t)
			projects.AssertExpectations(t)
			places.AssertExpectations(t)
			if len(tt.records) > 0 && tt.records[0].ID == "wt-a" {
				repository.AssertNotCalled(t, "UpdateProject", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			}
		})
	}

	t.Run("a newly registered Project adopts the worktrees it holds", func(t *testing.T) {
		repository, projects, places := new(MockWorktreeRepository), new(MockProjectLister), new(MockProjectReader)
		repository.On("List", mock.Anything).Return([]Worktree{{ID: "wt-old", RepositoryPath: "/w/shop"}}, nil)
		projects.On("List", mock.Anything).Return([]project.ProjectDto{shop}, nil)
		places.On("ContainingProject", mock.Anything, "/w/shop").Return(shop, nil)
		places.On("Locate", mock.Anything, mock.Anything).Return(project.ProjectPlaceDto{ProjectID: "id-shop", RepositoryPlace: "."}, nil)
		repository.On("UpdateProject", mock.Anything, "wt-old", "id-shop", ".").Return(nil).Once()

		NewWorktreeUseCase(repository, new(MockWorktreeProxy), nobodyWorking(), projects, places, testHome).ProjectRegistered(context.Background(), "id-shop")

		repository.AssertExpectations(t)
	})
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
			expected: WorktreeDto{WorktreeID: "wt-1", RepositoryPath: "/repo", OwnerName: "alice", Branch: "cajex/alice", BranchOrigin: "started", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1"},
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
			expected: WorktreeDto{WorktreeID: "wt-1", RepositoryPath: "/repo", OwnerName: "alice", Branch: "cajex/alice", BranchOrigin: "started", BaseBranch: "trunk", CheckoutPath: "/repo/.worktrees/wt-1"},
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
			useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome)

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

			dtos, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome).List(context.Background(), tt.input)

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
				proxy.On("UncommittedFiles", mock.Anything, record.CheckoutPath).Return([]string{}, nil)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(nil)
				proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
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
				proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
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
				proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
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
				proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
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
				proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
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
				proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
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
				proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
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
				proxy.On("UncommittedFiles", mock.Anything, record.CheckoutPath).Return([]string{"b.go", "a.go"}, nil)
			},
			expectedError: ErrWorktreeHasUncommittedChanges,
		},
		{
			name: "Fail: change check breaks",
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				found(repository)
				proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
				proxy.On("UncommittedFiles", mock.Anything, record.CheckoutPath).Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: git cannot remove the worktree",
			force: true,
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				found(repository)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(errBoom)
				proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
			},
			expectedError: errBoom,
		},
		{
			name:  "Fail: git cannot delete the branch",
			force: true,
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				found(repository)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(nil)
				proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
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
			useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome)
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
				_, err := useCase.MergeAndRemove(context.Background(), MergeWorktreeDto{WorktreeID: "wt-1"})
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
				_, err := useCase.MergeAndRemove(context.Background(), MergeWorktreeDto{WorktreeID: "wt-1"})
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

			err := tt.act(NewWorktreeUseCase(repository, proxy, agents, noProjects(), new(MockProjectReader), testHome))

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

		result, err := NewWorktreeUseCase(repository, proxy, agents, noProjects(), new(MockProjectReader), testHome).Merge(context.Background(), MergeWorktreeDto{WorktreeID: "wt-1", Message: "m"})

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
	proxy.On("FolderIsTaken", mock.Anything, mock.Anything).Return(false)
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
				proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
				proxy.On("DeleteBranch", stillLive, "/repo", "cajex/alice").Return(nil)
			}

			_, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome).Create(ctx, backendRequest("", ""))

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
	proxy.On("FolderIsTaken", mock.Anything, mock.Anything).Return(false)
	proxy.On("AddWorktree", mock.Anything, mock.Anything).Run(func(mock.Arguments) {
		close(addStarted)
		<-releaseAdd
	}).Return(nil).Once()
	proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(nil).Once()
	repository.On("Create", mock.Anything, mock.Anything).Return(nil)
	useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome)
	results := make(chan error, 2)

	go func() {
		_, err := useCase.Create(context.Background(), backendRequest("", ""))
		results <- err
	}()
	<-addStarted
	go func() {
		_, err := useCase.Create(context.Background(), CreateWorktreeDto{
			ProjectID: "id-workspace", ProjectName: "workspace", RepositoryPath: "/repo", RepositoryPlace: "backend", OwnerName: "Bob",
		})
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
	proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
	proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/alice").Return(nil)
	repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record}, nil)
	repository.On("Delete", mock.Anything, "wt-1").Return(nil)
	ctx, cancel := context.WithCancel(context.Background())
	listener.On("WorktreeRemoved", mock.Anything, "wt-1").Run(func(args mock.Arguments) {
		cancel() // the caller goes away while the listener works
		assert.NoError(t, args.Get(0).(context.Context).Err(), "the listener's context is not the caller's")
	}).Once()
	useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome)
	useCase.AddRemovalListener(listener)

	err := useCase.Remove(ctx, RemoveWorktreeDto{WorktreeID: "wt-1", Force: true})

	require.NoError(t, err)
	listener.AssertExpectations(t)
}

func TestWorktreeUseCase_Remove_KeepsATakenOverBranch(t *testing.T) {
	record := &Worktree{
		ID: "wt-1", ProjectID: "p1", RepositoryPath: "/repo", RepositoryPlace: "backend", Branch: "feature/login", BranchOrigin: "taken_over",
		BaseBranch: "develop", CheckoutPath: "/trees/workspace/backend/feature/login",
	}
	repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
	repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
	proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
	proxy.On("UncommittedFiles", mock.Anything, record.CheckoutPath).Return([]string{}, nil)
	proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(nil)
	proxy.On("RemoveEmptyFolders", mock.Anything, []string{"/trees/workspace/backend/feature", "/trees/workspace/backend", "/trees/workspace"}).Return().Once()
	repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record}, nil)
	repository.On("Delete", mock.Anything, "wt-1").Return(nil)

	err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome).Remove(context.Background(), RemoveWorktreeDto{WorktreeID: "wt-1"})

	require.NoError(t, err)
	proxy.AssertNotCalled(t, "DeleteBranch", mock.Anything, mock.Anything, mock.Anything)
	repository.AssertExpectations(t)
	proxy.AssertExpectations(t)
}

func TestWorktreeUseCase_CreateAtPlace(t *testing.T) {
	workspace := project.ProjectDto{ProjectID: "id-workspace", Name: "workspace", RootPath: "/w"}
	frontend := project.ProjectPlaceDto{ProjectID: "id-workspace", ProjectName: "workspace", RepositoryFolder: "/repo", RepositoryPlace: "frontend", SubFolder: "."}
	tests := []struct {
		name          string
		folder        string
		setup         func(places *MockProjectReader, proxy *MockWorktreeProxy, repository *MockWorktreeRepository)
		expectedError error
	}{
		{
			name: "Success: the worktree is of the Project Repository holding the folder", folder: "/w/frontend/src",
			setup: func(places *MockProjectReader, proxy *MockWorktreeProxy, repository *MockWorktreeRepository) {
				places.On("ContainingProject", mock.Anything, "/w/frontend/src").Return(workspace, nil)
				places.On("Locate", mock.Anything, project.LocatePlaceDto{ProjectID: "id-workspace", Place: "/w/frontend/src"}).Return(frontend, nil)
				proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
				proxy.On("CurrentBranch", mock.Anything, "/repo").Return("main", nil)
				proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(false, nil)
				proxy.On("FolderIsTaken", mock.Anything, "/trees/workspace/frontend/cajex/alice").Return(false)
				proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(nil)
				repository.On("Create", mock.Anything, mock.Anything).Return(nil)
			},
		},
		{name: "Fail: a relative folder", folder: "w/frontend", setup: func(*MockProjectReader, *MockWorktreeProxy, *MockWorktreeRepository) {}, expectedError: ErrRepositoryPathNotAbsolute},
		{
			name: "Fail: a folder in no Project", folder: "/elsewhere", expectedError: ErrNotInProject,
			setup: func(places *MockProjectReader, _ *MockWorktreeProxy, _ *MockWorktreeRepository) {
				places.On("ContainingProject", mock.Anything, "/elsewhere").Return(project.ProjectDto{}, project.ErrProjectNotFound)
			},
		},
		{
			name: "Fail: the Projects cannot be read", folder: "/w", expectedError: errBoom,
			setup: func(places *MockProjectReader, _ *MockWorktreeProxy, _ *MockWorktreeRepository) {
				places.On("ContainingProject", mock.Anything, "/w").Return(project.ProjectDto{}, errBoom)
			},
		},
		{
			name: "Fail: a place in no repository", folder: "/w", expectedError: project.ErrPlaceNotInRepository,
			setup: func(places *MockProjectReader, _ *MockWorktreeProxy, _ *MockWorktreeRepository) {
				places.On("ContainingProject", mock.Anything, "/w").Return(workspace, nil)
				places.On("Locate", mock.Anything, mock.Anything).Return(project.ProjectPlaceDto{}, project.ErrPlaceNotInRepository)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy, places := new(MockWorktreeRepository), new(MockWorktreeProxy), new(MockProjectReader)
			tt.setup(places, proxy, repository)

			created, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), places, testHome).
				CreateAtPlace(context.Background(), CreateAtPlaceDto{Folder: tt.folder, OwnerName: "Alice"})

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				proxy.AssertNotCalled(t, "AddWorktree", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "frontend", created.RepositoryPlace)
			assert.Equal(t, "/trees/workspace/frontend/cajex/alice", created.CheckoutPath)
		})
	}
}

func TestWorktreeUseCase_ListOfProject(t *testing.T) {
	t.Run("a Project named by its name lists its worktrees", func(t *testing.T) {
		repository, places := new(MockWorktreeRepository), new(MockProjectReader)
		places.On("Get", mock.Anything, "workspace").Return(project.ProjectDto{ProjectID: "id-workspace"}, nil)
		repository.On("ListByProject", mock.Anything, "id-workspace").Return([]Worktree{{ID: "wt-1", ProjectID: "id-workspace"}}, nil)

		dtos, err := NewWorktreeUseCase(repository, new(MockWorktreeProxy), nobodyWorking(), noProjects(), places, testHome).ListOfProject(context.Background(), "workspace")

		require.NoError(t, err)
		require.Len(t, dtos, 1)
		assert.Equal(t, "wt-1", dtos[0].WorktreeID)
	})
	t.Run("an unknown Project is not found", func(t *testing.T) {
		places := new(MockProjectReader)
		places.On("Get", mock.Anything, "ghost").Return(project.ProjectDto{}, project.ErrProjectNotFound)

		_, err := NewWorktreeUseCase(new(MockWorktreeRepository), new(MockWorktreeProxy), nobodyWorking(), noProjects(), places, testHome).ListOfProject(context.Background(), "ghost")

		assert.ErrorIs(t, err, project.ErrProjectNotFound)
	})
}

func TestWorktreeUseCase_Create_ChecksTheBaseBeforeTheBranch(t *testing.T) {
	repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
	mock.InOrder(
		proxy.On("IsValidBranchName", mock.Anything, "feature/login").Return(true, nil).Once(),
		proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil).Once(),
		proxy.On("BranchExists", mock.Anything, "/repo", "develop").Return(true, nil).Once(),
		proxy.On("BranchExists", mock.Anything, "/repo", "feature/login").Return(false, nil).Once(),
		proxy.On("RemoteBranch", mock.Anything, "/repo", "feature/login").Return("", false, nil).Once(),
		proxy.On("FolderIsTaken", mock.Anything, "/trees/workspace/backend/feature/login").Return(false).Once(),
		proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(nil).Once(),
		repository.On("Create", mock.Anything, mock.Anything).Return(nil).Once(),
	)
	useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome)

	_, err := useCase.Create(context.Background(), backendRequest("feature/login", "develop"))

	assert.NoError(t, err)
	mock.AssertExpectationsForObjects(t, repository, proxy)
}
