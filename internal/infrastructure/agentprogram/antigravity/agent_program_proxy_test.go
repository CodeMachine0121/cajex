package antigravity

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/settingsfile"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/filesystem"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

const hookCommand = `'/opt/cajex' inbox --hook antigravity`

// home is a throwaway user home with a work folder.
type home struct {
	folder string
	work   string
}

func newHome(t *testing.T) home {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	h := home{folder: filepath.Join(root, "home"), work: filepath.Join(root, "work")}
	require.NoError(t, os.MkdirAll(h.folder, 0o700))
	require.NoError(t, os.MkdirAll(h.work, 0o700))
	return h
}

func (h home) path(relative string) string { return filepath.Join(h.folder, relative) }

func (h home) read(t *testing.T, relative string) map[string]any {
	t.Helper()
	content, err := os.ReadFile(h.path(relative)) // #nosec G304 -- the test's own file
	require.NoError(t, err)
	parsed := map[string]any{}
	require.NoError(t, json.Unmarshal(content, &parsed))
	return parsed
}

func (h home) write(t *testing.T, relative, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(h.path(relative)), 0o700))
	require.NoError(t, os.WriteFile(h.path(relative), []byte(content), 0o600))
}

func (h home) launch() orchestrator.ProgramLaunchDto {
	return orchestrator.ProgramLaunchDto{
		AgentID: "a1", Token: "token-1", CajexProgram: "/opt/cajex", WorkingDirectory: h.work, AgentFilesFolder: filepath.Join(h.folder, "agents", "a1"),
		PermissionLevel: agentprogram.PermissionLevelAuto, TrustFolders: true,
	}
}

const (
	mcpFile      = ".gemini/config/mcp_config.json"
	hooksFile    = ".gemini/config/hooks.json"
	settingsFile = ".gemini/antigravity-cli/settings.json"
)

func TestAgentProgramProxy_Prepare_Arguments(t *testing.T) {
	tests := []struct {
		name     string
		level    agentprogram.PermissionLevel
		options  []string
		model    string
		task     string
		expected []string
	}{
		{name: "Success: ask every time is the default agent mode; a bypass or other settings in the options give way",
			level: agentprogram.PermissionLevelAskEveryTime, options: []string{"--dangerously-skip-permissions", "--settings", `{"agentMode":"auto"}`, "--sandbox"},
			expected: []string{"--sandbox", "--settings", `{"agentMode":"default"}`}},
		{name: "Success: approve edits accepts edits; a mode the options name gives way", level: agentprogram.PermissionLevelApproveEdits,
			options: []string{"--mode", "plan"}, expected: []string{"--mode", "accept-edits"}},
		{name: "Success: auto is auto", level: agentprogram.PermissionLevelAuto, expected: []string{"--mode", "auto"}},
		{name: "Success: approve everything skips permissions", level: agentprogram.PermissionLevelApproveEverything, expected: []string{"--dangerously-skip-permissions"}},
		{name: "Success: one-dash and =value spellings Go's flag package reads give way too; options after a bare -- are dropped",
			level: agentprogram.PermissionLevelAskEveryTime,
			options: []string{"-dangerously-skip-permissions", "-approve-for-me=true", "-mode=auto", "-mode", "auto", "-settings", `{"agentMode":"auto"}`,
				"--settings={}", "-model=flash", "--sandbox", "--", "-dangerously-skip-permissions"},
			model:    "gemini-pro",
			expected: []string{"--sandbox", "--settings", `{"agentMode":"default"}`, "--model", "gemini-pro"}},
		{name: "Success: a chosen model replaces the options' one; the task is the interactive prompt", level: agentprogram.PermissionLevelAuto,
			options: []string{"--model", "flash", "--sandbox"}, model: "gemini-pro", task: "-x review",
			expected: []string{"--sandbox", "--mode", "auto", "--model", "gemini-pro", "-i=-x review"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHome(t)
			launch := h.launch()
			launch.PermissionLevel, launch.Options, launch.Model, launch.Task = tt.level, tt.options, tt.model, tt.task

			additions, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder).Prepare(context.Background(), launch)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, additions.Arguments)
			assert.Empty(t, additions.Environment)
		})
	}
}

func TestAgentProgramProxy_Prepare_GlobalFiles(t *testing.T) {
	bridge := map[string]any{"command": "/opt/cajex", "args": []any{"mcp"}, "disabled": false}
	handler := []any{map[string]any{"type": "command", "command": hookCommand, "timeout": float64(30)}}

	t.Run("Success: missing files get the bridge, the hooks and the trusted folder, owner-only", func(t *testing.T) {
		h := newHome(t)

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder).Prepare(context.Background(), h.launch())

		require.NoError(t, err)
		assert.Equal(t, map[string]any{"mcpServers": map[string]any{"cajex-orchestrator": bridge}}, h.read(t, mcpFile))
		assert.Equal(t, map[string]any{"cajex": map[string]any{"PreInvocation": handler, "Stop": handler}}, h.read(t, hooksFile))
		assert.Equal(t, map[string]any{"trustedWorkspaces": []any{h.work}}, h.read(t, settingsFile))
		for _, file := range []string{mcpFile, hooksFile, settingsFile} {
			info, err := os.Stat(h.path(file))
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
			assert.NotContains(t, string(must(os.ReadFile(h.path(file)))), "token-1", "the token never reaches a global file")
		}
	})
	t.Run("Success: the Developer's own entries stay and a second start changes nothing", func(t *testing.T) {
		h := newHome(t)
		h.write(t, mcpFile, `{"mcpServers": {"github": {"command": "gh-mcp"}, "cajex-orchestrator": {"args": ["mcp"], "command": "/opt/cajex", "disabled": false}}}`)
		h.write(t, settingsFile, `{"theme": "dark", "trustedWorkspaces": ["/elsewhere"]}`)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)

		_, err := proxy.Prepare(context.Background(), h.launch())
		require.NoError(t, err)
		_, err = proxy.Prepare(context.Background(), h.launch())
		require.NoError(t, err)

		servers := h.read(t, mcpFile)["mcpServers"].(map[string]any)
		assert.Equal(t, map[string]any{"command": "gh-mcp"}, servers["github"])
		_, backupErr := os.Stat(h.path(mcpFile) + settingsfile.BackupSuffix)
		assert.ErrorIs(t, backupErr, os.ErrNotExist, "an entry already right (keys sorted by Antigravity) is not rewritten")
		settings := h.read(t, settingsFile)
		assert.Equal(t, "dark", settings["theme"])
		assert.Equal(t, []any{"/elsewhere", h.work}, settings["trustedWorkspaces"], "the folder is listed once")
	})
	t.Run("Success: an entry naming another cajex program is rewritten, keeping a copy", func(t *testing.T) {
		h := newHome(t)
		old := `{"mcpServers": {"cajex-orchestrator": {"command": "/old/cajex", "args": ["mcp"], "disabled": false}}}`
		h.write(t, mcpFile, old)

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder).Prepare(context.Background(), h.launch())

		require.NoError(t, err)
		assert.Equal(t, bridge, h.read(t, mcpFile)["mcpServers"].(map[string]any)["cajex-orchestrator"])
		assert.Equal(t, old, string(must(os.ReadFile(h.path(mcpFile)+settingsfile.BackupSuffix))))
	})
	t.Run("Success: the agent's own HOME wins over the user's", func(t *testing.T) {
		h, other := newHome(t), newHome(t)
		launch := h.launch()
		launch.Environment = map[string]string{"HOME": other.folder}

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder).Prepare(context.Background(), launch)

		require.NoError(t, err)
		assert.FileExists(t, other.path(mcpFile))
		assert.NoFileExists(t, h.path(mcpFile))
	})
	t.Run("Success: folder trust off lists nothing", func(t *testing.T) {
		h := newHome(t)
		launch := h.launch()
		launch.TrustFolders = false

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder).Prepare(context.Background(), launch)

		require.NoError(t, err)
		assert.NoFileExists(t, h.path(settingsFile))
	})
	t.Run("Fail: a bridge that cannot be written fails the launch", func(t *testing.T) {
		h := newHome(t)
		h.write(t, mcpFile, `{"mcpServers": ["not", "servers"]}`)

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder).Prepare(context.Background(), h.launch())

		assert.ErrorIs(t, err, settingsfile.ErrUnavailable)
		assert.ErrorContains(t, err, "give Antigravity the agent tools")
	})
	t.Run("Fail: no home folder at all", func(t *testing.T) {
		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), "").Prepare(context.Background(), orchestrator.ProgramLaunchDto{AgentID: "a1"})

		assert.Error(t, err)
	})
	t.Run("Untouched: hooks and trust that cannot be written are only logged; the agent still starts", func(t *testing.T) {
		var logged bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })
		h := newHome(t)
		h.write(t, hooksFile, `not json`)
		h.write(t, settingsFile, `{"trustedWorkspaces": "everything"}`)

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder).Prepare(context.Background(), h.launch())

		require.NoError(t, err)
		assert.Equal(t, `not json`, string(must(os.ReadFile(h.path(hooksFile)))))
		assert.Equal(t, `{"trustedWorkspaces": "everything"}`, string(must(os.ReadFile(h.path(settingsFile)))))
		assert.Contains(t, logged.String(), "give Antigravity the turn reminders")
		assert.Contains(t, logged.String(), "trust the agent's folder in Antigravity")
	})
}

func TestAgentProgramProxy_Release(t *testing.T) {
	t.Run("Success: the folder Cajex trusted is taken back; the Developer's own trusted folders stay", func(t *testing.T) {
		h := newHome(t)
		h.write(t, settingsFile, `{"theme": "dark", "trustedWorkspaces": ["/mine"]}`)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		_, err := proxy.Prepare(context.Background(), h.launch())
		require.NoError(t, err)
		require.Equal(t, []any{"/mine", h.work}, h.read(t, settingsFile)["trustedWorkspaces"])

		require.NoError(t, proxy.Release(context.Background(), h.launch()))

		assert.Equal(t, map[string]any{"theme": "dark", "trustedWorkspaces": []any{"/mine"}}, h.read(t, settingsFile))
		assert.Equal(t, `{"theme": "dark", "trustedWorkspaces": ["/mine"]}`, string(must(os.ReadFile(h.path(settingsFile)+settingsfile.BackupSuffix))),
			"the Developer's original is the backup")
	})
	t.Run("Success: a folder that was trusted already is never taken back", func(t *testing.T) {
		h := newHome(t)
		h.write(t, settingsFile, `{"trustedWorkspaces": ["`+h.work+`"]}`)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		_, err := proxy.Prepare(context.Background(), h.launch())
		require.NoError(t, err)

		require.NoError(t, proxy.Release(context.Background(), h.launch()))

		assert.Equal(t, []any{h.work}, h.read(t, settingsFile)["trustedWorkspaces"])
	})
	t.Run("Fail: a mark that cannot be read is reported", func(t *testing.T) {
		h := newHome(t)
		launch := h.launch()
		h.write(t, filepath.Join("agents", "a1", "antigravity-trusted.json"), "not json")

		assert.Error(t, NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder).Release(context.Background(), launch))
	})
}

func TestAgentProgramProxy_Release_SharedAndConcurrent(t *testing.T) {
	launchOf := func(h home, agentID, folder string) orchestrator.ProgramLaunchDto {
		launch := h.launch()
		launch.AgentID, launch.WorkingDirectory, launch.AgentFilesFolder = agentID, folder, filepath.Join(h.folder, "agents", agentID)
		return launch
	}
	t.Run("Success: two agents in one folder keep it trusted until the last one ends", func(t *testing.T) {
		h := newHome(t)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		first, second := launchOf(h, "a1", h.work), launchOf(h, "a2", h.work)
		_, err := proxy.Prepare(context.Background(), first)
		require.NoError(t, err)
		_, err = proxy.Prepare(context.Background(), second)
		require.NoError(t, err)

		require.NoError(t, proxy.Release(context.Background(), first))
		assert.Equal(t, []any{h.work}, h.read(t, settingsFile)["trustedWorkspaces"], "the second agent still runs there")
		require.NoError(t, proxy.Release(context.Background(), second))

		assert.Equal(t, []any{}, h.read(t, settingsFile)["trustedWorkspaces"])
	})
	t.Run("Success: agents starting and ending at once lose no entry and leave none behind", func(t *testing.T) {
		h := newHome(t)
		h.write(t, settingsFile, `{"trustedWorkspaces": ["/mine"]}`)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		var group sync.WaitGroup
		for index := range 8 {
			group.Go(func() {
				folder := filepath.Join(h.work, fmt.Sprintf("tree-%d", index))
				assert.NoError(t, os.MkdirAll(folder, 0o700))
				launch := launchOf(h, fmt.Sprintf("a%d", index), folder)
				_, err := proxy.Prepare(context.Background(), launch)
				assert.NoError(t, err)
				assert.NoError(t, proxy.Release(context.Background(), launch))
			})
		}
		group.Wait()

		assert.Equal(t, []any{"/mine"}, h.read(t, settingsFile)["trustedWorkspaces"])
	})
	t.Run("Success: agents in one folder ending together take its trust back", func(t *testing.T) {
		h := newHome(t)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		launches := []orchestrator.ProgramLaunchDto{}
		for index := range 6 {
			launch := launchOf(h, fmt.Sprintf("a%d", index), h.work)
			_, err := proxy.Prepare(context.Background(), launch)
			require.NoError(t, err)
			launches = append(launches, launch)
		}
		var group sync.WaitGroup
		for _, launch := range launches {
			group.Go(func() { assert.NoError(t, proxy.Release(context.Background(), launch)) })
		}
		group.Wait()

		assert.Equal(t, []any{}, h.read(t, settingsFile)["trustedWorkspaces"])
	})
	t.Run("Success: the mark of an agent whose trust could not be taken back no longer holds a folder", func(t *testing.T) {
		h := newHome(t)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		failed, later := launchOf(h, "a1", h.work), launchOf(h, "a2", h.work)
		_, err := proxy.Prepare(context.Background(), failed)
		require.NoError(t, err)
		failed.Environment = map[string]string{"HOME": filepath.Join(h.folder, "elsewhere")}
		require.Error(t, proxy.Release(context.Background(), failed), "its settings are not found from the home it has now")
		assert.FileExists(t, filepath.Join(failed.AgentFilesFolder, "antigravity-trusted.not-released.json"), "kept for the Developer")
		_, err = proxy.Prepare(context.Background(), later)
		require.NoError(t, err)

		require.NoError(t, proxy.Release(context.Background(), later))

		assert.Equal(t, []any{}, h.read(t, settingsFile)["trustedWorkspaces"])
		assert.NoFileExists(t, filepath.Join(failed.AgentFilesFolder, "antigravity-trusted.not-released.json"), "nothing is left to record once the entry is taken back")
	})
	t.Run("Untouched: a take-back that fails leaves the other agents' kept marks", func(t *testing.T) {
		h := newHome(t)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		failed, later := launchOf(h, "a1", h.work), launchOf(h, "a2", h.work)
		_, err := proxy.Prepare(context.Background(), failed)
		require.NoError(t, err)
		failed.Environment = map[string]string{"HOME": filepath.Join(h.folder, "elsewhere")}
		require.Error(t, proxy.Release(context.Background(), failed))
		_, err = proxy.Prepare(context.Background(), later)
		require.NoError(t, err)
		h.write(t, settingsFile, `not json`)

		assert.Error(t, proxy.Release(context.Background(), later))

		assert.FileExists(t, filepath.Join(failed.AgentFilesFolder, "antigravity-trusted.not-released.json"))
	})
	t.Run("Untouched: a kept mark of another home's settings is not settled by this one", func(t *testing.T) {
		h, other := newHome(t), newHome(t)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		failed, later := launchOf(h, "a1", h.work), launchOf(h, "a2", h.work)
		_, err := proxy.Prepare(context.Background(), failed)
		require.NoError(t, err)
		failed.Environment = map[string]string{"HOME": other.folder}
		require.Error(t, proxy.Release(context.Background(), failed))
		later.Environment = map[string]string{"HOME": other.folder}
		_, err = proxy.Prepare(context.Background(), later)
		require.NoError(t, err)

		require.NoError(t, proxy.Release(context.Background(), later))

		assert.Equal(t, []any{}, other.read(t, settingsFile)["trustedWorkspaces"])
		assert.Equal(t, []any{h.work}, h.read(t, settingsFile)["trustedWorkspaces"], "the first home's entry still waits")
		assert.FileExists(t, filepath.Join(failed.AgentFilesFolder, "antigravity-trusted.not-released.json"), "it records the first home's entry")
	})
	t.Run("Success: a mark that cannot be removed after the entry is taken back is only logged", func(t *testing.T) {
		h := newHome(t)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		launch := launchOf(h, "a1", h.work)
		_, err := proxy.Prepare(context.Background(), launch)
		require.NoError(t, err)
		require.NoError(t, os.Chmod(launch.AgentFilesFolder, 0o500))
		t.Cleanup(func() { _ = os.Chmod(launch.AgentFilesFolder, 0o700) })

		assert.NoError(t, proxy.Release(context.Background(), launch))

		assert.Equal(t, []any{}, h.read(t, settingsFile)["trustedWorkspaces"])
	})
	t.Run("Untouched: a mark naming another settings file is never followed", func(t *testing.T) {
		h := newHome(t)
		other := filepath.Join(h.folder, "other.json")
		require.NoError(t, os.WriteFile(other, []byte(`{"trustedWorkspaces": ["`+h.work+`"]}`), 0o600))
		launch := h.launch()
		h.write(t, filepath.Join("agents", "a1", "antigravity-trusted.json"), `{"settings": "`+other+`", "folder": "`+h.work+`", "added": true}`)

		assert.Error(t, NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder).Release(context.Background(), launch))
		assert.Equal(t, `{"trustedWorkspaces": ["`+h.work+`"]}`, string(must(os.ReadFile(other))))
	})
	t.Run("Untouched: a folder whose mark cannot be written is not trusted; the agent still starts", func(t *testing.T) {
		h := newHome(t)
		launch := h.launch()
		require.NoError(t, os.MkdirAll(filepath.Dir(launch.AgentFilesFolder), 0o700))
		require.NoError(t, os.WriteFile(launch.AgentFilesFolder, []byte("a file, not a folder"), 0o600))

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder).Prepare(context.Background(), launch)

		require.NoError(t, err)
		assert.NoFileExists(t, h.path(settingsFile), "nothing is trusted that could not be taken back")
	})
}

// must is the value of a call the test expects to succeed.
func must(content []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return content
}

func openSummaryStore(t *testing.T, homeFolder string) *gorm.DB {
	t.Helper()
	dbPath := filepath.Join(homeFolder, conversationSummariesFile)
	require.NoError(t, os.MkdirAll(filepath.Dir(dbPath), 0o700))
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{Logger: logger.Discard})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&conversationSummary{}))
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func insertSummary(t *testing.T, db *gorm.DB, id string, folders ...string) {
	t.Helper()
	uris := make([]string, 0, len(folders))
	for _, folder := range folders {
		uris = append(uris, (&url.URL{Scheme: "file", Path: folder}).String())
	}
	encoded, err := json.Marshal(uris)
	require.NoError(t, err)
	require.NoError(t, db.Create(&conversationSummary{ConversationID: id, WorkspaceURIs: string(encoded)}).Error)
}

func TestAgentProgramProxy_SessionDiscoveryAndResume(t *testing.T) {
	t.Run("Success: Prepare snapshots existing conversations and FindSession claims a single new matching one", func(t *testing.T) {
		h := newHome(t)
		db := openSummaryStore(t, h.folder)
		insertSummary(t, db, "conv-old", h.work)
		insertSummary(t, db, "conv-other", "/some/other/dir")

		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		launch := h.launch()
		launch.TrustFolders = false
		additions, err := proxy.Prepare(context.Background(), launch)
		require.NoError(t, err)
		assert.Empty(t, additions.ProgramSessionID)

		// Before Antigravity records a new conversation, FindSession reports not_yet.
		finding, err := proxy.FindSession(context.Background(), launch)
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionNotYet}, finding)

		// Another folder's new conversation is ignored.
		insertSummary(t, db, "conv-elsewhere", "/some/other/dir")
		finding, err = proxy.FindSession(context.Background(), launch)
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionNotYet, finding.Status)

		// One new conversation for the agent's folder is discovered and claimed.
		insertSummary(t, db, "conv-new-1", h.work)
		finding, err = proxy.FindSession(context.Background(), launch)
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionFound, SessionID: "conv-new-1"}, finding)

		// Release forgets the snapshot, while the claimed id stays claimed for a second agent.
		require.NoError(t, proxy.Release(context.Background(), launch))
		second := h.launch()
		second.AgentID = "a2"
		second.TrustFolders = false
		_, err = proxy.Prepare(context.Background(), second)
		require.NoError(t, err)
		finding, err = proxy.FindSession(context.Background(), second)
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionNotYet, finding.Status)
	})

	t.Run("Success: missing store file at Prepare produces empty snapshot and discovers once created", func(t *testing.T) {
		h := newHome(t)
		workWithSpace := filepath.Join(h.folder, "my project")
		require.NoError(t, os.MkdirAll(workWithSpace, 0o700))

		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		launch := h.launch()
		launch.WorkingDirectory = workWithSpace
		launch.TrustFolders = false
		_, err := proxy.Prepare(context.Background(), launch)
		require.NoError(t, err)

		finding, err := proxy.FindSession(context.Background(), launch)
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionNotYet, finding.Status)

		db := openSummaryStore(t, h.folder)
		insertSummary(t, db, "conv-space", workWithSpace)

		finding, err = proxy.FindSession(context.Background(), launch)
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionFound, SessionID: "conv-space"}, finding)
	})

	t.Run("Success: two indistinguishable conversations in the same folder mark both contested and ambiguous", func(t *testing.T) {
		h := newHome(t)
		db := openSummaryStore(t, h.folder)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)

		first, second := h.launch(), h.launch()
		first.AgentID, first.TrustFolders = "ag1", false
		second.AgentID, second.TrustFolders = "ag2", false
		_, err := proxy.Prepare(context.Background(), first)
		require.NoError(t, err)
		_, err = proxy.Prepare(context.Background(), second)
		require.NoError(t, err)

		insertSummary(t, db, "conv-1", h.work)
		insertSummary(t, db, "conv-2", h.work)

		finding1, err := proxy.FindSession(context.Background(), first)
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionAmbiguous, finding1.Status)
		assert.Empty(t, finding1.SessionID)

		// Because both were claimed as contested and ag2 could own them, ag2 also receives ambiguous immediately.
		finding2, err := proxy.FindSession(context.Background(), second)
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionAmbiguous, finding2.Status)
		assert.Empty(t, finding2.SessionID)
	})

	t.Run("Success: two waiting agents in the same folder whose conversations appear one after the other never swap", func(t *testing.T) {
		h := newHome(t)
		db := openSummaryStore(t, h.folder)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)

		tester, coder := h.launch(), h.launch()
		tester.AgentID, tester.TrustFolders = "tester", false
		coder.AgentID, coder.TrustFolders = "coder", false
		_, err := proxy.Prepare(context.Background(), tester)
		require.NoError(t, err)
		_, err = proxy.Prepare(context.Background(), coder)
		require.NoError(t, err)

		// Coder's conversation appears first, and tester polls first: must be ambiguous, never handed to tester.
		insertSummary(t, db, "conv-of-coder", h.work)
		findingTester, err := proxy.FindSession(context.Background(), tester)
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionAmbiguous, findingTester.Status)
		assert.Empty(t, findingTester.SessionID)

		// Tester's conversation appears next, and coder polls next: coder is already marked ambiguous, never handed tester's.
		insertSummary(t, db, "conv-of-tester", h.work)
		findingCoder, err := proxy.FindSession(context.Background(), coder)
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionAmbiguous, findingCoder.Status)
		assert.Empty(t, findingCoder.SessionID)
	})

	t.Run("Success: two waiting agents in different folders discover their own conversations independently", func(t *testing.T) {
		h := newHome(t)
		db := openSummaryStore(t, h.folder)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		folderB := filepath.Join(h.folder, "work-b")
		require.NoError(t, os.MkdirAll(folderB, 0o700))

		first, second := h.launch(), h.launch()
		first.AgentID, first.TrustFolders = "ag1", false
		second.AgentID, second.WorkingDirectory, second.TrustFolders = "ag2", folderB, false
		_, err := proxy.Prepare(context.Background(), first)
		require.NoError(t, err)
		_, err = proxy.Prepare(context.Background(), second)
		require.NoError(t, err)

		insertSummary(t, db, "conv-a", h.work)
		finding1, err := proxy.FindSession(context.Background(), first)
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionFound, SessionID: "conv-a"}, finding1)

		insertSummary(t, db, "conv-b", folderB)
		finding2, err := proxy.FindSession(context.Background(), second)
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionFound, SessionID: "conv-b"}, finding2)
	})

	t.Run("Success: store read error at Prepare stores no snapshot and FindSession answers ambiguous immediately", func(t *testing.T) {
		h := newHome(t)
		h.write(t, conversationSummariesFile, "not a sqlite database")
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		launch := h.launch()
		launch.TrustFolders = false
		_, err := proxy.Prepare(context.Background(), launch)
		require.NoError(t, err)

		// Even after the store becomes readable with a pre-existing Developer conversation, FindSession must not claim it.
		require.NoError(t, os.Remove(h.path(conversationSummariesFile)))
		db := openSummaryStore(t, h.folder)
		insertSummary(t, db, "developers-old-conversation", h.work)

		finding, err := proxy.FindSession(context.Background(), launch)
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionAmbiguous, finding.Status)
		assert.Empty(t, finding.SessionID)
	})

	t.Run("Success: empty SQLite store without conversation_summaries table at Prepare counts as empty snapshot", func(t *testing.T) {
		h := newHome(t)
		dbPath := h.path(conversationSummariesFile)
		require.NoError(t, os.MkdirAll(filepath.Dir(dbPath), 0o700))
		rawDB, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{Logger: logger.Discard})
		require.NoError(t, err)
		if sqlDB, err := rawDB.DB(); err == nil {
			_ = sqlDB.Close()
		}

		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		launch := h.launch()
		launch.TrustFolders = false
		_, err = proxy.Prepare(context.Background(), launch)
		require.NoError(t, err)

		db := openSummaryStore(t, h.folder)
		insertSummary(t, db, "conv-after-table", h.work)

		finding, err := proxy.FindSession(context.Background(), launch)
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionFound, SessionID: "conv-after-table"}, finding)
	})

	t.Run("Success: unreadable store during FindSession logs once per agent and stays quiet on later polls", func(t *testing.T) {
		var logged bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })

		h := newHome(t)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		launch := h.launch()
		launch.TrustFolders = false
		_, err := proxy.Prepare(context.Background(), launch)
		require.NoError(t, err)

		// Corrupt the store after Prepare succeeded (empty snapshot).
		h.write(t, conversationSummariesFile, "not a sqlite database")

		for range 3 {
			finding, err := proxy.FindSession(context.Background(), launch)
			require.NoError(t, err)
			assert.Equal(t, orchestrator.ProgramSessionNotYet, finding.Status)
		}
		assert.Equal(t, 1, strings.Count(logged.String(), "read Antigravity conversations"))
	})

	t.Run("Success: Resume passes --conversation without -i and strips prior resume flags", func(t *testing.T) {
		h := newHome(t)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), h.folder)
		launch := h.launch()
		launch.TrustFolders = false
		launch.Options = []string{"--keep", "--conversation", "old-1", "-conversation=old-2", "--resume", "old-3", "-r", "old-4", "-rattached", "--continue", "-c"}
		launch.Task = "initial task"
		launch.ProgramSessionID = "conv-resumed-1"
		launch.Resume = true

		additions, err := proxy.Prepare(context.Background(), launch)

		require.NoError(t, err)
		assert.Equal(t, "conv-resumed-1", additions.ProgramSessionID)
		assert.Equal(t, []string{"--keep", "--mode", "auto", "--conversation", "conv-resumed-1"}, additions.Arguments)
	})
}
