package client

import (
	"context"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	agentprogramv1 "github.com/CodeMachine0121/cajex/gen/cajex/agentprogram/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agentprogram/v1/agentprogramv1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// The generated Connect clients are interfaces; these mocks implement only the calls the proxy makes.
type mockProjectClient struct {
	mock.Mock
	projectv1connect.ProjectServiceClient
}

func (m *mockProjectClient) ListProjects(ctx context.Context, request *connect.Request[projectv1.ListProjectsRequest]) (*connect.Response[projectv1.ListProjectsResponse], error) {
	args := m.Called(ctx)
	response, _ := args.Get(0).(*connect.Response[projectv1.ListProjectsResponse])
	return response, args.Error(1)
}

func (m *mockProjectClient) ListProjectRepositories(ctx context.Context, request *connect.Request[projectv1.ListProjectRepositoriesRequest]) (*connect.Response[projectv1.ListProjectRepositoriesResponse], error) {
	args := m.Called(ctx, request.Msg.GetProject())
	response, _ := args.Get(0).(*connect.Response[projectv1.ListProjectRepositoriesResponse])
	return response, args.Error(1)
}

func (m *mockProjectClient) RegisterProject(ctx context.Context, request *connect.Request[projectv1.RegisterProjectRequest]) (*connect.Response[projectv1.RegisterProjectResponse], error) {
	args := m.Called(ctx, request.Msg)
	return nil, args.Error(0)
}

func (m *mockProjectClient) OpenProject(ctx context.Context, request *connect.Request[projectv1.OpenProjectRequest]) (*connect.Response[projectv1.OpenProjectResponse], error) {
	args := m.Called(ctx, request.Msg.GetProject())
	return nil, args.Error(0)
}

func (m *mockProjectClient) CloseProject(ctx context.Context, request *connect.Request[projectv1.CloseProjectRequest]) (*connect.Response[projectv1.CloseProjectResponse], error) {
	args := m.Called(ctx, request.Msg.GetProject())
	return nil, args.Error(0)
}

func (m *mockProjectClient) UnregisterProject(ctx context.Context, request *connect.Request[projectv1.UnregisterProjectRequest]) (*connect.Response[projectv1.UnregisterProjectResponse], error) {
	args := m.Called(ctx, request.Msg.GetProject())
	return nil, args.Error(0)
}

type mockAgentClient struct {
	mock.Mock
	agentv1connect.AgentServiceClient
}

func (m *mockAgentClient) ListAgents(ctx context.Context, request *connect.Request[agentv1.ListAgentsRequest]) (*connect.Response[agentv1.ListAgentsResponse], error) {
	args := m.Called(ctx)
	response, _ := args.Get(0).(*connect.Response[agentv1.ListAgentsResponse])
	return response, args.Error(1)
}

func (m *mockAgentClient) StartAgent(ctx context.Context, request *connect.Request[agentv1.StartAgentRequest]) (*connect.Response[agentv1.StartAgentResponse], error) {
	args := m.Called(ctx, request.Msg)
	return nil, args.Error(0)
}

func (m *mockAgentClient) StopAgent(ctx context.Context, request *connect.Request[agentv1.StopAgentRequest]) (*connect.Response[agentv1.StopAgentResponse], error) {
	args := m.Called(ctx, request.Msg.GetAgentId())
	return nil, args.Error(0)
}

func (m *mockAgentClient) ResumeProject(ctx context.Context, request *connect.Request[agentv1.ResumeProjectRequest]) (*connect.Response[agentv1.ResumeProjectResponse], error) {
	args := m.Called(ctx, request.Msg.GetProject())
	response, _ := args.Get(0).(*connect.Response[agentv1.ResumeProjectResponse])
	return response, args.Error(1)
}

func (m *mockAgentClient) StreamOutput(ctx context.Context, request *connect.Request[agentv1.StreamOutputRequest]) (*connect.ServerStreamForClient[agentv1.StreamOutputResponse], error) {
	args := m.Called(ctx, request.Msg.GetAgentId())
	return nil, args.Error(0)
}

func (m *mockAgentClient) ListBoards(ctx context.Context, request *connect.Request[agentv1.ListBoardsRequest]) (*connect.Response[agentv1.ListBoardsResponse], error) {
	args := m.Called(ctx, request.Msg.GetProjectId())
	response, _ := args.Get(0).(*connect.Response[agentv1.ListBoardsResponse])
	return response, args.Error(1)
}

func (m *mockAgentClient) OpenBoard(ctx context.Context, request *connect.Request[agentv1.OpenBoardRequest]) (*connect.Response[agentv1.OpenBoardResponse], error) {
	args := m.Called(ctx, request.Msg)
	response, _ := args.Get(0).(*connect.Response[agentv1.OpenBoardResponse])
	return response, args.Error(1)
}

func (m *mockAgentClient) CloseBoard(ctx context.Context, request *connect.Request[agentv1.CloseBoardRequest]) (*connect.Response[agentv1.CloseBoardResponse], error) {
	args := m.Called(ctx, request.Msg)
	return nil, args.Error(0)
}

type mockWorktreeClient struct {
	mock.Mock
	worktreev1connect.WorktreeServiceClient
}

func (m *mockWorktreeClient) ListWorktrees(ctx context.Context, request *connect.Request[worktreev1.ListWorktreesRequest]) (*connect.Response[worktreev1.ListWorktreesResponse], error) {
	args := m.Called(ctx, request.Msg.GetProject())
	response, _ := args.Get(0).(*connect.Response[worktreev1.ListWorktreesResponse])
	return response, args.Error(1)
}

func (m *mockWorktreeClient) MergeWorktree(ctx context.Context, request *connect.Request[worktreev1.MergeWorktreeRequest]) (*connect.Response[worktreev1.MergeWorktreeResponse], error) {
	args := m.Called(ctx, request.Msg)
	response, _ := args.Get(0).(*connect.Response[worktreev1.MergeWorktreeResponse])
	return response, args.Error(1)
}

func (m *mockWorktreeClient) ListRemovalRequests(ctx context.Context, _ *connect.Request[worktreev1.ListRemovalRequestsRequest]) (*connect.Response[worktreev1.ListRemovalRequestsResponse], error) {
	args := m.Called(ctx)
	response, _ := args.Get(0).(*connect.Response[worktreev1.ListRemovalRequestsResponse])
	return response, args.Error(1)
}

func (m *mockWorktreeClient) AnswerRemovalRequest(ctx context.Context, request *connect.Request[worktreev1.AnswerRemovalRequestRequest]) (*connect.Response[worktreev1.AnswerRemovalRequestResponse], error) {
	return nil, m.Called(ctx, request.Msg.GetRequestId(), request.Msg.GetApproved()).Error(0)
}

type mockMessageClient struct {
	mock.Mock
	orchestratorv1connect.MessageServiceClient
}

func (m *mockMessageClient) ListRateLimitWarnings(ctx context.Context, _ *connect.Request[orchestratorv1.ListRateLimitWarningsRequest]) (*connect.Response[orchestratorv1.ListRateLimitWarningsResponse], error) {
	args := m.Called(ctx)
	response, _ := args.Get(0).(*connect.Response[orchestratorv1.ListRateLimitWarningsResponse])
	return response, args.Error(1)
}

func (m *mockMessageClient) ListMessages(ctx context.Context, request *connect.Request[orchestratorv1.ListMessagesRequest]) (*connect.Response[orchestratorv1.ListMessagesResponse], error) {
	args := m.Called(ctx, request.Msg.GetProject())
	response, _ := args.Get(0).(*connect.Response[orchestratorv1.ListMessagesResponse])
	return response, args.Error(1)
}

func (m *mockMessageClient) ClearRateLimitWarning(ctx context.Context, request *connect.Request[orchestratorv1.ClearRateLimitWarningRequest]) (*connect.Response[orchestratorv1.ClearRateLimitWarningResponse], error) {
	return nil, m.Called(ctx, request.Msg.GetProject()).Error(0)
}

func (m *mockAgentClient) FreezeProjects(ctx context.Context, request *connect.Request[agentv1.FreezeProjectsRequest]) (*connect.Response[agentv1.FreezeProjectsResponse], error) {
	return nil, m.Called(ctx, request.Msg).Error(0)
}

func (m *mockAgentClient) ThawProjects(ctx context.Context, request *connect.Request[agentv1.ThawProjectsRequest]) (*connect.Response[agentv1.ThawProjectsResponse], error) {
	return nil, m.Called(ctx, request.Msg).Error(0)
}

func (m *mockAgentClient) SendInput(ctx context.Context, request *connect.Request[agentv1.SendInputRequest]) (*connect.Response[agentv1.SendInputResponse], error) {
	return nil, m.Called(ctx, request.Msg.GetAgentId(), request.Msg.GetData()).Error(0)
}

func (m *mockAgentClient) ResizeAgent(ctx context.Context, request *connect.Request[agentv1.ResizeAgentRequest]) (*connect.Response[agentv1.ResizeAgentResponse], error) {
	return nil, m.Called(ctx, request.Msg.GetAgentId(), request.Msg.GetSize().GetColumns(), request.Msg.GetSize().GetRows()).Error(0)
}

func newProxyWithMocks() (*DaemonProxy, *mockProjectClient, *mockAgentClient, *mockWorktreeClient) {
	projects, agents, worktrees, messages := new(mockProjectClient), new(mockAgentClient), new(mockWorktreeClient), new(mockMessageClient)
	messages.On("ListRateLimitWarnings", mock.Anything).Return(connect.NewResponse(&orchestratorv1.ListRateLimitWarningsResponse{}), nil).Maybe()
	worktrees.On("ListRemovalRequests", mock.Anything).Return(connect.NewResponse(&worktreev1.ListRemovalRequestsResponse{}), nil).Maybe()
	return &DaemonProxy{projects: projects, agents: agents, worktrees: worktrees, messages: messages, clock: time.Now}, projects, agents, worktrees
}

func TestDaemonProxy_RemovalRequests(t *testing.T) {
	overviewWith := func(response *connect.Response[worktreev1.ListRemovalRequestsResponse], err error) (window.WindowOverviewDto, error) {
		proxy, projects, agents, worktrees := newProxyWithMocks()
		projects.On("ListProjects", mock.Anything).Return(connect.NewResponse(&projectv1.ListProjectsResponse{Projects: []*projectv1.Project{{ProjectId: "p1", Name: "alpha"}}}), nil)
		agents.On("ListAgents", mock.Anything).Return(connect.NewResponse(&agentv1.ListAgentsResponse{}), nil)
		worktrees.ExpectedCalls = nil
		worktrees.On("ListRemovalRequests", mock.Anything).Return(response, err)
		return proxy.Overview(context.Background())
	}

	t.Run("They are mapped with the name of their Project", func(t *testing.T) {
		snapshot, err := overviewWith(connect.NewResponse(&worktreev1.ListRemovalRequestsResponse{Requests: []*worktreev1.RemovalRequest{{
			RequestId: "r1", AgentName: "lead", LostFiles: []string{"a.go"}, LosesUnmergedCommits: true,
			Worktree: &worktreev1.Worktree{ProjectId: "p1", Branch: "cajex/coder", CheckoutPath: "/trees/coder"},
		}}}), nil)

		require.NoError(t, err)
		assert.Equal(t, []window.RemovalRequestDto{{
			RequestID: "r1", AgentName: "lead", ProjectName: "alpha", Branch: "cajex/coder", CheckoutPath: "/trees/coder",
			LostFiles: []string{"a.go"}, LosesUnmergedCommits: true,
		}}, snapshot.RemovalRequests)
	})
	t.Run("An older Daemon that does not know them still gives a snapshot", func(t *testing.T) {
		snapshot, err := overviewWith(nil, connect.NewError(connect.CodeUnimplemented, errors.New("404")))

		require.NoError(t, err)
		assert.Len(t, snapshot.Projects, 1)
		assert.Empty(t, snapshot.RemovalRequests)
	})
	t.Run("A failing list fails the snapshot", func(t *testing.T) {
		_, err := overviewWith(nil, connect.NewError(connect.CodeInternal, errors.New("internal error")))

		assert.Error(t, err)
	})
	t.Run("The answer reaches the Daemon", func(t *testing.T) {
		proxy, _, _, worktrees := newProxyWithMocks()
		worktrees.On("AnswerRemovalRequest", mock.Anything, "r1", true).Return(nil).Once()

		require.NoError(t, proxy.AnswerRemoval(context.Background(), "r1", true))
		worktrees.AssertExpectations(t)
	})
}

func TestDaemonProxy_ListMessages(t *testing.T) {
	messages := new(mockMessageClient)
	proxy := &DaemonProxy{messages: messages}
	messages.On("ListMessages", mock.Anything, "p1").Return(connect.NewResponse(&orchestratorv1.ListMessagesResponse{Messages: []*orchestratorv1.ProjectMessage{
		{SenderAgentId: "a", SenderName: "A", RecipientAgentId: "b", RecipientName: "B", Kind: orchestratorv1.MessageKind_MESSAGE_KIND_MESSAGE, Body: "hi", SentAtUnixMilli: 1},
		{SenderAgentId: "b", Kind: orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT},
		{SenderAgentId: "b", Kind: orchestratorv1.MessageKind_MESSAGE_KIND_QUIET_NOTICE},
		{SenderAgentId: "b", Kind: orchestratorv1.MessageKind_MESSAGE_KIND_REPLY}, {SenderAgentId: "b", Kind: orchestratorv1.MessageKind_MESSAGE_KIND_NOTE},
		{SenderAgentId: "b", Kind: orchestratorv1.MessageKind_MESSAGE_KIND_WAKE_FAILURE_NOTICE}, {SenderAgentId: "b", Kind: orchestratorv1.MessageKind(99)},
	}}), nil).Once()

	listed, err := proxy.ListMessages(context.Background(), "p1")

	require.NoError(t, err)
	assert.Equal(t, []window.MessageDto{
		{SenderAgentID: "a", SenderName: "A", RecipientAgentID: "b", RecipientName: "B", Kind: "request", Body: "hi", SentAtUnixMilli: 1},
		{SenderAgentID: "b", Kind: "report"}, {SenderAgentID: "b", Kind: "quiet"},
		{SenderAgentID: "b", Kind: "reply"}, {SenderAgentID: "b", Kind: "note"}, {SenderAgentID: "b", Kind: "cannot be woken"}, {SenderAgentID: "b"},
	}, listed)

	messages.On("ListMessages", mock.Anything, "p1").Return(nil, connect.NewError(connect.CodeUnavailable, errors.New("down")))
	_, err = proxy.ListMessages(context.Background(), "p1")
	assert.Error(t, err)
}

func TestDaemonProxy_Overview(t *testing.T) {
	exitCode := int32(3)
	projectsResponse := connect.NewResponse(&projectv1.ListProjectsResponse{Projects: []*projectv1.Project{{ProjectId: "p1", Name: "alpha", RootPath: "/alpha", Open: true, CurrentBranch: "main"}}})
	agentsResponse := connect.NewResponse(&agentv1.ListAgentsResponse{Agents: []*agentv1.Agent{
		{AgentId: "b", ProjectId: "p1", Name: "second", Status: agentv1.AgentStatus_AGENT_STATUS_EXITED, ExitCode: &exitCode, ExitReason: agentv1.ExitReason_EXIT_REASON_DAEMON_STOPPED, Resumable: true, CreatedAtUnixMilli: 20, WorkingDirectory: "/alpha", ExitedAtUnixMilli: 99, UnsupportedProgram: true},
		{AgentId: "a", ProjectId: "p1", Name: "first", Status: agentv1.AgentStatus_AGENT_STATUS_RUNNING, CreatedAtUnixMilli: 10, ReceivesTurnReminders: true},
		{AgentId: "c", ProjectId: "p1", ParentAgentId: "b", Name: "third", Status: agentv1.AgentStatus_AGENT_STATUS_STARTING, CreatedAtUnixMilli: 10},
		{AgentId: "d", ProjectId: "p1", Name: "fourth", Status: agentv1.AgentStatus_AGENT_STATUS_RUNNING, CreatedAtUnixMilli: 30, TurnReminder: true},
	}})
	unavailable := connect.NewError(connect.CodeUnavailable, errors.New("down"))

	tests := []struct {
		name          string
		setup         func(*mockProjectClient, *mockAgentClient)
		expectedError error
	}{
		{
			name: "Projects and agents are mapped, and nothing of one project is asked for",
			setup: func(p *mockProjectClient, a *mockAgentClient) {
				p.On("ListProjects", mock.Anything).Return(projectsResponse, nil)
				a.On("ListAgents", mock.Anything).Return(agentsResponse, nil)
			},
		},
		{
			name: "A lost Daemon while listing projects fails the overview", expectedError: rpcerror.ErrUnreachable,
			setup: func(p *mockProjectClient, _ *mockAgentClient) {
				p.On("ListProjects", mock.Anything).Return(nil, unavailable)
			},
		},
		{
			name: "A lost Daemon while listing agents fails the overview", expectedError: rpcerror.ErrUnreachable,
			setup: func(p *mockProjectClient, a *mockAgentClient) {
				p.On("ListProjects", mock.Anything).Return(projectsResponse, nil)
				a.On("ListAgents", mock.Anything).Return(nil, unavailable)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxy, projects, agents, _ := newProxyWithMocks()
			tt.setup(projects, agents)

			overview, err := proxy.Overview(context.Background())

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []window.ProjectDto{{ProjectID: "p1", Name: "alpha", RootPath: "/alpha", Open: true, CurrentBranch: "main"}}, overview.Projects)
			assert.Equal(t, "/alpha", overview.Agents[0].WorkingDirectory)
			assert.Equal(t, int64(99), overview.Agents[0].ExitedAtUnixMilli)
			assert.True(t, overview.Agents[0].Resumable)
			assert.Equal(t, window.ExitReasonDaemonStopped, overview.Agents[0].ExitReason)
			assert.Equal(t, "unsupported program", overview.Agents[0].Note())
			for _, listed := range overview.Agents[1:] {
				if listed.AgentID == "a" || listed.AgentID == "d" {
					assert.Empty(t, listed.Note(), "an agent with Turn Reminders has no note, also when an older Daemon says it with the old name")
				} else {
					assert.Equal(t, "no turn reminder", listed.Note())
				}
			}
			agentIDs := make([]string, len(overview.Agents))
			for index, agent := range overview.Agents {
				agentIDs[index] = agent.AgentID
			}
			assert.Equal(t, []string{"b", "a", "c", "d"}, agentIDs, "the Daemon's order is kept")
			assert.Equal(t, window.AgentStatusExited, overview.Agents[0].Status)
			assert.Equal(t, window.AgentStatusRunning, overview.Agents[1].Status)
			assert.Equal(t, window.AgentStatusStarting, overview.Agents[2].Status)
			require.NotNil(t, overview.Agents[0].ExitCode)
			assert.Equal(t, 3, *overview.Agents[0].ExitCode)
			assert.Nil(t, overview.Agents[1].ExitCode)
			assert.Equal(t, []string{"", "", "b"}, []string{overview.Agents[0].ParentAgentID, overview.Agents[1].ParentAgentID, overview.Agents[2].ParentAgentID})
		})
	}
}

func TestDaemonProxy_ProjectDetails(t *testing.T) {
	worktreesResponse := connect.NewResponse(&worktreev1.ListWorktreesResponse{Worktrees: []*worktreev1.Worktree{{
		WorktreeId: "wt-1", OwnerName: "auth-worker", Branch: "cajex/x", CheckoutPath: "/alpha/.worktrees/wt-1", RepositoryPlace: "api",
	}}})
	repositoriesResponse := connect.NewResponse(&projectv1.ListProjectRepositoriesResponse{Repositories: []*projectv1.ProjectRepository{{Place: "api", Folder: "/alpha/api"}}})
	boardsResponse := connect.NewResponse(&agentv1.ListBoardsResponse{Boards: []*agentv1.Board{
		{BoardId: "brd-0", ProjectId: "p1", Name: "lead"},
		{BoardId: "brd-1", ProjectId: "p1", Name: "search"},
	}})
	unavailable := connect.NewError(connect.CodeUnavailable, errors.New("down"))
	mappedBoards := []window.BoardDto{{ID: "brd-0", Name: "lead"}, {ID: "brd-1", Name: "search"}}

	tests := []struct {
		name           string
		repository     string
		setup          func(*mockProjectClient, *mockAgentClient, *mockWorktreeClient)
		expectedError  error
		expectedBoards []window.BoardDto
		expectedWts    []window.WorktreeDto
		expectedRepos  []window.RepositoryDto
	}{
		{
			name: "Boards, worktrees and repositories are mapped", repository: "p1",
			setup: func(p *mockProjectClient, a *mockAgentClient, w *mockWorktreeClient) {
				a.On("ListBoards", mock.Anything, "p1").Return(boardsResponse, nil)
				w.On("ListWorktrees", mock.Anything, "p1").Return(worktreesResponse, nil)
				p.On("ListProjectRepositories", mock.Anything, "p1").Return(repositoriesResponse, nil)
			},
			expectedBoards: mappedBoards,
			expectedWts:    []window.WorktreeDto{{WorktreeID: "wt-1", OwnerName: "auth-worker", Branch: "cajex/x", CheckoutPath: "/alpha/.worktrees/wt-1", RepositoryPlace: "api"}},
			expectedRepos:  []window.RepositoryDto{{Place: "api", Folder: "/alpha/api"}},
		},
		{
			name: "Repositories the Daemon cannot find leave the repositories empty", repository: "p1",
			expectedBoards: mappedBoards,
			setup: func(p *mockProjectClient, a *mockAgentClient, w *mockWorktreeClient) {
				a.On("ListBoards", mock.Anything, "p1").Return(boardsResponse, nil)
				w.On("ListWorktrees", mock.Anything, "p1").Return(connect.NewResponse(&worktreev1.ListWorktreesResponse{}), nil)
				p.On("ListProjectRepositories", mock.Anything, "p1").Return(nil, connect.NewError(connect.CodeNotFound, errors.New("project not found")))
			},
		},
		{
			name: "A lost Daemon while finding repositories fails the details", repository: "p1", expectedError: rpcerror.ErrUnreachable,
			setup: func(p *mockProjectClient, a *mockAgentClient, w *mockWorktreeClient) {
				a.On("ListBoards", mock.Anything, "p1").Return(boardsResponse, nil)
				w.On("ListWorktrees", mock.Anything, "p1").Return(worktreesResponse, nil)
				p.On("ListProjectRepositories", mock.Anything, "p1").Return(nil, unavailable)
			},
		},
		{
			name: "A worktree listing the Daemon refuses leaves the worktrees empty", repository: "gone",
			setup: func(p *mockProjectClient, a *mockAgentClient, w *mockWorktreeClient) {
				a.On("ListBoards", mock.Anything, "gone").Return(nil, connect.NewError(connect.CodeNotFound, errors.New("project not found")))
				w.On("ListWorktrees", mock.Anything, "gone").Return(nil, connect.NewError(connect.CodeNotFound, errors.New("project not found")))
			},
		},
		{
			name: "A lost Daemon while listing worktrees fails the details", repository: "p1", expectedError: rpcerror.ErrUnreachable,
			setup: func(p *mockProjectClient, a *mockAgentClient, w *mockWorktreeClient) {
				a.On("ListBoards", mock.Anything, "p1").Return(boardsResponse, nil)
				w.On("ListWorktrees", mock.Anything, "p1").Return(nil, unavailable)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxy, projects, agents, worktrees := newProxyWithMocks()
			tt.setup(projects, agents, worktrees)

			details, err := proxy.ProjectDetails(context.Background(), tt.repository)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedBoards, details.Boards)
			assert.Equal(t, tt.repository, details.ProjectID)
			assert.Equal(t, tt.expectedWts, details.Worktrees)
			assert.Equal(t, tt.expectedRepos, details.Repositories)
			assert.Equal(t, tt.expectedRepos != nil, details.RepositoriesKnown)
		})
	}
}

func TestDaemonProxy_ProjectDetails_RepositoriesAreSearchedOnASlowCadence(t *testing.T) {
	found := func(place string) *connect.Response[projectv1.ListProjectRepositoriesResponse] {
		return connect.NewResponse(&projectv1.ListProjectRepositoriesResponse{Repositories: []*projectv1.ProjectRepository{{Place: place, Folder: "/w/" + place}}})
	}
	proxy, projects, agents, worktrees := newProxyWithMocks()
	clock := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	proxy.clock = func() time.Time { return clock }
	agents.On("ListBoards", mock.Anything, mock.Anything).Return(connect.NewResponse(&agentv1.ListBoardsResponse{}), nil)
	worktrees.On("ListWorktrees", mock.Anything, mock.Anything).Return(connect.NewResponse(&worktreev1.ListWorktreesResponse{}), nil)
	projects.On("ListProjectRepositories", mock.Anything, "p1").Return(found("backend"), nil).Once()
	projects.On("ListProjectRepositories", mock.Anything, "p2").Return(found("other"), nil).Once()
	projects.On("ListProjectRepositories", mock.Anything, "p1").Return(found("frontend"), nil).Once()
	projects.On("ListProjectRepositories", mock.Anything, "p1").Return(nil, connect.NewError(connect.CodeInternal, errors.New("walk failed"))).Once()
	places := func(projectID string) []string {
		details, err := proxy.ProjectDetails(context.Background(), projectID)
		require.NoError(t, err)
		listed := []string{}
		for _, repository := range details.Repositories {
			listed = append(listed, repository.Place)
		}
		return listed
	}

	assert.Equal(t, []string{"backend"}, places("p1"), "the first look searches")
	clock = clock.Add(29 * time.Second)
	assert.Equal(t, []string{"backend"}, places("p1"), "within 30 s the last search is shown")
	assert.Equal(t, []string{"other"}, places("p2"), "another project searches at once")
	assert.Equal(t, []string{"frontend"}, places("p1"), "coming back to a project searches again")
	clock = clock.Add(31 * time.Second)
	assert.Equal(t, []string{"frontend"}, places("p1"), "a failing search keeps the last one found")
	projects.AssertExpectations(t)
}

func TestDaemonProxy_Boards(t *testing.T) {
	proxy, _, agents, _ := newProxyWithMocks()
	agents.On("OpenBoard", mock.Anything, &agentv1.OpenBoardRequest{ProjectId: "p1", Name: "release"}).
		Return(connect.NewResponse(&agentv1.OpenBoardResponse{Board: &agentv1.Board{BoardId: "brd-1", ProjectId: "p1", Name: "release"}}), nil)
	agents.On("CloseBoard", mock.Anything, &agentv1.CloseBoardRequest{ProjectId: "p1", BoardId: "brd-1"}).
		Return(nil)

	opened, err := proxy.OpenBoard(context.Background(), "p1", "release")
	require.NoError(t, err)
	assert.Equal(t, window.BoardDto{ID: "brd-1", Name: "release"}, opened)

	require.NoError(t, proxy.CloseBoard(context.Background(), "p1", "brd-1"))
	agents.AssertExpectations(t)
}

func TestDaemonProxy_Actions(t *testing.T) {
	refusal := connect.NewError(connect.CodeFailedPrecondition, errors.New("folder is not a repository"))

	tests := []struct {
		name          string
		call          func(*DaemonProxy) error
		setup         func(*mockProjectClient, *mockAgentClient)
		expectedError string
	}{
		{"Register with a name", func(p *DaemonProxy) error {
			return p.RegisterProject(context.Background(), window.RegisterProjectDto{Path: "/g", Name: "gamma"})
		}, func(pc *mockProjectClient, _ *mockAgentClient) {
			name := "gamma"
			pc.On("RegisterProject", mock.Anything, &projectv1.RegisterProjectRequest{Path: "/g", Name: &name}).Return(nil)
		}, ""},
		{"Register without a name leaves it unset", func(p *DaemonProxy) error {
			return p.RegisterProject(context.Background(), window.RegisterProjectDto{Path: "/g"})
		}, func(pc *mockProjectClient, _ *mockAgentClient) {
			pc.On("RegisterProject", mock.Anything, &projectv1.RegisterProjectRequest{Path: "/g"}).Return(nil)
		}, ""},
		{"A refusal keeps only the Daemon's reason", func(p *DaemonProxy) error {
			return p.RegisterProject(context.Background(), window.RegisterProjectDto{Path: "/x"})
		}, func(pc *mockProjectClient, _ *mockAgentClient) {
			pc.On("RegisterProject", mock.Anything, mock.Anything).Return(refusal)
		}, "folder is not a repository"},
		{"Open", func(p *DaemonProxy) error { return p.OpenProject(context.Background(), "p1") }, func(pc *mockProjectClient, _ *mockAgentClient) {
			pc.On("OpenProject", mock.Anything, "p1").Return(nil)
		}, ""},
		{"Close", func(p *DaemonProxy) error { return p.CloseProject(context.Background(), "p1") }, func(pc *mockProjectClient, _ *mockAgentClient) {
			pc.On("CloseProject", mock.Anything, "p1").Return(nil)
		}, ""},
		{"Start", func(p *DaemonProxy) error {
			return p.StartAgent(context.Background(), window.StartAgentDto{ProjectID: "p1", WorkingDirectory: "/a", Command: "codex", Args: []string{"--search"}, PermissionLevel: "approve_edits"})
		}, func(_ *mockProjectClient, ac *mockAgentClient) {
			ac.On("StartAgent", mock.Anything, &agentv1.StartAgentRequest{ProjectId: "p1", WorkingDirectory: "/a", Command: "codex", Args: []string{"--search"}, PermissionLevel: "approve_edits"}).Return(nil)
		}, ""},
		{"Stop", func(p *DaemonProxy) error { return p.StopAgent(context.Background(), "a1") }, func(_ *mockProjectClient, ac *mockAgentClient) {
			ac.On("StopAgent", mock.Anything, "a1").Return(nil)
		}, ""},
		{"Send input types the bytes into the agent", func(p *DaemonProxy) error {
			return p.SendInput(context.Background(), "a1", []byte("hi\r"))
		}, func(_ *mockProjectClient, ac *mockAgentClient) {
			ac.On("SendInput", mock.Anything, "a1", []byte("hi\r")).Return(nil)
		}, ""},
		{"Resize gives the agent's terminal the size", func(p *DaemonProxy) error {
			return p.ResizeAgent(context.Background(), "a1", 158, 42)
		}, func(_ *mockProjectClient, ac *mockAgentClient) {
			ac.On("ResizeAgent", mock.Anything, "a1", uint32(158), uint32(42)).Return(nil)
		}, ""},
		{"A resize the Daemon refuses keeps only its reason", func(p *DaemonProxy) error {
			return p.ResizeAgent(context.Background(), "a1", 10, 10)
		}, func(_ *mockProjectClient, ac *mockAgentClient) {
			ac.On("ResizeAgent", mock.Anything, "a1", uint32(10), uint32(10)).Return(connect.NewError(connect.CodeFailedPrecondition, errors.New("agent is not running")))
		}, "agent is not running"},
		{"A stream that cannot start is an error", func(p *DaemonProxy) error {
			return p.StreamOutput(context.Background(), "a1", func([]byte) {})
		}, func(_ *mockProjectClient, ac *mockAgentClient) {
			ac.On("StreamOutput", mock.Anything, "a1").Return(connect.NewError(connect.CodeNotFound, errors.New("agent not found")))
		}, "agent not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxy, projects, agents, _ := newProxyWithMocks()
			tt.setup(projects, agents)

			err := tt.call(proxy)

			if tt.expectedError == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tt.expectedError)
			}
		})
	}
}

func TestDaemonProxy_UnreachableSocket(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "none.sock")
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	proxy := NewDaemonProxy(&http.Client{Transport: transport}, "http://cajex")

	_, err := proxy.Overview(context.Background())

	assert.ErrorIs(t, err, rpcerror.ErrUnreachable)
}

func TestDaemonProxy_MergeWorktree(t *testing.T) {
	tests := []struct {
		name          string
		response      *worktreev1.MergeWorktreeResponse
		err           error
		expected      window.MergeOutcomeDto
		expectedError string
	}{
		{
			name:     "Success: a merge keeps the worktree and reports the base branch and the change",
			response: &worktreev1.MergeWorktreeResponse{Outcome: worktreev1.MergeOutcome_MERGE_OUTCOME_MERGED, BaseBranch: "main", MergedCommit: "abc123"},
			expected: window.MergeOutcomeDto{Merged: true, BaseBranch: "main", MergedCommit: "abc123"},
		},
		{
			name:     "Fail: a conflict is an outcome with its files",
			response: &worktreev1.MergeWorktreeResponse{Outcome: worktreev1.MergeOutcome_MERGE_OUTCOME_CONFLICT, BaseBranch: "main", ConflictingPaths: []string{"a.go", "b.go"}},
			expected: window.MergeOutcomeDto{BaseBranch: "main", ConflictingPaths: []string{"a.go", "b.go"}},
		},
		{
			name:          "Fail: a refusal keeps only the Daemon's reason",
			err:           connect.NewError(connect.CodeFailedPrecondition, errors.New("nothing to merge")),
			expectedError: "nothing to merge",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			worktrees := new(mockWorktreeClient)
			var response *connect.Response[worktreev1.MergeWorktreeResponse]
			if tt.response != nil {
				response = connect.NewResponse(tt.response)
			}
			worktrees.On("MergeWorktree", mock.Anything, &worktreev1.MergeWorktreeRequest{WorktreeId: "wt-1"}).Return(response, tt.err)
			proxy := &DaemonProxy{worktrees: worktrees}

			outcome, err := proxy.MergeWorktree(context.Background(), "wt-1")

			if tt.expectedError != "" {
				assert.EqualError(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, outcome)
		})
	}
}

type mockAgentProgramClient struct {
	mock.Mock
	agentprogramv1connect.AgentProgramServiceClient
}

func (m *mockAgentProgramClient) ListAgentPrograms(ctx context.Context, request *connect.Request[agentprogramv1.ListAgentProgramsRequest]) (*connect.Response[agentprogramv1.ListAgentProgramsResponse], error) {
	args := m.Called(ctx)
	response, _ := args.Get(0).(*connect.Response[agentprogramv1.ListAgentProgramsResponse])
	return response, args.Error(1)
}

func TestDaemonProxy_ListAgentPrograms(t *testing.T) {
	t.Run("the programs are mapped in order", func(t *testing.T) {
		programs := new(mockAgentProgramClient)
		programs.On("ListAgentPrograms", mock.Anything).Return(connect.NewResponse(&agentprogramv1.ListAgentProgramsResponse{Programs: []*agentprogramv1.AgentProgram{
			{Id: "claude-code", DisplayName: "Claude Code", Installed: true, OfferedLevels: []string{"auto"}, IsDefault: true, Wake: "woken", WasWakeTried: true},
			{Id: "junie", DisplayName: "Junie", OfferedLevels: []string{"approve_edits"}, Wake: "not_woken"},
			{Id: "codex", DisplayName: "Told by an older Daemon", Default: true, WakeTried: true},
		}}), nil)

		listed, err := (&DaemonProxy{programs: programs}).ListAgentPrograms(context.Background())

		require.NoError(t, err)
		assert.Equal(t, []window.AgentProgramDto{
			{ID: "claude-code", DisplayName: "Claude Code", Installed: true, OfferedLevels: []string{"auto"}, IsDefault: true, WakesIdleAgents: true, WasWakeTried: true},
			{ID: "junie", DisplayName: "Junie", OfferedLevels: []string{"approve_edits"}},
			{ID: "codex", DisplayName: "Told by an older Daemon", IsDefault: true, WasWakeTried: true},
		}, listed)
	})
	t.Run("a lost Daemon is unreachable", func(t *testing.T) {
		programs := new(mockAgentProgramClient)
		programs.On("ListAgentPrograms", mock.Anything).Return(nil, connect.NewError(connect.CodeUnavailable, errors.New("down")))

		_, err := (&DaemonProxy{programs: programs}).ListAgentPrograms(context.Background())

		assert.ErrorIs(t, err, rpcerror.ErrUnreachable)
	})
}

func TestDaemonProxy_ResumeProjectAndUnregisterProject(t *testing.T) {
	t.Run("ResumeProject forwards the project id, maps outcomes and maps errors", func(t *testing.T) {
		proxy, _, agents, _ := newProxyWithMocks()
		agents.On("ResumeProject", mock.Anything, "p1").Return(connect.NewResponse(&agentv1.ResumeProjectResponse{
			Agents: []*agentv1.ResumedAgent{
				{Agent: &agentv1.Agent{AgentId: "a1", Name: "lead"}, Outcome: agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED},
				{Agent: &agentv1.Agent{AgentId: "a2", Name: "coder", QueuePosition: 1}, Outcome: agentv1.ResumeOutcome_RESUME_OUTCOME_QUEUED},
				{Agent: &agentv1.Agent{AgentId: "a3", Name: "rev"}, Outcome: agentv1.ResumeOutcome_RESUME_OUTCOME_NOT_RESUMABLE, Reason: "aider cannot be resumed"},
			},
		}), nil).Once()
		agents.On("ResumeProject", mock.Anything, "p2").Return(nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the project is not open"))).Once()

		got, err := proxy.ResumeProject(context.Background(), "p1")
		require.NoError(t, err)
		assert.Equal(t, window.ResumeProjectDto{Agents: []window.ResumedAgentDto{
			{AgentID: "a1", Name: "lead", Outcome: window.ResumeOutcomeResumed},
			{AgentID: "a2", Name: "coder", Outcome: window.ResumeOutcomeQueued, QueuePosition: 1},
			{AgentID: "a3", Name: "rev", Outcome: window.ResumeOutcomeNotResumable, Reason: "aider cannot be resumed"},
		}}, got)

		_, err = proxy.ResumeProject(context.Background(), "p2")
		assert.EqualError(t, err, "the project is not open")
		agents.AssertExpectations(t)
	})
	t.Run("UnregisterProject forwards the project id and maps errors", func(t *testing.T) {
		proxy, projects, _, _ := newProxyWithMocks()
		projects.On("UnregisterProject", mock.Anything, "p1").Return(nil).Once()
		projects.On("UnregisterProject", mock.Anything, "p2").Return(connect.NewError(connect.CodeFailedPrecondition, errors.New("project p2 still has active agents; stop them first"))).Once()

		assert.NoError(t, proxy.UnregisterProject(context.Background(), "p1"))
		assert.EqualError(t, proxy.UnregisterProject(context.Background(), "p2"), "project p2 still has active agents; stop them first")
		projects.AssertExpectations(t)
	})
}
