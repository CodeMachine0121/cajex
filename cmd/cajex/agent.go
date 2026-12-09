package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"text/tabwriter"

	"connectrpc.com/connect"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
)

const agentUsage = `usage: cajex agent <command>

commands:
  start --project <id> --dir <path> [--name <name>] [--home <dir>] -- <program> [args]
  list  [--project <id>] [--home <dir>]
  stop  [--home <dir>] <id>
  logs  [--home <dir>] <id>
`

var statusNames = map[agentv1.AgentStatus]string{
	agentv1.AgentStatus_AGENT_STATUS_STARTING: "starting",
	agentv1.AgentStatus_AGENT_STATUS_RUNNING:  "running",
	agentv1.AgentStatus_AGENT_STATUS_EXITED:   "exited",
	agentv1.AgentStatus_AGENT_STATUS_QUEUED:   "queued",
	agentv1.AgentStatus_AGENT_STATUS_FROZEN:   "frozen",
}

// agentCommand carries what every agent sub-command shares: the daemon client and the output streams.
type agentCommand struct {
	client     agentv1connect.AgentServiceClient
	socketPath string
	stdout     io.Writer
	stderr     io.Writer
}

// runAgent dispatches the agent sub-command and returns the process exit code.
func runAgent(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, agentUsage)
		return 2
	}
	name, rest := args[0], args[1:]
	switch name {
	case "start", "list", "stop", "logs":
	default:
		_, _ = fmt.Fprintf(stderr, "cajex agent: unknown command %q\n\n%s", name, agentUsage)
		return 2
	}

	flags := flag.NewFlagSet("cajex agent "+name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	project := flags.String("project", "", "project id")
	directory := flags.String("dir", "", "working directory of the agent")
	agentName := flags.String("name", "", "agent name (default: the program name)")
	if err := flags.Parse(rest); err != nil {
		return 2
	}
	positional := flags.Args()

	if name == "start" && (*project == "" || *directory == "") {
		_, _ = fmt.Fprintln(stderr, "cajex agent start: --project and --dir are required")
		return 2
	}
	if (name == "stop" || name == "logs") && len(positional) != 1 {
		_, _ = fmt.Fprintf(stderr, "cajex agent %s: exactly one agent id is required\n\n%s", name, agentUsage)
		return 2
	}

	userHome, _ := userHomeFolder() // without one, the daemon refused to start, so the client reports it cannot reach it
	socketPath := daemon.NewHomeDomain(*chosenHome, os.Getenv("CAJEX_HOME"), userHome).SocketPath()
	command := &agentCommand{
		client:     agentv1connect.NewAgentServiceClient(uds.NewHTTPClient(socketPath), "http://cajex"),
		socketPath: socketPath,
		stdout:     stdout,
		stderr:     stderr,
	}

	var err error
	switch name {
	case "start":
		err = command.start(*project, *directory, *agentName, positional)
	case "list":
		err = command.list(*project)
	case "stop":
		err = command.stop(positional[0])
	case "logs":
		err = command.logs(positional[0])
	}
	if err == nil {
		return 0
	}
	if connect.CodeOf(err) == connect.CodeUnavailable || errors.As(err, new(*net.OpError)) {
		_, _ = fmt.Fprintf(stderr, "cajex agent: cannot reach the daemon at %s\n", command.socketPath)
		return 1
	}
	var connectError *connect.Error
	if errors.As(err, &connectError) {
		err = connectError.Unwrap()
	}
	_, _ = fmt.Fprintf(stderr, "cajex agent: %v\n", err)
	return 1
}

func (c *agentCommand) start(project, directory, name string, program []string) error {
	absoluteDirectory, err := filepath.Abs(directory)
	if err != nil {
		return err
	}
	// The daemon tells which Worktree an agent works in by its folder, and Worktree folders are recorded with links
	// resolved: so is the agent's. A folder that cannot be resolved is sent as it is, for the daemon to refuse.
	if resolved, err := filepath.EvalSymlinks(absoluteDirectory); err == nil {
		absoluteDirectory = resolved
	}
	request := &agentv1.StartAgentRequest{ProjectId: project, Name: name, WorkingDirectory: absoluteDirectory}
	if len(program) > 0 {
		request.Command, request.Args = program[0], program[1:]
	}
	response, err := c.client.StartAgent(context.Background(), connect.NewRequest(request))
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintln(c.stdout, response.Msg.GetAgent().GetAgentId())
	return nil
}

func (c *agentCommand) list(project string) error {
	response, err := c.client.ListAgents(context.Background(), connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: project}))
	if err != nil {
		return err
	}
	table := tabwriter.NewWriter(c.stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(table, "ID\tPROJECT\tNAME\tSTATUS\tEXIT\tQUEUE")
	for _, listed := range response.Msg.GetAgents() {
		_, _ = fmt.Fprintln(table, agentLine(listed))
	}
	return table.Flush()
}

func (c *agentCommand) stop(id string) error {
	response, err := c.client.StopAgent(context.Background(), connect.NewRequest(&agentv1.StopAgentRequest{AgentId: id}))
	if err != nil {
		return err
	}
	table := tabwriter.NewWriter(c.stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(table, agentLine(response.Msg.GetAgent()))
	return table.Flush()
}

func (c *agentCommand) logs(id string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	stream, err := c.client.StreamOutput(ctx, connect.NewRequest(&agentv1.StreamOutputRequest{AgentId: id}))
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()
	for stream.Receive() {
		if _, err := c.stdout.Write(stream.Msg().GetData()); err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	return stream.Err()
}

// agentLine is one tab-separated agent row: id, project, name, status, exit.
func agentLine(listed *agentv1.Agent) string {
	exit := "-"
	switch {
	case listed.ExitCode != nil:
		exit = fmt.Sprint(listed.GetExitCode())
	case listed.GetExitReason() == agentv1.ExitReason_EXIT_REASON_INTERRUPTED_BY_RESTART:
		exit = "interrupted"
	case listed.GetExitReason() == agentv1.ExitReason_EXIT_REASON_START_FAILED:
		exit = "start failed"
	}
	queue := "-"
	if listed.GetQueuePosition() > 0 {
		queue = fmt.Sprintf("#%d", listed.GetQueuePosition())
	}
	return fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s", listed.GetAgentId(), listed.GetProjectId(), listed.GetName(), statusNames[listed.GetStatus()], exit, queue)
}
