package worktree

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewWorktreeDomain(t *testing.T) {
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
			domain, err := NewWorktreeDomain("wt-1234abcd", "/repo", tt.ownerName, "main")

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedBranch, domain.Branch())
			assert.Equal(t, "/repo/.worktrees/wt-1234abcd", domain.CheckoutPath())
		})
	}
}

func TestWorktreeDomain_ConvertsBetweenShapes(t *testing.T) {
	domain, err := NewWorktreeDomain("wt-1234abcd", "/repo", "Alice", "main")
	require.NoError(t, err)

	entity := domain.ToEntity()
	dto := domain.ToDto()

	assert.Equal(t, "wt-1234abcd", entity.ID)
	assert.Equal(t, WorktreeDto{
		WorktreeID: "wt-1234abcd", RepositoryPath: "/repo", OwnerName: "Alice",
		Branch: "cajex/alice", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1234abcd",
	}, dto)
	assert.Equal(t, dto, entity.ToDto())
	assert.Equal(t, domain, entity.ToDomain())
	assert.Equal(t, "wt-1234abcd", domain.WorktreeID())
	assert.Equal(t, "/repo", domain.RepositoryPath())
	assert.Equal(t, "Alice", domain.OwnerName())
	assert.Equal(t, "main", domain.BaseBranch())
}

func TestExcludeListDomain_WithLine(t *testing.T) {
	tests := []struct {
		name            string
		content         string
		expectedContent string
		expectedChanged bool
	}{
		{name: "adds the line to an empty list", content: "", expectedContent: ".worktrees/\n", expectedChanged: true},
		{name: "keeps the other lines", content: "*.log\n", expectedContent: "*.log\n.worktrees/\n", expectedChanged: true},
		{name: "adds the missing newline first", content: "*.log", expectedContent: "*.log\n.worktrees/\n", expectedChanged: true},
		{name: "never adds the line twice", content: "*.log\n.worktrees/\n", expectedContent: "*.log\n.worktrees/\n", expectedChanged: false},
		{name: "matches the line ignoring surrounding spaces", content: "  .worktrees/  \n", expectedContent: "  .worktrees/  \n", expectedChanged: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content, changed := NewExcludeListDomain(tt.content).WithLine(".worktrees/")

			assert.Equal(t, tt.expectedContent, content)
			assert.Equal(t, tt.expectedChanged, changed)
		})
	}
}

func TestWorktreeDomain_MergeMessage(t *testing.T) {
	domain, err := NewWorktreeDomain("wt-1", "/repo", "Coder 1", "main")
	require.NoError(t, err)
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
