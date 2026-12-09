package authorization

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

var (
	errStore     = errors.New("store is down")
	developer    = CallerVo{Kind: CallerKindDeveloper, Source: CallerSourceDeveloper}
	rootAgent    = CallerVo{Kind: CallerKindAgent, AgentID: "r", Source: CallerSourceAgentWork}
	agentNobody  = CallerVo{Kind: CallerKindAgent, Source: CallerSourceDaemonHelper}
	shopAgents   = []AgentNodeVo{{AgentID: "r", ProjectID: "shop"}, {AgentID: "h", ParentAgentID: "r", ProjectID: "shop"}, {AgentID: "s", ProjectID: "shop"}}
	childFolder  = "/repo/.worktrees/wt-h"
	cutForChild  = CutWorktreeVo{AgentID: "h", CheckoutPath: childFolder}
	cutForSister = CutWorktreeVo{AgentID: "s", CheckoutPath: "/repo/.worktrees/wt-s"}
)

func TestReachUseCase_RequireAgent(t *testing.T) {
	tests := []struct {
		name          string
		caller        CallerVo
		target        string
		mockSetup     func(tree *MockAgentTreeReader)
		expectedError error
	}{
		{name: "Success: the Developer reaches any agent without a lookup", caller: developer, target: "anyone", mockSetup: func(*MockAgentTreeReader) {}},
		{
			name: "Success: an agent reaches its Sub-agent", caller: rootAgent, target: "h",
			mockSetup: func(tree *MockAgentTreeReader) {
				tree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)
			},
		},
		{
			name: "Success: an agent reaches itself", caller: rootAgent, target: "r",
			mockSetup: func(tree *MockAgentTreeReader) {
				tree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)
			},
		},
		{
			name: "Fail: an agent does not reach an agent outside its subtree", caller: rootAgent, target: "s",
			mockSetup: func(tree *MockAgentTreeReader) {
				tree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)
			},
			expectedError: ErrOutsideReach,
		},
		{
			name: "Fail: an unknown agent reads like any agent outside the subtree", caller: rootAgent, target: "ghost",
			mockSetup: func(tree *MockAgentTreeReader) {
				tree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)
			},
			expectedError: ErrOutsideReach,
		},
		{name: "Fail: a call that belongs to no agent reaches nothing", caller: agentNobody, target: "h", mockSetup: func(*MockAgentTreeReader) {}, expectedError: ErrDeveloperOnly},
		{
			name: "Fail: a tree that cannot be read is reported, never allowed", caller: rootAgent, target: "h",
			mockSetup:     func(tree *MockAgentTreeReader) { tree.On("ProjectAgentsOf", mock.Anything, "r").Return(nil, errStore) },
			expectedError: errStore,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree, cuts := new(MockAgentTreeReader), new(MockWorktreeCutReader)
			tt.mockSetup(tree)

			err := NewReachUseCase(tree, cuts, new(MockMergeTargetReader)).RequireAgent(context.Background(), tt.caller, tt.target)

			assert.ErrorIs(t, err, tt.expectedError)
			tree.AssertExpectations(t)
			cuts.AssertExpectations(t)
		})
	}
}

func TestReachUseCase_RequireWorktree(t *testing.T) {
	treeOfRoot := func(tree *MockAgentTreeReader) {
		tree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)
	}
	tests := []struct {
		name          string
		caller        CallerVo
		mockSetup     func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader)
		expectedError error
	}{
		{name: "Success: the Developer reaches any worktree without a lookup", caller: developer, mockSetup: func(*MockAgentTreeReader, *MockWorktreeCutReader) {}},
		{
			name: "Success: a worktree cut for a Sub-agent that only the subtree works in", caller: rootAgent,
			mockSetup: func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader) {
				treeOfRoot(tree)
				cuts.On("WorktreeCutFor", mock.Anything, "wt").Return(cutForChild, true, nil)
				tree.On("LiveAgentIDsWorkingIn", mock.Anything, childFolder).Return([]string{"h"}, nil)
			},
		},
		{
			name: "Fail: a worktree shared with a live agent outside the subtree", caller: rootAgent,
			mockSetup: func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader) {
				treeOfRoot(tree)
				cuts.On("WorktreeCutFor", mock.Anything, "wt").Return(cutForChild, true, nil)
				tree.On("LiveAgentIDsWorkingIn", mock.Anything, childFolder).Return([]string{"h", "s"}, nil)
			},
			expectedError: ErrOutsideReach,
		},
		{
			name: "Fail: a worktree cut for an agent outside the subtree", caller: rootAgent,
			mockSetup: func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader) {
				treeOfRoot(tree)
				cuts.On("WorktreeCutFor", mock.Anything, "wt").Return(cutForSister, true, nil)
			},
			expectedError: ErrOutsideReach,
		},
		{
			name: "Fail: a worktree no spawn cut", caller: rootAgent,
			mockSetup: func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader) {
				treeOfRoot(tree)
				cuts.On("WorktreeCutFor", mock.Anything, "wt").Return(CutWorktreeVo{}, false, nil)
			},
			expectedError: ErrOutsideReach,
		},
		{
			name: "Fail: a cut worktree without a folder", caller: rootAgent,
			mockSetup: func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader) {
				treeOfRoot(tree)
				cuts.On("WorktreeCutFor", mock.Anything, "wt").Return(CutWorktreeVo{AgentID: "h"}, true, nil)
			},
			expectedError: ErrOutsideReach,
		},
		{name: "Fail: a call that belongs to no agent reaches nothing", caller: agentNobody, mockSetup: func(*MockAgentTreeReader, *MockWorktreeCutReader) {}, expectedError: ErrDeveloperOnly},
		{
			name: "Fail: links that cannot be read are reported", caller: rootAgent,
			mockSetup: func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader) {
				treeOfRoot(tree)
				cuts.On("WorktreeCutFor", mock.Anything, "wt").Return(CutWorktreeVo{}, false, errStore)
			},
			expectedError: errStore,
		},
		{
			name: "Fail: workers that cannot be read are reported", caller: rootAgent,
			mockSetup: func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader) {
				treeOfRoot(tree)
				cuts.On("WorktreeCutFor", mock.Anything, "wt").Return(cutForChild, true, nil)
				tree.On("LiveAgentIDsWorkingIn", mock.Anything, childFolder).Return(nil, errStore)
			},
			expectedError: errStore,
		},
		{
			name: "Fail: a tree that cannot be read is reported", caller: rootAgent,
			mockSetup: func(tree *MockAgentTreeReader, _ *MockWorktreeCutReader) {
				tree.On("ProjectAgentsOf", mock.Anything, "r").Return(nil, errStore)
			},
			expectedError: errStore,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree, cuts := new(MockAgentTreeReader), new(MockWorktreeCutReader)
			tt.mockSetup(tree, cuts)

			err := NewReachUseCase(tree, cuts, new(MockMergeTargetReader)).RequireWorktree(context.Background(), tt.caller, "wt")

			assert.ErrorIs(t, err, tt.expectedError)
			tree.AssertExpectations(t)
			cuts.AssertExpectations(t)
		})
	}
}

func TestReachUseCase_RequireMerge(t *testing.T) {
	tests := []struct {
		name          string
		caller        CallerVo
		mockSetup     func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader, merges *MockMergeTargetReader)
		expectedBase  string
		expectedError error
	}{
		{name: "Success: the Developer merges anything without a lookup", caller: developer, mockSetup: func(*MockAgentTreeReader, *MockWorktreeCutReader, *MockMergeTargetReader) {}},
		{
			name: "Success: a Sub-agent's worktree into a branch no worktree owns", caller: rootAgent,
			mockSetup: func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader, merges *MockMergeTargetReader) {
				tree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)
				cuts.On("WorktreeCutFor", mock.Anything, "wt").Return(cutForChild, true, nil)
				tree.On("LiveAgentIDsWorkingIn", mock.Anything, childFolder).Return([]string{}, nil)
				merges.On("MergeTargetOf", mock.Anything, "wt").Return(MergeTargetVo{BaseBranch: "main"}, nil)
			},
			expectedBase: "main",
		},
		{
			name: "Success: a Sub-agent's worktree into another worktree of the subtree", caller: rootAgent,
			mockSetup: func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader, merges *MockMergeTargetReader) {
				tree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)
				cuts.On("WorktreeCutFor", mock.Anything, "wt").Return(cutForChild, true, nil)
				cuts.On("WorktreeCutFor", mock.Anything, "wt-target").Return(cutForChild, true, nil)
				tree.On("LiveAgentIDsWorkingIn", mock.Anything, childFolder).Return([]string{}, nil)
				merges.On("MergeTargetOf", mock.Anything, "wt").Return(MergeTargetVo{BaseBranch: "cajex/h", WorktreeID: "wt-target"}, nil)
			},
			expectedBase: "cajex/h",
		},
		{
			name: "Fail: a merge whose base branch cannot be named", caller: rootAgent,
			mockSetup: func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader, merges *MockMergeTargetReader) {
				tree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)
				cuts.On("WorktreeCutFor", mock.Anything, "wt").Return(cutForChild, true, nil)
				tree.On("LiveAgentIDsWorkingIn", mock.Anything, childFolder).Return([]string{}, nil)
				merges.On("MergeTargetOf", mock.Anything, "wt").Return(MergeTargetVo{}, nil)
			},
			expectedError: ErrOutsideReach,
		},
		{
			name: "Fail: a Sub-agent's worktree into the branch of a worktree outside the subtree", caller: rootAgent,
			mockSetup: func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader, merges *MockMergeTargetReader) {
				tree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)
				cuts.On("WorktreeCutFor", mock.Anything, "wt").Return(cutForChild, true, nil)
				cuts.On("WorktreeCutFor", mock.Anything, "wt-sister").Return(cutForSister, true, nil)
				tree.On("LiveAgentIDsWorkingIn", mock.Anything, childFolder).Return([]string{}, nil)
				merges.On("MergeTargetOf", mock.Anything, "wt").Return(MergeTargetVo{BaseBranch: "cajex/s", WorktreeID: "wt-sister"}, nil)
			},
			expectedError: ErrOutsideReach,
		},
		{
			name: "Fail: a worktree outside the subtree is refused before its target is looked at", caller: rootAgent,
			mockSetup: func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader, _ *MockMergeTargetReader) {
				tree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)
				cuts.On("WorktreeCutFor", mock.Anything, "wt").Return(cutForSister, true, nil)
			},
			expectedError: ErrOutsideReach,
		},
		{
			name: "Fail: a target that cannot be read is reported", caller: rootAgent,
			mockSetup: func(tree *MockAgentTreeReader, cuts *MockWorktreeCutReader, merges *MockMergeTargetReader) {
				tree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)
				cuts.On("WorktreeCutFor", mock.Anything, "wt").Return(cutForChild, true, nil)
				tree.On("LiveAgentIDsWorkingIn", mock.Anything, childFolder).Return([]string{}, nil)
				merges.On("MergeTargetOf", mock.Anything, "wt").Return(MergeTargetVo{}, errStore)
			},
			expectedError: errStore,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree, cuts, merges := new(MockAgentTreeReader), new(MockWorktreeCutReader), new(MockMergeTargetReader)
			tt.mockSetup(tree, cuts, merges)

			approved, err := NewReachUseCase(tree, cuts, merges).RequireMerge(context.Background(), tt.caller, "wt")

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expectedBase, approved)
			tree.AssertExpectations(t)
			cuts.AssertExpectations(t)
			merges.AssertExpectations(t)
		})
	}
}
