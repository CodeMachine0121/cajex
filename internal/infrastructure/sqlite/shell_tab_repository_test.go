package sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/shell"
)

func newShellTabRepository(t *testing.T) *ShellTabRepository {
	t.Helper()
	db, err := Open("file::memory:")
	require.NoError(t, err)
	repository, err := NewShellTabRepository(db)
	require.NoError(t, err)
	return repository
}

func TestShellTabRepository(t *testing.T) {
	ctx := context.Background()
	split := shell.ShellLayoutRecord{
		Direction: "side_by_side", Ratio: 0.5,
		First: &shell.ShellLayoutRecord{ShellID: "sh-a"},
		Second: &shell.ShellLayoutRecord{
			Direction: "stacked", Ratio: 0.5, First: &shell.ShellLayoutRecord{ShellID: "sh-b"}, Second: &shell.ShellLayoutRecord{ShellID: "sh-c"},
		},
	}
	ids := func(records []shell.ShellTab) []string {
		listed := []string{}
		for _, record := range records {
			listed = append(listed, record.ID)
		}
		return listed
	}

	t.Run("a project's tabs are listed by position with their whole tree", func(t *testing.T) {
		repository := newShellTabRepository(t)
		for _, record := range []shell.ShellTab{
			{ID: "tab-2", ProjectID: "alpha", Position: 2, Layout: shell.ShellLayoutRecord{ShellID: "sh-d"}},
			{ID: "tab-1", ProjectID: "alpha", Position: 1, Layout: split},
			{ID: "tab-9", ProjectID: "beta", Position: 0, Layout: shell.ShellLayoutRecord{ShellID: "sh-z"}},
		} {
			require.NoError(t, repository.Save(ctx, record))
		}

		listed, err := repository.ListByProject(ctx, "alpha")

		require.NoError(t, err)
		assert.Equal(t, []string{"tab-1", "tab-2"}, ids(listed))
		assert.Equal(t, split, listed[0].Layout)
	})
	t.Run("saving the same tab again replaces its tree", func(t *testing.T) {
		repository := newShellTabRepository(t)
		require.NoError(t, repository.Save(ctx, shell.ShellTab{ID: "tab-1", ProjectID: "alpha", Layout: split}))

		require.NoError(t, repository.Save(ctx, shell.ShellTab{ID: "tab-1", ProjectID: "alpha", Layout: shell.ShellLayoutRecord{ShellID: "sh-a"}}))

		listed, err := repository.ListByProject(ctx, "alpha")
		require.NoError(t, err)
		require.Len(t, listed, 1)
		assert.Equal(t, shell.ShellLayoutRecord{ShellID: "sh-a"}, listed[0].Layout)
	})
	t.Run("deleting forgets one tab and deleting by project only that project's", func(t *testing.T) {
		repository := newShellTabRepository(t)
		require.NoError(t, repository.Save(ctx, shell.ShellTab{ID: "tab-1", ProjectID: "alpha"}))
		require.NoError(t, repository.Save(ctx, shell.ShellTab{ID: "tab-2", ProjectID: "alpha"}))
		require.NoError(t, repository.Save(ctx, shell.ShellTab{ID: "tab-9", ProjectID: "beta"}))

		require.NoError(t, repository.Delete(ctx, "tab-1"))
		require.NoError(t, repository.Delete(ctx, "tab-none"))
		alpha, err := repository.ListByProject(ctx, "alpha")
		require.NoError(t, err)
		assert.Equal(t, []string{"tab-2"}, ids(alpha))

		require.NoError(t, repository.DeleteByProject(ctx, "alpha"))
		alpha, err = repository.ListByProject(ctx, "alpha")
		require.NoError(t, err)
		beta, err := repository.ListByProject(ctx, "beta")
		require.NoError(t, err)
		assert.Empty(t, alpha)
		assert.Equal(t, []string{"tab-9"}, ids(beta))
	})
	t.Run("a store that cannot be migrated is refused", func(t *testing.T) {
		db, err := Open("file::memory:")
		require.NoError(t, err)
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())

		_, migrateErr := NewShellTabRepository(db)

		assert.ErrorContains(t, migrateErr, "migrate shell tabs")
	})
}
