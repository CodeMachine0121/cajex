package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

type quietNoticeFixture struct {
	useCase  *QuietNoticeUseCase
	agents   *MockAgentRunner
	messages *MockMessageRepository
	sent     *[]Message
}

var quietCoder = agent.AgentDto{ID: "coder-1", ProjectID: "p1", Name: "coder", ParentAgentID: "lead", Status: agent.AgentStatusRunning}

func newQuietNoticeFixture(quietTime time.Duration) quietNoticeFixture {
	fixture := quietNoticeFixture{agents: new(MockAgentRunner), messages: new(MockMessageRepository), sent: &[]Message{}}
	fixture.useCase = NewQuietNoticeUseCase(fixture.agents, fixture.messages, newQuietInboxes(fixture.agents, fixture.messages), quietTime, func() time.Time { return now })
	return fixture
}

// quietSince lets coder be quiet for two minutes in a spell that began at the moment given.
func (f quietNoticeFixture) quietSince(since, workGivenAt time.Time) {
	f.agents.On("QuietSubAgents", 2*time.Minute).Return([]agent.QuietAgentDto{{Agent: quietCoder, QuietFor: 2*time.Minute + 300*time.Millisecond, Since: since, WorkGivenAt: workGivenAt}})
	f.agents.On("SettleQuietSpell", "coder-1", since).Return().Maybe()
}

func (f quietNoticeFixture) leadIs(status agent.AgentStatus, programEnded bool) {
	f.agents.On("Get", mock.Anything, "lead").Return(agent.AgentDto{ID: "lead", ProjectID: "p1", Status: status}, nil)
	f.agents.On("HasProgramEnded", "lead").Return(programEnded).Maybe()
}

// history tells when coder last reported and when lead last sent it a Message; zero for never.
func (f quietNoticeFixture) history(reportedAt, messagedAt time.Time) {
	answer := func(sender, recipient string, kind MessageKind, at time.Time) {
		call := f.messages.On("FindLastBetween", mock.Anything, "p1", sender, recipient, kind).Maybe()
		if at.IsZero() {
			call.Return(nil, ErrMessageNotFound)
			return
		}
		call.Return(&Message{CreatedAt: at}, nil)
	}
	answer("coder-1", "lead", MessageKindResultReport, reportedAt)
	answer("lead", "coder-1", MessageKindRequest, messagedAt)
}

func (f quietNoticeFixture) prints(output ...string) {
	f.agents.On("Look", mock.Anything, "coder-1").Return(agent.AgentLookDto{Agent: quietCoder, Output: output, OutputKept: true}, nil).Maybe()
}

func (f quietNoticeFixture) storeTakes(err error) {
	f.messages.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		*f.sent = append(*f.sent, *args.Get(1).(*Message))
	}).Return(err).Maybe()
}

func TestQuietNoticeUseCase_GiveDueNotices(t *testing.T) {
	began := now.Add(-2 * time.Minute)
	tests := []struct {
		name         string
		reportedAt   time.Time
		messagedAt   time.Time
		typedAt      time.Time
		lead         agent.AgentStatus
		leadEnded    bool
		expectedTold bool
	}{
		{name: "never reported", lead: agent.AgentStatusRunning, expectedTold: true},
		{name: "never reported, its parent frozen", lead: agent.AgentStatusFrozen, expectedTold: true},
		{name: "reported and given nothing since", reportedAt: began, messagedAt: began.Add(-time.Hour), typedAt: began.Add(-time.Minute), lead: agent.AgentStatusRunning},
		{name: "reported, then sent a message", reportedAt: began.Add(-time.Hour), messagedAt: began, lead: agent.AgentStatusRunning, expectedTold: true},
		{name: "reported, then typed to", reportedAt: began.Add(-time.Hour), typedAt: began, lead: agent.AgentStatusRunning, expectedTold: true},
		{name: "typed to after an older message", reportedAt: began.Add(-time.Hour), messagedAt: began.Add(-2 * time.Hour), typedAt: began, lead: agent.AgentStatusRunning, expectedTold: true},
		{name: "its parent has ended", lead: agent.AgentStatusExited},
		{name: "its parent's program has just ended", lead: agent.AgentStatusRunning, leadEnded: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newQuietNoticeFixture(2 * time.Minute)
			fixture.quietSince(began, tt.typedAt)
			fixture.leadIs(tt.lead, tt.leadEnded)
			fixture.history(tt.reportedAt, tt.messagedAt)
			fixture.prints("Allow this command?", "> yes")
			fixture.storeTakes(nil)

			require.NoError(t, fixture.useCase.GiveDueNotices(context.Background()))

			// Told or not, the spell needs no second look.
			fixture.agents.AssertCalled(t, "SettleQuietSpell", "coder-1", began)
			if !tt.expectedTold {
				assert.Empty(t, *fixture.sent)
				return
			}
			require.Len(t, *fixture.sent, 1)
			notice := (*fixture.sent)[0]
			assert.Equal(t, "coder (coder-1) has been quiet for 2m0s\n\nRecent output:\nAllow this command?\n> yes", notice.Body)
			assert.Equal(t, "quiet_notice", notice.Kind)
			assert.Equal(t, []string{"p1", "coder-1", "coder", "lead"}, []string{notice.ProjectID, notice.SenderAgentID, notice.SenderName, notice.RecipientAgentID})
			assert.Equal(t, now, notice.CreatedAt)
		})
	}

	t.Run("a parent that is no longer known is not told", func(t *testing.T) {
		fixture := newQuietNoticeFixture(2 * time.Minute)
		fixture.quietSince(began, time.Time{})
		fixture.agents.On("Get", mock.Anything, "lead").Return(nil, agent.ErrAgentNotFound)

		require.NoError(t, fixture.useCase.GiveDueNotices(context.Background()))

		fixture.agents.AssertCalled(t, "SettleQuietSpell", "coder-1", began)
	})
	t.Run("turned off, nobody is even looked at", func(t *testing.T) {
		fixture := newQuietNoticeFixture(0)

		require.NoError(t, fixture.useCase.GiveDueNotices(context.Background()))

		fixture.agents.AssertNotCalled(t, "QuietSubAgents", mock.Anything)
	})
}

func TestQuietNoticeUseCase_AFailedNoticeIsTriedAgain(t *testing.T) {
	began := now.Add(-2 * time.Minute)
	tests := []struct {
		name  string
		setup func(f quietNoticeFixture)
	}{
		{name: "the parent cannot be read", setup: func(f quietNoticeFixture) {
			f.agents.On("Get", mock.Anything, "lead").Return(nil, errBoom)
		}},
		{name: "the reports cannot be read", setup: func(f quietNoticeFixture) {
			f.leadIs(agent.AgentStatusRunning, false)
			f.messages.On("FindLastBetween", mock.Anything, "p1", "coder-1", "lead", MessageKindResultReport).Return(nil, errBoom)
		}},
		{name: "the messages cannot be read", setup: func(f quietNoticeFixture) {
			f.leadIs(agent.AgentStatusRunning, false)
			f.messages.On("FindLastBetween", mock.Anything, "p1", "coder-1", "lead", MessageKindResultReport).Return(nil, ErrMessageNotFound)
			f.messages.On("FindLastBetween", mock.Anything, "p1", "lead", "coder-1", MessageKindRequest).Return(nil, errBoom)
		}},
		{name: "the agent cannot be looked at", setup: func(f quietNoticeFixture) {
			f.leadIs(agent.AgentStatusRunning, false)
			f.history(time.Time{}, time.Time{})
			f.agents.On("Look", mock.Anything, "coder-1").Return(agent.AgentLookDto{}, errBoom)
		}},
		{name: "the notice cannot be stored", setup: func(f quietNoticeFixture) {
			f.leadIs(agent.AgentStatusRunning, false)
			f.history(time.Time{}, time.Time{})
			f.prints("x")
			f.storeTakes(errBoom)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newQuietNoticeFixture(2 * time.Minute)
			fixture.quietSince(began, time.Time{})
			tt.setup(fixture)

			err := fixture.useCase.GiveDueNotices(context.Background())

			assert.ErrorIs(t, err, errBoom)
			fixture.agents.AssertNotCalled(t, "SettleQuietSpell", mock.Anything, mock.Anything)
		})
	}
}

func TestQuietNoticeUseCase_AgentEnded(t *testing.T) {
	tests := []struct {
		name         string
		quietTime    time.Duration
		parent       string
		reportedAt   time.Time
		workGivenAt  time.Time
		storeError   error
		expectedBody string
	}{
		{name: "without a result report", quietTime: time.Minute, parent: "lead", expectedBody: "coder (coder-1) ended without a result report\n\nRecent output:\nmodel nova-9 not found"},
		{name: "given work after its report", quietTime: time.Minute, parent: "lead", reportedAt: now.Add(-time.Hour), workGivenAt: now, expectedBody: "coder (coder-1) ended without a result report\n\nRecent output:\nmodel nova-9 not found"},
		{name: "after its report", quietTime: time.Minute, parent: "lead", reportedAt: now},
		{name: "a Root Agent", quietTime: time.Minute},
		{name: "notices turned off", parent: "lead"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newQuietNoticeFixture(tt.quietTime)
			fixture.leadIs(agent.AgentStatusRunning, false)
			fixture.history(tt.reportedAt, time.Time{})
			fixture.prints("model nova-9 not found")
			fixture.storeTakes(nil)
			ended := quietCoder
			ended.ParentAgentID = tt.parent

			fixture.useCase.AgentEnded(context.Background(), agent.EndedAgentDto{Agent: ended, WorkGivenAt: tt.workGivenAt})

			if tt.expectedBody == "" {
				assert.Empty(t, *fixture.sent)
				return
			}
			require.Len(t, *fixture.sent, 1)
			assert.Equal(t, tt.expectedBody, (*fixture.sent)[0].Body)
		})
	}

	t.Run("a notice that cannot be stored harms nobody", func(t *testing.T) {
		fixture := newQuietNoticeFixture(time.Minute)
		fixture.leadIs(agent.AgentStatusRunning, false)
		fixture.history(time.Time{}, time.Time{})
		fixture.prints("x")
		fixture.storeTakes(errBoom)

		assert.NotPanics(t, func() {
			fixture.useCase.AgentEnded(context.Background(), agent.EndedAgentDto{Agent: quietCoder})
		})
	})
}

func TestQuietNoticeDomain_Output(t *testing.T) {
	const heading = "coder (coder-1) ended without a result report\n\n"
	wide := strings.Repeat("w", 40<<10)
	tests := []struct {
		name     string
		look     agent.AgentLookDto
		expected string
	}{
		{name: "nothing printed", look: agent.AgentLookDto{Agent: quietCoder, OutputKept: true}, expected: heading + "Recent output:\n(none)"},
		{name: "output not available", look: agent.AgentLookDto{Agent: quietCoder}, expected: heading + "Its output is not available."},
		{name: "the oldest lines go when they do not fit in a message", look: agent.AgentLookDto{Agent: quietCoder, OutputKept: true, Output: []string{wide, wide, "last"}}, expected: heading + "Recent output:\n" + wide + "\nlast"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := NewQuietNoticeDomain(tt.look, time.Time{}, time.Time{}).EndedBody()

			assert.Equal(t, tt.expected, body)
			_, err := NewMessageDomain(MessageDraftDto{ProjectID: "p1", Sender: quietCoder, RecipientID: "lead", Kind: MessageKindQuietNotice, Body: body}, now)
			assert.NoError(t, err)
		})
	}
}
