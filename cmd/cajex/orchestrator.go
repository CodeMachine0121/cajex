package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"connectrpc.com/connect"

	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/daemonclient"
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

// orchestratorSession is a session with the orchestrator service, acting as the agent holding the Agent Token.
type orchestratorSession struct {
	commandSession
	client orchestratorv1connect.OrchestratorServiceClient
	token  string
}

// orchestratorUnreachable is how every command acting as an agent speaks of a Daemon that does not answer.
var orchestratorUnreachable = unreachableDaemonVo{name: "the cajex daemon", includesBrokenConnection: true}

// newOrchestratorSession finds the daemon through the home folder and the Agent Token in the environment.
func newOrchestratorSession(commandName, chosenHome string, stdout, stderr io.Writer) orchestratorSession {
	return newCommandSession(commandName, orchestratorUnreachable, chosenHome, stdout, stderr).asAgent()
}

// asAgent is the session of the agent whose Agent Token is in the environment.
func (s commandSession) asAgent() orchestratorSession {
	return orchestratorSession{
		commandSession: s,
		client:         orchestratorv1connect.NewOrchestratorServiceClient(s.httpClient, daemonclient.BaseURL),
		token:          os.Getenv(agent.EnvironmentToken),
	}
}

// toolServices are the clients the agent bridge calls the same daemon with.
func (s orchestratorSession) toolServices() orchestrator.ToolServices {
	return orchestrator.ToolServices{
		Orchestrator: s.client,
		Agents:       agentv1connect.NewAgentServiceClient(s.httpClient, daemonclient.BaseURL),
		Worktrees:    worktreev1connect.NewWorktreeServiceClient(s.httpClient, daemonclient.BaseURL),
		Changes:      changev1connect.NewChangeServiceClient(s.httpClient, daemonclient.BaseURL),
	}
}

// authorize puts the Agent Token on a request.
func authorize[T any](session orchestratorSession, message *T) *connect.Request[T] {
	request := connect.NewRequest(message)
	request.Header().Set("Authorization", "Bearer "+session.token)
	return request
}

// dash shows an empty value as "-" and any other value on one line without terminal sequences: names and branches
// come from agents and repositories.
func dash(value string) string {
	if value == "" {
		return "-"
	}
	return terminaltext.TerminalTextSanitizer{}.SanitizeLine(value)
}

// asAgent is an action done as the agent holding the Agent Token; without a token it is refused.
func asAgent(run func(session orchestratorSession, positionals []string) error) actionRun {
	return func(session commandSession, positionals []string) error {
		agentSession := session.asAgent()
		if agentSession.token == "" {
			return fmt.Errorf("%s is not set", agent.EnvironmentToken)
		}
		return run(agentSession, positionals)
	}
}

// runOrchestrator lets a person act as an agent by hand and returns the exit code.
func runOrchestrator(args []string, stdout, stderr io.Writer) int {
	return actionTable{
		commandName: "orchestrator",
		usage:       orchestratorUsage,
		unreachable: orchestratorUnreachable,
		actions: map[string]commandAction{
			"spawn":    {positionals: 0, declare: spawnSubAgent},
			"list":     {positionals: 0, declare: listTeam},
			"programs": {positionals: 0, declare: lookAtPrograms},
			"look":     {positionals: 1, declare: lookAtAgent},
			"type":     {positionals: 2, declare: typeToAgent},
			"send":     {positionals: 2, declare: sendMessage},
			"report":   {positionals: 1, declare: reportResult},
		},
	}.run(args, stdout, stderr)
}

func spawnSubAgent(flags *flag.FlagSet) actionRun {
	name := flags.String("name", "", "name of the new agent")
	role := flags.String("role", "", "architect, coder, reviewer, tester or researcher")
	task := flags.String("task", "", "the task the new agent starts with")
	workspace := flags.String("workspace", "", "new_worktree (default), shared_worktree or project_folder")
	base := flags.String("base", "", "base branch of a new worktree (default: your own branch)")
	shareWith := flags.String("share-with", "", "agent whose worktree a shared_worktree agent joins")
	board := flags.String("board", "", "Board the new agent joins, opened when missing (default: your own Board)")
	program := flags.String("program", "", "claude-code, codex, opencode, junie or antigravity (default: the Developer's default)")
	model := flags.String("model", "", "model for the new agent, within the Developer's Allowed Models of its program, if any (default: the Developer's options)")
	permissionLevel := flags.String("permission-level", "", "ask_every_time, approve_edits, auto or approve_everything (default: auto, at most your own)")
	return asAgent(func(session orchestratorSession, _ []string) error {
		response, err := session.client.SpawnAgent(context.Background(), authorize(session, &orchestratorv1.SpawnAgentRequest{
			Name: *name, Role: *role, TaskPrompt: *task, Workspace: *workspace, BaseBranch: *base, ShareWithAgentId: *shareWith, Board: *board, Model: *model,
			Program: *program, PermissionLevel: *permissionLevel,
		}))
		if err != nil {
			return err
		}
		spawned := response.Msg.GetAgent()
		_, _ = fmt.Fprintf(session.stdout, "%s\t%s\t%s\t%s\n", spawned.GetAgentId(), dash(spawned.GetBranch()), dash(spawned.GetWorkingDirectory()), dash(spawned.GetWorktreeId()))
		for _, reminder := range response.Msg.GetReminders() {
			_, _ = fmt.Fprintf(session.stderr, "reminder: %s\n", dash(reminder))
		}
		return nil
	})
}

func listTeam(*flag.FlagSet) actionRun {
	return asAgent(func(session orchestratorSession, _ []string) error {
		response, err := session.client.ListAgents(context.Background(), authorize(session, &orchestratorv1.ListAgentsRequest{}))
		if err != nil {
			return err
		}
		table := tabwriter.NewWriter(session.stdout, 0, 0, 2, ' ', 0)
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
		return nil
	})
}

// lookAtPrograms shows every Agent Program with its Permission Levels, models and Allowance.
func lookAtPrograms(flags *flag.FlagSet) actionRun {
	fresh := flags.Bool("fresh", false, "ask the programs again instead of using recent answers")
	return asAgent(func(session orchestratorSession, _ []string) error {
		response, err := session.client.LookAtPrograms(context.Background(), authorize(session, &orchestratorv1.LookAtProgramsRequest{Fresh: *fresh}))
		if err != nil {
			return err
		}
		for _, program := range response.Msg.GetPrograms() {
			heading := fmt.Sprintf("%s (%s)", dash(program.GetId()), dash(program.GetName()))
			if program.GetDefault() {
				heading += ", default"
			}
			if !program.GetInstalled() {
				_, _ = fmt.Fprintln(session.stdout, heading+", not installed")
				continue
			}
			wake := wakeText(program.GetWake())
			if program.GetWake() == string(agentprogram.WakeOutlookWoken) && !program.GetWakeTried() {
				wake += ", not yet tried"
			}
			models, allowance := program.GetModels(), program.GetAllowance()
			_, _ = fmt.Fprintf(session.stdout, "%s\n  permission levels: %s\n  idle agents: %s\n  models: %s\n", heading, dash(strings.Join(program.GetPermissionLevels(), ", ")), wake, stateText(models.GetState(), models.GetReason()))
			for _, name := range models.GetNames() {
				_, _ = fmt.Fprintf(session.stdout, "    %s\n", dash(name))
			}
			learned := ""
			if allowance.GetState() == "known" {
				learned = fmt.Sprintf(", learned %s ago", (time.Duration(allowance.GetLearnedAgoMilli()) * time.Millisecond).Truncate(time.Second))
			}
			_, _ = fmt.Fprintf(session.stdout, "  allowance: %s%s\n", stateText(allowance.GetState(), allowance.GetReason()), learned)
			for _, limit := range allowance.GetLimits() {
				resets := ""
				if limit.GetResetsAtUnixMilli() != 0 {
					resets = ", resets at " + utcTime(limit.GetResetsAtUnixMilli())
				}
				_, _ = fmt.Fprintf(session.stdout, "    %s: %g%% left%s\n", dash(limit.GetName()), limit.GetPercentLeft(), resets)
			}
		}
		_, _ = fmt.Fprintf(session.stdout, "highest permission level: %s\n", dash(response.Msg.GetHighestPermissionLevel()))
		return nil
	})
}

// lookAtAgent shows how an agent is doing, then its output.
func lookAtAgent(flags *flag.FlagSet) actionRun {
	lines := flags.Int("lines", agent.RecentOutputLines, "how many of the newest lines of output to show, 1 to 100")
	return asAgent(func(session orchestratorSession, positionals []string) error {
		// A number no int32 holds is as far out of range as the nearest one that fits.
		asked := int32(min(max(*lines, math.MinInt32), math.MaxInt32)) // #nosec G115 -- clamped
		response, err := session.client.LookAtAgent(context.Background(), authorize(session, &orchestratorv1.LookAtAgentRequest{AgentId: positionals[0], Lines: &asked}))
		if err != nil {
			return err
		}
		var sanitizer terminaltext.TerminalTextSanitizer
		_, _ = fmt.Fprintf(session.stdout, "%s (%s)\nstatus: %s\n", dash(response.Msg.GetName()), dash(response.Msg.GetAgentId()), stateText(response.Msg.GetStatus(), response.Msg.GetExitReason()))
		if response.Msg.QuietMilli != nil {
			_, _ = fmt.Fprintf(session.stdout, "quiet for: %s\n", (time.Duration(response.Msg.GetQuietMilli()) * time.Millisecond).Truncate(time.Second))
		}
		if response.Msg.GetWake() != "" {
			_, _ = fmt.Fprintf(session.stdout, "when idle: %s\n", wakeText(response.Msg.GetWake()))
		}
		_, _ = fmt.Fprintf(session.stdout, "task: %s\n", dash(sanitizer.Sanitize(response.Msg.GetTask())))
		if response.Msg.GetLastReportAtUnixMilli() != 0 {
			_, _ = fmt.Fprintf(session.stdout, "last result report at %s:\n%s\n", utcTime(response.Msg.GetLastReportAtUnixMilli()), sanitizer.Sanitize(response.Msg.GetLastReport()))
		}
		_, _ = fmt.Fprintf(session.stdout, "output: %s\n", stateText(response.Msg.GetOutputState(), ""))
		for _, line := range response.Msg.GetOutput() {
			_, _ = fmt.Fprintln(session.stdout, sanitizer.SanitizeLine(line))
		}
		return nil
	})
}

func typeToAgent(flags *flag.FlagSet) actionRun {
	noSubmit := flags.Bool("no-submit", false, "do not press Enter after the text")
	return asAgent(func(session orchestratorSession, positionals []string) error {
		if _, err := session.client.TypeToAgent(context.Background(), authorize(session, &orchestratorv1.TypeToAgentRequest{AgentId: positionals[0], Text: positionals[1], Submit: !*noSubmit})); err != nil {
			return err
		}
		_, _ = fmt.Fprintln(session.stdout, "typed")
		return nil
	})
}

func sendMessage(flags *flag.FlagSet) actionRun {
	kind := flags.String("kind", "", "request (default): the agent has something to do; note: it has not, and is not woken")
	replyTo := flags.String("reply-to", "", "id of a message you received from the agent, which this one answers")
	return asAgent(func(session orchestratorSession, positionals []string) error {
		response, err := session.client.SendMessage(context.Background(), authorize(session, &orchestratorv1.SendMessageRequest{TargetAgentId: positionals[0], Body: positionals[1], Kind: *kind, ReplyTo: *replyTo}))
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(session.stdout, "sent %s\n", response.Msg.GetMessageId())
		if notice := response.Msg.GetNotice(); notice != "" {
			_, _ = fmt.Fprintf(session.stderr, "notice: %s\n", dash(notice))
		}
		return nil
	})
}

func reportResult(*flag.FlagSet) actionRun {
	return asAgent(func(session orchestratorSession, positionals []string) error {
		response, err := session.client.ReportResult(context.Background(), authorize(session, &orchestratorv1.ReportResultRequest{Summary: positionals[0]}))
		if err != nil {
			return err
		}
		stats := response.Msg.GetStats()
		_, _ = fmt.Fprintf(session.stdout, "reported to %s (%d files changed, %d insertions(+), %d deletions(-))\n",
			response.Msg.GetParentAgentId(), stats.GetFilesChanged(), stats.GetInsertions(), stats.GetDeletions())
		return nil
	})
}
