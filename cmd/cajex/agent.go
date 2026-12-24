package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"text/tabwriter"

	"connectrpc.com/connect"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

const agentUsage = `usage: cajex agent <command>

commands:
  start --project <project> --dir <path> --board <board> [--name <name>] [--permission-level <level>] [--home <dir>] [-- <program> [args]]
        <program>: claude-code, codex, opencode, junie, antigravity, a usual name or the program's exact place
        (default: the Daemon's Default Agent Program); <level>: ask_every_time, approve_edits, auto (default) or
        approve_everything
  list   [--project <project>] [--home <dir>]
         <project>: a project id or name; an unknown project is refused
  stop   [--with-team] [--home <dir>] <id>
         --with-team: stop every agent below it too
  logs   [--home <dir>] <id>
  report-session --hook <claude-code|codex|antigravity|opencode|junie> [--home <dir>]
         hook use; reports the agent's current Program Session as the agent holding $CAJEX_AGENT_TOKEN
  status-line --hook claude-code [--files <dir>] [--home <dir>]
         status line use; draws the Developer's own status line and reports the Allowance the program tells of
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
func runAgent(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, agentUsage)
		return 2
	}
	name, rest := args[0], args[1:]
	if name == "report-session" {
		return runReportSession(rest, stdin, stdout, stderr)
	}
	if name == "status-line" {
		return runStatusLine(rest, stdin, stdout, stderr)
	}
	switch name {
	case "start", "list", "stop", "logs":
	default:
		_, _ = fmt.Fprintf(stderr, "cajex agent: unknown command %q\n\n%s", name, agentUsage)
		return 2
	}

	flags := flag.NewFlagSet("cajex agent "+name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	project := flags.String("project", "", "project id or name")
	directory := flags.String("dir", "", "working directory of the agent")
	agentName := flags.String("name", "", "agent name (default: the program name)")
	board := flags.String("board", "", "Board the agent joins, opened when missing (required)")
	permissionLevel := flags.String("permission-level", "", "Permission Level of the agent (default auto)")
	withTeam := false
	if name == "stop" {
		flags.BoolVar(&withTeam, "with-team", false, "stop every agent below it too")
	}
	if err := flags.Parse(rest); err != nil {
		return 2
	}
	positional := flags.Args()

	if name == "start" && (*project == "" || *directory == "" || strings.TrimSpace(*board) == "") {
		_, _ = fmt.Fprintln(stderr, "cajex agent start: --project, --dir and --board are required")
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
		err = command.start(&agentv1.StartAgentRequest{ProjectId: *project, Name: *agentName, Board: *board, PermissionLevel: *permissionLevel}, *directory, positional)
	case "list":
		err = command.list(*project)
	case "stop":
		err = command.stop(positional[0], withTeam)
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

// start starts an agent from the request's project, name and level, in the folder, running the program words.
func (c *agentCommand) start(request *agentv1.StartAgentRequest, directory string, program []string) error {
	absoluteDirectory, err := filepath.Abs(directory)
	if err != nil {
		return err
	}
	// The daemon tells which Worktree an agent works in by its folder, and Worktree folders are recorded with links
	// resolved: so is the agent's. A folder that cannot be resolved is sent as it is, for the daemon to refuse.
	if resolved, err := filepath.EvalSymlinks(absoluteDirectory); err == nil {
		absoluteDirectory = resolved
	}
	request.WorkingDirectory = absoluteDirectory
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
	_, _ = fmt.Fprintln(table, "ID\tPROJECT\tNAME\tSTATUS\tEXIT\tQUEUE\tBOARD\tPROGRAM\tLEVEL\tMODEL\tNOTE")
	for _, listed := range response.Msg.GetAgents() {
		_, _ = fmt.Fprintln(table, agentLine(listed))
	}
	return table.Flush()
}

// stop ends an agent, and everyone below it with withTeam, and shows the agents that ended and those still running
// below it.
func (c *agentCommand) stop(id string, withTeam bool) error {
	response, err := c.client.StopAgent(context.Background(), connect.NewRequest(&agentv1.StopAgentRequest{AgentId: id, WithTeam: withTeam}))
	if err != nil {
		return err
	}
	table := tabwriter.NewWriter(c.stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(table, agentLine(response.Msg.GetAgent()))
	for _, stopped := range response.Msg.GetStopped() {
		if stopped.GetAgentId() != response.Msg.GetAgent().GetAgentId() {
			_, _ = fmt.Fprintln(table, agentLine(stopped))
		}
	}
	flushError := table.Flush()
	for _, running := range response.Msg.GetStillRunning() {
		_, _ = fmt.Fprintf(c.stdout, "still running: %s (%s)\n", dash(running.GetName()), running.GetAgentId())
	}
	return flushError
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

// agentLine is one tab-separated agent row: id, project, name, status, exit, queue, program, level, model and a note
// for an agent that cannot be woken, a Degraded Agent ("no turn reminder") or an agent with an unsupported program.
func agentLine(listed *agentv1.Agent) string {
	exit := "-"
	switch {
	case listed.ExitCode != nil:
		exit = fmt.Sprint(listed.GetExitCode())
	case listed.GetExitReason() == agentv1.ExitReason_EXIT_REASON_INTERRUPTED_BY_RESTART:
		exit = "interrupted"
	case listed.GetExitReason() == agentv1.ExitReason_EXIT_REASON_DAEMON_STOPPED:
		exit = "daemon stopped"
	case listed.GetExitReason() == agentv1.ExitReason_EXIT_REASON_START_FAILED:
		exit = "start failed"
	}
	queue := "-"
	if listed.GetQueuePosition() > 0 {
		queue = fmt.Sprintf("#%d", listed.GetQueuePosition())
	}
	note := "-"
	switch {
	case listed.GetResumable():
		note = "resumable"
	case listed.GetUnsupportedProgram():
		note = "unsupported program"
	case listed.GetWake() == string(agentprogram.WakeOutlookCannotBeWoken):
		note = cannotBeWokenNote
	case !listed.GetTurnReminder():
		note = "no turn reminder"
	}
	var sanitizer terminaltext.TerminalTextSanitizer
	board := "-"
	if listed.GetBoardName() != "" {
		board = sanitizer.SanitizeLine(listed.GetBoardName())
	}
	return fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s", listed.GetAgentId(), listed.GetProjectId(),
		sanitizer.SanitizeLine(listed.GetName()), statusNames[listed.GetStatus()],
		exit, queue, board, cmp.Or(listed.GetProgram(), "-"), cmp.Or(listed.GetPermissionLevel(), "-"),
		cmp.Or(sanitizer.SanitizeLine(listed.GetModel()), "-"), note)
}
