package junie

import (
	"context"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/reportcommand"
)

// listModelsCommand is Junie's command that prints its models as JSON.
const listModelsCommand = "list-models"

type reportedModel struct {
	ID string `json:"id"`
}

type modelsAnswer struct {
	Models []reportedModel `json:"models"`
}

// ReportProxy implements agentprogram.IProgramReportProxy for Junie, which lists its models but has no command that
// tells its Allowance.
type ReportProxy struct {
	command reportcommand.ReportCommand
}

// NewReportProxy creates the proxy; command runs Junie's report commands.
func NewReportProxy(command reportcommand.ReportCommand) *ReportProxy {
	return &ReportProxy{command: command}
}

// Models returns the ids Junie lists.
func (p *ReportProxy) Models(ctx context.Context, executable string) ([]string, error) {
	output, err := p.command.Output(ctx, executable, listModelsCommand)
	if err != nil {
		return nil, err
	}
	answer, err := reportcommand.DecodeObject[modelsAnswer](output)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(answer.Models))
	for _, model := range answer.Models {
		if model.ID != "" {
			ids = append(ids, model.ID)
		}
	}
	if len(ids) == 0 {
		return nil, reportcommand.ErrNotUnderstood
	}
	return ids, nil
}

// Allowance is always agentprogram.ErrNotReported.
func (*ReportProxy) Allowance(context.Context, string) (agentprogram.AllowanceVo, error) {
	return agentprogram.AllowanceVo{}, agentprogram.ErrNotReported
}
