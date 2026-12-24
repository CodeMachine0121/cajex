package orchestrator

import (
	"context"
	"strings"
	"unicode"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

const (
	// maximumReportedLimits and maximumLimitNameBytes bound what an Allowance report may make every agent read.
	maximumReportedLimits = 16
	maximumLimitNameBytes = 64
)

// LookAtPrograms tells what every supported Agent Program reports about its models and its Allowance.
func (u *OrchestratorUseCase) LookAtPrograms(ctx context.Context, fresh bool) (agentprogram.ProgramReportsDto, error) {
	if fresh {
		return u.reports.LookAfresh(ctx)
	}
	return u.reports.Look(ctx)
}

// ReportAllowance keeps the Allowance the caller's own Agent Program told; a report from any other process, for a
// program whose Allowance is not learned from its agents, or whose limits make no sense is refused.
func (u *OrchestratorUseCase) ReportAllowance(ctx context.Context, claims AgentTokenClaimsVo, dto AllowanceReportDto) error {
	if err := u.agents.CheckHookOrigin(claims.AgentID, dto.Origin); err != nil {
		return err
	}
	if len(dto.Allowance.Limits) == 0 || len(dto.Allowance.Limits) > maximumReportedLimits {
		return ErrAllowanceNotUsable
	}
	for _, limit := range dto.Allowance.Limits {
		sensibleName := strings.TrimSpace(limit.Name) != "" && len(limit.Name) <= maximumLimitNameBytes && !strings.ContainsFunc(limit.Name, unicode.IsControl)
		if !sensibleName || !(limit.PercentLeft >= 0 && limit.PercentLeft <= 100) {
			return ErrAllowanceNotUsable
		}
	}
	reporter, err := u.agents.Get(ctx, claims.AgentID)
	if err != nil {
		return err
	}
	return u.reports.RecordAllowance(reporter.Program, dto.Allowance)
}
