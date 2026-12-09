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
)

// messagesOf runs a command and returns what it produced, flattening batches. Commands that wait longer than the
// deadline (ticks, open streams) are dropped.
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
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "ctrl+k":
		return tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl}
	case "ctrl+p":
		return tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	case "ctrl+g":
		return tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl}
	case "ctrl+]":
		return tea.KeyPressMsg{Code: ']', Mod: tea.ModCtrl}
	case "alt+1":
		return tea.KeyPressMsg{Code: '1', Mod: tea.ModAlt}
	case "alt+2":
		return tea.KeyPressMsg{Code: '2', Mod: tea.ModAlt}
	case "alt+3":
		return tea.KeyPressMsg{Code: '3', Mod: tea.ModAlt}
	}
	return tea.KeyPressMsg{Code: rune(name[0]), Text: name}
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
	t        *testing.T
	model    *Model
	daemon   *MockDaemonProxy
	commands *MockCajexCommandProxy
	changes  *MockChangeProxy
	shells   *MockShellProxy
	input    *inputLog
}

// openedAt is the moment the window "opens" in tests; agents that ended before it get no tile.
var openedAt = time.UnixMilli(1_000_000)

func newHarness(t *testing.T, adjust ...func(*Config)) harness {
	t.Helper()
	daemon, commands, changes := new(MockDaemonProxy), new(MockCajexCommandProxy), new(MockChangeProxy)
	changes.On("ListChanges", mock.Anything, mock.Anything).Return(ChangeListDto{}, nil).Maybe()
	input := &inputLog{typed: map[string]string{}}
	daemon.On("SendInput", mock.Anything, mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		input.add(args.String(1), args.Get(2).([]byte))
	}).Return(nil).Maybe()
	daemon.On("ResizeAgent", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	daemon.On("ChangeCounts", mock.Anything, mock.Anything).Return(map[string]ChangeCountsVo{}, nil).Maybe()
	shells := new(MockShellProxy)
	shells.On("ListShells", mock.Anything, mock.Anything).Return([]ShellDto(nil), nil).Maybe()
	shells.On("ResizeShell", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	cfg := Config{DaemonProxy: daemon, CommandProxy: commands, ChangeProxy: changes, ShellProxy: shells, UserHome: "/home/dev", SocketPath: "/tmp/cajex.sock", Clock: func() time.Time { return openedAt }, MergeEnabled: true}
	for _, change := range adjust {
		change(&cfg)
	}
	model := New(cfg)
	model.Update(tea.WindowSizeMsg{Width: 160, Height: 46})
	model.page().Show(PageTargetVo{}) // what Init does, without the first refresh
	t.Cleanup(func() { model.quit() })
	return harness{t: t, model: model, daemon: daemon, commands: commands, changes: changes, shells: shells, input: input}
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
	// The Daemon from now on answers refreshes of this repository with this snapshot.
	h.daemon.ExpectedCalls = slices.DeleteFunc(h.daemon.ExpectedCalls, func(call *mock.Call) bool {
		return call.Method == "Snapshot" && len(call.Arguments) == 2 && call.Arguments[1] == snapshot.RepositoryPath
	})
	h.daemon.On("Snapshot", mock.Anything, snapshot.RepositoryPath).Return(snapshot, nil).Maybe()
	_, cmd := h.model.Update(snapshotMsg{snapshot: snapshot})
	settle(h.model, cmd)
}

func (h harness) press(names ...string) {
	for _, name := range names {
		press(h.model, key(name))
	}
}

func (h harness) typeText(content string) { press(h.model, typed(content)...) }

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

var alphaProject = ProjectDto{ProjectID: "p1", Name: "alpha", RootPath: "/alpha", Open: true, CurrentBranch: "main"}

func liveAgent(id, parent string, created int64) AgentDto {
	return AgentDto{AgentID: id, ProjectID: "p1", ParentAgentID: parent, Name: id, Status: AgentStatusRunning, CreatedAtUnixMilli: created, WorkingDirectory: "/alpha"}
}

func exitedAgent(id string, code int, exitedAt int64) AgentDto {
	agent := liveAgent(id, "", 1)
	agent.Status, agent.ExitCode, agent.ExitedAtUnixMilli = AgentStatusExited, &code, exitedAt
	return agent
}

func alphaWith(agents ...AgentDto) WorkspaceSnapshotDto {
	return WorkspaceSnapshotDto{RepositoryPath: "/alpha", Projects: []ProjectDto{alphaProject}, Agents: agents}
}
