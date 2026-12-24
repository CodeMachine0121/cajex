package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/project"
)

type deliveryFixture struct {
	client     agentv1connect.AgentServiceClient
	repository *MockAgentRepository
	boards     *MockBoardRepository
	proxy      *MockProcessProxy
	chooser    *MockAgentProgramChooser
	stopAll    func(context.Context)
}

func newDeliveryDeps(repository IAgentRepository, boards IBoardRepository, proxy IProcessProxy) Deps {
	projects := new(MockProjectReader)
	// Project p1 is named shop, p2 is named docs; ghost is no project.
	for _, reference := range []string{"p1", "shop"} {
		projects.On("Get", mock.Anything, reference).Return(project.ProjectDto{ProjectID: "p1", Name: "shop", IsOpen: true}, nil).Maybe()
	}
	for _, reference := range []string{"p2", "docs"} {
		projects.On("Get", mock.Anything, reference).Return(project.ProjectDto{ProjectID: "p2", Name: "docs", IsOpen: true}, nil).Maybe()
	}
	projects.On("Get", mock.Anything, "closed").Return(project.ProjectDto{ProjectID: "p3", Name: "closed", IsOpen: false}, nil).Maybe()
	projects.On("Get", mock.Anything, "ghost").Return(project.ProjectDto{}, project.ErrProjectNotFound).Maybe()
	preparer := new(MockAgentLaunchPreparer)
	preparer.On("Prepare", mock.Anything, mock.Anything).Return(LaunchAdditionsDto{}, nil).Maybe()
	preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()
	folders := new(MockFolderProxy)
	folders.On("Exists", mock.Anything).Return(true).Maybe()
	return Deps{AgentRepository: repository, BoardRepository: boards, ProcessProxy: proxy, ProjectReader: projects, LaunchPreparer: preparer, ProgramChooser: newChooser(), FolderProxy: folders, ScreenProxy: newScreens()}
}

func newDeliveryFixture(t *testing.T) *deliveryFixture {
	t.Helper()
	fixture := &deliveryFixture{repository: new(MockAgentRepository), boards: new(MockBoardRepository), proxy: new(MockProcessProxy)}
	fixture.repository.On("ListActive", mock.Anything).Return([]Agent{}, nil)
	expectWorkBoard(fixture.boards)
	mux := http.NewServeMux()
	deps := newDeliveryDeps(fixture.repository, fixture.boards, fixture.proxy)
	fixture.chooser = deps.ProgramChooser.(*MockAgentProgramChooser)
	useCase, err := Register(mux, deps)
	require.NoError(t, err)
	fixture.stopAll = useCase.StopAll
	server := httptest.NewServer(asDeveloper(mux))
	t.Cleanup(server.Close)
	fixture.client = agentv1connect.NewAgentServiceClient(server.Client(), server.URL)
	return fixture
}

func TestRegister_RecoversInterruptedAgentsBeforeServing(t *testing.T) {
	repository := new(MockAgentRepository)
	repository.On("ListActive", mock.Anything).Return([]Agent{{ID: "a", Status: "running"}}, nil)
	repository.On("Update", mock.Anything, mock.MatchedBy(func(record *Agent) bool {
		return record.ID == "a" && record.Status == "exited" && record.ExitReason == "interrupted_by_restart"
	})).Return(nil)

	useCase, err := Register(http.NewServeMux(), newDeliveryDeps(repository, new(MockBoardRepository), new(MockProcessProxy)))

	require.NoError(t, err)
	assert.NotNil(t, useCase)
	repository.AssertExpectations(t)
}

func TestRegister_FailsWhenRecordsCannotBeRecovered(t *testing.T) {
	repository := new(MockAgentRepository)
	repository.On("ListActive", mock.Anything).Return(nil, errStorage)

	_, err := Register(http.NewServeMux(), newDeliveryDeps(repository, new(MockBoardRepository), new(MockProcessProxy)))

	assert.ErrorIs(t, err, errStorage)
}

func TestHandler_ErrorsKeepTheirMeaning(t *testing.T) {
	tests := []struct {
		name         string
		call         func(client agentv1connect.AgentServiceClient) error
		expectedCode connect.Code
		expectedText string
	}{
		{
			name: "Fail: start without a project",
			call: func(c agentv1connect.AgentServiceClient) error {
				_, err := c.StartAgent(context.Background(), connect.NewRequest(&agentv1.StartAgentRequest{Command: "echo"}))
				return err
			},
			expectedCode: connect.CodeInvalidArgument, expectedText: "project is required",
		},
		{
			name: "Fail: start with a zero terminal size",
			call: func(c agentv1connect.AgentServiceClient) error {
				_, err := c.StartAgent(context.Background(), connect.NewRequest(&agentv1.StartAgentRequest{
					ProjectId: "p1", Size: &agentv1.TerminalSize{Columns: 0, Rows: 24},
				}))
				return err
			},
			expectedCode: connect.CodeInvalidArgument, expectedText: "invalid terminal size",
		},
		{
			name: "Fail: resize without a size",
			call: func(c agentv1connect.AgentServiceClient) error {
				_, err := c.ResizeAgent(context.Background(), connect.NewRequest(&agentv1.ResizeAgentRequest{AgentId: "a1"}))
				return err
			},
			expectedCode: connect.CodeInvalidArgument, expectedText: "invalid terminal size",
		},
		{
			name: "Fail: resize an exited agent",
			call: func(c agentv1connect.AgentServiceClient) error {
				_, err := c.ResizeAgent(context.Background(), connect.NewRequest(&agentv1.ResizeAgentRequest{AgentId: "a1", Size: &agentv1.TerminalSize{Columns: 100, Rows: 30}}))
				return err
			},
			expectedCode: connect.CodeFailedPrecondition, expectedText: "agent is not running",
		},
		{
			name: "Fail: input to an exited agent",
			call: func(c agentv1connect.AgentServiceClient) error {
				_, err := c.SendInput(context.Background(), connect.NewRequest(&agentv1.SendInputRequest{AgentId: "a1", Data: []byte("x")}))
				return err
			},
			expectedCode: connect.CodeFailedPrecondition, expectedText: "agent is not running",
		},
		{
			name: "Fail: look at an unknown agent",
			call: func(c agentv1connect.AgentServiceClient) error {
				_, err := c.GetAgent(context.Background(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: "nope"}))
				return err
			},
			expectedCode: connect.CodeNotFound, expectedText: "agent not found",
		},
		{
			name: "Fail: stop an unknown agent",
			call: func(c agentv1connect.AgentServiceClient) error {
				_, err := c.StopAgent(context.Background(), connect.NewRequest(&agentv1.StopAgentRequest{AgentId: "nope"}))
				return err
			},
			expectedCode: connect.CodeNotFound, expectedText: "agent not found",
		},
		{
			name: "Fail: watch an unknown agent",
			call: func(c agentv1connect.AgentServiceClient) error {
				stream, err := c.StreamOutput(context.Background(), connect.NewRequest(&agentv1.StreamOutputRequest{AgentId: "nope"}))
				require.NoError(t, err)
				for stream.Receive() {
				}
				return stream.Err()
			},
			expectedCode: connect.CodeNotFound, expectedText: "agent not found",
		},
		{
			name: "Fail: program cannot start",
			call: func(c agentv1connect.AgentServiceClient) error {
				_, err := c.StartAgent(context.Background(), connect.NewRequest(&agentv1.StartAgentRequest{ProjectId: "p1", Board: "work", Command: "nope"}))
				return err
			},
			expectedCode: connect.CodeFailedPrecondition, expectedText: "cannot start",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newDeliveryFixture(t)
			fixture.repository.On("FindByID", mock.Anything, "a1").Return(&Agent{ID: "a1", Status: "exited"}, nil)
			fixture.repository.On("FindByID", mock.Anything, "nope").Return(nil, ErrAgentNotFound)
			fixture.proxy.On("Start", mock.Anything).Return(nil, ErrCannotStart)

			err := tt.call(fixture.client)

			require.Error(t, err)
			assert.Equal(t, tt.expectedCode, connect.CodeOf(err))
			assert.Contains(t, err.Error(), tt.expectedText)
		})
	}
}

func TestHandler_ListFailsWhenRecordsCannotBeRead(t *testing.T) {
	fixture := newDeliveryFixture(t)
	fixture.repository.On("List", mock.Anything, "").Return(nil, errStorage)

	_, err := fixture.client.ListAgents(context.Background(), connect.NewRequest(&agentv1.ListAgentsRequest{}))

	assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
}

func TestHandler_ListAgentsOfOneProject(t *testing.T) {
	records := []Agent{{ID: "a", ProjectID: "p1", Status: "running"}}
	tests := []struct {
		name          string
		project       string
		expectedIDs   []string
		expectedCode  connect.Code
		expectedError string
	}{
		{name: "Success: by project id", project: "p1", expectedIDs: []string{"a"}},
		{name: "Success: by project name", project: "shop", expectedIDs: []string{"a"}},
		{name: "Fail: an unknown project is refused, not listed empty", project: "ghost", expectedCode: connect.CodeNotFound, expectedError: "project not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newDeliveryFixture(t)
			fixture.repository.On("List", mock.Anything, "p1").Return(records, nil).Maybe()

			listed, err := fixture.client.ListAgents(context.Background(), connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: tt.project}))

			if tt.expectedError != "" {
				assert.Equal(t, tt.expectedCode, connect.CodeOf(err))
				assert.ErrorContains(t, err, tt.expectedError)
				fixture.repository.AssertNotCalled(t, "List", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			ids := []string{}
			for _, listedAgent := range listed.Msg.GetAgents() {
				ids = append(ids, listedAgent.GetAgentId())
			}
			assert.Equal(t, tt.expectedIDs, ids)
		})
	}
}

func TestHandler_StartListGetAndStop(t *testing.T) {
	fixture := newDeliveryFixture(t)
	process := newScriptedProcess(143)
	process.endsOn(ProcessSignalTerminate)
	process.On("Signal", ProcessSignalKill).Return(nil).Maybe()
	updated := make(chan Agent, 1)
	fixture.repository.On("Create", mock.Anything, mock.Anything).Return(nil)
	fixture.repository.On("Update", mock.Anything, mock.Anything).Run(func(args mock.Arguments) { updated <- *args.Get(1).(*Agent) }).Return(nil)
	fixture.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool {
		return spec.Command == "/bin/claude" && spec.Environment["GREETING"] == "hi" && spec.Size == TerminalSizeVo{Columns: 120, Rows: 40} && spec.WorkingDirectory == "/work"
	})).Return(process, nil)

	started, err := fixture.client.StartAgent(context.Background(), connect.NewRequest(&agentv1.StartAgentRequest{
		ProjectId: "p1", Board: "work", Name: "napper", WorkingDirectory: "/work", Command: "claude-code", Args: []string{"--verbose"},
		Env: map[string]string{"GREETING": "hi"}, Size: &agentv1.TerminalSize{Columns: 120, Rows: 40}, PermissionLevel: "approve_edits",
	}))
	require.NoError(t, err)
	fixture.chooser.AssertCalled(t, "Choose", agentprogram.ProgramChoiceDto{Program: "claude-code", PermissionLevel: "approve_edits", Root: true})
	agent := started.Msg.GetAgent()
	assert.Len(t, agent.GetAgentId(), 12)
	assert.Equal(t, "napper", agent.GetName())
	assert.Equal(t, []string{"--verbose"}, agent.GetArgs())
	assert.Equal(t, "claude-code", agent.GetProgram())
	assert.Equal(t, "auto", agent.GetPermissionLevel())
	assert.True(t, agent.GetReceivesTurnReminders())
	assert.True(t, agent.GetTurnReminder(), "the old name says the same")
	assert.False(t, agent.GetUnsupportedProgram())
	assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, agent.GetStatus())
	assert.Nil(t, agent.ExitCode)
	assert.Equal(t, int64(0), agent.GetExitedAtUnixMilli())
	assert.Equal(t, agentv1.ExitReason_EXIT_REASON_UNSPECIFIED, agent.GetExitReason())

	exitedCode := 143
	exitedAt := time.UnixMilli(1700000000000)
	exited := &Agent{ID: agent.GetAgentId(), ProjectID: "p1", Status: "exited", ExitCode: &exitedCode, ExitReason: "stopped", ExitedAt: &exitedAt}
	fixture.repository.On("FindByID", mock.Anything, agent.GetAgentId()).Return(exited, nil)
	fixture.repository.On("List", mock.Anything, "p1").Return([]Agent{*exited}, nil)

	stopped, err := fixture.client.StopAgent(context.Background(), connect.NewRequest(&agentv1.StopAgentRequest{AgentId: agent.GetAgentId()}))
	require.NoError(t, err)
	assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, stopped.Msg.GetAgent().GetStatus())
	assert.Equal(t, int32(143), stopped.Msg.GetAgent().GetExitCode())
	assert.Equal(t, agentv1.ExitReason_EXIT_REASON_STOPPED, stopped.Msg.GetAgent().GetExitReason())
	assert.Equal(t, int64(1700000000000), stopped.Msg.GetAgent().GetExitedAtUnixMilli())
	<-updated

	listed, err := fixture.client.ListAgents(context.Background(), connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: "p1"}))
	require.NoError(t, err)
	require.Len(t, listed.Msg.GetAgents(), 1)
	assert.Equal(t, agent.GetAgentId(), listed.Msg.GetAgents()[0].GetAgentId())

	got, err := fixture.client.GetAgent(context.Background(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: agent.GetAgentId()}))
	require.NoError(t, err)
	assert.Equal(t, "p1", got.Msg.GetAgent().GetProjectId())
}

func TestHandler_InputAndResizeReachTheProgram(t *testing.T) {
	fixture := newDeliveryFixture(t)
	process := newScriptedProcess(0)
	process.On("Write", []byte("hello\n")).Return(6, nil)
	process.On("Resize", TerminalSizeVo{Columns: 100, Rows: 30}).Return(nil)
	updated := make(chan struct{})
	fixture.repository.On("Create", mock.Anything, mock.Anything).Return(nil)
	fixture.repository.On("Update", mock.Anything, mock.Anything).Run(func(mock.Arguments) { close(updated) }).Return(nil)
	fixture.proxy.On("Start", mock.Anything).Return(process, nil)
	started, err := fixture.client.StartAgent(context.Background(), connect.NewRequest(&agentv1.StartAgentRequest{ProjectId: "p1", Board: "work"}))
	require.NoError(t, err)
	id := started.Msg.GetAgent().GetAgentId()

	_, err = fixture.client.SendInput(context.Background(), connect.NewRequest(&agentv1.SendInputRequest{AgentId: id, Data: []byte("hello\n")}))
	require.NoError(t, err)
	_, err = fixture.client.ResizeAgent(context.Background(), connect.NewRequest(&agentv1.ResizeAgentRequest{AgentId: id, Size: &agentv1.TerminalSize{Columns: 100, Rows: 30}}))
	require.NoError(t, err)

	process.AssertExpectations(t)
	process.end()
	<-updated
}

func TestHandler_StreamOutputSendsReplayInChunksThenLiveOutput(t *testing.T) {
	fixture := newDeliveryFixture(t)
	process := newScriptedProcessWithLateOutput(0, "next", strings.Repeat("a", replayChunkBytes), strings.Repeat("b", 10))
	updated := make(chan struct{})
	fixture.repository.On("Create", mock.Anything, mock.Anything).Return(nil)
	fixture.repository.On("Update", mock.Anything, mock.Anything).Run(func(mock.Arguments) { close(updated) }).Return(nil)
	fixture.proxy.On("Start", mock.Anything).Return(process, nil)
	started, err := fixture.client.StartAgent(context.Background(), connect.NewRequest(&agentv1.StartAgentRequest{ProjectId: "p1", Board: "work"}))
	require.NoError(t, err)
	id := started.Msg.GetAgent().GetAgentId()

	// The pump is asynchronous: watch until the replay holds both printed chunks.
	require.Eventually(t, func() bool {
		stream, err := fixture.client.StreamOutput(context.Background(), connect.NewRequest(&agentv1.StreamOutputRequest{AgentId: id}))
		require.NoError(t, err)
		defer func() { _ = stream.Close() }()
		return stream.Receive() && len(stream.Msg().GetData()) == replayChunkBytes && stream.Receive() && len(stream.Msg().GetData()) == 10
	}, 5*time.Second, 10*time.Millisecond)

	stream, err := fixture.client.StreamOutput(context.Background(), connect.NewRequest(&agentv1.StreamOutputRequest{AgentId: id}))
	require.NoError(t, err)
	require.True(t, stream.Receive())
	require.True(t, stream.Receive())
	close(process.speak)
	require.True(t, stream.Receive())
	assert.Equal(t, "next", string(stream.Msg().GetData()))

	process.end()
	<-updated
	assert.False(t, stream.Receive(), "the stream ends when the agent exits")
	assert.NoError(t, stream.Err())
}

func TestAgentDto_ToProto_CarriesTheLineage(t *testing.T) {
	message := AgentDto{ID: "h1", ParentAgentID: "r1", SpawnDepth: 1, Role: "coder"}.ToProto()

	assert.Equal(t, "r1", message.GetParentAgentId())
	assert.Equal(t, uint32(1), message.GetSpawnDepth())
	assert.Equal(t, "coder", message.GetRole())
}

func TestAgentDto_ToProto_CarriesTheGuardrailStates(t *testing.T) {
	tests := []struct {
		name     string
		dto      AgentDto
		status   agentv1.AgentStatus
		reason   agentv1.ExitReason
		position uint32
	}{
		{name: "queued with its place in line", dto: AgentDto{Status: AgentStatusQueued, QueuePosition: 2}, status: agentv1.AgentStatus_AGENT_STATUS_QUEUED, position: 2},
		{name: "frozen", dto: AgentDto{Status: AgentStatusFrozen}, status: agentv1.AgentStatus_AGENT_STATUS_FROZEN},
		{name: "could not start", dto: AgentDto{Status: AgentStatusExited, ExitReason: ExitReasonStartFailed}, status: agentv1.AgentStatus_AGENT_STATUS_EXITED, reason: agentv1.ExitReason_EXIT_REASON_START_FAILED},
		{name: "daemon stopped", dto: AgentDto{Status: AgentStatusExited, ExitReason: ExitReasonDaemonStopped, Resumable: true}, status: agentv1.AgentStatus_AGENT_STATUS_EXITED, reason: agentv1.ExitReason_EXIT_REASON_DAEMON_STOPPED},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			message := tt.dto.ToProto()

			assert.Equal(t, tt.status, message.GetStatus())
			assert.Equal(t, tt.reason, message.GetExitReason())
			assert.Equal(t, tt.position, message.GetQueuePosition())
			assert.Equal(t, tt.dto.Resumable, message.GetResumable())
		})
	}
}

func TestHandler_ResumeProject(t *testing.T) {
	t.Run("Success: resumes resumable agents and reports non-resumable ones", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		process := newScriptedProcess(0)
		defer process.end()
		updated := make(chan Agent, 2)
		fixture.repository.On("List", mock.Anything, "p1").Return([]Agent{
			{
				ID: "a1", ProjectID: "p1", BoardID: workBoard.ID, Name: "lead", WorkingDirectory: "/work", Command: "/bin/claude",
				Program: "claude-code", PermissionLevel: "auto", Status: "exited", ExitReason: "daemon_stopped", ProgramSessionID: "sess-1",
			},
			{
				ID: "rev", ProjectID: "p1", BoardID: workBoard.ID, Name: "rev", WorkingDirectory: "/work",
				Command: "/opt/aider", Status: "exited", ExitReason: "interrupted_by_restart", ProgramSessionID: "sess-2",
			},
		}, nil)
		fixture.repository.On("Update", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			updated <- *args.Get(1).(*Agent)
		}).Return(nil)
		fixture.proxy.On("Start", mock.Anything).Return(process, nil)

		resumed, err := fixture.client.ResumeProject(context.Background(), connect.NewRequest(&agentv1.ResumeProjectRequest{Project: "shop"}))

		require.NoError(t, err)
		require.Len(t, resumed.Msg.GetAgents(), 2)
		assert.Equal(t, "a1", resumed.Msg.GetAgents()[0].GetAgent().GetAgentId())
		assert.Equal(t, agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED, resumed.Msg.GetAgents()[0].GetOutcome())
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, resumed.Msg.GetAgents()[0].GetAgent().GetStatus())
		assert.Equal(t, "rev", resumed.Msg.GetAgents()[1].GetAgent().GetAgentId())
		assert.Equal(t, agentv1.ResumeOutcome_RESUME_OUTCOME_NOT_RESUMABLE, resumed.Msg.GetAgents()[1].GetOutcome())
		assert.Equal(t, "aider cannot be resumed", resumed.Msg.GetAgents()[1].GetReason())
		<-updated
	})
	t.Run("Fail: closed project maps to FailedPrecondition", func(t *testing.T) {
		fixture := newDeliveryFixture(t)

		_, err := fixture.client.ResumeProject(context.Background(), connect.NewRequest(&agentv1.ResumeProjectRequest{Project: "closed"}))

		assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
		assert.ErrorContains(t, err, "the project is not open")
	})
}

func TestHandler_FreezeAndThaw(t *testing.T) {
	fixture := newDeliveryFixture(t)
	ctx := context.Background()

	frozen, err := fixture.client.FreezeProjects(ctx, connect.NewRequest(&agentv1.FreezeProjectsRequest{Project: "shop"}))
	require.NoError(t, err)
	assert.Equal(t, []string{"p1"}, frozen.Msg.GetProjectIds())
	assert.Equal(t, uint32(0), frozen.Msg.GetAgentCount())

	fixture.repository.On("List", mock.Anything, "").Return([]Agent{}, nil)
	listed, err := fixture.client.ListAgents(ctx, connect.NewRequest(&agentv1.ListAgentsRequest{}))
	require.NoError(t, err)
	assert.Equal(t, []string{"p1"}, listed.Msg.GetFrozenProjectIds())

	thawed, err := fixture.client.ThawProjects(ctx, connect.NewRequest(&agentv1.ThawProjectsRequest{All: true}))
	require.NoError(t, err)
	assert.Equal(t, []string{"p1"}, thawed.Msg.GetProjectIds())

	_, err = fixture.client.FreezeProjects(ctx, connect.NewRequest(&agentv1.FreezeProjectsRequest{}))
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.ErrorContains(t, err, "name a project or all projects")
	_, err = fixture.client.ThawProjects(ctx, connect.NewRequest(&agentv1.ThawProjectsRequest{Project: "shop", All: true}))
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestHandler_RefusesToStartAnAgentInAFrozenProject(t *testing.T) {
	fixture := newDeliveryFixture(t)
	ctx := context.Background()
	_, err := fixture.client.FreezeProjects(ctx, connect.NewRequest(&agentv1.FreezeProjectsRequest{Project: "shop"}))
	require.NoError(t, err)

	_, err = fixture.client.StartAgent(ctx, connect.NewRequest(&agentv1.StartAgentRequest{ProjectId: "p1", Board: "work", Command: "sleep"}))

	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	assert.ErrorContains(t, err, "project is frozen")
}

// asDeveloper serves next as the authorization guard does for the Developer's calls.
func asDeveloper(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		developer := authorization.CallerVo{Kind: authorization.CallerKindDeveloper, Source: authorization.CallerSourceDeveloper}
		next.ServeHTTP(writer, request.WithContext(authorization.ContextWithCaller(request.Context(), developer)))
	})
}

// asAgent serves next as the authorization guard does for a call of the agent let through to a Subtree Action.
func asAgent(next http.Handler, agentID string, tree authorization.IAgentTreeReader) http.Handler {
	reach := authorization.NewReachUseCase(tree, new(authorization.MockWorktreeCutReader), new(authorization.MockMergeTargetReader))
	caller := authorization.CallerVo{Kind: authorization.CallerKindAgent, AgentID: agentID, Source: authorization.CallerSourceAgentWork}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		ctx := authorization.ContextWithReach(authorization.ContextWithCaller(request.Context(), caller), reach)
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}

func TestHandler_AnAgentActsOnlyOnItsAgentSubtree(t *testing.T) {
	// Root Agent r of project p1 spawned h; s is another Root Agent of p1; b is an agent of project p2.
	records := []Agent{
		{ID: "r", ProjectID: "p1", Status: "running"},
		{ID: "h", ProjectID: "p1", ParentAgentID: "r", Status: "exited"},
		{ID: "s", ProjectID: "p1", Status: "exited"},
		{ID: "b", ProjectID: "p2", Status: "exited"},
	}
	newAgentClient := func(t *testing.T, agentID string) (agentv1connect.AgentServiceClient, *MockAgentRepository, *AgentUseCase) {
		t.Helper()
		repository := new(MockAgentRepository)
		repository.On("ListActive", mock.Anything).Return([]Agent{}, nil)
		mux := http.NewServeMux()
		useCase, err := Register(mux, newDeliveryDeps(repository, new(MockBoardRepository), new(MockProcessProxy)))
		require.NoError(t, err)
		tree := new(authorization.MockAgentTreeReader)
		projectAgents := []authorization.AgentNodeVo{}
		for index := range records {
			projectAgents = append(projectAgents, records[index].ToAgentNode())
		}
		tree.On("ProjectAgentsOf", mock.Anything, agentID).Return(projectAgents, nil)
		server := httptest.NewServer(asAgent(mux, agentID, tree))
		t.Cleanup(server.Close)
		return agentv1connect.NewAgentServiceClient(server.Client(), server.URL), repository, useCase
	}
	requireOutsideReach := func(t *testing.T, err error) {
		t.Helper()
		require.Error(t, err)
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
		assert.Contains(t, err.Error(), "for the Developer only, or for an agent on itself and the agents it started")
	}
	size := &agentv1.TerminalSize{Columns: 100, Rows: 30}

	t.Run("Fail: an agent sends keys to itself", func(t *testing.T) {
		client, _, _ := newAgentClient(t, "r")

		_, err := client.SendInput(context.Background(), connect.NewRequest(&agentv1.SendInputRequest{AgentId: "r", Data: []byte("x")}))

		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
		assert.ErrorContains(t, err, "an agent cannot type to itself")
	})
	t.Run("Success: a stop tells who was stopped and who still runs", func(t *testing.T) {
		client, repository, _ := newAgentClient(t, "r")
		repository.On("FindByID", mock.Anything, "h").Return(&records[1], nil)
		repository.On("List", mock.Anything, "p1").Return(append([]Agent{{ID: "x", ProjectID: "p1", ParentAgentID: "h", Status: "running"}}, records...), nil)

		alone, err := client.StopAgent(context.Background(), connect.NewRequest(&agentv1.StopAgentRequest{AgentId: "h"}))
		require.NoError(t, err)
		assert.Empty(t, alone.Msg.GetStopped())
		require.Len(t, alone.Msg.GetStillRunning(), 1)
		assert.Equal(t, "x", alone.Msg.GetStillRunning()[0].GetAgentId())

		// x is recorded as running though nothing of it lives: its stop reports it as it is.
		repository.On("FindByID", mock.Anything, "x").Return(&Agent{ID: "x", ProjectID: "p1", ParentAgentID: "h", Status: "exited"}, nil)
		together, err := client.StopAgent(context.Background(), connect.NewRequest(&agentv1.StopAgentRequest{AgentId: "h", WithTeam: true}))
		require.NoError(t, err)
		require.Len(t, together.Msg.GetStopped(), 1)
		assert.Equal(t, "x", together.Msg.GetStopped()[0].GetAgentId())
	})

	refusals := []struct {
		name string
		call func(c agentv1connect.AgentServiceClient) error
	}{
		{name: "look at a sibling", call: func(c agentv1connect.AgentServiceClient) error {
			_, err := c.GetAgent(context.Background(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: "s"}))
			return err
		}},
		{name: "stop a sibling", call: func(c agentv1connect.AgentServiceClient) error {
			_, err := c.StopAgent(context.Background(), connect.NewRequest(&agentv1.StopAgentRequest{AgentId: "s"}))
			return err
		}},
		{name: "stop an agent of another project", call: func(c agentv1connect.AgentServiceClient) error {
			_, err := c.StopAgent(context.Background(), connect.NewRequest(&agentv1.StopAgentRequest{AgentId: "b"}))
			return err
		}},
		{name: "type into a sibling", call: func(c agentv1connect.AgentServiceClient) error {
			_, err := c.SendInput(context.Background(), connect.NewRequest(&agentv1.SendInputRequest{AgentId: "s", Data: []byte("x")}))
			return err
		}},
		{name: "resize a sibling", call: func(c agentv1connect.AgentServiceClient) error {
			_, err := c.ResizeAgent(context.Background(), connect.NewRequest(&agentv1.ResizeAgentRequest{AgentId: "s", Size: size}))
			return err
		}},
		{name: "watch a sibling", call: func(c agentv1connect.AgentServiceClient) error {
			stream, err := c.StreamOutput(context.Background(), connect.NewRequest(&agentv1.StreamOutputRequest{AgentId: "s"}))
			if err != nil {
				return err
			}
			defer func() { _ = stream.Close() }()
			for stream.Receive() {
			}
			return stream.Err()
		}},
		{name: "list another project", call: func(c agentv1connect.AgentServiceClient) error {
			_, err := c.ListAgents(context.Background(), connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: "p2"}))
			return err
		}},
		{name: "list another project by its name", call: func(c agentv1connect.AgentServiceClient) error {
			_, err := c.ListAgents(context.Background(), connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: "docs"}))
			return err
		}},
		{name: "list an unknown project", call: func(c agentv1connect.AgentServiceClient) error {
			_, err := c.ListAgents(context.Background(), connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: "ghost"}))
			return err
		}},
	}
	for _, tt := range refusals {
		t.Run("Fail: "+tt.name+" is refused before anything is read", func(t *testing.T) {
			client, repository, _ := newAgentClient(t, "r")

			requireOutsideReach(t, tt.call(client))
			repository.AssertNotCalled(t, "FindByID", mock.Anything, mock.Anything)
			repository.AssertNotCalled(t, "List", mock.Anything, mock.Anything)
		})
	}

	t.Run("Success: look at its Sub-agent", func(t *testing.T) {
		client, repository, _ := newAgentClient(t, "r")
		repository.On("FindByID", mock.Anything, "h").Return(&records[1], nil)

		got, err := client.GetAgent(context.Background(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: "h"}))

		require.NoError(t, err)
		assert.Equal(t, "h", got.Msg.GetAgent().GetAgentId())
	})
	for reference, projectID := range map[string]string{"": "", "p1": "p1", "shop": "p1"} {
		t.Run("Success: a list of project "+strconv.Quote(reference)+" shows only the Agent Subtree", func(t *testing.T) {
			client, repository, _ := newAgentClient(t, "r")
			repository.On("List", mock.Anything, projectID).Return(records, nil)

			listed, err := client.ListAgents(context.Background(), connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: reference}))

			require.NoError(t, err)
			ids := []string{}
			for _, listedAgent := range listed.Msg.GetAgents() {
				ids = append(ids, listedAgent.GetAgentId())
			}
			assert.Equal(t, []string{"r", "h"}, ids)
		})
	}
	t.Run("Success: a list shows only the frozen projects in reach", func(t *testing.T) {
		client, repository, useCase := newAgentClient(t, "b")
		repository.On("List", mock.Anything, "").Return(records, nil)
		_, err := useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
		require.NoError(t, err)

		listed, err := client.ListAgents(context.Background(), connect.NewRequest(&agentv1.ListAgentsRequest{}))

		require.NoError(t, err)
		assert.Empty(t, listed.Msg.GetFrozenProjectIds())
	})
	t.Run("Success: a list keeps its own frozen project", func(t *testing.T) {
		client, repository, useCase := newAgentClient(t, "r")
		repository.On("List", mock.Anything, "").Return(records, nil)
		_, err := useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
		require.NoError(t, err)

		listed, err := client.ListAgents(context.Background(), connect.NewRequest(&agentv1.ListAgentsRequest{}))

		require.NoError(t, err)
		assert.Equal(t, []string{"p1"}, listed.Msg.GetFrozenProjectIds())
	})
	t.Run("Fail: an agent's call the guard did not let through reaches nothing", func(t *testing.T) {
		repository := new(MockAgentRepository)
		repository.On("ListActive", mock.Anything).Return([]Agent{}, nil)
		mux := http.NewServeMux()
		_, err := Register(mux, newDeliveryDeps(repository, new(MockBoardRepository), new(MockProcessProxy)))
		require.NoError(t, err)
		server := httptest.NewServer(mux)
		t.Cleanup(server.Close)
		client := agentv1connect.NewAgentServiceClient(server.Client(), server.URL)

		_, err = client.ListAgents(context.Background(), connect.NewRequest(&agentv1.ListAgentsRequest{}))

		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
		repository.AssertNotCalled(t, "List", mock.Anything, mock.Anything)
	})
}
