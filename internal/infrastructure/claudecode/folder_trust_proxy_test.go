package claudecode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

// folderTrustRig is a Claude Code config folder and a work folder, both real, in the test's own temporary folder.
type folderTrustRig struct {
	configDirectory string
	configPath      string
	work            string
}

func newFolderTrustRig(t *testing.T) folderTrustRig {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	rig := folderTrustRig{configDirectory: filepath.Join(root, "config"), work: filepath.Join(root, "work")}
	rig.configPath = filepath.Join(rig.configDirectory, ".claude.json")
	require.NoError(t, os.MkdirAll(rig.configDirectory, 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(rig.work, "shop", "wt"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(rig.work, "blog"), 0o700))
	return rig
}

func (r folderTrustRig) writeConfig(t *testing.T, content string, mode os.FileMode) {
	t.Helper()
	require.NoError(t, os.WriteFile(r.configPath, []byte(content), mode))
	require.NoError(t, os.Chmod(r.configPath, mode))
}

func (r folderTrustRig) readConfig(t *testing.T) map[string]any {
	t.Helper()
	content, err := os.ReadFile(r.configPath)
	require.NoError(t, err)
	parsed := map[string]any{}
	require.NoError(t, json.Unmarshal(content, &parsed))
	return parsed
}

func TestFolderTrustProxy_Trust(t *testing.T) {
	t.Run("Success: a new folder is trusted, a copy is kept, everything else stays", func(t *testing.T) {
		rig := newFolderTrustRig(t)
		blog := filepath.Join(rig.work, "blog")
		original := `{"numStartups": 12345678901234567890, "theme": "dark", "projects": {"/elsewhere": {"hasTrustDialogAccepted": true, "allowedTools": ["Bash"]}, "` +
			blog + `": {"history": [{"display": "hi"}], "hasTrustDialogAccepted": false}}}`
		rig.writeConfig(t, original, 0o640)

		err := NewFolderTrustProxy(rig.configDirectory, "/nowhere").Trust(blog, nil)

		require.NoError(t, err)
		config := rig.readConfig(t)
		projects := config["projects"].(map[string]any)
		assert.Equal(t, map[string]any{"history": []any{map[string]any{"display": "hi"}}, "hasTrustDialogAccepted": true}, projects[blog])
		assert.Equal(t, map[string]any{"hasTrustDialogAccepted": true, "allowedTools": []any{"Bash"}}, projects["/elsewhere"])
		assert.Equal(t, "dark", config["theme"])
		assert.Len(t, config, 3)
		raw, err := os.ReadFile(rig.configPath)
		require.NoError(t, err)
		assert.Contains(t, string(raw), "12345678901234567890", "numbers are kept exactly")
		backup, err := os.ReadFile(rig.configPath + ".cajex-backup")
		require.NoError(t, err)
		assert.Equal(t, original, string(backup))
		backupInfo, err := os.Stat(rig.configPath + ".cajex-backup")
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), backupInfo.Mode().Perm())
		configInfo, err := os.Stat(rig.configPath)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o640), configInfo.Mode().Perm(), "the settings keep their mode")
		leftovers, err := filepath.Glob(filepath.Join(rig.configDirectory, ".claude.json.cajex-*"))
		require.NoError(t, err)
		assert.Equal(t, []string{rig.configPath + ".cajex-backup"}, leftovers, "no temporary file is left behind")
	})
	t.Run("Success: only the one key is added; order, spacing inside values and every character stay", func(t *testing.T) {
		rig := newFolderTrustRig(t)
		blog := filepath.Join(rig.work, "blog")
		original := "{\n  \"zeta\": \"a<b&c\",\n  \"alpha\": {\"keep\": [1,  2]},\n  \"projects\": {\n    \"/z\": {\"x\": 1},\n    \"" + blog +
			"\": {\n      \"history\": [],\n      \"hasTrustDialogAccepted\": false,\n      \"note\": \"<\\u003e\"\n    },\n    \"/a\": {}\n  },\n  \"dup\": 1,\n  \"dup\": 2\n}\n"
		rig.writeConfig(t, original, 0o600)

		require.NoError(t, NewFolderTrustProxy(rig.configDirectory, "").Trust(blog, nil))

		content, err := os.ReadFile(rig.configPath)
		require.NoError(t, err)
		expected := "{\n  \"zeta\": \"a<b&c\",\n  \"alpha\": {\n    \"keep\": [\n      1,\n      2\n    ]\n  },\n  \"projects\": {\n    \"/z\": {\n      \"x\": 1\n    },\n    \"" + blog +
			"\": {\n      \"history\": [],\n      \"hasTrustDialogAccepted\": true,\n      \"note\": \"<\\u003e\"\n    },\n    \"/a\": {}\n  },\n  \"dup\": 1,\n  \"dup\": 2\n}\n"
		assert.Equal(t, expected, string(content))
	})
	t.Run("Success: a folder entry that is null starts empty", func(t *testing.T) {
		rig := newFolderTrustRig(t)
		blog := filepath.Join(rig.work, "blog")
		rig.writeConfig(t, `{"projects": {"`+blog+`": null, "/a": {}}}`, 0o600)

		require.NoError(t, NewFolderTrustProxy(rig.configDirectory, "").Trust(blog, nil))

		assert.Equal(t, map[string]any{"hasTrustDialogAccepted": true}, rig.readConfig(t)["projects"].(map[string]any)[blog])
	})
	t.Run("Success: the agent's own config folder wins over the Daemon's", func(t *testing.T) {
		rig := newFolderTrustRig(t)
		agentConfig := filepath.Join(rig.work, "agent-config")
		require.NoError(t, os.Mkdir(agentConfig, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(agentConfig, ".claude.json"), []byte(`{}`), 0o600))
		rig.writeConfig(t, `{}`, 0o600)

		require.NoError(t, NewFolderTrustProxy(rig.configDirectory, "").Trust(filepath.Join(rig.work, "blog"), map[string]string{"CLAUDE_CONFIG_DIR": agentConfig}))

		agentContent, err := os.ReadFile(filepath.Join(agentConfig, ".claude.json"))
		require.NoError(t, err)
		assert.Contains(t, string(agentContent), "hasTrustDialogAccepted")
		assert.Equal(t, map[string]any{}, rig.readConfig(t), "the Daemon's settings are untouched")
	})
	t.Run("Success: an agent that clears its config folder reads the user's home", func(t *testing.T) {
		rig := newFolderTrustRig(t)
		home := filepath.Join(rig.work, "home")
		require.NoError(t, os.Mkdir(home, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{}`), 0o600))
		rig.writeConfig(t, `{}`, 0o600)

		require.NoError(t, NewFolderTrustProxy(rig.configDirectory, home).Trust(filepath.Join(rig.work, "blog"), map[string]string{"CLAUDE_CONFIG_DIR": ""}))

		homeContent, err := os.ReadFile(filepath.Join(home, ".claude.json"))
		require.NoError(t, err)
		assert.Contains(t, string(homeContent), "hasTrustDialogAccepted")
		assert.Equal(t, map[string]any{}, rig.readConfig(t))
	})
	t.Run("Success: settings without any folder get the folder list", func(t *testing.T) {
		rig := newFolderTrustRig(t)
		rig.writeConfig(t, `{"theme": "light"}`, 0o600)
		blog := filepath.Join(rig.work, "blog")

		require.NoError(t, NewFolderTrustProxy(rig.configDirectory, "").Trust(blog, nil))

		config := rig.readConfig(t)
		assert.Equal(t, map[string]any{blog: map[string]any{"hasTrustDialogAccepted": true}}, config["projects"])
		assert.Equal(t, "light", config["theme"])
	})
	t.Run("Success: a folder reached through a link is trusted as itself", func(t *testing.T) {
		rig := newFolderTrustRig(t)
		rig.writeConfig(t, `{"projects": {}}`, 0o600)
		link := filepath.Join(rig.work, "blog-link")
		require.NoError(t, os.Symlink(filepath.Join(rig.work, "blog"), link))

		require.NoError(t, NewFolderTrustProxy(rig.configDirectory, "").Trust(link, nil))

		projects := rig.readConfig(t)["projects"].(map[string]any)
		assert.Contains(t, projects, filepath.Join(rig.work, "blog"))
		assert.NotContains(t, projects, link)
	})
	t.Run("Success: settings kept elsewhere through a link are changed where they are", func(t *testing.T) {
		rig := newFolderTrustRig(t)
		dotfiles := filepath.Join(rig.work, "dotfiles.json")
		require.NoError(t, os.WriteFile(dotfiles, []byte(`{"projects": {}}`), 0o600))
		require.NoError(t, os.Symlink(dotfiles, rig.configPath))

		require.NoError(t, NewFolderTrustProxy(rig.configDirectory, "").Trust(filepath.Join(rig.work, "blog"), nil))

		target, err := os.Readlink(rig.configPath)
		require.NoError(t, err)
		assert.Equal(t, dotfiles, target, "the link stays a link")
		content, err := os.ReadFile(dotfiles)
		require.NoError(t, err)
		assert.Contains(t, string(content), "hasTrustDialogAccepted")
	})
	t.Run("Success: the user's home holds the settings when no config folder is set", func(t *testing.T) {
		rig := newFolderTrustRig(t)
		rig.writeConfig(t, `{}`, 0o600)

		require.NoError(t, NewFolderTrustProxy("", rig.configDirectory).Trust(filepath.Join(rig.work, "blog"), nil))

		assert.Contains(t, rig.readConfig(t), "projects")
	})
	t.Run("Success: two agents starting at once both keep their trust mark", func(t *testing.T) {
		rig := newFolderTrustRig(t)
		rig.writeConfig(t, `{}`, 0o600)
		proxy := NewFolderTrustProxy(rig.configDirectory, "")
		var group sync.WaitGroup
		for _, folder := range []string{"blog", "shop"} {
			group.Go(func() { assert.NoError(t, proxy.Trust(filepath.Join(rig.work, folder), nil)) })
		}
		group.Wait()

		projects := rig.readConfig(t)["projects"].(map[string]any)
		assert.Contains(t, projects, filepath.Join(rig.work, "blog"))
		assert.Contains(t, projects, filepath.Join(rig.work, "shop"))
	})

	untouched := []struct {
		name      string
		config    string
		missing   bool
		folder    func(rig folderTrustRig) string
		available bool
	}{
		{name: "a folder inside a trusted folder", available: true,
			config: `{"projects": {"<work>/shop": {"hasTrustDialogAccepted": true}}}`,
			folder: func(rig folderTrustRig) string { return filepath.Join(rig.work, "shop", "wt") }},
		{name: "a folder trusted itself", available: true,
			config: `{"projects": {"<work>/blog": {"hasTrustDialogAccepted": true}}}`,
			folder: func(rig folderTrustRig) string { return filepath.Join(rig.work, "blog") }},
		{name: "missing settings stay missing", missing: true,
			folder: func(rig folderTrustRig) string { return filepath.Join(rig.work, "blog") }},
		{name: "settings that are not JSON", config: `{"projects": `,
			folder: func(rig folderTrustRig) string { return filepath.Join(rig.work, "blog") }},
		{name: "settings that are not an object", config: `[1, 2]`,
			folder: func(rig folderTrustRig) string { return filepath.Join(rig.work, "blog") }},
		{name: "settings that are null", config: `null`,
			folder: func(rig folderTrustRig) string { return filepath.Join(rig.work, "blog") }},
		{name: "a folder list not understood", config: `{"projects": ["/w"]}`,
			folder: func(rig folderTrustRig) string { return filepath.Join(rig.work, "blog") }},
		{name: "a folder entry that is not an object", config: `{"projects": {"<work>/blog": "yes"}}`,
			folder: func(rig folderTrustRig) string { return filepath.Join(rig.work, "blog") }},
		{name: "settings followed by more text", config: `{} {}`,
			folder: func(rig folderTrustRig) string { return filepath.Join(rig.work, "blog") }},
		{name: "settings followed by a word", config: `{"projects": {}} xyz`,
			folder: func(rig folderTrustRig) string { return filepath.Join(rig.work, "blog") }},
		{name: "settings followed by a second closing brace", config: `{"projects": {}}}`,
			folder: func(rig folderTrustRig) string { return filepath.Join(rig.work, "blog") }},
		{name: "a folder that is not absolute", config: `{}`,
			folder: func(folderTrustRig) string { return "blog" }},
		{name: "a folder that does not exist", config: `{}`,
			folder: func(rig folderTrustRig) string { return filepath.Join(rig.work, "gone") }},
	}
	for _, tt := range untouched {
		t.Run("Untouched: "+tt.name, func(t *testing.T) {
			rig := newFolderTrustRig(t)
			original := []byte(nil)
			if !tt.missing {
				original = []byte(strings.ReplaceAll(tt.config, "<work>", rig.work))
				rig.writeConfig(t, string(original), 0o600)
			}

			err := NewFolderTrustProxy(rig.configDirectory, "").Trust(tt.folder(rig), nil)

			if tt.available {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, orchestrator.ErrFolderTrustUnavailable)
			}
			content, readErr := os.ReadFile(rig.configPath)
			if tt.missing {
				assert.ErrorIs(t, readErr, os.ErrNotExist, "missing settings are not created")
			} else {
				require.NoError(t, readErr)
				assert.Equal(t, string(original), string(content))
			}
			_, backupErr := os.Stat(rig.configPath + ".cajex-backup")
			assert.ErrorIs(t, backupErr, os.ErrNotExist, "no copy is made")
		})
	}

	t.Run("Fail: with no home folder and no config folder there are no settings to use", func(t *testing.T) {
		err := NewFolderTrustProxy("", "").Trust("/work/blog", nil)

		assert.ErrorIs(t, err, orchestrator.ErrFolderTrustUnavailable)
	})
	t.Run("Untouched: settings that cannot be read", func(t *testing.T) {
		rig := newFolderTrustRig(t)
		require.NoError(t, os.Mkdir(rig.configPath, 0o700))

		err := NewFolderTrustProxy(rig.configDirectory, "").Trust(filepath.Join(rig.work, "blog"), nil)

		assert.ErrorIs(t, err, orchestrator.ErrFolderTrustUnavailable)
	})
	t.Run("Fail: an older backup that cannot be replaced leaves the settings as they were", func(t *testing.T) {
		rig := newFolderTrustRig(t)
		rig.writeConfig(t, `{}`, 0o600)
		require.NoError(t, os.MkdirAll(filepath.Join(rig.configPath+".cajex-backup", "inside"), 0o700))

		err := NewFolderTrustProxy(rig.configDirectory, "").Trust(filepath.Join(rig.work, "blog"), nil)

		assert.ErrorContains(t, err, "replace the backup of Claude Code's settings")
		content, readErr := os.ReadFile(rig.configPath)
		require.NoError(t, readErr)
		assert.Equal(t, `{}`, string(content))
	})
	t.Run("Fail: settings linked into a folder that cannot be written are left as they were", func(t *testing.T) {
		rig := newFolderTrustRig(t)
		locked := filepath.Join(rig.work, "locked")
		require.NoError(t, os.Mkdir(locked, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(locked, "claude.json"), []byte(`{}`), 0o600))
		require.NoError(t, os.Symlink(filepath.Join(locked, "claude.json"), rig.configPath))
		require.NoError(t, os.Chmod(locked, 0o500))
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

		err := NewFolderTrustProxy(rig.configDirectory, "").Trust(filepath.Join(rig.work, "blog"), nil)

		assert.ErrorContains(t, err, "write Claude Code's settings")
		content, readErr := os.ReadFile(filepath.Join(locked, "claude.json"))
		require.NoError(t, readErr)
		assert.Equal(t, `{}`, string(content))
		backup, backupErr := os.ReadFile(rig.configPath + ".cajex-backup")
		require.NoError(t, backupErr)
		assert.Equal(t, `{}`, string(backup), "the copy was kept before anything changed")
	})
	t.Run("Fail: settings in a folder that cannot be written are left as they were", func(t *testing.T) {
		rig := newFolderTrustRig(t)
		rig.writeConfig(t, `{}`, 0o600)
		require.NoError(t, os.Chmod(rig.configDirectory, 0o500))
		t.Cleanup(func() { _ = os.Chmod(rig.configDirectory, 0o700) })

		err := NewFolderTrustProxy(rig.configDirectory, "").Trust(filepath.Join(rig.work, "blog"), nil)

		assert.Error(t, err)
		content, readErr := os.ReadFile(rig.configPath)
		require.NoError(t, readErr)
		assert.Equal(t, `{}`, string(content))
	})
}
