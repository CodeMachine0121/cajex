package codex

import (
	"context"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/reportcommand"
)

// hiddenVisibilities are how Codex's model catalog marks the models it does not offer.
var hiddenVisibilities = map[string]bool{"hide": true, "none": true}

type catalogModel struct {
	Slug       string `json:"slug"`
	Visibility string `json:"visibility"`
}

type modelCatalog struct {
	Models []catalogModel `json:"models"`
}

// ReportProxy implements agentprogram.IProgramReportProxy for Codex, which prints its model catalog but has no command
// that tells its Allowance. The catalog's form follows Codex's documentation and was not tried on an installed Codex;
// one that reads differently is told as not understood.
type ReportProxy struct {
	command reportcommand.ReportCommand
}

// NewReportProxy creates the proxy; command runs Codex's report commands.
func NewReportProxy(command reportcommand.ReportCommand) *ReportProxy {
	return &ReportProxy{command: command}
}

// Models returns the ids of the models Codex's catalog offers.
func (p *ReportProxy) Models(ctx context.Context, executable string) ([]string, error) {
	output, err := p.command.Output(ctx, executable, "debug", "models")
	if err != nil {
		return nil, err
	}
	catalog, err := reportcommand.DecodeObject[modelCatalog](output)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(catalog.Models))
	for _, model := range catalog.Models {
		if model.Slug != "" && !hiddenVisibilities[model.Visibility] {
			ids = append(ids, model.Slug)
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
