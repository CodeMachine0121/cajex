package opencode

import (
	"context"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/reportcommand"
)

// modelsCommand is OpenCode's command that prints one model id per line.
const modelsCommand = "models"

// ReportProxy implements agentprogram.IProgramReportProxy for OpenCode, which lists its models but tells only what was
// spent, not what is left.
type ReportProxy struct {
	command reportcommand.ReportCommand
}

// NewReportProxy creates the proxy; command runs OpenCode's report commands.
func NewReportProxy(command reportcommand.ReportCommand) *ReportProxy {
	return &ReportProxy{command: command}
}

// Models returns the ids OpenCode lists, each "<provider>/<model>"; any other line is not one.
func (p *ReportProxy) Models(ctx context.Context, executable string) ([]string, error) {
	output, err := p.command.Output(ctx, executable, modelsCommand)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for line := range strings.Lines(string(output)) {
		id := strings.TrimSpace(line)
		if name, err := agentprogram.NewModelNameVo(id); err == nil && strings.Contains(id, "/") {
			ids = append(ids, name.String())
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
