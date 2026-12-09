package workspace

import (
	"testing"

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
