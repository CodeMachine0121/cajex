package orchestrator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

func TestNewSpawnPlanDomain(t *testing.T) {
	root := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1", SpawnDepth: 0}
	tests := []struct {
		name              string
		dto               SpawnAgentDto
		expectedWorkspace AgentWorkspace
		expectedShareWith string
		expectedError     error
	}{
		{name: "Success: no workspace means a new worktree", dto: SpawnAgentDto{Name: " W ", Role: " coder ", TaskPrompt: " t "}, expectedWorkspace: AgentWorkspaceNewWorktree},
		{name: "Success: a new worktree at a place on a branch from a base", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Place: " frontend ", Branch: " feature/login ", BaseBranch: "develop"}, expectedWorkspace: AgentWorkspaceNewWorktree},
		{name: "Success: a shared worktree names the agent to share with", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: " shared_worktree ", ShareWithAgentID: " h1 "}, expectedWorkspace: AgentWorkspaceSharedWorktree, expectedShareWith: "h1"},
		{name: "Success: the project folder", dto: SpawnAgentDto{Name: "W", Role: "researcher", TaskPrompt: "t", Workspace: "project_folder"}, expectedWorkspace: AgentWorkspaceProjectFolder},
		{name: "Fail: unknown workspace", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "sandbox"}, expectedError: ErrWorkspaceUnknown},
		{name: "Fail: a shared worktree without an agent to share with", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "shared_worktree", ShareWithAgentID: " "}, expectedError: ErrShareTargetRequired},
		{name: "Fail: an agent to share with outside a shared worktree", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", ShareWithAgentID: "h1"}, expectedError: ErrShareTargetUnexpected},
		{name: "Fail: a base branch outside a new worktree", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "project_folder", BaseBranch: "develop"}, expectedError: ErrBaseBranchUnexpected},
		{name: "Fail: a place outside a new worktree", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "shared_worktree", ShareWithAgentID: "h1", Place: "frontend"}, expectedError: ErrPlaceUnexpected},
		{name: "Fail: a branch outside a new worktree", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "project_folder", Branch: "feature/login"}, expectedError: ErrBranchUnexpected},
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

func TestSpawnDepthLimitDomain_CheckDepth(t *testing.T) {
	tests := []struct {
		name          string
		maximum       int
		callerDepth   int
		expectedError string
	}{
		{name: "Max 1 stops depth-1 agents", maximum: 1, callerDepth: 1,
			expectedError: "spawn depth limit reached: max 1, finish the task yourself instead of spawning another agent"},
		{name: "Max 0 means no limit", maximum: 0, callerDepth: 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewSpawnDepthLimitDomain(tt.maximum).CheckDepth(tt.callerDepth)

			if tt.expectedError == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, ErrSpawnDepthLimit)
			assert.EqualError(t, err, tt.expectedError)
		})
	}
}

func TestNewSpawnPlanDomain_Board(t *testing.T) {
	claims := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "lead", SpawnDepth: 0}
	tests := []struct {
		name          string
		board         string
		expectedBoard string
		expectedError error
	}{
		{name: "Success: board name is trimmed and passed through", board: "  boards ", expectedBoard: "boards"},
		{name: "Success: blank board means inherit", board: "   ", expectedBoard: ""},
		{name: "Fail: slash in board name", board: "a/b", expectedError: agent.ErrBoardNameNotAFolderName},
		{name: "Fail: double dot board name", board: "..", expectedError: agent.ErrBoardNameNotAFolderName},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := NewSpawnPlanDomain(SpawnAgentDto{
				Name: "worker", Role: "coder", TaskPrompt: "build", Workspace: "project_folder", Board: tt.board,
			}, claims)
			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedBoard, plan.AgentRequest("/repo", agentprogram.ProgramLaunchVo{}).Board)
		})
	}
}
