package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/shell"
)

func newShellRepository(t *testing.T) *ShellRepository {
	t.Helper()
	db, err := Open("file::memory:")
	require.NoError(t, err)
	repository, err := NewShellRepository(db)
	require.NoError(t, err)
	return repository
}

func TestShellRepository(t *testing.T) {
	ctx := context.Background()
	openedAt := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	ids := func(records []shell.Shell) []string {
		listed := []string{}
		for _, record := range records {
			listed = append(listed, record.ID)
		}
		return listed
	}

	t.Run("a project's Terminals are listed oldest first, then by identifier", func(t *testing.T) {
		repository := newShellRepository(t)
		for _, record := range []shell.Shell{
			{ID: "sh-a", ProjectID: "alpha", PlaceName: "main", Name: "main (2)", Number: 2, CreatedAt: openedAt.Add(time.Minute)},
			{ID: "sh-c", ProjectID: "alpha", WorktreeID: "w1", PlaceName: "auth-worker", Name: "auth-worker", Number: 1, CreatedAt: openedAt},
			{ID: "sh-b", ProjectID: "alpha", PlaceName: "main", Name: "main", Number: 1, CreatedAt: openedAt},
			{ID: "sh-z", ProjectID: "beta", PlaceName: "main", Name: "main", Number: 1, CreatedAt: openedAt},
			{ID: "sh-d", ProjectID: "alpha", RepositoryPlace: "api", PlaceName: "api", Name: "api", Number: 1, CreatedAt: openedAt.Add(time.Hour)},
		} {
			require.NoError(t, repository.Save(ctx, record))
		}

		listed, err := repository.ListByProject(ctx, "alpha")

		require.NoError(t, err)
		assert.Equal(t, []string{"sh-b", "sh-c", "sh-a", "sh-d"}, ids(listed))
		assert.Equal(t, "api", listed[3].RepositoryPlace)
		assert.Equal(t, "w1", listed[1].WorktreeID)
		assert.Equal(t, "auth-worker", listed[1].PlaceName)
		assert.Equal(t, "main (2)", listed[2].Name)
		assert.Equal(t, 2, listed[2].Number)
		assert.True(t, openedAt.Add(time.Minute).Equal(listed[2].CreatedAt))
	})
	t.Run("deleting forgets one Terminal; a Terminal not remembered is fine", func(t *testing.T) {
		repository := newShellRepository(t)
		require.NoError(t, repository.Save(ctx, shell.Shell{ID: "sh-a", ProjectID: "alpha", CreatedAt: openedAt}))
		require.NoError(t, repository.Save(ctx, shell.Shell{ID: "sh-b", ProjectID: "alpha", CreatedAt: openedAt}))

		require.NoError(t, repository.Delete(ctx, "sh-a"))
		require.NoError(t, repository.Delete(ctx, "sh-none"))

		listed, err := repository.ListByProject(ctx, "alpha")
		require.NoError(t, err)
		assert.Equal(t, []string{"sh-b"}, ids(listed))
	})
	t.Run("deleting by project forgets only that project's Terminals", func(t *testing.T) {
		repository := newShellRepository(t)
		require.NoError(t, repository.Save(ctx, shell.Shell{ID: "sh-a", ProjectID: "alpha", CreatedAt: openedAt}))
		require.NoError(t, repository.Save(ctx, shell.Shell{ID: "sh-z", ProjectID: "beta", CreatedAt: openedAt}))

		require.NoError(t, repository.DeleteByProject(ctx, "alpha"))

		alpha, err := repository.ListByProject(ctx, "alpha")
		require.NoError(t, err)
		beta, err := repository.ListByProject(ctx, "beta")
		require.NoError(t, err)
		assert.Empty(t, alpha)
		assert.Equal(t, []string{"sh-z"}, ids(beta))
	})
	t.Run("saving the same Terminal again replaces it", func(t *testing.T) {
		repository := newShellRepository(t)
		require.NoError(t, repository.Save(ctx, shell.Shell{ID: "sh-a", ProjectID: "alpha", Name: "main", Number: 1, CreatedAt: openedAt}))

		require.NoError(t, repository.Save(ctx, shell.Shell{ID: "sh-a", ProjectID: "alpha", Name: "main (2)", Number: 2, CreatedAt: openedAt}))

		listed, err := repository.ListByProject(ctx, "alpha")
		require.NoError(t, err)
		require.Len(t, listed, 1)
		assert.Equal(t, "main (2)", listed[0].Name)
		assert.Equal(t, 2, listed[0].Number)
	})
	t.Run("a store that cannot be migrated is refused", func(t *testing.T) {
		db, err := Open("file::memory:")
		require.NoError(t, err)
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())

		_, migrateErr := NewShellRepository(db)

		assert.ErrorContains(t, migrateErr, "migrate shells")
	})
}
