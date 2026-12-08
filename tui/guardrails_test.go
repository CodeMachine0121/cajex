package tui

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
)

func TestWorkspaceDomain_GuardrailMarks(t *testing.T) {
	workspace := NewWorkspaceDomain()
	workspace.Apply(WorkspaceSnapshotDto{
		Projects:         []ProjectDto{{ProjectID: "p1", Open: true}, {ProjectID: "p2"}},
		Agents:           []AgentDto{agentOf("r1", "p1", "", AgentStatusFrozen, 1), agentOf("h2", "p1", "", AgentStatusQueued, 2), agentOf("r2", "p1", "", AgentStatusRunning, 3)},
		FrozenProjectIDs: []string{"p1"},
		Warnings:         []RateLimitWarningDto{{ProjectID: "p2", RefusedCount: 3}},
	})

	assert.True(t, workspace.IsFrozen("p1"))
	assert.False(t, workspace.IsFrozen("p2"))
	warning, flagged := workspace.Warning("p2")
	assert.True(t, flagged)
	assert.Equal(t, 3, warning.RefusedCount)
	_, flagged = workspace.Warning("p1")
	assert.False(t, flagged)
	assert.Equal(t, []RateLimitWarningDto{{ProjectID: "p2", RefusedCount: 3}}, workspace.Warnings())
	assert.Equal(t, 2, workspace.LiveAgentCount("p1"), "frozen agents are live, queued ones are not")
}

func TestMessageDto_BodyLines(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		width    int
		expected []string
	}{
		{name: "A short text is one line", body: "use JWT", width: 20, expected: []string{"use JWT"}},
		{name: "A long text is wrapped to the width", body: "use the signed token please", width: 10, expected: []string{"use the", "signed", "token", "please"}},
		{name: "Line breaks are kept and tabs become spaces", body: "a\n\tb", width: 20, expected: []string{"a", " b"}},
		{name: "Escape sequences an agent sends are dropped", body: "\x1b[2J\x1b]0;owned\x07safe\x00\r", width: 20, expected: []string{"safe"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, MessageDto{Body: tt.body}.BodyLines(tt.width))
		})
	}
}

var guardedSnapshot = WorkspaceSnapshotDto{
	RepositoryPath: "/alpha",
	Projects:       []ProjectDto{{ProjectID: "p1", Name: "alpha", RootPath: "/alpha", Open: true}, {ProjectID: "p2", Name: "beta", RootPath: "/beta", Open: true}},
	Agents: []AgentDto{
		agentOf("a1", "p1", "", AgentStatusFrozen, 1),
		{AgentID: "q1", ProjectID: "p1", ParentAgentID: "a1", Name: "q1", Status: AgentStatusQueued, QueuePosition: 1, CreatedAtUnixMilli: 2},
	},
}

func TestModel_GuardrailBadgesAndMarks(t *testing.T) {
	t.Run("Queued and frozen agents show QUEUE with its place and FROZEN", func(t *testing.T) {
		h := newHarness(t)
		snapshot := guardedSnapshot
		snapshot.FrozenProjectIDs = []string{"p1"}
		h.show(snapshot)

		view := screen(h.model)

		assert.Regexp(t, regexp.MustCompile(`FROZEN\s+a1`), view)
		assert.Regexp(t, regexp.MustCompile(`QUEUE\s+q1\s+#1`), view)
	})
	t.Run("The rail marks a frozen project and a flagged project", func(t *testing.T) {
		h := newHarness(t)
		snapshot := guardedSnapshot
		snapshot.FrozenProjectIDs = []string{"p1"}
		snapshot.Warnings = []RateLimitWarningDto{{ProjectID: "p2", RefusedCount: 2}}
		h.show(snapshot)

		view := screen(h.model)

		assert.Regexp(t, regexp.MustCompile(`alpha\s+‖ 1`), view)
		assert.Regexp(t, regexp.MustCompile(`beta\s+! 0`), view)
	})
}

func TestModel_StatusBarWarning(t *testing.T) {
	tests := []struct {
		name     string
		warnings []RateLimitWarningDto
		expected string
	}{
		{name: "One flagged project is named with its refused count", warnings: []RateLimitWarningDto{{ProjectID: "p1", RefusedCount: 2}}, expected: "! rate limit hit in alpha (2 refused) · c clear"},
		{name: "Several flagged projects name the first and count the rest", warnings: []RateLimitWarningDto{{ProjectID: "p1", RefusedCount: 2}, {ProjectID: "p2", RefusedCount: 1}}, expected: "! rate limit hit in alpha and 1 more"},
		{name: "A project that is not in the list is named by its id", warnings: []RateLimitWarningDto{{ProjectID: "p9", RefusedCount: 1}}, expected: "! rate limit hit in p9 (1 refused)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			snapshot := guardedSnapshot
			snapshot.Warnings = tt.warnings
			h.show(snapshot)

			assert.Contains(t, screen(h.model), tt.expected)
		})
	}
	t.Run("A fresher action message replaces the warning, which returns when it expires", func(t *testing.T) {
		h := newHarness(t)
		snapshot := guardedSnapshot
		snapshot.Warnings = []RateLimitWarningDto{{ProjectID: "p1", RefusedCount: 2}}
		h.show(snapshot)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(snapshot, nil).Maybe()
		h.daemon.On("Freeze", mock.Anything, "p1").Return(nil)

		press(h.model, key("f"))
		during := screen(h.model)
		h.model.Update(statusExpiredMsg{sequence: h.model.statusSeq})

		assert.Contains(t, during, "✓ froze alpha")
		assert.NotContains(t, during, "rate limit hit")
		assert.Contains(t, screen(h.model), "rate limit hit in alpha")
	})
	t.Run("A middle width shows the guardrail keys", func(t *testing.T) {
		h := newHarness(t)
		h.show(WorkspaceSnapshotDto{})

		h.model.Update(tea.WindowSizeMsg{Width: 90, Height: 24})

		assert.Contains(t, screen(h.model), "f freeze · F freeze all · v messages")
	})
}

func TestModel_FreezeKeys(t *testing.T) {
	tests := []struct {
		name           string
		snapshot       WorkspaceSnapshotDto
		keys           []tea.KeyPressMsg
		expectCall     func(*MockDaemonProxy)
		expectedStatus string
	}{
		{
			name: "f freezes the selected project", snapshot: guardedSnapshot, keys: []tea.KeyPressMsg{key("f")},
			expectCall:     func(d *MockDaemonProxy) { d.On("Freeze", mock.Anything, "p1").Return(nil) },
			expectedStatus: "✓ froze alpha",
		},
		{
			name: "f thaws a frozen project", snapshot: WorkspaceSnapshotDto{
				RepositoryPath: "/alpha", Projects: guardedSnapshot.Projects, Agents: guardedSnapshot.Agents, FrozenProjectIDs: []string{"p1"},
			},
			keys:           []tea.KeyPressMsg{key("f")},
			expectCall:     func(d *MockDaemonProxy) { d.On("Thaw", mock.Anything, "p1").Return(nil) },
			expectedStatus: "✓ thawed alpha",
		},
		{
			name: "F freezes all projects", snapshot: guardedSnapshot, keys: []tea.KeyPressMsg{key("F")},
			expectCall:     func(d *MockDaemonProxy) { d.On("Freeze", mock.Anything, "").Return(nil) },
			expectedStatus: "✓ froze all projects",
		},
		{
			name: "shift+f is the same kill switch", snapshot: guardedSnapshot, keys: []tea.KeyPressMsg{{Code: 'f', Mod: tea.ModShift}},
			expectCall:     func(d *MockDaemonProxy) { d.On("Freeze", mock.Anything, "").Return(nil) },
			expectedStatus: "✓ froze all projects",
		},
		{
			name: "c clears the warning of the selected project", snapshot: guardedSnapshot, keys: []tea.KeyPressMsg{key("c")},
			expectCall:     func(d *MockDaemonProxy) { d.On("ClearRateLimitWarning", mock.Anything, "p1").Return(nil) },
			expectedStatus: "✓ cleared warning of alpha",
		},
		{
			name: "The Daemon's refusal is shown", snapshot: guardedSnapshot, keys: []tea.KeyPressMsg{key("f")},
			expectCall:     func(d *MockDaemonProxy) { d.On("Freeze", mock.Anything, "p1").Return(errors.New("project not found")) },
			expectedStatus: "✗ project not found",
		},
		{
			name: "f without a project explains what to select", snapshot: WorkspaceSnapshotDto{}, keys: []tea.KeyPressMsg{key("f")},
			expectCall: func(*MockDaemonProxy) {}, expectedStatus: "select a project first",
		},
		{
			name: "c without a project explains what to select", snapshot: WorkspaceSnapshotDto{}, keys: []tea.KeyPressMsg{key("c")},
			expectCall: func(*MockDaemonProxy) {}, expectedStatus: "select a project first",
		},
		{
			name: "v without a project explains what to select", snapshot: WorkspaceSnapshotDto{}, keys: []tea.KeyPressMsg{key("v")},
			expectCall: func(*MockDaemonProxy) {}, expectedStatus: "select a project first",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.show(tt.snapshot)
			tt.expectCall(h.daemon)
			h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(tt.snapshot, nil).Maybe()

			press(h.model, tt.keys...)

			assert.Contains(t, screen(h.model), tt.expectedStatus)
			h.daemon.AssertExpectations(t)
		})
	}

	t.Run("The palette offers thaw all and freeze actions", func(t *testing.T) {
		h := newHarness(t)
		h.show(guardedSnapshot)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(guardedSnapshot, nil).Maybe()
		h.daemon.On("Thaw", mock.Anything, "").Return(nil)
		h.daemon.On("Thaw", mock.Anything, "p1").Return(nil)

		press(h.model, key("ctrl+k"))
		text(h.model, "thaw all")
		press(h.model, key("enter"))
		all := screen(h.model)
		press(h.model, key("ctrl+k"))
		text(h.model, "thaw project")
		press(h.model, key("enter"))

		assert.Contains(t, all, "✓ thawed all projects")
		assert.Contains(t, screen(h.model), "✓ thawed alpha")
		h.daemon.AssertExpectations(t)
	})
}

func TestModel_MessagesPane(t *testing.T) {
	sent := time.Date(2026, 12, 9, 10, 0, 7, 0, time.Local)
	messages := []MessageDto{
		{SenderName: "R1", RecipientName: "H1", Body: "use JWT", SentAtUnixMilli: sent.UnixMilli()},
		{SenderName: "H1", RecipientName: "R1", IsReport: true, Body: "login done", SentAtUnixMilli: sent.Add(time.Minute).UnixMilli()},
	}
	t.Run("v shows the project's messages oldest first and v again returns to the preview", func(t *testing.T) {
		h := newHarness(t)
		h.show(guardedSnapshot)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(guardedSnapshot, nil).Maybe()
		h.daemon.On("ListMessages", mock.Anything, "p1").Return(messages, nil)

		press(h.model, key("v"))
		view := screen(h.model)
		press(h.model, key("v"))

		assert.Contains(t, view, "Messages · alpha · 2")
		assert.Contains(t, view, sent.Format("15:04:05")+" R1 → H1")
		assert.Contains(t, view, "use JWT")
		assert.Regexp(t, regexp.MustCompile(`H1 → R1 report`), view)
		assert.Contains(t, view, "login done")
		assert.Less(t, strings.Index(view, "use JWT"), strings.Index(view, "login done"))
		assert.Contains(t, screen(h.model), "Preview")
		assert.NotContains(t, screen(h.model), "Messages ·")
	})
	t.Run("An empty project says there are no messages", func(t *testing.T) {
		h := newHarness(t)
		h.show(guardedSnapshot)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(guardedSnapshot, nil).Maybe()
		h.daemon.On("ListMessages", mock.Anything, "p1").Return([]MessageDto{}, nil)

		press(h.model, key("v"))

		assert.Contains(t, screen(h.model), "No messages")
	})
	t.Run("A long conversation is scrolled so the newest message is visible", func(t *testing.T) {
		h := newHarness(t)
		h.show(guardedSnapshot)
		var many []MessageDto
		for index := range 60 {
			many = append(many, MessageDto{SenderName: "R1", RecipientName: "H1", Body: strings.Repeat("x", index+1), SentAtUnixMilli: sent.UnixMilli()})
		}
		many[59].Body = "the newest"
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(guardedSnapshot, nil).Maybe()
		h.daemon.On("ListMessages", mock.Anything, "p1").Return(many, nil)

		press(h.model, key("v"))

		assert.Contains(t, screen(h.model), "the newest")
	})
	t.Run("A message list that cannot be read fails the refresh", func(t *testing.T) {
		h := newHarness(t)
		h.show(guardedSnapshot)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(guardedSnapshot, nil).Maybe()
		h.daemon.On("ListMessages", mock.Anything, "p1").Return(nil, errors.New("project not found"))

		press(h.model, key("v"))

		assert.Contains(t, screen(h.model), "✗ project not found")
	})
	t.Run("Moving to another project forgets the old messages", func(t *testing.T) {
		h := newHarness(t)
		h.show(guardedSnapshot)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(guardedSnapshot, nil).Maybe()
		h.daemon.On("ListMessages", mock.Anything, mock.Anything).Return(messages, nil).Once()
		h.daemon.On("ListMessages", mock.Anything, "p2").Return([]MessageDto{}, nil)
		press(h.model, key("v"))

		press(h.model, key("j"))

		assert.Contains(t, screen(h.model), "Messages · beta · 0")
	})
}

func TestDaemonProxy_Guardrails(t *testing.T) {
	ctx := context.Background()
	t.Run("A snapshot carries queue positions, frozen projects and warnings", func(t *testing.T) {
		proxy, projects, agents, _ := newProxyWithMocks()
		messages := proxy.messages.(*mockMessageClient)
		messages.ExpectedCalls = nil
		messages.On("ListRateLimitWarnings", mock.Anything).Return(connect.NewResponse(&orchestratorv1.ListRateLimitWarningsResponse{
			Warnings: []*orchestratorv1.RateLimitWarning{{ProjectId: "p1", RefusedCount: 2}},
		}), nil)
		projects.On("ListProjects", mock.Anything).Return(connect.NewResponse(&projectv1.ListProjectsResponse{}), nil)
		agents.On("ListAgents", mock.Anything).Return(connect.NewResponse(&agentv1.ListAgentsResponse{
			Agents: []*agentv1.Agent{
				{AgentId: "q", Status: agentv1.AgentStatus_AGENT_STATUS_QUEUED, QueuePosition: 2},
				{AgentId: "f", Status: agentv1.AgentStatus_AGENT_STATUS_FROZEN},
			},
			FrozenProjectIds: []string{"p1"},
		}), nil)

		snapshot, err := proxy.Snapshot(ctx, "")

		require.NoError(t, err)
		assert.Equal(t, AgentStatusQueued, snapshot.Agents[0].Status)
		assert.Equal(t, 2, snapshot.Agents[0].QueuePosition)
		assert.Equal(t, AgentStatusFrozen, snapshot.Agents[1].Status)
		assert.Equal(t, []string{"p1"}, snapshot.FrozenProjectIDs)
		assert.Equal(t, []RateLimitWarningDto{{ProjectID: "p1", RefusedCount: 2}}, snapshot.Warnings)
	})
	t.Run("A snapshot fails when the warnings cannot be listed", func(t *testing.T) {
		proxy, projects, agents, _ := newProxyWithMocks()
		messages := proxy.messages.(*mockMessageClient)
		messages.ExpectedCalls = nil
		messages.On("ListRateLimitWarnings", mock.Anything).Return(nil, connect.NewError(connect.CodeUnavailable, errors.New("gone")))
		projects.On("ListProjects", mock.Anything).Return(connect.NewResponse(&projectv1.ListProjectsResponse{}), nil)
		agents.On("ListAgents", mock.Anything).Return(connect.NewResponse(&agentv1.ListAgentsResponse{}), nil)

		_, err := proxy.Snapshot(ctx, "")

		assert.ErrorIs(t, err, ErrDaemonUnreachable)
	})
	t.Run("Freeze and thaw name one project or all", func(t *testing.T) {
		proxy, _, agents, _ := newProxyWithMocks()
		agents.On("FreezeProjects", mock.Anything, &agentv1.FreezeProjectsRequest{Project: "p1"}).Return(nil)
		agents.On("FreezeProjects", mock.Anything, &agentv1.FreezeProjectsRequest{All: true}).Return(nil)
		agents.On("ThawProjects", mock.Anything, &agentv1.ThawProjectsRequest{Project: "p1"}).Return(nil)
		agents.On("ThawProjects", mock.Anything, &agentv1.ThawProjectsRequest{All: true}).Return(connect.NewError(connect.CodeNotFound, errors.New("project not found")))

		assert.NoError(t, proxy.Freeze(ctx, "p1"))
		assert.NoError(t, proxy.Freeze(ctx, ""))
		assert.NoError(t, proxy.Thaw(ctx, "p1"))
		assert.EqualError(t, proxy.Thaw(ctx, ""), "project not found")
	})
	t.Run("Messages are mapped and warnings cleared", func(t *testing.T) {
		proxy, _, _, _ := newProxyWithMocks()
		messages := proxy.messages.(*mockMessageClient)
		messages.On("ListMessages", mock.Anything, "p1").Return(connect.NewResponse(&orchestratorv1.ListMessagesResponse{
			Messages: []*orchestratorv1.ProjectMessage{
				{SenderName: "R1", RecipientName: "H1", Kind: orchestratorv1.MessageKind_MESSAGE_KIND_MESSAGE, Body: "use JWT", SentAtUnixMilli: 5},
				{SenderName: "H1", RecipientName: "R1", Kind: orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT, Body: "done", SentAtUnixMilli: 6},
			},
		}), nil)
		messages.On("ListMessages", mock.Anything, "ghost").Return(nil, connect.NewError(connect.CodeNotFound, errors.New("project not found")))
		messages.On("ClearRateLimitWarning", mock.Anything, "p1").Return(nil)

		listed, err := proxy.ListMessages(ctx, "p1")
		require.NoError(t, err)
		assert.Equal(t, []MessageDto{
			{SenderName: "R1", RecipientName: "H1", Body: "use JWT", SentAtUnixMilli: 5},
			{SenderName: "H1", RecipientName: "R1", IsReport: true, Body: "done", SentAtUnixMilli: 6},
		}, listed)
		_, err = proxy.ListMessages(ctx, "ghost")
		assert.EqualError(t, err, "project not found")
		assert.NoError(t, proxy.ClearRateLimitWarning(ctx, "p1"))
	})
}
