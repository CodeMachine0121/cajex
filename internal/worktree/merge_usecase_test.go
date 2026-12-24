package worktree

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/authorization"
)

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
		proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
		proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/coder-1").Return(nil)
		repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record}, nil)
		repository.On("Delete", mock.Anything, "wt-1").Return(nil)
	}
	longCommit := "0123456789abcdef0123456789abcdef01234567"

	tests := []struct {
		name           string
		input          MergeWorktreeDto
		andRemove      bool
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
			name:      "Success: removal is done when asked",
			input:     MergeWorktreeDto{WorktreeID: "wt-1", Message: "m"},
			andRemove: true,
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
			name:      "Conflict: the files come back and nothing else is called",
			input:     MergeWorktreeDto{WorktreeID: "wt-1"},
			andRemove: true,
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
			name:      "Fail: the base branch moved meanwhile",
			input:     MergeWorktreeDto{WorktreeID: "wt-1", Message: "m"},
			andRemove: true,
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
			name:      "Fail: removal after the merge fails and the merge stands",
			input:     MergeWorktreeDto{WorktreeID: "wt-1", Message: "m"},
			andRemove: true,
			setup: func(repository *MockWorktreeRepository, proxy *MockWorktreeProxy) {
				ready(repository, proxy)
				proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, nil)
				proxy.On("CommitTree", mock.Anything, commitDto("m")).Return(longCommit, nil)
				proxy.On("UpdateBranch", mock.Anything, "/repo", "main", longCommit, "tip-commit").Return(nil)
				proxy.On("RemoveWorktree", mock.Anything, "/repo", record.CheckoutPath).Return(errBoom)
				proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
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

			useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome)
			merge := useCase.Merge
			if tt.andRemove {
				merge = useCase.MergeAndRemove
			}

			result, err := merge(context.Background(), tt.input)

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

			result, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome).Diff(context.Background(), "wt-1")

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

			stats, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome).DiffStats(context.Background(), "wt-1")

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

			stats, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome).DiffStats(context.Background(), "wt-b")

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

	stats, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome).DiffStats(context.Background(), "wt-1")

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

			target, err := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome).MergeTargetOf(context.Background(), tt.worktreeID)

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expectedTarget, target)
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
		})
	}
}

func TestWorktreeUseCase_Merge_ReadsTheTipBeforeTheTrialMerge(t *testing.T) {
	record := &Worktree{ID: "wt-1", RepositoryPath: "/repo", Branch: "cajex/coder-1", BaseBranch: "main", CheckoutPath: "/trees/wt-1"}
	repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
	repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
	mock.InOrder(
		proxy.On("PathExists", mock.Anything, "/trees/wt-1").Return(true).Once(),
		proxy.On("HasUncommittedChanges", mock.Anything, "/trees/wt-1").Return(false, nil).Once(),
		proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil).Once(),
		proxy.On("BranchTip", mock.Anything, "/repo", "main").Return(NewBranchTipVo("tip-commit", "tip-tree"), nil).Once(),
		proxy.On("MergeTree", mock.Anything, "/repo", "tip-commit", "cajex/coder-1").Return(NewMergeTreeVo("merged-tree", nil), nil).Once(),
		proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, nil).Once(),
		proxy.On("CommitTree", mock.Anything, mock.Anything).Return("new-commit", nil).Once(),
		proxy.On("UpdateBranch", mock.Anything, "/repo", "main", "new-commit", "tip-commit").Return(nil).Once(),
	)
	useCase := NewWorktreeUseCase(repository, proxy, nobodyWorking(), noProjects(), new(MockProjectReader), testHome)

	_, err := useCase.Merge(context.Background(), MergeWorktreeDto{WorktreeID: "wt-1", Message: "m"})

	assert.NoError(t, err)
	proxy.AssertExpectations(t)
}
