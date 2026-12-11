package codex

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

func TestAgentProgramProxy_Prepare(t *testing.T) {
	work, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	link := filepath.Join(t.TempDir(), "work-link")
	require.NoError(t, os.Symlink(work, link))
	frame := []string{
		"-c", `mcp_servers.cajex-orchestrator.command="/opt/it's \"cajex\""`,
		"-c", `mcp_servers.cajex-orchestrator.args=["mcp"]`,
		"-c", `mcp_servers.cajex-orchestrator.env_vars=["CAJEX_AGENT_TOKEN","CAJEX_HOME"]`,
		"-c", `hooks.UserPromptSubmit=[{hooks=[{type="command",command="'/opt/it'\\''s \"cajex\"' inbox --hook codex"}]}]`,
		"-c", `hooks.Stop=[{hooks=[{type="command",command="'/opt/it'\\''s \"cajex\"' inbox --hook codex"}]}]`,
		"--dangerously-bypass-hook-trust",
	}
	trust := []string{"-c", `projects={"` + work + `"={trust_level="trusted"}}`}
	tests := []struct {
		name         string
		level        agentprogram.PermissionLevel
		options      []string
		model        string
		task         string
		trustFolders bool
		expected     []string
	}{
		{name: "Success: ask every time reads freely and asks before anything else", level: agentprogram.PermissionLevelAskEveryTime,
			expected: []string{"-s", "read-only", "-a", "on-request"}},
		{name: "Success: approve edits writes in the workspace without asking; a policy the options name gives way", level: agentprogram.PermissionLevelApproveEdits,
			options: []string{"-s", "danger-full-access", "--ask-for-approval=never", "--search"}, expected: []string{"--search", "-s", "workspace-write", "-a", "on-request"}},
		{name: "Success: auto lets Codex approve for itself", level: agentprogram.PermissionLevelAuto, expected: []string{"--approve-for-me"}},
		{name: "Success: an approval bypass in the options never loosens the level", level: agentprogram.PermissionLevelAskEveryTime,
			options:  []string{"--yolo", "--full-auto", "--approve-for-me", "--dangerously-bypass-approvals-and-sandbox", "--not-so-yolo", "-sdanger-full-access", "--search"},
			expected: []string{"--search", "-s", "read-only", "-a", "on-request"}},
		{name: "Success: an override or profile that sets the policy, and a bare -- in the options, give way", level: agentprogram.PermissionLevelAskEveryTime,
			options:  []string{"-c", `approval_policy="never"`, "-c", "sandbox_mode=danger-full-access", "--profile", "yolo", "-c", "model_reasoning_effort=high", "--", "--yolo"},
			expected: []string{"-c", "model_reasoning_effort=high", "-s", "read-only", "-a", "on-request"}},
		{name: "Success: approve everything bypasses approvals", level: agentprogram.PermissionLevelApproveEverything,
			expected: []string{"--dangerously-bypass-approvals-and-sandbox"}},
		{
			name:  "Success: with folder trust the folder (links resolved) is trusted; a chosen model replaces the options' one",
			level: agentprogram.PermissionLevelAuto, trustFolders: true, options: []string{"-m", "o4", "--model=o3", "--search"}, model: "gpt-5.5", task: "review",
			expected: append(append([]string{}, trust...), "--search", "--approve-for-me", "-m", "gpt-5.5", "--", "review"),
		},
		{name: "Success: a task that looks like an option stays a message", level: agentprogram.PermissionLevelAuto, options: []string{"-m", "o4"}, task: "-c x=y",
			expected: []string{"-m", "o4", "--approve-for-me", "--", "-c x=y"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			additions, err := NewAgentProgramProxy().Prepare(context.Background(), orchestrator.ProgramLaunchDto{
				AgentID: "a1", Token: "token-1", CajexProgram: `/opt/it's "cajex"`, WorkingDirectory: link, Options: tt.options,
				Model: tt.model, PermissionLevel: tt.level, Task: tt.task, TrustFolders: tt.trustFolders,
			})

			require.NoError(t, err)
			assert.Equal(t, append(append([]string{}, frame...), tt.expected...), additions.Arguments)
			assert.Empty(t, additions.Environment, "the token reaches the bridge from the environment only")
			assert.NotContains(t, additions.Arguments, "token-1")
		})
	}
}
