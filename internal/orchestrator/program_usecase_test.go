package orchestrator

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

func TestOrchestratorUseCase_ReportAllowance(t *testing.T) {
	caller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h1"}
	origin := agent.HookOriginVo{Protocol: "claude-code", FromAgentWork: true, CallerProcessID: 42}
	limits := func(all ...agentprogram.AllowanceLimitVo) agentprogram.AllowanceVo {
		return agentprogram.AllowanceVo{Limits: all}
	}
	fiveHours := agentprogram.AllowanceLimitVo{Name: "Five hour limit", PercentLeft: 60, ResetsAt: now}
	tests := []struct {
		name          string
		allowance     agentprogram.AllowanceVo
		originError   error
		agentError    error
		expectedError error
	}{
		{name: "Success: kept for the program the caller runs", allowance: limits(fiveHours, agentprogram.AllowanceLimitVo{Name: strings.Repeat("n", 64), PercentLeft: 0}, agentprogram.AllowanceLimitVo{Name: "Full", PercentLeft: 100})},
		{name: "Success: sixteen limits", allowance: agentprogram.AllowanceVo{Limits: slicesOf(fiveHours, 16)}},
		{name: "Fail: from a process that is not the agent's program", allowance: limits(fiveHours), originError: agent.ErrReportOriginNotProgram, expectedError: agent.ErrReportOriginNotProgram},
		{name: "Fail: no limits", expectedError: ErrAllowanceNotUsable},
		{name: "Fail: too many limits", allowance: agentprogram.AllowanceVo{Limits: slicesOf(fiveHours, 17)}, expectedError: ErrAllowanceNotUsable},
		{name: "Fail: a limit with a blank name", allowance: limits(fiveHours, agentprogram.AllowanceLimitVo{Name: " ", PercentLeft: 1}), expectedError: ErrAllowanceNotUsable},
		{name: "Fail: a name that is too long", allowance: limits(agentprogram.AllowanceLimitVo{Name: strings.Repeat("n", 65), PercentLeft: 1}), expectedError: ErrAllowanceNotUsable},
		{name: "Fail: a name holding control characters", allowance: limits(agentprogram.AllowanceLimitVo{Name: "a\x1b[2J", PercentLeft: 1}), expectedError: ErrAllowanceNotUsable},
		{name: "Fail: less than nothing left", allowance: limits(agentprogram.AllowanceLimitVo{Name: "a", PercentLeft: -1}), expectedError: ErrAllowanceNotUsable},
		{name: "Fail: more than everything left", allowance: limits(agentprogram.AllowanceLimitVo{Name: "a", PercentLeft: 101}), expectedError: ErrAllowanceNotUsable},
		{name: "Fail: a share that is no number", allowance: limits(agentprogram.AllowanceLimitVo{Name: "a", PercentLeft: math.NaN()}), expectedError: ErrAllowanceNotUsable},
		{name: "Fail: the caller cannot be read", allowance: limits(fiveHours), agentError: errBoom, expectedError: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture(t)
			fixture.agents.On("VerifyHookOrigin", "h1", origin).Return(tt.originError)
			fixture.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", Program: agentprogram.AgentProgramClaudeCode}, tt.agentError).Maybe()
			fixture.reports.On("RecordAllowance", agentprogram.AgentProgramClaudeCode, tt.allowance).Return(nil).Maybe()

			err := fixture.useCase.ReportAllowance(context.Background(), caller, AllowanceReportDto{Origin: origin, Allowance: tt.allowance})

			assert.ErrorIs(t, err, tt.expectedError)
			if tt.expectedError == nil {
				fixture.reports.AssertCalled(t, "RecordAllowance", agentprogram.AgentProgramClaudeCode, tt.allowance)
			} else {
				fixture.reports.AssertNotCalled(t, "RecordAllowance", mock.Anything, mock.Anything)
			}
		})
	}
}

func TestOrchestratorUseCase_ReportAllowance_ProgramRefused(t *testing.T) {
	fixture := newUseCaseFixture(t)
	allowance := agentprogram.AllowanceVo{Limits: []agentprogram.AllowanceLimitVo{{Name: "Weekly limit"}}}
	fixture.agents.On("VerifyHookOrigin", "h1", mock.Anything).Return(nil)
	fixture.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", Program: agentprogram.AgentProgramJunie}, nil)
	fixture.reports.On("RecordAllowance", agentprogram.AgentProgramJunie, allowance).Return(agentprogram.ErrAllowanceNotFromAgents)

	err := fixture.useCase.ReportAllowance(context.Background(), AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h1"}, AllowanceReportDto{Allowance: allowance})

	assert.ErrorIs(t, err, agentprogram.ErrAllowanceNotFromAgents)
}

// slicesOf is a list of count equal limits.
func slicesOf(limit agentprogram.AllowanceLimitVo, count int) []agentprogram.AllowanceLimitVo {
	limits := make([]agentprogram.AllowanceLimitVo, 0, count)
	for range count {
		limits = append(limits, limit)
	}
	return limits
}
