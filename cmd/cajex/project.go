package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"connectrpc.com/connect"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/daemonclient"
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

// projectCall is one call of a project action: its way to the Daemon, its positional arguments and the name it gave, nil
// without --name.
type projectCall struct {
	commandSession
	positionals []string
	name        *string
}

// projectAction is an action that knows --name, as every one of them does; only add may be given one.
func projectAction(positionals int, run func(client projectv1connect.ProjectServiceClient, call projectCall) error) commandAction {
	return commandAction{positionals: positionals, declare: func(flags *flag.FlagSet) actionRun {
		chosenName := flags.String("name", "", "")
		return func(session commandSession, positionals []string) error {
			call := projectCall{commandSession: session, positionals: positionals}
			flags.Visit(func(given *flag.Flag) {
				if given.Name == "name" {
					call.name = chosenName
				}
			})
			return run(projectv1connect.NewProjectServiceClient(session.httpClient, daemonclient.BaseURL), call)
		}
	}}
}

// withoutName is an action that refuses a name.
func withoutName(run func(client projectv1connect.ProjectServiceClient, call projectCall) error) func(client projectv1connect.ProjectServiceClient, call projectCall) error {
	return func(client projectv1connect.ProjectServiceClient, call projectCall) error {
		if call.name != nil {
			return usageError{projectUsage}
		}
		return run(client, call)
	}
}

// runProject runs one `cajex project` action against the daemon and returns the exit code.
func runProject(args []string, stdout, stderr io.Writer) int {
	return actionTable{
		commandName:       "project",
		usage:             projectUsage,
		unknownActionWord: "action",
		unreachable:       unreachableDaemonVo{name: "the cajex daemon"},
		actions: map[string]commandAction{
			"add":    projectAction(1, addProject),
			"list":   projectAction(0, withoutName(listProjects)),
			"repos":  projectAction(1, withoutName(listProjectRepositories)),
			"open":   projectAction(1, withoutName(openProjectContext)),
			"close":  projectAction(1, withoutName(closeProjectContext)),
			"resume": projectAction(anyCount, resumeProject),
			"remove": projectAction(1, withoutName(unregisterProject)),
		},
	}.run(args, stdout, stderr)
}

func addProject(client projectv1connect.ProjectServiceClient, call projectCall) error {
	folder, err := filepath.Abs(call.positionals[0])
	if err != nil {
		return err
	}
	response, err := client.RegisterProject(context.Background(), connect.NewRequest(&projectv1.RegisterProjectRequest{Path: folder, Name: call.name}))
	if err != nil {
		return err
	}
	added := response.Msg.GetProject()
	var sanitizer terminaltext.TerminalTextSanitizer
	_, _ = fmt.Fprintf(call.stdout, "registered %s %s %s\n", sanitizer.SanitizeLine(added.GetName()), added.GetProjectId(), sanitizer.SanitizeLine(added.GetRootPath()))
	return nil
}

func listProjects(client projectv1connect.ProjectServiceClient, call projectCall) error {
	response, err := client.ListProjects(context.Background(), connect.NewRequest(&projectv1.ListProjectsRequest{}))
	if err != nil {
		return err
	}
	var sanitizer terminaltext.TerminalTextSanitizer
	for _, listed := range response.Msg.GetProjects() {
		state := "closed"
		if listed.GetOpen() {
			state = "open"
		}
		_, _ = fmt.Fprintf(call.stdout, "%s\t%s\t%s\t%s\n", listed.GetProjectId(), sanitizer.SanitizeLine(listed.GetName()), state, sanitizer.SanitizeLine(listed.GetRootPath()))
	}
	return nil
}

func listProjectRepositories(client projectv1connect.ProjectServiceClient, call projectCall) error {
	response, err := client.ListProjectRepositories(context.Background(), connect.NewRequest(&projectv1.ListProjectRepositoriesRequest{Project: call.positionals[0]}))
	if err != nil {
		return err
	}
	var sanitizer terminaltext.TerminalTextSanitizer
	for _, repository := range response.Msg.GetRepositories() {
		_, _ = fmt.Fprintf(call.stdout, "%s\t%s\n", sanitizer.SanitizeLine(repository.GetPlace()), sanitizer.SanitizeLine(repository.GetFolder()))
	}
	return nil
}

func openProjectContext(client projectv1connect.ProjectServiceClient, call projectCall) error {
	response, err := client.OpenProject(context.Background(), connect.NewRequest(&projectv1.OpenProjectRequest{Project: call.positionals[0]}))
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(call.stdout, "opened %s\n", terminaltext.TerminalTextSanitizer{}.SanitizeLine(response.Msg.GetProject().GetName()))
	return nil
}

func closeProjectContext(client projectv1connect.ProjectServiceClient, call projectCall) error {
	response, err := client.CloseProject(context.Background(), connect.NewRequest(&projectv1.CloseProjectRequest{Project: call.positionals[0]}))
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(call.stdout, "closed %s\n", terminaltext.TerminalTextSanitizer{}.SanitizeLine(response.Msg.GetProject().GetName()))
	return nil
}

// resumeProject checks its own arguments: a wrong count is told before a name it does not take.
func resumeProject(_ projectv1connect.ProjectServiceClient, call projectCall) error {
	if len(call.positionals) != 1 {
		return usageError{"cajex project resume: exactly one project is required\n\n" + projectUsage}
	}
	if call.name != nil {
		return usageError{projectUsage}
	}
	client := agentv1connect.NewAgentServiceClient(call.httpClient, daemonclient.BaseURL)
	response, err := client.ResumeProject(context.Background(), connect.NewRequest(&agentv1.ResumeProjectRequest{Project: call.positionals[0]}))
	if err != nil {
		return err
	}
	_, _ = io.WriteString(call.stdout, formatResumeProjectOutput(response.Msg.GetAgents()))
	return nil
}

func unregisterProject(client projectv1connect.ProjectServiceClient, call projectCall) error {
	if _, err := client.UnregisterProject(context.Background(), connect.NewRequest(&projectv1.UnregisterProjectRequest{Project: call.positionals[0]})); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(call.stdout, "removed %s\n", terminaltext.TerminalTextSanitizer{}.SanitizeLine(call.positionals[0]))
	return nil
}

// formatResumeProjectOutput tells what became of each agent of a resumed project.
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
