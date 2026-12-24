package orchestrator

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
)

// SpawnAgentInput is what the spawn tool takes.
type SpawnAgentInput struct {
	Name       string `json:"name" jsonschema:"name of the new agent; its branch is derived from it"`
	Role       string `json:"role" jsonschema:"one of architect, coder, reviewer, tester, researcher"`
	TaskPrompt string `json:"task_prompt" jsonschema:"the task the new agent starts with, as its first message"`
	Workspace  string `json:"workspace,omitempty" jsonschema:"where the new agent works: new_worktree (default) = a worktree and branch of its own; shared_worktree = the worktree of share_with_agent_id; project_folder = the project folder itself"`
	BaseBranch string `json:"base_branch,omitempty" jsonschema:"only with workspace new_worktree: branch to start a new branch from; defaults to your own branch when you work in the same repository, else the branch that repository is on"`
	Place      string `json:"place,omitempty" jsonschema:"only with workspace new_worktree: a folder inside your project (relative to the project folder, or absolute) whose repository the worktree is cut from, e.g. frontend or backend/src; defaults to where you work. A folder inside a repository starts the new agent in that folder of the worktree"`
	Branch     string `json:"branch,omitempty" jsonschema:"only with workspace new_worktree: the branch the worktree works on. A branch that does not exist is started from base_branch; one that exists is taken over as it is (one only on the remote becomes a local branch following it); one in use elsewhere is refused. Omit to get a new branch under cajex/"`
	// ShareWithAgentID names the agent whose worktree a shared_worktree agent joins.
	ShareWithAgentID string `json:"share_with_agent_id,omitempty" jsonschema:"only with workspace shared_worktree: agent id (from cajex_list_agents, or your own) whose worktree the new agent joins"`
	Model            string `json:"model,omitempty" jsonschema:"optional: model for the new agent, any its agent program knows (see cajex_list_programs), within the Developer's Allowed Models when there are any; omit to keep the Developer's options for that program"`
	Program          string `json:"program,omitempty" jsonschema:"optional: the agent program the new agent runs: claude-code, codex, opencode, junie or antigravity; omit for the Developer's default. It must be installed"`
	PermissionLevel  string `json:"permission_level,omitempty" jsonschema:"optional: how freely the new agent may act: ask_every_time, approve_edits, auto or approve_everything; never above the Developer's highest allowed level nor your own. Omit for auto (or your own level when it is lower, or the program's highest below that)"`
	Board            string `json:"board,omitempty" jsonschema:"board the new agent joins, opened when it does not exist; omitted = your own board"`
}

// SpawnAgentOutput is what the spawn tool answers.
type SpawnAgentOutput struct {
	AgentID               string   `json:"agent_id"`
	Name                  string   `json:"name"`
	Role                  string   `json:"role"`
	Branch                string   `json:"branch"`
	BaseBranch            string   `json:"base_branch"`
	WorkingDirectory      string   `json:"working_directory" jsonschema:"the folder the new agent works in: its worktree, the shared worktree or the project folder"`
	WorktreeID            string   `json:"worktree_id" jsonschema:"the worktree the new agent works in; empty for the project folder. Use it to merge, remove or review that worktree once the agent is done"`
	ParentAgentID         string   `json:"parent_agent_id"`
	SpawnDepth            uint32   `json:"spawn_depth"`
	Status                string   `json:"status" jsonschema:"running, or queued when your project is full"`
	QueuePosition         uint32   `json:"queue_position" jsonschema:"place in the project's Spawn Queue; 0 unless queued"`
	Model                 string   `json:"model" jsonschema:"the model you chose for the new agent; empty when you chose none"`
	Program               string   `json:"program" jsonschema:"the agent program the new agent runs"`
	PermissionLevel       string   `json:"permission_level" jsonschema:"the permission level the new agent runs at"`
	ReceivesTurnReminders bool     `json:"receives_turn_reminders" jsonschema:"false when its program cannot receive turn reminders: it sees messages only when it reads its inbox"`
	TurnReminder          bool     `json:"turn_reminder" jsonschema:"old name of receives_turn_reminders"`
	Board                 string   `json:"board" jsonschema:"the board the new agent is on"`
	Reminders             []string `json:"reminders" jsonschema:"what may keep the new agent from working: its program's allowance is used up, or its program did not report the model you named. The agent was started all the same"`
}

// NoInput is the input of tools that take nothing.
type NoInput struct{}

// ListedAgent is one agent in the list tool's answer.
type ListedAgent struct {
	AgentID               string `json:"agent_id"`
	Name                  string `json:"name"`
	Role                  string `json:"role"`
	Status                string `json:"status"`
	ParentAgentID         string `json:"parent_agent_id"`
	SpawnDepth            uint32 `json:"spawn_depth"`
	Branch                string `json:"branch"`
	Repository            string `json:"repository" jsonschema:"the repository the agent works in, as its place inside the project folder; empty when it works in no repository"`
	WorkingDirectory      string `json:"working_directory"`
	WorktreeID            string `json:"worktree_id" jsonschema:"the worktree the agent works in; empty for the project folder"`
	QueuePosition         uint32 `json:"queue_position" jsonschema:"place in the project's Spawn Queue; 0 unless queued"`
	Model                 string `json:"model" jsonschema:"the model the spawning agent chose; empty when it chose none"`
	Program               string `json:"program" jsonschema:"the agent program it runs"`
	PermissionLevel       string `json:"permission_level" jsonschema:"the permission level it runs at"`
	ReceivesTurnReminders bool   `json:"receives_turn_reminders" jsonschema:"false for a degraded agent (no turn reminder): it sees messages only when it reads its inbox, so a reply may wait"`
	TurnReminder          bool   `json:"turn_reminder" jsonschema:"old name of receives_turn_reminders"`
	Wake                  string `json:"wake" jsonschema:"woken: what you send wakes it when it is idle; not_woken: it sees messages only when it reads its inbox; cannot_be_woken: three tries failed, look at it with cajex_get_agent"`
	Board                 string `json:"board" jsonschema:"the board the agent is on"`
}

// ListAgentsOutput is what the list tool answers.
type ListAgentsOutput struct {
	Agents []ListedAgent `json:"agents"`
}

// SendMessageInput is what the send tool takes.
type SendMessageInput struct {
	TargetAgentID string `json:"target_agent_id" jsonschema:"agent id of the recipient, from cajex_list_agents"`
	Body          string `json:"body" jsonschema:"the message text, understandable without your conversation: what to do, which files or changes"`
	Kind          string `json:"kind,omitempty" jsonschema:"request (default): the recipient has something to do, and is woken for it; note: it has not, and sees it when it works next"`
	ReplyTo       string `json:"reply_to,omitempty" jsonschema:"message_id of a message you received from the recipient: makes this the answer to it. Omit kind then"`
}

// SendMessageOutput is what the send tool answers.
type SendMessageOutput struct {
	MessageID string `json:"message_id"`
	Notice    string `json:"notice" jsonschema:"what you should know about the recipient, for example that it is not woken or has ended; empty when there is nothing"`
}

// InboxEntry is one message in the inbox tool's answer.
type InboxEntry struct {
	MessageID   string `json:"message_id"`
	FromAgentID string `json:"from_agent_id"`
	FromName    string `json:"from_name"`
	Kind        string `json:"kind" jsonschema:"request: you have something to do; reply: the answer to a message of yours; note: nothing to do; result_report; quiet_notice: Cajex tells you that an agent you started stands still or ended without a result report; wake_failure_notice: Cajex could not wake an agent you started"`
	Body        string `json:"body"`
	SentAt      string `json:"sent_at" jsonschema:"RFC 3339 time"`
	ReplyTo     string `json:"reply_to" jsonschema:"only for a reply: the message_id of the message it answers"`
	// ReplyToExcerpt helps the reader to recognise the answered message.
	ReplyToExcerpt string `json:"reply_to_excerpt" jsonschema:"only for a reply: how the message it answers begins"`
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

// addTeamTools gives the agent the tools it builds and talks to its team with.
func addTeamTools(server *mcp.Server, services ToolServices, token string) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "cajex_spawn_agent",
		Description: "Spawn a Sub-agent with a task. It becomes your child agent. When your project is full the agent is queued and " +
			"starts by itself when a place frees up. Choose where it works with workspace. " +
			"new_worktree (default): a worktree of its own on a branch, cut from the repository at place (default: where you " +
			"work; name another repository of your project, e.g. frontend, to work there) on branch (new, existing or made up); " +
			"isolated, so agents never overwrite each other's files and its work can be reviewed and merged on its own, at the " +
			"cost of a fresh checkout. " +
			"shared_worktree: joins the worktree of share_with_agent_id (yours or another agent's of your project); both see each " +
			"other's edits at once and share one branch and one set of change counts, so give them separate files or take turns. " +
			"project_folder: works directly in the project folder on whatever branch is checked out there, where the Developer " +
			"works too; no branch of its own and no change counts; best for read-only work such as research or review. " +
			"program (optional) picks its agent program (claude-code, codex, opencode, junie, antigravity), for example a " +
			"reviewer on a different program than the author; model (optional) is any model that program knows (cajex_list_programs tells what each program reports), within the Developer's Allowed Models when there are any; " +
			"permission_level (optional) is how freely it may act (ask_every_time < approve_edits < auto < " +
			"approve_everything), never above the Developer's highest allowed level nor your own. " +
			"board (optional) names the Board the new agent joins, opened when it does not exist; omitted joins your own Board. " +
			"When it stands still or ends without reporting, you get a quiet_notice in your inbox.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input SpawnAgentInput) (*mcp.CallToolResult, SpawnAgentOutput, error) {
		response, err := callDaemon(ctx, token, &orchestratorv1.SpawnAgentRequest{
			Name: input.Name, Role: input.Role, TaskPrompt: input.TaskPrompt, Workspace: input.Workspace,
			BaseBranch: input.BaseBranch, ShareWithAgentId: input.ShareWithAgentID, Model: input.Model,
			Place: input.Place, Branch: input.Branch, Program: input.Program, PermissionLevel: input.PermissionLevel,
			Board: input.Board,
		}, services.Orchestrator.SpawnAgent)
		if err != nil {
			return nil, SpawnAgentOutput{}, err
		}
		spawned := response.GetAgent()
		receivesTurnReminders := spawned.GetReceivesTurnReminders() || spawned.GetTurnReminder()
		return nil, SpawnAgentOutput{
			AgentID: spawned.GetAgentId(), Name: spawned.GetName(), Role: spawned.GetRole(), Branch: spawned.GetBranch(),
			BaseBranch: spawned.GetBaseBranch(), WorkingDirectory: spawned.GetWorkingDirectory(), WorktreeID: spawned.GetWorktreeId(),
			ParentAgentID: spawned.GetParentAgentId(), SpawnDepth: spawned.GetSpawnDepth(),
			Status: spawned.GetStatus(), QueuePosition: spawned.GetQueuePosition(), Model: spawned.GetModel(),
			Program: spawned.GetProgram(), PermissionLevel: spawned.GetPermissionLevel(),
			ReceivesTurnReminders: receivesTurnReminders, TurnReminder: receivesTurnReminders,
			Board: spawned.GetBoard(), Reminders: append([]string{}, response.GetReminders()...),
		}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "cajex_list_agents",
		Description: "List the agents of your project: who they are, their board, role and state, whom they report to, the repository they work in, their agent program, model and permission level, and whether each gets turn reminders and is woken by messages.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ NoInput) (*mcp.CallToolResult, ListAgentsOutput, error) {
		response, err := callDaemon(ctx, token, &orchestratorv1.ListAgentsRequest{}, services.Orchestrator.ListAgents)
		if err != nil {
			return nil, ListAgentsOutput{}, err
		}
		output := ListAgentsOutput{Agents: make([]ListedAgent, 0, len(response.GetAgents()))}
		for _, listed := range response.GetAgents() {
			receivesTurnReminders := listed.GetReceivesTurnReminders() || listed.GetTurnReminder()
			output.Agents = append(output.Agents, ListedAgent{
				AgentID: listed.GetAgentId(), Name: listed.GetName(), Role: listed.GetRole(), Status: listed.GetStatus(),
				ParentAgentID: listed.GetParentAgentId(), SpawnDepth: listed.GetSpawnDepth(), Branch: listed.GetBranch(), Repository: listed.GetRepository(),
				WorkingDirectory: listed.GetWorkingDirectory(), WorktreeID: listed.GetWorktreeId(), QueuePosition: listed.GetQueuePosition(),
				Model: listed.GetModel(), Program: listed.GetProgram(), PermissionLevel: listed.GetPermissionLevel(),
				ReceivesTurnReminders: receivesTurnReminders, TurnReminder: receivesTurnReminders, Wake: listed.GetWake(), Board: listed.GetBoard(),
			})
		}
		return nil, output, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "cajex_send_message",
		Description: "Send a message to any agent of your project. A request wakes the recipient when it is idle, so send one only when it has " +
			"something to do; use kind note for what it only should know, and reply_to to answer a message. Do not send thanks or bare " +
			"confirmations. Settle details directly with the agent concerned; ask your parent agent before you change the scope. " +
			"Expect no answer from this call: end your turn, and the answer wakes you.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input SendMessageInput) (*mcp.CallToolResult, SendMessageOutput, error) {
		response, err := callDaemon(ctx, token, &orchestratorv1.SendMessageRequest{
			TargetAgentId: input.TargetAgentID, Body: input.Body, Kind: input.Kind, ReplyTo: input.ReplyTo,
		}, services.Orchestrator.SendMessage)
		if err != nil {
			return nil, SendMessageOutput{}, err
		}
		return nil, SendMessageOutput{MessageID: response.GetMessageId(), Notice: response.GetNotice()}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "cajex_read_inbox",
		Description: "Read your unread messages, oldest first. Reading marks them read. You are normally shown them by yourself when a turn begins; " +
			"do not call this again and again to wait for an answer.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ NoInput) (*mcp.CallToolResult, ReadInboxOutput, error) {
		response, err := callDaemon(ctx, token, &orchestratorv1.ReadInboxRequest{}, services.Orchestrator.ReadInbox)
		if err != nil {
			return nil, ReadInboxOutput{}, err
		}
		output := ReadInboxOutput{Messages: make([]InboxEntry, 0, len(response.GetMessages()))}
		for _, received := range response.GetMessages() {
			kind := wireName(received.GetKind(), "MESSAGE_KIND_")
			if received.GetKind() == orchestratorv1.MessageKind_MESSAGE_KIND_REQUEST {
				// The first name of its number, which it is told by, is still the old one.
				kind = "request"
			}
			output.Messages = append(output.Messages, InboxEntry{
				MessageID: received.GetMessageId(), FromAgentID: received.GetSenderAgentId(), FromName: received.GetSenderName(),
				Kind: kind, Body: received.GetBody(), SentAt: toolTime(received.GetSentAtUnixMilli()),
				ReplyTo: received.GetReplyTo(), ReplyToExcerpt: received.GetReplyToExcerpt(),
			})
		}
		return nil, output, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "cajex_report_result",
		Description: "Call when your assigned task is finished; your parent agent receives your summary and change counts " +
			"(those of your worktree, including the work of agents sharing it; zero when you work in the project folder).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input ReportResultInput) (*mcp.CallToolResult, ReportResultOutput, error) {
		response, err := callDaemon(ctx, token, &orchestratorv1.ReportResultRequest{Summary: input.Summary}, services.Orchestrator.ReportResult)
		if err != nil {
			return nil, ReportResultOutput{}, err
		}
		return nil, ReportResultOutput{
			MessageID: response.GetMessageId(), ParentAgentID: response.GetParentAgentId(),
			FilesChanged: response.GetStats().GetFilesChanged(), Insertions: response.GetStats().GetInsertions(),
			Deletions: response.GetStats().GetDeletions(),
		}, nil
	})
}
