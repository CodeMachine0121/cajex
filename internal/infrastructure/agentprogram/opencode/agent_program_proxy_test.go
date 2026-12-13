package opencode

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/filesystem"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

var openCodeSessionPattern = regexp.MustCompile(`^ses_[0-9A-Za-z]{26}$`)

func TestAgentProgramProxy_Prepare(t *testing.T) {
	bridge := `"$schema":"https://opencode.ai/config.json","mcp":{"cajex-orchestrator":{"type":"local","command":["/opt/cajex","mcp"]}}`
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
			assert.Equal(t, map[string]string{"OPENCODE_CONFIG": configPath}, additions.Environment)
			content, err := os.ReadFile(configPath) // #nosec G304 -- the test's own file
			require.NoError(t, err)
			assert.JSONEq(t, tt.expectedConfig, string(content))
			assert.NotContains(t, string(content), "token-1", "the token reaches the bridge from the environment")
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

		finding, err := proxy.FindSession(context.Background(), orchestrator.ProgramLaunchDto{AgentID: "a1"})
		require.NoError(t, err)
		assert.Equal(t, orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionNotYet}, finding)
	})
	t.Run("Fail: a launch file that cannot be written fails the launch", func(t *testing.T) {
		folder := filepath.Join(t.TempDir(), "a1")
		require.NoError(t, os.WriteFile(folder, []byte("a file, not a folder"), 0o600))

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
			AgentID: "a1", CajexProgram: "/opt/cajex", AgentFilesFolder: folder, PermissionLevel: agentprogram.PermissionLevelApproveEdits,
		})

		assert.Error(t, err)
	})
}
