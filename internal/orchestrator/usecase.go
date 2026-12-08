package orchestrator

import (
	"context"
	"errors"
	"time"

	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// OrchestratorUseCase is what agents can do for their team. Every method takes the claims of a verified Agent
// Token: the project is never taken from anywhere else.
type OrchestratorUseCase struct {
	key       AgentTokenKeyDomain
	projects  IProjectReader
	worktrees IWorktreeManager
	agents    IAgentRunner
	messages  IMessageRepository
	links     IAgentWorktreeRepository
	settings  SpawnSettingsDomain
	clock     func() time.Time
}

// NewOrchestratorUseCase creates the use case; clock tells the current time.
func NewOrchestratorUseCase(key AgentTokenKeyDomain, projects IProjectReader, worktrees IWorktreeManager, agents IAgentRunner,
	messages IMessageRepository, links IAgentWorktreeRepository, settings SpawnSettingsDomain, clock func() time.Time) *OrchestratorUseCase {
	return &OrchestratorUseCase{
		key: key, projects: projects, worktrees: worktrees, agents: agents,
		messages: messages, links: links, settings: settings, clock: clock,
	}
}

// Authenticate returns the claims of a valid Agent Token, or ErrAgentTokenInvalid.
func (u *OrchestratorUseCase) Authenticate(raw string) (AgentTokenClaimsVo, error) {
	return u.key.Verify(raw, u.clock())
}

// SpawnAgent cuts a worktree in the caller's project and starts a Sub-agent in it. Nothing is left behind when
// any step fails.
func (u *OrchestratorUseCase) SpawnAgent(ctx context.Context, claims AgentTokenClaimsVo, dto SpawnAgentDto) (TeamAgentDto, error) {
	plan, err := NewSpawnPlanDomain(dto, claims)
	if err != nil {
		return TeamAgentDto{}, err
	}
	project, err := u.projects.Get(ctx, claims.ProjectID)
	if err != nil {
		return TeamAgentDto{}, err
	}
	if !project.IsOpen {
		return TeamAgentDto{}, ErrProjectNotOpen
	}
	callerBranch := ""
	callerLink, err := u.links.FindByAgentID(ctx, claims.AgentID)
	switch {
	case err == nil:
		callerBranch = callerLink.Branch
	case !errors.Is(err, ErrAgentWorktreeNotFound):
		return TeamAgentDto{}, err
	}

	created, err := u.worktrees.Create(ctx, plan.WorktreeRequest(project.RootPath, callerBranch))
	if err != nil {
		return TeamAgentDto{}, err
	}
	// From here a caller that goes away must not leave a half-spawned agent behind.
	cleanup := context.WithoutCancel(ctx)
	started, err := u.agents.Start(ctx, plan.AgentRequest(u.settings, created.CheckoutPath))
	if err != nil {
		removeErr := u.worktrees.Remove(cleanup, worktree.RemoveWorktreeDto{WorktreeID: created.WorktreeID, Force: true})
		return TeamAgentDto{}, errors.Join(err, removeErr)
	}
	link := &AgentWorktree{
		AgentID: started.ID, ProjectID: claims.ProjectID, WorktreeID: created.WorktreeID,
		Branch: created.Branch, BaseBranch: created.BaseBranch, CheckoutPath: created.CheckoutPath, CreatedAt: u.clock(),
	}
	if err := u.links.Create(cleanup, link); err != nil {
		_, stopErr := u.agents.Stop(cleanup, started.ID)
		removeErr := u.worktrees.Remove(cleanup, worktree.RemoveWorktreeDto{WorktreeID: created.WorktreeID, Force: true})
		return TeamAgentDto{}, errors.Join(err, stopErr, removeErr)
	}
	return NewTeamMemberDomain(started, link).ToDto(), nil
}

// ListAgents shows the agents of the caller's project, oldest first.
func (u *OrchestratorUseCase) ListAgents(ctx context.Context, claims AgentTokenClaimsVo) ([]TeamAgentDto, error) {
	members, err := u.agents.List(ctx, claims.ProjectID)
	if err != nil {
		return nil, err
	}
	links, err := u.links.ListByProject(ctx, claims.ProjectID)
	if err != nil {
		return nil, err
	}
	linksByAgent := make(map[string]*AgentWorktree, len(links))
	for index := range links {
		linksByAgent[links[index].AgentID] = &links[index]
	}
	team := make([]TeamAgentDto, 0, len(members))
	for _, member := range members {
		team = append(team, NewTeamMemberDomain(member, linksByAgent[member.ID]).ToDto())
	}
	return team, nil
}

// SendMessage puts a message in the Inbox of another agent of the caller's project and returns its identifier.
// An agent of another project reads as unknown.
func (u *OrchestratorUseCase) SendMessage(ctx context.Context, claims AgentTokenClaimsVo, targetAgentID, body string) (string, error) {
	sender, err := u.agents.Get(ctx, claims.AgentID)
	if err != nil {
		return "", err
	}
	message, err := NewMessageDomain(claims.ProjectID, sender, targetAgentID, MessageKindMessage, body, u.clock())
	if err != nil {
		return "", err
	}
	target, err := u.agents.Get(ctx, targetAgentID)
	if err != nil {
		return "", err
	}
	if target.ProjectID != claims.ProjectID {
		return "", ErrAgentNotFound
	}
	if err := u.messages.Create(ctx, message.ToEntity()); err != nil {
		return "", err
	}
	return message.ID(), nil
}

// ReadInbox hands out the caller's unread messages oldest first and marks them read.
func (u *OrchestratorUseCase) ReadInbox(ctx context.Context, claims AgentTokenClaimsVo) ([]InboxMessageDto, error) {
	records, err := u.messages.TakeUnread(ctx, claims.ProjectID, claims.AgentID, u.clock())
	if err != nil {
		return nil, err
	}
	messages := make([]InboxMessageDto, 0, len(records))
	for _, record := range records {
		messages = append(messages, record.ToDto())
	}
	return messages, nil
}

// ReportResult tells the caller's Parent Agent that the work is done, with the change counts of the caller's worktree.
func (u *OrchestratorUseCase) ReportResult(ctx context.Context, claims AgentTokenClaimsVo, summary string) (ReportResultDto, error) {
	caller, err := u.agents.Get(ctx, claims.AgentID)
	if err != nil {
		return ReportResultDto{}, err
	}
	if caller.ParentAgentID == "" {
		return ReportResultDto{}, ErrNoParent
	}
	stats := worktree.DiffStatsDto{}
	link, err := u.links.FindByAgentID(ctx, claims.AgentID)
	switch {
	case err == nil:
		if stats, err = u.worktrees.DiffStats(ctx, link.WorktreeID); err != nil {
			return ReportResultDto{}, err
		}
	case errors.Is(err, ErrAgentWorktreeNotFound):
		link = nil
	default:
		return ReportResultDto{}, err
	}
	report := NewResultReportDomain(caller, link, stats, summary)
	message, err := NewMessageDomain(claims.ProjectID, caller, caller.ParentAgentID, MessageKindResultReport, report.Body(), u.clock())
	if err != nil {
		return ReportResultDto{}, err
	}
	if err := u.messages.Create(ctx, message.ToEntity()); err != nil {
		return ReportResultDto{}, err
	}
	return ReportResultDto{MessageID: message.ID(), ParentAgentID: caller.ParentAgentID, Stats: stats}, nil
}
