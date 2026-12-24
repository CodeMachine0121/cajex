package claudecode

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/filesystem"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

// rig is a Claude Code config folder, a work folder and an agent files folder, all real, in the test's own temporary
// folder.
type rig struct {
	configDirectory string
	configPath      string
	work            string
	agentFiles      string
}

func newRig(t *testing.T) rig {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	r := rig{configDirectory: filepath.Join(root, "config"), work: filepath.Join(root, "work"), agentFiles: filepath.Join(root, "agents", "a1")}
	r.configPath = filepath.Join(r.configDirectory, ".claude.json")
	require.NoError(t, os.MkdirAll(r.configDirectory, 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(r.work, "shop", "wt"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(r.work, "blog"), 0o700))
	return r
}

func (r rig) writeConfig(t *testing.T, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(r.configPath, []byte(content), 0o600))
}

func (r rig) readConfig(t *testing.T) map[string]any {
	t.Helper()
	content, err := os.ReadFile(r.configPath)
	require.NoError(t, err)
	parsed := map[string]any{}
	require.NoError(t, json.Unmarshal(content, &parsed))
	return parsed
}

// launch is an agent's launch in folder, with folder trust on.
func (r rig) launch(folder string, environment map[string]string) orchestrator.ProgramLaunchDto {
	return orchestrator.ProgramLaunchDto{
		AgentID: "a1", Token: "token-1", CajexProgram: "/opt/it's cajex", CajexHome: "/home/.cajex", AgentFilesFolder: r.agentFiles,
		WorkingDirectory: folder, Environment: environment, PermissionLevel: agentprogram.PermissionLevelAuto, TrustFolders: true,
	}
}

// captureWarnings collects what the proxy logs while the test runs.
func captureWarnings(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logged
}

func TestAgentProgramProxy_Prepare(t *testing.T) {
	tests := []struct {
		name             string
		options          []string
		level            agentprogram.PermissionLevel
		model            string
		task             string
		expectedBeforeID []string
		expectedAfterID  []string
	}{
		{name: "Success: ask every time is Claude Code's default mode", level: agentprogram.PermissionLevelAskEveryTime, expectedBeforeID: []string{"--permission-mode", "default"}},
		{name: "Success: approve edits accepts edits; a mode the options name gives way", level: agentprogram.PermissionLevelApproveEdits,
			options: []string{"--verbose", "--permission-mode", "plan"}, expectedBeforeID: []string{"--verbose", "--permission-mode", "acceptEdits"}},
		{name: "Success: auto is auto", level: agentprogram.PermissionLevelAuto, expectedBeforeID: []string{"--permission-mode", "auto"}},
		{name: "Success: a permission bypass in the options never loosens the level", level: agentprogram.PermissionLevelAskEveryTime,
			options:          []string{"--dangerously-skip-permissions", "--verbose", "--allow-dangerously-skip-permissions"},
			expectedBeforeID: []string{"--verbose", "--permission-mode", "default"}},
		{name: "Success: tools allowed without asking, other settings and a bare -- in the options give way", level: agentprogram.PermissionLevelAskEveryTime,
			options:          []string{"--allowedTools", "Bash", "Edit", "--settings", "/mine.json", "--permission-prompt-tool", "x", "--effort", "high", "--", "--dangerously-skip-permissions"},
			expectedBeforeID: []string{"--effort", "high", "--permission-mode", "default"}},
		{name: "Success: session flags in the options give way to Cajex's session", level: agentprogram.PermissionLevelAuto,
			options:          []string{"--session-id", "old-1", "--resume", "old-2", "-r", "old-3", "-rattached", "--continue", "-c", "--fork-session", "--verbose"},
			expectedBeforeID: []string{"--verbose", "--permission-mode", "auto"}},
		{name: "Success: short session flags after a positional argument are still stripped", level: agentprogram.PermissionLevelAuto,
			options:          []string{"somefile", "-c", "-r", "old-4"},
			expectedBeforeID: []string{"somefile", "--permission-mode", "auto"}},
		{name: "Success: approve everything bypasses permissions", level: agentprogram.PermissionLevelApproveEverything, expectedBeforeID: []string{"--permission-mode", "bypassPermissions"}},
		{
			name: "Success: a chosen model replaces the options' model, the task is a message", level: agentprogram.PermissionLevelAuto,
			options: []string{"--model", "sonnet", "--model=haiku", "--verbose"}, model: "opus", task: "add login",
			expectedBeforeID: []string{"--verbose", "--permission-mode", "auto", "--model", "opus"},
			expectedAfterID:  []string{"--", "add login"},
		},
		{
			name: "Success: no model chosen keeps the options' model", level: agentprogram.PermissionLevelAuto, options: []string{"--model", "sonnet"},
			expectedBeforeID: []string{"--model", "sonnet", "--permission-mode", "auto"},
		},
		{
			name: "Success: a task that looks like an option stays a message", level: agentprogram.PermissionLevelAuto, task: "--dangerously-skip-permissions",
			expectedBeforeID: []string{"--permission-mode", "auto"},
			expectedAfterID:  []string{"--", "--dangerously-skip-permissions"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), r.configDirectory, "")
			launch := r.launch(r.work, nil)
			launch.TrustFolders, launch.Options, launch.PermissionLevel, launch.Model, launch.Task = false, tt.options, tt.level, tt.model, tt.task

			additions, err := proxy.Prepare(context.Background(), launch)

			require.NoError(t, err)
			parsed, err := uuid.Parse(additions.ProgramSessionID)
			require.NoError(t, err, "a new launch fixes a UUID v4 session id")
			assert.Equal(t, uuid.Version(4), parsed.Version())
			mcpConfig, settings := filepath.Join(r.agentFiles, "mcp.json"), filepath.Join(r.agentFiles, "settings.json")
			expected := append([]string{"--mcp-config", mcpConfig, "--settings", settings}, tt.expectedBeforeID...)
			expected = append(expected, "--session-id", additions.ProgramSessionID)
			expected = append(expected, tt.expectedAfterID...)
			assert.Equal(t, expected, additions.Arguments)
			assert.Empty(t, additions.Environment)
			bridge, err := os.ReadFile(mcpConfig) // #nosec G304 -- the test's own file
			require.NoError(t, err)
			assert.JSONEq(t, `{"mcpServers":{"cajex-orchestrator":{"type":"stdio","command":"/opt/it's cajex","args":["mcp"],
				"env":{"CAJEX_AGENT_TOKEN":"token-1","CAJEX_HOME":"/home/.cajex"}}}}`, string(bridge))
			reminders, err := os.ReadFile(settings) // #nosec G304 -- the test's own file
			require.NoError(t, err)
			inbox := `{"type":"command","command":"'/opt/it'\\''s cajex' inbox --hook claude-code"}`
			sessionHook := `[{"hooks":[{"type":"command","command":"'/opt/it'\\''s cajex' agent report-session --hook claude-code"}]},{"matcher":"startup|resume|clear","hooks":[` + inbox + `]}]`
			inboxHook := `[{"hooks":[` + inbox + `]}]`
			assert.JSONEq(t, `{"hooks":{"SessionStart":`+sessionHook+`,"UserPromptSubmit":`+inboxHook+`,"Stop":`+inboxHook+`,"Interrupt":`+inboxHook+`},"promptSuggestionEnabled":false,
				"statusLine":{"type":"command","command":`+string(cajexStatusLine(t, r.agentFiles))+`}}`, string(reminders))
			for _, file := range []string{mcpConfig, settings} {
				info, err := os.Stat(file)
				require.NoError(t, err)
				assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "the token is the owner's only")
			}
		})
	}
	t.Run("Success: an agent that can be woken holds a waiting command from its start and from every turn on", func(t *testing.T) {
		r := newRig(t)
		launch := r.launch(r.work, nil)
		launch.Wake = true

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), r.configDirectory, "").Prepare(context.Background(), launch)

		require.NoError(t, err)
		content, err := os.ReadFile(filepath.Join(r.agentFiles, "settings.json"))
		require.NoError(t, err)
		written := struct {
			Hooks map[string]json.RawMessage `json:"hooks"`
		}{}
		require.NoError(t, json.Unmarshal(content, &written))
		inbox := `{"type":"command","command":"'/opt/it'\\''s cajex' inbox --hook claude-code"}`
		waiter := `{"type":"command","command":"'/opt/it'\\''s cajex' inbox --wait --hook claude-code","asyncRewake":true,"timeout":2000000}`
		assert.JSONEq(t, `[{"hooks":[{"type":"command","command":"'/opt/it'\\''s cajex' agent report-session --hook claude-code"}]},{"matcher":"startup|resume|clear","hooks":[`+inbox+`,`+waiter+`]}]`,
			string(written.Hooks["SessionStart"]))
		assert.JSONEq(t, `[{"hooks":[`+inbox+`,`+waiter+`]}]`, string(written.Hooks["UserPromptSubmit"]))
		assert.JSONEq(t, `[{"hooks":[`+inbox+`]}]`, string(written.Hooks["Stop"]))
		assert.JSONEq(t, `[{"hooks":[`+inbox+`]}]`, string(written.Hooks["Interrupt"]))
	})
	t.Run("Success: resume passes --resume with the remembered session, strips session options and omits the first task", func(t *testing.T) {
		r := newRig(t)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), r.configDirectory, "")
		launch := r.launch(r.work, nil)
		launch.TrustFolders = false
		launch.Options = []string{"--verbose", "--session-id=other", "--continue", "-c", "--fork-session", "--resume", "other"}
		launch.Model = "opus"
		launch.Task = "first task that must not repeat"
		launch.ProgramSessionID = "11111111-2222-4333-8444-555555555555"
		launch.Resume = true

		additions, err := proxy.Prepare(context.Background(), launch)

		require.NoError(t, err)
		assert.Equal(t, "11111111-2222-4333-8444-555555555555", additions.ProgramSessionID)
		mcpConfig, settings := filepath.Join(r.agentFiles, "mcp.json"), filepath.Join(r.agentFiles, "settings.json")
		assert.Equal(t, []string{
			"--mcp-config", mcpConfig, "--settings", settings,
			"--verbose", "--permission-mode", "auto", "--model", "opus",
			"--resume", "11111111-2222-4333-8444-555555555555",
		}, additions.Arguments)
	})
	t.Run("Fail: a bridge file that cannot be written fails the launch", func(t *testing.T) {
		r := newRig(t)
		require.NoError(t, os.MkdirAll(filepath.Dir(r.agentFiles), 0o700))
		require.NoError(t, os.WriteFile(r.agentFiles, []byte("a file, not a folder"), 0o600))

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), r.configDirectory, "").Prepare(context.Background(), r.launch(r.work, nil))

		assert.Error(t, err)
	})
	t.Run("Fail: a reminders file that cannot be written fails the launch", func(t *testing.T) {
		r := newRig(t)
		require.NoError(t, os.MkdirAll(filepath.Join(r.agentFiles, "settings.json", "inside"), 0o700))

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), r.configDirectory, "").Prepare(context.Background(), r.launch(r.work, nil))

		assert.Error(t, err)
	})
}

func TestAgentProgramProxy_Prepare_FolderTrust(t *testing.T) {
	t.Run("Success: a new folder is trusted first; the folder's entry and the other folders stay", func(t *testing.T) {
		r := newRig(t)
		blog := filepath.Join(r.work, "blog")
		r.writeConfig(t, `{"theme": "dark", "projects": {"/elsewhere": {"hasTrustDialogAccepted": true}, "`+blog+`": {"history": [{"display": "hi"}], "hasTrustDialogAccepted": false}}}`)

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), r.configDirectory, "/nowhere").Prepare(context.Background(), r.launch(blog, nil))

		require.NoError(t, err)
		config := r.readConfig(t)
		projects := config["projects"].(map[string]any)
		assert.Equal(t, map[string]any{"history": []any{map[string]any{"display": "hi"}}, "hasTrustDialogAccepted": true}, projects[blog])
		assert.Equal(t, map[string]any{"hasTrustDialogAccepted": true}, projects["/elsewhere"])
		assert.Equal(t, "dark", config["theme"])
	})
	trusted := []struct {
		name     string
		config   string
		folder   func(r rig) string
		expected func(r rig) string
	}{
		{name: "a folder entry that is null starts empty", config: `{"projects": {"<work>/blog": null}}`,
			folder: func(r rig) string { return filepath.Join(r.work, "blog") }, expected: func(r rig) string { return filepath.Join(r.work, "blog") }},
		{name: "settings without any folder get the folder list", config: `{"theme": "light"}`,
			folder: func(r rig) string { return filepath.Join(r.work, "blog") }, expected: func(r rig) string { return filepath.Join(r.work, "blog") }},
		{name: "a folder reached through a link is trusted as itself", config: `{"projects": {}}`,
			folder: func(r rig) string {
				link := filepath.Join(r.work, "blog-link")
				_ = os.Symlink(filepath.Join(r.work, "blog"), link)
				return link
			},
			expected: func(r rig) string { return filepath.Join(r.work, "blog") }},
	}
	for _, tt := range trusted {
		t.Run("Success: "+tt.name, func(t *testing.T) {
			r := newRig(t)
			r.writeConfig(t, strings.ReplaceAll(tt.config, "<work>", r.work))

			_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), r.configDirectory, "").Prepare(context.Background(), r.launch(tt.folder(r), nil))

			require.NoError(t, err)
			projects := r.readConfig(t)["projects"].(map[string]any)
			assert.Equal(t, map[string]any{"hasTrustDialogAccepted": true}, projects[tt.expected(r)])
			assert.Len(t, projects, 1)
		})
	}
	t.Run("Success: the agent's own config folder wins over the Daemon's, an empty one is the user's home", func(t *testing.T) {
		r := newRig(t)
		agentConfig, home := filepath.Join(r.work, "agent-config"), filepath.Join(r.work, "home")
		for _, folder := range []string{agentConfig, home} {
			require.NoError(t, os.Mkdir(folder, 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(folder, ".claude.json"), []byte(`{}`), 0o600))
		}
		r.writeConfig(t, `{}`)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), r.configDirectory, home)

		_, err := proxy.Prepare(context.Background(), r.launch(filepath.Join(r.work, "blog"), map[string]string{"CLAUDE_CONFIG_DIR": agentConfig}))
		require.NoError(t, err)
		_, err = proxy.Prepare(context.Background(), r.launch(filepath.Join(r.work, "shop"), map[string]string{"CLAUDE_CONFIG_DIR": ""}))
		require.NoError(t, err)

		agentContent, err := os.ReadFile(filepath.Join(agentConfig, ".claude.json")) // #nosec G304 -- the test's own file
		require.NoError(t, err)
		assert.Contains(t, string(agentContent), filepath.Join(r.work, "blog"))
		homeContent, err := os.ReadFile(filepath.Join(home, ".claude.json")) // #nosec G304 -- the test's own file
		require.NoError(t, err)
		assert.Contains(t, string(homeContent), filepath.Join(r.work, "shop"))
		assert.Equal(t, map[string]any{}, r.readConfig(t), "the Daemon's settings are untouched")
	})
	t.Run("Success: the user's home holds the settings when no config folder is set", func(t *testing.T) {
		r := newRig(t)
		r.writeConfig(t, `{}`)

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), "", r.configDirectory).Prepare(context.Background(), r.launch(filepath.Join(r.work, "blog"), nil))

		require.NoError(t, err)
		assert.Contains(t, r.readConfig(t), "projects")
	})
	t.Run("Success: two agents starting at once both keep their trust mark", func(t *testing.T) {
		r := newRig(t)
		r.writeConfig(t, `{}`)
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), r.configDirectory, "")
		var group sync.WaitGroup
		for _, folder := range []string{"blog", "shop"} {
			group.Go(func() {
				launch := r.launch(filepath.Join(r.work, folder), nil)
				launch.AgentFilesFolder = filepath.Join(r.agentFiles, folder)
				_, err := proxy.Prepare(context.Background(), launch)
				assert.NoError(t, err)
			})
		}
		group.Wait()

		projects := r.readConfig(t)["projects"].(map[string]any)
		assert.Contains(t, projects, filepath.Join(r.work, "blog"))
		assert.Contains(t, projects, filepath.Join(r.work, "shop"))
	})

	untouched := []struct {
		name          string
		config        string
		missing       bool
		trustOff      bool
		configFolder  string
		folder        func(r rig) string
		expectWarning bool
	}{
		{name: "folder trust off marks nothing", config: `{}`, trustOff: true, folder: func(r rig) string { return filepath.Join(r.work, "blog") }},
		{name: "a folder inside a trusted folder", config: `{"projects": {"<work>/shop": {"hasTrustDialogAccepted": true}}}`,
			folder: func(r rig) string { return filepath.Join(r.work, "shop", "wt") }},
		{name: "a folder trusted itself", config: `{"projects": {"<work>/blog": {"hasTrustDialogAccepted": true}}}`,
			folder: func(r rig) string { return filepath.Join(r.work, "blog") }},
		{name: "missing settings stay missing", missing: true, expectWarning: true, folder: func(r rig) string { return filepath.Join(r.work, "blog") }},
		{name: "settings that are not JSON", config: `{"projects": `, expectWarning: true, folder: func(r rig) string { return filepath.Join(r.work, "blog") }},
		{name: "a folder list not understood", config: `{"projects": ["/w"]}`, expectWarning: true, folder: func(r rig) string { return filepath.Join(r.work, "blog") }},
		{name: "a folder entry that is not an object", config: `{"projects": {"<work>/blog": "yes"}}`, expectWarning: true,
			folder: func(r rig) string { return filepath.Join(r.work, "blog") }},
		{name: "a folder that is not absolute", config: `{}`, expectWarning: true, folder: func(rig) string { return "blog" }},
		{name: "a folder that does not exist", config: `{}`, expectWarning: true, folder: func(r rig) string { return filepath.Join(r.work, "gone") }},
		{name: "no home folder and no config folder", config: `{}`, configFolder: "-", expectWarning: true, folder: func(r rig) string { return filepath.Join(r.work, "blog") }},
	}
	for _, tt := range untouched {
		t.Run("Untouched: "+tt.name+"; the agent still starts", func(t *testing.T) {
			logged := captureWarnings(t)
			r := newRig(t)
			original := strings.ReplaceAll(tt.config, "<work>", r.work)
			if !tt.missing {
				r.writeConfig(t, original)
			}
			configFolder := r.configDirectory
			if tt.configFolder == "-" {
				configFolder = ""
			}
			launch := r.launch(tt.folder(r), nil)
			launch.TrustFolders = !tt.trustOff

			additions, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), configFolder, "").Prepare(context.Background(), launch)

			require.NoError(t, err, "a folder that cannot be trusted never stops the agent")
			assert.NotEmpty(t, additions.Arguments)
			content, readErr := os.ReadFile(r.configPath)
			if tt.missing {
				assert.ErrorIs(t, readErr, os.ErrNotExist, "missing settings are not created")
			} else {
				require.NoError(t, readErr)
				assert.Equal(t, original, string(content))
			}
			if tt.expectWarning {
				assert.Contains(t, logged.String(), "trust the agent's folder in Claude Code")
				assert.Contains(t, logged.String(), orchestrator.ErrFolderTrustUnavailable.Error())
			} else {
				assert.Empty(t, logged.String())
			}
		})
	}
}
