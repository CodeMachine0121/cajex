package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

// WakeNudge is all a woken agent is told: what arrived is handed out, and marked read, when its turn begins.
const WakeNudge = "[cajex] Something arrived in your inbox. If it is not shown here, read it with cajex_read_inbox."

// agentWakeState is the wake state of one agent; its mutex is held from reading the store until the state has changed.
type agentWakeState struct {
	mutex   sync.Mutex
	current AgentWakeDomain
	// handOut is what the last call of a hook was given, until the next one: only that can still be refused.
	handOut handOutVo
}

// RememberHandedOut adds messages to what the present call of a hook was given.
func (s *agentWakeState) RememberHandedOut(messages []InboxMessageDto) {
	for _, message := range messages {
		s.handOut.messageIDs = append(s.handOut.messageIDs, message.MessageID)
	}
}

// handOutVo is one hand-out to a hook: the messages, and the agent as it was before.
type handOutVo struct {
	messageIDs []string
	before     AgentWakeDomain
}

// AgentWakeUseCase owns every Inbox: it puts Messages in, hands them out, and wakes the recipient when it is idle. What
// it knows about the agents lives in memory: no agent outlives the Daemon.
type AgentWakeUseCase struct {
	agents   IAgentRunner
	messages IMessageRepository
	waker    *agentWaker
	line     IWaitingLine
	settings AgentWakeSettingsVo
	clock    func() time.Time

	mutex  sync.Mutex
	states map[string]*agentWakeState
}

// NewAgentWakeUseCase creates the use case; proxies holds the way of waking of every Agent Program that has one.
func NewAgentWakeUseCase(agents IAgentRunner, messages IMessageRepository, programs IWakeOutlookReader, proxies map[agentprogram.AgentProgramKind]IAgentWakeProxy,
	line IWaitingLine, settings AgentWakeSettingsVo, clock func() time.Time,
) *AgentWakeUseCase {
	waking, stop := context.WithCancel(context.Background())
	return &AgentWakeUseCase{
		agents: agents, messages: messages, line: line, settings: settings, clock: clock, states: map[string]*agentWakeState{},
		waker: &agentWaker{agents: agents, programs: programs, proxies: maps.Clone(proxies), settings: settings, clock: clock, waking: waking, stop: stop},
	}
}

// Stop lets every waiting call go and gives up on the tries still being handed over.
func (u *AgentWakeUseCase) Stop() {
	u.waker.Stop()
	u.line.Close()
}

// wakeStateOf is the wake state of the agent, made on first use.
func (u *AgentWakeUseCase) wakeStateOf(agentID string) *agentWakeState {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	wakeState, found := u.states[agentID]
	if !found {
		wakeState = &agentWakeState{}
		u.states[agentID] = wakeState
	}
	return wakeState
}

// Deliver puts a Message in its recipient's Inbox, and wakes the recipient when the Message wakes and it is idle.
func (u *AgentWakeUseCase) Deliver(ctx context.Context, message MessageDomain) error {
	u.mutex.Lock()
	_, known := u.states[message.recipientID]
	u.mutex.Unlock()
	if !known {
		// An agent that has ended keeps its messages, but there is nothing to remember about waking it.
		if recipient, err := u.agents.Get(ctx, message.recipientID); err == nil && recipient.Status == agent.AgentStatusExited {
			return u.messages.Create(ctx, message.ToEntity())
		}
	}
	wakeState := u.wakeStateOf(message.recipientID)
	wakeState.mutex.Lock()
	defer wakeState.mutex.Unlock()
	if err := u.messages.Create(ctx, message.ToEntity()); err != nil {
		return err
	}
	if message.wakesRecipient {
		u.waker.Wake(ctx, message.recipientID, wakeState)
	}
	return nil
}

// HandOut returns what the agent is to see now, oldest first, and marks it read. A moment of a turn also tells whether
// the agent works, when it comes from inside the agent's own work. A hook call must come from the agent's own program; a
// paused agent is handed nothing. When the conversation refused what the hook was given last, exactly that is unread
// again.
func (u *AgentWakeUseCase) HandOut(ctx context.Context, claims AgentTokenClaimsVo, dto HandOutDto) ([]InboxMessageDto, error) {
	if !dto.Moment.IsKnown() {
		return nil, ErrTurnMomentUnknown
	}
	if dto.IsHookCall() {
		if err := u.agents.CheckHookOrigin(claims.AgentID, dto.Origin); err != nil {
			return nil, err
		}
	}
	if dto.Moment == TurnMomentHandOutRefused && !dto.Origin.FromAgentWork {
		return nil, nil
	}
	moment := dto.EffectiveMoment()
	wakeState := u.wakeStateOf(claims.AgentID)
	wakeState.mutex.Lock()
	defer wakeState.mutex.Unlock()
	if moment == TurnMomentNone {
		return u.takeUnreadLocked(ctx, claims)
	}
	last := wakeState.handOut
	wakeState.handOut = handOutVo{before: wakeState.current}
	switch moment {
	case TurnMomentHandOutRefused:
		if len(last.messageIDs) == 0 {
			return nil, nil
		}
		if err := u.messages.MarkUnread(ctx, claims.ProjectID, claims.AgentID, last.messageIDs); err != nil {
			wakeState.handOut = last
			return nil, err
		}
		refusing, err := u.agents.Get(ctx, claims.AgentID)
		if err != nil || !u.waker.CanBeWoken(refusing) {
			// Nobody tries again; what is unread is handed out at the next moment.
			wakeState.current = wakeState.current.AtRest()
			return nil, err
		}
		wakeState.current = wakeState.current.WithHandOutRefused(last.before, u.clock())
		return nil, nil
	case TurnMomentTurnBegan:
		wakeState.current = wakeState.current.WithTurnBegun(u.clock())
		messages, err := u.takeUnreadLocked(ctx, claims)
		wakeState.RememberHandedOut(messages)
		return messages, err
	case TurnMomentTurnEnded:
		wakeState.current = wakeState.current.WithTurnEnded()
		wakes, err := u.messages.HasUnreadWakingMessage(ctx, claims.ProjectID, claims.AgentID)
		if err != nil || !wakes {
			return nil, err
		}
		messages, err := u.takeUnreadLocked(ctx, claims)
		wakeState.RememberHandedOut(messages)
		if len(messages) > 0 {
			wakeState.current = wakeState.current.WithTurnBegun(u.clock())
		}
		return messages, err
	case TurnMomentSessionStarted:
		started, err := u.agents.Get(ctx, claims.AgentID)
		if err != nil {
			return nil, err
		}
		running, err := u.agents.RunningProgram(claims.AgentID)
		if err != nil {
			return nil, err
		}
		if started.Task != "" && !running.Resumed {
			// Its Task is its first turn.
			return nil, nil
		}
	}
	return nil, u.recordRestLocked(ctx, claims.ProjectID, claims.AgentID, wakeState)
}

// takeUnreadLocked takes everything unread out of the agent's Inbox, unless its Project is frozen. The caller holds the
// agent's state.
func (u *AgentWakeUseCase) takeUnreadLocked(ctx context.Context, claims AgentTokenClaimsVo) ([]InboxMessageDto, error) {
	if u.agents.IsProjectFrozen(claims.ProjectID) {
		return nil, nil
	}
	records, err := u.messages.TakeUnread(ctx, claims.ProjectID, claims.AgentID, u.clock())
	if err != nil {
		return nil, err
	}
	messages := make([]InboxMessageDto, 0, len(records))
	for _, record := range records {
		message := record.ToDto()
		if record.ReplyToMessageID != "" {
			// What the answered Message says only helps to recognise it; without it the Reply is handed out all the same.
			answered, err := u.messages.FindByID(ctx, record.ReplyToMessageID)
			if err != nil {
				slog.Warn("read the message a reply answers", "message", record.ID, "error", err)
			} else {
				message.ReplyToExcerpt = answered.Excerpt()
			}
		}
		messages = append(messages, message)
	}
	return messages, nil
}

// recordRestLocked records that the agent waits, and wakes it when something that wakes is unread. The caller holds the
// agent's state.
func (u *AgentWakeUseCase) recordRestLocked(ctx context.Context, projectID, agentID string, wakeState *agentWakeState) error {
	wakeState.current = wakeState.current.AtRest()
	wakes, err := u.messages.HasUnreadWakingMessage(ctx, projectID, agentID)
	if err != nil {
		return err
	}
	if wakes {
		u.waker.Wake(ctx, agentID, wakeState)
	}
	return nil
}

// Await holds the call of a waiting command of the caller's own program until the agent is to be woken. With Agent Wake
// off nobody is ever woken, so it is let go at once.
func (u *AgentWakeUseCase) Await(ctx context.Context, claims AgentTokenClaimsVo, origin agent.HookOriginVo) (WakeCallVo, error) {
	if origin.Protocol == "" || !origin.FromAgentWork {
		return WakeCallVo{}, agent.ErrReportOriginNotProgram
	}
	if err := u.agents.CheckHookOrigin(claims.AgentID, origin); err != nil {
		return WakeCallVo{}, err
	}
	if !u.settings.Enabled {
		return WakeCallVo{Outcome: WakeCallReplaced}, nil
	}
	return u.line.Await(ctx, claims.AgentID)
}

// Outlook tells whether what arrives wakes the agent when it is idle.
func (u *AgentWakeUseCase) Outlook(recipient agent.AgentDto) agentprogram.WakeOutlook {
	if recipient.Status == agent.AgentStatusExited || !u.waker.CanBeWoken(recipient) {
		return agentprogram.WakeOutlookNotWoken
	}
	u.mutex.Lock()
	wakeState, found := u.states[recipient.ID]
	u.mutex.Unlock()
	if !found {
		return agentprogram.WakeOutlookWoken
	}
	wakeState.mutex.Lock()
	defer wakeState.mutex.Unlock()
	if wakeState.current.CannotBeWoken() {
		return agentprogram.WakeOutlookCannotBeWoken
	}
	return agentprogram.WakeOutlookWoken
}

// HasEnded reports whether the agent has ended, also when only its program has and its exit is not recorded yet.
func (u *AgentWakeUseCase) HasEnded(member agent.AgentDto) bool {
	return member.Status == agent.AgentStatusExited || u.agents.HasProgramEnded(member.ID)
}

// LastBetween returns the newest message of the kind the sender sent to the recipient; found is false when there is none.
func (u *AgentWakeUseCase) LastBetween(ctx context.Context, projectID, senderAgentID, recipientAgentID string, kind MessageKind) (last Message, found bool, err error) {
	record, err := u.messages.FindLastBetween(ctx, projectID, senderAgentID, recipientAgentID, kind)
	if errors.Is(err, ErrMessageNotFound) {
		return Message{}, false, nil
	}
	if err != nil {
		return Message{}, false, err
	}
	return *record, true, nil
}

// NoticeAbout is what the sender of a message should know about its recipient: that it will not answer, or will not see
// the message before it reads its Inbox. It is empty when there is nothing to say.
func (u *AgentWakeUseCase) NoticeAbout(recipient agent.AgentDto) string {
	switch {
	case u.HasEnded(recipient):
		return recipient.Name + " has ended and will not answer"
	case u.Outlook(recipient) == agentprogram.WakeOutlookNotWoken:
		return recipient.Name + " is not woken by itself; it sees the message when it reads its inbox"
	}
	return ""
}

// ParentToTell is the Parent Agent a notice about the agent goes to; empty when it has none that has not ended.
func (u *AgentWakeUseCase) ParentToTell(ctx context.Context, about agent.AgentDto) (string, error) {
	if about.ParentAgentID == "" {
		return "", nil
	}
	parent, err := u.agents.Get(ctx, about.ParentAgentID)
	if errors.Is(err, agent.ErrAgentNotFound) || (err == nil && u.HasEnded(parent)) {
		return "", nil
	}
	return parent.ID, err
}

// FollowUpTries ends the tries that came to nothing and begins the next ones; after the third the agent is marked and its
// Parent Agent is told. One agent that cannot be checked keeps none of the others from it.
func (u *AgentWakeUseCase) FollowUpTries(ctx context.Context) error {
	u.mutex.Lock()
	states := maps.Clone(u.states)
	u.mutex.Unlock()
	var failures []error
	for _, agentID := range slices.Sorted(maps.Keys(states)) {
		notice, err := u.followUpTry(ctx, agentID, states[agentID])
		if err == nil && notice != nil {
			// Its own state is let go by now: the notice may wake the Parent Agent.
			err = u.Deliver(ctx, *notice)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("check on waking agent %s: %w", agentID, err))
		}
	}
	return errors.Join(failures...)
}

// followUpTry looks at one agent's running try and returns the notice its Parent Agent is to get, if any.
func (u *AgentWakeUseCase) followUpTry(ctx context.Context, agentID string, wakeState *agentWakeState) (*MessageDomain, error) {
	wakeState.mutex.Lock()
	defer wakeState.mutex.Unlock()
	if !wakeState.current.IsWaking() {
		return nil, nil
	}
	recipient, err := u.agents.Get(ctx, agentID)
	if err != nil {
		return nil, err
	}
	if !u.waker.IsReachable(recipient) {
		wakeState.current = wakeState.current.WithTimeSkipped(u.clock())
		return nil, nil
	}
	wakeState.current = wakeState.current.WithTimeWaited(u.clock())
	if !wakeState.current.HasTryFailed(u.settings.WakeWait) {
		return nil, nil
	}
	wakes, err := u.messages.HasUnreadWakingMessage(ctx, recipient.ProjectID, agentID)
	if err != nil {
		return nil, err
	}
	if !wakes {
		// It read its Inbox by itself.
		wakeState.current = wakeState.current.AtRest()
		return nil, nil
	}
	if wakeState.current.HasTriesLeft() {
		u.waker.Try(recipient, wakeState)
		return nil, nil
	}
	markedBefore := wakeState.current.CannotBeWoken()
	wakeState.current = wakeState.current.WithWakingGivenUp()
	if markedBefore {
		return nil, nil
	}
	parentID, err := u.ParentToTell(ctx, recipient)
	if err != nil || parentID == "" {
		return nil, err
	}
	body := fmt.Sprintf("%s cannot be woken: %d tries failed. Its messages are kept; look at it with cajex_get_agent.", recipient.Name, maximumWakeTries)
	notice, err := NewMessageDomain(MessageDraftDto{
		ProjectID: recipient.ProjectID, Sender: recipient, RecipientID: parentID, Kind: MessageKindWakeFailureNotice, Body: body,
	}, u.clock())
	return &notice, err
}

// AgentThawed wakes an agent that may go on, when it is idle and something that wakes arrived while it was paused
// (agent.IAgentActivityListener). A failure is only logged.
func (u *AgentWakeUseCase) AgentThawed(ctx context.Context, thawed agent.AgentDto) {
	wakeState := u.wakeStateOf(thawed.ID)
	wakeState.mutex.Lock()
	defer wakeState.mutex.Unlock()
	if !wakeState.current.IsIdle() {
		return
	}
	if err := u.recordRestLocked(ctx, thawed.ProjectID, thawed.ID, wakeState); err != nil {
		slog.Error("wake an agent after a thaw", "agent", thawed.ID, "error", err)
	}
}

// AgentCameToRest takes an agent for idle whose program told no hook that it is (agent.IAgentActivityListener): the
// Developer interrupted its turn, or it was resumed. A turn begun since then overrules it. A failure is only logged.
func (u *AgentWakeUseCase) AgentCameToRest(ctx context.Context, resting agent.AgentDto, since time.Time) {
	wakeState := u.wakeStateOf(resting.ID)
	wakeState.mutex.Lock()
	defer wakeState.mutex.Unlock()
	if wakeState.current.IsWaking() || wakeState.current.HasWorkedSince(since) {
		return
	}
	if err := u.recordRestLocked(ctx, resting.ProjectID, resting.ID, wakeState); err != nil {
		slog.Error("wake an agent that came to rest", "agent", resting.ID, "error", err)
	}
}

// AgentGone forgets an agent that has ended, however it did (agent.IAgentActivityListener), and lets its waiting call go.
// What it did not read stays unread.
func (u *AgentWakeUseCase) AgentGone(agentID string) {
	u.mutex.Lock()
	delete(u.states, agentID)
	u.mutex.Unlock()
	u.line.Dismiss(agentID)
}
