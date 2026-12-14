package agents

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/window"
)

func intPtr(v int) *int { return &v }

func TestBoardTabsDomain_NavigationAndFallback(t *testing.T) {
	main := window.BoardDto{ID: "", Name: "Main"}
	search := window.BoardDto{ID: "b1", Name: "search"}
	billing := window.BoardDto{ID: "b2", Name: "billing"}

	t.Run("Apply defaults to Main, Next/Previous clamp at ends", func(t *testing.T) {
		tabs := NewBoardTabsDomain()
		tabs.Apply([]window.BoardDto{main, search, billing})

		shown, ok := tabs.Shown()
		require.True(t, ok)
		assert.Equal(t, "", shown.ID)

		tabs.Previous()
		assert.Equal(t, "", tabs.ShownID(), "clamped at Main")

		tabs.Next()
		assert.Equal(t, "b1", tabs.ShownID())
		tabs.Next()
		assert.Equal(t, "b2", tabs.ShownID())
		tabs.Next()
		assert.Equal(t, "b2", tabs.ShownID(), "clamped at last tab")

		tabs.Previous()
		tabs.Previous()
		assert.Equal(t, "", tabs.ShownID())
	})

	t.Run("When the shown Board is closed elsewhere, moves right else left", func(t *testing.T) {
		tabs := NewBoardTabsDomain()
		tabs.Apply([]window.BoardDto{main, search, billing})
		require.True(t, tabs.Show("b1"))

		// Close search -> right neighbour billing becomes shown.
		tabs.Apply([]window.BoardDto{main, billing})
		assert.Equal(t, "b2", tabs.ShownID())

		// Close billing -> left neighbour Main becomes shown.
		tabs.Apply([]window.BoardDto{main})
		assert.Equal(t, "", tabs.ShownID())
	})
}

func TestBoardTabsDomain_SummariesAndHitTest(t *testing.T) {
	main := window.BoardDto{ID: "", Name: "Main"}
	search := window.BoardDto{ID: "b1", Name: "search"}
	billing := window.BoardDto{ID: "b2", Name: "billing"}
	release := window.BoardDto{ID: "b3", Name: "release"}

	t.Run("Counts live agents, marks done only with >= 1 agent, warns on frozen or failures but not stopped", func(t *testing.T) {
		tabs := NewBoardTabsDomain()
		tabs.Apply([]window.BoardDto{main, search, billing, release})

		agents := []window.AgentDto{
			{AgentID: "a1", BoardID: "b1", Status: window.AgentStatusRunning},
			{AgentID: "a2", BoardID: "b1", Status: window.AgentStatusStarting},
			{AgentID: "a3", BoardID: "b1", Status: window.AgentStatusQueued},
			{AgentID: "a4", BoardID: "b1", Status: window.AgentStatusExited, ExitCode: intPtr(0), ExitReason: window.ExitReasonProcessExited},
			{AgentID: "b1", BoardID: "b2", Status: window.AgentStatusExited, ExitCode: intPtr(143), ExitReason: window.ExitReasonStopped},
			{AgentID: "b2", BoardID: "b2", Status: window.AgentStatusExited, ExitCode: intPtr(143), ExitReason: window.ExitReasonDaemonStopped},
		}

		summaries := tabs.Tabs(agents)
		require.Len(t, summaries, 4)

		assert.Equal(t, " search 2 ", summaries[1].Label())
		assert.False(t, summaries[1].Warning)
		assert.False(t, summaries[1].Done)

		assert.Equal(t, " billing ✓ ", summaries[2].Label())
		assert.False(t, summaries[2].Warning, "stopped and daemon-stopped agents are never warnings")
		assert.True(t, summaries[2].Done)

		assert.Equal(t, " release 0 ", summaries[3].Label(), "empty Board is not marked done")
		assert.False(t, summaries[3].Done)
	})

	t.Run("Warning triggers for frozen, non-zero exit, start failed, interrupted by restart", func(t *testing.T) {
		cases := []struct {
			name  string
			agent window.AgentDto
		}{
			{name: "frozen", agent: window.AgentDto{AgentID: "1", BoardID: "b1", Status: window.AgentStatusFrozen}},
			{name: "non-zero exit", agent: window.AgentDto{AgentID: "2", BoardID: "b1", Status: window.AgentStatusExited, ExitCode: intPtr(1), ExitReason: window.ExitReasonProcessExited}},
			{name: "start failed", agent: window.AgentDto{AgentID: "3", BoardID: "b1", Status: window.AgentStatusExited, ExitReason: window.ExitReasonStartFailed}},
			{name: "interrupted by restart", agent: window.AgentDto{AgentID: "4", BoardID: "b1", Status: window.AgentStatusExited, ExitReason: window.ExitReasonInterruptedByRestart}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				tabs := NewBoardTabsDomain()
				tabs.Apply([]window.BoardDto{main, search})
				summaries := tabs.Tabs([]window.AgentDto{tc.agent})
				assert.True(t, summaries[1].Warning)
				raw := tabs.Line([]window.AgentDto{tc.agent}, 80)
				assert.Contains(t, raw, canvas.StyleRoseBold.Render(summaries[1].Label()))
			})
		}
	})

	t.Run("Line records click hit ranges and scrolls to keep the shown tab visible", func(t *testing.T) {
		tabs := NewBoardTabsDomain()
		tabs.Apply([]window.BoardDto{main, search, billing})

		line := tabs.Line(nil, 80)
		plain := ansi.Strip(line)
		assert.Contains(t, plain, "Main 0")
		assert.Contains(t, plain, "search 0")
		assert.Contains(t, plain, "billing 0")

		billingCol := strings.Index(plain, "billing")
		id, ok := tabs.At(billingCol)
		require.True(t, ok)
		assert.Equal(t, "b2", id)

		// Narrow width scrolls to keep billing visible once shown.
		tabs.Show("b2")
		narrow := ansi.Strip(tabs.Line(nil, 18))
		assert.Contains(t, narrow, "billing 0")
	})
}
