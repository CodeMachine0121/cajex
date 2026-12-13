package filesystem

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFolderProxy_Exists(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "plain.txt")
	require.NoError(t, os.WriteFile(file, []byte("hi"), 0o600))

	proxy := NewFolderProxy()

	assert.True(t, proxy.Exists(root))
	assert.False(t, proxy.Exists(file), "a plain file is not a folder")
	assert.False(t, proxy.Exists(filepath.Join(root, "missing")))
}
