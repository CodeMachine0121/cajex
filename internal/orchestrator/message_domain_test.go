package orchestrator

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

func TestNewMessageDomain(t *testing.T) {
	sender := agent.AgentDto{ID: "r1", Name: "R1"}
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name          string
		body          string
		expectedError error
	}{
		{name: "Success", body: "use JWT"},
		{name: "Success: exactly 64 KiB", body: strings.Repeat("x", 64<<10)},
		{name: "Fail: empty body", body: "", expectedError: ErrMessageBodyRequired},
		{name: "Fail: blank body", body: " \n\t", expectedError: ErrMessageBodyRequired},
		{name: "Fail: one byte over 64 KiB", body: strings.Repeat("x", 64<<10+1), expectedError: ErrMessageBodyTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			message, err := NewMessageDomain(MessageDraftDto{ProjectID: "p1", Sender: sender, RecipientID: "h1", Kind: MessageKindRequest, Body: tt.body}, now)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Regexp(t, `^msg-[0-9a-f]{12}$`, message.ID())
			record := message.ToEntity()
			assert.Equal(t, Message{
				ID: message.ID(), ProjectID: "p1", SenderAgentID: "r1", SenderName: "R1", RecipientAgentID: "h1",
				Kind: "message", Body: tt.body, CreatedAt: now, WakesRecipient: true,
			}, *record)
			assert.Nil(t, record.ReadAt)
		})
	}

	t.Run("every message has its own identity", func(t *testing.T) {
		first, err := NewMessageDomain(MessageDraftDto{ProjectID: "p1", Sender: sender, RecipientID: "h1", Kind: MessageKindRequest, Body: "a"}, now)
		require.NoError(t, err)
		second, err := NewMessageDomain(MessageDraftDto{ProjectID: "p1", Sender: sender, RecipientID: "h1", Kind: MessageKindRequest, Body: "a"}, now)
		require.NoError(t, err)

		assert.NotEqual(t, first.ID(), second.ID())
	})
}

func TestMessage_ToDto(t *testing.T) {
	sentAt := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

	dto := Message{ID: "m1", SenderAgentID: "r1", SenderName: "R1", Kind: "result_report", Body: "done", CreatedAt: sentAt}.ToDto()

	assert.Equal(t, InboxMessageDto{MessageID: "m1", SenderAgentID: "r1", SenderName: "R1", Kind: MessageKindResultReport, Body: "done", SentAt: sentAt}, dto)
}

func TestMessage_Excerpt(t *testing.T) {
	assert.Equal(t, "which port?", Message{Body: "which port?"}.Excerpt())
	assert.Equal(t, strings.Repeat("字", 80), Message{Body: strings.Repeat("字", 81)}.Excerpt(), "at most eighty characters")
}

func TestResultReportDomain_Body(t *testing.T) {
	sender := agent.AgentDto{ID: "a-h1", Name: "H1"}
	tests := []struct {
		name         string
		link         *AgentWorktree
		stats        worktree.DiffStatsDto
		countFailure error
		summary      string
		expected     string
	}{
		{
			name:     "with its worktree and its changes",
			link:     &AgentWorktree{Branch: "cajex/worker-auth", BaseBranch: "main"},
			stats:    worktree.DiffStatsDto{FilesChanged: 1, Insertions: 3},
			summary:  "login done",
			expected: "Result report from H1 (a-h1) on branch cajex/worker-auth (base main)\n1 files changed, 3 insertions(+), 0 deletions(-)\n\nlogin done",
		},
		{
			name:     "the base the changes were counted against replaces the one recorded at spawn",
			link:     &AgentWorktree{Branch: "cajex/worker-auth", BaseBranch: "cajex/deleted"},
			stats:    worktree.DiffStatsDto{BaseBranch: "main", FilesChanged: 2, Deletions: 1},
			summary:  "login done",
			expected: "Result report from H1 (a-h1) on branch cajex/worker-auth (base main)\n2 files changed, 0 insertions(+), 1 deletions(-)\n\nlogin done",
		},
		{
			name:         "counts that could not be taken are reported as unavailable",
			link:         &AgentWorktree{Branch: "cajex/worker-auth", BaseBranch: "cajex/deleted"},
			countFailure: worktree.ErrBaseBranchNotFound,
			summary:      "login done",
			expected:     "Result report from H1 (a-h1) on branch cajex/worker-auth (base cajex/deleted)\nchange counts unavailable: base branch not found\n\nlogin done",
		},
		{
			name:     "without a worktree there is no branch and no change",
			summary:  "nothing to do",
			expected: "Result report from H1 (a-h1)\n0 files changed, 0 insertions(+), 0 deletions(-)\n\nnothing to do",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary, err := NewResultSummaryVo(tt.summary)
			require.NoError(t, err)

			assert.Equal(t, tt.expected, NewResultReportDomain(sender, tt.link, tt.stats, tt.countFailure, summary).Body())
		})
	}
}

func TestNewResultSummaryVo(t *testing.T) {
	tests := []struct {
		name          string
		summary       string
		expectedError error
	}{
		{name: "Success: an empty summary", summary: ""},
		{name: "Success: exactly 48 KiB", summary: strings.Repeat("x", 48<<10)},
		{name: "Fail: one byte over 48 KiB names its size and the limit", summary: strings.Repeat("x", 48<<10+1), expectedError: ErrResultSummaryTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewResultSummaryVo(tt.summary)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				assert.EqualError(t, err, "result summary is too long: 49153 bytes, at most 49152")
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestMessageRateDomain(t *testing.T) {
	start := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	t.Run("Messages under the limit are allowed, the next one is refused and flags the project", func(t *testing.T) {
		rate := NewMessageRateDomain(3)

		for range 3 {
			assert.True(t, rate.Allow("shop", start))
		}
		refusedAt := start.Add(time.Second)
		assert.False(t, rate.Allow("shop", refusedAt))

		warning, flagged := rate.Warning("shop")
		require.True(t, flagged)
		assert.Equal(t, RateLimitWarningDto{ProjectID: "shop", RefusedCount: 1, LastRefusedAt: refusedAt, LimitPerMinute: 3}, warning)
		assert.False(t, rate.Allow("shop", refusedAt.Add(time.Second)))
		warning, _ = rate.Warning("shop")
		assert.Equal(t, 2, warning.RefusedCount)
	})
	t.Run("Messages older than a minute no longer count", func(t *testing.T) {
		rate := NewMessageRateDomain(3)
		rate.Allow("shop", start)
		rate.Allow("shop", start.Add(10*time.Second))
		rate.Allow("shop", start.Add(20*time.Second))

		assert.False(t, rate.Allow("shop", start.Add(59*time.Second)), "the oldest is still inside the window")
		assert.True(t, rate.Allow("shop", start.Add(60*time.Second)), "exactly a minute old no longer counts")
	})
	t.Run("The limit is per project", func(t *testing.T) {
		rate := NewMessageRateDomain(1)
		rate.Allow("shop", start)

		assert.False(t, rate.Allow("shop", start))
		assert.True(t, rate.Allow("blog", start))
		_, flagged := rate.Warning("blog")
		assert.False(t, flagged)
	})
	t.Run("A limit of 0 means no limit", func(t *testing.T) {
		rate := NewMessageRateDomain(0)
		for range 30 {
			assert.True(t, rate.Allow("shop", start))
		}
		assert.Empty(t, rate.Warnings())
		assert.Equal(t, 0, rate.Limit())
	})
	t.Run("Warnings are listed by project and clearing removes only that project's", func(t *testing.T) {
		rate := NewMessageRateDomain(1)
		for _, project := range []string{"shop", "blog"} {
			rate.Allow(project, start)
			rate.Allow(project, start)
		}

		warnings := rate.Warnings()
		require.Len(t, warnings, 2)
		assert.Equal(t, []string{"blog", "shop"}, []string{warnings[0].ProjectID, warnings[1].ProjectID})

		rate.Clear("shop")
		rate.Clear("ghost")
		_, flagged := rate.Warning("shop")
		assert.False(t, flagged)
		_, flagged = rate.Warning("ghost")
		assert.False(t, flagged)
		assert.Len(t, rate.Warnings(), 1)
		assert.Equal(t, 1, rate.Limit())
	})
	t.Run("A new warning starts again from one after it was cleared", func(t *testing.T) {
		rate := NewMessageRateDomain(1)
		rate.Allow("shop", start)
		rate.Allow("shop", start)
		rate.Clear("shop")

		rate.Allow("shop", start)

		warning, _ := rate.Warning("shop")
		assert.Equal(t, 1, warning.RefusedCount)
	})
}

func TestMessageRateDomain_Withdraw(t *testing.T) {
	start := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	t.Run("A withdrawn message gives its slot back", func(t *testing.T) {
		rate := NewMessageRateDomain(1)
		require.True(t, rate.Allow("shop", start))

		rate.Withdraw("shop", start)

		assert.True(t, rate.Allow("shop", start.Add(time.Second)))
	})
	t.Run("Only the named slot is given back", func(t *testing.T) {
		rate := NewMessageRateDomain(2)
		rate.Allow("shop", start)
		rate.Allow("shop", start.Add(time.Second))

		rate.Withdraw("shop", start.Add(time.Second))

		assert.True(t, rate.Allow("shop", start.Add(2*time.Second)))
		assert.False(t, rate.Allow("shop", start.Add(3*time.Second)))
	})
	t.Run("Withdrawing what was never counted changes nothing", func(t *testing.T) {
		rate := NewMessageRateDomain(1)
		rate.Allow("shop", start)

		rate.Withdraw("shop", start.Add(time.Hour))
		rate.Withdraw("ghost", start)

		assert.False(t, rate.Allow("shop", start.Add(time.Second)))
	})
}
