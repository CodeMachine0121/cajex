package opencode

import (
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/filesystem"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

var openCodeSessionPattern = regexp.MustCompile(`^ses_[0-9A-Za-z]{26}$`)

func TestAgentProgramProxy_Prepare(t *testing.T) {
	bridge := `"$schema":"https://opencode.ai/config.json","mcp":{"cajex-orchestrator":{"type":"local","command":["/opt/cajex","mcp"]}},"plugin":["<plugin>"]`
	tests := []struct {
		name           string
		level          agentprogram.PermissionLevel
		options        []string
		model          string
		task           string
		expectedConfig string
		expectedBefore []string
		expectedAfter  []string
	}{
		{name: "Success: ask every time asks for everything", level: agentprogram.PermissionLevelAskEveryTime,
			expectedConfig: `{` + bridge + `,"permission":{"*":"ask"}}`, expectedBefore: []string{"--keep", "--standalone"}},
		{name: "Success: approve edits allows edits and asks for the rest", level: agentprogram.PermissionLevelApproveEdits, model: "opencode/big", task: "review",
			expectedConfig: `{` + bridge + `,"permission":{"*":"ask","edit":"allow"},"model":"opencode/big"}`,
			expectedBefore: []string{"--keep", "--standalone"}, expectedAfter: []string{"--prompt=review"}},
		{name: "Success: --auto, model and session flags in the options never override Cajex's values", level: agentprogram.PermissionLevelAskEveryTime,
			options: []string{"--auto", "-auto", "--keep", "-m", "other/model", "--model=x", "-model", "y",
				"--session", "old-1", "-session=old-2", "-s", "old-3", "-sattached", "--continue", "-continue", "-c", "--fork", "-fork", "--", "--auto"},
			model:          "opencode/big",
			expectedConfig: `{` + bridge + `,"permission":{"*":"ask"},"model":"opencode/big"}`, expectedBefore: []string{"--keep", "--standalone"}},
		{name: "Success: approve everything is --auto; a task that looks like an option stays the prompt", level: agentprogram.PermissionLevelApproveEverything, task: "--auto",
			expectedConfig: `{` + bridge + `}`, expectedBefore: []string{"--keep", "--auto", "--standalone"}, expectedAfter: []string{"--prompt=--auto"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			folder := filepath.Join(t.TempDir(), "a1")
			options := tt.options
			if options == nil {
				options = []string{"--keep"}
			}

			additions, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
				AgentID: "a1", Token: "token-1", CajexProgram: "/opt/cajex", AgentFilesFolder: folder, Options: options,
				Model: tt.model, PermissionLevel: tt.level, Task: tt.task, TrustFolders: true,
			})

			require.NoError(t, err)
			assert.Regexp(t, openCodeSessionPattern, additions.ProgramSessionID)
			expected := append(append([]string{}, tt.expectedBefore...), "--session", additions.ProgramSessionID)
			expected = append(expected, tt.expectedAfter...)
			assert.Equal(t, expected, additions.Arguments)
			configPath := filepath.Join(folder, "opencode.json")
			pluginPath := filepath.Join(folder, "cajex-session.js")
			pluginURI := (&url.URL{Scheme: "file", Path: pluginPath}).String()
			assert.Equal(t, map[string]string{"OPENCODE_CONFIG": configPath}, additions.Environment)
			content, err := os.ReadFile(configPath) // #nosec G304 -- the test's own file
			require.NoError(t, err)
			expectedConfig := strings.ReplaceAll(tt.expectedConfig, "<plugin>", pluginURI)
			assert.JSONEq(t, expectedConfig, string(content))
			assert.NotContains(t, string(content), "token-1", "the token reaches the bridge from the environment")
			pluginContent, err := os.ReadFile(pluginPath) // #nosec G304 -- the test's own file
			require.NoError(t, err)
			assert.Contains(t, string(pluginContent), `const cajex = "/opt/cajex";`)
			assert.Contains(t, string(pluginContent), `export const CajexSessionPlugin`)
			assert.Contains(t, string(pluginContent), `"agent", "report-session", "--hook", "opencode"`)
			assert.Contains(t, string(pluginContent), `session.created`)
			assert.Contains(t, string(pluginContent), `session.updated`)
			assert.Contains(t, string(pluginContent), `chat.message`)
			assert.Contains(t, string(pluginContent), `parentID`)
			pluginInfo, err := os.Stat(pluginPath)
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0o600), pluginInfo.Mode().Perm())
		})
	}
	t.Run("Success: resume continues the remembered session without repeating the first task", func(t *testing.T) {
		folder := filepath.Join(t.TempDir(), "a1")
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy())

		additions, err := proxy.Prepare(context.Background(), orchestrator.ProgramLaunchDto{
			AgentID: "a1", Token: "token-1", CajexProgram: "/opt/cajex", AgentFilesFolder: folder,
			Options: []string{"--keep", "--session", "other", "-c", "--fork"}, PermissionLevel: agentprogram.PermissionLevelApproveEdits,
			Task: "initial task", ProgramSessionID: "ses_AbCdEf0123456789GhIjKlMnOp", Resume: true,
		})

		require.NoError(t, err)
		assert.Equal(t, "ses_AbCdEf0123456789GhIjKlMnOp", additions.ProgramSessionID)
		assert.Equal(t, []string{"--keep", "--standalone", "--session", "ses_AbCdEf0123456789GhIjKlMnOp"}, additions.Arguments)
	})
	t.Run("Success: cajex path with quotes is JSON-escaped in the plugin", func(t *testing.T) {
		folder := filepath.Join(t.TempDir(), "a1")

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
			AgentID: "a1", Token: "token-1", CajexProgram: `/opt/it's "cajex"`, AgentFilesFolder: folder,
			PermissionLevel: agentprogram.PermissionLevelApproveEdits,
		})

		require.NoError(t, err)
		pluginContent, err := os.ReadFile(filepath.Join(folder, "cajex-session.js")) // #nosec G304 -- the test's own file
		require.NoError(t, err)
		assert.Contains(t, string(pluginContent), `const cajex = "/opt/it's \"cajex\"";`)
	})
	t.Run("Fail: a launch file that cannot be written fails the launch", func(t *testing.T) {
		folder := filepath.Join(t.TempDir(), "a1")
		require.NoError(t, os.WriteFile(folder, []byte("a file, not a folder"), 0o600))

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
			AgentID: "a1", CajexProgram: "/opt/cajex", AgentFilesFolder: folder, PermissionLevel: agentprogram.PermissionLevelApproveEdits,
		})

		assert.Error(t, err)
	})
	t.Run("Fail: an opencode config that cannot be written fails the launch", func(t *testing.T) {
		folder := filepath.Join(t.TempDir(), "a1")
		require.NoError(t, os.MkdirAll(filepath.Join(folder, "opencode.json", "inside"), 0o700))

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
			AgentID: "a1", CajexProgram: "/opt/cajex", AgentFilesFolder: folder, PermissionLevel: agentprogram.PermissionLevelApproveEdits,
		})

		assert.Error(t, err)
	})
	t.Run("Success: generated plugin reports root sessions once per change and skips child sessions", func(t *testing.T) {
		nodePath, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node not on PATH")
		}
		root := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"type":"module"}`), 0o600))
		folder := filepath.Join(root, "a1")
		logFile := filepath.Join(root, "calls.log")
		fakeCajex := filepath.Join(root, "fake-cajex.sh")
		script := "#!/bin/sh\nprintf '%s|%s\\n' \"$*\" \"$(cat)\" >> '" + logFile + "'\n"
		require.NoError(t, os.WriteFile(fakeCajex, []byte(script), 0o700))

		_, err = NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
			AgentID: "a1", CajexProgram: fakeCajex, AgentFilesFolder: folder, PermissionLevel: agentprogram.PermissionLevelApproveEdits,
		})
		require.NoError(t, err)

		pluginURI := (&url.URL{Scheme: "file", Path: filepath.Join(folder, "cajex-session.js")}).String()
		driver := `
import { CajexSessionPlugin } from ` + `"` + pluginURI + `"` + `;
const hooks = await CajexSessionPlugin();
await hooks.event({ event: { type: "session.created", properties: { info: { id: "ses_root1" } } } });
await hooks.event({ event: { type: "session.created", properties: { info: { id: "ses_child1", parentID: "ses_root1" } } } });
await hooks.event({ event: { type: "session.updated", properties: { info: { id: "ses_child2", parentID: "ses_root1" } } } });
await hooks["chat.message"]({ sessionID: "ses_child1" });
await hooks["chat.message"]({ sessionID: "ses_child2" });
await hooks["chat.message"]({ sessionID: "ses_root1" });
await hooks["chat.message"]({ sessionID: "ses_root2" });
await new Promise((r) => setTimeout(r, 300));
`
		out, err := exec.Command(nodePath, "--input-type=module", "-e", driver).CombinedOutput()
		require.NoError(t, err, string(out))

		recorded, err := os.ReadFile(logFile)
		require.NoError(t, err)
		lines := strings.Split(strings.TrimSpace(string(recorded)), "\n")
		assert.Equal(t, []string{
			`agent report-session --hook opencode|{"sessionID":"ses_root1"}`,
			`agent report-session --hook opencode|{"sessionID":"ses_root2"}`,
		}, lines)
	})
}
