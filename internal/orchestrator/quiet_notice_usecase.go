package orchestrator

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

// QuietNoticeUseCase tells Parent Agents about Sub-agents that owe a Result Report and went quiet or ended.
type QuietNoticeUseCase struct {
	agents    IAgentRunner
	messages  IMessageRepository
	inboxes   *AgentWakeUseCase
	quietTime time.Duration
	clock     func() time.Time
}

// NewQuietNoticeUseCase creates the use case; quietTime is how long an agent may be quiet before its Parent Agent is
// told, 0 for no notice at all.
func NewQuietNoticeUseCase(agents IAgentRunner, messages IMessageRepository, inboxes *AgentWakeUseCase, quietTime time.Duration, clock func() time.Time) *QuietNoticeUseCase {
	return &QuietNoticeUseCase{agents: agents, messages: messages, inboxes: inboxes, quietTime: quietTime, clock: clock}
}

// GiveDueNotices sends one Quiet Notice for every quiet spell that has just lasted the Quiet Time. A notice that could
// not be sent is tried again the next time.
func (u *QuietNoticeUseCase) GiveDueNotices(ctx context.Context) error {
	if u.quietTime <= 0 {
		return nil
	}
	var failures []error
	for _, quiet := range u.agents.QuietSubAgents(u.quietTime) {
		err := u.give(ctx, quiet.Agent, quiet.WorkGivenAt, func(notice QuietNoticeDomain) string { return notice.QuietBody(quiet.QuietFor) })
		if err != nil {
			failures = append(failures, err)
			continue
		}
		u.agents.SettleQuietSpell(quiet.Agent.ID, quiet.Since)
	}
	return errors.Join(failures...)
}

// AgentEnded tells the Parent Agent about a Sub-agent that ended by itself (agent.IAgentEndListener). A failure is only
// logged: the agent has ended all the same.
func (u *QuietNoticeUseCase) AgentEnded(ctx context.Context, ended agent.EndedAgentDto) {
	if u.quietTime <= 0 || ended.Agent.ParentAgentID == "" {
		return
	}
	if err := u.give(ctx, ended.Agent, ended.WorkGivenAt, QuietNoticeDomain.EndedBody); err != nil {
		slog.Error("tell a parent agent that its sub-agent ended", "agent", ended.Agent.ID, "error", err)
	}
}

// give puts the notice in the Parent Agent's Inbox, unless the parent has ended or the Sub-agent owes no Result Report.
func (u *QuietNoticeUseCase) give(ctx context.Context, about agent.AgentDto, workGivenAt time.Time, bodyOf func(QuietNoticeDomain) string) error {
	parent, err := u.agents.Get(ctx, about.ParentAgentID)
	if errors.Is(err, agent.ErrAgentNotFound) || (err == nil && (parent.Status == agent.AgentStatusExited || u.agents.HasProgramEnded(parent.ID))) {
		return nil
	}
	if err != nil {
		return err
	}
	reportedAt := time.Time{}
	report, err := u.messages.FindLastBetween(ctx, about.ProjectID, about.ID, parent.ID, MessageKindResultReport)
	if err != nil && !errors.Is(err, ErrMessageNotFound) {
		return err
	}
	if err == nil {
		reportedAt = report.CreatedAt
	}
	// What was sent before the Daemon started again is remembered only by the store.
	sent, err := u.messages.FindLastBetween(ctx, about.ProjectID, parent.ID, about.ID, MessageKindRequest)
	if err != nil && !errors.Is(err, ErrMessageNotFound) {
		return err
	}
	if err == nil && sent.CreatedAt.After(workGivenAt) {
		workGivenAt = sent.CreatedAt
	}
	look, err := u.agents.Look(ctx, about.ID)
	if err != nil {
		return err
	}
	notice := NewQuietNoticeDomain(look, reportedAt, workGivenAt)
	if !notice.OwesReport() {
		return nil
	}
	message, err := NewMessageDomain(about.ProjectID, about, parent.ID, MessageKindQuietNotice, bodyOf(notice), u.clock())
	if err != nil {
		return err
	}
	return u.inboxes.Deliver(ctx, message)
}
