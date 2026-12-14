package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"

	"connectrpc.com/connect"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

const boardUsage = `usage: cajex board <list|open|close> [flags]

  list  [--project <project>] [--home <dir>]          list the open Boards of a Project in the order they were opened
  open  --project <project> [--home <dir>] <name>     open a new Board in a Project
  close [--project <project>] [--home <dir>] <name>   close a Board and stop every live or queued agent on it
`

// runBoard dispatches the board sub-command and returns the process exit code.
func runBoard(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, boardUsage)
		return 2
	}
	subCommand := args[0]
	wantedPositionals := 0
	switch subCommand {
	case "list":
	case "open", "close":
		wantedPositionals = 1
	default:
		_, _ = fmt.Fprintf(stderr, "cajex board: unknown command %q\n\n%s", subCommand, boardUsage)
		return 2
	}

	flags := flag.NewFlagSet("cajex board "+subCommand, flag.ContinueOnError)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	projectRef := flags.String("project", "", "project id or name")
	positionals, err := parseInterspersed(flags, args[1:])
	if err != nil || len(positionals) != wantedPositionals {
		_, _ = io.WriteString(stderr, boardUsage)
		return 2
	}

	userHome, _ := userHomeFolder()
	socketPath := daemon.NewHomeDomain(*chosenHome, os.Getenv("CAJEX_HOME"), userHome).SocketPath()
	client := agentv1connect.NewAgentServiceClient(uds.NewHTTPClient(socketPath), "http://cajex")
	ctx := context.Background()

	var sanitizer terminaltext.TerminalTextSanitizer
	var callErr error
	switch subCommand {
	case "list":
		var response *connect.Response[agentv1.ListBoardsResponse]
		response, callErr = client.ListBoards(ctx, connect.NewRequest(&agentv1.ListBoardsRequest{ProjectId: *projectRef}))
		if callErr == nil {
			for _, listed := range response.Msg.GetBoards() {
				_, _ = fmt.Fprintln(stdout, sanitizer.SanitizeLine(listed.GetName()))
			}
		}
	case "open":
		var response *connect.Response[agentv1.OpenBoardResponse]
		response, callErr = client.OpenBoard(ctx, connect.NewRequest(&agentv1.OpenBoardRequest{
			ProjectId: *projectRef, Name: positionals[0],
		}))
		if callErr == nil {
			_, _ = fmt.Fprintf(stdout, "opened %s\n", sanitizer.SanitizeLine(response.Msg.GetBoard().GetName()))
		}
	case "close":
		_, callErr = client.CloseBoard(ctx, connect.NewRequest(&agentv1.CloseBoardRequest{
			ProjectId: *projectRef, Name: positionals[0],
		}))
		if callErr == nil {
			_, _ = fmt.Fprintf(stdout, "closed %s\n", sanitizer.SanitizeLine(positionals[0]))
		}
	}
	if callErr == nil {
		return 0
	}
	if connect.CodeOf(callErr) == connect.CodeUnavailable || errors.As(callErr, new(*net.OpError)) {
		_, _ = fmt.Fprintf(stderr, "cajex board: cannot reach the daemon at %s\n", socketPath)
		return 1
	}
	var connectError *connect.Error
	if errors.As(callErr, &connectError) {
		_, _ = fmt.Fprintf(stderr, "cajex board: %s\n", connectError.Message())
		return 1
	}
	_, _ = fmt.Fprintf(stderr, "cajex board: %v\n", callErr)
	return 1
}
