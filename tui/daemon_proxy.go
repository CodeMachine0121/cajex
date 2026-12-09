package tui

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"connectrpc.com/connect"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
)

// diffTimeout is the one deadline all worktree diffs of a ChangeCounts call share.
const diffTimeout = 2 * time.Second

var agentStatuses = map[agentv1.AgentStatus]AgentStatus{
	agentv1.AgentStatus_AGENT_STATUS_STARTING: AgentStatusStarting,
	agentv1.AgentStatus_AGENT_STATUS_RUNNING:  AgentStatusRunning,
	agentv1.AgentStatus_AGENT_STATUS_EXITED:   AgentStatusExited,
	agentv1.AgentStatus_AGENT_STATUS_QUEUED:   AgentStatusQueued,
	agentv1.AgentStatus_AGENT_STATUS_FROZEN:   AgentStatusFrozen,
}

// DaemonProxy is the Connect implementation of IDaemonProxy.
type DaemonProxy struct {
	projects  projectv1connect.ProjectServiceClient
	agents    agentv1connect.AgentServiceClient
	worktrees worktreev1connect.WorktreeServiceClient
	messages  orchestratorv1connect.MessageServiceClient
	changes   changev1connect.ChangeServiceClient
}

// NewDaemonProxy builds the proxy over one HTTP client (h2c over the Daemon's socket).
func NewDaemonProxy(httpClient connect.HTTPClient, baseURL string) *DaemonProxy {
	return &DaemonProxy{
		projects:  projectv1connect.NewProjectServiceClient(httpClient, baseURL),
		agents:    agentv1connect.NewAgentServiceClient(httpClient, baseURL),
		worktrees: worktreev1connect.NewWorktreeServiceClient(httpClient, baseURL),
		messages:  orchestratorv1connect.NewMessageServiceClient(httpClient, baseURL),
		changes:   changev1connect.NewChangeServiceClient(httpClient, baseURL),
	}
}

func (p *DaemonProxy) Snapshot(ctx context.Context, repositoryPath string) (WorkspaceSnapshotDto, error) {
	listedProjects, err := p.projects.ListProjects(ctx, connect.NewRequest(&projectv1.ListProjectsRequest{}))
	if err != nil {
		return WorkspaceSnapshotDto{}, p.translate(err)
	}
	listedAgents, err := p.agents.ListAgents(ctx, connect.NewRequest(&agentv1.ListAgentsRequest{}))
	if err != nil {
		return WorkspaceSnapshotDto{}, p.translate(err)
	}

	listedWarnings, err := p.messages.ListRateLimitWarnings(ctx, connect.NewRequest(&orchestratorv1.ListRateLimitWarningsRequest{}))
	if err != nil {
		return WorkspaceSnapshotDto{}, p.translate(err)
	}

	snapshot := WorkspaceSnapshotDto{RepositoryPath: repositoryPath, FrozenProjectIDs: listedAgents.Msg.GetFrozenProjectIds()}
	for _, warning := range listedWarnings.Msg.GetWarnings() {
		snapshot.Warnings = append(snapshot.Warnings, RateLimitWarningDto{ProjectID: warning.GetProjectId(), RefusedCount: int(warning.GetRefusedCount())})
	}
	for _, listed := range listedProjects.Msg.GetProjects() {
		snapshot.Projects = append(snapshot.Projects, ProjectDto{
			ProjectID: listed.GetProjectId(), Name: listed.GetName(), RootPath: listed.GetRootPath(), Open: listed.GetOpen(),
			CurrentBranch: listed.GetCurrentBranch(),
		})
	}
	for _, listed := range listedAgents.Msg.GetAgents() {
		agent := AgentDto{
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
		if translated := p.translate(err); errors.Is(translated, ErrDaemonUnreachable) {
			return WorkspaceSnapshotDto{}, translated
		}
		return snapshot, nil
	}
	for _, listed := range listedWorktrees.Msg.GetWorktrees() {
		snapshot.Worktrees = append(snapshot.Worktrees, WorktreeDto{WorktreeID: listed.GetWorktreeId(), Branch: listed.GetBranch(), CheckoutPath: listed.GetCheckoutPath(), OwnerName: listed.GetOwnerName(), BaseBranch: listed.GetBaseBranch()})
	}
	return snapshot, nil
}

func (p *DaemonProxy) RegisterProject(ctx context.Context, request RegisterProjectDto) error {
	message := &projectv1.RegisterProjectRequest{Path: request.Path}
	if request.Name != "" {
		message.Name = &request.Name
	}
	_, err := p.projects.RegisterProject(ctx, connect.NewRequest(message))
	return p.translate(err)
}

func (p *DaemonProxy) OpenProject(ctx context.Context, projectID string) error {
	_, err := p.projects.OpenProject(ctx, connect.NewRequest(&projectv1.OpenProjectRequest{Project: projectID}))
	return p.translate(err)
}

func (p *DaemonProxy) CloseProject(ctx context.Context, projectID string) error {
	_, err := p.projects.CloseProject(ctx, connect.NewRequest(&projectv1.CloseProjectRequest{Project: projectID}))
	return p.translate(err)
}

func (p *DaemonProxy) StartAgent(ctx context.Context, request StartAgentDto) error {
	_, err := p.agents.StartAgent(ctx, connect.NewRequest(&agentv1.StartAgentRequest{
		ProjectId: request.ProjectID, WorkingDirectory: request.WorkingDirectory, Command: request.Command, Args: request.Args,
	}))
	return p.translate(err)
}

func (p *DaemonProxy) StopAgent(ctx context.Context, agentID string) error {
	_, err := p.agents.StopAgent(ctx, connect.NewRequest(&agentv1.StopAgentRequest{AgentId: agentID}))
	return p.translate(err)
}

func (p *DaemonProxy) Freeze(ctx context.Context, projectID string) error {
	_, err := p.agents.FreezeProjects(ctx, connect.NewRequest(&agentv1.FreezeProjectsRequest{Project: projectID, All: projectID == ""}))
	return p.translate(err)
}

func (p *DaemonProxy) Thaw(ctx context.Context, projectID string) error {
	_, err := p.agents.ThawProjects(ctx, connect.NewRequest(&agentv1.ThawProjectsRequest{Project: projectID, All: projectID == ""}))
	return p.translate(err)
}

func (p *DaemonProxy) ListMessages(ctx context.Context, projectID string) ([]MessageDto, error) {
	response, err := p.messages.ListMessages(ctx, connect.NewRequest(&orchestratorv1.ListMessagesRequest{Project: projectID}))
	if err != nil {
		return nil, p.translate(err)
	}
	messages := make([]MessageDto, 0, len(response.Msg.GetMessages()))
	for _, listed := range response.Msg.GetMessages() {
		messages = append(messages, MessageDto{
			SenderName: listed.GetSenderName(), RecipientName: listed.GetRecipientName(),
			IsReport: listed.GetKind() == orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT,
			Body:     listed.GetBody(), SentAtUnixMilli: listed.GetSentAtUnixMilli(),
		})
	}
	return messages, nil
}

func (p *DaemonProxy) ClearRateLimitWarning(ctx context.Context, projectID string) error {
	_, err := p.messages.ClearRateLimitWarning(ctx, connect.NewRequest(&orchestratorv1.ClearRateLimitWarningRequest{Project: projectID}))
	return p.translate(err)
}

func (p *DaemonProxy) StreamOutput(ctx context.Context, agentID string, onOutput func([]byte)) error {
	stream, err := p.agents.StreamOutput(ctx, connect.NewRequest(&agentv1.StreamOutputRequest{AgentId: agentID}))
	if err != nil {
		return p.translate(err)
	}
	defer func() { _ = stream.Close() }()
	for stream.Receive() {
		onOutput(stream.Msg().GetData())
	}
	if ctx.Err() != nil {
		return nil
	}
	return p.translate(stream.Err())
}

func (p *DaemonProxy) SendInput(ctx context.Context, agentID string, data []byte) error {
	_, err := p.agents.SendInput(ctx, connect.NewRequest(&agentv1.SendInputRequest{AgentId: agentID, Data: data}))
	return p.translate(err)
}

func (p *DaemonProxy) ResizeAgent(ctx context.Context, agentID string, columns, rows int) error {
	_, err := p.agents.ResizeAgent(ctx, connect.NewRequest(&agentv1.ResizeAgentRequest{
		AgentId: agentID, Size: &agentv1.TerminalSize{Columns: uint32(columns), Rows: uint32(rows)},
	}))
	return p.translate(err)
}

// ChangeCounts asks for each worktree's Diff Summary one after another under one deadline. A worktree that cannot be
// diffed is left out; only a lost Daemon fails the call.
func (p *DaemonProxy) ChangeCounts(ctx context.Context, worktreeIDs []string) (map[string]ChangeCountsVo, error) {
	ctx, cancel := context.WithTimeout(ctx, diffTimeout)
	defer cancel()
	counts := make(map[string]ChangeCountsVo, len(worktreeIDs))
	for _, worktreeID := range worktreeIDs {
		diff, err := p.worktrees.DiffWorktree(ctx, connect.NewRequest(&worktreev1.DiffWorktreeRequest{WorktreeId: worktreeID}))
		if err != nil {
			if translated := p.translate(err); errors.Is(translated, ErrDaemonUnreachable) {
				return nil, translated
			}
			continue
		}
		var total ChangeCountsVo
		for _, file := range diff.Msg.GetFiles() {
			total.Added += int(file.GetAddedLines())
			total.Removed += int(file.GetRemovedLines())
		}
		counts[worktreeID] = total
	}
	return counts, nil
}

// translate turns a transport error into a domain-recognisable one (see translateTransportError).
func (p *DaemonProxy) translate(err error) error {
	return translateTransportError(err)
}

// translateTransportError turns a transport error into a domain-recognisable one: a lost Daemon becomes
// ErrDaemonUnreachable, a refusal keeps only the Daemon's reason.
func translateTransportError(err error) error {
	if err == nil {
		return nil
	}
	if connect.CodeOf(err) == connect.CodeUnavailable || errors.As(err, new(*net.OpError)) {
		return fmt.Errorf("%w: %v", ErrDaemonUnreachable, err)
	}
	var refused *connect.Error
	if errors.As(err, &refused) {
		return errors.New(refused.Message())
	}
	return err
}
