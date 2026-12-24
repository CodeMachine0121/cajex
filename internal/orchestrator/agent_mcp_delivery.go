package orchestrator

import (
	"context"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
)

// GetAgentInput is what the look tool takes.
type GetAgentInput struct {
	AgentID string `json:"agent_id" jsonschema:"agent id, from cajex_list_agents"`
	Lines   *int32 `json:"lines,omitempty" jsonschema:"how many of its newest lines of output to show, 1 to 100; default 100"`
}

// GetAgentOutput is what the look tool answers.
type GetAgentOutput struct {
	AgentID      string `json:"agent_id"`
	Name         string `json:"name"`
	Status       string `json:"status" jsonschema:"queued, starting, running, frozen or exited"`
	ExitReason   string `json:"exit_reason" jsonschema:"why it ended; empty while it has not"`
	Task         string `json:"task" jsonschema:"the first message it was given; empty for an agent the Developer started"`
	LastReport   string `json:"last_report" jsonschema:"its newest result report; empty when it sent none"`
	LastReportAt string `json:"last_report_at" jsonschema:"RFC 3339 time; empty when it sent none"`
	QuietSeconds *int64 `json:"quiet_seconds,omitempty" jsonschema:"for how long its screen has not changed; only while it runs"`
	Wake         string `json:"wake" jsonschema:"woken: what you send wakes it when it is idle; not_woken: it sees messages only when it reads its inbox; cannot_be_woken: three tries failed"`
	OutputState  string `json:"output_state" jsonschema:"shown; withheld: it is not below you; not_kept: it has ended and its output is gone"`
	Output       string `json:"output" jsonschema:"what is on its screen and just above, as plain text"`
}

// StopAgentInput is what the stop tool takes.
type StopAgentInput struct {
	AgentID  string `json:"agent_id" jsonschema:"agent id of an agent below you"`
	WithTeam bool   `json:"with_team,omitempty" jsonschema:"stop every agent below it too"`
}

// NamedAgent is an agent a stop tells about.
type NamedAgent struct {
	AgentID string `json:"agent_id"`
	Name    string `json:"name"`
}

// StopAgentOutput is what the stop tool answers.
type StopAgentOutput struct {
	AgentID      string       `json:"agent_id"`
	Status       string       `json:"status"`
	Stopped      []NamedAgent `json:"stopped" jsonschema:"the agents this stop ended"`
	StillRunning []NamedAgent `json:"still_running" jsonschema:"the agents below it that still run"`
}

// TypeToAgentInput is what the type tool takes.
type TypeToAgentInput struct {
	AgentID string `json:"agent_id" jsonschema:"agent id of an agent below you"`
	Text    string `json:"text" jsonschema:"the text to type"`
	Submit  *bool  `json:"submit,omitempty" jsonschema:"press Enter after the text; default true"`
}

// TypeToAgentOutput is what the type tool answers.
type TypeToAgentOutput struct {
	Typed bool `json:"typed"`
}

// addAgentTools gives the agent the tools it watches and handles single agents with.
func addAgentTools(server *mcp.Server, services ToolServices, token string) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "cajex_get_agent",
		Description: "See how an agent of your project is doing: its task, state, last result report, for how long its screen has not changed, " +
			"and, for yourself and the agents below you, what is on its screen. Look before you decide that an agent is stuck.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input GetAgentInput) (*mcp.CallToolResult, GetAgentOutput, error) {
		seen, err := callDaemon(ctx, token, &orchestratorv1.LookAtAgentRequest{AgentId: input.AgentID, Lines: input.Lines}, services.Orchestrator.LookAtAgent)
		if err != nil {
			return nil, GetAgentOutput{}, err
		}
		output := GetAgentOutput{
			AgentID: seen.GetAgentId(), Name: seen.GetName(), Status: seen.GetStatus(), ExitReason: seen.GetExitReason(), Task: seen.GetTask(),
			LastReport: seen.GetLastReport(), LastReportAt: toolTime(seen.GetLastReportAtUnixMilli()),
			Wake: seen.GetWake(), OutputState: seen.GetOutputState(), Output: strings.Join(seen.GetOutput(), "\n"),
		}
		if seen.QuietMilli != nil {
			output.QuietSeconds = new(seen.GetQuietMilli() / time.Second.Milliseconds())
		}
		return nil, output, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "cajex_stop_agent",
		Description: "Stop an agent below you, for good; its worktree and the changes in it stay. The agents below it go on unless with_team is " +
			"true. To hand its work over, stop it and spawn another agent with workspace shared_worktree and share_with_agent_id naming it.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input StopAgentInput) (*mcp.CallToolResult, StopAgentOutput, error) {
		response, err := callDaemon(ctx, token, &agentv1.StopAgentRequest{AgentId: input.AgentID, WithTeam: input.WithTeam}, services.Agents.StopAgent)
		if err != nil {
			return nil, StopAgentOutput{}, err
		}
		output := StopAgentOutput{
			AgentID: response.GetAgent().GetAgentId(), Status: wireName(response.GetAgent().GetStatus(), "AGENT_STATUS_"),
			Stopped: make([]NamedAgent, 0, len(response.GetStopped())), StillRunning: make([]NamedAgent, 0, len(response.GetStillRunning())),
		}
		for _, stopped := range response.GetStopped() {
			output.Stopped = append(output.Stopped, NamedAgent{AgentID: stopped.GetAgentId(), Name: stopped.GetName()})
		}
		for _, running := range response.GetStillRunning() {
			output.StillRunning = append(output.StillRunning, NamedAgent{AgentID: running.GetAgentId(), Name: running.GetName()})
		}
		return nil, output, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "cajex_type_to_agent",
		Description: "Type a text to an agent below you as if at its screen, and press Enter: to answer a question it waits on, or when it cannot be " +
			"woken. Look at it with cajex_get_agent first. To give it work use cajex_send_message, which wakes it when it is idle.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input TypeToAgentInput) (*mcp.CallToolResult, TypeToAgentOutput, error) {
		submit := input.Submit == nil || *input.Submit
		if _, err := callDaemon(ctx, token, &orchestratorv1.TypeToAgentRequest{AgentId: input.AgentID, Text: input.Text, Submit: submit}, services.Orchestrator.TypeToAgent); err != nil {
			return nil, TypeToAgentOutput{}, err
		}
		return nil, TypeToAgentOutput{Typed: true}, nil
	})
}
