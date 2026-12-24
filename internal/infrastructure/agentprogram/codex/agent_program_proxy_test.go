package codex

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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
		"-c", `mcp_servers.cajex-orchestrator.tool_timeout_sec=330`,
		"-c", `hooks.SessionStart=[{hooks=[{type="command",command="'/opt/it'\\''s \"cajex\"' agent report-session --hook codex"}]},{matcher="startup|resume|clear",hooks=[{type="command",command="'/opt/it'\\''s \"cajex\"' inbox --hook codex"}]}]`,
		"-c", `hooks.UserPromptSubmit=[{hooks=[{type="command",command="'/opt/it'\\''s \"cajex\"' inbox --hook codex"}]}]`,
		"-c", `hooks.Stop=[{hooks=[{type="command",command="'/opt/it'\\''s \"cajex\"' inbox --hook codex"}]}]`,
		"-c", `hooks.Interrupt=[{hooks=[{type="command",command="'/opt/it'\\''s \"cajex\"' inbox --hook codex",timeout=3}]}]`,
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
		{name: "Success: a server elsewhere gives way; staying off the shared one is kept", level: agentprogram.PermissionLevelAuto,
			options:  []string{"--remote", "ws://127.0.0.1:4500", "--remote=unix:///s", "--remote-auth-token-env", "TOKEN", "--no-daemon", "--search"},
			expected: []string{"--no-daemon", "--search", "--approve-for-me"}},
		{name: "Success: resume/fork sub-commands and --last in the options give way", level: agentprogram.PermissionLevelAuto,
			options:  []string{"resume", "--last", "--search"},
			expected: []string{"--search", "--approve-for-me"}},
		{name: "Success: fork as first option word gives way", level: agentprogram.PermissionLevelAuto,
			options:  []string{"fork", "--search"},
			expected: []string{"--search", "--approve-for-me"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			additions, err := NewAgentProgramProxy().Prepare(context.Background(), orchestrator.ProgramLaunchDto{
				AgentID: "a1", Token: "token-1", CajexProgram: `/opt/it's "cajex"`, WorkingDirectory: link, Options: tt.options,
				Model: tt.model, PermissionLevel: tt.level, Task: tt.task, TrustFolders: tt.trustFolders,
			})

			require.NoError(t, err)
			assert.Equal(t, append(append([]string{}, frame...), tt.expected...), additions.Arguments)
			assert.Empty(t, additions.ProgramSessionID, "fresh launch lets Codex choose its own session id")
			assert.Equal(t, map[string]string{"CODEX_THREAD_ID": ""}, additions.Environment, "clears any outer Codex thread id while token stays out of args")
			assert.NotContains(t, additions.Arguments, "token-1")
		})
	}
	t.Run("Success: resume places resume first, keeps framed options, appends session id and omits task", func(t *testing.T) {
		additions, err := NewAgentProgramProxy().Prepare(context.Background(), orchestrator.ProgramLaunchDto{
			AgentID: "a1", Token: "token-1", CajexProgram: `/opt/it's "cajex"`, WorkingDirectory: link,
			Options: []string{"resume", "--last", "--search"}, Model: "gpt-5.5",
			PermissionLevel: agentprogram.PermissionLevelAuto, Task: "first task must not repeat",
			TrustFolders: true, ProgramSessionID: "0f8fad5b-d9cb-469f-a165-70867728950e", Resume: true,
		})

		require.NoError(t, err)
		expected := append([]string{"resume"}, frame...)
		expected = append(expected, trust...)
		expected = append(expected, "--search", "--approve-for-me", "-m", "gpt-5.5", "0f8fad5b-d9cb-469f-a165-70867728950e")
		assert.Equal(t, expected, additions.Arguments)
		assert.Equal(t, map[string]string{"CODEX_THREAD_ID": ""}, additions.Environment)
		assert.Equal(t, "0f8fad5b-d9cb-469f-a165-70867728950e", additions.ProgramSessionID)
		assert.NotContains(t, additions.Arguments, "--")
		assert.NotContains(t, additions.Arguments, "first task must not repeat")
	})
	t.Run("Success: an agent that can be woken runs below a host, fresh and resumed", func(t *testing.T) {
		for _, resume := range []bool{false, true} {
			additions, err := NewAgentProgramProxy().Prepare(context.Background(), orchestrator.ProgramLaunchDto{
				CajexProgram: "/opt/cajex", WorkingDirectory: link, AgentFilesFolder: "/home/.cajex/agents/a1", PermissionLevel: agentprogram.PermissionLevelAuto,
				ProgramSessionID: "s1", Resume: resume, Wake: true, Options: []string{"--no-daemon"},
			})

			require.NoError(t, err)
			assert.Equal(t, []string{"/opt/cajex", "codex-host", "--socket", "/home/.cajex/agents/a1/codex.sock"}, additions.Host)
			assert.NotContains(t, additions.Arguments, "--no-daemon", "it cannot stand beside the agent's own server")
		}
	})
	t.Run("Fail: a socket no system can listen on is refused by its place; an agent that is not woken needs none", func(t *testing.T) {
		launch := orchestrator.ProgramLaunchDto{AgentFilesFolder: "/" + strings.Repeat("a", 92), PermissionLevel: agentprogram.PermissionLevelAuto, Wake: true}

		_, err := NewAgentProgramProxy().Prepare(context.Background(), launch)
		launch.Wake = false
		additions, unwokenErr := NewAgentProgramProxy().Prepare(context.Background(), launch)
		launch.Wake, launch.AgentFilesFolder = true, "/"+strings.Repeat("a", 91)
		_, fittingErr := NewAgentProgramProxy().Prepare(context.Background(), launch)

		assert.ErrorContains(t, err, "/"+strings.Repeat("a", 92)+"/codex.sock")
		require.NoError(t, unwokenErr)
		assert.Empty(t, additions.Host)
		assert.NoError(t, fittingErr)
	})
}
