package main

import (
	"bytes"
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
)

// mockTeamService is the Daemon's side of the team commands; a call is matched on its token and message text.
type mockTeamService struct {
	mock.Mock
	orchestratorv1connect.UnimplementedOrchestratorServiceHandler
}

func (m *mockTeamService) SpawnAgent(_ context.Context, request *connect.Request[orchestratorv1.SpawnAgentRequest]) (*connect.Response[orchestratorv1.SpawnAgentResponse], error) {
	args := m.Called(request.Header().Get("Authorization"), request.Msg.GetModel())
	return connect.NewResponse(args.Get(0).(*orchestratorv1.SpawnAgentResponse)), args.Error(1)
}

func (m *mockTeamService) LookAtPrograms(_ context.Context, request *connect.Request[orchestratorv1.LookAtProgramsRequest]) (*connect.Response[orchestratorv1.LookAtProgramsResponse], error) {
	args := m.Called(request.Header().Get("Authorization"), request.Msg.GetFresh())
	return connect.NewResponse(args.Get(0).(*orchestratorv1.LookAtProgramsResponse)), args.Error(1)
}

func (m *mockTeamService) LookAtAgent(_ context.Context, request *connect.Request[orchestratorv1.LookAtAgentRequest]) (*connect.Response[orchestratorv1.LookAtAgentResponse], error) {
	args := m.Called(request.Header().Get("Authorization"), request.Msg.GetAgentId(), request.Msg.GetLines())
	return connect.NewResponse(args.Get(0).(*orchestratorv1.LookAtAgentResponse)), args.Error(1)
}

func (m *mockTeamService) TypeToAgent(_ context.Context, request *connect.Request[orchestratorv1.TypeToAgentRequest]) (*connect.Response[orchestratorv1.TypeToAgentResponse], error) {
	args := m.Called(request.Header().Get("Authorization"), request.Msg.GetAgentId(), request.Msg.GetText(), request.Msg.GetSubmit())
	return connect.NewResponse(&orchestratorv1.TypeToAgentResponse{}), args.Error(0)
}

func (m *mockTeamService) SendMessage(_ context.Context, request *connect.Request[orchestratorv1.SendMessageRequest]) (*connect.Response[orchestratorv1.SendMessageResponse], error) {
	args := m.Called(request.Header().Get("Authorization"), request.Msg.GetTargetAgentId(), request.Msg.GetBody(), request.Msg.GetKind(), request.Msg.GetReplyTo())
	return connect.NewResponse(args.Get(0).(*orchestratorv1.SendMessageResponse)), args.Error(1)
}

func (m *mockTeamService) ListAgents(_ context.Context, request *connect.Request[orchestratorv1.ListAgentsRequest]) (*connect.Response[orchestratorv1.ListAgentsResponse], error) {
	args := m.Called(request.Header().Get("Authorization"))
	return connect.NewResponse(args.Get(0).(*orchestratorv1.ListAgentsResponse)), args.Error(1)
}

func TestRunOrchestrator_WatchingATeam(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC).UnixMilli()
	refusal := connect.NewError(connect.CodeFailedPrecondition, assert.AnError)
	tests := []struct {
		name           string
		args           []string
		setup          func(service *mockTeamService)
		expectedCode   int
		expectedOutput string
		expectedErrors string
	}{
		{
			name: "the programs, asked again", args: []string{"programs", "--fresh"},
			setup: func(service *mockTeamService) {
				service.On("LookAtPrograms", "Bearer tok", true).Return(&orchestratorv1.LookAtProgramsResponse{HighestPermissionLevel: "auto", Programs: []*orchestratorv1.ProgramReport{
					{
						Id: "antigravity", Name: "Antigravity", Installed: true, IsDefault: true, PermissionLevels: []string{"ask_every_time", "auto"}, Wake: "woken", WasWakeTried: true,
						Models: &orchestratorv1.ProgramModels{State: "listed", Names: []string{"m-1", "m\x1b[2J-2"}},
						Allowance: &orchestratorv1.ProgramAllowance{State: "known", LearnedAgoMilli: 61500, Limits: []*orchestratorv1.AllowanceLimit{
							{Name: "Weekly limit", PercentLeft: 22.5, ResetsAtUnixMilli: at}, {Name: "Other limit", PercentLeft: 100},
						}},
					},
					{
						Id: "claude-code", Name: "Claude Code", Installed: true, PermissionLevels: []string{"auto"}, Wake: "woken",
						Models: &orchestratorv1.ProgramModels{State: "not_listed"}, Allowance: &orchestratorv1.ProgramAllowance{State: "failed", Reason: "no answer"},
					},
					{
						Id: "opencode", Name: "OpenCode", Installed: true, Wake: "not_woken", Models: &orchestratorv1.ProgramModels{State: "limited", Names: []string{"m-3"}},
						Allowance: &orchestratorv1.ProgramAllowance{State: "unknown"},
					},
					{Id: "junie", Name: "Junie"},
				}}, nil)
			},
			expectedOutput: "antigravity (Antigravity), default\n  permission levels: ask_every_time, auto\n  idle agents: woken\n  models: listed\n    m-1\n    m-2\n" +
				"  allowance: known, learned 1m1s ago\n    Weekly limit: 22.5% left, resets at 2026-12-01T09:30:00Z\n    Other limit: 100% left\n" +
				"claude-code (Claude Code)\n  permission levels: auto\n  idle agents: woken, not yet tried\n  models: not listed\n  allowance: failed: no answer\n" +
				"opencode (OpenCode)\n  permission levels: -\n  idle agents: not woken\n  models: limited\n    m-3\n  allowance: unknown\n" +
				"junie (Junie), not installed\nhighest permission level: auto\n",
		},
		{
			name: "the programs, as an older Daemon tells of them", args: []string{"programs"},
			setup: func(service *mockTeamService) {
				service.On("LookAtPrograms", "Bearer tok", false).Return(&orchestratorv1.LookAtProgramsResponse{Programs: []*orchestratorv1.ProgramReport{{Id: "codex", Name: "Codex", Installed: true, Default: true, Wake: "woken", WakeTried: true}}}, nil)
			},
			expectedOutput: "codex (Codex), default\n  permission levels: -\n  idle agents: woken\n  models: -\n  allowance: -\nhighest permission level: -\n",
		},
		{
			name: "the programs, from recent answers", args: []string{"programs"},
			setup: func(service *mockTeamService) {
				service.On("LookAtPrograms", "Bearer tok", false).Return(&orchestratorv1.LookAtProgramsResponse{}, nil)
			},
			expectedOutput: "highest permission level: -\n",
		},
		{
			name: "a look at a running agent", args: []string{"look", "c1", "--lines", "2"},
			setup: func(service *mockTeamService) {
				service.On("LookAtAgent", "Bearer tok", "c1", int32(2)).Return(&orchestratorv1.LookAtAgentResponse{
					AgentId: "c1", Name: "coder", Status: "running", Task: "add login", QuietMilli: new(int64(90500)), LastReport: "half\x1b[2J done\x1b]0;a title without an end\noutput: forged", LastReportAtUnixMilli: at,
					Wake: "cannot_be_woken", OutputState: "shown", Output: []string{"  a", "b\x1b]0;x\a"},
				}, nil)
			},
			expectedOutput: "coder (c1)\nstatus: running\nquiet for: 1m30s\nwhen idle: cannot be woken\ntask: add login\nlast result report at 2026-12-01T09:30:00Z:\n  half done\n  output: forged\noutput: shown\n  a\nb\n",
		},
		{
			name: "a look at an ended agent asks for every line kept", args: []string{"look", "c1"},
			setup: func(service *mockTeamService) {
				service.On("LookAtAgent", "Bearer tok", "c1", int32(100)).Return(&orchestratorv1.LookAtAgentResponse{
					AgentId: "c1", Name: "coder", Status: "exited", ExitReason: "stopped", OutputState: "not_kept",
				}, nil)
			},
			expectedOutput: "coder (c1)\nstatus: exited: stopped\ntask: -\noutput: not kept\n",
		},
		{
			name: "a number of lines beyond every range is still refused by the daemon", args: []string{"look", "c1", "--lines", "4294967297"},
			setup: func(service *mockTeamService) {
				service.On("LookAtAgent", "Bearer tok", "c1", int32(math.MaxInt32)).Return(&orchestratorv1.LookAtAgentResponse{}, refusal)
			},
			expectedCode: 1, expectedErrors: "cajex orchestrator: " + assert.AnError.Error() + "\n",
		},
		{
			name: "typing presses Enter", args: []string{"type", "c1", "continue"},
			setup: func(service *mockTeamService) {
				service.On("TypeToAgent", "Bearer tok", "c1", "continue", true).Return(nil)
			},
			expectedOutput: "typed\n",
		},
		{
			name: "typing without Enter", args: []string{"type", "c1", "y", "--no-submit"},
			setup: func(service *mockTeamService) {
				service.On("TypeToAgent", "Bearer tok", "c1", "y", false).Return(nil)
			},
			expectedOutput: "typed\n",
		},
		{
			name: "refused typing", args: []string{"type", "c1", "y"},
			setup: func(service *mockTeamService) {
				service.On("TypeToAgent", "Bearer tok", "c1", "y", true).Return(refusal)
			},
			expectedCode: 1, expectedErrors: "cajex orchestrator: " + assert.AnError.Error() + "\n",
		},
		{
			name: "refused programs", args: []string{"programs"},
			setup: func(service *mockTeamService) {
				service.On("LookAtPrograms", "Bearer tok", false).Return(&orchestratorv1.LookAtProgramsResponse{}, refusal)
			},
			expectedCode: 1, expectedErrors: "cajex orchestrator: " + assert.AnError.Error() + "\n",
		},
		{
			name: "reminders of a spawn go beside its answer", args: []string{"spawn", "--name", "W", "--role", "coder", "--task", "t", "--model", "nova-9"},
			setup: func(service *mockTeamService) {
				service.On("SpawnAgent", "Bearer tok", "nova-9").Return(&orchestratorv1.SpawnAgentResponse{
					Agent: &orchestratorv1.TeamAgent{AgentId: "w1", WorkingDirectory: "/w"}, Reminders: []string{"Junie did not report the model nova-9"},
				}, nil)
			},
			expectedOutput: "w1\t-\t/w\t-\n", expectedErrors: "reminder: Junie did not report the model nova-9\n",
		},
		{
			name: "a note, and what its sender should know", args: []string{"send", "c1", "main moved", "--kind", "note"},
			setup: func(service *mockTeamService) {
				service.On("SendMessage", "Bearer tok", "c1", "main moved", "note", "").Return(&orchestratorv1.SendMessageResponse{MessageId: "m1", Notice: "coder has ended and will not answer"}, nil)
			},
			expectedOutput: "sent m1\n", expectedErrors: "notice: coder has ended and will not answer\n",
		},
		{
			name: "a reply", args: []string{"send", "c1", "8080", "--reply-to", "m1"},
			setup: func(service *mockTeamService) {
				service.On("SendMessage", "Bearer tok", "c1", "8080", "", "m1").Return(&orchestratorv1.SendMessageResponse{MessageId: "m2"}, nil)
			},
			expectedOutput: "sent m2\n",
		},
		{name: "look needs an agent", args: []string{"look"}, setup: func(*mockTeamService) {}, expectedCode: 2, expectedErrors: orchestratorUsage},
		{name: "type needs a text", args: []string{"type", "c1"}, setup: func(*mockTeamService) {}, expectedCode: 2, expectedErrors: orchestratorUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := new(mockTeamService)
			tt.setup(service)
			home := startStandInSessionDaemon(t, service)
			t.Setenv("CAJEX_AGENT_TOKEN", "tok")
			var stdout, stderr bytes.Buffer

			code := runOrchestrator(append(tt.args, "--home", home), &stdout, &stderr)

			assert.Equal(t, tt.expectedCode, code)
			assert.Equal(t, tt.expectedOutput, stdout.String())
			assert.Equal(t, tt.expectedErrors, stderr.String())
			service.AssertExpectations(t)
		})
	}
}

// mockStopClient is the agent service as stop calls it.
type mockStopClient struct {
	mock.Mock
	agentv1connect.AgentServiceClient
}

func (m *mockStopClient) StopAgent(_ context.Context, request *connect.Request[agentv1.StopAgentRequest]) (*connect.Response[agentv1.StopAgentResponse], error) {
	args := m.Called(request.Msg.GetAgentId(), request.Msg.GetWithTeam())
	return connect.NewResponse(args.Get(0).(*agentv1.StopAgentResponse)), args.Error(1)
}

func TestAgentCommand_Stop(t *testing.T) {
	coder := &agentv1.Agent{AgentId: "c1", Name: "coder", Status: agentv1.AgentStatus_AGENT_STATUS_EXITED}
	tester := &agentv1.Agent{AgentId: "t1", Name: "tester", Status: agentv1.AgentStatus_AGENT_STATUS_EXITED}
	tests := []struct {
		name     string
		withTeam bool
		answer   *agentv1.StopAgentResponse
		expected string
	}{
		{name: "with its team, each once", withTeam: true, answer: &agentv1.StopAgentResponse{Agent: coder, Stopped: []*agentv1.Agent{tester, coder}},
			expected: `^c1 [^\n]*\nt1 [^\n]*\n$`},
		{name: "alone names who still runs", answer: &agentv1.StopAgentResponse{Agent: coder, Stopped: []*agentv1.Agent{coder}, StillRunning: []*agentv1.Agent{{AgentId: "t1", Name: "tes\x1b[2Jter"}}},
			expected: `^c1 [^\n]*\nstill running: tester \(t1\)\n$`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, stdout := new(mockStopClient), bytes.Buffer{}
			client.On("StopAgent", "c1", tt.withTeam).Return(tt.answer, nil)

			err := (&agentCommand{client: client, stdout: &stdout}).stop("c1", tt.withTeam)

			assert.NoError(t, err)
			assert.Regexp(t, tt.expected, stdout.String())
		})
	}
}

func TestRunAgent_StopWithTeam(t *testing.T) {
	rig := newTeamRig(t)
	spawned := rig.orchestrate(t, rig.tokenOf(rig.rootAgentID, 0), "spawn", "--name", "Worker", "--role", "coder", "--task", "t", "--workspace", "project_folder")
	require.Equal(t, 0, spawned.code, spawned.stderr)
	workerID := strings.Split(spawned.stdout, "\t")[0]

	code, stdout, stderr := runAgentCommand("stop", "--home", rig.home, "--with-team", rig.rootAgentID)

	require.Equal(t, 0, code, stderr)
	assert.Regexp(t, `(?m)^`+rig.rootAgentID+` .* exited `, stdout)
	assert.Regexp(t, `(?m)^`+workerID+` .* exited `, stdout)
	assert.NotContains(t, stdout, "still running")
}

func TestCountsAreWorded(t *testing.T) {
	message := &orchestratorv1.InboxMessage{}
	assert.True(t, strings.HasPrefix(unreadMessages{message}.Reminder(), "[cajex] 1 unread message\n"))
	assert.True(t, strings.HasPrefix(unreadMessages{message, message}.Reminder(), "[cajex] 2 unread messages\n"))
}

func TestReminderText_NamesEveryKindAndWhatAReplyAnswers(t *testing.T) {
	names := map[orchestratorv1.MessageKind]string{
		orchestratorv1.MessageKind_MESSAGE_KIND_REQUEST:             "request",
		orchestratorv1.MessageKind_MESSAGE_KIND_REPLY:               "reply",
		orchestratorv1.MessageKind_MESSAGE_KIND_NOTE:                "note",
		orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT:       "result report",
		orchestratorv1.MessageKind_MESSAGE_KIND_QUIET_NOTICE:        "quiet notice",
		orchestratorv1.MessageKind_MESSAGE_KIND_WAKE_FAILURE_NOTICE: "wake failure notice",
	}
	for kind, name := range names {
		assert.Equal(t, "[cajex] 1 unread message\n--- "+name+" from a (a1) at 1970-01-01T00:00:00Z, message m1 ---\n  body", unreadMessages{
			{MessageId: "m1", Kind: kind, SenderName: "a", SenderAgentId: "a1", Body: "body"},
		}.Reminder())
	}
	assert.Equal(t, "[cajex] 1 unread message\n--- reply from a (a1) at 1970-01-01T00:00:00Z, message m2 ---\nanswers message m1: which port?\n  8080", unreadMessages{
		{MessageId: "m2", Kind: orchestratorv1.MessageKind_MESSAGE_KIND_REPLY, SenderName: "a", SenderAgentId: "a1", Body: "8080", ReplyTo: "m1", ReplyToExcerpt: "which port?"},
	}.Reminder())
}

func TestRunOrchestrator_ListNotesWhatKeepsAnAgentFromItsMessages(t *testing.T) {
	service := new(mockTeamService)
	service.On("ListAgents", "Bearer tok").Return(&orchestratorv1.ListAgentsResponse{Agents: []*orchestratorv1.TeamAgent{
		{AgentId: "c1", Name: "coder", ReceivesTurnReminders: true, Wake: "cannot_be_woken"}, {AgentId: "t1", Name: "tester", ReceivesTurnReminders: true, Wake: "woken"},
		{AgentId: "o1", Name: "told by an older Daemon", TurnReminder: true, Wake: "woken"}, {AgentId: "j1", Name: "degraded", Wake: "not_woken"},
	}}, nil)
	home := startStandInSessionDaemon(t, service)
	t.Setenv("CAJEX_AGENT_TOKEN", "tok")
	var stdout, stderr strings.Builder

	require.Equal(t, 0, runOrchestrator([]string{"list", "--home", home}, &stdout, &stderr), stderr.String())

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	require.Len(t, lines, 5, "a heading and four agents")
	assert.Contains(t, lines[1], "cannot be woken")
	assert.NotContains(t, lines[2], "woken")
	assert.NotContains(t, lines[2]+lines[3], "no turn reminder")
	assert.Contains(t, lines[4], "no turn reminder")
}
