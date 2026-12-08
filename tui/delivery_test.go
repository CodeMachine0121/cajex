package tui

import (
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// messagesOf runs a command and returns what it produced, flattening batches. Commands that wait longer than
// the deadline (ticks) are dropped.
func messagesOf(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	produced := make(chan tea.Msg, 1)
	go func() { produced <- cmd() }()
	select {
	case msg := <-produced:
		batch, isBatch := msg.(tea.BatchMsg)
		if !isBatch {
			return []tea.Msg{msg}
		}
		var collected []tea.Msg
		var lock sync.Mutex
		var group sync.WaitGroup
		for _, inner := range batch {
			group.Add(1)
			go func() {
				defer group.Done()
				found := messagesOf(inner)
				lock.Lock()
				collected = append(collected, found...)
				lock.Unlock()
			}()
		}
		group.Wait()
		return collected
	case <-time.After(100 * time.Millisecond):
		return nil
	}
}

// settle feeds a command's results back into the model until nothing more comes.
func settle(model *Model, cmd tea.Cmd) {
	for depth := 0; depth < 8 && cmd != nil; depth++ {
		var next []tea.Cmd
		for _, msg := range messagesOf(cmd) {
			_, produced := model.Update(msg)
			next = append(next, produced)
		}
		cmd = tea.Batch(next...)
	}
}

func press(model *Model, keys ...tea.KeyPressMsg) {
	for _, key := range keys {
		_, cmd := model.Update(key)
		settle(model, cmd)
	}
}

func key(name string) tea.KeyPressMsg {
	switch name {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "ctrl+k":
		return tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	}
	return tea.KeyPressMsg{Code: rune(name[0]), Text: name}
}

func text(model *Model, content string) {
	press(model, typed(content)...)
}

func screen(model *Model) string {
	return ansi.Strip(model.View().Content)
}

type harness struct {
	model    *Model
	daemon   *MockDaemonProxy
	commands *MockCajexCommandProxy
}

func newHarness(t *testing.T, adjust ...func(*Config)) harness {
	t.Helper()
	daemon, commands := new(MockDaemonProxy), new(MockCajexCommandProxy)
	cfg := Config{DaemonProxy: daemon, CommandProxy: commands, SocketPath: "/tmp/cajex.sock"}
	for _, change := range adjust {
		change(&cfg)
	}
	model := New(cfg)
	model.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	t.Cleanup(func() { model.stopStream() })
	return harness{model: model, daemon: daemon, commands: commands}
}

// expectStream makes the Daemon replay output for an agent and then end the stream.
func (h harness) expectStream(agentID, output string) {
	h.daemon.On("StreamOutput", mock.Anything, agentID, mock.Anything).Run(func(args mock.Arguments) {
		if output != "" {
			args.Get(2).(func([]byte))([]byte(output))
		}
	}).Return(nil).Maybe()
}

// show applies a snapshot; agents nobody set a stream expectation for get a silent one.
func (h harness) show(snapshot WorkspaceSnapshotDto) {
	for _, agent := range snapshot.Agents {
		h.expectStream(agent.AgentID, "")
	}
	_, cmd := h.model.Update(snapshotMsg{snapshot: snapshot})
	settle(h.model, cmd)
}

var alphaAndBeta = WorkspaceSnapshotDto{
	RepositoryPath: "/alpha",
	Projects:       []ProjectDto{{ProjectID: "p1", Name: "alpha", RootPath: "/alpha", Open: true}, {ProjectID: "p2", Name: "beta", RootPath: "/beta"}},
	Agents: []AgentDto{
		agentOf("a1", "p1", "", AgentStatusRunning, 1),
		agentOf("a2", "p1", "", AgentStatusRunning, 2),
		{AgentID: "a3", ProjectID: "p1", Name: "a3", Status: AgentStatusExited, ExitCode: new(int), CreatedAtUnixMilli: 3},
	},
	Worktrees: []WorktreeDto{{WorktreeID: "wt-1", Branch: "cajex/feature-x"}},
}

func TestModel_Rail(t *testing.T) {
	t.Run("Projects show their open marker and live count", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")

		h.show(alphaAndBeta)

		assert.Regexp(t, regexp.MustCompile(`● alpha\s+2`), screen(h.model))
		assert.Regexp(t, regexp.MustCompile(`○ beta\s+0`), screen(h.model))
		assert.Contains(t, screen(h.model), "● daemon online · 2 projects")
	})

	t.Run("A live count above zero is amber and zero is muted", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaAndBeta)

		raw := h.model.View().Content

		assert.Contains(t, raw, styleAmber.Render("2")+" ")
		assert.Contains(t, raw, styleMuted.Render("0")+" ")
	})

	t.Run("No projects shows the empty state", func(t *testing.T) {
		h := newHarness(t)

		h.show(WorkspaceSnapshotDto{})

		assert.Contains(t, screen(h.model), "No projects")
		assert.Contains(t, screen(h.model), "press a to add one")
		assert.Contains(t, screen(h.model), "Select an agent to preview its output")
	})

	t.Run("Before the first answer the status bar says connecting", func(t *testing.T) {
		h := newHarness(t)

		assert.Contains(t, screen(h.model), "connecting…")
	})

	t.Run("The window falls back to 80 by 24 before it is measured", func(t *testing.T) {
		model := New(Config{DaemonProxy: new(MockDaemonProxy), CommandProxy: new(MockCajexCommandProxy)})

		lines := strings.Split(screen(model), "\n")

		assert.Len(t, lines, 24)
	})

	t.Run("The status bar is the last line and the view uses the alternate screen", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		h.show(alphaAndBeta)

		view := h.model.View()
		lines := strings.Split(strings.TrimRight(ansi.Strip(view.Content), "\n"), "\n")

		assert.True(t, view.AltScreen)
		assert.Len(t, lines, 40)
		assert.Contains(t, lines[len(lines)-1], "daemon online")
	})
}

func TestModel_Middle(t *testing.T) {
	t.Run("Only the selected project's agents and its worktrees are listed", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		snapshot := alphaAndBeta
		snapshot.Agents = append(append([]AgentDto{}, snapshot.Agents...), agentOf("b1", "p2", "", AgentStatusRunning, 4))

		h.show(snapshot)

		view := screen(h.model)
		assert.Regexp(t, regexp.MustCompile(`RUN\s+a1`), view)
		assert.Regexp(t, regexp.MustCompile(`EXIT\s+a3\s+0`), view)
		assert.NotContains(t, view, "b1")
		assert.Contains(t, view, "wt-1 cajex/feature-x")
		assert.Contains(t, view, "Agents · alpha")
	})

	t.Run("A child is shown below its parent and indented further", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("p1x", "")
		h.show(WorkspaceSnapshotDto{
			Projects: []ProjectDto{{ProjectID: "p1", Name: "alpha", Open: true}},
			Agents: []AgentDto{
				agentOf("p1x", "p1", "", AgentStatusRunning, 1),
				agentOf("c1", "p1", "p1x", AgentStatusRunning, 2),
			},
		})

		lines := strings.Split(screen(h.model), "\n")
		parent, child := -1, -1
		for index, line := range lines {
			if regexp.MustCompile(`RUN\s+p1x`).MatchString(line) {
				parent = index
			}
			if regexp.MustCompile(`└ RUN\s+c1`).MatchString(line) {
				child = index
			}
		}

		require.GreaterOrEqual(t, parent, 0)
		assert.Equal(t, parent+1, child)
		assert.Greater(t, strings.Index(lines[child], "c1"), strings.Index(lines[parent], "p1x"))
	})

	tests := []struct {
		name     string
		project  ProjectDto
		expected string
	}{
		{"An open project without agents invites starting one", ProjectDto{ProjectID: "p1", Name: "alpha", Open: true}, "press s to start one"},
		{"A closed project without agents asks to be opened", ProjectDto{ProjectID: "p1", Name: "alpha"}, "open the project to start agents"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)

			h.show(WorkspaceSnapshotDto{Projects: []ProjectDto{tt.project}})

			assert.Contains(t, screen(h.model), "No agents")
			assert.Contains(t, screen(h.model), tt.expected)
			assert.Contains(t, screen(h.model), "none")
		})
	}
}

func TestModel_Navigation(t *testing.T) {
	t.Run("Moving the project in the rail refreshes with its repository and shows its agents", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		h.expectStream("b1", "")
		h.show(alphaAndBeta)
		betaSnapshot := alphaAndBeta
		betaSnapshot.Agents = append(append([]AgentDto{}, alphaAndBeta.Agents...), agentOf("b1", "p2", "", AgentStatusRunning, 4))
		betaSnapshot.RepositoryPath, betaSnapshot.Worktrees = "/beta", nil
		h.daemon.On("Snapshot", mock.Anything, "/beta").Return(betaSnapshot, nil)

		press(h.model, key("j"))

		assert.Regexp(t, regexp.MustCompile(`RUN\s+b1`), screen(h.model))
		assert.NotRegexp(t, regexp.MustCompile(`RUN\s+a1`), screen(h.model))
		h.daemon.AssertCalled(t, "Snapshot", mock.Anything, "/beta")
	})

	t.Run("Tab hands movement to the middle column", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "AAA")
		h.expectStream("a2", "BBB")
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(alphaAndBeta, nil).Maybe()
		h.show(alphaAndBeta)

		press(h.model, key("tab"), key("down"))

		assert.Contains(t, screen(h.model), "Preview · a2 · RUN")
		assert.Contains(t, screen(h.model), "BBB")
		assert.NotContains(t, screen(h.model), "AAA")

		press(h.model, key("shift+tab"), key("up"))
		assert.Contains(t, screen(h.model), "Preview · a2 · RUN")
	})
}

func TestModel_Preview(t *testing.T) {
	t.Run("The selected agent's output is shown", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "tick 1\r\ntick 2\r\n")

		h.show(alphaAndBeta)

		assert.Contains(t, screen(h.model), "tick 1")
		assert.Contains(t, screen(h.model), "tick 2")
		assert.Contains(t, screen(h.model), "Preview · a1 · RUN")
	})

	t.Run("Output of a stale stream is dropped", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "AAA")
		h.show(alphaAndBeta)

		h.model.Update(outputMsg{generation: h.model.streamGeneration - 1, data: []byte("STALE")})
		h.model.Update(streamEndedMsg{generation: h.model.streamGeneration - 1})

		assert.NotContains(t, screen(h.model), "STALE")
		assert.True(t, h.model.streamEnded)
	})

	t.Run("An ended stream of a live agent is restarted on the next refresh, an exited one is not", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "AAA")
		h.show(alphaAndBeta)
		first := h.model.streamGeneration

		h.show(alphaAndBeta)

		assert.Equal(t, first+1, h.model.streamGeneration)

		h2 := newHarness(t)
		exited := WorkspaceSnapshotDto{Projects: alphaAndBeta.Projects, Agents: []AgentDto{{AgentID: "a3", ProjectID: "p1", Name: "a3", Status: AgentStatusExited, CreatedAtUnixMilli: 1}}}
		h2.expectStream("a3", "done")
		h2.show(exited)
		generation := h2.model.streamGeneration

		h2.show(exited)

		assert.Equal(t, generation, h2.model.streamGeneration)
		assert.Contains(t, screen(h2.model), "done")
	})

	t.Run("A resize resizes the emulator", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		h.show(alphaAndBeta)

		h.model.Update(tea.WindowSizeMsg{Width: 90, Height: 30})

		width, height := h.model.previewInner()
		assert.Equal(t, 90-20-28-2, width)
		assert.Equal(t, 30-1-2, height)
	})

	t.Run("A long preview shows the last rows that fit", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", strings.Repeat("line\r\n", 100)+"LAST")

		h.show(alphaAndBeta)

		assert.Contains(t, screen(h.model), "LAST")
	})

	t.Run("Without an agent the placeholder returns and the stream stops", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "AAA")
		h.show(alphaAndBeta)

		h.show(WorkspaceSnapshotDto{Projects: alphaAndBeta.Projects})

		assert.Nil(t, h.model.preview)
		assert.Contains(t, screen(h.model), "Select an agent to preview its output")
	})
}

func TestModel_ProjectActions(t *testing.T) {
	tests := []struct {
		name           string
		keys           []tea.KeyPressMsg
		snapshot       WorkspaceSnapshotDto
		expectCall     func(*MockDaemonProxy)
		expectedStatus string
	}{
		{
			name: "o opens a closed project", keys: []tea.KeyPressMsg{key("j"), key("o")}, snapshot: alphaAndBeta,
			expectCall:     func(d *MockDaemonProxy) { d.On("OpenProject", mock.Anything, "p2").Return(nil) },
			expectedStatus: "✓ opened project beta",
		},
		{
			name: "o closes an open project", keys: []tea.KeyPressMsg{key("o")}, snapshot: alphaAndBeta,
			expectCall:     func(d *MockDaemonProxy) { d.On("CloseProject", mock.Anything, "p1").Return(nil) },
			expectedStatus: "✓ closed project alpha",
		},
		{
			name: "o without projects explains what to select", keys: []tea.KeyPressMsg{key("o")}, snapshot: WorkspaceSnapshotDto{},
			expectCall: func(*MockDaemonProxy) {}, expectedStatus: "select a project first",
		},
		{
			name: "The Daemon's refusal is shown in the status bar", keys: []tea.KeyPressMsg{key("o")}, snapshot: alphaAndBeta,
			expectCall: func(d *MockDaemonProxy) {
				d.On("CloseProject", mock.Anything, "p1").Return(errors.New("project is busy"))
			},
			expectedStatus: "✗ project is busy",
		},
		{
			name: "A lost Daemon is reported plainly", keys: []tea.KeyPressMsg{key("o")}, snapshot: alphaAndBeta,
			expectCall: func(d *MockDaemonProxy) {
				d.On("CloseProject", mock.Anything, "p1").Return(ErrDaemonUnreachable)
			},
			expectedStatus: "✗ cannot reach the daemon",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.expectStream("a1", "")
			h.show(tt.snapshot)
			tt.expectCall(h.daemon)
			h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(tt.snapshot, nil).Maybe()

			press(h.model, tt.keys...)

			assert.Contains(t, screen(h.model), tt.expectedStatus)
			h.daemon.AssertExpectations(t)
		})
	}

	t.Run("Opening an open project or closing a closed one is a no-op with a reason", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(alphaAndBeta, nil).Maybe()
		h.show(alphaAndBeta)

		press(h.model, key("ctrl+k"))
		text(h.model, "open project")
		press(h.model, key("enter"))
		openedAlready := screen(h.model)
		press(h.model, key("j"), key("ctrl+k"))
		text(h.model, "close")
		press(h.model, key("enter"))

		assert.Contains(t, openedAlready, "project is already open")
		assert.Contains(t, screen(h.model), "project is already closed")
		h.daemon.AssertNotCalled(t, "OpenProject", mock.Anything, mock.Anything)
		h.daemon.AssertNotCalled(t, "CloseProject", mock.Anything, mock.Anything)
	})
}

func TestModel_AddProject(t *testing.T) {
	t.Run("The form registers the folder and name", func(t *testing.T) {
		h := newHarness(t)
		h.show(WorkspaceSnapshotDto{})
		h.daemon.On("RegisterProject", mock.Anything, RegisterProjectDto{Path: "/gamma", Name: "gamma"}).Return(nil)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(WorkspaceSnapshotDto{}, nil).Maybe()

		press(h.model, key("a"))
		formView := screen(h.model)
		text(h.model, "/gamma")
		press(h.model, key("tab"))
		text(h.model, "gamma")
		press(h.model, key("enter"))

		assert.Contains(t, formView, "Folder")
		assert.Contains(t, formView, "Name")
		assert.Contains(t, screen(h.model), "✓ added project")
		assert.Nil(t, h.model.form)
		h.daemon.AssertExpectations(t)
	})

	t.Run("The Daemon's reason for refusing a folder is shown", func(t *testing.T) {
		h := newHarness(t)
		h.show(WorkspaceSnapshotDto{})
		h.daemon.On("RegisterProject", mock.Anything, RegisterProjectDto{Path: "/plain"}).Return(errors.New("folder is not a repository"))
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(WorkspaceSnapshotDto{}, nil).Maybe()

		press(h.model, key("a"))
		text(h.model, "/plain")
		press(h.model, key("enter"))

		assert.Contains(t, screen(h.model), "✗ folder is not a repository")
		assert.NotContains(t, screen(h.model), "plain")
	})

	t.Run("Escape cancels the form and q types a letter while it is open", func(t *testing.T) {
		h := newHarness(t)
		h.show(WorkspaceSnapshotDto{})

		press(h.model, key("a"), key("q"))
		stillOpen := h.model.form != nil
		press(h.model, key("shift+tab"), key("esc"))

		assert.True(t, stillOpen)
		assert.Nil(t, h.model.form)
		h.daemon.AssertNotCalled(t, "RegisterProject", mock.Anything, mock.Anything)
	})
}

func TestModel_StartAgent(t *testing.T) {
	t.Run("The form suggests the project folder and claude", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		h.show(alphaAndBeta)

		press(h.model, key("s"))

		assert.Contains(t, screen(h.model), "/alpha")
		assert.Contains(t, screen(h.model), "claude")
		assert.Contains(t, screen(h.model), "Program")
	})

	tests := []struct {
		name     string
		program  []tea.KeyPressMsg
		folder   []tea.KeyPressMsg
		expected StartAgentDto
	}{
		{"A typed program with arguments", typed("sleep 30"), nil, StartAgentDto{ProjectID: "p1", WorkingDirectory: "/alpha", Command: "sleep", Args: []string{"30"}}},
		{"An empty program starts claude", []tea.KeyPressMsg{key("backspace")}, nil, StartAgentDto{ProjectID: "p1", WorkingDirectory: "/alpha", Command: "claude", Args: []string{}}},
		{"Leaving the suggestion starts claude", nil, nil, StartAgentDto{ProjectID: "p1", WorkingDirectory: "/alpha", Command: "claude", Args: []string{}}},
		{"A typed folder replaces the suggestion", typed("sh"), typed("/missing"), StartAgentDto{ProjectID: "p1", WorkingDirectory: "/missing", Command: "sh", Args: []string{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.expectStream("a1", "")
			h.show(alphaAndBeta)
			h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(alphaAndBeta, nil).Maybe()
			h.daemon.On("StartAgent", mock.Anything, mock.MatchedBy(func(request StartAgentDto) bool {
				return request.ProjectID == tt.expected.ProjectID && request.WorkingDirectory == tt.expected.WorkingDirectory &&
					request.Command == tt.expected.Command && strings.Join(request.Args, " ") == strings.Join(tt.expected.Args, " ")
			})).Return(nil)

			press(h.model, key("s"))
			press(h.model, tt.folder...)
			press(h.model, key("tab"))
			press(h.model, tt.program...)
			press(h.model, key("enter"))

			assert.Contains(t, screen(h.model), "✓ started agent "+tt.expected.Command)
			h.daemon.AssertExpectations(t)
		})
	}

	t.Run("A closed project refuses the form", func(t *testing.T) {
		h := newHarness(t)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(alphaAndBeta, nil).Maybe()
		h.show(alphaAndBeta)

		press(h.model, key("j"), key("s"))

		assert.Nil(t, h.model.form)
		assert.Contains(t, screen(h.model), "open the project first")
	})

	t.Run("A missing folder is refused by the Daemon", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		h.show(alphaAndBeta)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(alphaAndBeta, nil).Maybe()
		h.daemon.On("StartAgent", mock.Anything, mock.Anything).Return(errors.New("working directory does not exist"))

		press(h.model, key("s"), key("enter"))

		assert.Contains(t, screen(h.model), "✗ working directory does not exist")
	})
}

func TestModel_StopAgent(t *testing.T) {
	t.Run("x stops the selected agent", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		h.show(alphaAndBeta)
		h.daemon.On("StopAgent", mock.Anything, "a1").Return(nil)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(alphaAndBeta, nil).Maybe()

		press(h.model, key("x"))

		assert.Contains(t, screen(h.model), "✓ stopped agent a1")
		h.daemon.AssertExpectations(t)
	})

	t.Run("Without an agent it explains what to select", func(t *testing.T) {
		h := newHarness(t)
		h.show(WorkspaceSnapshotDto{Projects: alphaAndBeta.Projects})

		press(h.model, key("x"))

		assert.Contains(t, screen(h.model), "select an agent first")
		h.daemon.AssertNotCalled(t, "StopAgent", mock.Anything, mock.Anything)
	})
}

func TestModel_Attach(t *testing.T) {
	t.Run("Not available yet runs nothing", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		h.show(alphaAndBeta)

		press(h.model, key("tab"), key("enter"))

		assert.Contains(t, screen(h.model), "attach is not available yet")
		h.commands.AssertNotCalled(t, "AttachCommand", mock.Anything)
	})

	t.Run("Without an agent it explains what to select", func(t *testing.T) {
		h := newHarness(t, func(c *Config) { c.AttachEnabled = true })
		h.show(WorkspaceSnapshotDto{Projects: alphaAndBeta.Projects})

		press(h.model, key("tab"), key("enter"))

		assert.Contains(t, screen(h.model), "select an agent first")
	})

	t.Run("When available the agent's terminal command is handed to the program", func(t *testing.T) {
		h := newHarness(t, func(c *Config) { c.AttachEnabled = true })
		h.expectStream("a1", "")
		h.show(alphaAndBeta)
		h.commands.On("AttachCommand", "a1").Return(exec.Command("true"))

		h.model.Update(key("tab"))
		_, cmd := h.model.Update(key("enter"))

		assert.NotNil(t, cmd)
		h.commands.AssertExpectations(t)
	})

	t.Run("Coming back refreshes and restarts the preview", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "AAA")
		h.show(alphaAndBeta)
		generation := h.model.streamGeneration
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(alphaAndBeta, nil)

		_, cmd := h.model.Update(attachDoneMsg{})
		settle(h.model, cmd)

		assert.Equal(t, generation+1, h.model.streamGeneration)
		assert.Contains(t, screen(h.model), "AAA")
	})

	t.Run("A failed attach is reported", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		h.show(alphaAndBeta)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(alphaAndBeta, nil)

		_, cmd := h.model.Update(attachDoneMsg{err: errors.New("exit status 1")})
		settle(h.model, cmd)

		assert.Contains(t, screen(h.model), "✗ exit status 1")
	})
}

func TestModel_EnterAndMergeNeedTheMiddleColumn(t *testing.T) {
	tests := []struct {
		name string
		key  string
	}{
		{"enter does not attach while the rail is focused", "enter"},
		{"m does not merge while the rail is focused", "m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, func(c *Config) { c.AttachEnabled, c.MergeEnabled = true, true })
			h.show(alphaAndBeta)

			_, cmd := h.model.Update(key(tt.key))

			assert.Nil(t, cmd)
			assert.Empty(t, h.model.status.text)
			h.commands.AssertNotCalled(t, "AttachCommand", mock.Anything)
			h.commands.AssertNotCalled(t, "Merge", mock.Anything, mock.Anything)
		})
	}

	t.Run("The palette still attaches and merges whatever has focus", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaAndBeta)

		press(h.model, key("ctrl+k"))
		text(h.model, "attach")
		press(h.model, key("enter"))
		attach := screen(h.model)
		press(h.model, key("ctrl+k"))
		text(h.model, "merge")
		press(h.model, key("enter"))

		assert.Contains(t, attach, "attach is not available yet")
		assert.Equal(t, FocusRail, h.model.workspace.Focus())
		assert.Contains(t, screen(h.model), "select a worktree first")
	})
}

func TestModel_StaleWorktrees(t *testing.T) {
	t.Run("A snapshot asked for the previous project does not list its worktrees under the new one", func(t *testing.T) {
		h := newHarness(t)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(alphaAndBeta, nil).Maybe()
		h.show(alphaAndBeta)
		press(h.model, key("j"))

		h.show(alphaAndBeta)

		assert.NotContains(t, screen(h.model), "cajex/feature-x")
		assert.Contains(t, screen(h.model), "Agents · beta")
	})
}

func TestModel_Merge(t *testing.T) {
	selectWorktree := func(h harness) {
		h.show(alphaAndBeta)
		press(h.model, key("tab"), key("j"), key("j"), key("j"))
	}

	tests := []struct {
		name           string
		result         MergeResultDto
		err            error
		expectedStatus string
	}{
		{"A successful merge shows its message", MergeResultDto{Succeeded: true, Message: "merged into main"}, nil, "✓ merge wt-1 succeeded: merged into main"},
		{"A successful merge without a message", MergeResultDto{Succeeded: true}, nil, "✓ merge wt-1 succeeded"},
		{"A failed merge shows why", MergeResultDto{Message: "conflict in a.txt"}, nil, "✗ merge wt-1 failed: conflict in a.txt"},
		{"A merge that cannot run is reported", MergeResultDto{}, errors.New("no such file"), "✗ merge wt-1 failed: no such file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, func(c *Config) { c.MergeEnabled = true })
			h.expectStream("a1", "")
			h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(alphaAndBeta, nil).Maybe()
			h.commands.On("Merge", mock.Anything, "wt-1").Return(tt.result, tt.err)
			selectWorktree(h)

			press(h.model, key("m"))

			assert.Contains(t, screen(h.model), tt.expectedStatus)
			h.commands.AssertExpectations(t)
		})
	}

	t.Run("Not available yet runs nothing", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		selectWorktree(h)

		press(h.model, key("m"))

		assert.Contains(t, screen(h.model), "merge is not available yet")
		h.commands.AssertNotCalled(t, "Merge", mock.Anything, mock.Anything)
	})

	t.Run("Without a worktree selected it explains what to select", func(t *testing.T) {
		h := newHarness(t, func(c *Config) { c.MergeEnabled = true })
		h.expectStream("a1", "")
		h.show(alphaAndBeta)

		press(h.model, key("tab"), key("m"))

		assert.Contains(t, screen(h.model), "select a worktree first")
	})
}

func TestModel_Palette(t *testing.T) {
	t.Run("Typing filters the actions", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		h.show(alphaAndBeta)

		press(h.model, key("ctrl+k"))
		everything := screen(h.model)
		text(h.model, "stop")

		assert.Contains(t, everything, "Cajex Everywhere")
		assert.Contains(t, everything, "Open project")
		assert.Contains(t, screen(h.model), "Stop agent")
		assert.NotContains(t, screen(h.model), "Open project")
	})

	t.Run("Text matching nothing says so", func(t *testing.T) {
		h := newHarness(t)

		press(h.model, key("ctrl+k"))
		text(h.model, "zzzz")

		assert.Contains(t, screen(h.model), "No matching actions")
	})

	t.Run("Enter on nothing closes the palette without running anything", func(t *testing.T) {
		h := newHarness(t)

		press(h.model, key("ctrl+k"))
		text(h.model, "zzzz")
		press(h.model, key("enter"))

		assert.False(t, h.model.paletteOpen)
	})

	t.Run("Choosing an action runs it and closes the palette", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		h.show(alphaAndBeta)
		h.daemon.On("OpenProject", mock.Anything, "p2").Return(nil)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(alphaAndBeta, nil).Maybe()
		press(h.model, key("j"), key("ctrl+k"))

		text(h.model, "open project")
		press(h.model, key("enter"))

		assert.False(t, h.model.paletteOpen)
		assert.NotContains(t, screen(h.model), "Cajex Everywhere")
		h.daemon.AssertExpectations(t)
	})

	t.Run("An action that cannot run explains why", func(t *testing.T) {
		h := newHarness(t)
		h.show(WorkspaceSnapshotDto{Projects: alphaAndBeta.Projects})
		press(h.model, key("ctrl+k"))

		text(h.model, "stop")
		press(h.model, key("enter"))

		assert.Contains(t, screen(h.model), "select an agent first")
		assert.False(t, h.model.paletteOpen)
	})

	t.Run("Arrows move the highlight and escape closes", func(t *testing.T) {
		h := newHarness(t)
		h.show(WorkspaceSnapshotDto{})

		press(h.model, key("ctrl+k"), key("down"), key("down"), key("up"))
		moved := h.model.palette.Cursor()
		press(h.model, key("esc"))

		assert.Equal(t, 1, moved)
		assert.False(t, h.model.paletteOpen)
	})

	t.Run("The refresh and quit actions are reachable by name", func(t *testing.T) {
		h := newHarness(t)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(WorkspaceSnapshotDto{}, nil)
		press(h.model, key("ctrl+k"))
		text(h.model, "refresh")

		_, refreshCmd := h.model.Update(key("enter"))
		settle(h.model, refreshCmd)
		press(h.model, key("ctrl+k"))
		text(h.model, "quit")
		_, quitCmd := h.model.Update(key("enter"))

		h.daemon.AssertCalled(t, "Snapshot", mock.Anything, "")
		assert.IsType(t, tea.QuitMsg{}, quitCmd())
	})
}

func TestModel_DaemonAway(t *testing.T) {
	t.Run("An unreachable Daemon shows the away screen and recovers", func(t *testing.T) {
		h := newHarness(t, func(c *Config) { c.RetryInterval = 2 * time.Second })
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(WorkspaceSnapshotDto{}, ErrDaemonUnreachable).Once()
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(alphaAndBeta, nil)
		h.expectStream("a1", "")

		settle(h.model, h.model.Init())
		away := screen(h.model)
		press(h.model, key("a"), key("x"), key("r"))

		assert.Contains(t, away, "Cannot reach the Cajex daemon")
		assert.Contains(t, away, "looked for: /tmp/cajex.sock")
		assert.Contains(t, away, "start it with:  cajex daemon")
		assert.Contains(t, away, "retrying every 2s")
		assert.NotContains(t, screen(h.model), "Cannot reach")
		assert.Contains(t, screen(h.model), "alpha")
	})

	t.Run("Only r, q and ctrl+c act on the away screen", func(t *testing.T) {
		h := newHarness(t)
		h.model.away = true

		_, ignored := h.model.Update(key("a"))
		_, quit := h.model.Update(key("q"))
		_, interrupt := h.model.Update(key("ctrl+c"))

		assert.Nil(t, ignored)
		assert.IsType(t, tea.QuitMsg{}, quit())
		assert.IsType(t, tea.QuitMsg{}, interrupt())
		assert.Nil(t, h.model.form)
	})

	t.Run("The Daemon stopping while in use shows the away screen", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		h.show(alphaAndBeta)

		_, cmd := h.model.Update(refreshFailedMsg{err: ErrDaemonUnreachable})
		settle(h.model, cmd)

		assert.Contains(t, screen(h.model), "Cannot reach the Cajex daemon")
	})

	t.Run("The away screen survives a narrow window", func(t *testing.T) {
		h := newHarness(t)
		h.model.away = true
		h.model.Update(tea.WindowSizeMsg{Width: 30, Height: 10})

		assert.Len(t, strings.Split(screen(h.model), "\n"), 10)
	})

	t.Run("Another refresh error keeps the layout and shows the reason", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		h.show(alphaAndBeta)

		_, cmd := h.model.Update(refreshFailedMsg{err: errors.New("boom")})
		settle(h.model, cmd)

		assert.Contains(t, screen(h.model), "✗ boom")
		assert.Contains(t, screen(h.model), "alpha")
		assert.False(t, h.model.away)
	})
}

func TestModel_RefreshLoop(t *testing.T) {
	t.Run("A refresh asked for during another is queued and runs once", func(t *testing.T) {
		h := newHarness(t)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(WorkspaceSnapshotDto{}, nil)

		first := h.model.refresh()
		second := h.model.refresh()
		_, next := h.model.Update(messagesOf(first)[0])
		settle(h.model, next)

		assert.Nil(t, second)
		h.daemon.AssertNumberOfCalls(t, "Snapshot", 2)
	})

	t.Run("A tick refreshes and only one tick is ever pending", func(t *testing.T) {
		h := newHarness(t)
		h.daemon.On("Snapshot", mock.Anything, mock.Anything).Return(WorkspaceSnapshotDto{}, nil)

		_, afterTick := h.model.Update(tickMsg{})
		_, scheduled := h.model.Update(messagesOf(afterTick)[0])
		_, duplicate := h.model.Update(snapshotMsg{})

		assert.NotNil(t, scheduled)
		assert.True(t, h.model.tickPending)
		assert.Nil(t, duplicate)
	})

	t.Run("A status message expires, a newer one is kept", func(t *testing.T) {
		h := newHarness(t)

		h.model.setStatus("old", levelWarning)
		oldSequence := h.model.statusSeq
		h.model.setStatus("new", levelWarning)
		h.model.Update(statusExpiredMsg{sequence: oldSequence})
		kept := screen(h.model)
		h.model.Update(statusExpiredMsg{sequence: h.model.statusSeq})

		assert.Contains(t, kept, "new")
		assert.NotContains(t, screen(h.model), "new")
	})

	t.Run("Unknown messages are ignored and quit stops the stream", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("a1", "")
		h.show(alphaAndBeta)

		_, ignored := h.model.Update(struct{}{})
		press(h.model, key("q"))

		assert.Nil(t, ignored)
		assert.Nil(t, h.model.preview)
	})

	t.Run("Init asks for the window size and a snapshot", func(t *testing.T) {
		h := newHarness(t)
		h.daemon.On("Snapshot", mock.Anything, "").Return(WorkspaceSnapshotDto{}, nil)

		messages := messagesOf(h.model.Init())

		assert.Len(t, messages, 2)
	})
}

func TestNew(t *testing.T) {
	t.Run("Defaults are filled and proxies built when not injected", func(t *testing.T) {
		model := New(Config{ExecutablePath: "/bin/cajex", BaseURL: "http://cajex"})

		assert.Equal(t, time.Second, model.cfg.RefreshInterval)
		assert.Equal(t, 2*time.Second, model.cfg.RetryInterval)
		assert.IsType(t, &DaemonProxy{}, model.cfg.DaemonProxy)
		assert.IsType(t, &CajexCommandProxy{}, model.cfg.CommandProxy)
	})

	t.Run("Injected proxies and intervals win", func(t *testing.T) {
		daemon := new(MockDaemonProxy)

		model := New(Config{DaemonProxy: daemon, RefreshInterval: time.Minute})

		assert.Same(t, daemon, model.cfg.DaemonProxy)
		assert.Equal(t, time.Minute, model.cfg.RefreshInterval)
	})
}

func TestWaitForOutput(t *testing.T) {
	t.Run("Queued chunks are coalesced into one message", func(t *testing.T) {
		channel := make(chan []byte, 4)
		channel <- []byte("a")
		channel <- []byte("b")
		channel <- []byte("c")

		msg := waitForOutput(3, channel)()

		assert.Equal(t, outputMsg{generation: 3, data: []byte("abc")}, msg)
	})

	t.Run("A stream closing after a chunk still delivers the chunk", func(t *testing.T) {
		channel := make(chan []byte, 2)
		channel <- []byte("a")
		close(channel)

		first := waitForOutput(1, channel)()
		second := waitForOutput(1, channel)()

		assert.Equal(t, outputMsg{generation: 1, data: []byte("a")}, first)
		assert.Equal(t, streamEndedMsg{generation: 1}, second)
	})
}

func TestPumpOutput(t *testing.T) {
	t.Run("A stream nobody reads stops when its context is cancelled and the channel closes", func(t *testing.T) {
		daemon := new(MockDaemonProxy)
		ctx, cancel := context.WithCancel(context.Background())
		channel := make(chan []byte, 1)
		daemon.On("StreamOutput", mock.Anything, "a1", mock.Anything).Run(func(args mock.Arguments) {
			emit := args.Get(2).(func([]byte))
			emit([]byte("one"))
			cancel()
			emit([]byte("two"))
		}).Return(nil)

		pumpOutput(ctx, daemon, "a1", channel)

		first, open := <-channel
		_, stillOpen := <-channel
		assert.True(t, open)
		assert.Equal(t, "one", string(first))
		assert.False(t, stillOpen)
	})
}

func TestModel_Layout(t *testing.T) {
	tests := []struct {
		name           string
		width          int
		expectedMiddle int
	}{
		{"A wide window gives the middle column 34", 140, 34},
		{"A medium window gives it 32", 110, 32},
		{"A narrow window gives it 28", 80, 28},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.model.Update(tea.WindowSizeMsg{Width: tt.width, Height: 24})

			rail, middle, preview, height := h.model.paneSizes()

			assert.Equal(t, 20, rail)
			assert.Equal(t, tt.expectedMiddle, middle)
			assert.Equal(t, tt.width-20-tt.expectedMiddle, preview)
			assert.Equal(t, 23, height)
		})
	}

	t.Run("A narrow status bar drops the hints, then truncates", func(t *testing.T) {
		h := newHarness(t)
		h.show(WorkspaceSnapshotDto{})

		h.model.Update(tea.WindowSizeMsg{Width: 60, Height: 24})
		medium := screen(h.model)
		h.model.Update(tea.WindowSizeMsg{Width: 20, Height: 24})
		narrow := screen(h.model)

		assert.Contains(t, medium, "ctrl+k palette · q quit")
		assert.NotContains(t, medium, "tab pane")
		assert.NotContains(t, narrow, "ctrl+k")
		lines := strings.Split(narrow, "\n")
		assert.LessOrEqual(t, ansi.StringWidth(lines[len(lines)-1]), 20)
	})

	t.Run("The middle column's hints follow the focus", func(t *testing.T) {
		h := newHarness(t)
		h.show(WorkspaceSnapshotDto{})

		press(h.model, key("tab"))

		assert.Contains(t, screen(h.model), "enter attach")
	})

	t.Run("Starting agents and failed exits are badged", func(t *testing.T) {
		h := newHarness(t)
		failed := 2
		h.show(WorkspaceSnapshotDto{
			Projects: []ProjectDto{{ProjectID: "p1", Name: "alpha", Open: true}},
			Agents: []AgentDto{
				agentOf("boot", "p1", "", AgentStatusStarting, 1),
				{AgentID: "bad", ProjectID: "p1", Name: "bad", Status: AgentStatusExited, ExitCode: &failed, CreatedAtUnixMilli: 2},
			},
		})

		view := screen(h.model)

		assert.Regexp(t, regexp.MustCompile(`START\s+boot`), view)
		assert.Regexp(t, regexp.MustCompile(`EXIT\s+bad\s+2`), view)
		assert.Contains(t, view, "Preview · boot · START")
	})

	t.Run("r refreshes and ctrl+c quits", func(t *testing.T) {
		h := newHarness(t)
		h.daemon.On("Snapshot", mock.Anything, "").Return(WorkspaceSnapshotDto{}, nil)

		press(h.model, key("r"))
		_, quit := h.model.Update(key("ctrl+c"))

		h.daemon.AssertNumberOfCalls(t, "Snapshot", 1)
		assert.IsType(t, tea.QuitMsg{}, quit())
	})
}
