package orchestrator

import (
	"context"
	"errors"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// LookUseCase shows an agent how another agent of its project is doing.
type LookUseCase struct {
	agents   IAgentRunner
	messages IMessageRepository
	inboxes  *AgentWakeUseCase
	reach    *authorization.ReachUseCase
}

// NewLookUseCase creates the use case; reach tells whose output the one that looks may see.
func NewLookUseCase(agents IAgentRunner, messages IMessageRepository, inboxes *AgentWakeUseCase, reach *authorization.ReachUseCase) *LookUseCase {
	return &LookUseCase{agents: agents, messages: messages, inboxes: inboxes, reach: reach}
}

// Look shows an agent of the caller's project: its Task, state, newest Result Report and how long it has been quiet,
// and its newest output when it is in the caller's Agent Subtree. An agent of another project reads as unknown.
func (u *LookUseCase) Look(ctx context.Context, claims AgentTokenClaimsVo, dto LookAtAgentDto) (AgentViewDto, error) {
	if dto.Lines != nil && (*dto.Lines < 1 || *dto.Lines > agent.RecentOutputLines) {
		return AgentViewDto{}, ErrLinesOutOfRange
	}
	look, err := u.agents.Look(ctx, dto.AgentID)
	if err != nil {
		return AgentViewDto{}, err
	}
	if look.Agent.ProjectID != claims.ProjectID {
		return AgentViewDto{}, ErrAgentNotFound
	}
	view := AgentViewDto{
		AgentID: look.Agent.ID, Name: look.Agent.Name, Status: string(look.Agent.Status), ExitReason: string(look.Agent.ExitReason),
		Task: look.Agent.Task, QuietFor: look.QuietFor, OutputState: OutputStateNotKept, Wake: u.inboxes.Outlook(look.Agent),
	}
	if look.Agent.ParentAgentID != "" {
		report, err := u.messages.FindLastBetween(ctx, claims.ProjectID, look.Agent.ID, look.Agent.ParentAgentID, MessageKindResultReport)
		switch {
		case err == nil:
			view.LastReport, view.LastReportAt = report.Body, report.CreatedAt
		case !errors.Is(err, ErrMessageNotFound):
			return AgentViewDto{}, err
		}
	}
	reach, err := u.reach.Reach(ctx, claims.ToCaller())
	if err != nil {
		return AgentViewDto{}, err
	}
	switch {
	case !reach.IncludesAgent(look.Agent.ID):
		view.OutputState = OutputStateWithheld
	case look.OutputKept:
		view.OutputState, view.Output = OutputStateShown, look.Output
		if dto.Lines != nil {
			view.Output = look.Output[max(len(look.Output)-*dto.Lines, 0):]
		}
	}
	return view, nil
}
