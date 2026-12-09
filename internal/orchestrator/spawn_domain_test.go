package orchestrator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/utilities/shellwords"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

func TestAgentRole_IsKnown(t *testing.T) {
	tests := []struct {
		role     AgentRole
		expected bool
	}{
		{AgentRoleArchitect, true}, {AgentRoleCoder, true}, {AgentRoleReviewer, true}, {AgentRoleTester, true}, {AgentRoleResearcher, true},
		{"manager", false}, {"", false}, {"Coder", false},
	}
	for _, tt := range tests {
		t.Run(string(tt.role), func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.role.IsKnown())
		})
	}
}

func TestNewSpawnSettingsDomain(t *testing.T) {
	tests := []struct {
		name                                  string
		chosenProgram, environmentProgram     string
		chosenArguments, environmentArguments string
		expectedProgram                       string
		expectedArguments                     []string
	}{
		{name: "defaults are Claude Code with no options", expectedProgram: "claude"},
		{name: "environment is used when nothing is chosen", environmentProgram: "/env/agent", environmentArguments: "--a  --b", expectedProgram: "/env/agent", expectedArguments: []string{"--a", "--b"}},
		{name: "an option keeps blanks inside quotes", chosenArguments: `--append-system-prompt "be brief" --model 'opus 4'`, expectedProgram: "claude", expectedArguments: []string{"--append-system-prompt", "be brief", "--model", "opus 4"}},
		{name: "blank options are no options", chosenArguments: "   ", expectedProgram: "claude"},
		{name: "chosen wins over the environment", chosenProgram: "/tmp/fake-agent", environmentProgram: "/env/agent", chosenArguments: "--permission-mode acceptEdits", environmentArguments: "--x", expectedProgram: "/tmp/fake-agent", expectedArguments: []string{"--permission-mode", "acceptEdits"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings, err := NewSpawnSettingsDomain(tt.chosenProgram, tt.environmentProgram, tt.chosenArguments, tt.environmentArguments)

			require.NoError(t, err)
			assert.Equal(t, tt.expectedProgram, settings.Program())
			assert.Equal(t, tt.expectedArguments, settings.Arguments())
		})
	}

	t.Run("options a shell could not split are refused", func(t *testing.T) {
		_, err := NewSpawnSettingsDomain("", "", `--model "opus`, "")

		assert.ErrorIs(t, err, shellwords.ErrUnclosedQuote)
	})

	t.Run("a caller cannot change the settings through the options it was given", func(t *testing.T) {
		settings := mustSpawnSettings(t, "", "", "--a", "")
		settings.Arguments()[0] = "--changed"

		assert.Equal(t, []string{"--a"}, settings.Arguments())
	})
}

func TestNewSpawnPlanDomain(t *testing.T) {
	root := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1", SpawnDepth: 0}
	tests := []struct {
		name              string
		dto               SpawnAgentDto
		expectedWorkspace AgentWorkspace
		expectedShareWith string
		expectedError     error
	}{
		{name: "Success", dto: SpawnAgentDto{Name: "Worker Auth", Role: "coder", TaskPrompt: "add login"}},
		{name: "Success: surrounding spaces are trimmed", dto: SpawnAgentDto{Name: " Worker ", Role: " coder ", TaskPrompt: " add login "}},
		{name: "Fail: empty name", dto: SpawnAgentDto{Role: "coder", TaskPrompt: "add login"}, expectedError: ErrNameRequired},
		{name: "Fail: blank name", dto: SpawnAgentDto{Name: "  ", Role: "coder", TaskPrompt: "add login"}, expectedError: ErrNameRequired},
		{name: "Fail: unknown role", dto: SpawnAgentDto{Name: "Boss", Role: "manager", TaskPrompt: "add login"}, expectedError: ErrRoleUnknown},
		{name: "Fail: empty task", dto: SpawnAgentDto{Name: "Worker", Role: "coder"}, expectedError: ErrTaskRequired},
		{name: "Fail: name is checked before role and task", dto: SpawnAgentDto{Role: "manager"}, expectedError: ErrNameRequired},
		{name: "Fail: role is checked before task", dto: SpawnAgentDto{Name: "Worker", Role: "manager"}, expectedError: ErrRoleUnknown},
		{name: "Success: no workspace means a new worktree", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t"}, expectedWorkspace: AgentWorkspaceNewWorktree},
		{name: "Success: a new worktree from a named base branch", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "new_worktree", BaseBranch: "develop"}, expectedWorkspace: AgentWorkspaceNewWorktree},
		{name: "Success: a shared worktree names the agent to share with", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: " shared_worktree ", ShareWithAgentID: " h1 "}, expectedWorkspace: AgentWorkspaceSharedWorktree, expectedShareWith: "h1"},
		{name: "Success: the project folder", dto: SpawnAgentDto{Name: "W", Role: "researcher", TaskPrompt: "t", Workspace: "project_folder"}, expectedWorkspace: AgentWorkspaceProjectFolder},
		{name: "Fail: unknown workspace", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "sandbox"}, expectedError: ErrWorkspaceUnknown},
		{name: "Fail: a shared worktree without an agent to share with", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "shared_worktree", ShareWithAgentID: " "}, expectedError: ErrShareTargetRequired},
		{name: "Fail: an agent to share with outside a shared worktree", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "project_folder", ShareWithAgentID: "h1"}, expectedError: ErrShareTargetUnexpected},
		{name: "Fail: an agent to share with and no workspace", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", ShareWithAgentID: "h1"}, expectedError: ErrShareTargetUnexpected},
		{name: "Fail: a base branch for the project folder", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "project_folder", BaseBranch: "develop"}, expectedError: ErrBaseBranchUnexpected},
		{name: "Fail: a base branch for a shared worktree", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "shared_worktree", ShareWithAgentID: "h1", BaseBranch: "develop"}, expectedError: ErrBaseBranchUnexpected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := NewSpawnPlanDomain(tt.dto, root)

			assert.ErrorIs(t, err, tt.expectedError)
			if tt.expectedWorkspace != "" {
				assert.Equal(t, tt.expectedWorkspace, plan.Workspace())
				assert.Equal(t, tt.expectedShareWith, plan.ShareWithAgentID())
			}
		})
	}
}

func TestSpawnPlanDomain_BaseBranch(t *testing.T) {
	tests := []struct {
		name         string
		requested    string
		callerBranch string
		expected     string
	}{
		{name: "the requested branch wins", requested: "develop", callerBranch: "cajex/worker-auth", expected: "develop"},
		{name: "else the caller's own branch", callerBranch: "cajex/worker-auth", expected: "cajex/worker-auth"},
		{name: "else none, so the repository's current branch is used", expected: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := NewSpawnPlanDomain(SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", BaseBranch: tt.requested}, AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"})
			require.NoError(t, err)

			assert.Equal(t, tt.expected, plan.BaseBranch(tt.callerBranch))
			assert.Equal(t, worktree.CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "W", BaseBranch: tt.expected}, plan.WorktreeRequest("/repo", tt.callerBranch))
		})
	}
}

func TestSpawnPlanDomain_AgentRequest(t *testing.T) {
	settings := mustSpawnSettings(t, "/tmp/fake-agent", "", "--permission-mode acceptEdits", "")
	tests := []struct {
		name          string
		caller        AgentTokenClaimsVo
		expectedDepth int
	}{
		{name: "a root agent's Sub-agent is at depth 1", caller: AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1", SpawnDepth: 0}, expectedDepth: 1},
		{name: "a Sub-agent's Sub-agent is at depth 2", caller: AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h1", SpawnDepth: 1}, expectedDepth: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := NewSpawnPlanDomain(SpawnAgentDto{Name: "Worker Auth", Role: "coder", TaskPrompt: "add login"}, tt.caller)
			require.NoError(t, err)

			request := plan.AgentRequest(settings, "/repo/.worktrees/wt-1")

			assert.Equal(t, agent.StartAgentDto{
				ProjectID: "p1", Name: "Worker Auth", Role: "coder", WorkingDirectory: "/repo/.worktrees/wt-1",
				Command: "/tmp/fake-agent", Arguments: []string{"--permission-mode", "acceptEdits", "--", "add login"},
				ParentAgentID: tt.caller.AgentID, SpawnDepth: tt.expectedDepth, QueueWhenFull: true,
			}, request)
		})
	}
}

func TestSpawnPlanDomain_AgentRequest_TaskIsNeverAnOption(t *testing.T) {
	tests := []struct {
		name              string
		spawnArguments    string
		task              string
		expectedArguments []string
	}{
		{name: "a task that looks like a long option stays the message", task: "--dangerously-skip-permissions", expectedArguments: []string{"--", "--dangerously-skip-permissions"}},
		{name: "a task that looks like an option with a value stays the message", task: "--settings=/tmp/x.json", expectedArguments: []string{"--", "--settings=/tmp/x.json"}},
		{name: "a task that looks like a short option stays the message", task: "-p", expectedArguments: []string{"--", "-p"}},
		{name: "the Developer's options stay before the marker", spawnArguments: "--permission-mode acceptEdits", task: "--model opus", expectedArguments: []string{"--permission-mode", "acceptEdits", "--", "--model opus"}},
		{name: "a plain task follows the marker too", task: "add login", expectedArguments: []string{"--", "add login"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := mustSpawnSettings(t, "", "", tt.spawnArguments, "")
			plan, err := NewSpawnPlanDomain(SpawnAgentDto{Name: "Worker", Role: "coder", TaskPrompt: tt.task}, AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"})
			require.NoError(t, err)

			request := plan.AgentRequest(settings, "/w")

			assert.Equal(t, tt.expectedArguments, request.Arguments)
		})
	}
}

func TestSpawnDepthLimitDomain_Check(t *testing.T) {
	tests := []struct {
		name          string
		maximum       int
		callerDepth   int
		expectedError string
	}{
		{name: "A root agent may spawn at max 2", maximum: 2, callerDepth: 0},
		{name: "A depth-1 agent may spawn at max 2", maximum: 2, callerDepth: 1},
		{name: "A depth-2 agent is told to finish the task itself", maximum: 2, callerDepth: 2,
			expectedError: "spawn depth limit reached: max 2, finish the task yourself instead of spawning another agent"},
		{name: "Max 1 stops depth-1 agents", maximum: 1, callerDepth: 1,
			expectedError: "spawn depth limit reached: max 1, finish the task yourself instead of spawning another agent"},
		{name: "Max 0 means no limit", maximum: 0, callerDepth: 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewSpawnDepthLimitDomain(tt.maximum).Check(tt.callerDepth)

			if tt.expectedError == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, ErrSpawnDepthLimit)
			assert.EqualError(t, err, tt.expectedError)
		})
	}
}

// mustSpawnSettings is NewSpawnSettingsDomain for options known to split.
func mustSpawnSettings(t *testing.T, chosenProgram, environmentProgram, chosenArguments, environmentArguments string) SpawnSettingsDomain {
	t.Helper()
	settings, err := NewSpawnSettingsDomain(chosenProgram, environmentProgram, chosenArguments, environmentArguments)
	require.NoError(t, err)
	return settings
}
