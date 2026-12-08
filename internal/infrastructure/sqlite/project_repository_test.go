package sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/project"
)

func newProjectRepository(t *testing.T) *ProjectRepository {
	t.Helper()
	db, err := Open("file::memory:")
	require.NoError(t, err)
	repository, err := NewProjectRepository(db)
	require.NoError(t, err)
	return repository
}

func TestProjectRepository(t *testing.T) {
	ctx := context.Background()
	repository := newProjectRepository(t)
	shop := project.Project{ProjectID: "id-shop", Name: "shop", RootPath: "/w/shop"}
	blog := project.Project{ProjectID: "id-blog", Name: "blog", RootPath: "/w/blog"}

	assert.NoError(t, repository.Create(ctx, shop))
	assert.NoError(t, repository.Create(ctx, blog))

	byID, err := repository.FindByID(ctx, "id-shop")
	require.NoError(t, err)
	assert.Equal(t, "/w/shop", byID.RootPath)
	byName, err := repository.FindByName(ctx, "blog")
	require.NoError(t, err)
	assert.Equal(t, "id-blog", byName.ProjectID)
	byRoot, err := repository.FindByRootPath(ctx, "/w/shop")
	require.NoError(t, err)
	assert.Equal(t, "shop", byRoot.Name)

	_, err = repository.FindByID(ctx, "nope")
	assert.ErrorIs(t, err, project.ErrProjectNotFound)

	listed, err := repository.List(ctx)
	require.NoError(t, err)
	require.Len(t, listed, 2)
	assert.Equal(t, "blog", listed[0].Name)
	assert.Equal(t, "shop", listed[1].Name)

	assert.Error(t, repository.Create(ctx, project.Project{ProjectID: "id-2", Name: "shop", RootPath: "/x/shop"}), "names are unique")
	assert.Error(t, repository.Create(ctx, project.Project{ProjectID: "id-3", Name: "other", RootPath: "/w/shop"}), "top folders are unique")

	assert.NoError(t, repository.Delete(ctx, "id-shop"))
	_, err = repository.FindByID(ctx, "id-shop")
	assert.ErrorIs(t, err, project.ErrProjectNotFound)
	assert.NoError(t, repository.Create(ctx, shop), "a removed Project frees its keys")
}

func TestProjectRepository_StoreFailures(t *testing.T) {
	ctx := context.Background()
	repository := newProjectRepository(t)
	sqlDB, err := repository.db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, findErr := repository.FindByID(ctx, "x")
	_, listErr := repository.List(ctx)
	assert.Error(t, findErr)
	assert.NotErrorIs(t, findErr, project.ErrProjectNotFound)
	assert.Error(t, listErr)

	_, migrateErr := NewProjectRepository(repository.db)
	assert.Error(t, migrateErr)
}
