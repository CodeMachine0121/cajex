package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

func TestBoardRepository(t *testing.T) {
	ctx := context.Background()
	store, err := Open("file::memory:?cache=shared")
	require.NoError(t, err)
	sqlDB, err := store.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	repo, err := NewBoardRepository(store)
	require.NoError(t, err)

	base := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	search := &agent.Board{ID: "brd-1", ProjectID: "proj-shop", Name: "search", NameKey: "search", CreatedAt: base}
	billing := &agent.Board{ID: "brd-2", ProjectID: "proj-shop", Name: "billing", NameKey: "billing", CreatedAt: base.Add(time.Second)}
	otherProject := &agent.Board{ID: "brd-3", ProjectID: "proj-blog", Name: "search", NameKey: "search", CreatedAt: base.Add(2 * time.Second)}

	require.NoError(t, repo.Create(ctx, search))
	require.NoError(t, repo.Create(ctx, billing))
	require.NoError(t, repo.Create(ctx, otherProject))

	t.Run("ListByProject returns open Boards oldest first for one project only", func(t *testing.T) {
		listed, err := repo.ListByProject(ctx, "proj-shop", false)
		require.NoError(t, err)
		require.Len(t, listed, 2)
		assert.Equal(t, "brd-1", listed[0].ID)
		assert.Equal(t, "brd-2", listed[1].ID)
	})

	t.Run("FindOpenByKey finds open Board and scopes by project", func(t *testing.T) {
		found, err := repo.FindOpenByKey(ctx, "proj-shop", "search")
		require.NoError(t, err)
		assert.Equal(t, "brd-1", found.ID)

		_, err = repo.FindOpenByKey(ctx, "proj-shop", "missing")
		assert.ErrorIs(t, err, agent.ErrBoardNotFound)
	})

	t.Run("Update closes Board; FindOpenByKey ignores closed; ListByProject(includeClosed) and FindByIDs still find it", func(t *testing.T) {
		closedAt := base.Add(time.Minute)
		search.ClosedAt = &closedAt
		require.NoError(t, repo.Update(ctx, search))

		_, err := repo.FindOpenByKey(ctx, "proj-shop", "search")
		assert.ErrorIs(t, err, agent.ErrBoardNotFound)

		openOnly, err := repo.ListByProject(ctx, "proj-shop", false)
		require.NoError(t, err)
		require.Len(t, openOnly, 1)
		assert.Equal(t, "brd-2", openOnly[0].ID)

		all, err := repo.ListByProject(ctx, "proj-shop", true)
		require.NoError(t, err)
		require.Len(t, all, 2)

		byIDs, err := repo.FindByIDs(ctx, []string{"brd-1", "brd-2"})
		require.NoError(t, err)
		require.Len(t, byIDs, 2)

		empty, err := repo.FindByIDs(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, empty)
	})

	t.Run("Delete removes a Board record", func(t *testing.T) {
		require.NoError(t, repo.Delete(ctx, "brd-2"))
		_, err := repo.FindOpenByKey(ctx, "proj-shop", "billing")
		assert.ErrorIs(t, err, agent.ErrBoardNotFound)
		byIDs, err := repo.FindByIDs(ctx, []string{"brd-2"})
		require.NoError(t, err)
		assert.Empty(t, byIDs)
	})
}
