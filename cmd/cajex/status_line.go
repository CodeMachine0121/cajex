package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/claudecode"
)

const (
	statusLineUsage = "usage: cajex agent status-line [--home <folder>] [--files <folder>] --hook claude-code\n"
	// allowanceReportInterval is the least time between two reports of one agent: the program draws its status line
	// far more often than its Allowance changes.
	allowanceReportInterval = 10 * time.Second
	allowanceReportTimeout  = time.Second
	// allowanceReportedFileName is touched, in the agent's files folder, at every report.
	allowanceReportedFileName = "allowance-reported"
	statusLineReleaseDelay    = time.Second
)

// runStatusLine draws the status line of an agent's program: it runs the Developer's own status line command, when they
// set one, with the same input and passes its output and exit code on unchanged. Then it reports the Allowance the
// input tells of to the Daemon; a report that fails is silent, as nothing may disturb the status line.
func runStatusLine(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex agent status-line", flag.ContinueOnError)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	filesFolder := flags.String("files", "", "the agent's files folder")
	protocol := flags.String("hook", "", "Agent Program hook protocol: claude-code")
	positionals, err := parseInterspersed(flags, args)
	if err != nil || len(positionals) != 0 || *protocol != hookProtocolClaudeCode {
		_, _ = io.WriteString(stderr, statusLineUsage)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	raw, _ := io.ReadAll(stdin) // what could be read is still worth a status line
	code := 0
	reportedFile := ""
	if *filesFolder != "" {
		reportedFile = filepath.Join(*filesFolder, allowanceReportedFileName)
		if command, err := claudecode.NewStatusLineFile(*filesFolder).Command(); err == nil && command != "" {
			code = drawDeveloperStatusLine(ctx, command, raw, stdout, stderr)
		}
	}

	session := newOrchestratorSession(*chosenHome)
	input, err := claudecode.NewStatusLineInput(raw)
	limits := input.Allowance().Limits
	if err != nil || session.token == "" || len(limits) == 0 {
		return code
	}
	if reportedFile != "" {
		if last, err := os.Stat(reportedFile); err == nil && time.Since(last.ModTime()) < allowanceReportInterval {
			return code
		}
		// Written anew each time, so that its time is that of the newest report.
		_ = os.WriteFile(reportedFile, []byte(time.Now().Format(time.RFC3339)), 0o600)
	}
	request := &orchestratorv1.ReportAllowanceRequest{HookProtocol: *protocol}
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

// drawDeveloperStatusLine runs the Developer's command as their program would: by the shell, with the program's input.
// When ctx ends, everything the command started ends with it.
func drawDeveloperStatusLine(ctx context.Context, command string, input []byte, stdout, stderr io.Writer) int {
	line := exec.CommandContext(ctx, "/bin/sh", "-c", command) // #nosec G204 -- the Developer's own status line command, as their settings hold it
	line.Stdin, line.Stdout, line.Stderr = bytes.NewReader(input), stdout, stderr
	line.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	line.Cancel = func() error { return syscall.Kill(-line.Process.Pid, syscall.SIGKILL) }
	line.WaitDelay = statusLineReleaseDelay
	err := line.Run()
	var exited *exec.ExitError
	switch {
	case errors.As(err, &exited) && exited.ExitCode() > 0:
		return exited.ExitCode()
	case err != nil && !errors.Is(err, exec.ErrWaitDelay):
		return 1
	}
	return 0
}
