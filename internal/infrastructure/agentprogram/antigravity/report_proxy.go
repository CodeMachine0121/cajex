package antigravity

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/reportcommand"
)

// Antigravity's report commands.
const (
	modelsCommand = "models"
	usageCommand  = "usage"
	jsonOption    = "--json"
)

type usageBucket struct {
	Name string `json:"name"`
	// RemainingFraction may be missing when nothing is left, as Antigravity leaves out other empty values.
	RemainingFraction *float64  `json:"remaining_fraction"`
	ResetTime         time.Time `json:"reset_time"`
}

type usageGroup struct {
	Name    string        `json:"name"`
	Buckets []usageBucket `json:"buckets"`
}

type usageData struct {
	Groups []usageGroup `json:"groups"`
}

type usageResult struct {
	Data usageData `json:"data"`
}

type usageAnswer struct {
	Command usageResult `json:"command"`
}

// ReportProxy implements agentprogram.IProgramReportProxy for Antigravity, which reports both its models and its
// Allowance.
type ReportProxy struct {
	command reportcommand.ReportCommand
}

// NewReportProxy creates the proxy; command runs Antigravity's report commands.
func NewReportProxy(command reportcommand.ReportCommand) *ReportProxy {
	return &ReportProxy{command: command}
}

// Models returns the ids Antigravity lists, one line "<id> TAB <name>" per model; any other line is not one.
func (p *ReportProxy) Models(ctx context.Context, executable string) ([]string, error) {
	output, err := p.command.Output(ctx, executable, modelsCommand)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for line := range strings.Lines(string(output)) {
		id, _, found := strings.Cut(line, "\t")
		if name, err := agentprogram.NewModelNameVo(id); found && err == nil && name.String() != "" {
			ids = append(ids, name.String())
		}
	}
	if len(ids) == 0 {
		return nil, reportcommand.ErrNotUnderstood
	}
	return ids, nil
}

// Allowance returns every limit of every group of models Antigravity tells of.
func (p *ReportProxy) Allowance(ctx context.Context, executable string) (agentprogram.AllowanceVo, error) {
	output, err := p.command.Output(ctx, executable, usageCommand, jsonOption)
	if err != nil {
		return agentprogram.AllowanceVo{}, err
	}
	answer, err := reportcommand.DecodeObject[usageAnswer](output)
	if err != nil {
		return agentprogram.AllowanceVo{}, err
	}
	allowance := agentprogram.AllowanceVo{}
	for _, group := range answer.Command.Data.Groups {
		for _, bucket := range group.Buckets {
			remaining := 0.0
			switch {
			case bucket.RemainingFraction != nil:
				remaining = *bucket.RemainingFraction
			case bucket.ResetTime.IsZero():
				// Something was used of a limit that resets; without either, this is not a limit as known.
				return agentprogram.AllowanceVo{}, reportcommand.ErrNotUnderstood
			}
			allowance.Limits = append(allowance.Limits, agentprogram.AllowanceLimitVo{
				Group: group.Name, Name: bucket.Name, ResetsAt: bucket.ResetTime,
				// One decimal of a percent: enough to tell, without the noise of a binary fraction.
				PercentLeft: math.Round(remaining*1000) / 10,
			})
		}
	}
	if len(allowance.Limits) == 0 {
		return agentprogram.AllowanceVo{}, reportcommand.ErrNotUnderstood
	}
	return allowance, nil
}
