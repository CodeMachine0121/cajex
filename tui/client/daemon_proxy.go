package client

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/shell/v1/shellv1connect"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
	"github.com/CodeMachine0121/cajex/tui/workspace"
)

// diffTimeout is the one deadline all worktree diffs of a ChangeCounts call share.
const diffTimeout = 2 * time.Second

var agentStatuses = map[agentv1.AgentStatus]workspace.AgentStatus{
	agentv1.AgentStatus_AGENT_STATUS_STARTING: workspace.AgentStatusStarting,
	agentv1.AgentStatus_AGENT_STATUS_RUNNING:  workspace.AgentStatusRunning,
	agentv1.AgentStatus_AGENT_STATUS_EXITED:   workspace.AgentStatusExited,
	agentv1.AgentStatus_AGENT_STATUS_QUEUED:   workspace.AgentStatusQueued,
	agentv1.AgentStatus_AGENT_STATUS_FROZEN:   workspace.AgentStatusFrozen,
}

// DaemonProxy reaches the Daemon over Connect. It is the one way the window talks to the Daemon: it implements every
// capability the window's parts ask for (the workspace, agents, changes, terminals), turning the Daemon's messages into
// their DTOs and its failures into errors they recognise (see rpcerror.FromClient).
type DaemonProxy struct {
	projects  projectv1connect.ProjectServiceClient
	agents    agentv1connect.AgentServiceClient
	worktrees worktreev1connect.WorktreeServiceClient
	messages  orchestratorv1connect.MessageServiceClient
	changes   changev1connect.ChangeServiceClient
	shells    shellv1connect.ShellServiceClient
}

// NewDaemonProxy builds the proxy over one HTTP client (h2c over the Daemon's socket).
func NewDaemonProxy(httpClient connect.HTTPClient, baseURL string) *DaemonProxy {
	return &DaemonProxy{
		projects:  projectv1connect.NewProjectServiceClient(httpClient, baseURL),
		agents:    agentv1connect.NewAgentServiceClient(httpClient, baseURL),
		worktrees: worktreev1connect.NewWorktreeServiceClient(httpClient, baseURL),
		messages:  orchestratorv1connect.NewMessageServiceClient(httpClient, baseURL),
		changes:   changev1connect.NewChangeServiceClient(httpClient, baseURL),
		shells:    shellv1connect.NewShellServiceClient(httpClient, baseURL),
	}
}

func (p *DaemonProxy) Snapshot(ctx context.Context, repositoryPath string) (workspace.WorkspaceSnapshotDto, error) {
	listedProjects, err := p.projects.ListProjects(ctx, connect.NewRequest(&projectv1.ListProjectsRequest{}))
	if err != nil {
		return workspace.WorkspaceSnapshotDto{}, rpcerror.FromClient(err)
	}
	listedAgents, err := p.agents.ListAgents(ctx, connect.NewRequest(&agentv1.ListAgentsRequest{}))
	if err != nil {
		return workspace.WorkspaceSnapshotDto{}, rpcerror.FromClient(err)
	}

	listedWarnings, err := p.messages.ListRateLimitWarnings(ctx, connect.NewRequest(&orchestratorv1.ListRateLimitWarningsRequest{}))
	if err != nil {
		return workspace.WorkspaceSnapshotDto{}, rpcerror.FromClient(err)
	}

	snapshot := workspace.WorkspaceSnapshotDto{RepositoryPath: repositoryPath, FrozenProjectIDs: listedAgents.Msg.GetFrozenProjectIds()}
	for _, warning := range listedWarnings.Msg.GetWarnings() {
		snapshot.Warnings = append(snapshot.Warnings, workspace.RateLimitWarningDto{ProjectID: warning.GetProjectId(), RefusedCount: int(warning.GetRefusedCount())})
	}
	for _, listed := range listedProjects.Msg.GetProjects() {
		snapshot.Projects = append(snapshot.Projects, workspace.ProjectDto{
			ProjectID: listed.GetProjectId(), Name: listed.GetName(), RootPath: listed.GetRootPath(), Open: listed.GetOpen(),
			CurrentBranch: listed.GetCurrentBranch(),
		})
	}
	for _, listed := range listedAgents.Msg.GetAgents() {
		agent := workspace.AgentDto{
			AgentID: listed.GetAgentId(), ProjectID: listed.GetProjectId(), ParentAgentID: listed.GetParentAgentId(), Name: listed.GetName(),
			Status: agentStatuses[listed.GetStatus()], CreatedAtUnixMilli: listed.GetCreatedAtUnixMilli(),
			QueuePosition: int(listed.GetQueuePosition()), WorkingDirectory: listed.GetWorkingDirectory(),
			ExitedAtUnixMilli: listed.GetExitedAtUnixMilli(),
		}
		if listed.ExitCode != nil {
			code := int(listed.GetExitCode())
			agent.ExitCode = &code
		}
		snapshot.Agents = append(snapshot.Agents, agent)
	}
	if repositoryPath == "" {
		return snapshot, nil
	}
	listedWorktrees, err := p.worktrees.ListWorktrees(ctx, connect.NewRequest(&worktreev1.ListWorktreesRequest{RepositoryPath: repositoryPath}))
	if err != nil {
		// A project whose folder stopped being a repository has no worktrees to show; only a lost Daemon fails the refresh.
		if translated := rpcerror.FromClient(err); errors.Is(translated, rpcerror.ErrUnreachable) {
			return workspace.WorkspaceSnapshotDto{}, translated
		}
		return snapshot, nil
	}
	for _, listed := range listedWorktrees.Msg.GetWorktrees() {
		snapshot.Worktrees = append(snapshot.Worktrees, workspace.WorktreeDto{WorktreeID: listed.GetWorktreeId(), Branch: listed.GetBranch(), CheckoutPath: listed.GetCheckoutPath(), OwnerName: listed.GetOwnerName(), BaseBranch: listed.GetBaseBranch()})
	}
	return snapshot, nil
}

func (p *DaemonProxy) RegisterProject(ctx context.Context, request workspace.RegisterProjectDto) error {
	message := &projectv1.RegisterProjectRequest{Path: request.Path}
	if request.Name != "" {
		message.Name = &request.Name
	}
	_, err := p.projects.RegisterProject(ctx, connect.NewRequest(message))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) OpenProject(ctx context.Context, projectID string) error {
	_, err := p.projects.OpenProject(ctx, connect.NewRequest(&projectv1.OpenProjectRequest{Project: projectID}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) CloseProject(ctx context.Context, projectID string) error {
	_, err := p.projects.CloseProject(ctx, connect.NewRequest(&projectv1.CloseProjectRequest{Project: projectID}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) StartAgent(ctx context.Context, request workspace.StartAgentDto) error {
	_, err := p.agents.StartAgent(ctx, connect.NewRequest(&agentv1.StartAgentRequest{
		ProjectId: request.ProjectID, WorkingDirectory: request.WorkingDirectory, Command: request.Command, Args: request.Args,
	}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) StopAgent(ctx context.Context, agentID string) error {
	_, err := p.agents.StopAgent(ctx, connect.NewRequest(&agentv1.StopAgentRequest{AgentId: agentID}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) Freeze(ctx context.Context, projectID string) error {
	_, err := p.agents.FreezeProjects(ctx, connect.NewRequest(&agentv1.FreezeProjectsRequest{Project: projectID, All: projectID == ""}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) Thaw(ctx context.Context, projectID string) error {
	_, err := p.agents.ThawProjects(ctx, connect.NewRequest(&agentv1.ThawProjectsRequest{Project: projectID, All: projectID == ""}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) ListMessages(ctx context.Context, projectID string) ([]workspace.MessageDto, error) {
	response, err := p.messages.ListMessages(ctx, connect.NewRequest(&orchestratorv1.ListMessagesRequest{Project: projectID}))
	if err != nil {
		return nil, rpcerror.FromClient(err)
	}
	messages := make([]workspace.MessageDto, 0, len(response.Msg.GetMessages()))
	for _, listed := range response.Msg.GetMessages() {
		messages = append(messages, workspace.MessageDto{
			SenderName: listed.GetSenderName(), RecipientName: listed.GetRecipientName(),
			IsReport: listed.GetKind() == orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT,
			Body:     listed.GetBody(), SentAtUnixMilli: listed.GetSentAtUnixMilli(),
		})
	}
	return messages, nil
}

func (p *DaemonProxy) ClearRateLimitWarning(ctx context.Context, projectID string) error {
	_, err := p.messages.ClearRateLimitWarning(ctx, connect.NewRequest(&orchestratorv1.ClearRateLimitWarningRequest{Project: projectID}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) StreamOutput(ctx context.Context, agentID string, onOutput func([]byte)) error {
	stream, err := p.agents.StreamOutput(ctx, connect.NewRequest(&agentv1.StreamOutputRequest{AgentId: agentID}))
	if err != nil {
		return rpcerror.FromClient(err)
	}
	defer func() { _ = stream.Close() }()
	for stream.Receive() {
		onOutput(stream.Msg().GetData())
	}
	if ctx.Err() != nil {
		return nil
	}
	return rpcerror.FromClient(stream.Err())
}

func (p *DaemonProxy) SendInput(ctx context.Context, agentID string, data []byte) error {
	_, err := p.agents.SendInput(ctx, connect.NewRequest(&agentv1.SendInputRequest{AgentId: agentID, Data: data}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) ResizeAgent(ctx context.Context, agentID string, columns, rows int) error {
	_, err := p.agents.ResizeAgent(ctx, connect.NewRequest(&agentv1.ResizeAgentRequest{
		AgentId: agentID, Size: &agentv1.TerminalSize{Columns: uint32(columns), Rows: uint32(rows)},
	}))
	return rpcerror.FromClient(err)
}

// ChangeCounts asks for each worktree's Diff Summary one after another under one deadline. A worktree that cannot be
// diffed is left out; only a lost Daemon fails the call.
func (p *DaemonProxy) ChangeCounts(ctx context.Context, worktreeIDs []string) (map[string]workspace.ChangeCountsVo, error) {
	ctx, cancel := context.WithTimeout(ctx, diffTimeout)
	defer cancel()
	counts := make(map[string]workspace.ChangeCountsVo, len(worktreeIDs))
	for _, worktreeID := range worktreeIDs {
		diff, err := p.worktrees.DiffWorktree(ctx, connect.NewRequest(&worktreev1.DiffWorktreeRequest{WorktreeId: worktreeID}))
		if err != nil {
			if translated := rpcerror.FromClient(err); errors.Is(translated, rpcerror.ErrUnreachable) {
				return nil, translated
			}
			continue
		}
		var total workspace.ChangeCountsVo
		for _, file := range diff.Msg.GetFiles() {
			total.Added += int(file.GetAddedLines())
			total.Removed += int(file.GetRemovedLines())
		}
		counts[worktreeID] = total
	}
	return counts, nil
}

// MergeWorktree merges a worktree into its base branch as one change and keeps the worktree. A conflict is an outcome,
// not an error: nothing was merged and the conflicting paths are listed.
func (p *DaemonProxy) MergeWorktree(ctx context.Context, worktreeID string) (workspace.MergeOutcomeDto, error) {
	response, err := p.worktrees.MergeWorktree(ctx, connect.NewRequest(&worktreev1.MergeWorktreeRequest{WorktreeId: worktreeID}))
	if err != nil {
		return workspace.MergeOutcomeDto{}, rpcerror.FromClient(err)
	}
	return workspace.MergeOutcomeDto{
		Merged:           response.Msg.GetOutcome() == worktreev1.MergeOutcome_MERGE_OUTCOME_MERGED,
		BaseBranch:       response.Msg.GetBaseBranch(),
		MergedCommit:     response.Msg.GetMergedCommit(),
		ConflictingPaths: response.Msg.GetConflictingPaths(),
	}, nil
}
