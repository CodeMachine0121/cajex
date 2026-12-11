package junie

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/filesystem"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

func TestAgentProgramProxy_Prepare(t *testing.T) {
	tests := []struct {
		name         string
		level        agentprogram.PermissionLevel
		options      []string
		model        string
		task         string
		trustFolders bool
		expected     []string
	}{
		{name: "Success: approve edits is Junie's default; folder trust is --trust-project; Brave Mode in the options gives way",
			level: agentprogram.PermissionLevelApproveEdits, trustFolders: true, options: []string{"--brave", "--verbose", "--", "--brave"},
			expected: []string{"--trust-project", "--verbose"}},
		{name: "Success: approve everything is Brave Mode; a chosen model replaces the options' one", level: agentprogram.PermissionLevelApproveEverything,
			options: []string{"--model=gpt", "--model", "x", "--verbose"}, model: "sonnet", task: "review",
			expected: []string{"--verbose", "--brave", "--model=sonnet", "--prompt=review"}},
		{name: "Success: folder trust off trusts nothing; a task that looks like an option stays the prompt", level: agentprogram.PermissionLevelApproveEdits, task: "--brave",
			expected: []string{"--prompt=--brave"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			folder := filepath.Join(t.TempDir(), "a1")

			additions, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
				AgentID: "a1", Token: "token-1", CajexProgram: "/opt/cajex", CajexHome: "/home/.cajex", AgentFilesFolder: folder,
				Options: tt.options, Model: tt.model, PermissionLevel: tt.level, Task: tt.task, TrustFolders: tt.trustFolders,
			})

			require.NoError(t, err)
			mcpFolder := filepath.Join(folder, "mcp")
			assert.Equal(t, append([]string{"--mcp-location=" + mcpFolder}, tt.expected...), additions.Arguments)
			content, err := os.ReadFile(filepath.Join(mcpFolder, "mcp.json")) // #nosec G304 -- the test's own file
			require.NoError(t, err)
			assert.JSONEq(t, `{"mcpServers":{"cajex-orchestrator":{"command":"/opt/cajex","args":["mcp"],
				"env":{"CAJEX_AGENT_TOKEN":"token-1","CAJEX_HOME":"/home/.cajex"}}}}`, string(content))
			info, err := os.Stat(filepath.Join(mcpFolder, "mcp.json"))
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
		})
	}
	t.Run("Fail: a launch file that cannot be written fails the launch", func(t *testing.T) {
		folder := filepath.Join(t.TempDir(), "a1")
		require.NoError(t, os.WriteFile(folder, []byte("a file, not a folder"), 0o600))

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
			AgentID: "a1", CajexProgram: "/opt/cajex", AgentFilesFolder: folder, PermissionLevel: agentprogram.PermissionLevelApproveEdits,
		})

		assert.Error(t, err)
	})
}
