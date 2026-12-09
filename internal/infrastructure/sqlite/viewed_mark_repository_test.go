package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/change"
)

func newViewedMarkRepository(t *testing.T) *ViewedMarkRepository {
	t.Helper()
	db, err := Open("file::memory:")
	require.NoError(t, err)
	repository, err := NewViewedMarkRepository(db)
	require.NoError(t, err)
	return repository
}

func TestViewedMarkRepository(t *testing.T) {
	ctx := context.Background()
	markedAt := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

	t.Run("saving the same worktree and path again replaces the fingerprint", func(t *testing.T) {
		repository := newViewedMarkRepository(t)
		require.NoError(t, repository.Save(ctx, &change.ViewedMark{WorktreeID: "wt-1", Path: "login.go", Fingerprint: "one", MarkedAt: markedAt}))

		require.NoError(t, repository.Save(ctx, &change.ViewedMark{WorktreeID: "wt-1", Path: "login.go", Fingerprint: "two", MarkedAt: markedAt.Add(time.Hour)}))

		marks, err := repository.ListByWorktree(ctx, "wt-1")
		require.NoError(t, err)
		require.Len(t, marks, 1)
		assert.Equal(t, "two", marks[0].Fingerprint)
		assert.True(t, markedAt.Add(time.Hour).Equal(marks[0].MarkedAt))
	})

	t.Run("marks are kept per worktree and listed by path", func(t *testing.T) {
		repository := newViewedMarkRepository(t)
		for _, mark := range []change.ViewedMark{
			{WorktreeID: "wt-1", Path: "b.go", Fingerprint: "x"},
			{WorktreeID: "wt-1", Path: "a.go", Fingerprint: "x"},
			{WorktreeID: "wt-2", Path: "a.go", Fingerprint: "y"},
		} {
			require.NoError(t, repository.Save(ctx, &mark))
		}

		first, err := repository.ListByWorktree(ctx, "wt-1")
		require.NoError(t, err)
		second, err := repository.ListByWorktree(ctx, "wt-2")
		require.NoError(t, err)
		none, err := repository.ListByWorktree(ctx, "wt-3")
		require.NoError(t, err)

		assert.Equal(t, []string{"a.go", "b.go"}, []string{first[0].Path, first[1].Path})
		require.Len(t, second, 1)
		assert.Equal(t, "y", second[0].Fingerprint)
		assert.Empty(t, none)
	})

	t.Run("deleting removes only that worktree's mark and a missing mark is fine", func(t *testing.T) {
		repository := newViewedMarkRepository(t)
		require.NoError(t, repository.Save(ctx, &change.ViewedMark{WorktreeID: "wt-1", Path: "a.go"}))
		require.NoError(t, repository.Save(ctx, &change.ViewedMark{WorktreeID: "wt-2", Path: "a.go"}))

		require.NoError(t, repository.Delete(ctx, "wt-1", "a.go"))
		require.NoError(t, repository.Delete(ctx, "wt-1", "never-marked.go"))

		first, err := repository.ListByWorktree(ctx, "wt-1")
		require.NoError(t, err)
		second, err := repository.ListByWorktree(ctx, "wt-2")
		require.NoError(t, err)
		assert.Empty(t, first)
		assert.Len(t, second, 1)
	})

	t.Run("marks survive closing and reopening the record store", func(t *testing.T) {
		dsn := "file:" + filepath.Join(t.TempDir(), "cajex.db")
		db, err := Open(dsn)
		require.NoError(t, err)
		repository, err := NewViewedMarkRepository(db)
		require.NoError(t, err)
		require.NoError(t, repository.Save(ctx, &change.ViewedMark{WorktreeID: "wt-1", Path: "login.go", Fingerprint: "abc", MarkedAt: markedAt}))
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())

		reopened, err := Open(dsn)
		require.NoError(t, err)
		reopenedRepository, err := NewViewedMarkRepository(reopened)
		require.NoError(t, err)

		marks, err := reopenedRepository.ListByWorktree(ctx, "wt-1")
		require.NoError(t, err)
		require.Len(t, marks, 1)
		assert.Equal(t, "abc", marks[0].Fingerprint)
	})
}

func TestNewViewedMarkRepository_ReportsAStoreThatCannotMigrate(t *testing.T) {
	db, err := Open("file::memory:")
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = NewViewedMarkRepository(db)

	assert.ErrorContains(t, err, "migrate viewed marks")
}
