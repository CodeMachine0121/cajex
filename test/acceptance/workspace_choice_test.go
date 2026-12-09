//go:build acceptance

package acceptance

import (
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
)

// tokenOfSharer waits until the fake program of an agent that shares its folder with an earlier agent has written its
// own Agent Token over the earlier one, and returns it.
func (r *orchRig) tokenOfSharer(t *testing.T, directory, earlierToken string) string {
	t.Helper()
	dumpDir := r.dumpDirOf(directory)
	token := ""
	pollUntil(t, agentWait, "the sharing agent in "+directory+" to record its token", func() bool {
		content, err := os.ReadFile(filepath.Join(dumpDir, "token"))
		token = string(content)
		return err == nil && token != "" && token != earlierToken
	})
	return token
}

func (r *orchRig) workingDirectoryOf(t *testing.T, agentID string) string {
	t.Helper()
	recorded, err := r.agents.GetAgent(agentCtx(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: agentID}))
	require.NoError(t, err)
	return recorded.Msg.Agent.WorkingDirectory
}

func TestOrchestrator_SpawnWorkspaceChoice(t *testing.T) {
	t.Run("A Sub-agent spawned into the project folder cuts no worktree and reports zero changes", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		repo := rig.repos["shop"]
		r1 := rig.startRoot(t, "shop", "R1")

		team, err := rig.trySpawn(r1.Token, &orchestratorv1.SpawnAgentRequest{
			Name: "Reader", Role: "researcher", TaskPrompt: "read the code", Workspace: "project_folder",
		})

		require.NoError(t, err)
		assert.Empty(t, team.Branch)
		assert.Empty(t, team.BaseBranch)
		assert.Equal(t, realPath(t, repo), realPath(t, team.WorkingDirectory))
		assert.Equal(t, realPath(t, repo), realPath(t, rig.workingDirectoryOf(t, team.AgentId)))
		assert.Equal(t, []string{realPath(t, repo)}, worktreeFolders(t, repo), "no worktree is cut")

		reader := rig.tokenOfSharer(t, repo, r1.Token)
		reported, err := rig.orch.ReportResult(agentCtx(), bearer(reader, &orchestratorv1.ReportResultRequest{Summary: "read it"}))
		require.NoError(t, err)
		assert.Equal(t, uint32(0), reported.Msg.Stats.GetFilesChanged())

		rig.stopAll(rig.ids["shop"])
		assert.DirExists(t, repo, "the project folder is never removed")
	})

	t.Run("A Sub-agent shares another agent's worktree, branch and change counts", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		repo := rig.repos["shop"]
		r1 := rig.startRoot(t, "shop", "R1")
		h1, h1Team := rig.spawn(t, r1, "H1", "coder", "build it", "")

		team, err := rig.trySpawn(r1.Token, &orchestratorv1.SpawnAgentRequest{
			Name: "Pair", Role: "tester", TaskPrompt: "test it", Workspace: "shared_worktree", ShareWithAgentId: h1.ID,
		})

		require.NoError(t, err)
		assert.Equal(t, h1Team.Branch, team.Branch)
		assert.Equal(t, h1Team.BaseBranch, team.BaseBranch)
		assert.Equal(t, realPath(t, h1.Directory), realPath(t, team.WorkingDirectory))
		assert.Equal(t, []string{realPath(t, repo), realPath(t, h1.Directory)}, worktreeFolders(t, repo), "no second worktree is cut")
		listed := map[string]string{}
		for _, member := range rig.list(t, r1.Token) {
			listed[member.AgentId] = member.Branch
		}
		assert.Equal(t, h1Team.Branch, listed[team.AgentId], "the list shows the shared branch")

		pair := rig.tokenOfSharer(t, h1.Directory, h1.Token)
		require.NoError(t, os.WriteFile(filepath.Join(h1.Directory, "test.txt"), []byte("one\ntwo\n"), 0o644))
		reported, err := rig.orch.ReportResult(agentCtx(), bearer(pair, &orchestratorv1.ReportResultRequest{Summary: "tested"}))
		require.NoError(t, err)
		assert.Equal(t, uint32(1), reported.Msg.Stats.GetFilesChanged(), "the counts are the shared worktree's")
		assert.Equal(t, uint32(2), reported.Msg.Stats.GetInsertions())

		_, err = rig.agents.StopAgent(agentCtx(), connect.NewRequest(&agentv1.StopAgentRequest{AgentId: team.AgentId}))
		require.NoError(t, err)
		assert.DirExists(t, h1.Directory, "stopping a sharing agent leaves the worktree to the agent still using it")
		assert.Contains(t, worktreeFolders(t, repo), realPath(t, h1.Directory))
	})

	t.Run("A Sub-agent can share its own worktree with its child", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")
		h1, h1Team := rig.spawn(t, r1, "H1", "coder", "build it", "")

		team, err := rig.trySpawn(h1.Token, &orchestratorv1.SpawnAgentRequest{
			Name: "Helper", Role: "coder", TaskPrompt: "help", Workspace: "shared_worktree", ShareWithAgentId: h1.ID,
		})

		require.NoError(t, err)
		assert.Equal(t, h1Team.Branch, team.Branch)
		assert.Equal(t, h1.ID, team.ParentAgentId)
		assert.Equal(t, uint32(2), team.SpawnDepth)
	})

	t.Run("Sharing with an agent that works in no worktree is refused and creates nothing", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")

		_, err := rig.trySpawn(r1.Token, &orchestratorv1.SpawnAgentRequest{
			Name: "Pair", Role: "coder", TaskPrompt: "t", Workspace: "shared_worktree", ShareWithAgentId: r1.ID,
		})

		requireRefused(t, err, connect.CodeFailedPrecondition, "that agent works in no worktree")
		requireNothingCreated(t, rig, rig.repos["shop"], r1)
	})

	t.Run("Sharing with an agent of another project is refused as unknown", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		rig.project(t, "blog")
		r1 := rig.startRoot(t, "shop", "R1")
		b1 := rig.startRoot(t, "blog", "B1")
		blogWorker, _ := rig.spawn(t, b1, "Blogger", "coder", "write", "")

		_, err := rig.trySpawn(r1.Token, &orchestratorv1.SpawnAgentRequest{
			Name: "Spy", Role: "coder", TaskPrompt: "t", Workspace: "shared_worktree", ShareWithAgentId: blogWorker.ID,
		})

		requireRefused(t, err, connect.CodeNotFound, "agent not found")
		requireNothingCreated(t, rig, rig.repos["shop"], r1)
	})

	refusals := []struct {
		name    string
		request *orchestratorv1.SpawnAgentRequest
		message string
	}{
		{"An unknown workspace is refused", &orchestratorv1.SpawnAgentRequest{Workspace: "sandbox"}, "workspace must be one of new_worktree, shared_worktree, project_folder"},
		{"A shared worktree without an agent is refused", &orchestratorv1.SpawnAgentRequest{Workspace: "shared_worktree"}, "share_with_agent_id is required"},
		{"A base branch for the project folder is refused", &orchestratorv1.SpawnAgentRequest{Workspace: "project_folder", BaseBranch: "main"}, "base_branch is only for workspace new_worktree"},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			rig := newOrchRig(t)
			rig.project(t, "shop")
			r1 := rig.startRoot(t, "shop", "R1")
			tt.request.Name, tt.request.Role, tt.request.TaskPrompt = "W", "coder", "t"

			_, err := rig.trySpawn(r1.Token, tt.request)

			requireRefused(t, err, connect.CodeInvalidArgument, tt.message)
			requireNothingCreated(t, rig, rig.repos["shop"], r1)
		})
	}

	t.Run("The spawn tool takes the workspace choice", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		repo := rig.repos["shop"]
		r1 := rig.startRoot(t, "shop", "R1")
		session := connectToBridge(t, rig.daemon, r1.Token)

		type spawnedAgent struct {
			AgentID          string `json:"agent_id"`
			Branch           string `json:"branch"`
			WorkingDirectory string `json:"working_directory"`
		}
		spawned := callTool[spawnedAgent](t, session, "cajex_spawn_agent",
			map[string]string{"name": "Reader", "role": "researcher", "task_prompt": "read", "workspace": "project_folder"})

		assert.NotEmpty(t, spawned.AgentID)
		assert.Empty(t, spawned.Branch)
		assert.Equal(t, realPath(t, repo), realPath(t, spawned.WorkingDirectory))
		assert.Equal(t, []string{realPath(t, repo)}, worktreeFolders(t, repo))
	})
}
