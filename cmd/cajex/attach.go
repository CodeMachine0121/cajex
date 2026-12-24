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
	"github.com/CodeMachine0121/cajex/internal/infrastructure/daemonclient"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/terminal"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
)

const attachUsage = "usage: cajex attach <agent-id> [--home <dir>]\n"

// runAttach makes the terminal (input and output) the terminal of one agent and returns the exit code.
// The closing note goes to stderr on its own line, after the terminal is back to normal.
func runAttach(args []string, input, output *os.File, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex attach", flag.ContinueOnError)
	chosenHome := flags.String("home", "", homeFlagUsage)
	positionals, err := parseInterspersed(flags, args)
	if err != nil || len(positionals) != 1 {
		_, _ = io.WriteString(stderr, attachUsage)
		return 2
	}
	agentID := positionals[0]

	socketPath := homeOf(*chosenHome).SocketPath()
	useCase := attach.NewAttachUseCase(
		terminal.NewTerminalProxy(input, output),
		daemonclient.NewAgentSessionProxy(uds.NewHTTPClient(socketPath), daemonclient.BaseURL),
	)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	result, err := useCase.Attach(ctx, attach.AttachDto{AgentID: agentID})
	switch {
	case err == nil:
		note, code := endingNote(agentID, result)
		_, _ = io.WriteString(stderr, note)
		return code
	case errors.Is(err, attach.ErrConnectionLost):
		_, _ = fmt.Fprintf(stderr, "\r\ncajex attach: %v\n", err)
	case errors.Is(err, attach.ErrDaemonUnreachable):
		_, _ = fmt.Fprintf(stderr, "cajex attach: %v at %s\n", err, filepath.Clean(socketPath))
	default:
		_, _ = fmt.Fprintf(stderr, "cajex attach: %v\n", err)
	}
	return 1
}

// endingNote is the closing note of an attach that ended normally, and its exit code.
func endingNote(agentID string, result attach.AttachResultDto) (string, int) {
	switch result.Ending {
	case attach.AttachEndingDetached:
		return fmt.Sprintf("\r\ndetached from agent %s; it keeps running\n", agentID), 0
	case attach.AttachEndingInterrupted:
		return fmt.Sprintf("\r\ncajex attach: interrupted; agent %s keeps running\n", agentID), 1
	case attach.AttachEndingAgentExited:
		if result.ExitCode != nil {
			return fmt.Sprintf("\r\nagent %s exited with code %d\n", agentID, *result.ExitCode), 0
		}
		return fmt.Sprintf("\r\nagent %s exited\n", agentID), 0
	}
	return "", 0
}
