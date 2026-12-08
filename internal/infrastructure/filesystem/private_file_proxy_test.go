package filesystem

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrivateFileProxy_WriteFile(t *testing.T) {
	proxy := NewPrivateFileProxy()

	t.Run("a new file and its folders are owner-only", func(t *testing.T) {
		root := t.TempDir()
		path := filepath.Join(root, "agents", "a1", "mcp.json")

		require.NoError(t, proxy.WriteFile(path, []byte("{}")))

		content, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "{}", string(content))
		fileInfo, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), fileInfo.Mode().Perm())
		folderInfo, err := os.Stat(filepath.Dir(path))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), folderInfo.Mode().Perm())
	})
	t.Run("an existing looser file is replaced by an owner-only one", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "settings.json")
		require.NoError(t, os.WriteFile(path, []byte("old"), 0o644))

		require.NoError(t, proxy.WriteFile(path, []byte("new")))

		content, _ := os.ReadFile(path)
		assert.Equal(t, "new", string(content))
		fileInfo, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), fileInfo.Mode().Perm())
	})
	t.Run("a folder that cannot be created is reported", func(t *testing.T) {
		blocker := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(blocker, nil, 0o600))

		assert.Error(t, proxy.WriteFile(filepath.Join(blocker, "x.json"), []byte("x")))
	})
}

func TestPrivateFileProxy_ReadOrCreateSecret(t *testing.T) {
	proxy := NewPrivateFileProxy()

	t.Run("a missing secret is created with 32 bytes, owner-only, and read back the same", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "agent-token.key")

		created, err := proxy.ReadOrCreateSecret(path)
		require.NoError(t, err)
		again, err := proxy.ReadOrCreateSecret(path)
		require.NoError(t, err)

		assert.Len(t, created, 32)
		assert.Equal(t, created, again)
		fileInfo, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), fileInfo.Mode().Perm())
	})
	t.Run("an existing secret is kept and tightened to owner-only", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "agent-token.key")
		require.NoError(t, os.WriteFile(path, []byte("existing-secret"), 0o644))

		secret, err := proxy.ReadOrCreateSecret(path)

		require.NoError(t, err)
		assert.Equal(t, "existing-secret", string(secret))
		fileInfo, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), fileInfo.Mode().Perm())
	})
	t.Run("a secret that cannot be read is reported", func(t *testing.T) {
		_, err := proxy.ReadOrCreateSecret(t.TempDir())

		assert.Error(t, err)
	})
	t.Run("a secret that cannot be created is reported", func(t *testing.T) {
		blocker := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(blocker, nil, 0o600))

		_, err := proxy.ReadOrCreateSecret(filepath.Join(blocker, "key"))

		assert.Error(t, err)
	})
}
