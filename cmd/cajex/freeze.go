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
	"github.com/CodeMachine0121/cajex/internal/utilities/plural"
)

const freezeUsage = `usage: cajex freeze (--project <project> | --all) [--home <dir>]
       cajex thaw (--project <project> | --all) [--home <dir>]

freeze pauses every agent of a project (or of all projects) with everything they started;
thaw resumes them.
`

// killSwitchVo is one direction of the Kill Switch: the command, how its result is told, and the call.
type killSwitchVo struct {
	commandName string
	pastTense   string
	call        func(ctx context.Context, client agentv1connect.AgentServiceClient, project string, all bool) (projectIDs []string, agentCount uint32, err error)
}

// runFreeze is the kill switch: it freezes one project or all of them and returns the exit code.
func runFreeze(args []string, stdout, stderr io.Writer) int {
	return runKillSwitch(killSwitchVo{commandName: "freeze", pastTense: "frozen", call: func(ctx context.Context, client agentv1connect.AgentServiceClient, project string, all bool) ([]string, uint32, error) {
		response, err := client.FreezeProjects(ctx, connect.NewRequest(&agentv1.FreezeProjectsRequest{Project: project, All: all}))
		if err != nil {
			return nil, 0, err
		}
		return response.Msg.GetProjectIds(), response.Msg.GetAgentCount(), nil
	}}, args, stdout, stderr)
}

// runThaw resumes one frozen project or all of them and returns the exit code.
func runThaw(args []string, stdout, stderr io.Writer) int {
	return runKillSwitch(killSwitchVo{commandName: "thaw", pastTense: "thawed", call: func(ctx context.Context, client agentv1connect.AgentServiceClient, project string, all bool) ([]string, uint32, error) {
		response, err := client.ThawProjects(ctx, connect.NewRequest(&agentv1.ThawProjectsRequest{Project: project, All: all}))
		if err != nil {
			return nil, 0, err
		}
		return response.Msg.GetProjectIds(), response.Msg.GetAgentCount(), nil
	}}, args, stdout, stderr)
}

// runKillSwitch turns the Kill Switch one way for the projects the flags name.
func runKillSwitch(direction killSwitchVo, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex "+direction.commandName, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	chosenHome := flags.String("home", "", homeFlagUsage)
	project := flags.String("project", "", "")
	all := flags.Bool("all", false, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || (*project != "") == *all {
		_, _ = io.WriteString(stderr, freezeUsage)
		return 2
	}

	session := newCommandSession(direction.commandName, *chosenHome, stdout, stderr)
	client := agentv1connect.NewAgentServiceClient(session.httpClient, daemonclient.BaseURL)
	projectIDs, agentCount, err := direction.call(context.Background(), client, *project, *all)
	if err != nil {
		return session.reportFailure(err)
	}
	_, _ = fmt.Fprintf(stdout, "%s %s in %s\n", direction.pastTense, plural.Count(int(agentCount), "agent", "agents"), plural.Count(len(projectIDs), "project", "projects"))
	return 0
}
