package main

import (
	"context"
	"flag"
	"io"
	"os/signal"
	"syscall"
	"time"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/claudecode"
)

const (
	statusLineUsage        = "usage: cajex agent status-line [--home <folder>] [--files <folder>] --hook-protocol claude-code\n"
	allowanceReportTimeout = time.Second
)

// runStatusLine draws the status line of an agent's program: it runs the Developer's own status line command, when they
// set one, with the same input and passes its output and exit code on unchanged. Then it reports the Allowance the
// input tells of to the Daemon; a report that fails is silent, as nothing may disturb the status line.
func runStatusLine(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex agent status-line", flag.ContinueOnError)
	chosenHome := flags.String("home", "", homeFlagUsage)
	filesFolder := flags.String("files", "", "the agent's files folder")
	chosenProtocol := flags.String("hook-protocol", "", "Agent Program hook protocol: claude-code")
	renamedFlags{"hook": "hook-protocol"}.DeclareOn(flags)
	positionals, err := parseInterspersed(flags, args)
	protocol := hookProtocol(*chosenProtocol)
	if err != nil || len(positionals) != 0 || protocol != hookProtocolClaudeCode {
		_, _ = io.WriteString(stderr, statusLineUsage)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	raw, _ := io.ReadAll(stdin) // what could be read is still worth a status line
	folder := claudecode.StatusLineFolder(*filesFolder)
	code := folder.Draw(ctx, raw, stdout, stderr)

	session := newOrchestratorSession("agent status-line", *chosenHome, stdout, stderr)
	input, err := claudecode.NewStatusLineInput(raw)
	limits := input.Allowance().Limits
	if err != nil || session.token == "" || len(limits) == 0 {
		return code
	}
	if *filesFolder != "" && !folder.TakeReportTurn(time.Now()) {
		return code
	}
	request := &orchestratorv1.ReportAllowanceRequest{HookProtocol: string(protocol)}
	for _, limit := range limits {
		reported := &orchestratorv1.AllowanceLimit{Name: limit.Name, PercentLeft: limit.PercentLeft}
		if !limit.ResetsAt.IsZero() {
			reported.ResetsAtUnixMilli = limit.ResetsAt.UnixMilli()
		}
		request.Limits = append(request.Limits, reported)
	}
	bounded, cancel := context.WithTimeout(ctx, allowanceReportTimeout)
	defer cancel()
	_, _ = session.client.ReportAllowance(bounded, authorize(session, request))
	return code
}
