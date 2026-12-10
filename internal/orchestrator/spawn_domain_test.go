package orchestrator

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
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
			settings, err := NewSpawnSettingsDomain(SpawnSettingsSourcesDto{
				ChosenProgram: tt.chosenProgram, EnvironmentProgram: tt.environmentProgram,
				ChosenArguments: tt.chosenArguments, EnvironmentArguments: tt.environmentArguments,
			})

			require.NoError(t, err)
			assert.Equal(t, tt.expectedProgram, settings.Program())
			assert.Equal(t, tt.expectedArguments, settings.Arguments())
			assert.Empty(t, settings.AllowedModels(), "no model may be chosen by default")
		})
	}

	t.Run("options a shell could not split are refused", func(t *testing.T) {
		_, err := NewSpawnSettingsDomain(SpawnSettingsSourcesDto{ChosenArguments: `--model "opus`})

		assert.ErrorIs(t, err, shellwords.ErrUnclosedQuote)
	})

	t.Run("a caller cannot change the settings through the options it was given", func(t *testing.T) {
		settings := mustSpawnSettings(t, SpawnSettingsSourcesDto{ChosenArguments: "--a"})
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
		{name: "Success: a new worktree at a place on a branch", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Place: " frontend ", Branch: " feature/login "}, expectedWorkspace: AgentWorkspaceNewWorktree},
		{name: "Fail: a place for the project folder", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "project_folder", Place: "frontend"}, expectedError: ErrPlaceUnexpected},
		{name: "Fail: a place for a shared worktree", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "shared_worktree", ShareWithAgentID: "h1", Place: "frontend"}, expectedError: ErrPlaceUnexpected},
		{name: "Fail: a branch for the project folder", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "project_folder", Branch: "feature/login"}, expectedError: ErrBranchUnexpected},
		{name: "Fail: a branch for a shared worktree", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "shared_worktree", ShareWithAgentID: "h1", Branch: "feature/login"}, expectedError: ErrBranchUnexpected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := NewSpawnPlanDomain(tt.dto, root, mustSpawnSettings(t, SpawnSettingsSourcesDto{}))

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
			plan, err := NewSpawnPlanDomain(SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", BaseBranch: tt.requested}, AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"}, mustSpawnSettings(t, SpawnSettingsSourcesDto{}))
			require.NoError(t, err)

			assert.Equal(t, tt.expected, plan.BaseBranch(tt.callerBranch))
		})
	}
}

func TestSpawnPlanDomain_WorktreeRequest(t *testing.T) {
	located := project.ProjectPlaceDto{ProjectID: "p1", ProjectName: "workspace", RepositoryFolder: "/w/frontend", RepositoryPlace: "frontend", SubFolder: "src"}
	tests := []struct {
		name         string
		dto          SpawnAgentDto
		callerBranch string
		expected     worktree.CreateWorktreeDto
	}{
		{
			name: "the worktree of the located repository on the named branch", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Place: "frontend/src", Branch: "feature/login"},
			callerBranch: "develop",
			expected: worktree.CreateWorktreeDto{
				ProjectID: "p1", ProjectName: "workspace", RepositoryPath: "/w/frontend", RepositoryPlace: "frontend", OwnerName: "W",
				Branch: "feature/login", BaseBranch: "develop",
			},
		},
		{
			name: "no branch named leaves it to be made up, a named base wins", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", BaseBranch: "main"},
			callerBranch: "develop",
			expected: worktree.CreateWorktreeDto{
				ProjectID: "p1", ProjectName: "workspace", RepositoryPath: "/w/frontend", RepositoryPlace: "frontend", OwnerName: "W", BaseBranch: "main",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := NewSpawnPlanDomain(tt.dto, AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"}, mustSpawnSettings(t, SpawnSettingsSourcesDto{}))
			require.NoError(t, err)

			assert.Equal(t, tt.expected, plan.WorktreeRequest(located, tt.callerBranch))
			assert.Equal(t, strings.TrimSpace(tt.dto.Place), plan.Place())
		})
	}
}

func TestSpawnPlanDomain_AgentRequest(t *testing.T) {
	settings := mustSpawnSettings(t, SpawnSettingsSourcesDto{ChosenProgram: "/tmp/fake-agent", ChosenArguments: "--permission-mode acceptEdits", ChosenModels: "opus,sonnet"})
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
			plan, err := NewSpawnPlanDomain(SpawnAgentDto{Name: "Worker Auth", Role: "coder", TaskPrompt: "add login"}, tt.caller, settings)
			require.NoError(t, err)

			request := plan.AgentRequest("/repo/.worktrees/wt-1")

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
			settings := mustSpawnSettings(t, SpawnSettingsSourcesDto{ChosenArguments: tt.spawnArguments})
			plan, err := NewSpawnPlanDomain(SpawnAgentDto{Name: "Worker", Role: "coder", TaskPrompt: tt.task}, AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"}, settings)
			require.NoError(t, err)

			request := plan.AgentRequest("/w")

			assert.Equal(t, tt.expectedArguments, request.Arguments)
		})
	}
}

func TestNewSpawnSettingsDomain_AllowedModels(t *testing.T) {
	tests := []struct {
		name              string
		sources           SpawnSettingsSourcesDto
		expectedModels    []string
		expectedErrorText string
	}{
		{name: "Success: a comma-separated list, trimmed, empty entries dropped", sources: SpawnSettingsSourcesDto{ChosenModels: " opus , ,sonnet "}, expectedModels: []string{"opus", "sonnet"}},
		{name: "Success: the environment is used when nothing is chosen", sources: SpawnSettingsSourcesDto{EnvironmentModels: "haiku"}, expectedModels: []string{"haiku"}},
		{name: "Success: chosen wins over the environment", sources: SpawnSettingsSourcesDto{ChosenModels: "opus", EnvironmentModels: "haiku"}, expectedModels: []string{"opus"}},
		{name: "Success: none by default", sources: SpawnSettingsSourcesDto{}, expectedModels: []string{}},
		{name: "Fail: a model starting with a dash", sources: SpawnSettingsSourcesDto{ChosenModels: "opus,--dangerous"}, expectedErrorText: `allowed model "--dangerous" is not a model name`},
		{name: "Fail: a model with a blank inside", sources: SpawnSettingsSourcesDto{ChosenModels: "opus 4"}, expectedErrorText: `allowed model "opus 4" is not a model name`},
		{name: "Fail: a model holding an equals sign", sources: SpawnSettingsSourcesDto{EnvironmentModels: "a=b"}, expectedErrorText: `allowed model "a=b" is not a model name`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings, err := NewSpawnSettingsDomain(tt.sources)

			if tt.expectedErrorText != "" {
				assert.EqualError(t, err, tt.expectedErrorText)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedModels, settings.AllowedModels())
		})
	}
}

func TestSpawnSettingsDomain_ArgumentsFor(t *testing.T) {
	tests := []struct {
		name              string
		sources           SpawnSettingsSourcesDto
		model             string
		expectedArguments []string
		expectedErrorText string
	}{
		{
			name: "Success: an allowed model is added after the Developer's options", sources: SpawnSettingsSourcesDto{ChosenArguments: "--permission-mode acceptEdits", ChosenModels: "opus,sonnet"},
			model: "sonnet", expectedArguments: []string{"--permission-mode", "acceptEdits", "--model", "sonnet"},
		},
		{
			name: "Success: the chosen model replaces the model the options name", sources: SpawnSettingsSourcesDto{ChosenArguments: "--model sonnet --permission-mode acceptEdits", ChosenModels: "opus"},
			model: "opus", expectedArguments: []string{"--permission-mode", "acceptEdits", "--model", "opus"},
		},
		{
			name: "Success: a model named with an equals sign is replaced too", sources: SpawnSettingsSourcesDto{ChosenArguments: "--model=sonnet --verbose", ChosenModels: "opus"},
			model: "opus", expectedArguments: []string{"--verbose", "--model", "opus"},
		},
		{
			name: "Success: no model leaves the options unchanged, none allowed", sources: SpawnSettingsSourcesDto{ChosenArguments: "--model sonnet"},
			expectedArguments: []string{"--model", "sonnet"},
		},
		{
			name: "Success: no model leaves the options unchanged, some allowed", sources: SpawnSettingsSourcesDto{ChosenArguments: "--model sonnet", ChosenModels: "opus"},
			expectedArguments: []string{"--model", "sonnet"},
		},
		{
			name: "Fail: a model not on the list names the allowed ones", sources: SpawnSettingsSourcesDto{ChosenModels: "opus,sonnet"},
			model: "haiku", expectedErrorText: "model not allowed: allowed: opus, sonnet",
		},
		{
			name: "Fail: no model may be chosen when none is allowed", sources: SpawnSettingsSourcesDto{},
			model: "sonnet", expectedErrorText: "model not allowed: no model may be chosen",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := mustSpawnSettings(t, tt.sources)

			arguments, err := settings.ArgumentsFor(tt.model)

			if tt.expectedErrorText != "" {
				assert.ErrorIs(t, err, ErrModelNotAllowed)
				assert.EqualError(t, err, tt.expectedErrorText)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedArguments, arguments)
		})
	}

	t.Run("a chosen model never changes the options of the next spawn", func(t *testing.T) {
		settings := mustSpawnSettings(t, SpawnSettingsSourcesDto{ChosenArguments: "--model sonnet", ChosenModels: "opus"})
		_, err := settings.ArgumentsFor("opus")
		require.NoError(t, err)

		next, err := settings.ArgumentsFor("")

		require.NoError(t, err)
		assert.Equal(t, []string{"--model", "sonnet"}, next)
	})
}

func TestSpawnPlanDomain_Model(t *testing.T) {
	settings := mustSpawnSettings(t, SpawnSettingsSourcesDto{ChosenProgram: "claude", ChosenArguments: "--model sonnet --permission-mode acceptEdits", ChosenModels: "opus"})
	caller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"}
	tests := []struct {
		name              string
		model             string
		expectedArguments []string
		expectedModel     string
		expectedError     error
	}{
		{name: "Success: blanks around the model are ignored, the model is named once, the task comes last", model: " opus ",
			expectedArguments: []string{"--permission-mode", "acceptEdits", "--model", "opus", "--", "review it"}, expectedModel: "opus"},
		{name: "Success: no model keeps the spawn options", expectedArguments: []string{"--model", "sonnet", "--permission-mode", "acceptEdits", "--", "review it"}},
		{name: "Fail: a model not allowed is refused", model: "haiku", expectedError: ErrModelNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := NewSpawnPlanDomain(SpawnAgentDto{Name: "Reviewer", Role: "reviewer", TaskPrompt: "review it", Model: tt.model}, caller, settings)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			request := plan.AgentRequest("/w")
			assert.Equal(t, "claude", request.Command)
			assert.Equal(t, tt.expectedArguments, request.Arguments)
			assert.Equal(t, tt.expectedModel, request.Model)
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

// mustSpawnSettings is NewSpawnSettingsDomain for settings known to be valid.
func mustSpawnSettings(t *testing.T, sources SpawnSettingsSourcesDto) SpawnSettingsDomain {
	t.Helper()
	settings, err := NewSpawnSettingsDomain(sources)
	require.NoError(t, err)
	return settings
}
