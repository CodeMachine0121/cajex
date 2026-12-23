package claudecode

import (
	"context"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

// ReportProxy implements agentprogram.IProgramReportProxy for Claude Code, which has no command that lists its models
// or tells its Allowance: the Allowance is learned from the status line of a running agent instead.
type ReportProxy struct{}

// NewReportProxy creates the proxy.
func NewReportProxy() *ReportProxy {
	return &ReportProxy{}
}

// Models is always agentprogram.ErrNotReported.
func (*ReportProxy) Models(context.Context, string) ([]string, error) {
	return nil, agentprogram.ErrNotReported
}

// Allowance is always agentprogram.ErrNotReported.
func (*ReportProxy) Allowance(context.Context, string) (agentprogram.AllowanceVo, error) {
	return agentprogram.AllowanceVo{}, agentprogram.ErrNotReported
}
