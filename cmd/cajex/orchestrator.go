package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"text/tabwriter"

	"connectrpc.com/connect"

	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

const orchestratorUsage = `usage: cajex orchestrator <spawn|list|programs|look|type|send|report> [flags]

  spawn --name <name> --role <role> --task <task>                    spawn a Sub-agent
        [--workspace new_worktree|shared_worktree|project_folder]
        [--base <branch>] [--share-with <agent-id>] [--board <board>]
        [--program <program>] [--model <model>] [--permission-level <level>]
  list                                                                list the agents of your project
  programs [--fresh]                                                  list the agent programs, their models and allowance
  look <agent-id> [--lines <n>]                                       see how an agent is doing and its newest output
  type <agent-id> <text> [--no-submit]                                type to an agent below you, and press Enter
  send <agent-id> <body> [--kind request|note] [--reply-to <message>] send a message to an agent; a note asks for nothing
  report <summary>                                                    report your finished task to your parent

these act as the agent holding $CAJEX_AGENT_TOKEN; all sub-commands accept --home <folder>
`

// orchestratorSession is a client of the orchestrator service acting as the agent holding the Agent Token.
type orchestratorSession struct {
	client     orchestratorv1connect.OrchestratorServiceClient
	socketPath string
	token      string
}

// newOrchestratorSession finds the daemon through the home folder and the Agent Token in the environment.
func newOrchestratorSession(chosenHome string) orchestratorSession {
	userHome, _ := userHomeFolder() // without one, the daemon refused to start, so the client reports it cannot reach it
	socketPath := daemon.NewHomeDomain(chosenHome, os.Getenv(orchestrator.EnvironmentHome), userHome).SocketPath()
	return orchestratorSession{
		client:     orchestratorv1connect.NewOrchestratorServiceClient(uds.NewHTTPClient(socketPath), "http://cajex"),
		socketPath: socketPath,
		token:      os.Getenv(agent.EnvironmentToken),
	}
}

// toolServices are the clients the agent bridge calls the same daemon with.
func (s orchestratorSession) toolServices() orchestrator.ToolServices {
	client := uds.NewHTTPClient(s.socketPath)
	return orchestrator.ToolServices{
		Orchestrator: s.client,
		Agents:       agentv1connect.NewAgentServiceClient(client, "http://cajex"),
		Worktrees:    worktreev1connect.NewWorktreeServiceClient(client, "http://cajex"),
		Changes:      changev1connect.NewChangeServiceClient(client, "http://cajex"),
	}
}

// authorize puts the Agent Token on a request.
func authorize[T any](session orchestratorSession, message *T) *connect.Request[T] {
	request := connect.NewRequest(message)
	request.Header().Set("Authorization", "Bearer "+session.token)
	return request
}

// describeFailure is the one line a failed call ends with.
func (s orchestratorSession) describeFailure(commandName string, err error) string {
	var connectError *connect.Error
	switch {
	case connect.CodeOf(err) == connect.CodeUnavailable || errors.As(err, new(*net.OpError)):
		return fmt.Sprintf("cajex %s: cannot reach the cajex daemon at %s", commandName, s.socketPath)
	case errors.As(err, &connectError):
		return fmt.Sprintf("cajex %s: %s", commandName, connectError.Message())
	default:
		return fmt.Sprintf("cajex %s: %v", commandName, err)
	}
}

// dash shows an empty value as "-" and any other value on one line without terminal sequences: names and branches
// come from agents and repositories.
func dash(value string) string {
	if value == "" {
		return "-"
	}
	return terminaltext.TerminalTextSanitizer{}.SanitizeLine(value)
}

// runOrchestrator lets a person act as an agent by hand and returns the exit code.
func runOrchestrator(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, orchestratorUsage)
		return 2
	}
	subCommand := args[0]
	flags := flag.NewFlagSet("cajex orchestrator "+subCommand, flag.ContinueOnError)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	var name, role, task, base, workspace, shareWith, board, model, program, permissionLevel, kind, replyTo *string
	var fresh, noSubmit *bool
	var lines *int
	wantedPositionals := 0
	switch subCommand {
	case "spawn":
		name = flags.String("name", "", "name of the new agent")
		role = flags.String("role", "", "architect, coder, reviewer, tester or researcher")
		task = flags.String("task", "", "the task the new agent starts with")
		workspace = flags.String("workspace", "", "new_worktree (default), shared_worktree or project_folder")
		base = flags.String("base", "", "base branch of a new worktree (default: your own branch)")
		shareWith = flags.String("share-with", "", "agent whose worktree a shared_worktree agent joins")
		board = flags.String("board", "", "Board the new agent joins, opened when missing (default: your own Board)")
		program = flags.String("program", "", "claude-code, codex, opencode, junie or antigravity (default: the Developer's default)")
		model = flags.String("model", "", "model for the new agent, within the Developer's Allowed Models of its program, if any (default: the Developer's options)")
		permissionLevel = flags.String("permission-level", "", "ask_every_time, approve_edits, auto or approve_everything (default: auto, at most your own)")
	case "list":
	case "programs":
		fresh = flags.Bool("fresh", false, "ask the programs again instead of using recent answers")
	case "look":
		lines = flags.Int("lines", agent.RecentOutputLines, "how many of the newest lines of output to show, 1 to 100")
		wantedPositionals = 1
	case "type":
		noSubmit = flags.Bool("no-submit", false, "do not press Enter after the text")
		wantedPositionals = 2
	case "send":
		kind = flags.String("kind", "", "request (default): the agent has something to do; note: it has not, and is not woken")
		replyTo = flags.String("reply-to", "", "id of a message you received from the agent, which this one answers")
		wantedPositionals = 2
	case "report":
		wantedPositionals = 1
	default:
		_, _ = io.WriteString(stderr, orchestratorUsage)
		return 2
	}
	positionals, err := parseInterspersed(flags, args[1:])
	if err != nil || len(positionals) != wantedPositionals {
		_, _ = io.WriteString(stderr, orchestratorUsage)
		return 2
	}
	session := newOrchestratorSession(*chosenHome)
	commandName := "orchestrator"
	if session.token == "" {
		_, _ = fmt.Fprintf(stderr, "cajex %s: %s is not set\n", commandName, agent.EnvironmentToken)
		return 1
	}

	ctx := context.Background()
	var callErr error
	switch subCommand {
	case "spawn":
		var response *connect.Response[orchestratorv1.SpawnAgentResponse]
		response, callErr = session.client.SpawnAgent(ctx, authorize(session, &orchestratorv1.SpawnAgentRequest{
			Name: *name, Role: *role, TaskPrompt: *task, Workspace: *workspace, BaseBranch: *base, ShareWithAgentId: *shareWith, Board: *board, Model: *model,
			Program: *program, PermissionLevel: *permissionLevel,
		}))
		if callErr == nil {
			spawned := response.Msg.GetAgent()
			_, _ = fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\n", spawned.GetAgentId(), dash(spawned.GetBranch()), dash(spawned.GetWorkingDirectory()), dash(spawned.GetWorktreeId()))
			for _, reminder := range response.Msg.GetReminders() {
				_, _ = fmt.Fprintf(stderr, "reminder: %s\n", dash(reminder))
			}
		}
	case "list":
		var response *connect.Response[orchestratorv1.ListAgentsResponse]
		response, callErr = session.client.ListAgents(ctx, authorize(session, &orchestratorv1.ListAgentsRequest{}))
		if callErr == nil {
			table := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
			_, _ = fmt.Fprintln(table, "ID\tNAME\tBOARD\tROLE\tSTATUS\tPARENT\tDEPTH\tBRANCH\tWORKTREE\tMODEL\tPROGRAM\tLEVEL\tNOTE")
			for _, listed := range response.Msg.GetAgents() {
				note := "-"
				switch {
				case listed.GetWake() == string(agentprogram.WakeOutlookCannotBeWoken):
					note = cannotBeWokenNote
				case !listed.GetTurnReminder():
					note = "no turn reminder"
				}
				_, _ = fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\t%d\t%s\t%s\t%s\t%s\t%s\t%s\n", listed.GetAgentId(), dash(listed.GetName()), dash(listed.GetBoard()), dash(listed.GetRole()),
					dash(listed.GetStatus()), dash(listed.GetParentAgentId()), listed.GetSpawnDepth(), dash(listed.GetBranch()), dash(listed.GetWorktreeId()),
					dash(listed.GetModel()), dash(listed.GetProgram()), dash(listed.GetPermissionLevel()), note)
			}
			_ = table.Flush()
		}
	case "programs":
		var response *connect.Response[orchestratorv1.LookAtProgramsResponse]
		response, callErr = session.client.LookAtPrograms(ctx, authorize(session, &orchestratorv1.LookAtProgramsRequest{Fresh: *fresh}))
		if callErr == nil {
			printPrograms(stdout, response.Msg)
		}
	case "look":
		// A number no int32 holds is as far out of range as the nearest one that fits.
		asked := int32(min(max(*lines, math.MinInt32), math.MaxInt32)) // #nosec G115 -- clamped
		var response *connect.Response[orchestratorv1.LookAtAgentResponse]
		response, callErr = session.client.LookAtAgent(ctx, authorize(session, &orchestratorv1.LookAtAgentRequest{AgentId: positionals[0], Lines: &asked}))
		if callErr == nil {
			printLook(stdout, response.Msg)
		}
	case "type":
		_, callErr = session.client.TypeToAgent(ctx, authorize(session, &orchestratorv1.TypeToAgentRequest{AgentId: positionals[0], Text: positionals[1], Submit: !*noSubmit}))
		if callErr == nil {
			_, _ = fmt.Fprintln(stdout, "typed")
		}
	case "send":
		var response *connect.Response[orchestratorv1.SendMessageResponse]
		response, callErr = session.client.SendMessage(ctx, authorize(session, &orchestratorv1.SendMessageRequest{TargetAgentId: positionals[0], Body: positionals[1], Kind: *kind, ReplyTo: *replyTo}))
		if callErr == nil {
			_, _ = fmt.Fprintf(stdout, "sent %s\n", response.Msg.GetMessageId())
			if notice := response.Msg.GetNotice(); notice != "" {
				_, _ = fmt.Fprintf(stderr, "notice: %s\n", dash(notice))
			}
		}
	case "report":
		var response *connect.Response[orchestratorv1.ReportResultResponse]
		response, callErr = session.client.ReportResult(ctx, authorize(session, &orchestratorv1.ReportResultRequest{Summary: positionals[0]}))
		if callErr == nil {
			stats := response.Msg.GetStats()
			_, _ = fmt.Fprintf(stdout, "reported to %s (%d files changed, %d insertions(+), %d deletions(-))\n",
				response.Msg.GetParentAgentId(), stats.GetFilesChanged(), stats.GetInsertions(), stats.GetDeletions())
		}
	}
	if callErr != nil {
		_, _ = fmt.Fprintln(stderr, session.describeFailure(commandName, callErr))
		return 1
	}
	return 0
}
