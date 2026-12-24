package window

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

func TestAgentDto_Status(t *testing.T) {
	zero, one := 0, 1
	tests := []struct {
		name          string
		agent         AgentDto
		expectedWord  string
		expectedStyle string
		expectedDot   string
	}{
		{"Running", AgentDto{Status: AgentStatusRunning}, "RUN", canvas.StyleEmerald.Render("x"), canvas.StyleEmerald.Render("●")},
		{"Starting", AgentDto{Status: AgentStatusStarting}, "START", canvas.StyleAmber.Render("x"), canvas.StyleAmber.Render("●")},
		{"Queued shows its place", AgentDto{Status: AgentStatusQueued, QueuePosition: 2}, "QUEUE #2", canvas.StyleAmber.Render("x"), canvas.StyleAmber.Render("●")},
		{"Frozen", AgentDto{Status: AgentStatusFrozen}, "FROZEN", canvas.StyleCyan.Render("x"), canvas.StyleCyan.Render("●")},
		{"A clean exit is muted", AgentDto{Status: AgentStatusExited, ExitCode: &zero}, "EXIT 0", canvas.StyleMuted.Render("x"), canvas.StyleMuted.Render("○")},
		{"A failing exit is rose", AgentDto{Status: AgentStatusExited, ExitCode: &one}, "EXIT 1", canvas.StyleRose.Render("x"), canvas.StyleMuted.Render("○")},
		{"An exit with an unknown code", AgentDto{Status: AgentStatusExited}, "EXIT", canvas.StyleMuted.Render("x"), canvas.StyleMuted.Render("○")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expectedWord, tt.agent.StatusWord())
			assert.Equal(t, tt.expectedStyle, tt.agent.StatusStyle().Render("x"))
			assert.Equal(t, tt.expectedDot, tt.agent.StatusDot())
		})
	}
}

func TestAgentDto_ResumeLabel(t *testing.T) {
	tests := []struct {
		name          string
		agent         AgentDto
		expectedEnded bool
		expectedLabel string
	}{
		{name: "Running agent has no resume label", agent: AgentDto{Status: AgentStatusRunning}, expectedLabel: ""},
		{name: "Exited resumable agent says resumable", agent: AgentDto{Status: AgentStatusExited, ExitReason: ExitReasonDaemonStopped, Resumable: true}, expectedEnded: true, expectedLabel: "resumable"},
		{name: "Interrupted non-resumable agent says cannot be resumed", agent: AgentDto{Status: AgentStatusExited, ExitReason: ExitReasonInterruptedByRestart}, expectedEnded: true, expectedLabel: "cannot be resumed"},
		{name: "Daemon-stopped non-resumable agent says cannot be resumed", agent: AgentDto{Status: AgentStatusExited, ExitReason: ExitReasonDaemonStopped}, expectedEnded: true, expectedLabel: "cannot be resumed"},
		{name: "Developer-stopped agent has no resume label", agent: AgentDto{Status: AgentStatusExited, ExitReason: ExitReasonStopped}, expectedLabel: ""},
		{name: "Naturally exited agent has no resume label", agent: AgentDto{Status: AgentStatusExited, ExitReason: ExitReasonProcessExited}, expectedLabel: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expectedEnded, tt.agent.EndedByRestart())
			assert.Equal(t, tt.expectedLabel, tt.agent.ResumeLabel())
		})
	}
}

func TestAgentDto_HasBoardWarning(t *testing.T) {
	zero, one, sigterm := 0, 1, 143
	tests := []struct {
		name     string
		agent    AgentDto
		expected bool
	}{
		{name: "Running does not warn", agent: AgentDto{Status: AgentStatusRunning}, expected: false},
		{name: "Frozen warns", agent: AgentDto{Status: AgentStatusFrozen}, expected: true},
		{name: "Clean exit 0 does not warn", agent: AgentDto{Status: AgentStatusExited, ExitCode: &zero, ExitReason: ExitReasonProcessExited}, expected: false},
		{name: "Non-zero self exit warns", agent: AgentDto{Status: AgentStatusExited, ExitCode: &one, ExitReason: ExitReasonProcessExited}, expected: true},
		{name: "Start failed warns", agent: AgentDto{Status: AgentStatusExited, ExitReason: ExitReasonStartFailed}, expected: true},
		{name: "Crash cut-off warns", agent: AgentDto{Status: AgentStatusExited, ExitReason: ExitReasonInterruptedByRestart}, expected: true},
		{name: "Developer stopped with signal code does not warn", agent: AgentDto{Status: AgentStatusExited, ExitCode: &sigterm, ExitReason: ExitReasonStopped}, expected: false},
		{name: "Clean daemon stop with signal code does not warn", agent: AgentDto{Status: AgentStatusExited, ExitCode: &sigterm, ExitReason: ExitReasonDaemonStopped}, expected: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.agent.HasBoardWarning())
		})
	}
}

func TestMergeOutcomeDto_Summary(t *testing.T) {
	tests := []struct {
		name     string
		outcome  MergeOutcomeDto
		expected string
	}{
		{name: "Success: a merge names the branch and the short change id", outcome: MergeOutcomeDto{Merged: true, BaseBranch: "main", MergedCommit: "1a2b3c4d5e6f7a8b9c0d"}, expected: "merged cajex/a into main as 1a2b3c4d5e6f"},
		{name: "Success: a short change id is shown whole", outcome: MergeOutcomeDto{Merged: true, BaseBranch: "main", MergedCommit: "1a2b"}, expected: "merged cajex/a into main as 1a2b"},
		{name: "Fail: a conflict names its files", outcome: MergeOutcomeDto{BaseBranch: "main", ConflictingPaths: []string{"a.go", "b.go"}}, expected: "conflict merging cajex/a into main, nothing was merged: a.go, b.go"},
		{name: "Fail: an outcome that is neither merged nor a conflict says so", outcome: MergeOutcomeDto{}, expected: "merging cajex/a ended without an outcome, nothing was merged"},
		{name: "Fail: a conflict in many files names three and counts the rest", outcome: MergeOutcomeDto{BaseBranch: "main", ConflictingPaths: []string{"a", "b", "c", "d", "e"}}, expected: "conflict merging cajex/a into main, nothing was merged: a, b, c +2 more"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.outcome.Summary("cajex/a"))
		})
	}
}

func TestResumeProjectDto_Notice(t *testing.T) {
	tests := []struct {
		name     string
		result   ResumeProjectDto
		expected string
	}{
		{name: "Empty result says no agent to resume", result: ResumeProjectDto{}, expected: "no agent to resume"},
		{
			name: "Resumed only",
			result: ResumeProjectDto{Agents: []ResumedAgentDto{
				{AgentID: "a1", Name: "lead", Outcome: ResumeOutcomeResumed},
				{AgentID: "a2", Name: "coder", Outcome: ResumeOutcomeResumed},
			}},
			expected: "resumed 2",
		},
		{
			name: "Mixed resumed, queued, not resumable and failed with sanitized text",
			result: ResumeProjectDto{Agents: []ResumedAgentDto{
				{AgentID: "a1", Name: "lead", Outcome: ResumeOutcomeResumed},
				{AgentID: "a2", Name: "coder", Outcome: ResumeOutcomeQueued, QueuePosition: 1},
				{AgentID: "a3", Name: "rev\x1b[2J", Outcome: ResumeOutcomeNotResumable, Reason: "aider cannot be resumed"},
				{AgentID: "a4", Name: "gone", Outcome: ResumeOutcomeNotResumable, Reason: "its folder is gone"},
				{AgentID: "a5", Name: "bad", Outcome: ResumeOutcomeFailed, Reason: "cannot start\nnow"},
			}},
			expected: "resumed 1 · queued 1 · not resumable: rev (aider cannot be resumed), gone (its folder is gone) · failed: bad (cannot start now)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.result.Notice())
		})
	}
}

func TestAgentDto_Note(t *testing.T) {
	for expected, agent := range map[string]AgentDto{
		"":                    {},
		"no turn reminder":    {LacksTurnReminders: true},
		"cannot be woken":     {CannotBeWoken: true, LacksTurnReminders: true},
		"unsupported program": {UnsupportedProgram: true, LacksTurnReminders: true},
	} {
		assert.Equal(t, expected, agent.Note())
	}
}

func TestAgentProgramDto_WakeNote(t *testing.T) {
	assert.Equal(t, "not woken", AgentProgramDto{}.WakeNote())
	assert.Equal(t, "woken, not yet tried", AgentProgramDto{WakesIdleAgents: true}.WakeNote())
	assert.Equal(t, "woken", AgentProgramDto{WakesIdleAgents: true, WasWakeTried: true}.WakeNote())
}

func TestAgentDto_EndedBefore(t *testing.T) {
	opened := time.UnixMilli(1000)
	tests := []struct {
		name     string
		agent    AgentDto
		expected bool
	}{
		{"Ended before", AgentDto{Status: AgentStatusExited, ExitedAtUnixMilli: 999}, true},
		{"Ended at that moment", AgentDto{Status: AgentStatusExited, ExitedAtUnixMilli: 1000}, false},
		{"Still running", AgentDto{Status: AgentStatusRunning}, false},
		{"Resumable", AgentDto{Status: AgentStatusExited, ExitedAtUnixMilli: 1, Resumable: true}, false},
		{"Ended by a restart", AgentDto{Status: AgentStatusExited, ExitedAtUnixMilli: 1, ExitReason: ExitReasonInterruptedByRestart}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { assert.Equal(t, tt.expected, tt.agent.EndedBefore(opened)) })
	}
}

func TestAgentDto_TypingRefusal(t *testing.T) {
	for status, expected := range map[AgentStatus]string{
		AgentStatusExited: "ui has ended", AgentStatusQueued: "ui is waiting in the spawn queue", AgentStatusFrozen: "ui is frozen",
		AgentStatusStarting: "ui is still starting", AgentStatusRunning: "",
	} {
		assert.Equal(t, expected, AgentDto{Name: "ui", Status: status}.TypingRefusal())
	}
}
