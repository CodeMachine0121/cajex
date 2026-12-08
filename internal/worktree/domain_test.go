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
