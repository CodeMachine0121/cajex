package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

func TestAgentWorktreeRepository(t *testing.T) {
	ctx := context.Background()
	db, err := Open("file::memory:")
	require.NoError(t, err)
	repository, err := NewAgentWorktreeRepository(db)
	require.NoError(t, err)
	start := time.Now()
	require.NoError(t, repository.Create(ctx, &orchestrator.AgentWorktree{AgentID: "h2", ProjectID: "p1", WorktreeID: "wt-2", Branch: "cajex/b", BaseBranch: "cajex/a", CheckoutPath: "/c/2", CreatedAt: start.Add(time.Second)}))
	require.NoError(t, repository.Create(ctx, &orchestrator.AgentWorktree{AgentID: "h1", ProjectID: "p1", WorktreeID: "wt-1", Branch: "cajex/a", BaseBranch: "main", CheckoutPath: "/c/1", CreatedAt: start}))
	require.NoError(t, repository.Create(ctx, &orchestrator.AgentWorktree{AgentID: "x1", ProjectID: "p2", WorktreeID: "wt-3", CreatedAt: start}))

	t.Run("a spawned agent's link is found", func(t *testing.T) {
		found, err := repository.FindByAgentID(ctx, "h1")

		require.NoError(t, err)
		assert.Equal(t, "wt-1", found.WorktreeID)
		assert.Equal(t, "cajex/a", found.Branch)
		assert.Equal(t, "main", found.BaseBranch)
	})
	t.Run("an agent that was not spawned has no link", func(t *testing.T) {
		_, err := repository.FindByAgentID(ctx, "root")

		assert.ErrorIs(t, err, orchestrator.ErrAgentWorktreeNotFound)
	})
	t.Run("a project's links are listed oldest first and never another project's", func(t *testing.T) {
		listed, err := repository.ListByProject(ctx, "p1")

		require.NoError(t, err)
		require.Len(t, listed, 2)
		assert.Equal(t, []string{"h1", "h2"}, []string{listed[0].AgentID, listed[1].AgentID})
	})
	t.Run("a store that fails is reported", func(t *testing.T) {
		broken, err := Open("file::memory:")
		require.NoError(t, err)
		brokenRepository, err := NewAgentWorktreeRepository(broken)
		require.NoError(t, err)
		sqlDB, err := broken.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())

		_, findErr := brokenRepository.FindByAgentID(ctx, "h1")

		assert.Error(t, findErr)
		assert.NotErrorIs(t, findErr, orchestrator.ErrAgentWorktreeNotFound)
	})
}
