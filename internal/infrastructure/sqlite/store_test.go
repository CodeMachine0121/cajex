package sqlite

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type probeRecord struct {
	ID   uint
	Name string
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
