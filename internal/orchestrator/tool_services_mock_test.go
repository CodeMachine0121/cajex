package orchestrator

import (
	"context"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/mock"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
)

// toolServices are the services a bridge calls: the fixture's orchestrator, and mocks of the other features' services.
func (f *deliveryFixture) toolServices(client orchestratorv1connect.OrchestratorServiceClient) ToolServices {
	return ToolServices{Orchestrator: client, Agents: f.agentCalls, Worktrees: f.worktreeCalls, Changes: f.changeCalls}
}

// answerOf is what a mocked service answers; every call is matched on its Authorization header and its message.
func answerOf[Response any](args mock.Arguments) (*connect.Response[Response], error) {
	answer, found := args.Get(0).(*Response)
	if !found {
		return nil, args.Error(1)
	}
	return connect.NewResponse(answer), args.Error(1)
}

type mockAgentServiceClient struct {
	mock.Mock
	agentv1connect.AgentServiceClient
}

func (m *mockAgentServiceClient) StopAgent(_ context.Context, request *connect.Request[agentv1.StopAgentRequest]) (*connect.Response[agentv1.StopAgentResponse], error) {
	return answerOf[agentv1.StopAgentResponse](m.Called(request.Header().Get("Authorization"), request.Msg))
}

func (m *mockAgentServiceClient) ListBoards(_ context.Context, request *connect.Request[agentv1.ListBoardsRequest]) (*connect.Response[agentv1.ListBoardsResponse], error) {
	return answerOf[agentv1.ListBoardsResponse](m.Called(request.Header().Get("Authorization"), request.Msg))
}

func (m *mockAgentServiceClient) CloseBoard(_ context.Context, request *connect.Request[agentv1.CloseBoardRequest]) (*connect.Response[agentv1.CloseBoardResponse], error) {
	return answerOf[agentv1.CloseBoardResponse](m.Called(request.Header().Get("Authorization"), request.Msg))
}

type mockWorktreeServiceClient struct {
	mock.Mock
	worktreev1connect.WorktreeServiceClient
}

func (m *mockWorktreeServiceClient) MergeWorktree(_ context.Context, request *connect.Request[worktreev1.MergeWorktreeRequest]) (*connect.Response[worktreev1.MergeWorktreeResponse], error) {
	return answerOf[worktreev1.MergeWorktreeResponse](m.Called(request.Header().Get("Authorization"), request.Msg))
}

func (m *mockWorktreeServiceClient) RemoveWorktree(_ context.Context, request *connect.Request[worktreev1.RemoveWorktreeRequest]) (*connect.Response[worktreev1.RemoveWorktreeResponse], error) {
	return answerOf[worktreev1.RemoveWorktreeResponse](m.Called(request.Header().Get("Authorization"), request.Msg))
}

type mockChangeServiceClient struct {
	mock.Mock
	changev1connect.ChangeServiceClient
}

func (m *mockChangeServiceClient) ListChanges(_ context.Context, request *connect.Request[changev1.ListChangesRequest]) (*connect.Response[changev1.ListChangesResponse], error) {
	return answerOf[changev1.ListChangesResponse](m.Called(request.Header().Get("Authorization"), request.Msg))
}

func (m *mockChangeServiceClient) GetFileChange(_ context.Context, request *connect.Request[changev1.GetFileChangeRequest]) (*connect.Response[changev1.GetFileChangeResponse], error) {
	return answerOf[changev1.GetFileChangeResponse](m.Called(request.Header().Get("Authorization"), request.Msg))
}

func (m *mockChangeServiceClient) MarkViewed(_ context.Context, request *connect.Request[changev1.MarkViewedRequest]) (*connect.Response[changev1.MarkViewedResponse], error) {
	return answerOf[changev1.MarkViewedResponse](m.Called(request.Header().Get("Authorization"), request.Msg))
}

func (m *mockChangeServiceClient) UnmarkViewed(_ context.Context, request *connect.Request[changev1.UnmarkViewedRequest]) (*connect.Response[changev1.UnmarkViewedResponse], error) {
	return answerOf[changev1.UnmarkViewedResponse](m.Called(request.Header().Get("Authorization"), request.Msg))
}
