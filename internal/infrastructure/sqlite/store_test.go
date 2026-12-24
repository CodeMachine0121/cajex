package sqlite

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type probeRecord struct {
	ID   uint
	Name string
}

// tableShape describes the columns and the indexes of a record's table, whatever the order of its columns.
func tableShape[T any](t *testing.T, store *gorm.DB, record *T) []string {
	columns, err := store.Migrator().ColumnTypes(record)
	require.NoError(t, err)
	indexes, err := store.Migrator().GetIndexes(record)
	require.NoError(t, err)
	shape := make([]string, 0, len(columns)+len(indexes))
	for _, column := range columns {
		nullable, _ := column.Nullable()
		primaryKey, _ := column.PrimaryKey()
		defaultValue, hasDefault := column.DefaultValue()
		shape = append(shape, fmt.Sprintf("column %s %s nullable=%t primary=%t default=%t %q", column.Name(), column.DatabaseTypeName(), nullable, primaryKey, hasDefault, defaultValue))
	}
	for _, index := range indexes {
		shape = append(shape, fmt.Sprintf("index %s %v", index.Name(), index.Columns()))
	}
	slices.Sort(shape)
	return shape
}

func TestOpen(t *testing.T) {
	t.Run("a file store exists on return and keeps records across reopen", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "cajex.db")

		db, err := Open(path)
		require.NoError(t, err)
		require.NoError(t, db.AutoMigrate(&probeRecord{}))
		require.NoError(t, db.Create(&probeRecord{Name: "kept"}).Error)
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
		_, statErr := os.Stat(path)
		assert.NoError(t, statErr)

		reopened, err := Open(path)
		require.NoError(t, err)
		var found probeRecord
		require.NoError(t, reopened.First(&found).Error)
		assert.Equal(t, "kept", found.Name)
	})

	t.Run("an in-memory store keeps its tables across statements", func(t *testing.T) {
		db, err := Open("file::memory:")
		require.NoError(t, err)
		require.NoError(t, db.AutoMigrate(&probeRecord{}))
		require.NoError(t, db.Create(&probeRecord{Name: "a"}).Error)

		var count int64
		require.NoError(t, db.Model(&probeRecord{}).Count(&count).Error)
		assert.Equal(t, int64(1), count)
	})

	t.Run("an unopenable location is an error", func(t *testing.T) {
		_, err := Open(filepath.Join(t.TempDir(), "missing", "cajex.db"))

		assert.Error(t, err)
	})
}

func TestOpen_LogsRealQueryFailuresButNotLookupsThatFindNothing(t *testing.T) {
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	original := os.Stderr
	os.Stderr = writer
	t.Cleanup(func() { os.Stderr = original })
	db, err := Open("file::memory:")
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&probeRecord{}))

	var missing probeRecord
	notFound := db.First(&missing, "name = ?", "nobody").Error
	brokenQuery := db.Exec("SELECT * FROM table_that_does_not_exist").Error
	os.Stderr = original
	require.NoError(t, writer.Close())
	logged, err := io.ReadAll(reader)
	require.NoError(t, err)

	assert.ErrorIs(t, notFound, gorm.ErrRecordNotFound, "the caller still sees the lookup found nothing")
	assert.Error(t, brokenQuery)
	assert.NotContains(t, string(logged), "record not found")
	assert.Contains(t, string(logged), "table_that_does_not_exist", "a real failure is still logged")
}
