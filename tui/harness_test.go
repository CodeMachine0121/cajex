package tui

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/tui/agents"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/review"
	"github.com/CodeMachine0121/cajex/tui/terminals"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// settle feeds a command's results back into the model until nothing more comes.
func settle(model *Model, cmd tea.Cmd) {
	late := lateOf(model)
	for depth := 0; depth < 8 && cmd != nil; depth++ {
		var next []tea.Cmd
		for _, msg := range tuitest.MessagesNowOrLater(cmd, late) {
			_, produced := model.Update(msg)
			next = append(next, produced)
		}
		cmd = tea.Batch(next...)
	}
}

// lateMessages holds, per window, what its waiting commands (ticks, streams, input failures) produced after settle
// stopped waiting for them; a test that expects such a message takes it with awaitLate.
var lateMessages sync.Map

func lateOf(model *Model) chan tea.Msg {
	late, _ := lateMessages.LoadOrStore(model, make(chan tea.Msg, 256))
	return late.(chan tea.Msg)
}

// awaitLate hands the window what its waiting commands produce until the condition holds; false when it never does.
func (h harness) awaitLate(condition func() bool) bool {
	h.t.Helper()
	deadline := time.After(5 * time.Second)
	for !condition() {
		select {
		case msg := <-lateOf(h.model):
			_, cmd := h.model.Update(msg)
			settle(h.model, cmd)
		case <-deadline:
			return false
		}
	}
	return true
}

func press(model *Model, keys ...tea.KeyPressMsg) {
	for _, key := range keys {
		_, cmd := model.Update(key)
		settle(model, cmd)
	}
}

// inputLog records what the window typed into agents.
type inputLog struct {
	mutex sync.Mutex
	typed map[string]string
}

func (l *inputLog) add(agentID string, data []byte) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.typed[agentID] += string(data)
}

func (l *inputLog) of(agentID string) string {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.typed[agentID]
}

type harness struct {
	t       *testing.T
	model   *Model
	daemon  *MockWindowProxy
	remote  *MockRemoteProxy
	agents  *agents.MockAgentProxy
	changes *review.MockChangeProxy
	shells  *terminals.MockShellProxy
	input   *inputLog
}

// openedAt is the moment the window "opens" in tests; agents that ended before it get no tile.
var openedAt = time.UnixMilli(1_000_000)

func newHarness(t *testing.T, adjust ...func(*Config)) harness {
	t.Helper()
	daemon, remoteProxy, changes := new(MockWindowProxy), new(MockRemoteProxy), new(review.MockChangeProxy)
	changes.On("ListChanges", mock.Anything, mock.Anything).Return(review.ChangeListDto{}, nil).Maybe()
	input := &inputLog{typed: map[string]string{}}
	agentProxy := new(agents.MockAgentProxy)
	agentProxy.On("SendInput", mock.Anything, mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		input.add(args.String(1), args.Get(2).([]byte))
	}).Return(nil).Maybe()
	agentProxy.On("ResizeAgent", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	agentProxy.On("ChangeCounts", mock.Anything, mock.Anything, mock.Anything).Return(map[string]window.ChangeCountsVo{}, nil).Maybe()
	shells := new(terminals.MockShellProxy)
	shells.On("ListShells", mock.Anything, mock.Anything).Return([]terminals.ShellDto(nil), []terminals.TerminalTabVo(nil), nil).Maybe()
	shells.On("ResizeShell", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	cfg := Config{
		WindowProxy: daemon, RemoteProxy: remoteProxy, AgentProxy: agentProxy, ChangeProxy: changes, ShellProxy: shells,
		UserHome: "/home/dev", SocketPath: "/tmp/cajex.sock", Clock: func() time.Time { return openedAt },
	}
	for _, change := range adjust {
		change(&cfg)
	}
	model := New(cfg)
	model.Update(tea.WindowSizeMsg{Width: 160, Height: 46})
	model.pages.Current().Show(page.TargetVo{}) // what Init does, without the first refresh
	t.Cleanup(func() { model.pages.Close() })
	return harness{t: t, model: model, daemon: daemon, remote: remoteProxy, agents: agentProxy, changes: changes, shells: shells, input: input}
}

// expectStream makes the Daemon replay output for an agent and then end the stream.
func (h harness) expectStream(agentID, output string) {
	h.agents.On("StreamOutput", mock.Anything, agentID, mock.Anything).Run(func(args mock.Arguments) {
		if output != "" {
			args.Get(2).(func([]byte))([]byte(output))
		}
	}).Return(nil).Maybe()
}

// unsetCalls drops the expected calls the test no longer wants, one at a time through Call.Unset, which holds the mock's
// own lock: the window's goroutines (streams, refreshes) may be calling the mock meanwhile, and writing ExpectedCalls
// directly would race with them.
func unsetCalls(m *mock.Mock, unwanted func(call *mock.Call) bool) {
	for {
		index := slices.IndexFunc(m.ExpectedCalls, unwanted)
		if index < 0 {
			return
		}
		m.ExpectedCalls[index].Unset()
	}
}

// ofMethod matches the expected calls of one method.
func ofMethod(method string) func(call *mock.Call) bool {
	return func(call *mock.Call) bool { return call.Method == method }
}

// anyCall matches every expected call.
func anyCall(*mock.Call) bool { return true }

// answerRefresh makes the Daemon answer every refresh from now on with the snapshot's projects and agents, and a refresh
// of the project ("" for none) with the rest of it, or with the error.
func (h harness) answerRefresh(projectID string, snapshot window.WindowSnapshotDto, err error) {
	unsetCalls(&h.daemon.Mock, func(call *mock.Call) bool {
		return call.Method == "Overview" || call.Method == "ProjectDetails" && call.Arguments[1] == projectID
	})
	h.daemon.On("Overview", mock.Anything).Return(window.WindowOverviewDto{
		Projects: snapshot.Projects, Agents: snapshot.Agents, FrozenProjectIDs: snapshot.FrozenProjectIDs,
		Warnings: snapshot.Warnings, RemovalRequests: snapshot.RemovalRequests,
	}, err).Maybe()
	if projectID == "" {
		return
	}
	h.daemon.On("ProjectDetails", mock.Anything, projectID).Return(window.ProjectDetailsDto{
		ProjectID: snapshot.ProjectID, Boards: snapshot.Boards, Worktrees: snapshot.Worktrees,
		Repositories: snapshot.Repositories, RepositoriesKnown: snapshot.RepositoriesKnown,
	}, err).Maybe()
}

// show applies a snapshot and keeps answering refreshes with it; agents nobody set a stream expectation for get a
// silent one.
func (h harness) show(snapshot window.WindowSnapshotDto) {
	for _, agent := range snapshot.Agents {
		h.expectStream(agent.AgentID, "")
	}
	h.answerRefresh(snapshot.ProjectID, snapshot, nil)
	_, cmd := h.model.Update(snapshotMsg{snapshot: snapshot})
	settle(h.model, cmd)
}

func (h harness) press(names ...string) {
	for _, name := range names {
		press(h.model, tuitest.Key(name))
	}
}

func (h harness) typeText(content string) { press(h.model, tuitest.Typed(content)...) }

func (h harness) resize(width, height int) {
	_, cmd := h.model.Update(tea.WindowSizeMsg{Width: width, Height: height})
	settle(h.model, cmd)
}

// lines is the window as plain text, one string per terminal row.
func (h harness) lines() []string {
	return strings.Split(ansi.Strip(h.model.View().Content), "\n")
}

func (h harness) screen() string { return strings.Join(h.lines(), "\n") }

func (h harness) raw() string { return h.model.View().Content }

// where finds the first occurrence of text on the screen: its row and column in cells.
func (h harness) where(text string) (row, column int, found bool) {
	for index, line := range h.lines() {
		if at := strings.Index(line, text); at >= 0 {
			return index, utf8.RuneCountInString(line[:at]), true
		}
	}
	return 0, 0, false
}

func (h harness) topBar() string { return h.lines()[0] }

func (h harness) bottomLine() string {
	lines := h.lines()
	return strings.TrimRight(lines[len(lines)-1], " ")
}

var alphaProject = window.ProjectDto{ProjectID: "p1", Name: "alpha", RootPath: "/alpha", Open: true, CurrentBranch: "main"}

// workBoard is the open Board the test agents are on.
var workBoard = window.BoardDto{ID: "brd-work", Name: "work"}

func liveAgent(id, parent string, created int64) window.AgentDto {
	return window.AgentDto{AgentID: id, ProjectID: "p1", BoardID: workBoard.ID, ParentAgentID: parent, Name: id, Status: window.AgentStatusRunning, CreatedAtUnixMilli: created, WorkingDirectory: "/alpha"}
}

func exitedAgent(id string, code int, exitedAt int64) window.AgentDto {
	agent := liveAgent(id, "", 1)
	agent.Status, agent.ExitCode, agent.ExitedAtUnixMilli = window.AgentStatusExited, &code, exitedAt
	return agent
}

func alphaWith(agents ...window.AgentDto) window.WindowSnapshotDto {
	return window.WindowSnapshotDto{
		ProjectID: "p1", Projects: []window.ProjectDto{alphaProject}, Agents: agents, Boards: []window.BoardDto{workBoard},
		Repositories: []window.RepositoryDto{{Place: ".", Folder: "/alpha"}}, RepositoriesKnown: true,
	}
}
