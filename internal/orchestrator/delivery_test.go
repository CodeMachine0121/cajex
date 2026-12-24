package orchestrator

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

type deliveryFixture struct {
	client        orchestratorv1connect.OrchestratorServiceClient
	messageClient orchestratorv1connect.MessageServiceClient
	token         string
	projects      *MockProjectReader
	worktrees     *MockWorktreeProvisioner
	counter       *MockWorktreeChangeCounter
	agents        *MockAgentRunner
	sessions      *MockProgramSessionRecorder
	messages      *MockMessageRepository
	links         *MockAgentWorktreeRepository
	chooser       *MockAgentProgramChooser
	reports       *MockProgramReporter
	tree          *authorization.MockAgentTreeReader
	agentCalls    *mockAgentServiceClient
	worktreeCalls *mockWorktreeServiceClient
	changeCalls   *mockChangeServiceClient
	// caller is who the authorization guard says is calling; nobody unless a test says so.
	caller authorization.CallerVo
}

func newDeliveryFixture(t *testing.T) *deliveryFixture {
	t.Helper()
	key := newTestKey(t)
	fixture := &deliveryFixture{
		projects: new(MockProjectReader), worktrees: new(MockWorktreeProvisioner), counter: new(MockWorktreeChangeCounter), agents: new(MockAgentRunner),
		sessions: new(MockProgramSessionRecorder), messages: new(MockMessageRepository), links: new(MockAgentWorktreeRepository), chooser: new(MockAgentProgramChooser),
		reports: new(MockProgramReporter), tree: new(authorization.MockAgentTreeReader),
		agentCalls: new(mockAgentServiceClient), worktreeCalls: new(mockWorktreeServiceClient), changeCalls: new(mockChangeServiceClient),
		token: key.Issue(AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h1", SpawnDepth: 1, ExpiresAt: time.Now().Add(time.Hour)}),
	}
	fixture.agents.On("IsProjectFrozen", mock.Anything).Return(false).Maybe()
	fixture.chooser.On("Choose", mock.Anything).Return(claudeLaunch, nil).Maybe()
	fixture.agents.On("HasProgramEnded", mock.Anything).Return(false).Maybe()
	fixture.reports.On("Reminders", mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	mux := http.NewServeMux()
	Register(mux, Deps{
		TokenKey: key, ProjectReader: fixture.projects, WorktreeProvisioner: fixture.worktrees, WorktreeChangeCounter: fixture.counter, AgentRunner: fixture.agents,
		ProgramSessionRecorder: fixture.sessions, MessageRepository: fixture.messages, AgentWorktreeRepository: fixture.links, ProgramChooser: fixture.chooser,
		ProgramReporter: fixture.reports, AgentTreeReader: fixture.tree,
		Inboxes: newQuietInboxes(fixture.agents, fixture.messages), Limits: GuardrailLimitsVo{MessageRatePerMinute: 1},
	})
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if fixture.caller != (authorization.CallerVo{}) {
			request = request.WithContext(authorization.ContextWithCaller(request.Context(), fixture.caller))
		}
		mux.ServeHTTP(writer, request)
	}))
	t.Cleanup(server.Close)
	fixture.client = orchestratorv1connect.NewOrchestratorServiceClient(server.Client(), server.URL)
	fixture.messageClient = orchestratorv1connect.NewMessageServiceClient(server.Client(), server.URL)
	return fixture
}

// claudeLaunch is what the chooser answers unless a test says otherwise: Claude Code at auto.
var claudeLaunch = agentprogram.ProgramLaunchVo{
	Kind: agentprogram.AgentProgramClaudeCode, Executable: "/bin/claude", PermissionLevel: agentprogram.PermissionLevelAuto, ReceivesTurnReminders: true,
}

// callerIsLive makes the token's agent a running agent, as every accepted Agent Token must belong to one.
func (f *deliveryFixture) callerIsLive() {
	f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1", Name: "H1", ParentAgentID: "r1", Status: agent.AgentStatusRunning}, nil)
}

// authorized sets the caller's Agent Token on a request.
func authorized[T any](fixture *deliveryFixture, message *T) *connect.Request[T] {
	request := connect.NewRequest(message)
	request.Header().Set("Authorization", "Bearer "+fixture.token)
	return request
}

// awaitWake holds a waiting command's call with the caller's token.
func (f *deliveryFixture) awaitWake(ctx context.Context, protocol string) (*orchestratorv1.AwaitWakeResponse, error) {
	response, err := f.client.AwaitWake(ctx, authorized(f, &orchestratorv1.AwaitWakeRequest{HookProtocol: protocol}))
	if err != nil {
		return nil, err
	}
	return response.Msg, nil
}

func TestHandler_EveryCallNeedsAValidAgentToken(t *testing.T) {
	fixture := newDeliveryFixture(t)
	ctx := context.Background()
	calls := map[string]func(header http.Header) error{
		"spawn": func(header http.Header) error {
			request := connect.NewRequest(&orchestratorv1.SpawnAgentRequest{Name: "W", Role: "coder", TaskPrompt: "t"})
			request.Header()["Authorization"] = header.Values("Authorization")
			_, err := fixture.client.SpawnAgent(ctx, request)
			return err
		},
		"list": func(header http.Header) error {
			request := connect.NewRequest(&orchestratorv1.ListAgentsRequest{})
			request.Header()["Authorization"] = header.Values("Authorization")
			_, err := fixture.client.ListAgents(ctx, request)
			return err
		},
		"send": func(header http.Header) error {
			request := connect.NewRequest(&orchestratorv1.SendMessageRequest{TargetAgentId: "r1", Body: "hi"})
			request.Header()["Authorization"] = header.Values("Authorization")
			_, err := fixture.client.SendMessage(ctx, request)
			return err
		},
		"inbox": func(header http.Header) error {
			request := connect.NewRequest(&orchestratorv1.ReadInboxRequest{})
			request.Header()["Authorization"] = header.Values("Authorization")
			_, err := fixture.client.ReadInbox(ctx, request)
			return err
		},
		"await wake": func(header http.Header) error {
			request := connect.NewRequest(&orchestratorv1.AwaitWakeRequest{HookProtocol: "claude-code"})
			request.Header()["Authorization"] = header.Values("Authorization")
			_, err := fixture.client.AwaitWake(ctx, request)
			return err
		},
		"report": func(header http.Header) error {
			request := connect.NewRequest(&orchestratorv1.ReportResultRequest{Summary: "done"})
			request.Header()["Authorization"] = header.Values("Authorization")
			_, err := fixture.client.ReportResult(ctx, request)
			return err
		},
		"report-session": func(header http.Header) error {
			request := connect.NewRequest(&orchestratorv1.ReportProgramSessionRequest{ProgramSessionId: "sess-1", Sequence: 1})
			request.Header()["Authorization"] = header.Values("Authorization")
			_, err := fixture.client.ReportProgramSession(ctx, request)
			return err
		},
		"look at programs": func(header http.Header) error {
			request := connect.NewRequest(&orchestratorv1.LookAtProgramsRequest{})
			request.Header()["Authorization"] = header.Values("Authorization")
			_, err := fixture.client.LookAtPrograms(ctx, request)
			return err
		},
		"look at agent": func(header http.Header) error {
			request := connect.NewRequest(&orchestratorv1.LookAtAgentRequest{AgentId: "h1"})
			request.Header()["Authorization"] = header.Values("Authorization")
			_, err := fixture.client.LookAtAgent(ctx, request)
			return err
		},
		"type": func(header http.Header) error {
			request := connect.NewRequest(&orchestratorv1.TypeToAgentRequest{AgentId: "c1", Text: "x"})
			request.Header()["Authorization"] = header.Values("Authorization")
			_, err := fixture.client.TypeToAgent(ctx, request)
			return err
		},
		"report allowance": func(header http.Header) error {
			request := connect.NewRequest(&orchestratorv1.ReportAllowanceRequest{})
			request.Header()["Authorization"] = header.Values("Authorization")
			_, err := fixture.client.ReportAllowance(ctx, request)
			return err
		},
	}
	headers := map[string]http.Header{
		"no header":                {},
		"not a bearer credential":  {"Authorization": {"Basic " + fixture.token}},
		"an empty bearer":          {"Authorization": {"Bearer "}},
		"an altered token":         {"Authorization": {"Bearer " + fixture.token[:len(fixture.token)-2] + "xx"}},
		"a token with no scheme":   {"Authorization": {fixture.token}},
		"a lower-case scheme only": {"Authorization": {"bearer " + fixture.token}},
	}
	for callName, call := range calls {
		for headerName, header := range headers {
			t.Run(callName+": "+headerName, func(t *testing.T) {
				err := call(header)

				require.Error(t, err)
				assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
				assert.Equal(t, "agent token is missing or invalid", connectMessage(t, err))
			})
		}
	}
}

func TestHandler_CallsAnswerForTheTokensProjectOnly(t *testing.T) {
	ctx := context.Background()
	created := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

	t.Run("spawn", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", RootPath: "/repo", IsOpen: true}, nil)
		fixture.links.On("FindByAgentID", mock.Anything, "h1").Return(&AgentWorktree{WorktreeID: "wt-h", Branch: "cajex/h1"}, nil)
		fixture.worktrees.On("Get", mock.Anything, "wt-h").Return(worktree.WorktreeDto{WorktreeID: "wt-h", RepositoryPath: "/repo", RepositoryPlace: ".", Branch: "cajex/h1"}, nil)
		fixture.projects.On("Locate", mock.Anything, project.LocatePlaceDto{ProjectID: "p1", Place: "src"}).
			Return(project.ProjectPlaceDto{ProjectID: "p1", ProjectName: "shop", RepositoryFolder: "/repo", RepositoryPlace: ".", SubFolder: "src"}, nil)
		fixture.worktrees.On("Create", mock.Anything, worktree.CreateWorktreeDto{
			ProjectID: "p1", ProjectName: "shop", RepositoryPath: "/repo", RepositoryPlace: ".", OwnerName: "Tester", Branch: "feature/tests", BaseBranch: "cajex/h1",
		}).
			Return(worktree.WorktreeDto{WorktreeID: "wt-2", Branch: "cajex/tester", BaseBranch: "cajex/h1", CheckoutPath: "/repo/.worktrees/wt-2"}, nil)
		launch := agentprogram.ProgramLaunchVo{Kind: agentprogram.AgentProgramCodex, Executable: "/opt/codex", Model: "gpt-5.5", PermissionLevel: agentprogram.PermissionLevelApproveEdits, ReceivesTurnReminders: true}
		fixture.chooser.ExpectedCalls = nil
		fixture.chooser.On("Choose", agentprogram.ProgramChoiceDto{Program: "codex", Model: "gpt-5.5", PermissionLevel: "approve_edits"}).Return(launch, nil)
		fixture.agents.On("Start", mock.Anything, mock.MatchedBy(func(dto agent.StartAgentDto) bool {
			return dto.ProjectID == "p1" && dto.ParentAgentID == "h1" && dto.SpawnDepth == 2 && dto.Launch != nil && assert.ObjectsAreEqual(launch, *dto.Launch) &&
				dto.Task == "write tests" && dto.WorkingDirectory == "/repo/.worktrees/wt-2/src"
		})).Return(agent.AgentDto{
			ID: "a2", Name: "Tester", Role: "tester", Status: agent.AgentStatusRunning, ParentAgentID: "h1", SpawnDepth: 2, WorkingDirectory: "/repo/.worktrees/wt-2", CreatedAt: created,
			Model: "gpt-5.5", Program: agentprogram.AgentProgramCodex, PermissionLevel: agentprogram.PermissionLevelApproveEdits, ReceivesTurnReminders: true,
		}, nil)
		fixture.links.On("Create", mock.Anything, mock.Anything).Return(nil)
		fixture.reports.ExpectedCalls = nil
		fixture.reports.On("Reminders", mock.Anything, agentprogram.AgentProgramCodex, "gpt-5.5").Return([]string{"Codex did not report the model gpt-5.5"})

		response, err := fixture.client.SpawnAgent(ctx, authorized(fixture, &orchestratorv1.SpawnAgentRequest{
			Name: "Tester", Role: "tester", TaskPrompt: "write tests", Place: "src", Branch: "feature/tests",
			Program: "codex", Model: "gpt-5.5", PermissionLevel: "approve_edits",
		}))

		require.NoError(t, err)
		assert.Equal(t, []string{"Codex did not report the model gpt-5.5"}, response.Msg.GetReminders())
		spawned := response.Msg.GetAgent()
		assert.Equal(t, "a2", spawned.GetAgentId())
		assert.Equal(t, "tester", spawned.GetRole())
		assert.Equal(t, "running", spawned.GetStatus())
		assert.Equal(t, "h1", spawned.GetParentAgentId())
		assert.Equal(t, uint32(2), spawned.GetSpawnDepth())
		assert.Equal(t, "cajex/tester", spawned.GetBranch())
		assert.Equal(t, "cajex/h1", spawned.GetBaseBranch())
		assert.Equal(t, "/repo/.worktrees/wt-2", spawned.GetWorkingDirectory())
		assert.Equal(t, created.UnixMilli(), spawned.GetCreatedAtUnixMilli())
		assert.Equal(t, "codex", spawned.GetProgram())
		assert.Equal(t, "gpt-5.5", spawned.GetModel())
		assert.Equal(t, "approve_edits", spawned.GetPermissionLevel())
		assert.True(t, spawned.GetReceivesTurnReminders())
		assert.True(t, spawned.GetTurnReminder(), "the old name says the same")
	})
	t.Run("a refusal keeps its meaning on the wire", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()

		_, err := fixture.client.SpawnAgent(ctx, authorized(fixture, &orchestratorv1.SpawnAgentRequest{Name: "Boss", Role: "manager", TaskPrompt: "t"}))

		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
		assert.Equal(t, "role must be one of architect, coder, reviewer, tester, researcher", connectMessage(t, err))
	})
	t.Run("list", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.agents.On("List", mock.Anything, "p1").Return([]agent.AgentDto{{ID: "r1", Name: "R1"}, {ID: "h1", Name: "H1", ParentAgentID: "r1", SpawnDepth: 1}}, nil)
		fixture.links.On("ListByProject", mock.Anything, "p1").Return(nil, nil)
		fixture.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{}, nil)
		fixture.projects.On("RepositoryPlaces", mock.Anything, "p1", mock.Anything).Return(map[string]string{"": "backend"}, nil)

		response, err := fixture.client.ListAgents(ctx, authorized(fixture, &orchestratorv1.ListAgentsRequest{}))

		require.NoError(t, err)
		require.Len(t, response.Msg.GetAgents(), 2)
		assert.Equal(t, "r1", response.Msg.GetAgents()[0].GetAgentId())
		assert.Equal(t, "r1", response.Msg.GetAgents()[1].GetParentAgentId())
		assert.Equal(t, "backend", response.Msg.GetAgents()[0].GetRepository())
	})
	t.Run("send", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1", Name: "H1"}, nil)
		fixture.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1"}, nil)
		fixture.messages.On("Create", mock.Anything, mock.MatchedBy(func(record *Message) bool { return record.Body == "use JWT" })).Return(nil)

		response, err := fixture.client.SendMessage(ctx, authorized(fixture, &orchestratorv1.SendMessageRequest{TargetAgentId: "r1", Body: "use JWT"}))

		require.NoError(t, err)
		assert.Regexp(t, `^msg-[0-9a-f]{12}$`, response.Msg.GetMessageId())
	})
	t.Run("a waiting command of an agent nobody wakes is let go; one that is not its program's is refused", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.agents.On("CheckHookOrigin", "h1", mock.MatchedBy(func(origin agent.HookOriginVo) bool { return origin.Protocol == "claude-code" })).Return(nil)
		fixture.agents.On("CheckHookOrigin", "h1", mock.Anything).Return(agent.ErrReportOriginNotProgram)

		_, outside := fixture.awaitWake(ctx, "claude-code")
		fixture.caller = authorization.CallerVo{Kind: authorization.CallerKindAgent, Source: authorization.CallerSourceAgentWork, AgentID: "h1"}
		released, err := fixture.awaitWake(ctx, "claude-code")
		_, foreign := fixture.awaitWake(ctx, "codex")

		require.NoError(t, err)
		assert.Equal(t, "ended", released.GetOutcome())
		assert.Empty(t, released.GetText())
		assert.Equal(t, agent.ErrReportOriginNotProgram.Error(), connectMessage(t, foreign))
		assert.Equal(t, agent.ErrReportOriginNotProgram.Error(), connectMessage(t, outside), "the token alone is not the agent's own work")
	})
	t.Run("inbox", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.messages.On("TakeUnread", mock.Anything, "p1", "h1", mock.Anything).Return([]Message{
			{ID: "m1", SenderAgentID: "r1", SenderName: "R1", Kind: "request", Body: "use JWT", CreatedAt: created},
			{ID: "m2", SenderAgentID: "r1", SenderName: "R1", Kind: "result_report", Body: "done", CreatedAt: created},
		}, nil)

		response, err := fixture.client.ReadInbox(ctx, authorized(fixture, &orchestratorv1.ReadInboxRequest{}))

		require.NoError(t, err)
		require.Len(t, response.Msg.GetMessages(), 2)
		first, second := response.Msg.GetMessages()[0], response.Msg.GetMessages()[1]
		assert.Equal(t, "m1", first.GetMessageId())
		assert.Equal(t, "R1", first.GetSenderName())
		assert.Equal(t, orchestratorv1.MessageKind_MESSAGE_KIND_MESSAGE, first.GetKind())
		assert.Equal(t, "use JWT", first.GetBody())
		assert.Equal(t, created.UnixMilli(), first.GetSentAtUnixMilli())
		assert.Equal(t, orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT, second.GetKind())
	})
	t.Run("report", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", Name: "H1", ParentAgentID: "r1"}, nil)
		fixture.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1"}, nil)
		fixture.links.On("FindByAgentID", mock.Anything, "h1").Return(&AgentWorktree{WorktreeID: "wt-1"}, nil)
		fixture.counter.On("DiffStats", mock.Anything, "wt-1").Return(worktree.DiffStatsDto{FilesChanged: 1, Insertions: 3, Deletions: 2}, nil)
		fixture.messages.On("Create", mock.Anything, mock.Anything).Return(nil)

		response, err := fixture.client.ReportResult(ctx, authorized(fixture, &orchestratorv1.ReportResultRequest{Summary: "login done"}))

		require.NoError(t, err)
		assert.Equal(t, "r1", response.Msg.GetParentAgentId())
		assert.Equal(t, uint32(1), response.Msg.GetStats().GetFilesChanged())
		assert.Equal(t, uint32(3), response.Msg.GetStats().GetInsertions())
		assert.Equal(t, uint32(2), response.Msg.GetStats().GetDeletions())
		assert.NotEmpty(t, response.Msg.GetMessageId())
	})
	for name, report := range map[string]*orchestratorv1.ReportProgramSessionRequest{
		"report-session": {ProgramSessionId: "sess-B", Sequence: 7, HookProtocol: "claude-code"},
		"report-session of an older hook command, with the old name": {ProgramSessionId: "sess-B", Seq: 7, HookProtocol: "claude-code"},
		"report-session with both names: the new one counts":         {ProgramSessionId: "sess-B", Sequence: 7, Seq: 3, HookProtocol: "claude-code"},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newDeliveryFixture(t)
			fixture.callerIsLive()
			fixture.sessions.On("RecordProgramSession", mock.Anything, agent.ProgramSessionReportDto{
				AgentID: "h1", ProgramSessionID: "sess-B", Sequence: 7,
				Origin: agent.HookOriginVo{Protocol: "claude-code"},
			}).Return(true, nil).Once()

			response, err := fixture.client.ReportProgramSession(ctx, authorized(fixture, report))

			require.NoError(t, err)
			assert.True(t, response.Msg.GetRecorded())
			fixture.sessions.AssertExpectations(t)
		})
	}
	t.Run("report-session maps invalid id, wrong origin and not-running errors on the wire", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.sessions.On("RecordProgramSession", mock.Anything, agent.ProgramSessionReportDto{
			AgentID: "h1", ProgramSessionID: "--bad", Sequence: 1,
		}).Return(false, agent.ErrProgramSessionInvalid).Once()
		fixture.sessions.On("RecordProgramSession", mock.Anything, agent.ProgramSessionReportDto{
			AgentID: "h1", ProgramSessionID: "sess-1", Sequence: 2,
		}).Return(false, agent.ErrAgentNotRunning.Reworded("agent h1 is not running")).Once()
		fixture.sessions.On("RecordProgramSession", mock.Anything, agent.ProgramSessionReportDto{
			AgentID: "h1", ProgramSessionID: "sess-2", Sequence: 3,
			Origin: agent.HookOriginVo{Protocol: "antigravity"},
		}).Return(false, agent.ErrReportOriginNotProgram).Once()

		_, invalidErr := fixture.client.ReportProgramSession(ctx, authorized(fixture, &orchestratorv1.ReportProgramSessionRequest{
			ProgramSessionId: "--bad", Sequence: 1,
		}))
		_, stoppedErr := fixture.client.ReportProgramSession(ctx, authorized(fixture, &orchestratorv1.ReportProgramSessionRequest{
			ProgramSessionId: "sess-1", Sequence: 2,
		}))
		_, originErr := fixture.client.ReportProgramSession(ctx, authorized(fixture, &orchestratorv1.ReportProgramSessionRequest{
			ProgramSessionId: "sess-2", Sequence: 3, HookProtocol: "antigravity",
		}))

		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(invalidErr))
		assert.Equal(t, "program session id is not valid", connectMessage(t, invalidErr))
		assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(stoppedErr))
		assert.Equal(t, "agent h1 is not running", connectMessage(t, stoppedErr))
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(originErr))
		assert.Equal(t, "the report does not come from the agent's own program", connectMessage(t, originErr))
	})
	t.Run("inbox with hook protocol maps origin refusal to permission denied", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.callerIsLive()
		fixture.agents.On("CheckHookOrigin", "h1", agent.HookOriginVo{Protocol: "antigravity"}).
			Return(agent.ErrReportOriginNotProgram).Once()

		_, err := fixture.client.ReadInbox(ctx, authorized(fixture, &orchestratorv1.ReadInboxRequest{HookProtocol: "antigravity"}))

		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
		assert.Equal(t, "the report does not come from the agent's own program", connectMessage(t, err))
	})
	t.Run("a failing use case is refused on every call", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.agents.On("List", mock.Anything, "p1").Return(nil, errBoom)
		fixture.messages.On("TakeUnread", mock.Anything, "p1", "h1", mock.Anything).Return(nil, errBoom)
		fixture.agents.On("Get", mock.Anything, "h1").Return(nil, errBoom)

		_, listErr := fixture.client.ListAgents(ctx, authorized(fixture, &orchestratorv1.ListAgentsRequest{}))
		_, inboxErr := fixture.client.ReadInbox(ctx, authorized(fixture, &orchestratorv1.ReadInboxRequest{}))
		_, sendErr := fixture.client.SendMessage(ctx, authorized(fixture, &orchestratorv1.SendMessageRequest{TargetAgentId: "r1", Body: "x"}))
		_, reportErr := fixture.client.ReportResult(ctx, authorized(fixture, &orchestratorv1.ReportResultRequest{Summary: "x"}))

		assert.Equal(t, connect.CodeInternal, connect.CodeOf(listErr))
		assert.Equal(t, connect.CodeInternal, connect.CodeOf(inboxErr))
		assert.Equal(t, connect.CodeInternal, connect.CodeOf(sendErr))
		assert.Equal(t, connect.CodeInternal, connect.CodeOf(reportErr))
	})
}

// connectMessage is the message of the Connect error err is, or wraps.
func connectMessage(t *testing.T, err error) string {
	t.Helper()
	var connectError *connect.Error
	require.ErrorAs(t, err, &connectError)
	return connectError.Message()
}
