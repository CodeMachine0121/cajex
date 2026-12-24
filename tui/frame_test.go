package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/client"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/review"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
	"github.com/CodeMachine0121/cajex/tui/window"
)

func TestModel_TopBar(t *testing.T) {
	t.Run("The window opens on the Agents page with the project, the pages and the Daemon's state", func(t *testing.T) {
		h := newHarness(t)

		h.show(alphaWith(liveAgent("r", "", 1)))

		top := h.topBar()
		for _, expected := range []string{"cajex", "alpha ▾", "1 Agents", "2 Terminals", "3 Review", "● daemon · 1 live"} {
			assert.Contains(t, top, expected)
		}
		assert.Contains(t, h.raw(), lipglossOnAmber(" 1 Agents "), "the current page is highlighted")
	})
	t.Run("The running count counts only the current project's live agents", func(t *testing.T) {
		h := newHarness(t)
		ended := exitedAgent("old", 0, openedAt.UnixMilli()+10)
		other := liveAgent("o", "", 9)
		other.ProjectID = "p2"

		h.show(alphaWith(liveAgent("a", "", 1), liveAgent("b", "a", 2), ended, other))

		assert.Contains(t, h.topBar(), "2 live")
	})
	t.Run("Before the first refresh the window already shows the frame", func(t *testing.T) {
		h := newHarness(t)

		assert.Contains(t, h.topBar(), "no project ▾")
		assert.Contains(t, h.screen(), "No projects")
		assert.Contains(t, h.screen(), "press ctrl+p to add one")
	})
	t.Run("A frozen project is marked after its name", func(t *testing.T) {
		h := newHarness(t)
		snapshot := alphaWith(liveAgent("a", "", 1))
		snapshot.FrozenProjectIDs = []string{"p1"}

		h.show(snapshot)

		assert.Contains(t, h.topBar(), "alpha ▾ ‖ frozen")
	})
	t.Run("A rate-limit warning shows on the top bar until it is cleared", func(t *testing.T) {
		h := newHarness(t)
		snapshot := alphaWith(liveAgent("a", "", 1))
		snapshot.Warnings = []window.RateLimitWarningDto{{ProjectID: "p1", RefusedCount: 2}}
		h.daemon.On("ClearRateLimitWarning", mock.Anything, "p1").Return(nil)

		h.show(snapshot)
		assert.Contains(t, h.topBar(), "! rate limit hit (2 refused) · c clear")
		assert.Contains(t, h.bottomLine(), "c clear warning")
		h.press("c")
		h.show(alphaWith(liveAgent("a", "", 1)))

		h.daemon.AssertCalled(t, "ClearRateLimitWarning", mock.Anything, "p1")
		assert.NotContains(t, h.topBar(), "rate limit")
		assert.Contains(t, h.bottomLine(), "cleared warning of alpha")
	})
	t.Run("A warning of another project does not show", func(t *testing.T) {
		h := newHarness(t)
		snapshot := alphaWith(liveAgent("a", "", 1))
		snapshot.Warnings = []window.RateLimitWarningDto{{ProjectID: "other", RefusedCount: 2}}

		h.show(snapshot)

		assert.NotContains(t, h.topBar(), "rate limit")
	})
}

func lipglossOnAmber(text string) string {
	return "\x1b[1;38;2;11;18;32;48;2;245;158;11m" + text
}

func TestModel_Pages(t *testing.T) {
	h := newHarness(t)
	h.show(alphaWith(liveAgent("r", "", 1)))

	h.press("alt+2")
	assert.Contains(t, h.screen(), "No terminals")
	assert.NotContains(t, h.screen(), "● r RUN")
	assert.Contains(t, h.raw(), lipglossOnAmber(" 2 Terminals "))
	h.press("alt+3")
	assert.Contains(t, h.screen(), "Reviewing nothing yet")
	assert.Contains(t, h.raw(), lipglossOnAmber(" 3 Review "))
	h.press("alt+1")
	assert.Contains(t, h.screen(), "● r RUN")
	assert.NotContains(t, h.screen(), "not available yet")
}

func TestModel_ClickingAPageTab(t *testing.T) {
	click := func(h harness, column, row int, button tea.MouseButton) {
		_, cmd := h.model.Update(tea.MouseClickMsg{X: column, Y: row, Button: button})
		settle(h.model, cmd)
	}
	tabColumn := func(h harness, label string) int {
		before, _, found := strings.Cut(h.topBar(), label)
		require.True(t, found, h.topBar())
		return ansi.StringWidth(before)
	}
	tests := []struct {
		name     string
		at       func(h harness) (int, int)
		button   tea.MouseButton
		expected string
	}{
		{"Clicking the first cell of a tab shows its page", func(h harness) (int, int) { return tabColumn(h, " 2 Terminals "), 0 }, tea.MouseLeft, " 2 Terminals "},
		{"Clicking the last cell of a tab shows its page", func(h harness) (int, int) {
			return tabColumn(h, " 3 Review ") + ansi.StringWidth(" 3 Review ") - 1, 0
		}, tea.MouseLeft, " 3 Review "},
		{"Clicking the gap between tabs does nothing", func(h harness) (int, int) {
			return tabColumn(h, " 2 Terminals ") - 1, 0
		}, tea.MouseLeft, " 1 Agents "},
		{"Clicking the project name does nothing", func(h harness) (int, int) { return tabColumn(h, "alpha"), 0 }, tea.MouseLeft, " 1 Agents "},
		{"Clicking below the top bar does nothing", func(h harness) (int, int) { return tabColumn(h, " 2 Terminals "), 1 }, tea.MouseLeft, " 1 Agents "},
		{"A right click does nothing", func(h harness) (int, int) { return tabColumn(h, " 2 Terminals "), 0 }, tea.MouseRight, " 1 Agents "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.show(alphaWith(liveAgent("r", "", 1)))
			column, row := tt.at(h)

			click(h, column, row, tt.button)

			assert.Contains(t, h.raw(), lipglossOnAmber(tt.expected))
		})
	}
	t.Run("Clicking a tab while typing into an agent shows its page", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.press("enter")

		click(h, tabColumn(h, " 2 Terminals "), 0, tea.MouseLeft)

		assert.Contains(t, h.screen(), "No terminals")
	})
	t.Run("The window asks the terminal for mouse clicks", func(t *testing.T) {
		h := newHarness(t)

		assert.Equal(t, tea.MouseModeCellMotion, h.model.View().MouseMode)
	})
}

func TestModel_PageKeysHintOnAMac(t *testing.T) {
	h := newHarness(t, func(cfg *Config) { cfg.MacOptionKeys = true })
	h.show(alphaWith(liveAgent("r", "", 1)))

	assert.True(t, strings.HasSuffix(h.bottomLine(), "ctrl+k commands · opt+1-3 pages"), h.bottomLine())
	h.press("?")
	assert.Contains(t, h.screen(), "opt+1-3 pages")
	assert.NotContains(t, h.screen(), "alt+1-3")
}

func TestModel_KeysActOnlyWhereTheFocusIs(t *testing.T) {
	t.Run("A key that belongs elsewhere does nothing on the Agents page", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		before := h.screen()

		h.press("a")

		assert.NotContains(t, h.screen(), "Add project")
		assert.Equal(t, before, h.screen())
	})
	t.Run("Adding a project is offered from the command palette", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))

		h.press("ctrl+k")
		h.typeText("add")
		h.press("enter")

		assert.Contains(t, h.screen(), "Add project")
		assert.Contains(t, h.screen(), "Folder")
		assert.Contains(t, h.screen(), "Name")
		assert.Contains(t, h.bottomLine(), "tab next field · enter submit · esc cancel")
	})
	t.Run("The full key list shows the page keys and the global keys", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))

		h.press("?")

		for _, expected := range []string{"enter type", "z zoom", "x stop", "s start", "d review changes", "f freeze project, again to thaw", "F freeze all", "v messages", "ctrl+k commands", "ctrl+p projects", "alt+1-3 pages", "? keys", "q quit"} {
			assert.Contains(t, h.screen(), expected)
		}
		h.press("esc")
		assert.NotContains(t, h.screen(), "freeze project")
	})
	t.Run("The bottom line follows the focus", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))

		assert.Equal(t, " enter type · z zoom · d review changes · x stop · [ ] board · ←↑↓→ move · alt+0 agents · ctrl+p projects · ctrl+k commands · alt+1-3 pages", h.bottomLine())
		h.press("ctrl+p")

		assert.Equal(t, " enter choose · ctrl+r resume · ctrl+d delete · esc close", h.bottomLine())
		assert.NotContains(t, h.bottomLine(), "zoom")
		h.press("esc")
		h.press("ctrl+k")
		assert.Equal(t, " enter run · esc close", h.bottomLine())
	})
	t.Run("A page without keys shows only the global ones", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		empty := new(MockPage)
		empty.On("Title").Return("Review").Maybe()
		empty.On("Show", mock.Anything).Return(nil).Maybe()
		empty.On("Update", mock.Anything).Return(nil).Maybe()
		empty.On("Typing").Return("", false).Maybe()
		empty.On("KeyHints").Return([]page.KeyHintVo(nil)).Maybe()
		empty.On("View", mock.Anything, mock.Anything).Return("").Maybe()
		h.model.pages.pages[2] = empty

		h.press("alt+3")

		assert.Equal(t, " alt+0 agents · ctrl+p projects · ctrl+k commands · alt+1-3 pages", h.bottomLine())
	})
	t.Run("Palette entries that act on a tile are refused on a page without tiles", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.press("alt+2")

		h.press("ctrl+k")
		h.typeText("zoom")
		h.press("enter")

		assert.Contains(t, h.bottomLine(), "open the Agents page first")
	})
}

func TestModel_ProjectSwitcher(t *testing.T) {
	beta := window.ProjectDto{ProjectID: "p2", Name: "beta", RootPath: "/beta", Open: true}
	gamma := window.ProjectDto{ProjectID: "p3", Name: "gamma", RootPath: "/gamma"}
	other := func(id, project string, created int64) window.AgentDto {
		agent := liveAgent(id, "", created)
		agent.ProjectID, agent.WorkingDirectory = project, "/beta"
		return agent
	}
	two := func(agents ...window.AgentDto) window.WindowSnapshotDto {
		return window.WindowSnapshotDto{Boards: []window.BoardDto{workBoard}, ProjectID: "p1", Projects: []window.ProjectDto{alphaProject, beta, gamma}, Agents: agents}
	}

	t.Run("Only the current project's agents have tiles", func(t *testing.T) {
		h := newHarness(t)

		h.show(two(liveAgent("a1", "", 1), liveAgent("a2", "a1", 2), liveAgent("a3", "a1", 3), other("b1", "p2", 4)))

		for _, expected := range []string{"● a1 RUN", "● a2 RUN", "● a3 RUN"} {
			assert.Contains(t, h.screen(), expected)
		}
		assert.NotContains(t, h.screen(), "b1")
	})
	t.Run("Choosing a project in the switcher makes it current", func(t *testing.T) {
		h := newHarness(t)
		h.show(two(liveAgent("a1", "", 1), other("b1", "p2", 4)))
		h.answerRefresh("p2", window.WindowSnapshotDto{Boards: []window.BoardDto{workBoard}, ProjectID: "p2", Projects: two().Projects, Agents: two(liveAgent("a1", "", 1), other("b1", "p2", 4)).Agents}, nil)
		h.expectStream("b1", "")

		h.press("ctrl+p")
		assert.Contains(t, h.screen(), "Projects")
		h.typeText("be")
		h.press("enter")

		assert.Contains(t, h.topBar(), "beta ▾")
		assert.Contains(t, h.screen(), "● b1 RUN")
		assert.NotContains(t, h.screen(), "a1")
	})
	t.Run("Choosing a closed project opens it", func(t *testing.T) {
		h := newHarness(t)
		h.show(two(liveAgent("a1", "", 1)))
		h.daemon.On("OpenProject", mock.Anything, "p3").Return(nil)
		h.answerRefresh("p3", window.WindowSnapshotDto{ProjectID: "p3", Projects: two().Projects}, nil)

		h.press("ctrl+p")
		h.typeText("gam")
		h.press("enter")

		h.daemon.AssertCalled(t, "OpenProject", mock.Anything, "p3")
		assert.Contains(t, h.topBar(), "gamma ▾")
		assert.Contains(t, h.bottomLine(), "opened project gamma")
	})
	t.Run("The switcher shows open and closed projects, marks the current one and ends with the add row", func(t *testing.T) {
		h := newHarness(t)
		h.show(two(liveAgent("a1", "", 1)))

		h.press("ctrl+p")

		for _, expected := range []string{"● alpha", "current", "● beta", "○ gamma", "+ Add project"} {
			assert.Contains(t, h.screen(), expected)
		}
	})
	t.Run("A project whose Board has no agents says so", func(t *testing.T) {
		h := newHarness(t)
		h.show(two(liveAgent("a1", "", 1)))
		h.answerRefresh("p2", window.WindowSnapshotDto{ProjectID: "p2", Projects: two().Projects, Boards: []window.BoardDto{{ID: "brd-beta", Name: "beta"}}}, nil)

		h.press("ctrl+p")
		h.typeText("be")
		h.press("enter")

		assert.Contains(t, h.screen(), "No agents")
		assert.Contains(t, h.screen(), "press s to start one")
	})
	t.Run("A closed project says it is closed", func(t *testing.T) {
		h := newHarness(t)
		h.show(two(liveAgent("a1", "", 1)))
		h.daemon.On("OpenProject", mock.Anything, "p3").Return(errors.New("repository is missing"))
		h.answerRefresh("p3", window.WindowSnapshotDto{ProjectID: "p3", Projects: two().Projects}, nil)

		h.press("ctrl+p")
		h.typeText("gam")
		h.press("enter")

		assert.Contains(t, h.screen(), "gamma is closed")
		assert.Contains(t, h.screen(), "press ctrl+p and choose it to open it")
	})
	t.Run("Adding a project from the project switcher opens the form", func(t *testing.T) {
		h := newHarness(t)
		h.show(two(liveAgent("a1", "", 1)))

		h.press("ctrl+p", "down", "down", "down", "enter")

		assert.Contains(t, h.screen(), "Add project")
		assert.Contains(t, h.screen(), "Folder")
	})
	t.Run("A project that disappears hands the window to the first project", func(t *testing.T) {
		h := newHarness(t)
		h.show(two(liveAgent("a1", "", 1)))
		h.answerRefresh("p2", window.WindowSnapshotDto{ProjectID: "p2", Projects: two().Projects}, nil)
		h.press("ctrl+p", "down", "enter")
		h.show(window.WindowSnapshotDto{Boards: []window.BoardDto{workBoard}, ProjectID: "p1", Projects: []window.ProjectDto{alphaProject}, Agents: []window.AgentDto{liveAgent("a1", "", 1)}})

		assert.Contains(t, h.topBar(), "alpha ▾")
	})
	t.Run("ctrl+d opens delete confirmation: wrong name keeps the form, exact name unregisters and switches project", func(t *testing.T) {
		h := newHarness(t)
		h.show(two())
		h.daemon.On("UnregisterProject", mock.Anything, "p1").Return(nil).Once()
		h.answerRefresh("p1", window.WindowSnapshotDto{ProjectID: "p1", Projects: []window.ProjectDto{beta, gamma}}, nil)

		h.press("ctrl+p", "ctrl+d")
		assert.Contains(t, h.screen(), "Delete project alpha")
		assert.Contains(t, h.screen(), "Its agents and messages are")
		assert.Contains(t, h.screen(), "forgotten; its folder and worktrees stay.")

		h.typeText("alp")
		h.press("enter")
		assert.Contains(t, h.screen(), "type alpha to confirm")
		h.daemon.AssertNotCalled(t, "UnregisterProject", mock.Anything, mock.Anything)

		h.typeText("ha")
		h.press("enter")

		h.daemon.AssertCalled(t, "UnregisterProject", mock.Anything, "p1")
		assert.Contains(t, h.bottomLine(), "deleted project alpha")
		assert.Contains(t, h.topBar(), "beta ▾")
	})
	t.Run("ctrl+d delete refusal shows error notice", func(t *testing.T) {
		h := newHarness(t)
		h.show(two())
		h.daemon.On("UnregisterProject", mock.Anything, "p1").Return(errors.New("project alpha still has active agents; stop them first")).Once()
		h.answerRefresh("p1", two(), nil)

		h.press("ctrl+p", "ctrl+d")
		h.typeText("alpha")
		h.press("enter")

		assert.Contains(t, h.bottomLine(), "project alpha still has active agents; stop them first")
	})
	t.Run("ctrl+d cancel with esc changes nothing, and ctrl+d on Add project does nothing", func(t *testing.T) {
		h := newHarness(t)
		h.show(two())

		h.press("ctrl+p", "ctrl+d", "esc")
		assert.NotContains(t, h.screen(), "Delete project")
		h.daemon.AssertNotCalled(t, "UnregisterProject", mock.Anything, mock.Anything)

		h.press("ctrl+p", "down", "down", "down", "ctrl+d")
		assert.NotContains(t, h.screen(), "Delete project")
	})
	t.Run("Opening a closed project with resumable agents offers resume, waits for confirmation, and reports result", func(t *testing.T) {
		h := newHarness(t)
		resumableA := window.AgentDto{AgentID: "a1", ProjectID: "p3", Name: "lead", Status: window.AgentStatusExited, ExitReason: window.ExitReasonDaemonStopped, Resumable: true}
		resumableB := window.AgentDto{AgentID: "a2", ProjectID: "p3", Name: "coder", Status: window.AgentStatusExited, ExitReason: window.ExitReasonDaemonStopped, Resumable: true}
		snapshot := window.WindowSnapshotDto{Boards: []window.BoardDto{workBoard}, ProjectID: "p1", Projects: []window.ProjectDto{alphaProject, beta, gamma}, Agents: []window.AgentDto{resumableA, resumableB}}
		h.show(snapshot)
		h.daemon.On("OpenProject", mock.Anything, "p3").Return(nil).Once()
		h.answerRefresh("p3", window.WindowSnapshotDto{
			ProjectID: "p3",
			Projects:  []window.ProjectDto{alphaProject, beta, {ProjectID: "p3", Name: "gamma", RootPath: "/gamma", Open: true}},
			Agents:    []window.AgentDto{resumableA, resumableB},
		}, nil)

		// Choose closed project gamma in the switcher: opens it and offers to resume its 2 agents.
		h.press("ctrl+p", "down", "down", "enter")
		h.daemon.AssertCalled(t, "OpenProject", mock.Anything, "p3")
		h.daemon.AssertNotCalled(t, "ResumeProject", mock.Anything, mock.Anything)
		assert.Contains(t, h.screen(), "Resume 2 agents of gamma?")
		assert.Contains(t, h.screen(), "enter resume · esc not now")
		assert.Contains(t, h.bottomLine(), "enter resume · esc not now")

		// Declining leaves everything as it is.
		h.press("esc")
		assert.NotContains(t, h.screen(), "Resume 2 agents of gamma?")
		h.daemon.AssertNotCalled(t, "ResumeProject", mock.Anything, mock.Anything)

		// Later, ctrl+r on gamma in the switcher offers the confirm dialog again; enter confirms and shows the notice.
		h.daemon.On("ResumeProject", mock.Anything, "p3").Return(window.ResumeProjectDto{Agents: []window.ResumedAgentDto{
			{AgentID: "a1", Name: "lead", Outcome: window.ResumeOutcomeResumed},
			{AgentID: "a2", Name: "coder", Outcome: window.ResumeOutcomeQueued, QueuePosition: 1},
			{AgentID: "a3", Name: "rev", Outcome: window.ResumeOutcomeNotResumable, Reason: "aider cannot be resumed"},
		}}, nil).Once()
		h.press("ctrl+p", "ctrl+r")
		assert.Contains(t, h.screen(), "Resume 2 agents of gamma?")
		h.press("enter")

		h.daemon.AssertCalled(t, "ResumeProject", mock.Anything, "p3")
		assert.Contains(t, h.bottomLine(), "resumed 1 · queued 1 · not resumable: rev (aider cannot be resumed)")
	})
	t.Run("ctrl+r on a closed project with no resumable agents opens it and reports no agent to resume", func(t *testing.T) {
		h := newHarness(t)
		h.show(two())
		h.daemon.On("OpenProject", mock.Anything, "p3").Return(nil).Once()
		h.daemon.On("ResumeProject", mock.Anything, "p3").Return(window.ResumeProjectDto{}, nil).Once()
		h.answerRefresh("p3", two(), nil)

		h.press("ctrl+p", "down", "down", "ctrl+r")

		h.daemon.AssertCalled(t, "OpenProject", mock.Anything, "p3")
		h.daemon.AssertCalled(t, "ResumeProject", mock.Anything, "p3")
		assert.Contains(t, h.bottomLine(), "no agent to resume")
	})
	t.Run("Single resumable agent uses singular wording and ctrl+r on Add project does nothing", func(t *testing.T) {
		h := newHarness(t)
		one := window.AgentDto{AgentID: "a1", ProjectID: "p1", Name: "lead", Status: window.AgentStatusExited, ExitReason: window.ExitReasonDaemonStopped, Resumable: true}
		h.show(window.WindowSnapshotDto{Boards: []window.BoardDto{workBoard}, ProjectID: "p1", Projects: []window.ProjectDto{alphaProject, beta, gamma}, Agents: []window.AgentDto{one}})

		h.press("ctrl+p", "down", "down", "down", "ctrl+r")
		assert.NotContains(t, h.screen(), "Resume ")
		h.daemon.AssertNotCalled(t, "ResumeProject", mock.Anything, mock.Anything)

		h.press("up", "up", "up", "ctrl+r")
		assert.Contains(t, h.screen(), "Resume 1 agent of alpha?")
	})
}

func TestModel_ProjectActions(t *testing.T) {
	t.Run("Adding a project submits the folder and the name", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.daemon.On("RegisterProject", mock.Anything, window.RegisterProjectDto{Path: "/work/gamma", Name: "gamma"}).Return(nil)

		h.press("ctrl+k")
		h.typeText("add")
		h.press("enter")
		h.typeText("/work/gamma")
		h.press("tab")
		h.typeText("gamma")
		h.press("enter")

		h.daemon.AssertCalled(t, "RegisterProject", mock.Anything, window.RegisterProjectDto{Path: "/work/gamma", Name: "gamma"})
		assert.Contains(t, h.bottomLine(), "added project")
	})
	t.Run("A refusal shows the Daemon's reason", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.daemon.On("RegisterProject", mock.Anything, mock.Anything).Return(errors.New("folder is not a repository"))

		h.press("ctrl+k")
		h.typeText("add")
		h.press("enter")
		h.typeText("/nope")
		h.press("enter")

		assert.Contains(t, h.bottomLine(), "✗ folder is not a repository")
	})
	t.Run("Esc cancels a form", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.press("ctrl+k")
		h.typeText("add")
		h.press("enter", "esc")

		assert.NotContains(t, h.screen(), "Folder")
	})
	t.Run("Closing the current project goes through the palette", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.daemon.On("CloseProject", mock.Anything, "p1").Return(nil)

		h.press("ctrl+k")
		h.typeText("close pro")
		h.press("enter")

		h.daemon.AssertCalled(t, "CloseProject", mock.Anything, "p1")
		assert.Contains(t, h.bottomLine(), "closed project alpha")
	})
	t.Run("Closing a project that is already closed is refused", func(t *testing.T) {
		h := newHarness(t)
		h.show(window.WindowSnapshotDto{ProjectID: "p1", Projects: []window.ProjectDto{{ProjectID: "p1", Name: "alpha", RootPath: "/alpha"}}})

		h.press("ctrl+k")
		h.typeText("close pro")
		h.press("enter")

		assert.Contains(t, h.bottomLine(), "project is already closed")
	})
	t.Run("Project actions need a project", func(t *testing.T) {
		h := newHarness(t)
		h.show(window.WindowSnapshotDto{})

		for _, action := range []string{"close pro", "freeze pro", "show mes"} {
			h.press("ctrl+k")
			h.typeText(action)
			h.press("enter")
			assert.Contains(t, h.bottomLine(), "select a project first", action)
		}
	})
	t.Run("Freezing and thawing the current project toggle with one key", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("a", "", 1)))
		h.daemon.On("Freeze", mock.Anything, "p1").Return(nil)
		h.daemon.On("Thaw", mock.Anything, "p1").Return(nil)

		h.press("f")
		h.daemon.AssertCalled(t, "Freeze", mock.Anything, "p1")
		frozen := alphaWith(liveAgent("a", "", 1))
		frozen.Agents[0].Status = window.AgentStatusFrozen
		frozen.FrozenProjectIDs = []string{"p1"}
		h.show(frozen)
		assert.Contains(t, h.topBar(), "‖ frozen")
		assert.Contains(t, h.screen(), "● a FROZEN")
		h.press("f")

		h.daemon.AssertCalled(t, "Thaw", mock.Anything, "p1")
	})
	t.Run("Freezing and thawing all projects", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("a", "", 1)))
		h.daemon.On("Freeze", mock.Anything, "").Return(nil)
		h.daemon.On("Thaw", mock.Anything, "").Return(nil)

		h.press("F")
		assert.Contains(t, h.bottomLine(), "✓ froze all projects")
		h.press("ctrl+k")
		h.typeText("thaw all")
		h.press("enter")

		h.daemon.AssertCalled(t, "Freeze", mock.Anything, "")
		h.daemon.AssertCalled(t, "Thaw", mock.Anything, "")
		assert.Contains(t, h.bottomLine(), "thawed all projects")
	})
	for _, tt := range []struct {
		name, query  string
		frozen       []string
		method, said string
	}{
		{"Success: the palette freezes a project", "freeze pro", nil, "Freeze", "✓ froze alpha"},
		{"Success: the palette thaws a frozen project", "thaw pro", []string{"p1"}, "Thaw", "✓ thawed alpha"},
		{"Fail: the palette freezes no frozen project", "freeze pro", []string{"p1"}, "", "project is already frozen"},
		{"Fail: the palette thaws no project that is not frozen", "thaw pro", nil, "", "project is not frozen"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			snapshot := alphaWith(liveAgent("a", "", 1))
			snapshot.FrozenProjectIDs = tt.frozen
			h.show(snapshot)
			h.daemon.On("Freeze", mock.Anything, "p1").Return(nil).Maybe()
			h.daemon.On("Thaw", mock.Anything, "p1").Return(nil).Maybe()

			h.runFromPalette(tt.query)

			assert.Contains(t, h.bottomLine(), tt.said)
			for _, method := range []string{"Freeze", "Thaw"} {
				if method == tt.method {
					h.daemon.AssertCalled(t, method, mock.Anything, "p1")
				} else {
					h.daemon.AssertNotCalled(t, method, mock.Anything, mock.Anything)
				}
			}
		})
	}
}

func TestModel_Messages(t *testing.T) {
	t.Run("The project's messages show in a panel and esc closes it", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("a", "", 1), liveAgent("b", "a", 2)))
		h.answerRefresh("p1", alphaWith(liveAgent("a", "", 1), liveAgent("b", "a", 2)), nil)
		h.daemon.On("ListMessages", mock.Anything, "p1").Return([]window.MessageDto{
			{SenderName: "a", RecipientName: "b", Body: "use JWT", SentAtUnixMilli: 1000},
			{SenderName: "b", RecipientName: "a", Body: "done \x1b[2Jwith it", Kind: "report", SentAtUnixMilli: 2000},
			{SenderName: "b", RecipientName: "a", Body: "b (b) has stood still", Kind: "quiet", SentAtUnixMilli: 3000},
		}, nil)

		h.press("v")

		assert.Contains(t, h.screen(), "Messages · alpha · 3")
		assert.Contains(t, h.screen(), "a → b")
		assert.Contains(t, h.screen(), "use JWT")
		assert.Contains(t, h.screen(), "report")
		assert.Regexp(t, `b → a\s+quiet`, h.screen())
		assert.NotContains(t, h.raw(), "\x1b[2J", "text an agent put in a message never repaints the window")
		assert.Equal(t, " ↑↓ select · enter go to agent · esc close", h.bottomLine())
		h.press("esc")
		assert.NotContains(t, h.screen(), "Messages ·")
		assert.Contains(t, h.screen(), "● a RUN", "the tiles show again")
	})
	t.Run("v closes the panel too, and an empty project says so", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("a", "", 1)))
		h.answerRefresh("p1", alphaWith(liveAgent("a", "", 1)), nil)
		h.daemon.On("ListMessages", mock.Anything, "p1").Return([]window.MessageDto{}, nil)

		h.press("v")
		assert.Contains(t, h.screen(), "No messages")
		h.press("v")

		assert.NotContains(t, h.screen(), "Messages ·")
	})
	t.Run("The panel keeps the newest messages when there are too many", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("a", "", 1)))
		var messages []window.MessageDto
		for index := 0; index < 60; index++ {
			messages = append(messages, window.MessageDto{SenderName: "a", RecipientName: "b", Body: "message-" + string(rune('A'+index%26)) + strings.Repeat("x", index), SentAtUnixMilli: int64(index)})
		}
		h.answerRefresh("p1", alphaWith(liveAgent("a", "", 1)), nil)
		h.daemon.On("ListMessages", mock.Anything, "p1").Return(messages, nil)

		h.press("v")

		assert.Contains(t, h.screen(), "message-"+string(rune('A'+59%26))+strings.Repeat("x", 59))
		assert.NotContains(t, h.screen(), "message-A"+strings.Repeat("x", 0)+"\n")
	})
	t.Run("A project that cannot list messages fails the refresh and the window says why", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("a", "", 1)))
		h.answerRefresh("p1", alphaWith(liveAgent("a", "", 1)), nil)
		h.daemon.On("ListMessages", mock.Anything, "p1").Return(nil, errors.New("project not found"))

		h.press("v")

		assert.Contains(t, h.bottomLine(), "✗ project not found")
	})
}

func TestModel_Palette(t *testing.T) {
	t.Run("The palette filters, moves and closes", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))

		h.press("ctrl+k")
		assert.Contains(t, h.screen(), "Cajex Everywhere")
		assert.Contains(t, h.screen(), "Add project")
		h.typeText("zzz")
		assert.Contains(t, h.screen(), "No matching actions")
		h.press("backspace", "backspace", "backspace")
		h.press("down", "up")
		h.press("esc")

		assert.NotContains(t, h.screen(), "Cajex Everywhere")
	})
	t.Run("q is typed into the palette instead of quitting", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))

		h.press("ctrl+k")
		_, cmd := h.model.Update(tuitest.Key("q"))

		assert.Nil(t, cmd)
		assert.Contains(t, h.screen(), "Cajex Everywhere")
	})
	t.Run("An entry that matches nothing does nothing on enter", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))

		h.press("ctrl+k")
		h.typeText("zzz")
		h.press("enter")

		assert.NotContains(t, h.screen(), "Cajex Everywhere")
	})
	t.Run("Pasting fills the palette's search", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.press("ctrl+k")

		_, cmd := h.model.Update(tea.PasteMsg{Content: "zoom"})
		settle(h.model, cmd)

		assert.Contains(t, h.screen(), "Zoom agent")
		assert.NotContains(t, h.screen(), "Add project")
	})
	t.Run("Pasting fills the switcher's search and a form's field", func(t *testing.T) {
		h := newHarness(t)
		h.show(window.WindowSnapshotDto{ProjectID: "p1", Projects: []window.ProjectDto{alphaProject, {ProjectID: "p2", Name: "beta"}}})

		h.press("ctrl+p")
		_, cmd := h.model.Update(tea.PasteMsg{Content: "bet"})
		settle(h.model, cmd)
		assert.Contains(t, h.screen(), "○ beta")
		assert.NotContains(t, h.screen(), "● alpha", "the filter hides projects that do not match")
		h.press("esc", "ctrl+k")
		h.typeText("add")
		h.press("enter")
		h.model.Update(tea.PasteMsg{Content: "/pasted/path"})

		assert.Contains(t, h.screen(), "/pasted/path")
	})
	t.Run("Pasting outside typing and pop-ups does nothing", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		before := h.screen()

		_, cmd := h.model.Update(tea.PasteMsg{Content: "ignored"})

		assert.Nil(t, cmd)
		assert.Equal(t, before, h.screen())
	})
}

func TestModel_Merge(t *testing.T) {
	inWorktree := func() window.AgentDto {
		agent := liveAgent("w", "r", 2)
		agent.WorkingDirectory = "/alpha/.worktrees/wt-1"
		return agent
	}
	snapshot := func() window.WindowSnapshotDto {
		shown := alphaWith(liveAgent("r", "", 1), inWorktree())
		shown.Worktrees = []window.WorktreeDto{{WorktreeID: "wt-1", Branch: "cajex/w", CheckoutPath: "/alpha/.worktrees/wt-1"}}
		return shown
	}
	merge := func(h harness) {
		h.press("ctrl+k")
		h.typeText("merge")
		h.press("enter")
	}

	tests := []struct {
		name     string
		outcome  window.MergeOutcomeDto
		err      error
		focus    bool
		expected string
	}{
		{name: "Success: a merge names the branch, the base branch and the change", focus: true, outcome: window.MergeOutcomeDto{Merged: true, BaseBranch: "main", MergedCommit: "0123456789abcdef"}, expected: "✓ merged cajex/w into main as 0123456789ab"},
		{name: "Fail: a conflict lists the conflicting files", focus: true, outcome: window.MergeOutcomeDto{BaseBranch: "main", ConflictingPaths: []string{"a.txt", "b.txt"}}, expected: "✗ conflict merging cajex/w into main, nothing was merged: a.txt, b.txt"},
		{name: "Fail: a refusal shows the Daemon's reason", focus: true, err: errors.New("nothing to merge"), expected: "✗ cannot merge cajex/w: nothing to merge"},
		{name: "Fail: a lost Daemon is said plainly", focus: true, err: fmt.Errorf("%w: dial unix", ErrDaemonUnreachable), expected: "✗ cannot reach the cajex daemon"},
		{name: "Edge: a conflicting file name cannot write to the clipboard", focus: true, outcome: window.MergeOutcomeDto{BaseBranch: "main", ConflictingPaths: []string{"x\x1b]52;c;aGk=\a.txt"}}, expected: "nothing was merged: x.txt"},
		{name: "Edge: an agent without a worktree has nothing to merge", focus: false, expected: "select a worktree first"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.show(snapshot())
			if tt.focus {
				h.press("right")
			}
			h.daemon.On("MergeWorktree", mock.Anything, "wt-1").Return(tt.outcome, tt.err).Maybe()

			merge(h)

			assert.Contains(t, h.bottomLine(), tt.expected)
			assert.NotContains(t, h.raw(), "\x1b]52", "no clipboard write reaches the terminal")
			if !tt.focus {
				h.daemon.AssertNotCalled(t, "MergeWorktree", mock.Anything, mock.Anything)
			}
		})
	}
}

func TestStatusVo_Render(t *testing.T) {
	tests := []struct {
		name     string
		status   statusVo
		expected string
	}{
		{name: "A success is ticked", status: statusVo{text: "merged", level: page.LevelSuccess}, expected: "✓ merged"},
		{name: "An error is crossed", status: statusVo{text: "failed", level: page.LevelError}, expected: "✗ failed"},
		{name: "A warning is shown as it is", status: statusVo{text: "wait", level: page.LevelWarning}, expected: "wait"},
		{name: "A clipboard write (OSC 52) is dropped", status: statusVo{text: "conflict in x\x1b]52;c;aGk=\a.txt", level: page.LevelError}, expected: "✗ conflict in x.txt"},
		{name: "Cursor and erase sequences are dropped", status: statusVo{text: "\x1b[2K\x1b[1Aboom", level: page.LevelError}, expected: "✗ boom"},
		{name: "Line breaks and carriage returns keep the status on one line", status: statusVo{text: "a\nb\rc", level: page.LevelWarning}, expected: "a bc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rendered := tt.status.View()

			assert.Equal(t, tt.expected, ansi.Strip(rendered))
			assert.NotContains(t, rendered, "\x1b]")
			assert.NotContains(t, rendered, "\a")
			assert.NotContains(t, rendered, "\r")
			assert.NotContains(t, rendered, "\n")
		})
	}
}

func TestModel_DaemonAway(t *testing.T) {
	t.Run("Without a Daemon the window says where it looked and how to start it", func(t *testing.T) {
		h := newHarness(t)
		h.answerRefresh("", window.WindowSnapshotDto{}, ErrDaemonUnreachable)

		_, cmd := h.model.Update(refreshFailedMsg{err: ErrDaemonUnreachable})
		settle(h.model, cmd)

		for _, expected := range []string{"Cannot reach the Cajex daemon", "looked for: /tmp/cajex.sock", "start it with:  cajex daemon", "r retry now · q quit"} {
			assert.Contains(t, h.screen(), expected)
		}
		assert.NotContains(t, h.screen(), "1 Agents", "the away screen has no top bar")
	})
	t.Run("The window recovers when the Daemon comes back", func(t *testing.T) {
		h := newHarness(t)
		h.model.Update(refreshFailedMsg{err: ErrDaemonUnreachable})

		h.show(alphaWith(liveAgent("r", "", 1)))

		assert.Contains(t, h.topBar(), "alpha ▾")
		assert.NotContains(t, h.screen(), "Cannot reach")
	})
	t.Run("r retries at once and q quits", func(t *testing.T) {
		h := newHarness(t)
		h.model.Update(refreshFailedMsg{err: ErrDaemonUnreachable})
		h.answerRefresh("", alphaWith(), nil)

		_, retry := h.model.Update(tuitest.Key("r"))
		_, quit := h.model.Update(tuitest.Key("q"))

		assert.NotNil(t, retry)
		require.NotNil(t, quit)
		assert.IsType(t, tea.QuitMsg{}, quit())
	})
	t.Run("Other keys do nothing while away", func(t *testing.T) {
		h := newHarness(t)
		h.model.Update(refreshFailedMsg{err: ErrDaemonUnreachable})

		_, cmd := h.model.Update(tuitest.Key("ctrl+k"))

		assert.Nil(t, cmd)
		assert.NotContains(t, h.screen(), "Cajex Everywhere")
	})
	t.Run("Typing ends when the Daemon goes away", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.press("enter")
		require.Contains(t, h.screen(), "TYPING")

		h.model.Update(refreshFailedMsg{err: ErrDaemonUnreachable})
		h.show(alphaWith(liveAgent("r", "", 1)))

		assert.NotContains(t, h.screen(), "TYPING")
		assert.Contains(t, h.bottomLine(), "enter type")
	})
	t.Run("A refresh that fails for another reason is shown and the window stays", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))

		h.model.Update(refreshFailedMsg{err: errors.New("boom")})

		assert.Contains(t, h.bottomLine(), "✗ boom")
		assert.Contains(t, h.screen(), "● r RUN")
	})
	t.Run("A failed action loses the Daemon: the reason is the unreachable error", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.answerRefresh("p1", alphaWith(), nil)

		h.model.Update(page.ActionFailedMsg{Err: errors.Join(ErrDaemonUnreachable, errors.New("socket closed"))})

		assert.Contains(t, h.bottomLine(), "✗ cannot reach the cajex daemon")
	})
}

func TestModel_RefreshLoop(t *testing.T) {
	t.Run("Init asks for a snapshot, the window size and starts the page", func(t *testing.T) {
		h := newHarness(t)
		h.answerRefresh("", alphaWith(liveAgent("r", "", 1)), nil)
		h.expectStream("r", "")

		settle(h.model, h.model.Init())
		assert.Contains(t, h.topBar(), "alpha ▾")
		h.answerRefresh("p1", alphaWith(liveAgent("r", "", 1)), nil)
		_, next := h.model.Update(tickMsg{})
		settle(h.model, next)

		assert.Contains(t, h.screen(), "● r RUN", "the Boards come with the first refresh that knows the project")
	})
	t.Run("A tick refreshes the current project's repository and schedules the next tick", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.answerRefresh("p1", alphaWith(liveAgent("r", "", 1)), nil)

		_, cmd := h.model.Update(tickMsg{})
		settle(h.model, cmd)

		h.daemon.AssertCalled(t, "ProjectDetails", mock.Anything, "p1")
	})
	t.Run("Details that cannot be read fail the whole refresh and no messages are asked for", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.daemon.On("ListMessages", mock.Anything, "p1").Return([]window.MessageDto{}, nil)
		h.press("v")
		h.daemon.AssertNumberOfCalls(t, "ListMessages", 1)
		unsetCalls(&h.daemon.Mock, ofMethod("ProjectDetails"))
		h.daemon.On("ProjectDetails", mock.Anything, "p1").Return(window.ProjectDetailsDto{}, errors.New("no details"))

		_, cmd := h.model.Update(tickMsg{})
		settle(h.model, cmd)

		assert.Contains(t, h.bottomLine(), "✗ no details")
		h.daemon.AssertNumberOfCalls(t, "ListMessages", 1)
	})
	t.Run("A refresh asked for while one is in flight runs right after it", func(t *testing.T) {
		h := newHarness(t)
		h.answerRefresh("", alphaWith(), nil)
		h.answerRefresh("p1", alphaWith(), nil)
		_, first := h.model.Update(tickMsg{})
		_, second := h.model.Update(tickMsg{})
		assert.NotNil(t, first)
		assert.Nil(t, second, "a refresh in flight queues the next one")

		_, after := h.model.Update(snapshotMsg{snapshot: alphaWith()})
		var refreshed bool
		for _, msg := range tuitest.MessagesOf(after) {
			_, isSnapshot := msg.(snapshotMsg)
			refreshed = refreshed || isSnapshot
		}

		assert.True(t, refreshed)
	})
	t.Run("A status message expires, an older expiry does not clear a newer message", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.model.Update(page.StatusMsg{Text: "first", Level: page.LevelWarning})
		h.model.Update(page.StatusMsg{Text: "second", Level: page.LevelWarning})

		h.model.Update(statusExpiredMsg{sequence: 1})
		assert.Contains(t, h.bottomLine(), "second")
		h.model.Update(statusExpiredMsg{sequence: 2})

		assert.NotContains(t, h.bottomLine(), "second")
	})
}

func TestModel_Quit(t *testing.T) {
	t.Run("q quits while navigating", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))

		_, cmd := h.model.Update(tuitest.Key("q"))

		require.NotNil(t, cmd)
		assert.IsType(t, tea.QuitMsg{}, cmd())
	})
	t.Run("ctrl+c quits from the palette", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.press("ctrl+k")

		_, cmd := h.model.Update(tuitest.Key("ctrl+c"))

		require.NotNil(t, cmd)
		assert.IsType(t, tea.QuitMsg{}, cmd())
	})
	t.Run("Quit from the palette", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.press("ctrl+k")
		h.typeText("quit")

		_, cmd := h.model.Update(tuitest.Key("enter"))

		require.NotNil(t, cmd)
		assert.IsType(t, tea.QuitMsg{}, cmd())
	})
	t.Run("Refresh from the palette asks the Daemon again", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.answerRefresh("p1", alphaWith(liveAgent("r", "", 1)), nil)
		h.press("ctrl+k")
		h.typeText("refresh")

		press(h.model, tuitest.Key("enter"))

		h.daemon.AssertCalled(t, "ProjectDetails", mock.Anything, "p1")
	})
	t.Run("A window smaller than the first size message still draws", func(t *testing.T) {
		model := New(Config{WindowProxy: new(MockWindowProxy)})
		t.Cleanup(func() { model.pages.Close() })

		view := model.View().Content

		assert.Len(t, strings.Split(view, "\n"), defaultHeight)
	})
}

func TestNew(t *testing.T) {
	t.Run("Defaults are filled in and the three pages are built", func(t *testing.T) {
		model := New(Config{WindowProxy: new(MockWindowProxy)})
		t.Cleanup(func() { model.pages.Close() })

		assert.Equal(t, time.Second, model.cfg.RefreshInterval)
		assert.Equal(t, 2*time.Second, model.cfg.RetryInterval)
		assert.Equal(t, 5*time.Second, model.cfg.CountsInterval)
		assert.NotNil(t, model.cfg.Clock)
		require.Len(t, model.pages.pages, 3)
		assert.Equal(t, []string{"Agents", "Terminals", "Review"}, []string{model.pages.pages[0].Title(), model.pages.pages[1].Title(), model.pages.pages[2].Title()})
	})
	t.Run("A host that injects nothing gets one Connect proxy for every part", func(t *testing.T) {
		model := New(Config{BaseURL: "http://cajex"})
		t.Cleanup(func() { model.pages.Close() })

		require.IsType(t, &client.DaemonProxy{}, model.cfg.WindowProxy)
		assert.Same(t, model.cfg.WindowProxy, model.cfg.AgentProxy)
		assert.Same(t, model.cfg.WindowProxy, model.cfg.ChangeProxy)
		assert.Same(t, model.cfg.WindowProxy, model.cfg.ShellProxy)
	})
	t.Run("A host that injects a proxy keeps it", func(t *testing.T) {
		changes := new(review.MockChangeProxy)
		model := New(Config{WindowProxy: new(MockWindowProxy), ChangeProxy: changes})
		t.Cleanup(func() { model.pages.Close() })

		assert.Same(t, changes, model.cfg.ChangeProxy)
		assert.IsType(t, &client.DaemonProxy{}, model.cfg.AgentProxy)
	})
}
