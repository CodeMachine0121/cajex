package codex

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/filesystem"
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
			expected: []string{"-s", "read-only", "-a", "on-request", "-c", `approvals_reviewer="user"`}},
		{name: "Success: approve edits writes in the workspace without asking; a policy the options name gives way", level: agentprogram.PermissionLevelApproveEdits,
			options: []string{"-s", "danger-full-access", "--ask-for-approval=never", "--search"}, expected: []string{"--search", "-s", "workspace-write", "-a", "on-request", "-c", `approvals_reviewer="user"`}},
		{name: "Success: auto lets Codex approve for itself", level: agentprogram.PermissionLevelAuto, expected: []string{"--approve-for-me"}},
		{name: "Success: an approval bypass in the options never loosens the level", level: agentprogram.PermissionLevelAskEveryTime,
			options:  []string{"--yolo", "--full-auto", "--approve-for-me", "--dangerously-bypass-approvals-and-sandbox", "--not-so-yolo", "-sdanger-full-access", "--search"},
			expected: []string{"--search", "-s", "read-only", "-a", "on-request", "-c", `approvals_reviewer="user"`}},
		{name: "Success: an override or profile that sets the policy, and a bare -- in the options, give way", level: agentprogram.PermissionLevelAskEveryTime,
			options:  []string{"-c", `approval_policy="never"`, "-c", "sandbox_mode=danger-full-access", "--profile", "yolo", "-c", "model_reasoning_effort=high", "--", "--yolo"},
			expected: []string{"-c", "model_reasoning_effort=high", "-s", "read-only", "-a", "on-request", "-c", `approvals_reviewer="user"`}},
		{name: "Success: approve everything bypasses approvals", level: agentprogram.PermissionLevelApproveEverything,
			expected: []string{"--dangerously-bypass-approvals-and-sandbox"}},
		{
			name:  "Success: with folder trust the folder (links resolved) is trusted; a chosen model replaces the options' one",
			level: agentprogram.PermissionLevelAuto, trustFolders: true, options: []string{"-m", "o4", "--model=o3", "--search"}, model: "gpt-5.5", task: "review",
			expected: append(append([]string{}, trust...), "--search", "--approve-for-me", "-m", "gpt-5.5", "--", "review"),
		},
		{name: "Success: a task that looks like an option stays a message", level: agentprogram.PermissionLevelAuto, options: []string{"-m", "o4"}, task: "-c x=y",
			expected: []string{"-m", "o4", "--approve-for-me", "--", "-c x=y"}},
		{name: "Success: a server elsewhere gives way; staying off the shared one is Cajex's own option", level: agentprogram.PermissionLevelAuto,
			options:  []string{"--remote", "ws://127.0.0.1:4500", "--remote=unix:///s", "--remote-auth-token-env", "TOKEN", "--no-daemon", "--search"},
			expected: []string{"--search", "--approve-for-me"}},
		{name: "Success: who reviews, and a permission profile, give way to the level", level: agentprogram.PermissionLevelAskEveryTime,
			options:  []string{"-c", `approvals_reviewer="auto_review"`, "-c", `default_permissions=":danger-full-access"`, "--search"},
			expected: []string{"--search", "-s", "read-only", "-a", "on-request", "-c", `approvals_reviewer="user"`}},
		{name: "Success: resume/fork sub-commands and --last in the options give way", level: agentprogram.PermissionLevelAuto,
			options:  []string{"resume", "--last", "--search"},
			expected: []string{"--search", "--approve-for-me"}},
		{name: "Success: fork as first option word gives way", level: agentprogram.PermissionLevelAuto,
			options:  []string{"fork", "--search"},
			expected: []string{"--search", "--approve-for-me"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			additions, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
				AgentID: "a1", Token: "token-1", CajexProgram: `/opt/it's "cajex"`, WorkingDirectory: link, Options: tt.options,
				Model: tt.model, PermissionLevel: tt.level, Task: tt.task, TrustFolders: tt.trustFolders,
			})

			require.NoError(t, err)
			assert.Equal(t, append(append([]string{"--no-daemon"}, frame...), tt.expected...), additions.Arguments)
			assert.Empty(t, additions.ProgramSessionID, "fresh launch lets Codex choose its own session id")
			assert.Equal(t, map[string]string{"CODEX_THREAD_ID": ""}, additions.Environment, "clears any outer Codex thread id while token stays out of args")
			assert.NotContains(t, additions.Arguments, "token-1")
		})
	}
	t.Run("Success: resume places resume first, keeps framed options, appends session id and omits task", func(t *testing.T) {
		additions, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
			AgentID: "a1", Token: "token-1", CajexProgram: `/opt/it's "cajex"`, WorkingDirectory: link,
			Options: []string{"resume", "--last", "--search"}, Model: "gpt-5.5",
			PermissionLevel: agentprogram.PermissionLevelAuto, Task: "first task must not repeat",
			TrustFolders: true, ProgramSessionID: "0f8fad5b-d9cb-469f-a165-70867728950e", Resume: true,
		})

		require.NoError(t, err)
		expected := append([]string{"resume", "--no-daemon"}, frame...)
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
			folder := filepath.Join(shortFolder(t), "agents", "a1")
			additions, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
				CajexProgram: "/opt/cajex", WorkingDirectory: link, AgentFilesFolder: folder, PermissionLevel: agentprogram.PermissionLevelAuto,
				ProgramSessionID: "s1", Resume: resume, Wake: true, Options: []string{"--no-daemon"},
			})

			require.NoError(t, err)
			assert.Equal(t, []string{"/opt/cajex", "codex-host", "--socket", filepath.Join(folder, "codex.sock"),
				"-c", `sandbox_mode="workspace-write"`, "-c", `approval_policy="on-request"`, "-c", `approvals_reviewer="auto_review"`}, additions.Host)
			assert.NotContains(t, additions.Arguments, "--no-daemon", "it cannot stand beside the agent's own server")
			made, err := os.Stat(folder)
			require.NoError(t, err, "the host finds the folder for its socket and log")
			assert.Equal(t, os.FileMode(0o700), made.Mode().Perm())
		}
	})
	t.Run("Success: an agent's own server gets the agent's level, whatever the Developer's own configuration says", func(t *testing.T) {
		for level, expected := range map[agentprogram.PermissionLevel][]string{
			agentprogram.PermissionLevelAskEveryTime:      {`sandbox_mode="read-only"`, `approval_policy="on-request"`, `approvals_reviewer="user"`},
			agentprogram.PermissionLevelApproveEdits:      {`sandbox_mode="workspace-write"`, `approval_policy="on-request"`, `approvals_reviewer="user"`},
			agentprogram.PermissionLevelAuto:              {`sandbox_mode="workspace-write"`, `approval_policy="on-request"`, `approvals_reviewer="auto_review"`},
			agentprogram.PermissionLevelApproveEverything: {`sandbox_mode="danger-full-access"`, `approval_policy="never"`},
		} {
			additions, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
				CajexProgram: "/opt/cajex", AgentFilesFolder: shortFolder(t), PermissionLevel: level, Wake: true,
			})

			require.NoError(t, err)
			settings := slices.DeleteFunc(slices.Clone(additions.Host[4:]), func(word string) bool { return word == "-c" })
			assert.Equal(t, expected, settings, level)
			assert.Len(t, additions.Host, 4+2*len(expected))
		}
	})
	t.Run("Success: only the Developer can reach the socket, and it is gone once the agent has ended", func(t *testing.T) {
		files, agentFiles := filesystem.NewPrivateFileProxy(), filepath.Join(shortFolder(t), "agents")
		key, err := orchestrator.NewAgentTokenKeyDomain([]byte(strings.Repeat("k", 32)))
		require.NoError(t, err)
		preparer := orchestrator.NewAgentLaunchPreparer(key, files,
			map[agentprogram.AgentProgramKind]orchestrator.IAgentProgramProxy{agentprogram.AgentProgramCodex: NewAgentProgramProxy(files)},
			orchestrator.LaunchSettingsVo{ProgramPath: "/opt/cajex", AgentFilesDirectory: agentFiles, WakeAgents: true}, time.Now)
		coder := agent.LaunchDto{AgentID: "a1", Program: agentprogram.AgentProgramCodex, PermissionLevel: agentprogram.PermissionLevelAuto}

		additions, err := preparer.Prepare(context.Background(), coder)

		require.NoError(t, err)
		listener, err := net.Listen("unix", additions.Host[3])
		require.NoError(t, err)
		defer func() { _ = listener.Close() }()
		for _, folder := range []string{agentFiles, filepath.Dir(additions.Host[3])} {
			made, err := os.Stat(folder)
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0o700), made.Mode().Perm(), "nobody else gets as far as the socket")
		}
		require.NoError(t, preparer.Release(context.Background(), coder))
		assert.NoFileExists(t, additions.Host[3])
		assert.NoDirExists(t, filepath.Join(agentFiles, "a1"))
	})
	t.Run("Fail: a socket no system can listen on is refused by its place; an agent that is not woken needs neither it nor a folder", func(t *testing.T) {
		root := shortFolder(t)
		longest := filepath.Join(root, strings.Repeat("a", 103-len(root)-len("//codex.sock")))
		launch := orchestrator.ProgramLaunchDto{AgentFilesFolder: longest + "a", PermissionLevel: agentprogram.PermissionLevelAuto, Wake: true}

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), launch)
		launch.Wake = false
		additions, unwokenErr := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), launch)
		launch.Wake, launch.AgentFilesFolder = true, longest
		_, fittingErr := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), launch)

		assert.ErrorContains(t, err, longest+"a/codex.sock")
		require.NoError(t, unwokenErr)
		assert.Empty(t, additions.Host)
		assert.NoDirExists(t, longest+"a")
		assert.NoError(t, fittingErr)
	})
	t.Run("Fail: a files folder that cannot be made fails the launch", func(t *testing.T) {
		blocker := filepath.Join(shortFolder(t), "file")
		require.NoError(t, os.WriteFile(blocker, nil, 0o600))

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
			AgentFilesFolder: filepath.Join(blocker, "a1"), PermissionLevel: agentprogram.PermissionLevelAuto, Wake: true,
		})

		assert.ErrorContains(t, err, blocker)
	})
}

// shortFolder is a temporary folder whose place leaves room for a socket's.
func shortFolder(t *testing.T) string {
	t.Helper()
	folder, err := os.MkdirTemp("/tmp", "cajex")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(folder) })
	return folder
}
