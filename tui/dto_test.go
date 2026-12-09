package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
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
		{"Running", AgentDto{Status: AgentStatusRunning}, "RUN", styleEmerald.Render("x"), styleEmerald.Render("●")},
		{"Starting", AgentDto{Status: AgentStatusStarting}, "START", styleAmber.Render("x"), styleAmber.Render("●")},
		{"Queued shows its place", AgentDto{Status: AgentStatusQueued, QueuePosition: 2}, "QUEUE #2", styleAmber.Render("x"), styleAmber.Render("●")},
		{"Frozen", AgentDto{Status: AgentStatusFrozen}, "FROZEN", styleCyan.Render("x"), styleCyan.Render("●")},
		{"A clean exit is muted", AgentDto{Status: AgentStatusExited, ExitCode: &zero}, "EXIT 0", styleMuted.Render("x"), styleMuted.Render("○")},
		{"A failing exit is rose", AgentDto{Status: AgentStatusExited, ExitCode: &one}, "EXIT 1", styleRose.Render("x"), styleMuted.Render("○")},
		{"An exit with an unknown code", AgentDto{Status: AgentStatusExited}, "EXIT", styleMuted.Render("x"), styleMuted.Render("○")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expectedWord, tt.agent.StatusWord())
			assert.Equal(t, tt.expectedStyle, tt.agent.StatusStyle().Render("x"))
			assert.Equal(t, tt.expectedDot, tt.agent.StatusDot())
		})
	}
}

func TestShellDto_Labels(t *testing.T) {
	tests := []struct {
		name          string
		shell         ShellDto
		expectedName  string
		expectedLabel string
	}{
		{name: "Success: a running shell reads its name", shell: ShellDto{Name: "main (2)"}, expectedName: "main (2)", expectedLabel: "main (2)"},
		{name: "Success: an exited shell says so", shell: ShellDto{Name: "main", Exited: true}, expectedName: "main", expectedLabel: "main · exited"},
		{name: "Success: escape sequences in a name are dropped", shell: ShellDto{Name: "ma\x1b[2Jin"}, expectedName: "main", expectedLabel: "main"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expectedName, tt.shell.DisplayName())
			assert.Equal(t, tt.expectedLabel, tt.shell.TabLabel())
		})
	}
}
