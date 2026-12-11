package settingsfile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/utilities/orderedjson"
)

// setTheme is an edit that sets "theme" to "light" unless it already is.
func setTheme(config orderedjson.Object) (orderedjson.Object, bool, error) {
	if raw, found := config.Get("theme"); found && string(raw) == `"light"` {
		return config, false, nil
	}
	return config.With("theme", json.RawMessage(`"light"`)), true, nil
}

func TestJSONFile_Edit(t *testing.T) {
	t.Run("Success: the change is made, a copy is kept, everything else and the mode stay", func(t *testing.T) {
		folder := t.TempDir()
		path := filepath.Join(folder, "settings.json")
		original := "{\"zeta\": \"a<b&c\", \"big\": 12345678901234567890, \"alpha\": {\"keep\": [1,  2]}, \"dup\": 1, \"dup\": 2}"
		require.NoError(t, os.WriteFile(path, []byte(original), 0o640))
		require.NoError(t, os.Chmod(path, 0o640))

		require.NoError(t, NewJSONFile(path, false).Edit(setTheme))

		content, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "{\n  \"zeta\": \"a<b&c\",\n  \"big\": 12345678901234567890,\n  \"alpha\": {\n    \"keep\": [\n      1,\n      2\n    ]\n  },\n  \"dup\": 1,\n  \"dup\": 2,\n  \"theme\": \"light\"\n}\n", string(content))
		backup, err := os.ReadFile(path + BackupSuffix)
		require.NoError(t, err)
		assert.Equal(t, original, string(backup))
		backupInfo, err := os.Stat(path + BackupSuffix)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), backupInfo.Mode().Perm())
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
		leftovers, err := filepath.Glob(filepath.Join(folder, "settings.json.cajex-*"))
		require.NoError(t, err)
		assert.Equal(t, []string{path + BackupSuffix}, leftovers, "no temporary file is left behind")
	})
	t.Run("Success: a file kept elsewhere through a link is changed where it is", func(t *testing.T) {
		folder := t.TempDir()
		target, path := filepath.Join(folder, "dotfiles.json"), filepath.Join(folder, "settings.json")
		require.NoError(t, os.WriteFile(target, []byte(`{}`), 0o600))
		require.NoError(t, os.Symlink(target, path))

		require.NoError(t, NewJSONFile(path, false).Edit(setTheme))

		linked, err := os.Readlink(path)
		require.NoError(t, err)
		assert.Equal(t, target, linked, "the link stays a link")
		content, err := os.ReadFile(target)
		require.NoError(t, err)
		assert.Contains(t, string(content), "light")
	})
	t.Run("Success: a missing file is created owner-only when allowed, with its folders", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config", "settings.json")

		require.NoError(t, NewJSONFile(path, true).Edit(setTheme))

		content, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.JSONEq(t, `{"theme": "light"}`, string(content))
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
		_, backupErr := os.Stat(path + BackupSuffix)
		assert.ErrorIs(t, backupErr, os.ErrNotExist, "there was nothing to copy")
	})
	t.Run("Success: no change writes nothing", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "settings.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"theme":"light"}`), 0o600))

		require.NoError(t, NewJSONFile(path, false).Edit(setTheme))

		content, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, `{"theme":"light"}`, string(content))
		_, backupErr := os.Stat(path + BackupSuffix)
		assert.ErrorIs(t, backupErr, os.ErrNotExist)
	})

	untouched := []struct {
		name    string
		content string
		missing bool
	}{
		{name: "a missing file stays missing", missing: true},
		{name: "a file that is not JSON", content: `{"projects": `},
		{name: "a file that is not an object", content: `[1, 2]`},
		{name: "a file that is null", content: `null`},
		{name: "a file followed by more text", content: `{} {}`},
		{name: "a file followed by a word", content: `{"projects": {}} xyz`},
		{name: "a file followed by a second closing brace", content: `{"projects": {}}}`},
	}
	for _, tt := range untouched {
		t.Run("Untouched: "+tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			if !tt.missing {
				require.NoError(t, os.WriteFile(path, []byte(tt.content), 0o600))
			}

			err := NewJSONFile(path, false).Edit(setTheme)

			assert.ErrorIs(t, err, ErrUnavailable)
			content, readErr := os.ReadFile(path)
			if tt.missing {
				assert.ErrorIs(t, readErr, os.ErrNotExist, "a missing file is not created")
			} else {
				require.NoError(t, readErr)
				assert.Equal(t, tt.content, string(content))
			}
			_, backupErr := os.Stat(path + BackupSuffix)
			assert.ErrorIs(t, backupErr, os.ErrNotExist, "no copy is made")
		})
	}
	t.Run("Untouched: a missing file whose folder cannot be made is not created", func(t *testing.T) {
		blocker := filepath.Join(t.TempDir(), "config")
		require.NoError(t, os.WriteFile(blocker, []byte("a file, not a folder"), 0o600))

		assert.ErrorIs(t, NewJSONFile(filepath.Join(blocker, "settings.json"), true).Edit(setTheme), ErrUnavailable)
	})
	t.Run("Untouched: a file that cannot be read", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "settings.json")
		require.NoError(t, os.Mkdir(path, 0o700))

		assert.ErrorIs(t, NewJSONFile(path, false).Edit(setTheme), ErrUnavailable)
	})
	t.Run("Fail: a refused change leaves the file as it was", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "settings.json")
		require.NoError(t, os.WriteFile(path, []byte(`{}`), 0o600))
		refusal := errors.New("not understood")

		err := NewJSONFile(path, false).Edit(func(config orderedjson.Object) (orderedjson.Object, bool, error) { return config, false, refusal })

		assert.ErrorIs(t, err, refusal)
		content, readErr := os.ReadFile(path)
		require.NoError(t, readErr)
		assert.Equal(t, `{}`, string(content))
	})
	t.Run("Success: the first backup is kept through later changes", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "settings.json")
		original := `{"theme": "dark", "mine": true}`
		require.NoError(t, os.WriteFile(path, []byte(original), 0o600))

		require.NoError(t, NewJSONFile(path, false).Edit(setTheme))
		require.NoError(t, NewJSONFile(path, false).Edit(func(config orderedjson.Object) (orderedjson.Object, bool, error) {
			return config.With("second", json.RawMessage("true")), true, nil
		}))

		backup, err := os.ReadFile(path + BackupSuffix) // #nosec G304 -- the test's own file
		require.NoError(t, err)
		assert.Equal(t, original, string(backup), "the Developer's own content is never replaced by Cajex's edit")
		content, err := os.ReadFile(path) // #nosec G304 -- the test's own file
		require.NoError(t, err)
		assert.Contains(t, string(content), `"second": true`)
	})
	t.Run("Fail: a backup that cannot be made leaves the file as it was", func(t *testing.T) {
		folder := t.TempDir()
		path := filepath.Join(folder, "settings.json")
		require.NoError(t, os.WriteFile(path, []byte(`{}`), 0o600))
		require.NoError(t, os.Chmod(folder, 0o500))
		t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })

		err := NewJSONFile(path, false).Edit(setTheme)

		assert.ErrorContains(t, err, "back up "+path)
		content, readErr := os.ReadFile(path) // #nosec G304 -- the test's own file
		require.NoError(t, readErr)
		assert.Equal(t, `{}`, string(content))
	})
	t.Run("Fail: a file linked into a folder that cannot be written is left as it was", func(t *testing.T) {
		folder := t.TempDir()
		locked, path := filepath.Join(folder, "locked"), filepath.Join(folder, "settings.json")
		require.NoError(t, os.Mkdir(locked, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(locked, "settings.json"), []byte(`{}`), 0o600))
		require.NoError(t, os.Symlink(filepath.Join(locked, "settings.json"), path))
		require.NoError(t, os.Chmod(locked, 0o500))
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

		err := NewJSONFile(path, false).Edit(setTheme)

		assert.ErrorContains(t, err, "write "+path)
		content, readErr := os.ReadFile(filepath.Join(locked, "settings.json"))
		require.NoError(t, readErr)
		assert.Equal(t, `{}`, string(content))
		backup, backupErr := os.ReadFile(path + BackupSuffix)
		require.NoError(t, backupErr)
		assert.Equal(t, `{}`, string(backup), "the copy was kept before anything changed")
	})
	t.Run("Fail: a file in a folder that cannot be written is left as it was", func(t *testing.T) {
		folder := t.TempDir()
		path := filepath.Join(folder, "settings.json")
		require.NoError(t, os.WriteFile(path, []byte(`{}`), 0o600))
		require.NoError(t, os.Chmod(folder, 0o500))
		t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })

		assert.Error(t, NewJSONFile(path, false).Edit(setTheme))
		content, readErr := os.ReadFile(path)
		require.NoError(t, readErr)
		assert.Equal(t, `{}`, string(content))
	})
}
