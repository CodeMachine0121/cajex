package claudecode

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/filesystem"
)

// cajexStatusLine is Cajex's status line command for the agent, as JSON text.
func cajexStatusLine(t *testing.T, agentFiles string) []byte {
	t.Helper()
	command, err := json.Marshal(`'/opt/it'\''s cajex' agent status-line --hook claude-code --files '` + agentFiles + `'`)
	require.NoError(t, err)
	return command
}

func TestAgentProgramProxy_Prepare_StatusLine(t *testing.T) {
	const local, folder, user = ".claude/settings.local.json", ".claude/settings.json", "user"
	tests := []struct {
		name            string
		settings        map[string]string
		userInHome      bool
		userInAgentEnv  bool
		untrusted       bool
		expectedFields  string
		expectedCommand string
	}{
		{name: "none set", settings: map[string]string{user: `{"theme":"dark"}`}, expectedFields: `"type":"command"`},
		{name: "no settings at all", expectedFields: `"type":"command"`},
		{name: "the user's, with its other fields", settings: map[string]string{user: `{"theme":"dark","statusLine":{"type":"command","command":"~/line.sh \"a b\"","padding":2,"refreshInterval":5}}`},
			expectedFields: `"type":"command","padding":2,"refreshInterval":5`, expectedCommand: `~/line.sh "a b"`},
		{name: "the user's in their home", userInHome: true, settings: map[string]string{user: `{"statusLine":{"type":"command","command":"home"}}`},
			expectedFields: `"type":"command"`, expectedCommand: "home"},
		{name: "the user's where the agent's own environment says", userInAgentEnv: true, settings: map[string]string{user: `{"statusLine":{"type":"command","command":"env"}}`},
			expectedFields: `"type":"command"`, expectedCommand: "env"},
		{name: "the folder's goes before the user's", settings: map[string]string{
			folder: `{"statusLine":{"type":"command","command":"folder","padding":1}}`, user: `{"statusLine":{"type":"command","command":"user"}}`,
		}, expectedFields: `"type":"command","padding":1`, expectedCommand: "folder"},
		{name: "the folder's local one goes first", settings: map[string]string{
			local: `{"statusLine":{"type":"command","command":"local"}}`, folder: `{"statusLine":{"type":"command","command":"folder"}}`,
		}, expectedFields: `"type":"command"`, expectedCommand: "local"},
		{name: "without folder trust the folder's are not used", untrusted: true, settings: map[string]string{
			local: `{"statusLine":{"type":"command","command":"local"}}`, folder: `{"statusLine":{"type":"command","command":"folder"}}`,
			user: `{"statusLine":{"type":"command","command":"user"}}`,
		}, expectedFields: `"type":"command"`, expectedCommand: "user"},
		{name: "without folder trust and one of the user's, none is set", untrusted: true, settings: map[string]string{
			local: `{"statusLine":{"type":"command","command":"local","padding":1}}`, folder: `{"statusLine":{"type":"command","command":"folder"}}`,
		}, expectedFields: `"type":"command"`},
		{name: "settings not understood set none", settings: map[string]string{
			local: `{"statusLine":`, folder: `{"statusLine":{"type":"other","command":"x"}}`, user: `{"statusLine":{"type":"command","command":"user"}}`,
		}, expectedFields: `"type":"command"`, expectedCommand: "user"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			home := t.TempDir()
			configDirectory, environment := r.configDirectory, map[string]string{}
			userSettings := filepath.Join(r.configDirectory, "settings.json")
			switch {
			case tt.userInHome:
				configDirectory, userSettings = "", filepath.Join(home, ".claude", "settings.json")
			case tt.userInAgentEnv:
				configDirectory, environment = "/nowhere", map[string]string{"CLAUDE_CONFIG_DIR": r.configDirectory}
			}
			paths := map[string]string{local: filepath.Join(r.work, local), folder: filepath.Join(r.work, folder), user: userSettings}
			for place, content := range tt.settings {
				require.NoError(t, os.MkdirAll(filepath.Dir(paths[place]), 0o700))
				require.NoError(t, os.WriteFile(paths[place], []byte(content), 0o600))
			}
			launch := r.launch(r.work, environment)
			launch.TrustFolders = !tt.untrusted

			_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), configDirectory, home).Prepare(context.Background(), launch)

			require.NoError(t, err)
			written, err := os.ReadFile(filepath.Join(r.agentFiles, "settings.json"))
			require.NoError(t, err)
			held := map[string]json.RawMessage{}
			require.NoError(t, json.Unmarshal(written, &held))
			assert.JSONEq(t, `{`+tt.expectedFields+`,"command":`+string(cajexStatusLine(t, r.agentFiles))+`}`, string(held["statusLine"]))
			command, err := StatusLineFolder(r.agentFiles).Command()
			require.NoError(t, err)
			assert.Equal(t, tt.expectedCommand, command)
			for place, content := range tt.settings {
				after, err := os.ReadFile(paths[place])
				require.NoError(t, err)
				assert.Equal(t, content, string(after), "the Developer's settings are only read")
			}
		})
	}

	unreadable := map[string]func(path string) error{
		"a pipe":             func(path string) error { return syscall.Mkfifo(path, 0o600) },
		"a link to a device": func(path string) error { return os.Symlink("/dev/zero", path) },
		"too large": func(path string) error {
			return os.WriteFile(path, []byte(`{"statusLine":{"type":"command","command":"folder"}}`+strings.Repeat(" ", 1<<20)), 0o600)
		},
	}
	for name, create := range unreadable {
		t.Run("folder settings that are "+name+" set none and the start goes on", func(t *testing.T) {
			r := newRig(t)
			require.NoError(t, os.WriteFile(filepath.Join(r.configDirectory, "settings.json"), []byte(`{"statusLine":{"type":"command","command":"user"}}`), 0o600))
			require.NoError(t, os.MkdirAll(filepath.Join(r.work, ".claude"), 0o700))
			require.NoError(t, create(filepath.Join(r.work, local)))
			require.NoError(t, create(filepath.Join(r.work, folder)))
			launch := r.launch(r.work, nil)
			launch.TrustFolders = true

			_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), r.configDirectory, "").Prepare(context.Background(), launch)

			require.NoError(t, err)
			command, err := StatusLineFolder(r.agentFiles).Command()
			require.NoError(t, err)
			assert.Equal(t, "user", command)
		})
	}

	t.Run("a command that cannot be kept fails the launch", func(t *testing.T) {
		r := newRig(t)
		require.NoError(t, os.WriteFile(filepath.Join(r.configDirectory, "settings.json"), []byte(`{"statusLine":{"type":"command","command":"x"}}`), 0o600))
		require.NoError(t, os.MkdirAll(filepath.Join(r.agentFiles, "status-line-command", "inside"), 0o700))

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy(), r.configDirectory, "").Prepare(context.Background(), r.launch(r.work, nil))

		assert.Error(t, err)
	})
}

func TestStatusLineFolder_TakeReportTurn(t *testing.T) {
	folder, now := StatusLineFolder(t.TempDir()), time.Now()

	assert.True(t, folder.TakeReportTurn(now), "never reported")
	assert.False(t, folder.TakeReportTurn(now.Add(5*time.Second)), "reported just now")
	assert.True(t, folder.TakeReportTurn(now.Add(11*time.Second)), "ten seconds have passed")
}

func TestStatusLineInput_Allowance(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []agentprogram.AllowanceLimitVo
	}{
		{name: "both limits", input: `{"model":{"id":"x"},"rate_limits":{"five_hour":{"used_percentage":40.5,"resets_at":1760000000},"seven_day":{"used_percentage":100,"resets_at":1760500000}}}`,
			expected: []agentprogram.AllowanceLimitVo{
				{Name: "Five hour limit", PercentLeft: 59.5, ResetsAt: time.Unix(1760000000, 0)}, {Name: "Weekly limit", PercentLeft: 0, ResetsAt: time.Unix(1760500000, 0)},
			}},
		{name: "one limit without a reset time, used up beyond its end", input: `{"rate_limits":{"seven_day":{"used_percentage":104}}}`,
			expected: []agentprogram.AllowanceLimitVo{{Name: "Weekly limit", PercentLeft: 0}}},
		{name: "less than nothing used", input: `{"rate_limits":{"five_hour":{"used_percentage":-1}}}`, expected: []agentprogram.AllowanceLimitVo{{Name: "Five hour limit", PercentLeft: 100}}},
		{name: "a limit that does not say how much is used", input: `{"rate_limits":{"five_hour":{"resets_at":1760000000}}}`},
		{name: "nothing told yet", input: `{"model":{"id":"x"},"rate_limits":null}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, err := NewStatusLineInput([]byte(tt.input))

			require.NoError(t, err)
			assert.Equal(t, tt.expected, input.Allowance().Limits)
		})
	}

	t.Run("input that is not understood", func(t *testing.T) {
		_, err := NewStatusLineInput([]byte("not json"))

		assert.Error(t, err)
	})
}
