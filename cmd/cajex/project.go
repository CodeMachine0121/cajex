package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"connectrpc.com/connect"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

const projectUsage = `usage: cajex project <action> [--home <dir>]

actions:
  add <folder> [--name <name>]   register <folder>, any folder, as a project
  list                           list projects
  repos <project>                list the project's repositories (place, folder)
  open <project>                 open a project (identifier or name)
  close <project>                close a project (its agents keep running)
  resume <project>               resume every resumable agent of an open project
  remove <project>               unregister a project (closes it if open; refuses while agents are active)
`

// projectActionArguments is how many positional arguments each action takes.
var projectActionArguments = map[string]int{"add": 1, "list": 0, "repos": 1, "open": 1, "close": 1, "resume": 1, "remove": 1}

// runProject runs one `cajex project` action against the daemon and returns the exit code.
func runProject(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, projectUsage)
		return 2
	}
	action := args[0]
	wanted, known := projectActionArguments[action]
	if !known {
		_, _ = fmt.Fprintf(stderr, "cajex project: unknown action %q\n\n%s", action, projectUsage)
		return 2
	}

	flags := flag.NewFlagSet("cajex project "+action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	chosenHome := flags.String("home", "", "")
	chosenName := flags.String("name", "", "")
	positional := []string{}
	remaining := args[1:]
	for len(remaining) > 0 {
		if err := flags.Parse(remaining); err != nil {
			_, _ = io.WriteString(stderr, projectUsage)
			return 2
		}
		remaining = flags.Args()
		if len(remaining) > 0 {
			positional = append(positional, remaining[0])
			remaining = remaining[1:]
		}
	}
	nameGiven := false
	flags.Visit(func(f *flag.Flag) { nameGiven = nameGiven || f.Name == "name" })
	if action == "resume" && len(positional) != wanted {
		_, _ = fmt.Fprintf(stderr, "cajex project resume: exactly one project is required\n\n%s", projectUsage)
		return 2
	}
	if len(positional) != wanted || (nameGiven && action != "add") {
		_, _ = io.WriteString(stderr, projectUsage)
		return 2
	}

	userHome, _ := userHomeFolder() // without one, the daemon refused to start, so the client reports it cannot reach it
	socketPath := daemon.NewHomeDomain(*chosenHome, os.Getenv("CAJEX_HOME"), userHome).SocketPath()
	httpClient := uds.NewHTTPClient(socketPath)
	projectClient := projectv1connect.NewProjectServiceClient(httpClient, "http://cajex")
	agentClient := agentv1connect.NewAgentServiceClient(httpClient, "http://cajex")
	ctx := context.Background()

	output, err := runProjectAction(ctx, projectClient, agentClient, action, positional, chosenName, nameGiven)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeUnavailable {
			_, _ = fmt.Fprintf(stderr, "cajex project: cannot reach the cajex daemon at %s\n", socketPath)
			return 1
		}
		var connectError *connect.Error
		if errors.As(err, &connectError) {
			err = errors.New(connectError.Message())
		}
		_, _ = fmt.Fprintf(stderr, "cajex project: %v\n", err)
		return 1
	}
	_, _ = io.WriteString(stdout, output)
	return 0
}

func runProjectAction(ctx context.Context, client projectv1connect.ProjectServiceClient, agents agentv1connect.AgentServiceClient, action string, positional []string, chosenName *string, nameGiven bool) (string, error) {
	switch action {
	case "add":
		folder, err := filepath.Abs(positional[0])
		if err != nil {
			return "", err
		}
		request := &projectv1.RegisterProjectRequest{Path: folder}
		if nameGiven {
			request.Name = chosenName
		}
		response, err := client.RegisterProject(ctx, connect.NewRequest(request))
		if err != nil {
			return "", err
		}
		added := response.Msg.GetProject()
		return fmt.Sprintf("registered %s %s %s\n", added.GetName(), added.GetProjectId(), added.GetRootPath()), nil
	case "list":
		response, err := client.ListProjects(ctx, connect.NewRequest(&projectv1.ListProjectsRequest{}))
		if err != nil {
			return "", err
		}
		lines := ""
		for _, listed := range response.Msg.GetProjects() {
			state := "closed"
			if listed.GetOpen() {
				state = "open"
			}
			lines += fmt.Sprintf("%s\t%s\t%s\t%s\n", listed.GetProjectId(), listed.GetName(), state, listed.GetRootPath())
		}
		return lines, nil
	case "repos":
		response, err := client.ListProjectRepositories(ctx, connect.NewRequest(&projectv1.ListProjectRepositoriesRequest{Project: positional[0]}))
		if err != nil {
			return "", err
		}
		lines := ""
		for _, repository := range response.Msg.GetRepositories() {
			lines += fmt.Sprintf("%s\t%s\n", repository.GetPlace(), repository.GetFolder())
		}
		return lines, nil
	case "open":
		response, err := client.OpenProject(ctx, connect.NewRequest(&projectv1.OpenProjectRequest{Project: positional[0]}))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("opened %s\n", response.Msg.GetProject().GetName()), nil
	case "close":
		response, err := client.CloseProject(ctx, connect.NewRequest(&projectv1.CloseProjectRequest{Project: positional[0]}))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("closed %s\n", response.Msg.GetProject().GetName()), nil
	case "resume":
		response, err := agents.ResumeProject(ctx, connect.NewRequest(&agentv1.ResumeProjectRequest{Project: positional[0]}))
		if err != nil {
			return "", err
		}
		return formatResumeProjectOutput(response.Msg.GetAgents()), nil
	default:
		if _, err := client.UnregisterProject(ctx, connect.NewRequest(&projectv1.UnregisterProjectRequest{Project: positional[0]})); err != nil {
			return "", err
		}
		return fmt.Sprintf("removed %s\n", positional[0]), nil
	}
}

func formatResumeProjectOutput(entries []*agentv1.ResumedAgent) string {
	if len(entries) == 0 {
		return "no agent to resume\n"
	}
	var sanitizer terminaltext.TerminalTextSanitizer
	var out strings.Builder
	for _, entry := range entries {
		listed := entry.GetAgent()
		id := sanitizer.SanitizeLine(listed.GetAgentId())
		name := sanitizer.SanitizeLine(listed.GetName())
		reason := sanitizer.SanitizeLine(entry.GetReason())
		switch entry.GetOutcome() {
		case agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED:
			fmt.Fprintf(&out, "%s %s resumed\n", id, name)
		case agentv1.ResumeOutcome_RESUME_OUTCOME_QUEUED:
			fmt.Fprintf(&out, "%s %s queued #%d\n", id, name, listed.GetQueuePosition())
		case agentv1.ResumeOutcome_RESUME_OUTCOME_NOT_RESUMABLE:
			fmt.Fprintf(&out, "%s %s not resumable: %s\n", id, name, reason)
		case agentv1.ResumeOutcome_RESUME_OUTCOME_FAILED:
			fmt.Fprintf(&out, "%s %s failed: %s\n", id, name, reason)
		}
	}
	return out.String()
}
