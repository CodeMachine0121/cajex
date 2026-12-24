package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// OrchestratorUseCase is what agents can do for their team. Every method takes the claims of a verified Agent
// Token: the project is never taken from anywhere else.
type OrchestratorUseCase struct {
	key       AgentTokenKeyDomain
	projects  IProjectReader
	worktrees IWorktreeProvisioner
	counter   IWorktreeChangeCounter
	agents    IAgentRunner
	sessions  IProgramSessionRecorder
	messages  IMessageRepository
	inboxes   *AgentWakeUseCase
	links     IAgentWorktreeRepository
	chooser   IAgentProgramChooser
	reports   IProgramReporter
	depth     SpawnDepthLimitDomain
	rate      *MessageRateDomain
	clock     func() time.Time
}

// NewOrchestratorUseCase creates the use case; limits are the guardrails it enforces and clock tells the current time.
func NewOrchestratorUseCase(key AgentTokenKeyDomain, projects IProjectReader, worktrees IWorktreeProvisioner, counter IWorktreeChangeCounter, agents IAgentRunner,
	sessions IProgramSessionRecorder, messages IMessageRepository, inboxes *AgentWakeUseCase, links IAgentWorktreeRepository, chooser IAgentProgramChooser, reports IProgramReporter, limits GuardrailLimitsVo, clock func() time.Time) *OrchestratorUseCase {
	return &OrchestratorUseCase{
		key: key, projects: projects, worktrees: worktrees, counter: counter, agents: agents, sessions: sessions,
		messages: messages, inboxes: inboxes, links: links, chooser: chooser, reports: reports,
		depth: NewSpawnDepthLimitDomain(limits.MaxSpawnDepth), rate: NewMessageRateDomain(limits.MessageRatePerMinute), clock: clock,
	}
}

// Authenticate returns the claims of an Agent Token that is valid, belongs to an agent that has not exited and, when
// the call comes from inside an agent's work, belongs to that agent; every other token is ErrAgentTokenInvalid.
func (u *OrchestratorUseCase) Authenticate(ctx context.Context, raw string, caller authorization.CallerVo) (AgentTokenClaimsVo, error) {
	claims, err := u.key.Verify(raw, u.clock())
	if err != nil {
		return AgentTokenClaimsVo{}, err
	}
	if caller.AgentID != "" && caller.AgentID != claims.AgentID {
		return AgentTokenClaimsVo{}, ErrAgentTokenInvalid
	}
	owner, err := u.agents.Get(ctx, claims.AgentID)
	if errors.Is(err, agent.ErrAgentNotFound) || (err == nil && (owner.Status == agent.AgentStatusExited || u.agents.HasProgramEnded(owner.ID))) {
		return AgentTokenClaimsVo{}, ErrAgentTokenInvalid
	}
	if err != nil {
		return AgentTokenClaimsVo{}, err
	}
	return claims, nil
}

// AgentOfToken is the agent an Agent Token acts for, under the rules of Authenticate.
func (u *OrchestratorUseCase) AgentOfToken(ctx context.Context, raw string, caller authorization.CallerVo) (string, error) {
	claims, err := u.Authenticate(ctx, raw, caller)
	return claims.AgentID, err
}

// WorktreeCutFor returns the agent a spawn cut the worktree for; found is false when no spawn cut it.
func (u *OrchestratorUseCase) WorktreeCutFor(ctx context.Context, worktreeID string) (authorization.CutWorktreeVo, bool, error) {
	if worktreeID == "" {
		// No worktree has an empty identifier, so no spawn cut it.
		return authorization.CutWorktreeVo{}, false, nil
	}
	link, err := u.links.FindCutByWorktreeID(ctx, worktreeID)
	if errors.Is(err, ErrAgentWorktreeNotFound) {
		return authorization.CutWorktreeVo{}, false, nil
	}
	if err != nil {
		return authorization.CutWorktreeVo{}, false, err
	}
	return link.ToCutWorktree(), true, nil
}

// SpawnAgent starts a Sub-agent in the caller's project, in the workspace the caller chose: a worktree cut for it, the
// worktree of another agent of the project, or the project folder. The Spawn Depth, the request and the choice of Agent
// Program, model and Permission Level (capped by the caller's own level) are checked before anything else, so a
// refusal creates nothing. The answer reminds of what may keep the Sub-agent from working. Nothing is left behind when any later step fails, and only a worktree this spawn cut is ever removed again.
func (u *OrchestratorUseCase) SpawnAgent(ctx context.Context, claims AgentTokenClaimsVo, dto SpawnAgentDto) (SpawnedAgentDto, error) {
	if err := u.depth.Check(claims.SpawnDepth); err != nil {
		return SpawnedAgentDto{}, err
	}
	plan, err := NewSpawnPlanDomain(dto, claims)
	if err != nil {
		return SpawnedAgentDto{}, err
	}
	caller, err := u.agents.Get(ctx, claims.AgentID)
	if err != nil {
		return SpawnedAgentDto{}, err
	}
	launch, err := u.chooser.Choose(plan.ProgramChoice(caller.PermissionLevel))
	if err != nil {
		return SpawnedAgentDto{}, err
	}
	owner, err := u.projects.Get(ctx, claims.ProjectID)
	if err != nil {
		return SpawnedAgentDto{}, err
	}
	if !owner.IsOpen {
		return SpawnedAgentDto{}, ErrProjectNotOpen
	}
	if u.agents.IsProjectFrozen(owner.ProjectID) {
		return SpawnedAgentDto{}, agent.ErrProjectFrozen
	}

	// place stays empty for the project folder; cut is true only for a worktree made by this spawn.
	place, cut := worktree.WorktreeDto{}, false
	directory := owner.RootPath
	switch plan.Workspace() {
	case AgentWorkspaceNewWorktree:
		callerWorktree, inWorktree, err := u.worktreeOf(ctx, caller)
		// A caller whose own worktree is gone works in no worktree: it names a place or is refused by Locate.
		if err != nil && !errors.Is(err, ErrSharedWorktreeGone) {
			return SpawnedAgentDto{}, err
		}
		requested := plan.Place()
		if requested == "" && inWorktree {
			// A worktree lies outside the Project Folder: the caller works in its repository.
			requested = callerWorktree.RepositoryPlace
		}
		located, err := u.projects.Locate(ctx, project.LocatePlaceDto{ProjectID: owner.ProjectID, Place: requested, From: caller.WorkingDirectory})
		if err != nil {
			return SpawnedAgentDto{}, err
		}
		// The caller's branch is a base only in its own repository.
		callerBranch := ""
		if inWorktree && filepath.Clean(callerWorktree.RepositoryPath) == filepath.Clean(located.RepositoryFolder) {
			callerBranch = callerWorktree.Branch
		}
		if place, err = u.worktrees.Create(ctx, plan.WorktreeRequest(located, callerBranch)); err != nil {
			return SpawnedAgentDto{}, err
		}
		cut = true
		directory = filepath.Join(place.CheckoutPath, located.SubFolder)
	case AgentWorkspaceSharedWorktree:
		target, err := u.agents.Get(ctx, plan.ShareWithAgentID())
		if err != nil {
			return SpawnedAgentDto{}, err
		}
		if target.ProjectID != claims.ProjectID {
			return SpawnedAgentDto{}, ErrAgentNotFound
		}
		shared, found, err := u.worktreeOf(ctx, target)
		if err != nil {
			return SpawnedAgentDto{}, err
		}
		if !found {
			// A spawned agent works in the project folder or in a worktree; elsewhere, its worktree was removed
			// (and its link with it). An agent the Developer started may work in any folder.
			if target.ParentAgentID != "" && filepath.Clean(target.WorkingDirectory) != filepath.Clean(owner.RootPath) {
				return SpawnedAgentDto{}, ErrSharedWorktreeGone
			}
			return SpawnedAgentDto{}, ErrNoWorktreeToShare
		}
		place = shared
		directory = place.CheckoutPath
	}

	// From here a caller that goes away must not leave a half-spawned agent behind.
	cleanup := context.WithoutCancel(ctx)
	removeCut := func() error {
		if !cut {
			return nil
		}
		return u.worktrees.Remove(cleanup, worktree.RemoveWorktreeDto{WorktreeID: place.WorktreeID, Force: true})
	}
	started, err := u.agents.Start(ctx, plan.AgentRequest(directory, launch))
	if err != nil {
		return SpawnedAgentDto{}, errors.Join(err, removeCut())
	}
	if place.WorktreeID == "" {
		return SpawnedAgentDto{TeamAgentDto: NewTeamMemberDomain(started, nil, u.inboxes.Outlook(started)).ToDto(), Reminders: u.reports.Reminders(ctx, launch.Kind, launch.Model)}, nil
	}
	link := &AgentWorktree{
		AgentID: started.ID, ProjectID: claims.ProjectID, WorktreeID: place.WorktreeID,
		Branch: place.Branch, BaseBranch: place.BaseBranch, CheckoutPath: place.CheckoutPath, Cut: cut, CreatedAt: u.clock(),
	}
	if err := u.links.Create(cleanup, link); err != nil {
		_, stopErr := u.agents.Stop(cleanup, started.ID)
		return SpawnedAgentDto{}, errors.Join(err, stopErr, removeCut())
	}
	spawned := NewTeamMemberDomain(started, link, u.inboxes.Outlook(started)).ToDto()
	spawned.Repository = place.RepositoryPlace
	return SpawnedAgentDto{TeamAgentDto: spawned, Reminders: u.reports.Reminders(ctx, launch.Kind, launch.Model)}, nil
}

// worktreeOf finds the worktree an agent of the Project works in: the one it was spawned into (or given to share),
// else, for an agent the Developer started, the one whose folder it starts in. found is false when it works in none.
// A linked worktree that is gone is ErrSharedWorktreeGone: it must not be handed out as a place to start in.
func (u *OrchestratorUseCase) worktreeOf(ctx context.Context, member agent.AgentDto) (worktree.WorktreeDto, bool, error) {
	link, err := u.links.FindByAgentID(ctx, member.ID)
	switch {
	case err == nil:
		linked, err := u.worktrees.Get(ctx, link.WorktreeID)
		if errors.Is(err, worktree.ErrWorktreeNotFound) {
			return worktree.WorktreeDto{}, false, ErrSharedWorktreeGone
		}
		return linked, err == nil, err
	case !errors.Is(err, ErrAgentWorktreeNotFound):
		return worktree.WorktreeDto{}, false, err
	}
	worktrees, err := u.worktrees.ListByProject(ctx, member.ProjectID)
	if err != nil {
		return worktree.WorktreeDto{}, false, err
	}
	index := slices.IndexFunc(worktrees, func(candidate worktree.WorktreeDto) bool {
		return candidate.CheckoutPath != "" && filepath.Clean(candidate.CheckoutPath) == filepath.Clean(member.WorkingDirectory)
	})
	if index < 0 {
		return worktree.WorktreeDto{}, false, nil
	}
	return worktrees[index], true, nil
}

// WorktreeRemoved forgets which agents worked in a worktree that is gone (worktree.IWorktreeRemovalListener). The
// worktree is already gone, so a failure is only logged: a stale link is still checked whenever it is used.
func (u *OrchestratorUseCase) WorktreeRemoved(ctx context.Context, worktreeID string) {
	if err := u.links.DeleteByWorktreeID(ctx, worktreeID); err != nil {
		slog.Error("forget the agents of a removed worktree", "worktree", worktreeID, "error", err)
	}
}

// ProjectUnregistered forgets the messages, agent-to-worktree links and rate-limit state of a Project that has just
// been forgotten (project.IProjectUnregisterListener). Failures are only logged.
func (u *OrchestratorUseCase) ProjectUnregistered(ctx context.Context, projectID string) {
	if err := u.messages.DeleteByProject(ctx, projectID); err != nil {
		slog.Error("forget the messages of an unregistered project", "project", projectID, "error", err)
	}
	if err := u.links.DeleteByProject(ctx, projectID); err != nil {
		slog.Error("forget the agent worktree links of an unregistered project", "project", projectID, "error", err)
	}
	u.rate.Clear(projectID)
}

// ListAgents shows the agents of the caller's project, oldest first, each with the Project Repository it works in: its
// worktree's, else the one holding its folder, else none.
func (u *OrchestratorUseCase) ListAgents(ctx context.Context, claims AgentTokenClaimsVo) ([]TeamAgentDto, error) {
	members, err := u.agents.List(ctx, claims.ProjectID)
	if err != nil {
		return nil, err
	}
	links, err := u.links.ListByProject(ctx, claims.ProjectID)
	if err != nil {
		return nil, err
	}
	worktrees, err := u.worktrees.ListByProject(ctx, claims.ProjectID)
	if err != nil {
		return nil, err
	}
	linksByAgent := make(map[string]*AgentWorktree, len(links))
	for index := range links {
		linksByAgent[links[index].AgentID] = &links[index]
	}
	team := make([]TeamAgentDto, 0, len(members))
	// outside holds the folders, and outsideAt the team positions, of the agents working outside every worktree.
	outside, outsideAt := []string{}, []int{}
	for _, member := range members {
		dto := NewTeamMemberDomain(member, linksByAgent[member.ID], u.inboxes.Outlook(member)).ToDto()
		index := slices.IndexFunc(worktrees, func(candidate worktree.WorktreeDto) bool {
			return candidate.WorktreeID == dto.WorktreeID ||
				(dto.WorktreeID == "" && filepath.Clean(candidate.CheckoutPath) == filepath.Clean(member.WorkingDirectory))
		})
		if index >= 0 {
			dto.Repository = worktrees[index].RepositoryPlace
		} else {
			outside, outsideAt = append(outside, member.WorkingDirectory), append(outsideAt, len(team))
		}
		team = append(team, dto)
	}
	if len(outside) == 0 {
		return team, nil
	}
	// The repositories are searched once for every agent outside a worktree; a search that fails shows no repository.
	places, err := u.projects.RepositoryPlaces(ctx, claims.ProjectID, outside)
	if err != nil {
		slog.Warn("find the repositories of the team", "project", claims.ProjectID, "error", err)
	}
	for position, index := range outsideAt {
		team[index].Repository = places[outside[position]]
	}
	return team, nil
}

// SendMessage puts a Request, a Note or a Reply in the Inbox of another agent of the caller's project, which wakes the
// recipient when it is due. An agent of another project reads as unknown. A Request from the Parent Agent is work given.
func (u *OrchestratorUseCase) SendMessage(ctx context.Context, claims AgentTokenClaimsVo, dto SendMessageDto) (SentMessageDto, error) {
	kind := MessageKindRequest
	switch dto.Kind {
	case "", sentAsRequest:
	case sentAsNote:
		kind = MessageKindNote
	default:
		return SentMessageDto{}, ErrMessageKindUnknown
	}
	if dto.ReplyToMessageID != "" && dto.Kind != "" {
		return SentMessageDto{}, ErrReplyAddress
	}
	sender, err := u.agents.Get(ctx, claims.AgentID)
	if err != nil {
		return SentMessageDto{}, err
	}
	message, err := NewMessageDomain(claims.ProjectID, sender, dto.TargetAgentID, kind, dto.Body, u.clock())
	if err != nil {
		return SentMessageDto{}, err
	}
	target, err := u.agents.Get(ctx, dto.TargetAgentID)
	if err != nil {
		return SentMessageDto{}, err
	}
	if target.ProjectID != claims.ProjectID {
		return SentMessageDto{}, ErrAgentNotFound
	}
	if dto.ReplyToMessageID != "" {
		answered, err := u.messages.FindByID(ctx, dto.ReplyToMessageID)
		if errors.Is(err, ErrMessageNotFound) {
			// A message that does not exist was received by nobody.
			answered, err = &Message{}, nil
		}
		if err != nil {
			return SentMessageDto{}, err
		}
		if message, err = message.Answering(*answered); err != nil {
			return SentMessageDto{}, err
		}
	}
	sentAt := u.clock()
	if !u.rate.Allow(claims.ProjectID, sentAt) {
		return SentMessageDto{}, ErrMessageRateLimit.WithDetail(fmt.Sprintf("%d per minute in this project, stop sending messages and wait for the developer", u.rate.Limit()))
	}
	if err := u.inboxes.Deliver(ctx, message); err != nil {
		// A message that was not delivered must not use up the project's allowance.
		u.rate.Withdraw(claims.ProjectID, sentAt)
		return SentMessageDto{}, err
	}
	if message.AsksForWork() && target.ParentAgentID == sender.ID {
		u.agents.WorkGiven(target.ID)
	}
	sent := SentMessageDto{MessageID: message.ID()}
	switch {
	case target.Status == agent.AgentStatusExited || u.agents.HasProgramEnded(target.ID):
		sent.Notice = target.Name + " has ended and will not answer"
	case u.inboxes.Outlook(target) == agentprogram.WakeOutlookNotWoken:
		sent.Notice = target.Name + " is not woken by itself; it sees the message when it reads its inbox"
	}
	return sent, nil
}

// ReportResult tells the caller's Parent Agent that the work is done, with the change counts of the caller's worktree:
// zero for an agent in the project folder, and the whole worktree's counts for agents sharing one. Counts that cannot
// be taken never stop the report: the parent is told why they are missing instead.
func (u *OrchestratorUseCase) ReportResult(ctx context.Context, claims AgentTokenClaimsVo, summary string) (ReportResultDto, error) {
	resultSummary, err := NewResultSummaryVo(summary)
	if err != nil {
		return ReportResultDto{}, err
	}
	caller, err := u.agents.Get(ctx, claims.AgentID)
	if err != nil {
		return ReportResultDto{}, err
	}
	if caller.ParentAgentID == "" {
		return ReportResultDto{}, ErrNoParent
	}
	stats := worktree.DiffStatsDto{}
	var countFailure error
	link, err := u.links.FindByAgentID(ctx, claims.AgentID)
	switch {
	case err == nil:
		stats, countFailure = u.counter.DiffStats(ctx, link.WorktreeID)
		// A worktree removed or forgotten meanwhile (for instance by another agent sharing it) has nothing to count.
		if errors.Is(countFailure, worktree.ErrWorktreeNotFound) {
			countFailure = nil
		}
		if countFailure != nil {
			stats = worktree.DiffStatsDto{}
		}
	case errors.Is(err, ErrAgentWorktreeNotFound):
		link = nil
	default:
		return ReportResultDto{}, err
	}
	report := NewResultReportDomain(caller, link, stats, countFailure, resultSummary)
	message, err := NewMessageDomain(claims.ProjectID, caller, caller.ParentAgentID, MessageKindResultReport, report.Body(), u.clock())
	if err != nil {
		return ReportResultDto{}, err
	}
	if err := u.inboxes.Deliver(ctx, message); err != nil {
		return ReportResultDto{}, err
	}
	return ReportResultDto{MessageID: message.ID(), ParentAgentID: caller.ParentAgentID, Stats: stats}, nil
}

// ReportProgramSession records the Program Session reported for the caller's own agent; an agent can only report its
// own conversation, because AgentID comes solely from the verified Agent Token claims.
func (u *OrchestratorUseCase) ReportProgramSession(ctx context.Context, claims AgentTokenClaimsVo, dto ProgramSessionReportDto) (bool, error) {
	return u.sessions.RecordProgramSession(ctx, agent.ProgramSessionReportDto{
		AgentID:          claims.AgentID,
		ProgramSessionID: dto.ProgramSessionID,
		Seq:              dto.Seq,
		Origin:           dto.Origin,
	})
}

// ListProjectMessages shows the Developer a project's newest limit messages oldest first, with the names of their
// recipients and the project's rate-limit warning. Reading never marks a message read.
func (u *OrchestratorUseCase) ListProjectMessages(ctx context.Context, reference string, limit int) (ProjectMessagesDto, error) {
	project, err := u.projects.Get(ctx, reference)
	if err != nil {
		return ProjectMessagesDto{}, err
	}
	records, err := u.messages.ListByProject(ctx, project.ProjectID, limit)
	if err != nil {
		return ProjectMessagesDto{}, err
	}
	members, err := u.agents.List(ctx, project.ProjectID)
	if err != nil {
		return ProjectMessagesDto{}, err
	}
	names := make(map[string]string, len(members))
	for _, member := range members {
		names[member.ID] = member.Name
	}
	result := ProjectMessagesDto{ProjectID: project.ProjectID, Messages: make([]ProjectMessageDto, 0, len(records))}
	for _, record := range records {
		result.Messages = append(result.Messages, record.ToProjectMessageDto(names[record.RecipientAgentID]))
	}
	if warning, flagged := u.rate.Warning(project.ProjectID); flagged {
		result.Warning = &warning
	}
	return result, nil
}

// RateLimitWarnings lists the projects whose agents hit the message rate limit.
func (u *OrchestratorUseCase) RateLimitWarnings() []RateLimitWarningDto {
	return u.rate.Warnings()
}

// ClearRateLimitWarning removes a project's warning; clearing a project without one is fine.
func (u *OrchestratorUseCase) ClearRateLimitWarning(ctx context.Context, reference string) error {
	project, err := u.projects.Get(ctx, reference)
	if err != nil {
		return err
	}
	u.rate.Clear(project.ProjectID)
	return nil
}
