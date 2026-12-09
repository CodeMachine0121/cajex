//go:build acceptance

package acceptance

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
)

// bbChain is a project whose root agent spawned A from main and B from A's branch; B has committed one file.
type bbChain struct {
	rig  *orchRig
	repo string
	r1   agentHandle
	a    agentHandle
	b    agentHandle
	aWt  *worktreev1.Worktree
	bWt  *worktreev1.Worktree
}

func bbWorktreeOfBranch(t *testing.T, worktrees []*worktreev1.Worktree, branch string) *worktreev1.Worktree {
	t.Helper()
	for _, listed := range worktrees {
		if listed.Branch == branch {
			return listed
		}
	}
	require.Failf(t, "worktree not listed", "no worktree on branch %s", branch)
	return nil
}

func bbStart(t *testing.T) bbChain {
	t.Helper()
	rig := newOrchRig(t)
	rig.project(t, "shop")
	repo := rig.repos["shop"]
	r1 := rig.startRoot(t, "shop", "R1")
	a, aTeam := rig.spawn(t, r1, "Coder A", "coder", "investigate", "main")
	b, bTeam := rig.spawn(t, r1, "Coder B", "coder", "build on A", aTeam.Branch)
	require.Equal(t, aTeam.Branch, bTeam.BaseBranch)
	commitFile(t, b.Directory, "feature.txt", "one\ntwo\n")

	listed := wtList(t, wtClient(rig.daemon), repo)
	return bbChain{
		rig: rig, repo: repo, r1: r1, a: a, b: b,
		aWt: bbWorktreeOfBranch(t, listed, aTeam.Branch),
		bWt: bbWorktreeOfBranch(t, listed, bTeam.Branch),
	}
}

// requireBUsable checks that every operation on B's worktree works against main after A's branch is gone.
func (c bbChain) requireBUsable(t *testing.T) {
	t.Helper()
	worktrees := wtClient(c.rig.daemon)

	reported, err := c.rig.orch.ReportResult(agentCtx(), bearer(c.b.Token, &orchestratorv1.ReportResultRequest{Summary: "feature done"}))
	require.NoError(t, err, "B must still be able to report")
	require.NotNil(t, reported.Msg.Stats)
	assert.Equal(t, uint32(1), reported.Msg.Stats.FilesChanged)
	assert.Equal(t, uint32(2), reported.Msg.Stats.Insertions)
	inbox := c.rig.read(t, c.r1.Token)
	require.Len(t, inbox, 1)
	assert.Contains(t, inbox[0].Body, "feature done")
	assert.Contains(t, inbox[0].Body, "(base main)")
	assert.Contains(t, inbox[0].Body, "1 files changed, 2 insertions(+), 0 deletions(-)")

	diff, err := mgDiff(worktrees, c.bWt.WorktreeId)
	require.NoError(t, err, "B's diff must still work")
	require.Len(t, diff, 1)
	assert.Equal(t, "feature.txt", diff[0].Path)

	changes, err := NewClient(c.rig.daemon, changev1connect.NewChangeServiceClient).ListChanges(context.Background(),
		connect.NewRequest(&changev1.ListChangesRequest{Project: "shop", WorktreeId: c.bWt.WorktreeId}))
	require.NoError(t, err, "B's change list must still work")
	require.Len(t, changes.Msg.Files, 1)
	assert.Equal(t, "feature.txt", changes.Msg.Files[0].Path)

	assert.Equal(t, "main", bbWorktreeOfBranch(t, wtList(t, worktrees, c.repo), c.bWt.Branch).BaseBranch,
		"B's recorded base must now be main")

	merged := mgMustMerge(t, worktrees, c.bWt.WorktreeId, "land B", false)
	assert.Equal(t, "main", merged.BaseBranch)
	assert.Equal(t, "one\ntwo\n", gitOutput(t, c.repo, "show", "main:feature.txt")+"\n")
}

func TestBaseBranch_DeletedBaseNeverStrandsAnAgent(t *testing.T) {
	t.Run("Removing the worktree B was cut from re-points B to that worktree's base", func(t *testing.T) {
		chain := bbStart(t)
		// A worktree an agent still works in cannot be removed: Coder A ends first.
		stopped, err := chain.rig.agents.StopAgent(agentCtx(), connect.NewRequest(&agentv1.StopAgentRequest{AgentId: chain.a.ID}))
		require.NoError(t, err)
		require.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, stopped.Msg.Agent.Status)

		require.NoError(t, wtRemove(wtClient(chain.rig.daemon), chain.aWt.WorktreeId, true))

		chain.requireBUsable(t)
	})

	t.Run("A base branch deleted outside Cajex falls back to the branch it was cut from", func(t *testing.T) {
		chain := bbStart(t)

		gitOutput(t, chain.repo, "worktree", "remove", "--force", chain.aWt.CheckoutPath)
		gitOutput(t, chain.repo, "branch", "-D", chain.aWt.Branch)

		chain.requireBUsable(t)
	})
}
