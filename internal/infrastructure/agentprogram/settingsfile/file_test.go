package settingsfile

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFile_Content(t *testing.T) {
	largest := bytes.Repeat([]byte("a"), 1<<20)
	tests := []struct {
		name     string
		create   func(t *testing.T, path string)
		expected []byte
		missing  bool
	}{
		{name: "an ordinary file", expected: []byte("text"), create: func(t *testing.T, path string) {
			require.NoError(t, os.WriteFile(path, []byte("text"), 0o600))
		}},
		{name: "a link to an ordinary file", expected: []byte("text"), create: func(t *testing.T, path string) {
			require.NoError(t, os.WriteFile(path+".target", []byte("text"), 0o600))
			require.NoError(t, os.Symlink(path+".target", path))
		}},
		{name: "the largest file", expected: largest, create: func(t *testing.T, path string) {
			require.NoError(t, os.WriteFile(path, largest, 0o600))
		}},
		{name: "a file that is too large", create: func(t *testing.T, path string) {
			require.NoError(t, os.WriteFile(path, append([]byte("a"), largest...), 0o600))
		}},
		{name: "a pipe nobody writes to", create: func(t *testing.T, path string) {
			require.NoError(t, syscall.Mkfifo(path, 0o600))
		}},
		{name: "a link to a device that never ends", create: func(t *testing.T, path string) {
			require.NoError(t, os.Symlink("/dev/zero", path))
		}},
		{name: "a folder", create: func(t *testing.T, path string) { require.NoError(t, os.Mkdir(path, 0o700)) }},
		{name: "a missing file", missing: true, create: func(*testing.T, string) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "file")
			tt.create(t, path)

			content, err := File(path).Content()

			assert.Equal(t, tt.expected, content)
			if tt.expected == nil {
				assert.ErrorIs(t, err, ErrUnavailable)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.missing, errors.Is(err, os.ErrNotExist))
		})
	}
}
