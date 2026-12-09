package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/CodeMachine0121/cajex/internal/attach"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/daemonclient"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/terminal"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
)

const attachUsage = "usage: cajex attach <agent-id> [--home <dir>]\n"

// runAttach makes the terminal (input and output) the terminal of one agent and returns the exit code.
// The closing note goes to stderr on its own line, after the terminal is back to normal.
func runAttach(args []string, input, output *os.File, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex attach", flag.ContinueOnError)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	positionals, err := parseInterspersed(flags, args)
	if err != nil || len(positionals) != 1 {
		_, _ = io.WriteString(stderr, attachUsage)
		return 2
	}
	agentID := positionals[0]

	userHome, _ := userHomeFolder() // without one, the daemon refused to start, so the client reports it cannot reach it
	socketPath := daemon.NewHomeDomain(*chosenHome, os.Getenv("CAJEX_HOME"), userHome).SocketPath()
	useCase := attach.NewAttachUseCase(
		terminal.NewTerminalProxy(input, output),
		daemonclient.NewAgentSessionProxy(uds.NewHTTPClient(socketPath), "http://cajex"),
	)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	result, err := useCase.Attach(ctx, attach.AttachDto{AgentID: agentID})
	switch {
	case err == nil:
		return reportEnding(stderr, agentID, result)
	case errors.Is(err, attach.ErrConnectionLost):
		_, _ = fmt.Fprintf(stderr, "\r\ncajex attach: %v\n", err)
	case errors.Is(err, attach.ErrDaemonUnreachable):
		_, _ = fmt.Fprintf(stderr, "cajex attach: %v at %s\n", err, filepath.Clean(socketPath))
	default:
		_, _ = fmt.Fprintf(stderr, "cajex attach: %v\n", err)
	}
	return 1
}

// reportEnding prints the closing note of an attach that ended normally and returns its exit code.
func reportEnding(stderr io.Writer, agentID string, result attach.AttachResultDto) int {
	switch result.Ending {
	case attach.AttachEndingDetached:
		_, _ = fmt.Fprintf(stderr, "\r\ndetached from agent %s; it keeps running\n", agentID)
	case attach.AttachEndingAgentExited:
		if result.ExitCode == nil {
			_, _ = fmt.Fprintf(stderr, "\r\nagent %s exited\n", agentID)
		} else {
			_, _ = fmt.Fprintf(stderr, "\r\nagent %s exited with code %d\n", agentID, *result.ExitCode)
		}
	case attach.AttachEndingInterrupted:
		_, _ = fmt.Fprintf(stderr, "\r\ncajex attach: interrupted; agent %s keeps running\n", agentID)
		return 1
	}
	return 0
}
