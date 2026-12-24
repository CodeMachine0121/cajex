package orchestrator

import (
	"context"
	"time"

	"connectrpc.com/connect"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

// LookAtPrograms tells the caller what every supported Agent Program reports.
func (h *Handler) LookAtPrograms(ctx context.Context, request *connect.Request[orchestratorv1.LookAtProgramsRequest]) (*connect.Response[orchestratorv1.LookAtProgramsResponse], error) {
	if _, err := h.authenticate(ctx, request.Header()); err != nil {
		return nil, err
	}
	reports, err := h.useCase.LookAtPrograms(ctx, request.Msg.GetFresh())
	if err != nil {
		return nil, err
	}
	response := &orchestratorv1.LookAtProgramsResponse{HighestPermissionLevel: string(reports.HighestLevel)}
	for _, report := range reports.Programs {
		levels := make([]string, 0, len(report.OfferedLevels))
		for _, level := range report.OfferedLevels {
			levels = append(levels, string(level))
		}
		limits := make([]*orchestratorv1.AllowanceLimit, 0, len(report.Allowance.Limits))
		for _, limit := range report.Allowance.Limits {
			shown := &orchestratorv1.AllowanceLimit{Name: limit.Name, PercentLeft: limit.PercentLeft}
			if limit.Group != "" {
				shown.Name = limit.Group + ": " + limit.Name
			}
			if !limit.ResetsAt.IsZero() {
				shown.ResetsAtUnixMilli = limit.ResetsAt.UnixMilli()
			}
			limits = append(limits, shown)
		}
		response.Programs = append(response.Programs, &orchestratorv1.ProgramReport{
			Id: string(report.ID), Name: report.DisplayName, Installed: report.Installed, IsDefault: report.IsDefault, Default: report.IsDefault,
			PermissionLevels: levels, Wake: string(report.Wake), WasWakeTried: report.WasWakeTried, WakeTried: report.WasWakeTried,
			Models: &orchestratorv1.ProgramModels{State: string(report.Models.State), Reason: report.Models.Reason, Names: report.Models.Names},
			Allowance: &orchestratorv1.ProgramAllowance{
				State: string(report.Allowance.State), Reason: report.Allowance.Reason, Limits: limits, LearnedAgoMilli: report.Allowance.LearnedAgo.Milliseconds(),
			},
		})
	}
	return connect.NewResponse(response), nil
}

// ReportAllowance takes the Allowance the caller's own Agent Program told.
func (h *Handler) ReportAllowance(ctx context.Context, request *connect.Request[orchestratorv1.ReportAllowanceRequest]) (*connect.Response[orchestratorv1.ReportAllowanceResponse], error) {
	claims, err := h.authenticate(ctx, request.Header())
	if err != nil {
		return nil, err
	}
	allowance := agentprogram.AllowanceVo{}
	for _, reported := range request.Msg.GetLimits() {
		limit := agentprogram.AllowanceLimitVo{Name: reported.GetName(), PercentLeft: reported.GetPercentLeft()}
		if reported.GetResetsAtUnixMilli() > 0 {
			limit.ResetsAt = time.UnixMilli(reported.GetResetsAtUnixMilli())
		}
		allowance.Limits = append(allowance.Limits, limit)
	}
	if err := h.useCase.ReportAllowance(ctx, claims, AllowanceReportDto{Origin: h.hookOrigin(ctx, request.Msg.GetHookProtocol()), Allowance: allowance}); err != nil {
		return nil, err
	}
	return connect.NewResponse(&orchestratorv1.ReportAllowanceResponse{}), nil
}
