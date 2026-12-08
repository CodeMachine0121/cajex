package orchestrator

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
)

var errDaemonUnreachable = errors.New("cannot reach the cajex daemon")

// SpawnAgentInput is what the spawn tool takes.
type SpawnAgentInput struct {
	Name       string `json:"name" jsonschema:"name of the new agent; its branch is derived from it"`
	Role       string `json:"role" jsonschema:"one of architect, coder, reviewer, tester, researcher"`
	TaskPrompt string `json:"task_prompt" jsonschema:"the task the new agent starts with, as its first message"`
	BaseBranch string `json:"base_branch,omitempty" jsonschema:"branch to start from; defaults to your own branch"`
}

// SpawnAgentOutput is what the spawn tool answers.
type SpawnAgentOutput struct {
	AgentID       string `json:"agent_id"`
	Name          string `json:"name"`
	Role          string `json:"role"`
	Branch        string `json:"branch"`
	BaseBranch    string `json:"base_branch"`
	WorktreePath  string `json:"worktree_path"`
	ParentAgentID string `json:"parent_agent_id"`
	SpawnDepth    uint32 `json:"spawn_depth"`
}

// NoInput is the input of tools that take nothing.
type NoInput struct{}

// ListedAgent is one agent in the list tool's answer.
type ListedAgent struct {
	AgentID          string `json:"agent_id"`
	Name             string `json:"name"`
	Role             string `json:"role"`
	Status           string `json:"status"`
	ParentAgentID    string `json:"parent_agent_id"`
	SpawnDepth       uint32 `json:"spawn_depth"`
	Branch           string `json:"branch"`
	WorkingDirectory string `json:"working_directory"`
}

// ListAgentsOutput is what the list tool answers.
type ListAgentsOutput struct {
	Agents []ListedAgent `json:"agents"`
}

// SendMessageInput is what the send tool takes.
type SendMessageInput struct {
	TargetAgentID string `json:"target_agent_id" jsonschema:"agent id of the recipient, from cajex_list_agents"`
	Body          string `json:"body" jsonschema:"the message text"`
}

// SendMessageOutput is what the send tool answers.
type SendMessageOutput struct {
	MessageID string `json:"message_id"`
}

// InboxEntry is one message in the inbox tool's answer.
type InboxEntry struct {
	MessageID   string `json:"message_id"`
	FromAgentID string `json:"from_agent_id"`
	FromName    string `json:"from_name"`
	Kind        string `json:"kind" jsonschema:"message or result_report"`
	Body        string `json:"body"`
	SentAt      string `json:"sent_at" jsonschema:"RFC 3339 time"`
}

// ReadInboxOutput is what the inbox tool answers.
type ReadInboxOutput struct {
	Messages []InboxEntry `json:"messages"`
}

// ReportResultInput is what the report tool takes.
type ReportResultInput struct {
	Summary string `json:"summary" jsonschema:"what you did and what the parent should know"`
}

// ReportResultOutput is what the report tool answers.
type ReportResultOutput struct {
	MessageID     string `json:"message_id"`
	ParentAgentID string `json:"parent_agent_id"`
	FilesChanged  uint32 `json:"files_changed"`
	Insertions    uint32 `json:"insertions"`
	Deletions     uint32 `json:"deletions"`
}

// toolErrorOf turns a failed call into the error the model reads: the daemon's own message, or a hint that the
// daemon is not there.
func toolErrorOf(err error) error {
	if connect.CodeOf(err) == connect.CodeUnavailable {
		return errDaemonUnreachable
	}
	var connectError *connect.Error
	if errors.As(err, &connectError) {
		return errors.New(connectError.Message())
	}
	return err
}

// NewToolServer is the MCP tool server an agent loads: five tools that call the daemon with the agent's token.
func NewToolServer(client orchestratorv1connect.OrchestratorServiceClient, token, version string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: BridgeName, Version: version}, nil)
	authorize := func(header interface{ Set(key, value string) }) { header.Set("Authorization", bearerPrefix+token) }

	mcp.AddTool(server, &mcp.Tool{
		Name:        "cajex_spawn_agent",
		Description: "Spawn a Sub-agent in its own worktree and branch with a task. It becomes your child agent.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input SpawnAgentInput) (*mcp.CallToolResult, SpawnAgentOutput, error) {
		request := connect.NewRequest(&orchestratorv1.SpawnAgentRequest{
			Name: input.Name, Role: input.Role, TaskPrompt: input.TaskPrompt, BaseBranch: input.BaseBranch,
		})
		authorize(request.Header())
		response, err := client.SpawnAgent(ctx, request)
		if err != nil {
			return nil, SpawnAgentOutput{}, toolErrorOf(err)
		}
		spawned := response.Msg.GetAgent()
		return nil, SpawnAgentOutput{
			AgentID: spawned.GetAgentId(), Name: spawned.GetName(), Role: spawned.GetRole(), Branch: spawned.GetBranch(),
			BaseBranch: spawned.GetBaseBranch(), WorktreePath: spawned.GetWorkingDirectory(),
			ParentAgentID: spawned.GetParentAgentId(), SpawnDepth: spawned.GetSpawnDepth(),
		}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "cajex_list_agents",
		Description: "List the agents of your project: who they are, their role and state, and whom they report to.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ NoInput) (*mcp.CallToolResult, ListAgentsOutput, error) {
		request := connect.NewRequest(&orchestratorv1.ListAgentsRequest{})
		authorize(request.Header())
		response, err := client.ListAgents(ctx, request)
		if err != nil {
			return nil, ListAgentsOutput{}, toolErrorOf(err)
		}
		output := ListAgentsOutput{Agents: make([]ListedAgent, 0, len(response.Msg.GetAgents()))}
		for _, listed := range response.Msg.GetAgents() {
			output.Agents = append(output.Agents, ListedAgent{
				AgentID: listed.GetAgentId(), Name: listed.GetName(), Role: listed.GetRole(), Status: listed.GetStatus(),
				ParentAgentID: listed.GetParentAgentId(), SpawnDepth: listed.GetSpawnDepth(), Branch: listed.GetBranch(),
				WorkingDirectory: listed.GetWorkingDirectory(),
			})
		}
		return nil, output, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "cajex_send_message",
		Description: "Send a message to another agent of your project; it reads it at its next turn.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input SendMessageInput) (*mcp.CallToolResult, SendMessageOutput, error) {
		request := connect.NewRequest(&orchestratorv1.SendMessageRequest{TargetAgentId: input.TargetAgentID, Body: input.Body})
		authorize(request.Header())
		response, err := client.SendMessage(ctx, request)
		if err != nil {
			return nil, SendMessageOutput{}, toolErrorOf(err)
		}
		return nil, SendMessageOutput{MessageID: response.Msg.GetMessageId()}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "cajex_read_inbox",
		Description: "Read your unread messages, oldest first. Reading marks them read.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ NoInput) (*mcp.CallToolResult, ReadInboxOutput, error) {
		request := connect.NewRequest(&orchestratorv1.ReadInboxRequest{})
		authorize(request.Header())
		response, err := client.ReadInbox(ctx, request)
		if err != nil {
			return nil, ReadInboxOutput{}, toolErrorOf(err)
		}
		output := ReadInboxOutput{Messages: make([]InboxEntry, 0, len(response.Msg.GetMessages()))}
		for _, received := range response.Msg.GetMessages() {
			kind := string(MessageKindMessage)
			if received.GetKind() == orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT {
				kind = string(MessageKindResultReport)
			}
			output.Messages = append(output.Messages, InboxEntry{
				MessageID: received.GetMessageId(), FromAgentID: received.GetSenderAgentId(), FromName: received.GetSenderName(),
				Kind: kind, Body: received.GetBody(), SentAt: time.UnixMilli(received.GetSentAtUnixMilli()).UTC().Format(time.RFC3339),
			})
		}
		return nil, output, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "cajex_report_result",
		Description: "Call when your assigned task is finished; your parent agent receives your summary and change counts.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input ReportResultInput) (*mcp.CallToolResult, ReportResultOutput, error) {
		request := connect.NewRequest(&orchestratorv1.ReportResultRequest{Summary: input.Summary})
		authorize(request.Header())
		response, err := client.ReportResult(ctx, request)
		if err != nil {
			return nil, ReportResultOutput{}, toolErrorOf(err)
		}
		return nil, ReportResultOutput{
			MessageID: response.Msg.GetMessageId(), ParentAgentID: response.Msg.GetParentAgentId(),
			FilesChanged: response.Msg.GetStats().GetFilesChanged(), Insertions: response.Msg.GetStats().GetInsertions(),
			Deletions: response.Msg.GetStats().GetDeletions(),
		}, nil
	})
	return server
}
