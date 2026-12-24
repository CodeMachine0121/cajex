package orchestrator

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
)

// mockOlderDaemon stands for a Daemon that still runs from before a field was renamed; the tools ask it for a team.
type mockOlderDaemon struct {
	mock.Mock
	orchestratorv1connect.OrchestratorServiceClient
}

func (m *mockOlderDaemon) SpawnAgent(ctx context.Context, _ *connect.Request[orchestratorv1.SpawnAgentRequest]) (*connect.Response[orchestratorv1.SpawnAgentResponse], error) {
	args := m.Called(ctx)
	return connect.NewResponse(args.Get(0).(*orchestratorv1.SpawnAgentResponse)), args.Error(1)
}

func (m *mockOlderDaemon) ListAgents(ctx context.Context, _ *connect.Request[orchestratorv1.ListAgentsRequest]) (*connect.Response[orchestratorv1.ListAgentsResponse], error) {
	args := m.Called(ctx)
	return connect.NewResponse(args.Get(0).(*orchestratorv1.ListAgentsResponse)), args.Error(1)
}

func (m *mockOlderDaemon) LookAtPrograms(ctx context.Context, _ *connect.Request[orchestratorv1.LookAtProgramsRequest]) (*connect.Response[orchestratorv1.LookAtProgramsResponse], error) {
	args := m.Called(ctx)
	return connect.NewResponse(args.Get(0).(*orchestratorv1.LookAtProgramsResponse)), args.Error(1)
}

func TestNewToolServer_AnOlderDaemon(t *testing.T) {
	member := &orchestratorv1.TeamAgent{AgentId: "c1", TurnReminder: true}
	tests := []struct {
		name      string
		tool      string
		arguments map[string]any
		setup     func(daemon *mockOlderDaemon)
		answered  func(output map[string]any) map[string]any
		expected  map[string]any
	}{
		{
			name: "a spawned agent gets turn reminders", tool: "cajex_spawn_agent",
			arguments: map[string]any{"name": "Coder", "role": "coder", "task_prompt": "add login"},
			setup: func(daemon *mockOlderDaemon) {
				daemon.On("SpawnAgent", mock.Anything).Return(&orchestratorv1.SpawnAgentResponse{Agent: member}, nil)
			},
			answered: func(output map[string]any) map[string]any { return output },
			expected: map[string]any{"receives_turn_reminders": true, "turn_reminder": true},
		},
		{
			name: "a listed agent gets turn reminders", tool: "cajex_list_agents",
			setup: func(daemon *mockOlderDaemon) {
				daemon.On("ListAgents", mock.Anything).Return(&orchestratorv1.ListAgentsResponse{Agents: []*orchestratorv1.TeamAgent{member}}, nil)
			},
			answered: func(output map[string]any) map[string]any { return output["agents"].([]any)[0].(map[string]any) },
			expected: map[string]any{"receives_turn_reminders": true, "turn_reminder": true},
		},
		{
			name: "a program is the default one and waking its agents was tried", tool: "cajex_list_programs",
			setup: func(daemon *mockOlderDaemon) {
				daemon.On("LookAtPrograms", mock.Anything).Return(&orchestratorv1.LookAtProgramsResponse{Programs: []*orchestratorv1.ProgramReport{{Id: "codex", Default: true, WakeTried: true}}}, nil)
			},
			answered: func(output map[string]any) map[string]any { return output["programs"].([]any)[0].(map[string]any) },
			expected: map[string]any{"is_default": true, "default": true, "was_wake_tried": true, "wake_tried": true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			daemon := new(mockOlderDaemon)
			tt.setup(daemon)
			session := connectBridge(t, newDeliveryFixture(t), daemon, "token")

			result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tt.tool, Arguments: tt.arguments})

			require.NoError(t, err)
			require.False(t, result.IsError, "%v", result.Content)
			assert.Subset(t, tt.answered(result.StructuredContent.(map[string]any)), tt.expected)
		})
	}
}
