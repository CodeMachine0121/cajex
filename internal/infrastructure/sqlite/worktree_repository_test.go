package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/worktree"
)

func newWorktreeRepository(t *testing.T) *WorktreeRepository {
	t.Helper()
	db, err := Open("file::memory:")
	require.NoError(t, err)
	repository, err := NewWorktreeRepository(db)
	require.NoError(t, err)
	return repository
}

func TestWorktreeRepository(t *testing.T) {
	ctx := context.Background()
	earlier := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("lists one repository's records oldest first, then by id", func(t *testing.T) {
		repository := newWorktreeRepository(t)
		for _, record := range []worktree.Worktree{
			{ID: "wt-c", RepositoryPath: "/a", CreatedAt: earlier.Add(2 * time.Hour)},
			{ID: "wt-b", RepositoryPath: "/a", CreatedAt: earlier},
			{ID: "wt-a", RepositoryPath: "/a", CreatedAt: earlier},
			{ID: "wt-x", RepositoryPath: "/other", CreatedAt: earlier},
		} {
			require.NoError(t, repository.Create(ctx, &record))
		}

		records, err := repository.ListByRepository(ctx, "/a")

		require.NoError(t, err)
		ids := []string{}
		for _, record := range records {
			ids = append(ids, record.ID)
		}
		assert.Equal(t, []string{"wt-a", "wt-b", "wt-c"}, ids)
	})
	t.Run("lists every record", func(t *testing.T) {
		repository := newWorktreeRepository(t)
		require.NoError(t, repository.Create(ctx, &worktree.Worktree{ID: "wt-1", RepositoryPath: "/a"}))
		require.NoError(t, repository.Create(ctx, &worktree.Worktree{ID: "wt-2", RepositoryPath: "/b"}))

		records, err := repository.ListAll(ctx)

		require.NoError(t, err)
		assert.Len(t, records, 2)
	})
	t.Run("finds a record by id and reports an unknown one", func(t *testing.T) {
		repository := newWorktreeRepository(t)
		require.NoError(t, repository.Create(ctx, &worktree.Worktree{ID: "wt-1", OwnerName: "Alice"}))

		found, err := repository.FindByID(ctx, "wt-1")
		require.NoError(t, err)
		assert.Equal(t, "Alice", found.OwnerName)

		_, err = repository.FindByID(ctx, "wt-missing")
		assert.ErrorIs(t, err, worktree.ErrWorktreeNotFound)
	})
	t.Run("deletes a record", func(t *testing.T) {
		repository := newWorktreeRepository(t)
		require.NoError(t, repository.Create(ctx, &worktree.Worktree{ID: "wt-1"}))

		require.NoError(t, repository.Delete(ctx, "wt-1"))

		_, err := repository.FindByID(ctx, "wt-1")
		assert.ErrorIs(t, err, worktree.ErrWorktreeNotFound)
	})
	t.Run("records a new base branch for one worktree only", func(t *testing.T) {
		repository := newWorktreeRepository(t)
		require.NoError(t, repository.Create(ctx, &worktree.Worktree{ID: "wt-1", BaseBranch: "cajex/gone"}))
		require.NoError(t, repository.Create(ctx, &worktree.Worktree{ID: "wt-2", BaseBranch: "cajex/gone"}))

		require.NoError(t, repository.UpdateBaseBranch(ctx, "wt-1", "main"))

		updated, err := repository.FindByID(ctx, "wt-1")
		require.NoError(t, err)
		assert.Equal(t, "main", updated.BaseBranch)
		untouched, err := repository.FindByID(ctx, "wt-2")
		require.NoError(t, err)
		assert.Equal(t, "cajex/gone", untouched.BaseBranch)
	})
	t.Run("a closed store fails every call", func(t *testing.T) {
		db, err := Open("file::memory:")
		require.NoError(t, err)
		repository, err := NewWorktreeRepository(db)
		require.NoError(t, err)
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())

		_, findErr := repository.FindByID(ctx, "wt-1")
		_, migrateErr := NewWorktreeRepository(db)

		assert.Error(t, findErr)
		assert.NotErrorIs(t, findErr, worktree.ErrWorktreeNotFound)
		assert.Error(t, migrateErr)
	})
}
