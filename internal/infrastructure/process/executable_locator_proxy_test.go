package process

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecutableLocatorProxy(t *testing.T) {
	folder := t.TempDir()
	program, plain := filepath.Join(folder, "codex"), filepath.Join(folder, "notes")
	require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\n"), 0o700))
	require.NoError(t, os.WriteFile(plain, []byte("text"), 0o600))
	t.Setenv("PATH", folder)
	locator := NewExecutableLocatorProxy()

	t.Run("Find", func(t *testing.T) {
		found, err := locator.Find("codex")
		require.NoError(t, err)
		assert.Equal(t, program, found)
		_, err = locator.Find("opencode")
		assert.Error(t, err, "a name only a shell alias knows is not found")
	})
	t.Run("Check", func(t *testing.T) {
		assert.NoError(t, locator.Check(program))
		assert.Error(t, locator.Check(plain), "a file nobody may execute")
		assert.Error(t, locator.Check(folder), "a folder")
		assert.Error(t, locator.Check(filepath.Join(folder, "gone")), "nothing there")
	})
}
