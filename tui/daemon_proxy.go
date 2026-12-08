package tui

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"

	"connectrpc.com/connect"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
)

var agentStatuses = map[agentv1.AgentStatus]AgentStatus{
	agentv1.AgentStatus_AGENT_STATUS_STARTING: AgentStatusStarting,
	agentv1.AgentStatus_AGENT_STATUS_RUNNING:  AgentStatusRunning,
	agentv1.AgentStatus_AGENT_STATUS_EXITED:   AgentStatusExited,
}

// DaemonProxy is the Connect implementation of IDaemonProxy.
type DaemonProxy struct {
	projects  projectv1connect.ProjectServiceClient
	agents    agentv1connect.AgentServiceClient
	worktrees worktreev1connect.WorktreeServiceClient
}

// NewDaemonProxy builds the proxy over one HTTP client (h2c over the Daemon's socket).
func NewDaemonProxy(httpClient connect.HTTPClient, baseURL string) *DaemonProxy {
	return &DaemonProxy{
		projects:  projectv1connect.NewProjectServiceClient(httpClient, baseURL),
		agents:    agentv1connect.NewAgentServiceClient(httpClient, baseURL),
		worktrees: worktreev1connect.NewWorktreeServiceClient(httpClient, baseURL),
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

	snapshot := WorkspaceSnapshotDto{}
	for _, listed := range listedProjects.Msg.GetProjects() {
		snapshot.Projects = append(snapshot.Projects, ProjectDto{
			ProjectID: listed.GetProjectId(), Name: listed.GetName(), RootPath: listed.GetRootPath(), Open: listed.GetOpen(),
		})
	}
	for _, listed := range listedAgents.Msg.GetAgents() {
		agent := AgentDto{
			AgentID: listed.GetAgentId(), ProjectID: listed.GetProjectId(), Name: listed.GetName(),
			Status: agentStatuses[listed.GetStatus()], CreatedAtUnixMilli: listed.GetCreatedAtUnixMilli(),
		}
		if listed.ExitCode != nil {
			code := int(listed.GetExitCode())
			agent.ExitCode = &code
		}
		snapshot.Agents = append(snapshot.Agents, agent)
	}
	sort.SliceStable(snapshot.Agents, func(i, j int) bool {
		if snapshot.Agents[i].CreatedAtUnixMilli != snapshot.Agents[j].CreatedAtUnixMilli {
			return snapshot.Agents[i].CreatedAtUnixMilli < snapshot.Agents[j].CreatedAtUnixMilli
		}
		return snapshot.Agents[i].AgentID < snapshot.Agents[j].AgentID
	})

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
		snapshot.Worktrees = append(snapshot.Worktrees, WorktreeDto{WorktreeID: listed.GetWorktreeId(), Branch: listed.GetBranch()})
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

// translate turns a transport error into a domain-recognisable one: a lost Daemon becomes ErrDaemonUnreachable,
// a refusal keeps only the Daemon's reason.
func (p *DaemonProxy) translate(err error) error {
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
