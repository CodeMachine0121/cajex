package client

import (
	"context"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
	"github.com/CodeMachine0121/cajex/tui/workspace"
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

func (m *mockAgentClient) StreamOutput(ctx context.Context, request *connect.Request[agentv1.StreamOutputRequest]) (*connect.ServerStreamForClient[agentv1.StreamOutputResponse], error) {
	args := m.Called(ctx, request.Msg.GetAgentId())
	return nil, args.Error(0)
}

type mockWorktreeClient struct {
	mock.Mock
	worktreev1connect.WorktreeServiceClient
}

func (m *mockWorktreeClient) ListWorktrees(ctx context.Context, request *connect.Request[worktreev1.ListWorktreesRequest]) (*connect.Response[worktreev1.ListWorktreesResponse], error) {
	args := m.Called(ctx, request.Msg.GetRepositoryPath())
	response, _ := args.Get(0).(*connect.Response[worktreev1.ListWorktreesResponse])
	return response, args.Error(1)
}

func (m *mockWorktreeClient) MergeWorktree(ctx context.Context, request *connect.Request[worktreev1.MergeWorktreeRequest]) (*connect.Response[worktreev1.MergeWorktreeResponse], error) {
	args := m.Called(ctx, request.Msg)
	response, _ := args.Get(0).(*connect.Response[worktreev1.MergeWorktreeResponse])
	return response, args.Error(1)
}

func (m *mockWorktreeClient) DiffWorktree(ctx context.Context, request *connect.Request[worktreev1.DiffWorktreeRequest]) (*connect.Response[worktreev1.DiffWorktreeResponse], error) {
	args := m.Called(ctx, request.Msg.GetWorktreeId())
	response, _ := args.Get(0).(*connect.Response[worktreev1.DiffWorktreeResponse])
	return response, args.Error(1)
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
	return &DaemonProxy{projects: projects, agents: agents, worktrees: worktrees, messages: messages}, projects, agents, worktrees
}

func TestDaemonProxy_Snapshot(t *testing.T) {
	exitCode := int32(3)
	projectsResponse := connect.NewResponse(&projectv1.ListProjectsResponse{Projects: []*projectv1.Project{{ProjectId: "p1", Name: "alpha", RootPath: "/alpha", Open: true, CurrentBranch: "main"}}})
	agentsResponse := connect.NewResponse(&agentv1.ListAgentsResponse{Agents: []*agentv1.Agent{
		{AgentId: "b", ProjectId: "p1", Name: "second", Status: agentv1.AgentStatus_AGENT_STATUS_EXITED, ExitCode: &exitCode, CreatedAtUnixMilli: 20, WorkingDirectory: "/alpha", ExitedAtUnixMilli: 99},
		{AgentId: "a", ProjectId: "p1", Name: "first", Status: agentv1.AgentStatus_AGENT_STATUS_RUNNING, CreatedAtUnixMilli: 10},
		{AgentId: "c", ProjectId: "p1", ParentAgentId: "b", Name: "third", Status: agentv1.AgentStatus_AGENT_STATUS_STARTING, CreatedAtUnixMilli: 10},
	}})
	worktreesResponse := connect.NewResponse(&worktreev1.ListWorktreesResponse{Worktrees: []*worktreev1.Worktree{{WorktreeId: "wt-1", OwnerName: "auth-worker", Branch: "cajex/x", CheckoutPath: "/alpha/.worktrees/wt-1"}}})
	unavailable := connect.NewError(connect.CodeUnavailable, errors.New("down"))

	tests := []struct {
		name          string
		repository    string
		setup         func(*mockProjectClient, *mockAgentClient, *mockWorktreeClient)
		expectedError error
		expectedWts   []workspace.WorktreeDto
	}{
		{
			name: "Projects, agents ordered by creation, and worktrees are mapped", repository: "/alpha",
			setup: func(p *mockProjectClient, a *mockAgentClient, w *mockWorktreeClient) {
				p.On("ListProjects", mock.Anything).Return(projectsResponse, nil)
				a.On("ListAgents", mock.Anything).Return(agentsResponse, nil)
				w.On("ListWorktrees", mock.Anything, "/alpha").Return(worktreesResponse, nil)
			},
			expectedWts: []workspace.WorktreeDto{{WorktreeID: "wt-1", OwnerName: "auth-worker", Branch: "cajex/x", CheckoutPath: "/alpha/.worktrees/wt-1"}},
		},
		{
			name: "Without a repository no worktrees are asked for",
			setup: func(p *mockProjectClient, a *mockAgentClient, w *mockWorktreeClient) {
				p.On("ListProjects", mock.Anything).Return(projectsResponse, nil)
				a.On("ListAgents", mock.Anything).Return(agentsResponse, nil)
			},
		},
		{
			name: "A worktree listing the Daemon refuses leaves the worktrees empty", repository: "/gone",
			setup: func(p *mockProjectClient, a *mockAgentClient, w *mockWorktreeClient) {
				p.On("ListProjects", mock.Anything).Return(projectsResponse, nil)
				a.On("ListAgents", mock.Anything).Return(agentsResponse, nil)
				w.On("ListWorktrees", mock.Anything, "/gone").Return(nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("not a repository")))
			},
		},
		{
			name: "A lost Daemon while listing worktrees fails the snapshot", repository: "/alpha", expectedError: rpcerror.ErrUnreachable,
			setup: func(p *mockProjectClient, a *mockAgentClient, w *mockWorktreeClient) {
				p.On("ListProjects", mock.Anything).Return(projectsResponse, nil)
				a.On("ListAgents", mock.Anything).Return(agentsResponse, nil)
				w.On("ListWorktrees", mock.Anything, "/alpha").Return(nil, unavailable)
			},
		},
		{
			name: "A lost Daemon while listing projects fails the snapshot", expectedError: rpcerror.ErrUnreachable,
			setup: func(p *mockProjectClient, a *mockAgentClient, w *mockWorktreeClient) {
				p.On("ListProjects", mock.Anything).Return(nil, unavailable)
			},
		},
		{
			name: "A lost Daemon while listing agents fails the snapshot", expectedError: rpcerror.ErrUnreachable,
			setup: func(p *mockProjectClient, a *mockAgentClient, w *mockWorktreeClient) {
				p.On("ListProjects", mock.Anything).Return(projectsResponse, nil)
				a.On("ListAgents", mock.Anything).Return(nil, unavailable)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxy, projects, agents, worktrees := newProxyWithMocks()
			tt.setup(projects, agents, worktrees)

			snapshot, err := proxy.Snapshot(context.Background(), tt.repository)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []workspace.ProjectDto{{ProjectID: "p1", Name: "alpha", RootPath: "/alpha", Open: true, CurrentBranch: "main"}}, snapshot.Projects)
			assert.Equal(t, "/alpha", snapshot.Agents[0].WorkingDirectory)
			assert.Equal(t, int64(99), snapshot.Agents[0].ExitedAtUnixMilli)
			agentIDs := make([]string, len(snapshot.Agents))
			for index, agent := range snapshot.Agents {
				agentIDs[index] = agent.AgentID
			}
			assert.Equal(t, []string{"b", "a", "c"}, agentIDs, "the Daemon's order is kept")
			assert.Equal(t, tt.repository, snapshot.RepositoryPath)
			assert.Equal(t, workspace.AgentStatusExited, snapshot.Agents[0].Status)
			assert.Equal(t, workspace.AgentStatusRunning, snapshot.Agents[1].Status)
			assert.Equal(t, workspace.AgentStatusStarting, snapshot.Agents[2].Status)
			require.NotNil(t, snapshot.Agents[0].ExitCode)
			assert.Equal(t, 3, *snapshot.Agents[0].ExitCode)
			assert.Nil(t, snapshot.Agents[1].ExitCode)
			assert.Equal(t, []string{"", "", "b"}, []string{snapshot.Agents[0].ParentAgentID, snapshot.Agents[1].ParentAgentID, snapshot.Agents[2].ParentAgentID})
			assert.Equal(t, tt.expectedWts, snapshot.Worktrees)
		})
	}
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
			return p.RegisterProject(context.Background(), workspace.RegisterProjectDto{Path: "/g", Name: "gamma"})
		}, func(pc *mockProjectClient, _ *mockAgentClient) {
			name := "gamma"
			pc.On("RegisterProject", mock.Anything, &projectv1.RegisterProjectRequest{Path: "/g", Name: &name}).Return(nil)
		}, ""},
		{"Register without a name leaves it unset", func(p *DaemonProxy) error {
			return p.RegisterProject(context.Background(), workspace.RegisterProjectDto{Path: "/g"})
		}, func(pc *mockProjectClient, _ *mockAgentClient) {
			pc.On("RegisterProject", mock.Anything, &projectv1.RegisterProjectRequest{Path: "/g"}).Return(nil)
		}, ""},
		{"A refusal keeps only the Daemon's reason", func(p *DaemonProxy) error {
			return p.RegisterProject(context.Background(), workspace.RegisterProjectDto{Path: "/x"})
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
			return p.StartAgent(context.Background(), workspace.StartAgentDto{ProjectID: "p1", WorkingDirectory: "/a", Command: "sleep", Args: []string{"30"}})
		}, func(_ *mockProjectClient, ac *mockAgentClient) {
			ac.On("StartAgent", mock.Anything, &agentv1.StartAgentRequest{ProjectId: "p1", WorkingDirectory: "/a", Command: "sleep", Args: []string{"30"}}).Return(nil)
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

	_, err := proxy.Snapshot(context.Background(), "")

	assert.ErrorIs(t, err, rpcerror.ErrUnreachable)
}

func TestDaemonProxy_ChangeCounts(t *testing.T) {
	diff := func(files ...*worktreev1.FileChange) *connect.Response[worktreev1.DiffWorktreeResponse] {
		return connect.NewResponse(&worktreev1.DiffWorktreeResponse{Files: files})
	}
	unavailable := connect.NewError(connect.CodeUnavailable, errors.New("down"))

	tests := []struct {
		name          string
		setup         func(*mockWorktreeClient)
		expected      map[string]workspace.ChangeCountsVo
		expectedError error
	}{
		{
			name: "Every file of a worktree is summed",
			setup: func(w *mockWorktreeClient) {
				w.On("DiffWorktree", mock.Anything, "wt-1").Return(diff(&worktreev1.FileChange{AddedLines: 40, RemovedLines: 1}, &worktreev1.FileChange{AddedLines: 2}), nil)
				w.On("DiffWorktree", mock.Anything, "wt-2").Return(diff(), nil)
			},
			expected: map[string]workspace.ChangeCountsVo{"wt-1": {Added: 42, Removed: 1}, "wt-2": {}},
		},
		{
			name: "A worktree that cannot be diffed is left out",
			setup: func(w *mockWorktreeClient) {
				w.On("DiffWorktree", mock.Anything, "wt-1").Return(nil, connect.NewError(connect.CodeNotFound, errors.New("worktree not found")))
				w.On("DiffWorktree", mock.Anything, "wt-2").Return(diff(&worktreev1.FileChange{AddedLines: 3, RemovedLines: 4}), nil)
			},
			expected: map[string]workspace.ChangeCountsVo{"wt-2": {Added: 3, Removed: 4}},
		},
		{
			name: "A lost Daemon fails the call",
			setup: func(w *mockWorktreeClient) {
				w.On("DiffWorktree", mock.Anything, "wt-1").Return(nil, unavailable)
			},
			expectedError: rpcerror.ErrUnreachable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxy, _, _, worktrees := newProxyWithMocks()
			tt.setup(worktrees)

			counts, err := proxy.ChangeCounts(context.Background(), []string{"wt-1", "wt-2"})

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, counts)
		})
	}
}

func TestDaemonProxy_MergeWorktree(t *testing.T) {
	tests := []struct {
		name          string
		response      *worktreev1.MergeWorktreeResponse
		err           error
		expected      workspace.MergeOutcomeDto
		expectedError string
	}{
		{
			name:     "Success: a merge keeps the worktree and reports the base branch and the change",
			response: &worktreev1.MergeWorktreeResponse{Outcome: worktreev1.MergeOutcome_MERGE_OUTCOME_MERGED, BaseBranch: "main", MergedCommit: "abc123"},
			expected: workspace.MergeOutcomeDto{Merged: true, BaseBranch: "main", MergedCommit: "abc123"},
		},
		{
			name:     "Fail: a conflict is an outcome with its files",
			response: &worktreev1.MergeWorktreeResponse{Outcome: worktreev1.MergeOutcome_MERGE_OUTCOME_CONFLICT, BaseBranch: "main", ConflictingPaths: []string{"a.go", "b.go"}},
			expected: workspace.MergeOutcomeDto{BaseBranch: "main", ConflictingPaths: []string{"a.go", "b.go"}},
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
