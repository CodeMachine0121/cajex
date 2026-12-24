package screen

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
)

const (
	sendInputTimeout = 2 * time.Second
	resizeTimeout    = 2 * time.Second
	// defaultColumns and defaultRows are the size of a terminal that was never drawn.
	defaultColumns = 80
	defaultRows    = 24
)

// LiveStateVo says what a terminal can still do.
type LiveStateVo int

// The states of a terminal.
const (
	// LiveRunning takes input and a new size.
	LiveRunning LiveStateVo = iota
	// LiveQueued has no program yet: it takes neither.
	LiveQueued
	// LiveEnded keeps its last output and takes neither.
	LiveEnded
)

// TerminalSizeVo is a terminal's size in cells.
type TerminalSizeVo struct {
	Columns int
	Rows    int
}

// LiveTerminalVo is a terminal a page shows: an agent's or a shell's.
type LiveTerminalVo struct {
	ID string
	// Area is where its screen is drawn on the page; the zero area when the page does not draw it now.
	Area  canvas.RectVo
	State LiveStateVo
}

// IsDrawn is false for a terminal the page keeps without drawing it.
func (t LiveTerminalVo) IsDrawn() bool { return t.Area != canvas.RectVo{} }

// Size is the size its area gives it, never smaller than one cell.
func (t LiveTerminalVo) Size() TerminalSizeVo {
	return TerminalSizeVo{Columns: max(t.Area.Width, 1), Rows: max(t.Area.Height, 1)}
}

// TerminalLinkVo is how a page's terminals are reached at the Daemon, each by its id.
type TerminalLinkVo struct {
	// Follow streams the output, calling onOutput for every chunk, until it ends or ctx is cancelled.
	Follow func(ctx context.Context, id string, onOutput func([]byte)) error
	// Send types data into the terminal.
	Send func(ctx context.Context, id string, data []byte) error
	// Resize gives the terminal a new size.
	Resize func(ctx context.Context, id string, columns, rows int) error
}

// terminalResizedMsg is the Daemon's answer to a new size, for the page whose terminals asked.
type terminalResizedMsg struct {
	terminals *LiveTerminalsDomain
	id        string
	size      TerminalSizeVo
	failed    bool
}

// LiveTerminalsDomain is the terminals of one page: a screen and an output stream for each, the size the Daemon last
// heard of, and the one the Developer types into.
type LiveTerminalsDomain struct {
	link     TerminalLinkVo
	streams  map[string]*OutputStream
	sent     map[string]TerminalSizeVo
	typingID string
}

// NewLiveTerminalsDomain starts with no terminals.
func NewLiveTerminalsDomain(link TerminalLinkVo) *LiveTerminalsDomain {
	return &LiveTerminalsDomain{link: link, streams: map[string]*OutputStream{}, sent: map[string]TerminalSizeVo{}}
}

// Follow brings the screens in line with the terminals a page shows: one that is not shown any more is dropped, one
// without a stream is started, one whose stream ended is started again unless it ended itself, and all get their size.
// Typing into a terminal that is gone or has ended stops; ended gives the command that says so.
func (d *LiveTerminalsDomain) Follow(shown []LiveTerminalVo, ended func(id string) tea.Cmd) tea.Cmd {
	states := map[string]LiveStateVo{}
	for _, terminal := range shown {
		states[terminal.ID] = terminal.State
	}
	for id := range d.streams {
		if _, isShown := states[id]; !isShown {
			d.Drop(id)
		}
	}
	var cmds []tea.Cmd
	for _, terminal := range shown {
		if stream := d.streams[terminal.ID]; stream == nil || stream.Ended() && terminal.State != LiveEnded {
			cmds = append(cmds, d.Start(terminal))
		}
	}
	cmds = append(cmds, d.Fit(shown))
	if state, isShown := states[d.typingID]; d.typingID != "" && (!isShown || state == LiveEnded) {
		cmds = append(cmds, ended(d.typingID))
		d.EndTyping()
	}
	return tea.Batch(cmds...)
}

// Start gives a terminal a fresh screen and follows its output from the beginning. The screen has the size of the area
// it is drawn in, else that of the screen it replaces, else the default one.
func (d *LiveTerminalsDomain) Start(terminal LiveTerminalVo) tea.Cmd {
	id, size := terminal.ID, TerminalSizeVo{Columns: defaultColumns, Rows: defaultRows}
	if previous := d.streams[id]; previous != nil {
		size.Columns, size.Rows = previous.Screen().Size()
		previous.Close()
	}
	if terminal.IsDrawn() {
		size = terminal.Size()
	}
	fresh := NewTerminalScreenDomain(size.Columns, size.Rows)
	if d.typingID == id {
		fresh.SetSink(d.senderTo(id))
	}
	link := d.link
	stream, follow := NewOutputStream(id, fresh, func(ctx context.Context, onOutput func([]byte)) error {
		return link.Follow(ctx, id, onOutput)
	})
	d.streams[id] = stream
	return tea.Batch(follow, fresh.NextInputFailure())
}

// Fit gives every drawn screen the size of its area, and tells the Daemon a size it has not heard of when the terminal
// runs.
func (d *LiveTerminalsDomain) Fit(shown []LiveTerminalVo) tea.Cmd {
	var cmds []tea.Cmd
	for _, terminal := range shown {
		stream, id, size := d.streams[terminal.ID], terminal.ID, terminal.Size()
		if stream == nil || !terminal.IsDrawn() {
			continue
		}
		stream.Screen().Resize(size.Columns, size.Rows)
		if terminal.State == LiveEnded {
			delete(d.sent, id)
		}
		if terminal.State != LiveRunning || d.sent[id] == size {
			continue
		}
		d.sent[id] = size
		link := d.link
		cmds = append(cmds, page.DaemonCmd(resizeTimeout, func(ctx context.Context) tea.Msg {
			return terminalResizedMsg{terminals: d, id: id, size: size, failed: link.Resize(ctx, id, size.Columns, size.Rows) != nil}
		}))
	}
	return tea.Batch(cmds...)
}

// Drop stops following a terminal and releases its screen; it stays the one typed into until EndTyping.
func (d *LiveTerminalsDomain) Drop(id string) {
	if stream := d.streams[id]; stream != nil {
		stream.Close()
	}
	delete(d.streams, id)
	delete(d.sent, id)
}

// Reset drops every terminal and ends typing.
func (d *LiveTerminalsDomain) Reset() {
	for id := range d.streams {
		d.Drop(id)
	}
	d.typingID = ""
}

// Update takes the messages of the terminals' streams and sizes; those of other pages' terminals, and of streams that
// were replaced, change nothing. A size the Daemon refused is told again with the next Fit.
func (d *LiveTerminalsDomain) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case OutputMsg:
		if d.Follows(msg.Stream) {
			return msg.Stream.Show(msg)
		}
	case OutputEndedMsg:
		if d.Follows(msg.Stream) {
			msg.Stream.End()
		}
	case terminalResizedMsg:
		if msg.terminals == d && msg.failed && d.sent[msg.id] == msg.size {
			delete(d.sent, msg.id)
		}
	}
	return nil
}

// Follows is true for the stream a terminal has now, false for a replaced one and for another page's.
func (d *LiveTerminalsDomain) Follows(stream *OutputStream) bool {
	return d.streams[stream.ID()] == stream
}

// ReportInputFailure says that input did not reach one of the terminals, by the name the page gives it, and waits for
// the next failure; nil for a screen that is not one of them.
func (d *LiveTerminalsDomain) ReportInputFailure(msg InputFailedMsg, nameOf func(id string) string) tea.Cmd {
	for id, stream := range d.streams {
		if stream.Screen() == msg.Screen {
			return tea.Batch(page.StatusCmd(msg.Text(nameOf(id)), page.LevelError), msg.Screen.NextInputFailure())
		}
	}
	return nil
}

// Screen is a terminal's screen; false while it has none.
func (d *LiveTerminalsDomain) Screen(id string) (*TerminalScreenDomain, bool) {
	stream := d.streams[id]
	if stream == nil {
		return nil, false
	}
	return stream.Screen(), true
}

// Pane is a terminal's screen as the mouse sees it; false while it has none. Only a running one gets input.
func (d *LiveTerminalsDomain) Pane(terminal LiveTerminalVo) (MousePaneVo, bool) {
	stream := d.streams[terminal.ID]
	if stream == nil {
		return MousePaneVo{}, false
	}
	pane := MousePaneVo{ID: terminal.ID, Text: stream.Screen(), Screen: stream.Screen(), Area: terminal.Area}
	if terminal.State == LiveRunning {
		pane.Send = d.senderTo(terminal.ID)
	}
	return pane, true
}

// BeginTyping sends every key and paste to a terminal, whose screen shows its live output again. A terminal without a
// screen gets them once it is started.
func (d *LiveTerminalsDomain) BeginTyping(id string) {
	d.EndTyping()
	if stream := d.streams[id]; stream != nil {
		stream.Screen().ScrollToBottom()
		stream.Screen().SetSink(d.senderTo(id))
	}
	d.typingID = id
}

// EndTyping sends keys to no terminal.
func (d *LiveTerminalsDomain) EndTyping() {
	if stream := d.streams[d.typingID]; stream != nil {
		stream.Screen().SetSink(nil)
	}
	d.typingID = ""
}

// TypingID is the terminal typed into, empty for none.
func (d *LiveTerminalsDomain) TypingID() string { return d.typingID }

// SendKey types a key into the terminal typed into.
func (d *LiveTerminalsDomain) SendKey(key tea.KeyPressMsg) {
	if stream := d.streams[d.typingID]; stream != nil {
		stream.Screen().SendKey(key)
	}
}

// Paste pastes text into the terminal typed into.
func (d *LiveTerminalsDomain) Paste(text string) {
	if stream := d.streams[d.typingID]; stream != nil {
		stream.Screen().Paste(text)
	}
}

// TextCursor is the cursor of the terminal typed into, on the page that draws its screen in the area; false when there
// is no cell to put it on.
func (d *LiveTerminalsDomain) TextCursor(area canvas.RectVo) (canvas.TextCursorVo, bool) {
	stream := d.streams[d.typingID]
	if stream == nil {
		return canvas.TextCursorVo{}, false
	}
	cursor, active := stream.Screen().Cursor()
	cursor.Position.Column += area.X
	cursor.Position.Row += area.Y
	return cursor, active
}

// senderTo sends input to a terminal and says when it did not arrive in time.
func (d *LiveTerminalsDomain) senderTo(id string) func([]byte) error {
	link := d.link
	return func(data []byte) error {
		ctx, cancel := context.WithTimeout(context.Background(), sendInputTimeout)
		defer cancel()
		return link.Send(ctx, id, data)
	}
}
