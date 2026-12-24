package orchestrator

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

const (
	nudge    = "[cajex] Something arrived in your inbox. If it is not shown here, read it with cajex_read_inbox."
	wakeWait = 30 * time.Second
)

// newQuietInboxes are Inboxes that keep and hand out messages and wake nobody.
func newQuietInboxes(agents *MockAgentRunner, messages *MockMessageRepository) *AgentWakeUseCase {
	return NewAgentWakeUseCase(agents, messages, new(MockWakeOutlookReader), map[agentprogram.AgentProgramKind]IAgentWakeProxy{},
		new(MockWaitingLine), AgentWakeSettingsVo{WakeWait: time.Second}, func() time.Time { return now })
}

// wakeFixture is a use case with coder (h1), its Parent Agent lead (r1) and a clock the test moves by hand.
type wakeFixture struct {
	useCase  *AgentWakeUseCase
	agents   *MockAgentRunner
	messages *MockMessageRepository
	programs *MockWakeOutlookReader
	proxy    *MockAgentWakeProxy
	line     *MockWaitingLine
	clock    time.Time
}

var (
	coderClaims = AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h1"}
	leadClaims  = AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"}
	coderAgent  = agent.AgentDto{ID: "h1", ProjectID: "p1", Name: "coder", ParentAgentID: "r1", Status: agent.AgentStatusRunning, Program: agentprogram.AgentProgramClaudeCode, Task: "add login"}
	leadAgent   = agent.AgentDto{ID: "r1", ProjectID: "p1", Name: "lead", Status: agent.AgentStatusRunning, Program: agentprogram.AgentProgramClaudeCode}
	hookOrigin  = agent.HookOriginVo{Protocol: "claude-code", FromAgentWork: true}
)

// onWith is a wakeFixture with the settings; the test arms every agent itself.
func onWith(settings AgentWakeSettingsVo) *wakeFixture {
	f := &wakeFixture{
		agents: new(MockAgentRunner), messages: new(MockMessageRepository), programs: new(MockWakeOutlookReader), proxy: new(MockAgentWakeProxy),
		line: new(MockWaitingLine), clock: now,
	}
	f.useCase = NewAgentWakeUseCase(f.agents, f.messages, f.programs, map[agentprogram.AgentProgramKind]IAgentWakeProxy{agentprogram.AgentProgramClaudeCode: f.proxy},
		f.line, settings, func() time.Time { return f.clock })
	f.agents.On("CheckHookOrigin", mock.Anything, hookOrigin).Return(nil).Maybe()
	f.agents.On("RunningProgram", "h1").Return(agent.RunningProgramDto{ProcessID: 11}, nil).Maybe()
	f.agents.On("RunningProgram", "r1").Return(agent.RunningProgramDto{ProcessID: 12}, nil).Maybe()
	return f
}

// newWakeFixture is Agent Wake switched on, with both agents running on a program that can be woken.
func newWakeFixture() *wakeFixture {
	f := onWith(AgentWakeSettingsVo{Enabled: true, WakeWait: wakeWait, Retries: true})
	f.agents.On("Get", mock.Anything, "h1").Return(coderAgent, nil).Maybe()
	f.agents.On("Get", mock.Anything, "r1").Return(leadAgent, nil).Maybe()
	f.agents.On("IsProjectFrozen", "p1").Return(false).Maybe()
	f.agents.On("HasProgramEnded", mock.Anything).Return(false).Maybe()
	f.programs.On("WakeOutlook", agentprogram.AgentProgramClaudeCode).Return(agentprogram.WakeOutlookWoken).Maybe()
	return f
}

// hasUnreadWaking answers the next question whether something that wakes is unread for the agent.
func (f *wakeFixture) hasUnreadWaking(agentID string, unread bool) {
	f.messages.On("HasUnreadWakingMessage", mock.Anything, "p1", agentID).Return(unread, nil).Once()
}

// handsOut lets the store give the bodies as the agent's unread messages, once.
func (f *wakeFixture) handsOut(agentID string, bodies ...string) {
	records := []Message{}
	for _, body := range bodies {
		records = append(records, Message{ID: "msg-" + body, SenderAgentID: "r1", SenderName: "lead", Kind: "message", Body: body})
	}
	f.messages.On("TakeUnread", mock.Anything, "p1", agentID, mock.Anything).Return(records, nil).Once()
}

// moment passes a turn moment of the agent on and returns the bodies handed out.
func (f *wakeFixture) moment(t *testing.T, claims AgentTokenClaimsVo, moment TurnMoment) []string {
	t.Helper()
	messages, err := f.useCase.HandOut(context.Background(), claims, HandOutDto{Origin: hookOrigin, Moment: moment})
	require.NoError(t, err)
	bodies := []string{}
	for _, message := range messages {
		bodies = append(bodies, message.Body)
	}
	return bodies
}

// becomesIdle ends a turn of the agent that leaves nothing to go on with.
func (f *wakeFixture) becomesIdle(t *testing.T, claims AgentTokenClaimsVo) {
	t.Helper()
	f.hasUnreadWaking(claims.AgentID, false)
	assert.Empty(t, f.moment(t, claims, TurnMomentTurnEnded))
}

// message is one of lead for coder, or the other way round.
func message(t *testing.T, sender agent.AgentDto, recipientID string, kind MessageKind) MessageDomain {
	t.Helper()
	made, err := NewMessageDomain(MessageDraftDto{ProjectID: "p1", Sender: sender, RecipientID: recipientID, Kind: kind, Body: "use JWT"}, now)
	require.NoError(t, err)
	return made
}

// delivers stores the message and waits until whatever it set off has settled.
func (f *wakeFixture) delivers(t *testing.T, message MessageDomain) {
	t.Helper()
	f.messages.On("Create", mock.Anything, mock.MatchedBy(func(record *Message) bool { return record.ID == message.ID() })).Return(nil).Once()
	require.NoError(t, f.useCase.Deliver(context.Background(), message))
	synctest.Wait()
}

// passes lets time go by and has the tries looked at.
func (f *wakeFixture) passes(t *testing.T, elapsed time.Duration) {
	t.Helper()
	f.clock = f.clock.Add(elapsed)
	require.NoError(t, f.useCase.FollowUpTries(context.Background()))
	synctest.Wait()
}

// failsThreeTries wakes the idle coder in vain until it is given up on; every try ends by its time.
func (f *wakeFixture) failsThreeTries(t *testing.T) {
	t.Helper()
	f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil).Times(3)
	f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
	for range 3 {
		f.hasUnreadWaking("h1", true)
		f.passes(t, wakeWait)
	}
}

func isFailureNotice(record *Message) bool { return record.Kind == "wake_failure_notice" }

func TestAgentWakeUseCase_WhatArrivesForAnIdleAgent(t *testing.T) {
	for _, tt := range []struct {
		name            string
		sender          agent.AgentDto
		recipient       AgentTokenClaimsVo
		kind            MessageKind
		processID       int
		expectedToWake  bool
		expectedMoments []string
	}{
		{name: "a Request wakes it", sender: leadAgent, recipient: coderClaims, kind: MessageKindRequest, processID: 11, expectedToWake: true},
		{name: "a Result Report wakes the Parent Agent", sender: coderAgent, recipient: leadClaims, kind: MessageKindResultReport, processID: 12, expectedToWake: true},
		{name: "a Quiet Notice wakes the Parent Agent", sender: coderAgent, recipient: leadClaims, kind: MessageKindQuietNotice, processID: 12, expectedToWake: true},
		{name: "a Note wakes nobody", sender: leadAgent, recipient: coderClaims, kind: MessageKindNote},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newWakeFixture()
				f.becomesIdle(t, tt.recipient)
				if tt.expectedToWake {
					f.proxy.On("Wake", mock.Anything, WakeAgentDto{AgentID: tt.recipient.AgentID, Program: agent.RunningProgramDto{ProcessID: tt.processID}, Text: nudge}).Return(nil).Once()
				}

				f.delivers(t, message(t, tt.sender, tt.recipient.AgentID, tt.kind))

				f.proxy.AssertExpectations(t)
				f.messages.AssertNotCalled(t, "TakeUnread", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
				f.handsOut(tt.recipient.AgentID, "a", "b")
				assert.Equal(t, []string{"a", "b"}, f.moment(t, tt.recipient, TurnMomentTurnBegan), "all is handed out when the turn begins, oldest first")
			})
		})
	}
	t.Run("a second Request during a wake sets off no other one", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.becomesIdle(t, coderClaims)
			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil).Once()

			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))

			f.proxy.AssertNumberOfCalls(t, "Wake", 1)
		})
	})
	t.Run("a sender does not wait for a program that is slow to take the wake, and the wake is given up on after the wake wait", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.becomesIdle(t, coderClaims)
			handedOver := make(chan error, 1)
			f.proxy.On("Wake", mock.Anything, mock.Anything).Run(func(arguments mock.Arguments) {
				ctx := arguments.Get(0).(context.Context)
				<-ctx.Done()
				handedOver <- ctx.Err()
			}).Return(context.DeadlineExceeded).Once()

			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))

			assert.Empty(t, handedOver, "the message is delivered while the program still holds the wake")
			assert.ErrorIs(t, <-handedOver, context.DeadlineExceeded)
			synctest.Wait()
		})
	})
	t.Run("a message that cannot be stored wakes nobody", func(t *testing.T) {
		f := newWakeFixture()
		f.becomesIdle(t, coderClaims)
		f.messages.On("Create", mock.Anything, mock.Anything).Return(errBoom)

		assert.ErrorIs(t, f.useCase.Deliver(context.Background(), message(t, leadAgent, "h1", MessageKindRequest)), errBoom)
		f.proxy.AssertNotCalled(t, "Wake", mock.Anything, mock.Anything)
	})
	t.Run("a recipient that cannot be looked up keeps its message", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := onWith(AgentWakeSettingsVo{Enabled: true, WakeWait: wakeWait, Retries: true})
			f.becomesIdle(t, coderClaims)
			f.agents.On("Get", mock.Anything, "h1").Return(nil, errBoom)

			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))

			f.proxy.AssertNotCalled(t, "Wake", mock.Anything, mock.Anything)
		})
	})
}

func TestAgentWakeUseCase_AtTheEndOfATurn(t *testing.T) {
	t.Run("what arrived while the agent worked is handed out then, without a wake, and the agent goes on", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.handsOut("h1")
			f.moment(t, coderClaims, TurnMomentTurnBegan)
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			f.hasUnreadWaking("h1", true)
			f.handsOut("h1", "first", "second")

			assert.Equal(t, []string{"first", "second"}, f.moment(t, coderClaims, TurnMomentTurnEnded))

			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			f.proxy.AssertNotCalled(t, "Wake", mock.Anything, mock.Anything)
		})
	})
	t.Run("only a Note is left unread for the next turn, and the agent is idle", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.delivers(t, message(t, leadAgent, "h1", MessageKindNote))
			f.becomesIdle(t, coderClaims)

			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil).Once()
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))

			f.proxy.AssertExpectations(t)
		})
	})
	t.Run("a Request at the same moment is handed out by the turn or wakes, never both and never neither", func(t *testing.T) {
		for range 50 {
			synctest.Test(t, func(t *testing.T) {
				f := newWakeFixture()
				request := message(t, leadAgent, "h1", MessageKindRequest)
				// The store, as two calls in either order see it.
				var store sync.Mutex
				stored := false
				f.messages.On("Create", mock.Anything, mock.Anything).Run(func(mock.Arguments) { store.Lock(); stored = true; store.Unlock() }).Return(nil)
				unread := f.messages.On("HasUnreadWakingMessage", mock.Anything, "p1", "h1")
				unread.RunFn = func(mock.Arguments) {
					store.Lock()
					unread.ReturnArguments = mock.Arguments{stored, nil}
					store.Unlock()
				}
				f.messages.On("TakeUnread", mock.Anything, "p1", "h1", mock.Anything).Return([]Message{{ID: request.ID(), Body: "use JWT"}}, nil).Maybe()
				f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil).Maybe()
				handedOut := make(chan int, 1)

				go func() {
					messages, _ := f.useCase.HandOut(context.Background(), coderClaims, HandOutDto{Origin: hookOrigin, Moment: TurnMomentTurnEnded})
					handedOut <- len(messages)
				}()
				require.NoError(t, f.useCase.Deliver(context.Background(), request))
				synctest.Wait()

				wakes := 0
				for _, call := range f.proxy.Calls {
					if call.Method == "Wake" {
						wakes++
					}
				}
				assert.Equal(t, 1, <-handedOut+wakes)
			})
		}
	})
}

func TestAgentWakeUseCase_HandOut(t *testing.T) {
	t.Run("a session that starts leaves an agent with a Task to its first turn", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()

			assert.Empty(t, f.moment(t, coderClaims, TurnMomentSessionStarted))

			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			f.proxy.AssertNotCalled(t, "Wake", mock.Anything, mock.Anything)
		})
	})
	for name, unread := range map[string]bool{"is woken for what is unread": true, "is left alone when nothing that wakes is": false} {
		t.Run("a resumed agent, and one without a Task, waits: it "+name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := onWith(AgentWakeSettingsVo{Enabled: true, WakeWait: wakeWait, Retries: true})
				resumed := agent.RunningProgramDto{ProcessID: 13, Resumed: true}
				f.agents.On("Get", mock.Anything, "h2").Return(agent.AgentDto{ID: "h2", ProjectID: "p1", Status: agent.AgentStatusRunning, Program: agentprogram.AgentProgramClaudeCode, Task: "add login"}, nil)
				f.agents.On("RunningProgram", "h2").Return(resumed, nil)
				f.agents.On("Get", mock.Anything, "r1").Return(leadAgent, nil)
				f.agents.On("IsProjectFrozen", "p1").Return(false)
				f.agents.On("HasProgramEnded", mock.Anything).Return(false)
				f.programs.On("WakeOutlook", mock.Anything).Return(agentprogram.WakeOutlookWoken)
				f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil)
				f.hasUnreadWaking("h2", unread)
				f.hasUnreadWaking("r1", unread)

				assert.Empty(t, f.moment(t, AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h2"}, TurnMomentSessionStarted))
				assert.Empty(t, f.moment(t, leadClaims, TurnMomentSessionStarted))
				synctest.Wait()

				wakes := map[bool]int{true: 2, false: 0}
				f.proxy.AssertNumberOfCalls(t, "Wake", wakes[unread])
			})
		})
	}
	t.Run("an interrupted agent is idle: nothing is handed out, and what is unread wakes it", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.hasUnreadWaking("h1", true)
			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil).Once()

			assert.Empty(t, f.moment(t, coderClaims, TurnMomentInterrupted))
			synctest.Wait()

			f.proxy.AssertExpectations(t)
		})
	})
	t.Run("reading the Inbox outside a hook hands everything out and changes nothing else", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.handsOut("h1", "a")

			messages, err := f.useCase.HandOut(context.Background(), coderClaims, HandOutDto{})

			require.NoError(t, err)
			assert.Len(t, messages, 1)
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			f.proxy.AssertNotCalled(t, "Wake", mock.Anything, mock.Anything)
			f.agents.AssertNotCalled(t, "CheckHookOrigin", mock.Anything, mock.Anything)
		})
	})
	t.Run("a Reply names what it answers; without that message it is handed out all the same", func(t *testing.T) {
		f := newWakeFixture()
		f.messages.On("TakeUnread", mock.Anything, "p1", "h1", mock.Anything).Return([]Message{
			{ID: "m3", Kind: "reply", Body: "8080", ReplyToMessageID: "m1"}, {ID: "m4", Kind: "reply", Body: "yes", ReplyToMessageID: "m2"},
		}, nil)
		f.messages.On("FindByID", mock.Anything, "m1").Return(&Message{Body: "which port?"}, nil)
		f.messages.On("FindByID", mock.Anything, "m2").Return(nil, ErrMessageNotFound)

		messages, err := f.useCase.HandOut(context.Background(), coderClaims, HandOutDto{})

		require.NoError(t, err)
		require.Len(t, messages, 2)
		assert.Equal(t, InboxMessageDto{MessageID: "m3", Kind: MessageKindReply, Body: "8080", ReplyToMessageID: "m1", ReplyToExcerpt: "which port?"}, messages[0])
		assert.Equal(t, InboxMessageDto{MessageID: "m4", Kind: MessageKindReply, Body: "yes", ReplyToMessageID: "m2"}, messages[1])
	})
	t.Run("a call that does not come from the agent's own program is refused and marks nothing read", func(t *testing.T) {
		f := newWakeFixture()
		foreign := agent.HookOriginVo{Protocol: "codex", FromAgentWork: true}
		f.agents.On("CheckHookOrigin", "h1", foreign).Return(agent.ErrReportOriginNotProgram)
		within := agent.HookOriginVo{FromAgentWork: true}
		f.agents.On("CheckHookOrigin", "h1", within).Return(agent.ErrReportOriginNotProgram)

		_, err := f.useCase.HandOut(context.Background(), coderClaims, HandOutDto{Origin: foreign})
		_, momentErr := f.useCase.HandOut(context.Background(), coderClaims, HandOutDto{Origin: within, Moment: TurnMomentTurnBegan})
		assert.ErrorIs(t, err, agent.ErrReportOriginNotProgram)
		assert.ErrorIs(t, momentErr, agent.ErrReportOriginNotProgram, "a moment without a protocol is checked too")
		f.messages.AssertNotCalled(t, "TakeUnread", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})
	for _, moment := range []TurnMoment{TurnMomentSessionStarted, TurnMomentTurnBegan, TurnMomentTurnEnded, TurnMomentInterrupted} {
		t.Run("a call from outside the agent's work shows what is unread and is no turn moment: "+string(moment), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newWakeFixture()
				f.becomesIdle(t, coderClaims)
				outside := agent.HookOriginVo{Protocol: "claude-code"}
				f.agents.On("CheckHookOrigin", "h1", outside).Return(nil)
				f.handsOut("h1", "a")

				messages, err := f.useCase.HandOut(context.Background(), coderClaims, HandOutDto{Origin: outside, Moment: moment})
				require.NoError(t, err)
				_, refusedErr := f.useCase.HandOut(context.Background(), coderClaims, HandOutDto{Origin: outside, Moment: TurnMomentHandOutRefused})
				require.NoError(t, refusedErr)

				assert.Len(t, messages, 1)
				f.messages.AssertNotCalled(t, "MarkUnread", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
				f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil).Once()
				f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
				f.proxy.AssertExpectations(t)
			})
		})
	}
	t.Run("a refusal told from outside the agent's work leaves the agent's own hand-out read", func(t *testing.T) {
		f := newWakeFixture()
		outside := agent.HookOriginVo{Protocol: "claude-code"}
		f.agents.On("CheckHookOrigin", "h1", outside).Return(nil)
		f.handsOut("h1", "a")
		f.moment(t, coderClaims, TurnMomentTurnBegan)

		_, err := f.useCase.HandOut(context.Background(), coderClaims, HandOutDto{Origin: outside, Moment: TurnMomentHandOutRefused})

		require.NoError(t, err)
		f.messages.AssertNotCalled(t, "MarkUnread", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})
	t.Run("an unknown moment is refused", func(t *testing.T) {
		_, err := newWakeFixture().useCase.HandOut(context.Background(), coderClaims, HandOutDto{Origin: hookOrigin, Moment: "lunch"})

		assert.ErrorIs(t, err, ErrTurnMomentUnknown)
		assert.EqualError(t, err, "turn_moment must be one of session_started, turn_began, turn_ended, interrupted, hand_out_refused")
	})
	t.Run("a failing store or agent record is reported", func(t *testing.T) {
		for _, moment := range []TurnMoment{TurnMomentNone, TurnMomentTurnBegan, TurnMomentTurnEnded, TurnMomentInterrupted, TurnMomentSessionStarted} {
			f := onWith(AgentWakeSettingsVo{Enabled: true, WakeWait: wakeWait})
			f.agents.On("IsProjectFrozen", "p1").Return(false)
			f.agents.On("Get", mock.Anything, "h1").Return(nil, errBoom)
			f.messages.On("TakeUnread", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil, errBoom)
			f.messages.On("HasUnreadWakingMessage", mock.Anything, mock.Anything, mock.Anything).Return(false, errBoom)

			_, err := f.useCase.HandOut(context.Background(), coderClaims, HandOutDto{Origin: hookOrigin, Moment: moment})

			assert.ErrorIs(t, err, errBoom, moment)
		}
	})
	t.Run("a session start of an agent whose program is not running any more is refused", func(t *testing.T) {
		f := newWakeFixture()
		f.agents.On("Get", mock.Anything, "h3").Return(agent.AgentDto{ID: "h3"}, nil)
		f.agents.On("RunningProgram", "h3").Return(nil, agent.ErrAgentNotRunning)

		_, err := f.useCase.HandOut(context.Background(), AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h3"}, HandOutDto{Origin: hookOrigin, Moment: TurnMomentSessionStarted})

		assert.ErrorIs(t, err, agent.ErrAgentNotRunning)
	})
}

// refuses tells that the agent's conversation did not take what it was handed last; the messages become unread.
func (f *wakeFixture) refuses(t *testing.T, bodies ...string) {
	t.Helper()
	ids := []string{}
	for _, body := range bodies {
		ids = append(ids, "msg-"+body)
	}
	putBack := f.messages.On("MarkUnread", mock.Anything, "p1", "h1", ids).Return(nil).Once()
	assert.Empty(t, f.moment(t, coderClaims, TurnMomentHandOutRefused))
	assert.Equal(t, -1, putBack.Repeatability, "exactly these are unread again")
}

func TestAgentWakeUseCase_WhatTheConversationRefused(t *testing.T) {
	t.Run("exactly the last hand-out is unread again, once, and the agent is woken for it", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.handsOut("h1", "old")
			f.moment(t, coderClaims, TurnMomentTurnBegan)
			f.hasUnreadWaking("h1", true)
			f.handsOut("h1", "a", "b")
			f.moment(t, coderClaims, TurnMomentTurnEnded)

			f.refuses(t, "a", "b")
			assert.Empty(t, f.moment(t, coderClaims, TurnMomentHandOutRefused), "a second word about it changes nothing")

			f.messages.AssertNumberOfCalls(t, "MarkUnread", 1)
			f.proxy.AssertNotCalled(t, "Wake", mock.Anything, mock.Anything)
			f.hasUnreadWaking("h1", true)
			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil).Once()
			f.passes(t, time.Second)
			f.proxy.AssertExpectations(t)
			f.handsOut("h1", "a", "b")
			assert.Equal(t, []string{"a", "b"}, f.moment(t, coderClaims, TurnMomentTurnBegan))
		})
	})
	t.Run("what an earlier moment handed out, or the agent read by itself, stays read", func(t *testing.T) {
		f := newWakeFixture()
		f.handsOut("h1", "a")
		f.moment(t, coderClaims, TurnMomentTurnBegan)
		f.becomesIdle(t, coderClaims)
		f.handsOut("h1", "b")
		_, err := f.useCase.HandOut(context.Background(), coderClaims, HandOutDto{})
		require.NoError(t, err)

		assert.Empty(t, f.moment(t, coderClaims, TurnMomentHandOutRefused))

		f.messages.AssertNotCalled(t, "MarkUnread", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})
	t.Run("a conversation that refuses every time ends in cannot be woken after three tries, and the Parent Agent is told once", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.becomesIdle(t, coderClaims)
			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil)
			f.messages.On("Create", mock.Anything, mock.MatchedBy(isFailureNotice)).Return(nil).Once()
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			for range 3 {
				f.handsOut("h1", "a")
				assert.Equal(t, []string{"a"}, f.moment(t, coderClaims, TurnMomentTurnBegan))
				f.refuses(t, "a")
				f.hasUnreadWaking("h1", true)
				f.handsOut("h1", "a")
				assert.Equal(t, []string{"a"}, f.moment(t, coderClaims, TurnMomentTurnEnded), "the end of the same turn shows it again")
				f.refuses(t, "a")
				f.hasUnreadWaking("h1", true)
				f.passes(t, time.Second)
			}

			f.proxy.AssertNumberOfCalls(t, "Wake", 3)
			assert.Equal(t, agentprogram.WakeOutlookCannotBeWoken, f.useCase.Outlook(coderAgent))
			f.messages.AssertExpectations(t)

			f.handsOut("h1", "a")
			f.moment(t, coderClaims, TurnMomentTurnBegan)
			f.refuses(t, "a")
			f.passes(t, time.Hour)

			assert.Equal(t, agentprogram.WakeOutlookCannotBeWoken, f.useCase.Outlook(coderAgent), "a turn that shows it nothing does not take the mark away")
			f.proxy.AssertNumberOfCalls(t, "Wake", 3)
		})
	})
	t.Run("a store that fails is reported, and the hand-out can still be refused", func(t *testing.T) {
		f := newWakeFixture()
		f.handsOut("h1", "a")
		f.moment(t, coderClaims, TurnMomentTurnBegan)
		f.messages.On("MarkUnread", mock.Anything, "p1", "h1", []string{"msg-a"}).Return(errBoom).Once()

		_, err := f.useCase.HandOut(context.Background(), coderClaims, HandOutDto{Origin: hookOrigin, Moment: TurnMomentHandOutRefused})

		assert.ErrorIs(t, err, errBoom)
		f.refuses(t, "a")
	})
	t.Run("with Agent Wake off nobody is woken for it", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := onWith(AgentWakeSettingsVo{WakeWait: wakeWait, Retries: true})
			f.agents.On("Get", mock.Anything, "h1").Return(coderAgent, nil)
			f.agents.On("IsProjectFrozen", "p1").Return(false)
			f.agents.On("HasProgramEnded", "h1").Return(false)
			f.handsOut("h1", "a")
			f.moment(t, coderClaims, TurnMomentTurnBegan)

			f.refuses(t, "a")
			f.passes(t, time.Hour)

			f.proxy.AssertNotCalled(t, "Wake", mock.Anything, mock.Anything)
		})
	})
}

func TestAgentWakeUseCase_FollowUpTries(t *testing.T) {
	t.Run("two tries fail, one by an error and one by its time, and the third works: nobody is told", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.becomesIdle(t, coderClaims)
			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(errBoom).Once()
			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil).Twice()

			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			f.hasUnreadWaking("h1", true)
			f.passes(t, time.Second)
			f.proxy.AssertNumberOfCalls(t, "Wake", 2)
			f.passes(t, wakeWait-time.Second)
			f.proxy.AssertNumberOfCalls(t, "Wake", 2)
			f.hasUnreadWaking("h1", true)
			f.passes(t, time.Second)
			f.proxy.AssertNumberOfCalls(t, "Wake", 3)
			f.handsOut("h1", "use JWT")
			assert.Equal(t, []string{"use JWT"}, f.moment(t, coderClaims, TurnMomentTurnBegan))
			f.passes(t, time.Hour)

			assert.Equal(t, agentprogram.WakeOutlookWoken, f.useCase.Outlook(coderAgent))
			f.messages.AssertNotCalled(t, "Create", mock.Anything, mock.MatchedBy(isFailureNotice))
		})
	})
	t.Run("after three failed tries the agent is marked and its Parent Agent is told once, which wakes it", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.becomesIdle(t, coderClaims)
			f.becomesIdle(t, leadClaims)
			f.proxy.On("Wake", mock.Anything, mock.MatchedBy(func(dto WakeAgentDto) bool { return dto.AgentID == "r1" })).Return(nil).Once()
			notice := Message{}
			f.messages.On("Create", mock.Anything, mock.MatchedBy(isFailureNotice)).Run(func(arguments mock.Arguments) { notice = *arguments.Get(1).(*Message) }).Return(nil)

			f.failsThreeTries(t)

			assert.Equal(t, agentprogram.WakeOutlookCannotBeWoken, f.useCase.Outlook(coderAgent))
			assert.Equal(t, agentprogram.WakeOutlookWoken, f.useCase.Outlook(leadAgent), "only that agent is marked")
			assert.Equal(t, "coder cannot be woken: 3 tries failed. Its messages are kept; look at it with cajex_get_agent.", notice.Body)
			assert.Equal(t, []string{"h1", "r1"}, []string{notice.SenderAgentID, notice.RecipientAgentID})
			f.proxy.AssertExpectations(t)
			f.messages.AssertNotCalled(t, "TakeUnread", mock.Anything, mock.Anything, "h1", mock.Anything)
			f.handsOut("r1", notice.Body)
			assert.Equal(t, []string{notice.Body}, f.moment(t, leadClaims, TurnMomentTurnBegan))

			f.failsThreeTries(t)

			f.proxy.AssertNumberOfCalls(t, "Wake", 7)
			told := 0
			for _, call := range f.messages.Calls {
				if call.Method == "Create" && isFailureNotice(call.Arguments.Get(1).(*Message)) {
					told++
				}
			}
			assert.Equal(t, 1, told, "a second series that fails while the mark stands is not told again")

			f.handsOut("h1", "all of it")
			assert.Equal(t, []string{"all of it"}, f.moment(t, coderClaims, TurnMomentTurnBegan))
			assert.Equal(t, agentprogram.WakeOutlookWoken, f.useCase.Outlook(coderAgent), "the mark goes when a turn begins")
		})
	})
	for name, tt := range map[string]struct {
		parentID string
		parent   agent.AgentDto
		ended    bool
		err      error
	}{
		"a Root Agent":                                {},
		"an agent whose Parent Agent has ended":       {parentID: "r9", parent: agent.AgentDto{ID: "r9", Status: agent.AgentStatusExited}},
		"an agent whose Parent Agent's program ended": {parentID: "r9", parent: agent.AgentDto{ID: "r9", Status: agent.AgentStatusRunning}, ended: true},
		"an agent whose Parent Agent is forgotten":    {parentID: "r9", err: agent.ErrAgentNotFound},
	} {
		t.Run("the failure of "+name+" is told nobody", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := onWith(AgentWakeSettingsVo{Enabled: true, WakeWait: wakeWait, Retries: true})
				orphan := coderAgent
				orphan.ParentAgentID = tt.parentID
				f.agents.On("Get", mock.Anything, "h1").Return(orphan, nil)
				f.agents.On("Get", mock.Anything, "r9").Return(tt.parent, tt.err)
				f.agents.On("IsProjectFrozen", "p1").Return(false)
				f.agents.On("HasProgramEnded", "h1").Return(false)
				f.agents.On("HasProgramEnded", "r9").Return(tt.ended)
				f.programs.On("WakeOutlook", mock.Anything).Return(agentprogram.WakeOutlookWoken)
				f.becomesIdle(t, coderClaims)

				f.failsThreeTries(t)

				assert.Equal(t, agentprogram.WakeOutlookCannotBeWoken, f.useCase.Outlook(orphan))
				f.messages.AssertNumberOfCalls(t, "Create", 1)
			})
		})
	}
	t.Run("the late answer of an earlier try does not fail the running one", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.becomesIdle(t, coderClaims)
			late := make(chan struct{})
			f.proxy.On("Wake", mock.Anything, mock.Anything).Run(func(mock.Arguments) { <-late }).Return(errBoom).Once()
			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil).Once()
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			f.hasUnreadWaking("h1", true)
			f.passes(t, wakeWait)

			close(late)
			synctest.Wait()
			f.passes(t, wakeWait-time.Second)

			f.proxy.AssertNumberOfCalls(t, "Wake", 2)
		})
	})
	t.Run("an agent that read its Inbox by itself is not tried again", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.becomesIdle(t, coderClaims)
			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil).Once()
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			f.hasUnreadWaking("h1", false)

			f.passes(t, wakeWait)
			f.passes(t, wakeWait)

			f.proxy.AssertNumberOfCalls(t, "Wake", 1)
			assert.Equal(t, agentprogram.WakeOutlookWoken, f.useCase.Outlook(coderAgent))
		})
	})
	t.Run("a program whose Allowance is used up begins no turn: it ends in cannot be woken, and what is unread stays so", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.becomesIdle(t, coderClaims)
			f.messages.On("Create", mock.Anything, mock.MatchedBy(isFailureNotice)).Return(nil).Once()

			f.failsThreeTries(t)

			assert.Equal(t, agentprogram.WakeOutlookCannotBeWoken, f.useCase.Outlook(coderAgent))
			f.messages.AssertExpectations(t)
			f.messages.AssertNotCalled(t, "TakeUnread", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})
	})
	t.Run("a Daemon that stops while an agent is being woken leaves the message unread", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.becomesIdle(t, coderClaims)
			f.line.On("Close").Return().Once()
			ended := make(chan error, 1)
			f.proxy.On("Wake", mock.Anything, mock.Anything).Run(func(arguments mock.Arguments) {
				ctx := arguments.Get(0).(context.Context)
				<-ctx.Done()
				ended <- ctx.Err()
			}).Return(context.Canceled).Once()
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))

			f.useCase.Stop()

			assert.ErrorIs(t, <-ended, context.Canceled)
			f.messages.AssertNotCalled(t, "TakeUnread", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})
	})
	t.Run("a message to an agent that has ended is kept, and nothing is remembered about waking it", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := onWith(AgentWakeSettingsVo{Enabled: true, WakeWait: wakeWait, Retries: true})
			ended := coderAgent
			ended.Status = agent.AgentStatusExited
			f.agents.On("Get", mock.Anything, "h1").Return(ended, nil)

			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))

			f.messages.AssertNumberOfCalls(t, "Create", 2)
			f.agents.AssertNumberOfCalls(t, "Get", 2) // it is as unknown to the second message as to the first
		})
	})
	t.Run("an agent that ends while it is being woken is forgotten", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.becomesIdle(t, coderClaims)
			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil).Once()
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			f.line.On("Dismiss", "h1").Return().Once()

			f.useCase.AgentGone("h1")
			f.passes(t, wakeWait)

			f.proxy.AssertNumberOfCalls(t, "Wake", 1)
			f.line.AssertExpectations(t)
			f.messages.AssertNotCalled(t, "TakeUnread", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})
	})
	t.Run("one agent that cannot be checked keeps none of the others from it", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			for _, failing := range []func(f *wakeFixture){
				func(f *wakeFixture) { f.agents.On("Get", mock.Anything, "h1").Return(nil, errBoom) },
				func(f *wakeFixture) {
					f.agents.On("Get", mock.Anything, "h1").Return(coderAgent, nil)
					f.messages.On("HasUnreadWakingMessage", mock.Anything, "p1", "h1").Return(false, errBoom).Once()
				},
			} {
				f := onWith(AgentWakeSettingsVo{Enabled: true, WakeWait: wakeWait, Retries: true})
				f.agents.On("IsProjectFrozen", "p1").Return(false)
				f.agents.On("HasProgramEnded", mock.Anything).Return(false)
				f.agents.On("Get", mock.Anything, "r1").Return(leadAgent, nil)
				f.programs.On("WakeOutlook", mock.Anything).Return(agentprogram.WakeOutlookWoken)
				f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil)
				f.becomesIdle(t, coderClaims)
				f.becomesIdle(t, leadClaims)
				f.agents.On("Get", mock.Anything, "h1").Return(coderAgent, nil).Once()
				f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
				f.delivers(t, message(t, coderAgent, "r1", MessageKindResultReport))
				failing(f)
				f.hasUnreadWaking("r1", true)
				f.clock = f.clock.Add(wakeWait)

				err := f.useCase.FollowUpTries(context.Background())
				synctest.Wait()

				assert.ErrorIs(t, err, errBoom)
				assert.ErrorContains(t, err, "h1")
				f.proxy.AssertNumberOfCalls(t, "Wake", 3)
			}
		})
	})
	t.Run("a Parent Agent that cannot be looked up is reported", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := onWith(AgentWakeSettingsVo{Enabled: true, WakeWait: 0, Retries: true})
			f.agents.On("IsProjectFrozen", "p1").Return(false)
			f.agents.On("HasProgramEnded", mock.Anything).Return(false)
			f.agents.On("Get", mock.Anything, "h1").Return(coderAgent, nil)
			f.agents.On("Get", mock.Anything, "r1").Return(nil, errBoom)
			f.programs.On("WakeOutlook", mock.Anything).Return(agentprogram.WakeOutlookWoken)
			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil)
			f.becomesIdle(t, coderClaims)
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			f.messages.On("HasUnreadWakingMessage", mock.Anything, "p1", "h1").Return(true, nil)

			errs := []error{}
			for range 3 {
				errs = append(errs, f.useCase.FollowUpTries(context.Background()))
				synctest.Wait()
			}

			assert.ErrorIs(t, errors.Join(errs...), errBoom)
		})
	})
}

func TestAgentWakeUseCase_AgentsThatMayNotWork(t *testing.T) {
	t.Run("a frozen agent is handed nothing and not woken until the thaw", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := onWith(AgentWakeSettingsVo{Enabled: true, WakeWait: wakeWait, Retries: true})
			f.agents.On("Get", mock.Anything, "h1").Return(coderAgent, nil)
			f.agents.On("HasProgramEnded", "h1").Return(false)
			f.programs.On("WakeOutlook", mock.Anything).Return(agentprogram.WakeOutlookWoken)
			f.becomesIdle(t, coderClaims)
			frozen := f.agents.On("IsProjectFrozen", "p1").Return(true)

			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			messages, err := f.useCase.HandOut(context.Background(), coderClaims, HandOutDto{})
			require.NoError(t, err)

			assert.Empty(t, messages)
			f.messages.AssertNotCalled(t, "TakeUnread", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			f.proxy.AssertNotCalled(t, "Wake", mock.Anything, mock.Anything)
			frozen.Return(false)
			f.hasUnreadWaking("h1", true)
			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil).Once()
			f.useCase.AgentThawed(context.Background(), coderAgent)
			synctest.Wait()
			f.proxy.AssertExpectations(t)
		})
	})
	t.Run("time in a frozen Project fails no try", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := onWith(AgentWakeSettingsVo{Enabled: true, WakeWait: wakeWait, Retries: true})
			f.agents.On("Get", mock.Anything, "h1").Return(coderAgent, nil)
			f.agents.On("HasProgramEnded", "h1").Return(false)
			f.programs.On("WakeOutlook", mock.Anything).Return(agentprogram.WakeOutlookWoken)
			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil)
			frozen := f.agents.On("IsProjectFrozen", "p1").Return(false)
			f.becomesIdle(t, coderClaims)
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))

			frozen.Return(true)
			f.passes(t, time.Hour)
			frozen.Return(false)
			f.useCase.AgentThawed(context.Background(), coderAgent)
			f.passes(t, wakeWait-time.Second)
			f.proxy.AssertNumberOfCalls(t, "Wake", 1)
			f.hasUnreadWaking("h1", true)
			f.passes(t, time.Second)

			f.proxy.AssertNumberOfCalls(t, "Wake", 2)
		})
	})
	t.Run("a thaw leaves a working agent alone, and a store that fails is only logged", func(t *testing.T) {
		f := newWakeFixture()
		f.useCase.AgentThawed(context.Background(), coderAgent)
		f.becomesIdle(t, coderClaims)
		f.messages.On("HasUnreadWakingMessage", mock.Anything, "p1", "h1").Return(false, errBoom)

		f.useCase.AgentThawed(context.Background(), coderAgent)

		f.messages.AssertNumberOfCalls(t, "HasUnreadWakingMessage", 2)
		f.proxy.AssertNotCalled(t, "Wake", mock.Anything, mock.Anything)
	})
	t.Run("an agent in the Spawn Queue is not woken: its first turn hands the message out", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()

			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))

			f.proxy.AssertNotCalled(t, "Wake", mock.Anything, mock.Anything)
			f.handsOut("h1", "use JWT")
			assert.Equal(t, []string{"use JWT"}, f.moment(t, coderClaims, TurnMomentTurnBegan))
		})
	})
}

func TestAgentWakeUseCase_AgentCameToRest(t *testing.T) {
	t.Run("an agent whose program told no hook is idle, and woken for what is unread", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := newWakeFixture()
			f.handsOut("h1")
			f.moment(t, coderClaims, TurnMomentTurnBegan)
			f.hasUnreadWaking("h1", true)
			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil).Once()

			f.useCase.AgentCameToRest(context.Background(), coderAgent, now.Add(time.Second))
			synctest.Wait()
			f.useCase.AgentCameToRest(context.Background(), coderAgent, now.Add(2*time.Second))

			f.proxy.AssertExpectations(t)
			f.messages.AssertNumberOfCalls(t, "HasUnreadWakingMessage", 1)
		})
	})
	t.Run("a turn begun since then overrules it", func(t *testing.T) {
		f := newWakeFixture()
		f.handsOut("h1")
		f.moment(t, coderClaims, TurnMomentTurnBegan)

		f.useCase.AgentCameToRest(context.Background(), coderAgent, now.Add(-time.Second))

		f.messages.AssertNotCalled(t, "HasUnreadWakingMessage", mock.Anything, mock.Anything, mock.Anything)
	})
	t.Run("a store that fails is only logged", func(t *testing.T) {
		f := newWakeFixture()
		f.messages.On("HasUnreadWakingMessage", mock.Anything, "p1", "h1").Return(false, errBoom)

		f.useCase.AgentCameToRest(context.Background(), coderAgent, now)

		f.proxy.AssertNotCalled(t, "Wake", mock.Anything, mock.Anything)
	})
}

func TestAgentWakeUseCase_WhereNobodyIsWoken(t *testing.T) {
	tooOld, unsupported, ended := coderAgent, coderAgent, coderAgent
	tooOld.Program, unsupported.UnsupportedProgram, ended.Status = agentprogram.AgentProgramJunie, true, agent.AgentStatusExited
	for name, tt := range map[string]struct {
		settings  AgentWakeSettingsVo
		recipient agent.AgentDto
	}{
		"Agent Wake is off":                  {settings: AgentWakeSettingsVo{WakeWait: wakeWait}, recipient: coderAgent},
		"the program cannot be woken":        {settings: AgentWakeSettingsVo{Enabled: true, WakeWait: wakeWait}, recipient: tooOld},
		"the program is not a supported one": {settings: AgentWakeSettingsVo{Enabled: true, WakeWait: wakeWait}, recipient: unsupported},
		"the agent has ended":                {settings: AgentWakeSettingsVo{Enabled: true, WakeWait: wakeWait}, recipient: ended},
	} {
		t.Run(name+": the message is kept, and the turn moments still hand it out", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := onWith(tt.settings)
				f.agents.On("Get", mock.Anything, "h1").Return(tt.recipient, nil)
				f.agents.On("IsProjectFrozen", "p1").Return(false)
				f.agents.On("HasProgramEnded", "h1").Return(false)
				f.programs.On("WakeOutlook", agentprogram.AgentProgramClaudeCode).Return(agentprogram.WakeOutlookWoken)
				f.programs.On("WakeOutlook", agentprogram.AgentProgramJunie).Return(agentprogram.WakeOutlookNotWoken)
				f.becomesIdle(t, coderClaims)

				f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))

				assert.Equal(t, agentprogram.WakeOutlookNotWoken, f.useCase.Outlook(tt.recipient))
				f.proxy.AssertNotCalled(t, "Wake", mock.Anything, mock.Anything)
				f.hasUnreadWaking("h1", true)
				f.handsOut("h1", "use JWT")
				assert.Equal(t, []string{"use JWT"}, f.moment(t, coderClaims, TurnMomentTurnEnded))
			})
		})
	}
	t.Run("a program with no way of waking, or not running any more, fails the try", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := onWith(AgentWakeSettingsVo{Enabled: true, WakeWait: wakeWait, Retries: true})
			noWay := agent.AgentDto{ID: "x1", ProjectID: "p1", Status: agent.AgentStatusRunning, Program: agentprogram.AgentProgramCodex}
			gone := agent.AgentDto{ID: "x2", ProjectID: "p1", Status: agent.AgentStatusRunning, Program: agentprogram.AgentProgramClaudeCode}
			f.agents.On("Get", mock.Anything, "x1").Return(noWay, nil)
			f.agents.On("Get", mock.Anything, "x2").Return(gone, nil)
			f.agents.On("RunningProgram", "x2").Return(nil, agent.ErrAgentNotRunning)
			f.agents.On("IsProjectFrozen", "p1").Return(false)
			f.agents.On("HasProgramEnded", mock.Anything).Return(false)
			f.programs.On("WakeOutlook", mock.Anything).Return(agentprogram.WakeOutlookWoken)
			f.messages.On("HasUnreadWakingMessage", mock.Anything, "p1", mock.Anything).Return(true, nil)

			for _, stuck := range []agent.AgentDto{noWay, gone} {
				f.useCase.AgentCameToRest(context.Background(), stuck, now)
				synctest.Wait()
				for range 3 {
					f.passes(t, 0)
				}
				assert.Equal(t, agentprogram.WakeOutlookCannotBeWoken, f.useCase.Outlook(stuck))
			}
		})
	})
	t.Run("without background jobs a try that came to nothing gives way to the next message", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := onWith(AgentWakeSettingsVo{Enabled: true, WakeWait: wakeWait})
			f.agents.On("Get", mock.Anything, "h1").Return(coderAgent, nil)
			f.agents.On("IsProjectFrozen", "p1").Return(false)
			f.agents.On("HasProgramEnded", "h1").Return(false)
			f.programs.On("WakeOutlook", mock.Anything).Return(agentprogram.WakeOutlookWoken)
			f.proxy.On("Wake", mock.Anything, mock.Anything).Return(nil)
			f.becomesIdle(t, coderClaims)
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
			f.proxy.AssertNumberOfCalls(t, "Wake", 1)

			f.clock = f.clock.Add(wakeWait)
			f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))

			f.proxy.AssertNumberOfCalls(t, "Wake", 2)
		})
	})
}

func TestAgentWakeUseCase_Await(t *testing.T) {
	woken := WakeCallVo{Outcome: WakeCallWake, Text: nudge}
	t.Run("the command of the agent's own program waits in the line", func(t *testing.T) {
		f := newWakeFixture()
		f.line.On("Await", mock.Anything, "h1").Return(woken, nil)

		call, err := f.useCase.Await(context.Background(), coderClaims, hookOrigin)

		require.NoError(t, err)
		assert.Equal(t, woken, call)
	})
	t.Run("any other command is refused", func(t *testing.T) {
		f := newWakeFixture()
		foreign := agent.HookOriginVo{Protocol: "opencode", FromAgentWork: true}
		f.agents.On("CheckHookOrigin", "h1", foreign).Return(agent.ErrReportOriginNotProgram)

		_, foreignErr := f.useCase.Await(context.Background(), coderClaims, foreign)
		_, namelessErr := f.useCase.Await(context.Background(), coderClaims, agent.HookOriginVo{})

		assert.ErrorIs(t, foreignErr, agent.ErrReportOriginNotProgram)
		assert.ErrorIs(t, namelessErr, agent.ErrReportOriginNotProgram)
		f.line.AssertNotCalled(t, "Await", mock.Anything, mock.Anything)
	})
	t.Run("with Agent Wake off it is let go at once", func(t *testing.T) {
		f := onWith(AgentWakeSettingsVo{WakeWait: wakeWait})

		call, err := f.useCase.Await(context.Background(), coderClaims, hookOrigin)

		require.NoError(t, err)
		assert.Equal(t, WakeCallVo{Outcome: WakeCallReplaced}, call)
	})
}

func TestAgentWakeUseCase_Stop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newWakeFixture()
		f.becomesIdle(t, coderClaims)
		f.proxy.On("Wake", mock.Anything, mock.Anything).Run(func(arguments mock.Arguments) { <-arguments.Get(0).(context.Context).Done() }).Return(context.Canceled).Once()
		f.delivers(t, message(t, leadAgent, "h1", MessageKindRequest))
		f.line.On("Close").Return().Once()

		f.useCase.Stop()
		synctest.Wait()

		f.line.AssertExpectations(t)
		assert.Equal(t, agentprogram.WakeOutlookWoken, f.useCase.Outlook(coderAgent), "a wake cut off by the stop is no failed try")
	})
}
