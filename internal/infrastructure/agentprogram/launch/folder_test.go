package launch

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFolder_Resolved(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	target, link := filepath.Join(root, "target"), filepath.Join(root, "link")
	require.NoError(t, os.Mkdir(target, 0o700))
	require.NoError(t, os.Symlink(target, link))
	tests := []struct {
		name     string
		folder   Folder
		expected string
	}{
		{name: "Success: a link is resolved", folder: Folder(link), expected: target},
		{name: "Edge: a folder that does not exist stays as it is", folder: Folder(filepath.Join(link, "missing")), expected: filepath.Join(link, "missing")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.folder.Resolved())
		})
	}
}
