package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"connectrpc.com/connect"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
)

const freezeUsage = `usage: cajex freeze (--project <project> | --all) [--home <dir>]
       cajex thaw (--project <project> | --all) [--home <dir>]

freeze pauses every agent of a project (or of all projects) with everything they started;
thaw resumes them.
`

// runFreeze is the kill switch: it freezes one project or all of them and returns the exit code.
func runFreeze(args []string, stdout, stderr io.Writer) int {
	return runFreezeChange("freeze", "frozen", args, stdout, stderr)
}

// runThaw resumes one frozen project or all of them and returns the exit code.
func runThaw(args []string, stdout, stderr io.Writer) int {
	return runFreezeChange("thaw", "thawed", args, stdout, stderr)
}

func runFreezeChange(commandName, pastTense string, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex "+commandName, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	chosenHome := flags.String("home", "", "")
	project := flags.String("project", "", "")
	all := flags.Bool("all", false, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || (*project != "") == *all {
		_, _ = io.WriteString(stderr, freezeUsage)
		return 2
	}

	userHome, _ := userHomeFolder() // without one, the daemon refused to start, so the client reports it cannot reach it
	socketPath := daemon.NewHomeDomain(*chosenHome, os.Getenv("CAJEX_HOME"), userHome).SocketPath()
	client := agentv1connect.NewAgentServiceClient(uds.NewHTTPClient(socketPath), "http://cajex")

	var projectIDs []string
	var agentCount uint32
	var err error
	if commandName == "freeze" {
		var response *connect.Response[agentv1.FreezeProjectsResponse]
		response, err = client.FreezeProjects(context.Background(), connect.NewRequest(&agentv1.FreezeProjectsRequest{Project: *project, All: *all}))
		if err == nil {
			projectIDs, agentCount = response.Msg.GetProjectIds(), response.Msg.GetAgentCount()
		}
	} else {
		var response *connect.Response[agentv1.ThawProjectsResponse]
		response, err = client.ThawProjects(context.Background(), connect.NewRequest(&agentv1.ThawProjectsRequest{Project: *project, All: *all}))
		if err == nil {
			projectIDs, agentCount = response.Msg.GetProjectIds(), response.Msg.GetAgentCount()
		}
	}
	if err != nil {
		if connect.CodeOf(err) == connect.CodeUnavailable {
			_, _ = fmt.Fprintf(stderr, "cajex %s: cannot reach the daemon at %s\n", commandName, socketPath)
			return 1
		}
		var connectError *connect.Error
		if errors.As(err, &connectError) {
			err = errors.New(connectError.Message())
		}
		_, _ = fmt.Fprintf(stderr, "cajex %s: %v\n", commandName, err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "%s %d agent(s) in %d project(s)\n", pastTense, agentCount, len(projectIDs))
	return 0
}
