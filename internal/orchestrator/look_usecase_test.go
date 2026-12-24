package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// leadCaller is "lead", whose Agent Subtree is lead, coder and coder's tester; "other" is outside it.
var leadCaller = AgentTokenClaimsVo{ProjectID: "p1", AgentID: "lead"}

// leadReach tells the reach of the agents of p1.
func leadReach(tree *authorization.MockAgentTreeReader) *authorization.ReachUseCase {
	tree.On("ProjectAgentsOf", mock.Anything, "lead").Return([]authorization.AgentNodeVo{
		{AgentID: "lead", ProjectID: "p1"}, {AgentID: "coder", ParentAgentID: "lead", ProjectID: "p1"},
		{AgentID: "tester", ParentAgentID: "coder", ProjectID: "p1"}, {AgentID: "other", ProjectID: "p1"},
	}, nil).Maybe()
	return authorization.NewReachUseCase(tree, nil, nil)
}

func TestLookUseCase_Look(t *testing.T) {
	quietFor := 90 * time.Second
	reportedAt := now.Add(-time.Hour)
	coder := agent.AgentDto{ID: "coder", ProjectID: "p1", Name: "Coder", ParentAgentID: "lead", Status: agent.AgentStatusRunning, Task: "add login"}
	reported := func(messages *MockMessageRepository) {
		messages.On("FindLastBetween", mock.Anything, "p1", "coder", "lead", MessageKindResultReport).Return(&Message{Body: "half done", CreatedAt: reportedAt}, nil)
	}
	tests := []struct {
		name          string
		agentID       string
		lines         *int
		look          agent.AgentLookDto
		lookError     error
		setup         func(messages *MockMessageRepository)
		expected      AgentViewDto
		expectedError error
	}{
		{
			name: "Success: an agent of the subtree is shown with its output", agentID: "coder",
			look:     agent.AgentLookDto{Agent: coder, QuietFor: &quietFor, Output: []string{"a", "b", "c"}, OutputKept: true},
			setup:    reported,
			expected: AgentViewDto{AgentID: "coder", Name: "Coder", Status: "running", Wake: agentprogram.WakeOutlookNotWoken, Task: "add login", LastReport: "half done", LastReportAt: reportedAt, QuietFor: &quietFor, OutputState: OutputStateShown, Output: []string{"a", "b", "c"}},
		},
		{
			name: "Success: only the newest lines asked for", agentID: "coder", lines: new(2),
			look: agent.AgentLookDto{Agent: coder, Output: []string{"a", "b", "c"}, OutputKept: true}, setup: reported,
			expected: AgentViewDto{AgentID: "coder", Name: "Coder", Status: "running", Wake: agentprogram.WakeOutlookNotWoken, Task: "add login", LastReport: "half done", LastReportAt: reportedAt, OutputState: OutputStateShown, Output: []string{"b", "c"}},
		},
		{
			name: "Success: more lines asked for than there are", agentID: "coder", lines: new(100),
			look: agent.AgentLookDto{Agent: coder, Output: []string{"a"}, OutputKept: true}, setup: reported,
			expected: AgentViewDto{AgentID: "coder", Name: "Coder", Status: "running", Wake: agentprogram.WakeOutlookNotWoken, Task: "add login", LastReport: "half done", LastReportAt: reportedAt, OutputState: OutputStateShown, Output: []string{"a"}},
		},
		{
			name: "Success: the output of an ended agent is no longer kept", agentID: "coder",
			look: agent.AgentLookDto{Agent: agent.AgentDto{ID: "coder", ProjectID: "p1", Name: "Coder", ParentAgentID: "lead", Status: agent.AgentStatusExited, ExitReason: agent.ExitReasonProcessExited, Task: "add login"}},
			setup: func(messages *MockMessageRepository) {
				messages.On("FindLastBetween", mock.Anything, "p1", "coder", "lead", MessageKindResultReport).Return(nil, ErrMessageNotFound)
			},
			expected: AgentViewDto{AgentID: "coder", Name: "Coder", Status: "exited", Wake: agentprogram.WakeOutlookNotWoken, ExitReason: "process_exited", Task: "add login", OutputState: OutputStateNotKept},
		},
		{
			name: "Success: an agent outside the subtree is shown without its output", agentID: "other",
			look:     agent.AgentLookDto{Agent: agent.AgentDto{ID: "other", ProjectID: "p1", Name: "Other", Status: agent.AgentStatusRunning}, QuietFor: &quietFor, Output: []string{"secret"}, OutputKept: true},
			setup:    func(*MockMessageRepository) {},
			expected: AgentViewDto{AgentID: "other", Name: "Other", Status: "running", Wake: agentprogram.WakeOutlookNotWoken, QuietFor: &quietFor, OutputState: OutputStateWithheld},
		},
		{
			name: "Fail: an agent of another project reads as unknown", agentID: "stranger",
			look:  agent.AgentLookDto{Agent: agent.AgentDto{ID: "stranger", ProjectID: "p2"}, Output: []string{"secret"}, OutputKept: true},
			setup: func(*MockMessageRepository) {}, expectedError: ErrAgentNotFound,
		},
		{name: "Fail: an unknown agent", agentID: "ghost", lookError: agent.ErrAgentNotFound, setup: func(*MockMessageRepository) {}, expectedError: agent.ErrAgentNotFound},
		{name: "Fail: no lines", agentID: "coder", lines: new(0), setup: func(*MockMessageRepository) {}, expectedError: ErrLinesOutOfRange},
		{name: "Fail: too many lines", agentID: "coder", lines: new(101), setup: func(*MockMessageRepository) {}, expectedError: ErrLinesOutOfRange},
		{
			name: "Fail: the reports cannot be read", agentID: "coder", look: agent.AgentLookDto{Agent: coder},
			setup: func(messages *MockMessageRepository) {
				messages.On("FindLastBetween", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agents, messages := new(MockAgentRunner), new(MockMessageRepository)
			agents.On("Look", mock.Anything, tt.agentID).Return(tt.look, tt.lookError).Maybe()
			tt.setup(messages)
			useCase := NewLookUseCase(agents, messages, newQuietInboxes(agents, messages), leadReach(new(authorization.MockAgentTreeReader)))

			view, err := useCase.Look(context.Background(), leadCaller, LookAtAgentDto{AgentID: tt.agentID, Lines: tt.lines})

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expected, view)
			messages.AssertExpectations(t)
		})
	}

	t.Run("Fail: the subtree cannot be read, so no output is shown", func(t *testing.T) {
		agents, tree := new(MockAgentRunner), new(authorization.MockAgentTreeReader)
		agents.On("Look", mock.Anything, "other").Return(agent.AgentLookDto{Agent: agent.AgentDto{ID: "other", ProjectID: "p1"}, OutputKept: true}, nil)
		tree.On("ProjectAgentsOf", mock.Anything, "lead").Return(nil, errBoom)
		useCase := NewLookUseCase(agents, new(MockMessageRepository), newQuietInboxes(agents, new(MockMessageRepository)), authorization.NewReachUseCase(tree, nil, nil))

		view, err := useCase.Look(context.Background(), leadCaller, LookAtAgentDto{AgentID: "other"})

		assert.ErrorIs(t, err, errBoom)
		assert.Empty(t, view)
	})
}

func TestTypeUseCase_Type(t *testing.T) {
	tests := []struct {
		name          string
		agentID       string
		answer        error
		expectedError string
	}{
		{name: "Success: a direct Sub-agent", agentID: "coder"},
		{name: "Success: a Sub-agent's Sub-agent", agentID: "tester"},
		{name: "Fail: itself", agentID: "lead", expectedError: "an agent cannot type to itself"},
		{name: "Fail: outside the subtree", agentID: "other", expectedError: "this action is for the Developer only, or for an agent on itself and the agents it started"},
		{name: "Fail: an agent that cannot receive text", agentID: "coder", answer: agent.ErrAgentFrozen, expectedError: "agent is frozen"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agents := new(MockAgentRunner)
			agents.On("Type", mock.Anything, agent.TypeDto{AgentID: tt.agentID, Text: "continue", Submit: true, TypistID: "lead"}).Return(tt.answer)
			useCase := NewTypeUseCase(agents, leadReach(new(authorization.MockAgentTreeReader)))

			err := useCase.Type(context.Background(), leadCaller, TypeToAgentDto{AgentID: tt.agentID, Text: "continue", Submit: true})

			if tt.expectedError == "" {
				require.NoError(t, err)
				agents.AssertExpectations(t)
				return
			}
			assert.EqualError(t, err, tt.expectedError)
			if !errors.Is(err, agent.ErrAgentFrozen) {
				agents.AssertNotCalled(t, "Type", mock.Anything, mock.Anything)
			}
		})
	}
}
