package main

import (
	"context"
	"flag"
	"fmt"
	"io"

	"connectrpc.com/connect"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/daemonclient"
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

const boardUsage = `usage: cajex board <list|open|close> [flags]

  list  [--project <project>] [--home <dir>]          list the open Boards of a Project in the order they were opened
  open  --project <project> [--home <dir>] <name>     open a new Board in a Project
  close [--project <project>] [--home <dir>] <name>   close a Board and stop every live or queued agent on it
`

// runBoard runs one `cajex board` action against the daemon and returns the exit code.
func runBoard(args []string, stdout, stderr io.Writer) int {
	return actionTable{
		commandName:       "board",
		usage:             boardUsage,
		unknownActionWord: "command",
		unreachable:       unreachableDaemonVo{name: "the daemon", includesBrokenConnection: true},
		actions: map[string]commandAction{
			"list":  {positionals: 0, declare: listBoards},
			"open":  {positionals: 1, declare: openBoard},
			"close": {positionals: 1, declare: closeBoard},
		},
	}.run(args, stdout, stderr)
}

const boardProjectFlagUsage = "project id or name"

func listBoards(flags *flag.FlagSet) actionRun {
	project := flags.String("project", "", boardProjectFlagUsage)
	return func(session commandSession, _ []string) error {
		client := agentv1connect.NewAgentServiceClient(session.httpClient, daemonclient.BaseURL)
		response, err := client.ListBoards(context.Background(), connect.NewRequest(&agentv1.ListBoardsRequest{ProjectId: *project}))
		if err != nil {
			return err
		}
		for _, listed := range response.Msg.GetBoards() {
			_, _ = fmt.Fprintln(session.stdout, terminaltext.TerminalTextSanitizer{}.SanitizeLine(listed.GetName()))
		}
		return nil
	}
}

func openBoard(flags *flag.FlagSet) actionRun {
	project := flags.String("project", "", boardProjectFlagUsage)
	return func(session commandSession, positionals []string) error {
		client := agentv1connect.NewAgentServiceClient(session.httpClient, daemonclient.BaseURL)
		response, err := client.OpenBoard(context.Background(), connect.NewRequest(&agentv1.OpenBoardRequest{ProjectId: *project, Name: positionals[0]}))
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(session.stdout, "opened %s\n", terminaltext.TerminalTextSanitizer{}.SanitizeLine(response.Msg.GetBoard().GetName()))
		return nil
	}
}

func closeBoard(flags *flag.FlagSet) actionRun {
	project := flags.String("project", "", boardProjectFlagUsage)
	return func(session commandSession, positionals []string) error {
		client := agentv1connect.NewAgentServiceClient(session.httpClient, daemonclient.BaseURL)
		if _, err := client.CloseBoard(context.Background(), connect.NewRequest(&agentv1.CloseBoardRequest{ProjectId: *project, Name: positionals[0]})); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(session.stdout, "closed %s\n", terminaltext.TerminalTextSanitizer{}.SanitizeLine(positionals[0]))
		return nil
	}
}
