package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// connectBridge runs the tool server against the delivery fixture's daemon and returns an MCP client session.
func connectBridge(t *testing.T, fixture *deliveryFixture, client orchestratorv1connect.OrchestratorServiceClient, token string) *mcp.ClientSession {
	t.Helper()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = NewToolServer(fixture.toolServices(client), token, "test").Run(ctx, serverTransport) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestNewToolServer(t *testing.T) {
	ctx := context.Background()
	created := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)

	t.Run("it offers the fifteen tools", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		listed, err := session.ListTools(ctx, nil)

		require.NoError(t, err)
		names := []string{}
		for _, tool := range listed.Tools {
			names = append(names, tool.Name)
		}
		assert.ElementsMatch(t, []string{
			"cajex_spawn_agent", "cajex_list_agents", "cajex_send_message", "cajex_read_inbox", "cajex_report_result",
			"cajex_list_programs", "cajex_get_agent", "cajex_stop_agent", "cajex_type_to_agent", "cajex_diff_worktree", "cajex_mark_viewed",
			"cajex_merge_worktree", "cajex_remove_worktree", "cajex_list_boards", "cajex_close_board",
		}, names)
		assert.Equal(t, "cajex-orchestrator", session.InitializeResult().ServerInfo.Name)
	})
	t.Run("an agent is told the rules of messages; without a token there is no tool and no rule", func(t *testing.T) {
		fixture := newDeliveryFixture(t)

		told := connectBridge(t, fixture, fixture.client, fixture.token).InitializeResult()
		bare := connectBridge(t, fixture, fixture.client, "")
		tools, err := bare.ListTools(ctx, nil)

		assert.Contains(t, told.Instructions, "it approves nothing on the Developer's behalf")
		assert.Contains(t, told.Instructions, "When you wait for a teammate, end your turn: its answer wakes you.")
		assert.Empty(t, bare.InitializeResult().Instructions)
		if err == nil {
			assert.Empty(t, tools.Tools)
		}
	})
	t.Run("spawn answers with the new agent's identity and branch", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", RootPath: "/repo", IsOpen: true}, nil)
		fixture.links.On("FindByAgentID", mock.Anything, "h1").Return(nil, ErrAgentWorktreeNotFound)
		fixture.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{}, nil)
		fixture.projects.On("Locate", mock.Anything, project.LocatePlaceDto{ProjectID: "p1", Place: "frontend"}).
			Return(project.ProjectPlaceDto{ProjectID: "p1", ProjectName: "workspace", RepositoryFolder: "/w/frontend", RepositoryPlace: "frontend", SubFolder: "."}, nil)
		fixture.worktrees.On("Create", mock.Anything, mock.MatchedBy(func(dto worktree.CreateWorktreeDto) bool {
			return dto.RepositoryPlace == "frontend" && dto.Branch == "feature/login"
		})).Return(worktree.WorktreeDto{WorktreeID: "wt-2", Branch: "cajex/worker", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-2"}, nil)
		fixture.agents.On("Start", mock.Anything, mock.Anything).Return(agent.AgentDto{ID: "a2", Name: "Worker", Role: "coder", ParentAgentID: "h1", SpawnDepth: 2, WorkingDirectory: "/repo/.worktrees/wt-2"}, nil)
		fixture.links.On("Create", mock.Anything, mock.Anything).Return(nil)
		fixture.reports.ExpectedCalls = nil
		fixture.reports.On("Reminders", mock.Anything, mock.Anything, mock.Anything).Return([]string{"Junie did not report the model nova-9"})
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_spawn_agent", Arguments: map[string]any{
			"name": "Worker", "role": "coder", "task_prompt": "add login", "place": "frontend", "branch": "feature/login",
		}})

		require.NoError(t, err)
		require.False(t, result.IsError)
		assert.Equal(t, map[string]any{
			"agent_id": "a2", "name": "Worker", "role": "coder", "branch": "cajex/worker", "base_branch": "main",
			"working_directory": "/repo/.worktrees/wt-2", "worktree_id": "wt-2", "parent_agent_id": "h1", "spawn_depth": float64(2),
			"status": "", "queue_position": float64(0), "model": "", "program": "", "permission_level": "", "receives_turn_reminders": false, "turn_reminder": false, "board": "",
			"reminders": []any{"Junie did not report the model nova-9"},
		}, result.StructuredContent)
	})
	t.Run("spawn passes the chosen program, model and level and answers with them", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", RootPath: "/repo", IsOpen: true}, nil)
		launch := agentprogram.ProgramLaunchVo{Kind: agentprogram.AgentProgramOpenCode, Executable: "/opt/opencode", Model: "big", PermissionLevel: agentprogram.PermissionLevelApproveEdits}
		fixture.chooser.ExpectedCalls = nil
		fixture.chooser.On("Choose", agentprogram.ProgramChoiceDto{Program: "opencode", Model: "big", PermissionLevel: "approve_edits"}).Return(launch, nil)
		fixture.agents.On("Start", mock.Anything, mock.MatchedBy(func(dto agent.StartAgentDto) bool {
			return dto.Launch != nil && dto.Launch.Kind == agentprogram.AgentProgramOpenCode && dto.Task == "review"
		})).Return(agent.AgentDto{
			ID: "a2", Name: "Reviewer", Role: "reviewer", WorkingDirectory: "/repo", Model: "big",
			Program: agentprogram.AgentProgramOpenCode, PermissionLevel: agentprogram.PermissionLevelApproveEdits,
		}, nil)
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_spawn_agent", Arguments: map[string]any{
			"name": "Reviewer", "role": "reviewer", "task_prompt": "review", "workspace": "project_folder", "model": "big",
			"program": "opencode", "permission_level": "approve_edits",
		}})

		require.NoError(t, err)
		require.False(t, result.IsError, "%v", result.Content)
		answer := result.StructuredContent.(map[string]any)
		assert.Equal(t, "big", answer["model"])
		assert.Equal(t, "opencode", answer["program"])
		assert.Equal(t, "approve_edits", answer["permission_level"])
		assert.Equal(t, false, answer["turn_reminder"])
	})
	t.Run("spawn reports a refused choice as a tool error in its own words", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.chooser.ExpectedCalls = nil
		fixture.chooser.On("Choose", mock.Anything).Return(nil, agentprogram.ErrModelNotAllowed.Reworded("model haiku is not allowed for Codex; allowed: gpt-5.5"))
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_spawn_agent", Arguments: map[string]any{
			"name": "Reviewer", "role": "reviewer", "task_prompt": "review", "program": "codex", "model": "haiku",
		}})

		require.NoError(t, err)
		require.True(t, result.IsError)
		assert.Equal(t, "model haiku is not allowed for Codex; allowed: gpt-5.5", result.Content[0].(*mcp.TextContent).Text)
		fixture.agents.AssertNotCalled(t, "Start", mock.Anything, mock.Anything)
		fixture.worktrees.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	})
	t.Run("list shows each agent's program, model, level and turn reminders", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.agents.On("List", mock.Anything, "p1").Return([]agent.AgentDto{
			{ID: "v", Name: "Reviewer", Model: "opus", Program: agentprogram.AgentProgramClaudeCode, PermissionLevel: agentprogram.PermissionLevelAuto, ReceivesTurnReminders: true, BoardName: "boards"},
			{ID: "c", Name: "Coder", Program: agentprogram.AgentProgramJunie, PermissionLevel: agentprogram.PermissionLevelApproveEdits, BoardName: "search"},
		}, nil)
		fixture.links.On("ListByProject", mock.Anything, "p1").Return(nil, nil)
		fixture.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{}, nil)
		fixture.projects.On("RepositoryPlaces", mock.Anything, "p1", mock.Anything).Return(map[string]string{"": "backend"}, nil)
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_list_agents"})

		require.NoError(t, err)
		listed := result.StructuredContent.(map[string]any)["agents"].([]any)
		assert.Equal(t, "opus", listed[0].(map[string]any)["model"])
		assert.Equal(t, "boards", listed[0].(map[string]any)["board"])
		assert.Equal(t, "search", listed[1].(map[string]any)["board"])
		assert.Equal(t, "", listed[1].(map[string]any)["model"])
		assert.Equal(t, "claude-code", listed[0].(map[string]any)["program"])
		assert.Equal(t, true, listed[0].(map[string]any)["receives_turn_reminders"])
		assert.Equal(t, true, listed[0].(map[string]any)["turn_reminder"], "the old name says the same")
		assert.Equal(t, "junie", listed[1].(map[string]any)["program"])
		assert.Equal(t, "approve_edits", listed[1].(map[string]any)["permission_level"])
		assert.Equal(t, false, listed[1].(map[string]any)["receives_turn_reminders"], "a Degraded Agent is marked")
		assert.Equal(t, false, listed[1].(map[string]any)["turn_reminder"])
	})
	t.Run("spawn passes the workspace choice: a project-folder agent has no branch", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", RootPath: "/repo", IsOpen: true}, nil)
		fixture.agents.On("Start", mock.Anything, mock.MatchedBy(func(dto agent.StartAgentDto) bool { return dto.WorkingDirectory == "/repo" && dto.Board == "search" })).
			Return(agent.AgentDto{ID: "a2", Name: "Reader", Role: "researcher", ParentAgentID: "h1", SpawnDepth: 2, WorkingDirectory: "/repo", BoardName: "search"}, nil)
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_spawn_agent", Arguments: map[string]any{
			"name": "Reader", "role": "researcher", "task_prompt": "read", "workspace": "project_folder", "board": "search",
		}})

		require.NoError(t, err)
		require.False(t, result.IsError, "%v", result.Content)
		output := result.StructuredContent.(map[string]any)
		assert.Equal(t, "", output["branch"])
		assert.Equal(t, "/repo", output["working_directory"])
		assert.Equal(t, "search", output["board"])
	})
	t.Run("spawn passes the agent to share with", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", RootPath: "/repo", IsOpen: true}, nil)
		fixture.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1"}, nil)
		fixture.links.On("FindByAgentID", mock.Anything, "h1").Return(&AgentWorktree{AgentID: "h1", WorktreeID: "wt-1", Branch: "cajex/h1", CheckoutPath: "/repo/.worktrees/wt-1"}, nil)
		fixture.worktrees.On("Get", mock.Anything, "wt-1").Return(worktree.WorktreeDto{WorktreeID: "wt-1", Branch: "cajex/h1", CheckoutPath: "/repo/.worktrees/wt-1"}, nil)
		fixture.agents.On("Start", mock.Anything, mock.Anything).Return(agent.AgentDto{ID: "a2", WorkingDirectory: "/repo/.worktrees/wt-1"}, nil)
		fixture.links.On("Create", mock.Anything, mock.Anything).Return(nil)
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_spawn_agent", Arguments: map[string]any{
			"name": "Pair", "role": "tester", "task_prompt": "test it", "workspace": "shared_worktree", "share_with_agent_id": "h1",
		}})

		require.NoError(t, err)
		require.False(t, result.IsError, "%v", result.Content)
		assert.Equal(t, "cajex/h1", result.StructuredContent.(map[string]any)["branch"])
	})
	t.Run("spawn reports a refused workspace as a tool error", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_spawn_agent", Arguments: map[string]any{
			"name": "W", "role": "coder", "task_prompt": "t", "workspace": "sandbox",
		}})

		require.NoError(t, err)
		require.True(t, result.IsError)
		assert.Contains(t, result.Content[0].(*mcp.TextContent).Text, "workspace must be one of")
	})
	t.Run("spawn tells a queued agent its place in line", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", RootPath: "/repo", IsOpen: true}, nil)
		fixture.links.On("FindByAgentID", mock.Anything, "h1").Return(nil, ErrAgentWorktreeNotFound)
		fixture.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{}, nil)
		fixture.projects.On("Locate", mock.Anything, mock.Anything).Return(project.ProjectPlaceDto{ProjectID: "p1", RepositoryFolder: "/repo", RepositoryPlace: ".", SubFolder: "."}, nil)
		fixture.worktrees.On("Create", mock.Anything, mock.Anything).Return(worktree.WorktreeDto{WorktreeID: "wt-2", Branch: "cajex/worker", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-2"}, nil)
		fixture.agents.On("Start", mock.Anything, mock.Anything).Return(agent.AgentDto{ID: "a2", Name: "Worker", Status: agent.AgentStatusQueued, QueuePosition: 1, ParentAgentID: "h1", SpawnDepth: 2}, nil)
		fixture.links.On("Create", mock.Anything, mock.Anything).Return(nil)
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_spawn_agent", Arguments: map[string]any{"name": "Worker", "role": "coder", "task_prompt": "add login"}})

		require.NoError(t, err)
		require.False(t, result.IsError)
		output := result.StructuredContent.(map[string]any)
		assert.Equal(t, "queued", output["status"])
		assert.Equal(t, []any{}, output["reminders"])
		assert.Equal(t, float64(1), output["queue_position"])
	})
	t.Run("list shows the place of a queued agent", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.agents.On("List", mock.Anything, "p1").Return([]agent.AgentDto{{ID: "q", Name: "Q", Status: agent.AgentStatusQueued, QueuePosition: 3}}, nil)
		fixture.links.On("ListByProject", mock.Anything, "p1").Return(nil, nil)
		fixture.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{}, nil)
		fixture.projects.On("RepositoryPlaces", mock.Anything, "p1", mock.Anything).Return(map[string]string{"": "backend"}, nil)
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_list_agents"})

		require.NoError(t, err)
		listed := result.StructuredContent.(map[string]any)["agents"].([]any)
		assert.Equal(t, float64(3), listed[0].(map[string]any)["queue_position"])
	})
	t.Run("list answers for the token's project", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.agents.On("List", mock.Anything, "p1").Return([]agent.AgentDto{{ID: "r1", Name: "R1", Status: agent.AgentStatusRunning}}, nil)
		fixture.links.On("ListByProject", mock.Anything, "p1").Return(nil, nil)
		fixture.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{}, nil)
		fixture.projects.On("RepositoryPlaces", mock.Anything, "p1", mock.Anything).Return(map[string]string{"": "backend"}, nil)
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_list_agents"})

		require.NoError(t, err)
		require.False(t, result.IsError)
		listed := result.StructuredContent.(map[string]any)["agents"].([]any)
		require.Len(t, listed, 1)
		assert.Equal(t, "r1", listed[0].(map[string]any)["agent_id"])
		assert.Equal(t, "running", listed[0].(map[string]any)["status"])
	})
	t.Run("an empty project lists an empty array", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.agents.On("List", mock.Anything, "p1").Return(nil, nil)
		fixture.links.On("ListByProject", mock.Anything, "p1").Return(nil, nil)
		fixture.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{}, nil)
		fixture.projects.On("RepositoryPlaces", mock.Anything, "p1", mock.Anything).Return(map[string]string{"": "backend"}, nil)
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_list_agents"})

		require.NoError(t, err)
		require.False(t, result.IsError)
		assert.Equal(t, []any{}, result.StructuredContent.(map[string]any)["agents"])
	})
	t.Run("send answers with the message identifier", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1"}, nil)
		fixture.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1"}, nil)
		fixture.messages.On("Create", mock.Anything, mock.Anything).Return(nil)
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_send_message", Arguments: map[string]any{"target_agent_id": "r1", "body": "use JWT"}})

		require.NoError(t, err)
		require.False(t, result.IsError)
		assert.Regexp(t, `^msg-[0-9a-f]{12}$`, result.StructuredContent.(map[string]any)["message_id"])
	})
	t.Run("inbox answers with messages, their kind and RFC 3339 time", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.messages.On("TakeUnread", mock.Anything, "p1", "h1", mock.Anything).Return([]Message{
			{ID: "m1", SenderAgentID: "r1", SenderName: "R1", Kind: "message", Body: "use JWT", CreatedAt: created},
			{ID: "m2", SenderAgentID: "r1", SenderName: "R1", Kind: "result_report", Body: "done", CreatedAt: created},
			{ID: "m3", SenderAgentID: "c1", SenderName: "Coder", Kind: "quiet_notice", Body: "Coder (c1) has been quiet for 2m0s", CreatedAt: created},
		}, nil)
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_read_inbox"})

		require.NoError(t, err)
		require.False(t, result.IsError)
		inbox := result.StructuredContent.(map[string]any)["messages"].([]any)
		require.Len(t, inbox, 3)
		assert.Equal(t, "quiet_notice", inbox[2].(map[string]any)["kind"])
		assert.Equal(t, map[string]any{
			"message_id": "m1", "from_agent_id": "r1", "from_name": "R1", "kind": "request", "body": "use JWT", "sent_at": "2026-12-01T09:30:00Z", "reply_to": "", "reply_to_excerpt": "",
		}, inbox[0])
		assert.Equal(t, "result_report", inbox[1].(map[string]any)["kind"])
	})
	t.Run("report answers with the change counts", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", Name: "H1", ParentAgentID: "r1"}, nil)
		fixture.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1"}, nil)
		fixture.links.On("FindByAgentID", mock.Anything, "h1").Return(&AgentWorktree{WorktreeID: "wt-1"}, nil)
		fixture.counter.On("DiffStats", mock.Anything, "wt-1").Return(worktree.DiffStatsDto{FilesChanged: 1, Insertions: 3}, nil)
		fixture.messages.On("Create", mock.Anything, mock.Anything).Return(nil)
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_report_result", Arguments: map[string]any{"summary": "login done"}})

		require.NoError(t, err)
		require.False(t, result.IsError)
		output := result.StructuredContent.(map[string]any)
		assert.Equal(t, "r1", output["parent_agent_id"])
		assert.Equal(t, float64(1), output["files_changed"])
		assert.Equal(t, float64(3), output["insertions"])
		assert.Equal(t, float64(0), output["deletions"])
	})
	t.Run("a refusal becomes a tool error with the daemon's message", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		session := connectBridge(t, fixture, fixture.client, fixture.token)

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_spawn_agent", Arguments: map[string]any{"name": "Boss", "role": "manager", "task_prompt": "t"}})

		require.NoError(t, err)
		require.True(t, result.IsError)
		assert.Contains(t, result.Content[0].(*mcp.TextContent).Text, "role must be one of architect, coder, reviewer, tester, researcher")
	})
	t.Run("a token the daemon refuses is a tool error", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		session := connectBridge(t, fixture, fixture.client, "not-a-token")

		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_read_inbox"})

		require.NoError(t, err)
		require.True(t, result.IsError)
		assert.Contains(t, result.Content[0].(*mcp.TextContent).Text, "agent token is missing or invalid")
	})
	t.Run("an unreachable daemon is a tool error saying so, for every tool", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		url := server.URL
		server.Close()
		serverTransport, clientTransport := mcp.NewInMemoryTransports()
		services := ToolServices{
			Orchestrator: orchestratorv1connect.NewOrchestratorServiceClient(http.DefaultClient, url), Agents: agentv1connect.NewAgentServiceClient(http.DefaultClient, url),
			Worktrees: worktreev1connect.NewWorktreeServiceClient(http.DefaultClient, url), Changes: changev1connect.NewChangeServiceClient(http.DefaultClient, url),
		}
		go func() { _ = NewToolServer(services, "token", "test").Run(t.Context(), serverTransport) }()
		session, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
		require.NoError(t, err)
		t.Cleanup(func() { _ = session.Close() })
		calls := map[string]map[string]any{
			"cajex_spawn_agent": {"name": "W", "role": "coder", "task_prompt": "t"}, "cajex_list_agents": nil,
			"cajex_send_message": {"target_agent_id": "r1", "body": "x"}, "cajex_read_inbox": nil, "cajex_report_result": {"summary": "x"},
			"cajex_list_programs": nil, "cajex_get_agent": {"agent_id": "c1"}, "cajex_stop_agent": {"agent_id": "c1"}, "cajex_type_to_agent": {"agent_id": "c1", "text": "x"},
			"cajex_diff_worktree": {"worktree_id": "w"}, "cajex_mark_viewed": {"worktree_id": "w", "path": "a"}, "cajex_merge_worktree": {"worktree_id": "w"},
			"cajex_remove_worktree": {"worktree_id": "w"}, "cajex_list_boards": nil, "cajex_close_board": {"name": "b"},
		}
		listed, err := session.ListTools(ctx, nil)
		require.NoError(t, err)
		require.Len(t, calls, len(listed.Tools))

		for name, arguments := range calls {
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})

			require.NoError(t, err, name)
			require.True(t, result.IsError, name)
			assert.Contains(t, result.Content[0].(*mcp.TextContent).Text, "cannot reach the cajex daemon", name)
		}
	})
	t.Run("a failed call is told in the words the model can use", func(t *testing.T) {
		tests := []struct {
			name     string
			failure  error
			expected string
		}{
			{name: "the Daemon is not there", failure: connect.NewError(connect.CodeUnavailable, assert.AnError), expected: "cannot reach the cajex daemon"},
			{name: "the connection broke", failure: &net.OpError{Op: "read", Net: "unix", Err: errors.New("connection reset by peer")}, expected: "cannot reach the cajex daemon"},
			{name: "the connection broke during the call", failure: connect.NewError(connect.CodeUnknown, &net.OpError{Op: "write", Net: "unix", Err: errors.New("broken pipe")}), expected: "cannot reach the cajex daemon"},
			{name: "the answer broke off halfway", failure: connect.NewError(connect.CodeUnknown, fmt.Errorf("read message: %w", io.ErrUnexpectedEOF)), expected: "cannot reach the cajex daemon"},
			{name: "a refusal", failure: connect.NewError(connect.CodeNotFound, errors.New("agent not found")), expected: "agent not found"},
			{name: "an internal error", failure: connect.NewError(connect.CodeInternal, errors.New("internal error")), expected: "internal error"},
			{name: "any other failure", failure: assert.AnError, expected: assert.AnError.Error()},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := callDaemon(context.Background(), "token", &orchestratorv1.ListAgentsRequest{},
					func(context.Context, *connect.Request[orchestratorv1.ListAgentsRequest]) (*connect.Response[orchestratorv1.ListAgentsResponse], error) {
						return nil, tt.failure
					})

				assert.EqualError(t, err, tt.expected)
			})
		}
	})
}
