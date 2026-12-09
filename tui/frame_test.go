package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestModel_TopBar(t *testing.T) {
	t.Run("The window opens on the Agents page with the project, the pages and the Daemon's state", func(t *testing.T) {
		h := newHarness(t)

		h.show(alphaWith(liveAgent("r", "", 1)))

		top := h.topBar()
		for _, expected := range []string{"cajex", "alpha ▾", "1 Agents", "2 Terminals", "3 Review", "● daemon · 1 running"} {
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

		assert.Contains(t, h.topBar(), "2 running")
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
		snapshot.Warnings = []RateLimitWarningDto{{ProjectID: "p1", RefusedCount: 2}}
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
		snapshot.Warnings = []RateLimitWarningDto{{ProjectID: "other", RefusedCount: 2}}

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

		for _, expected := range []string{"enter type", "z zoom", "x stop", "s start", "d review changes", "f freeze project", "F freeze all", "v messages", "ctrl+k commands", "ctrl+p projects", "alt+1-3 pages", "? keys", "q quit"} {
			assert.Contains(t, h.screen(), expected)
		}
		h.press("esc")
		assert.NotContains(t, h.screen(), "freeze project")
	})
	t.Run("The bottom line follows the focus", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))

		assert.Equal(t, " enter type · z zoom · d review changes · x stop · ←↑↓→ move · ctrl+p projects · ctrl+k commands · alt+1-3 pages", h.bottomLine())
		h.press("ctrl+p")

		assert.Equal(t, " enter choose · esc close", h.bottomLine())
		assert.NotContains(t, h.bottomLine(), "zoom")
		h.press("esc")
		h.press("ctrl+k")
		assert.Equal(t, " enter run · esc close", h.bottomLine())
	})
	t.Run("A page without keys shows only the global ones", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.model.pages[2] = NewPlaceholderPage("Review")

		h.press("alt+3")

		assert.Equal(t, " ctrl+p projects · ctrl+k commands · alt+1-3 pages", h.bottomLine())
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
	beta := ProjectDto{ProjectID: "p2", Name: "beta", RootPath: "/beta", Open: true}
	gamma := ProjectDto{ProjectID: "p3", Name: "gamma", RootPath: "/gamma"}
	other := func(id, project string, created int64) AgentDto {
		agent := liveAgent(id, "", created)
		agent.ProjectID, agent.WorkingDirectory = project, "/beta"
		return agent
	}
	two := func(agents ...AgentDto) WorkspaceSnapshotDto {
		return WorkspaceSnapshotDto{RepositoryPath: "/alpha", Projects: []ProjectDto{alphaProject, beta, gamma}, Agents: agents}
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
		h.daemon.On("Snapshot", mock.Anything, "/beta").Return(WorkspaceSnapshotDto{RepositoryPath: "/beta", Projects: two().Projects, Agents: two(liveAgent("a1", "", 1), other("b1", "p2", 4)).Agents}, nil)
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
		h.daemon.On("Snapshot", mock.Anything, "/gamma").Return(WorkspaceSnapshotDto{RepositoryPath: "/gamma", Projects: two().Projects}, nil)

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
	t.Run("A project without agents says so", func(t *testing.T) {
		h := newHarness(t)
		h.show(two(liveAgent("a1", "", 1)))
		h.daemon.On("Snapshot", mock.Anything, "/beta").Return(WorkspaceSnapshotDto{RepositoryPath: "/beta", Projects: two().Projects}, nil)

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
		h.daemon.On("Snapshot", mock.Anything, "/gamma").Return(WorkspaceSnapshotDto{RepositoryPath: "/gamma", Projects: two().Projects}, nil)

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
		h.daemon.On("Snapshot", mock.Anything, "/beta").Return(WorkspaceSnapshotDto{RepositoryPath: "/beta", Projects: two().Projects}, nil)
		h.press("ctrl+p", "down", "enter")
		h.show(WorkspaceSnapshotDto{RepositoryPath: "/alpha", Projects: []ProjectDto{alphaProject}, Agents: []AgentDto{liveAgent("a1", "", 1)}})

		assert.Contains(t, h.topBar(), "alpha ▾")
	})
}

func TestModel_ProjectActions(t *testing.T) {
	t.Run("Adding a project submits the folder and the name", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.daemon.On("RegisterProject", mock.Anything, RegisterProjectDto{Path: "/work/gamma", Name: "gamma"}).Return(nil)

		h.press("ctrl+k")
		h.typeText("add")
		h.press("enter")
		h.typeText("/work/gamma")
		h.press("tab")
		h.typeText("gamma")
		h.press("enter")

		h.daemon.AssertCalled(t, "RegisterProject", mock.Anything, RegisterProjectDto{Path: "/work/gamma", Name: "gamma"})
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
		h.show(WorkspaceSnapshotDto{RepositoryPath: "/alpha", Projects: []ProjectDto{{ProjectID: "p1", Name: "alpha", RootPath: "/alpha"}}})

		h.press("ctrl+k")
		h.typeText("close pro")
		h.press("enter")

		assert.Contains(t, h.bottomLine(), "project is already closed")
	})
	t.Run("Project actions need a project", func(t *testing.T) {
		h := newHarness(t)
		h.show(WorkspaceSnapshotDto{})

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
		frozen.Agents[0].Status = AgentStatusFrozen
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
	t.Run("The palette thaws a project", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("a", "", 1)))
		h.daemon.On("Thaw", mock.Anything, "p1").Return(nil)

		h.press("ctrl+k")
		h.typeText("thaw pro")
		h.press("enter")

		h.daemon.AssertCalled(t, "Thaw", mock.Anything, "p1")
	})
}

func TestModel_Messages(t *testing.T) {
	t.Run("The project's messages show in a panel and esc closes it", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("a", "", 1), liveAgent("b", "a", 2)))
		h.daemon.On("Snapshot", mock.Anything, "/alpha").Return(alphaWith(liveAgent("a", "", 1), liveAgent("b", "a", 2)), nil)
		h.daemon.On("ListMessages", mock.Anything, "p1").Return([]MessageDto{
			{SenderName: "a", RecipientName: "b", Body: "use JWT", SentAtUnixMilli: 1000},
			{SenderName: "b", RecipientName: "a", Body: "done \x1b[2Jwith it", IsReport: true, SentAtUnixMilli: 2000},
		}, nil)

		h.press("v")

		assert.Contains(t, h.screen(), "Messages · alpha · 2")
		assert.Contains(t, h.screen(), "a → b")
		assert.Contains(t, h.screen(), "use JWT")
		assert.Contains(t, h.screen(), "report")
		assert.NotContains(t, h.raw(), "\x1b[2J", "text an agent put in a message never repaints the window")
		assert.Equal(t, " esc close", h.bottomLine())
		h.press("esc")
		assert.NotContains(t, h.screen(), "Messages ·")
		assert.Contains(t, h.screen(), "● a RUN", "the tiles show again")
	})
	t.Run("v closes the panel too, and an empty project says so", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("a", "", 1)))
		h.daemon.On("Snapshot", mock.Anything, "/alpha").Return(alphaWith(liveAgent("a", "", 1)), nil)
		h.daemon.On("ListMessages", mock.Anything, "p1").Return([]MessageDto{}, nil)

		h.press("v")
		assert.Contains(t, h.screen(), "No messages")
		h.press("v")

		assert.NotContains(t, h.screen(), "Messages ·")
	})
	t.Run("The panel keeps the newest messages when there are too many", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("a", "", 1)))
		var messages []MessageDto
		for index := 0; index < 60; index++ {
			messages = append(messages, MessageDto{SenderName: "a", RecipientName: "b", Body: "message-" + string(rune('A'+index%26)) + strings.Repeat("x", index), SentAtUnixMilli: int64(index)})
		}
		h.daemon.On("Snapshot", mock.Anything, "/alpha").Return(alphaWith(liveAgent("a", "", 1)), nil)
		h.daemon.On("ListMessages", mock.Anything, "p1").Return(messages, nil)

		h.press("v")

		assert.Contains(t, h.screen(), "message-"+string(rune('A'+59%26))+strings.Repeat("x", 59))
		assert.NotContains(t, h.screen(), "message-A"+strings.Repeat("x", 0)+"\n")
	})
	t.Run("A project that cannot list messages fails the refresh and the window says why", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("a", "", 1)))
		h.daemon.On("Snapshot", mock.Anything, "/alpha").Return(alphaWith(liveAgent("a", "", 1)), nil)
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
		_, cmd := h.model.Update(key("q"))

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
		h.show(WorkspaceSnapshotDto{RepositoryPath: "/alpha", Projects: []ProjectDto{alphaProject, {ProjectID: "p2", Name: "beta"}}})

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
	t.Run("Pasting outside typing and overlays does nothing", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		before := h.screen()

		_, cmd := h.model.Update(tea.PasteMsg{Content: "ignored"})

		assert.Nil(t, cmd)
		assert.Equal(t, before, h.screen())
	})
}

func TestModel_Merge(t *testing.T) {
	inWorktree := func() AgentDto {
		agent := liveAgent("w", "r", 2)
		agent.WorkingDirectory = "/alpha/.worktrees/wt-1"
		return agent
	}
	snapshot := func() WorkspaceSnapshotDto {
		shown := alphaWith(liveAgent("r", "", 1), inWorktree())
		shown.Worktrees = []WorktreeDto{{WorktreeID: "wt-1", Branch: "cajex/w", CheckoutPath: "/alpha/.worktrees/wt-1"}}
		return shown
	}
	focusWorktreeAgent := func(h harness) { h.press("right") }
	merge := func(h harness) {
		h.press("ctrl+k")
		h.typeText("merge")
		h.press("enter")
	}

	tests := []struct {
		name     string
		adjust   func(*Config)
		result   MergeResultDto
		err      error
		focus    bool
		expected string
	}{
		{name: "A successful merge reports it", focus: true, result: MergeResultDto{Succeeded: true, Message: "merged into main"}, expected: "merge wt-1 succeeded: merged into main"},
		{name: "A failed merge shows the reason", focus: true, result: MergeResultDto{Message: "conflict in a.txt"}, expected: "merge wt-1 failed: conflict in a.txt"},
		{name: "A merge that could not run shows the error", focus: true, err: errors.New("no such file"), expected: "merge wt-1 failed: no such file"},
		{name: "A conflicting file name cannot write to the clipboard", focus: true, result: MergeResultDto{Message: "conflict in x\x1b]52;c;aGk=\a.txt"}, expected: "merge wt-1 failed: conflict in x.txt"},
		{name: "A disabled merge says so", focus: true, adjust: func(c *Config) { c.MergeEnabled = false }, expected: "merge is not available yet"},
		{name: "An agent without a worktree has nothing to merge", focus: false, expected: "select a worktree first"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var adjust []func(*Config)
			if tt.adjust != nil {
				adjust = append(adjust, tt.adjust)
			}
			h := newHarness(t, adjust...)
			h.show(snapshot())
			if tt.focus {
				focusWorktreeAgent(h)
			}
			h.commands.On("Merge", mock.Anything, "wt-1").Return(tt.result, tt.err).Maybe()

			merge(h)

			assert.Contains(t, h.bottomLine(), tt.expected)
			assert.NotContains(t, h.raw(), "\x1b]52", "no clipboard write reaches the terminal")
		})
	}
}

func TestStatusVo_Render(t *testing.T) {
	tests := []struct {
		name     string
		status   statusVo
		expected string
	}{
		{name: "A success is ticked", status: statusVo{text: "merged", level: levelSuccess}, expected: "✓ merged"},
		{name: "An error is crossed", status: statusVo{text: "failed", level: levelError}, expected: "✗ failed"},
		{name: "A warning is shown as it is", status: statusVo{text: "wait", level: levelWarning}, expected: "wait"},
		{name: "A clipboard write (OSC 52) is dropped", status: statusVo{text: "conflict in x\x1b]52;c;aGk=\a.txt", level: levelError}, expected: "✗ conflict in x.txt"},
		{name: "Cursor and erase sequences are dropped", status: statusVo{text: "\x1b[2K\x1b[1Aboom", level: levelError}, expected: "✗ boom"},
		{name: "Line breaks and carriage returns keep the status on one line", status: statusVo{text: "a\nb\rc", level: levelWarning}, expected: "a bc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rendered := tt.status.render()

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
		h.daemon.On("Snapshot", mock.Anything, "").Return(WorkspaceSnapshotDto{}, ErrDaemonUnreachable)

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
		h.daemon.On("Snapshot", mock.Anything, "").Return(alphaWith(), nil).Once()

		_, retry := h.model.Update(key("r"))
		_, quit := h.model.Update(key("q"))

		assert.NotNil(t, retry)
		require.NotNil(t, quit)
		assert.IsType(t, tea.QuitMsg{}, quit())
	})
	t.Run("Other keys do nothing while away", func(t *testing.T) {
		h := newHarness(t)
		h.model.Update(refreshFailedMsg{err: ErrDaemonUnreachable})

		_, cmd := h.model.Update(key("ctrl+k"))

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
		h.daemon.On("Snapshot", mock.Anything, "/alpha").Return(alphaWith(), nil).Maybe()

		h.model.Update(actionFailedMsg{err: errors.Join(ErrDaemonUnreachable, errors.New("socket closed"))})

		assert.Contains(t, h.bottomLine(), "✗ cannot reach the daemon")
	})
}

func TestModel_RefreshLoop(t *testing.T) {
	t.Run("Init asks for a snapshot, the window size and starts the page", func(t *testing.T) {
		h := newHarness(t)
		h.daemon.On("Snapshot", mock.Anything, "").Return(alphaWith(liveAgent("r", "", 1)), nil).Once()
		h.expectStream("r", "")

		settle(h.model, h.model.Init())

		assert.Contains(t, h.screen(), "● r RUN")
	})
	t.Run("A tick refreshes the current project's repository and schedules the next tick", func(t *testing.T) {
		h := newHarness(t, func(c *Config) { c.RefreshInterval = time.Millisecond })
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.daemon.On("Snapshot", mock.Anything, "/alpha").Return(alphaWith(liveAgent("r", "", 1)), nil)

		_, cmd := h.model.Update(tickMsg{})
		settle(h.model, cmd)

		h.daemon.AssertCalled(t, "Snapshot", mock.Anything, "/alpha")
	})
	t.Run("A refresh asked for while one is in flight runs right after it", func(t *testing.T) {
		h := newHarness(t)
		h.daemon.On("Snapshot", mock.Anything, "").Return(alphaWith(), nil)
		h.daemon.On("Snapshot", mock.Anything, "/alpha").Return(alphaWith(), nil)
		_, first := h.model.Update(tickMsg{})
		_, second := h.model.Update(tickMsg{})
		assert.NotNil(t, first)
		assert.Nil(t, second, "a refresh in flight queues the next one")

		_, after := h.model.Update(snapshotMsg{snapshot: alphaWith()})
		var refreshed bool
		for _, msg := range messagesOf(after) {
			_, isSnapshot := msg.(snapshotMsg)
			refreshed = refreshed || isSnapshot
		}

		assert.True(t, refreshed)
	})
	t.Run("A status message expires, an older expiry does not clear a newer message", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.model.Update(statusMsg{text: "first", level: levelWarning})
		h.model.Update(statusMsg{text: "second", level: levelWarning})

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

		_, cmd := h.model.Update(key("q"))

		require.NotNil(t, cmd)
		assert.IsType(t, tea.QuitMsg{}, cmd())
	})
	t.Run("ctrl+c quits from the palette", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.press("ctrl+k")

		_, cmd := h.model.Update(key("ctrl+c"))

		require.NotNil(t, cmd)
		assert.IsType(t, tea.QuitMsg{}, cmd())
	})
	t.Run("Quit from the palette", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.press("ctrl+k")
		h.typeText("quit")

		_, cmd := h.model.Update(key("enter"))

		require.NotNil(t, cmd)
		assert.IsType(t, tea.QuitMsg{}, cmd())
	})
	t.Run("Refresh from the palette asks the Daemon again", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		h.daemon.On("Snapshot", mock.Anything, "/alpha").Return(alphaWith(liveAgent("r", "", 1)), nil)
		h.press("ctrl+k")
		h.typeText("refresh")

		press(h.model, key("enter"))

		h.daemon.AssertCalled(t, "Snapshot", mock.Anything, "/alpha")
	})
	t.Run("A window smaller than the first size message still draws", func(t *testing.T) {
		model := New(Config{DaemonProxy: new(MockDaemonProxy), CommandProxy: new(MockCajexCommandProxy)})
		t.Cleanup(func() { model.quit() })

		view := model.View().Content

		assert.Len(t, strings.Split(view, "\n"), defaultHeight)
	})
}

func TestNew(t *testing.T) {
	t.Run("Defaults are filled in and the three pages are built", func(t *testing.T) {
		model := New(Config{DaemonProxy: new(MockDaemonProxy), CommandProxy: new(MockCajexCommandProxy)})
		t.Cleanup(func() { model.quit() })

		assert.Equal(t, time.Second, model.cfg.RefreshInterval)
		assert.Equal(t, 2*time.Second, model.cfg.RetryInterval)
		assert.Equal(t, 5*time.Second, model.cfg.CountsInterval)
		assert.NotNil(t, model.cfg.Clock)
		require.Len(t, model.pages, 3)
		assert.Equal(t, []string{"Agents", "Terminals", "Review"}, []string{model.pages[0].Title(), model.pages[1].Title(), model.pages[2].Title()})
	})
	t.Run("A host that injects nothing gets the Connect and exec proxies", func(t *testing.T) {
		model := New(Config{BaseURL: "http://cajex", ExecutablePath: "/bin/cajex"})
		t.Cleanup(func() { model.quit() })

		assert.IsType(t, &DaemonProxy{}, model.cfg.DaemonProxy)
		assert.IsType(t, &CajexCommandProxy{}, model.cfg.CommandProxy)
		assert.Same(t, model.cfg.DaemonProxy, model.cfg.ChangeProxy, "one Daemon proxy reads the Changes too")
	})
	t.Run("A host's Daemon proxy that cannot read Changes gets a Connect one for them", func(t *testing.T) {
		model := New(Config{DaemonProxy: new(MockDaemonProxy), CommandProxy: new(MockCajexCommandProxy), BaseURL: "http://cajex"})
		t.Cleanup(func() { model.quit() })

		assert.IsType(t, &DaemonProxy{}, model.cfg.ChangeProxy)
	})
	t.Run("A host that injects a Change proxy keeps it", func(t *testing.T) {
		changes := new(MockChangeProxy)
		model := New(Config{DaemonProxy: new(MockDaemonProxy), CommandProxy: new(MockCajexCommandProxy), ChangeProxy: changes})
		t.Cleanup(func() { model.quit() })

		assert.Same(t, changes, model.cfg.ChangeProxy)
	})
}

func TestPlaceholderPage(t *testing.T) {
	page := NewPlaceholderPage("Review")

	view := page.View(40, 5)
	name, typing := page.Typing()
	_, handled := page.RunAction(ActionZoom)

	assert.Equal(t, "Review", page.Title())
	assert.Len(t, strings.Split(view, "\n"), 5)
	assert.Contains(t, view, "Review is not available yet")
	assert.False(t, typing)
	assert.Empty(t, name)
	assert.False(t, handled)
	assert.Nil(t, page.Show(PageTargetVo{WorktreeID: "wt-1"}))
	assert.Nil(t, page.Hide())
	assert.Nil(t, page.Update(nil))
	assert.Nil(t, page.HandleKey(key("a")))
	assert.Nil(t, page.HandlePaste("x"))
	assert.Nil(t, page.StopTyping())
	assert.Empty(t, page.KeyHints())
	assert.Empty(t, page.HelpKeys())
}

func TestPlaceAt(t *testing.T) {
	page := []string{"aaaaaa", "bbbbbb"}

	placed := placeAt(page, []string{"XX", "YY", "ZZ"}, 2, 1)

	assert.Equal(t, []string{"aaaaaa", "bbXXbb"}, placed, "rows below the page are dropped and the page is not changed")
	assert.Equal(t, []string{"aaaaaa", "bbbbbb"}, page)
}
