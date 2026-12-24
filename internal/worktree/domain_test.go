package worktree

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOwnerNameDomain_MadeUpBranch(t *testing.T) {
	tests := []struct {
		name           string
		ownerName      string
		expectedBranch string
		expectedError  error
	}{
		{name: "lower-cases the owner name", ownerName: "Alice", expectedBranch: "cajex/alice"},
		{name: "turns every run of other characters into one dash", ownerName: "  Fix: the  Login/Bug!! ", expectedBranch: "cajex/fix-the-login-bug"},
		{name: "keeps digits", ownerName: "agent 42", expectedBranch: "cajex/agent-42"},
		{name: "drops non-ASCII characters", ownerName: "修復 login", expectedBranch: "cajex/login"},
		{name: "refuses a name with nothing usable", ownerName: "!!! ???", expectedError: ErrOwnerNameNotUsable},
		{name: "refuses an empty name", ownerName: "", expectedError: ErrOwnerNameNotUsable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			branch, err := NewOwnerNameDomain(tt.ownerName).MadeUpBranch()

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedBranch, branch)
		})
	}
}

func TestWorktreeDomain_ConvertsBetweenShapes(t *testing.T) {
	request := CreateWorktreeDto{ProjectID: "id-workspace", ProjectName: "workspace", RepositoryPlace: "backend", OwnerName: "Alice"}
	domain := NewWorktreeDomain("wt-1234abcd", request, WorktreeBranchesVo{
		RepositoryPath: "/repo", Branch: "feature/login", Origin: BranchOriginTakenOver, BaseBranch: "main",
	}, "/trees/workspace/backend/feature/login")

	entity := domain.ToEntity()
	dto := domain.ToDto()

	assert.Equal(t, "wt-1234abcd", entity.ID)
	assert.Equal(t, WorktreeDto{
		WorktreeID: "wt-1234abcd", ProjectID: "id-workspace", RepositoryPath: "/repo", RepositoryPlace: "backend", OwnerName: "Alice",
		Branch: "feature/login", BranchOrigin: "taken_over", BaseBranch: "main", CheckoutPath: "/trees/workspace/backend/feature/login",
	}, dto)
	assert.Equal(t, dto, entity.ToDto())
	assert.Equal(t, domain, entity.ToDomain())
	assert.Equal(t, "wt-1234abcd", domain.WorktreeID())
	assert.Equal(t, "/repo", domain.RepositoryPath())
	assert.Equal(t, "id-workspace", domain.ProjectID())
	assert.Equal(t, "backend", domain.RepositoryPlace())
	assert.Equal(t, "Alice", domain.OwnerName())
	assert.Equal(t, "main", domain.BaseBranch())
}

func TestWorktreeDomain_OwnsBranch(t *testing.T) {
	tests := []struct {
		name     string
		origin   string
		expected bool
	}{
		{name: "a branch Cajex started is its own", origin: "started", expected: true},
		{name: "a record made before origins were kept only held branches Cajex started", origin: "", expected: true},
		{name: "a taken-over branch is never Cajex's", origin: "taken_over", expected: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			record := Worktree{ID: "wt-1", BranchOrigin: tt.origin}

			assert.Equal(t, tt.expected, record.ToDomain().OwnsBranch())
		})
	}
}

func TestWorktreeHomeDomain_CheckoutPath(t *testing.T) {
	tests := []struct {
		name          string
		project       string
		place         string
		branch        string
		expected      string
		expectedError error
	}{
		{name: "sorted by Project, repository and branch", project: "workspace", place: "backend", branch: "feature/login", expected: "/trees/workspace/backend/feature/login"},
		{name: "a deeper repository keeps its place", project: "workspace", place: "services/api", branch: "fix-1", expected: "/trees/workspace/services/api/fix-1"},
		{name: "the repository at the Project Folder adds nothing", project: "shop", place: ".", branch: "fix-2", expected: "/trees/shop/fix-2"},
		{name: "a branch that climbs out of the repository's folder is refused", project: "workspace", place: "backend", branch: "../../../etc", expectedError: ErrBranchNameInvalid},
		{name: "a branch that lands on the repository's folder itself is refused", project: "workspace", place: "backend", branch: ".", expectedError: ErrBranchNameInvalid},
		{name: "a place that climbs out of the home is refused", project: "workspace", place: "../..", branch: "x", expectedError: ErrBranchNameInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := NewWorktreeHomeDomain("/trees/")

			path, err := home.CheckoutPath(tt.project, tt.place, tt.branch)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, path)
		})
	}
}

func TestWorktreeHomeDomain_FoldersAbove(t *testing.T) {
	home := NewWorktreeHomeDomain("/trees")
	tests := []struct {
		name     string
		checkout string
		expected []string
	}{
		{
			name: "every folder up to the home, deepest first", checkout: "/trees/workspace/backend/feature/login",
			expected: []string{"/trees/workspace/backend/feature", "/trees/workspace/backend", "/trees/workspace"},
		},
		{name: "a worktree right in its Project's folder", checkout: "/trees/shop/fix-2", expected: []string{"/trees/shop"}},
		{name: "a worktree kept inside its repository lists nothing", checkout: "/w/shop/.worktrees/wt-1", expected: []string{}},
		{name: "a folder sharing the start of the home's name lists nothing", checkout: "/trees-old/shop/fix", expected: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, home.FoldersAbove(tt.checkout))
		})
	}
}

func TestBranchPlanDomain(t *testing.T) {
	tests := []struct {
		name           string
		state          BranchStateVo
		expectedMode   AddWorktreeMode
		expectedOrigin BranchOrigin
		expectedRemote string
		expectedError  error
		expectedText   string
	}{
		{name: "a branch that does not exist is started", state: BranchStateVo{}, expectedMode: AddWorktreeModeStart, expectedOrigin: BranchOriginStarted},
		{name: "a branch on this machine is taken over", state: BranchStateVo{LocalExists: true}, expectedMode: AddWorktreeModeCheckout, expectedOrigin: BranchOriginTakenOver},
		{
			name: "a branch only on the remote is tracked", state: BranchStateVo{RemoteRef: "origin/feature/login"},
			expectedMode: AddWorktreeModeTrack, expectedOrigin: BranchOriginTakenOver, expectedRemote: "origin/feature/login",
		},
		{
			name: "a local branch wins over the remote one", state: BranchStateVo{LocalExists: true, RemoteRef: "origin/feature/login"},
			expectedMode: AddWorktreeModeCheckout, expectedOrigin: BranchOriginTakenOver,
		},
		{
			name: "a branch in use elsewhere is refused naming where", state: BranchStateVo{LocalExists: true, InUseAt: "/home/workspace/backend"},
			expectedError: ErrBranchInUse, expectedText: "branch is in use elsewhere: feature/login is in use in /home/workspace/backend",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := NewBranchPlanDomain("feature/login", tt.state)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				assert.EqualError(t, err, tt.expectedText)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedMode, plan.Mode())
			assert.Equal(t, tt.expectedOrigin, plan.Origin())
			assert.Equal(t, tt.expectedRemote, plan.RemoteRef())
		})
	}
}

func TestWorktreeDomain_MergeMessage(t *testing.T) {
	domain := Worktree{ID: "wt-1", RepositoryPath: "/repo", OwnerName: "Coder 1", Branch: "cajex/coder-1", BaseBranch: "main"}.ToDomain()
	tests := []struct {
		name     string
		given    string
		expected string
	}{
		{name: "the given message is used", given: "add a and b", expected: "add a and b"},
		{name: "the given message is trimmed", given: "  add a \n", expected: "add a"},
		{name: "no message names the owner and branch", given: "", expected: "Merge work of Coder 1 (cajex/coder-1)"},
		{name: "a blank message names the owner and branch", given: "  \n", expected: "Merge work of Coder 1 (cajex/coder-1)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, domain.MergeMessage(tt.given))
		})
	}
}

func TestMergeTreeVo(t *testing.T) {
	t.Run("conflicting paths are sorted and unique", func(t *testing.T) {
		merge := NewMergeTreeVo("tree", []string{"two.txt", "one.txt", "two.txt"})

		assert.Equal(t, "tree", merge.TreeID())
		assert.Equal(t, []string{"one.txt", "two.txt"}, merge.ConflictingPaths())
		assert.True(t, merge.HasConflicts())
	})
	t.Run("no paths means no conflict", func(t *testing.T) {
		assert.False(t, NewMergeTreeVo("tree", nil).HasConflicts())
	})
	t.Run("the returned paths cannot change the value", func(t *testing.T) {
		merge := NewMergeTreeVo("tree", []string{"a.txt"})
		merge.ConflictingPaths()[0] = "changed"

		assert.Equal(t, []string{"a.txt"}, merge.ConflictingPaths())
	})
}

func TestBranchTipVo_AlreadyContains(t *testing.T) {
	tip := NewBranchTipVo("commit", "tree-1")

	assert.Equal(t, "commit", tip.CommitID())
	assert.Equal(t, "tree-1", tip.TreeID())
	assert.True(t, tip.AlreadyContains(NewMergeTreeVo("tree-1", nil)))
	assert.False(t, tip.AlreadyContains(NewMergeTreeVo("tree-2", nil)))
}

func TestWorktreeDomain_RepointedPast(t *testing.T) {
	removed := Worktree{ID: "wt-a", RepositoryPath: "/repo", Branch: "cajex/coder-a", BaseBranch: "main"}.ToDomain()
	tests := []struct {
		name         string
		worktree     Worktree
		expectedBase string
		expectedMove bool
	}{
		{
			name:         "cut from the removed branch: takes over its base",
			worktree:     Worktree{ID: "wt-b", RepositoryPath: "/repo", Branch: "cajex/coder-b", BaseBranch: "cajex/coder-a"},
			expectedBase: "main", expectedMove: true,
		},
		{
			name:         "cut from another branch: kept",
			worktree:     Worktree{ID: "wt-c", RepositoryPath: "/repo", Branch: "cajex/coder-c", BaseBranch: "develop"},
			expectedBase: "develop",
		},
		{
			name:         "the removed worktree itself: kept",
			worktree:     Worktree{ID: "wt-a", RepositoryPath: "/repo", Branch: "cajex/coder-a", BaseBranch: "cajex/coder-a"},
			expectedBase: "cajex/coder-a",
		},
		{
			name:         "a branch of the same name in another repository: kept",
			worktree:     Worktree{ID: "wt-d", RepositoryPath: "/other", Branch: "cajex/coder-d", BaseBranch: "cajex/coder-a"},
			expectedBase: "cajex/coder-a",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repointed, moved := tt.worktree.ToDomain().RepointedPast(removed)

			assert.Equal(t, tt.expectedMove, moved)
			assert.Equal(t, tt.expectedBase, repointed.BaseBranch())
			assert.Equal(t, tt.worktree.ID, repointed.WorktreeID())
		})
	}
}

func TestBaseLineageDomain_Candidates(t *testing.T) {
	lineage := NewBaseLineageDomain([]WorktreeDomain{
		Worktree{Branch: "cajex/coder-c", BaseBranch: "cajex/coder-b"}.ToDomain(),
		Worktree{Branch: "cajex/coder-b", BaseBranch: "cajex/coder-a"}.ToDomain(),
		Worktree{Branch: "cajex/coder-a", BaseBranch: "main"}.ToDomain(),
		Worktree{Branch: "cajex/loop-1", BaseBranch: "cajex/loop-2"}.ToDomain(),
		Worktree{Branch: "cajex/loop-2", BaseBranch: "cajex/loop-1"}.ToDomain(),
	})
	tests := []struct {
		name     string
		branch   string
		expected []string
	}{
		{name: "walks up every recorded base", branch: "cajex/coder-c", expected: []string{"cajex/coder-c", "cajex/coder-b", "cajex/coder-a", "main"}},
		{name: "a branch no worktree works on stands alone", branch: "develop", expected: []string{"develop"}},
		{name: "a loop lists each branch once", branch: "cajex/loop-1", expected: []string{"cajex/loop-1", "cajex/loop-2"}},
		{name: "no branch has no candidate", branch: "", expected: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, lineage.Candidates(tt.branch))
		})
	}
}
