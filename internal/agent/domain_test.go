package agent

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewTerminalSizeVo(t *testing.T) {
	tests := []struct {
		name          string
		columns, rows uint32
		expectedError error
	}{
		{name: "Success: ordinary size", columns: 120, rows: 40},
		{name: "Success: smallest size", columns: 1, rows: 1},
		{name: "Success: largest size", columns: 1000, rows: 1000},
		{name: "Fail: zero columns", columns: 0, rows: 24, expectedError: ErrInvalidTerminalSize},
		{name: "Fail: zero rows", columns: 100, rows: 0, expectedError: ErrInvalidTerminalSize},
		{name: "Fail: too many columns", columns: 1001, rows: 24, expectedError: ErrInvalidTerminalSize},
		{name: "Fail: too many rows", columns: 80, rows: 1001, expectedError: ErrInvalidTerminalSize},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			size, err := NewTerminalSizeVo(tt.columns, tt.rows)
			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, TerminalSizeVo{Columns: tt.columns, Rows: tt.rows}, size)
		})
	}
}

func TestNewAgentDomain(t *testing.T) {
	chosenSize := TerminalSizeVo{Columns: 120, Rows: 40}
	tests := []struct {
		name             string
		dto              StartAgentDto
		expectedError    error
		expectedName     string
		expectedCommand  string
		expectedSize     TerminalSizeVo
		expectedArgument []string
	}{
		{
			name:            "Success: details are kept",
			dto:             StartAgentDto{ProjectID: "p1", Name: "greeter", WorkingDirectory: "/work", Command: "echo", Arguments: []string{"hello"}, Size: &chosenSize},
			expectedName:    "greeter",
			expectedCommand: "echo", expectedSize: chosenSize, expectedArgument: []string{"hello"},
		},
		{
			name:         "Success: name defaults to the program name",
			dto:          StartAgentDto{ProjectID: "p1", Command: "/usr/bin/sleep", Arguments: []string{"30"}},
			expectedName: "sleep", expectedCommand: "/usr/bin/sleep", expectedSize: DefaultTerminalSize, expectedArgument: []string{"30"},
		},
		{
			name:         "Success: program defaults to the Claude Code agent",
			dto:          StartAgentDto{ProjectID: "p1"},
			expectedName: "claude", expectedCommand: "claude", expectedSize: DefaultTerminalSize,
		},
		{name: "Fail: project is required", dto: StartAgentDto{Command: "echo"}, expectedError: ErrProjectRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := time.Now()
			domain, err := NewAgentDomain(tt.dto, now)
			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			dto := domain.ToDto()
			assert.Len(t, dto.ID, 12)
			assert.Equal(t, strings.ToLower(dto.ID), dto.ID)
			assert.Equal(t, tt.expectedName, dto.Name)
			assert.Equal(t, AgentStatusStarting, dto.Status)
			assert.Equal(t, now, dto.CreatedAt)
			spec := domain.ProcessSpecWith(LaunchAdditionsDto{})
			assert.Equal(t, tt.expectedCommand, spec.Command)
			assert.Equal(t, tt.expectedSize, spec.Size)
			assert.Equal(t, tt.dto.WorkingDirectory, spec.WorkingDirectory)
			assert.Equal(t, tt.expectedArgument, spec.Arguments)
		})
	}
}

func TestNewAgentDomain_IdentitiesAreUnique(t *testing.T) {
	first, err := NewAgentDomain(StartAgentDto{ProjectID: "p1"}, time.Now())
	require.NoError(t, err)
	second, err := NewAgentDomain(StartAgentDto{ProjectID: "p1"}, time.Now())
	require.NoError(t, err)
	assert.NotEqual(t, first.ToDto().ID, second.ToDto().ID)
}

func TestAgentDomain_Life(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name           string
		act            func(domain *AgentDomain)
		expectedStatus AgentStatus
		expectedCode   *int
		expectedReason ExitReason
		expectedExited bool
	}{
		{name: "Running after the program starts", act: func(domain *AgentDomain) { domain.MarkRunning() }, expectedStatus: AgentStatusRunning},
		{
			name:           "Exited with the program's own code",
			act:            func(domain *AgentDomain) { domain.MarkRunning(); domain.MarkExited(3, ExitReasonProcessExited, now) },
			expectedStatus: AgentStatusExited, expectedCode: new(3), expectedReason: ExitReasonProcessExited, expectedExited: true,
		},
		{
			name:           "Exited after a stop",
			act:            func(domain *AgentDomain) { domain.MarkExited(143, ExitReasonStopped, now) },
			expectedStatus: AgentStatusExited, expectedCode: new(143), expectedReason: ExitReasonStopped, expectedExited: true,
		},
		{
			name:           "Interrupted by a restart has no exit code",
			act:            func(domain *AgentDomain) { domain.MarkRunning(); domain.MarkInterrupted(now) },
			expectedStatus: AgentStatusExited, expectedReason: ExitReasonInterruptedByRestart, expectedExited: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain, err := NewAgentDomain(StartAgentDto{ProjectID: "p1", Command: "echo", Arguments: []string{"hi"}}, now)
			require.NoError(t, err)
			tt.act(domain)

			assert.Equal(t, tt.expectedExited, domain.IsExited())
			dto := domain.ToDto()
			assert.Equal(t, tt.expectedStatus, dto.Status)
			assert.Equal(t, tt.expectedCode, dto.ExitCode)
			assert.Equal(t, tt.expectedReason, dto.ExitReason)
			if tt.expectedExited {
				require.NotNil(t, dto.ExitedAt)
				assert.Equal(t, now, *dto.ExitedAt)
			} else {
				assert.Nil(t, dto.ExitedAt)
			}

			// The record round-trips to the same agent.
			record := domain.ToEntity()
			assert.Equal(t, dto, record.ToDomain().ToDto())
		})
	}
}

func TestAgentDomain_ProcessSpecWith(t *testing.T) {
	tests := []struct {
		name                string
		additions           LaunchAdditionsDto
		expectedArguments   []string
		expectedEnvironment map[string]string
	}{
		{
			name:                "no additions leaves the request as asked",
			expectedArguments:   []string{"first message"},
			expectedEnvironment: map[string]string{"A": "own", "B": "own"},
		},
		{
			name: "addition arguments come first and addition settings win",
			additions: LaunchAdditionsDto{
				Arguments:   []string{"--flag", "value"},
				Environment: map[string]string{"A": "added", "C": "added"},
			},
			expectedArguments:   []string{"--flag", "value", "first message"},
			expectedEnvironment: map[string]string{"A": "added", "B": "own", "C": "added"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain, err := NewAgentDomain(StartAgentDto{
				ProjectID: "p1", Command: "claude", Arguments: []string{"first message"},
				Environment: map[string]string{"A": "own", "B": "own"},
			}, time.Now())
			require.NoError(t, err)

			spec := domain.ProcessSpecWith(tt.additions)

			assert.Equal(t, tt.expectedArguments, spec.Arguments)
			assert.Equal(t, tt.expectedEnvironment, spec.Environment)
			assert.Equal(t, []string{"first message"}, domain.ToDto().Arguments, "the agent's own arguments are not changed")
		})
	}
}

func TestAgentDomain_LineageAndProject(t *testing.T) {
	domain, err := NewAgentDomain(StartAgentDto{
		ProjectID: "shop", Command: "claude", ParentAgentID: "r1", SpawnDepth: 1, Role: "coder", Model: "opus",
		WorkingDirectory: "/work/shop", Environment: map[string]string{"CLAUDE_CONFIG_DIR": "/agent/config"},
	}, time.Now())
	require.NoError(t, err)

	domain.AssignProject("p-shop")
	launch := domain.LaunchRequest()
	record := domain.ToEntity()
	restored := record.ToDomain().ToDto()

	assert.Equal(t, LaunchDto{AgentID: record.ID, ProjectID: "p-shop", SpawnDepth: 1, Command: "claude", WorkingDirectory: "/work/shop",
		Environment: map[string]string{"CLAUDE_CONFIG_DIR": "/agent/config"},
	}, launch)
	assert.Equal(t, "p-shop", record.ProjectID)
	assert.Equal(t, "r1", restored.ParentAgentID)
	assert.Equal(t, 1, restored.SpawnDepth)
	assert.Equal(t, "coder", restored.Role)
	assert.Equal(t, "opus", restored.Model)
}

func TestAgentDomain_GuardrailStates(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	newAgent := func(t *testing.T) *AgentDomain {
		agent, err := NewAgentDomain(StartAgentDto{ProjectID: "p1"}, now)
		require.NoError(t, err)
		return agent
	}
	t.Run("An agent waits, runs, freezes and thaws", func(t *testing.T) {
		agent := newAgent(t)
		assert.Equal(t, "p1", agent.ProjectID())

		agent.MarkQueued()
		assert.True(t, agent.IsQueued())
		agent.MarkRunning()
		assert.False(t, agent.IsQueued())
		agent.MarkFrozen()
		assert.True(t, agent.IsFrozen())
		agent.MarkThawed()
		assert.False(t, agent.IsFrozen())
		assert.Equal(t, AgentStatusRunning, agent.ToDto().Status)
	})
	t.Run("A waiting agent that is stopped ended without ever running", func(t *testing.T) {
		agent := newAgent(t)
		agent.MarkQueued()

		agent.MarkStoppedWhileQueued(now)

		dto := agent.ToDto()
		assert.Equal(t, AgentStatusExited, dto.Status)
		assert.Equal(t, ExitReasonStopped, dto.ExitReason)
		assert.Nil(t, dto.ExitCode)
		assert.Equal(t, &now, dto.ExitedAt)
	})
	t.Run("A waiting agent whose program cannot start ended as start failed", func(t *testing.T) {
		agent := newAgent(t)
		agent.MarkQueued()

		agent.MarkStartFailed(now)

		dto := agent.ToDto()
		assert.Equal(t, ExitReasonStartFailed, dto.ExitReason)
		assert.Nil(t, dto.ExitCode)
	})
}

func TestAgentDomain_WorksIn(t *testing.T) {
	tests := []struct {
		name             string
		workingDirectory string
		folder           string
		expected         bool
	}{
		{name: "Success: the folder itself", workingDirectory: "/repo/.worktrees/wt-1", folder: "/repo/.worktrees/wt-1", expected: true},
		{name: "Success: the folder written with a trailing separator", workingDirectory: "/repo/.worktrees/wt-1/", folder: "/repo/.worktrees/wt-1/", expected: true},
		{name: "Success: a folder inside it", workingDirectory: "/repo/.worktrees/wt-1/src/deep", folder: "/repo/.worktrees/wt-1", expected: true},
		{name: "Fail: the parent folder is not inside", workingDirectory: "/repo", folder: "/repo/.worktrees/wt-1", expected: false},
		{name: "Fail: a sibling sharing the name's start is not inside", workingDirectory: "/repo/.worktrees/wt-10", folder: "/repo/.worktrees/wt-1", expected: false},
		{name: "Success: everything is inside the root folder", workingDirectory: "/anywhere", folder: "/", expected: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain := (&Agent{WorkingDirectory: tt.workingDirectory}).ToDomain()

			assert.Equal(t, tt.expected, domain.WorksIn(tt.folder))
		})
	}
}
