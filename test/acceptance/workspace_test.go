//go:build acceptance

package acceptance

// Acceptance tests of the workspace window (.sdd/2026-12-09-workspace-pages/PRD.md, US-01 .. US-11). US-12 (leaving
// `cajex attach`) lives in attach_test.go.
//
// The window is driven through its public entry point only: tui.New(tui.Config{...}) run by a tea.Program whose input
// is a raw byte pipe (so the leave keys can be sent in every keyboard encoding) and whose output feeds a terminal
// emulator, so assertions see the CURRENT screen of a 160 × 46 terminal. The Daemon is real (built binary, in-memory
// SQLite), agents are fake programs (shell scripts on PATH, never the real `claude`), and what an agent "sees"
// (terminal size, received keys) is read back from its own output through the Daemon's StreamOutput.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/cvt"
	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/tui"
)

const (
	wsShowsWithin = 5 * time.Second
	wsWidth       = 160
	wsHeight      = 46

	// colour tokens of the approved look (docs: amber focus / attention, rose errors, muted text)
	wsAmber = "#f59e0b"
	wsRose  = "#f43f5e"
	wsMuted = "#64748b"
)

// ---- fake agents ------------------------------------------------------------------------------

// wsAgentBehavior is what every fake Claude Code does after recording its start (see fakeClaudeScript): print "ready",
// report its terminal size as "SIZE <rows> <columns>" at start and whenever it changes, and echo every line it reads
// as "got:<line>".
const wsAgentBehavior = `exec 3<&0
( prev=""; while :; do cur=$(stty size <&3); if [ "$cur" != "$prev" ]; then echo "SIZE $cur"; prev="$cur"; fi; sleep 0.1; done ) &
echo ready
while read -r line; do
  case "$line" in
    size) echo "SIZE $(stty size <&3)";;
    *) echo "got:$line";;
  esac
done
`

var wsClaudeScript = strings.Replace(guardClaudeScript, "exec sleep 300\n", wsAgentBehavior, 1)

const (
	// wsEchoScript answers every line it reads with "got:<line>".
	wsEchoScript = `echo ready; while read -r l; do echo "got:$l"; done`
	// wsRawScript switches the terminal into its enhanced keyboard mode (kitty keyboard protocol, xterm
	// modifyOtherKeys), reads every byte it receives and prints it as "BYTE <hex>".
	wsRawScript = `printf '\033[>1u\033[>4;2m'; stty -icanon -echo min 1 time 0; echo rawready; while :; do b=$(dd bs=1 count=1 2>/dev/null | od -An -tx1); echo BYTE $b; done`
	// wsHoldScript just runs.
	wsHoldScript = `sleep 300`
)

// wsEndsOnInput prints "all done", then ends with the given code once it reads a line.
func wsEndsOnInput(code int) string {
	return fmt.Sprintf(`echo "all done"; read l; exit %d`, code)
}

var wsSizePattern = regexp.MustCompile(`SIZE (\d+) (\d+)`)

// wsLastSize is the last terminal size ("SIZE <rows> <columns>") the agent reported in its output.
func wsLastSize(output string) (rows, columns int, ok bool) {
	found := wsSizePattern.FindAllStringSubmatch(output, -1)
	if len(found) == 0 {
		return 0, 0, false
	}
	last := found[len(found)-1]
	_, _ = fmt.Sscanf(last[1], "%d", &rows)
	_, _ = fmt.Sscanf(last[2], "%d", &columns)
	return rows, columns, true
}

// waitAgentSize waits until the agent's terminal is columns × rows (the last size it reported).
func waitAgentSize(t *testing.T, watcher *agentWatcher, columns, rows int) {
	t.Helper()
	pollUntil(t, wsShowsWithin, fmt.Sprintf("the agent's terminal to be %d columns × %d rows", columns, rows), func() bool {
		gotRows, gotColumns, ok := wsLastSize(watcher.output())
		return ok && gotRows == rows && gotColumns == columns
	})
}

// ---- rig --------------------------------------------------------------------------------------

// newWsRig starts a Daemon whose PATH holds the fake `claude` of wsAgentBehavior.
func newWsRig(t *testing.T, flags ...string) *guardRig {
	t.Helper()
	config := newGuardConfig(flags...)
	config.binDir = NewTempHome(t)
	require.NoError(t, os.WriteFile(filepath.Join(config.binDir, "claude"), []byte(wsClaudeScript), 0o755))
	config.dump = NewTempHome(t)
	config.home = NewTempHome(t)
	return config.start(t)
}

// shAgent starts a root agent running a shell script in the project's folder.
func (g *guardRig) shAgent(t *testing.T, project, name, script string) *agentv1.Agent {
	t.Helper()
	req := shRequest(g.repos[project], g.ids[project], script)
	req.Name = name
	return g.rig.start(t, req)
}

// sub spawns a Sub-agent of caller (its own worktree, branch cajex/<name>).
func (g *guardRig) sub(t *testing.T, caller agentHandle, name string) agentHandle {
	t.Helper()
	handle, _ := g.spawn(t, caller, name, "coder", "work", "")
	return handle
}

// otherRoot starts a second root agent of the project, in the project's folder too. Fake agents record their start
// under the folder's name, so the earlier record is cleared first to wait for this agent's own.
func (g *guardRig) otherRoot(t *testing.T, project, name string) agentHandle {
	t.Helper()
	dir := g.repos[project]
	require.NoError(t, os.Remove(filepath.Join(g.dumpDirOf(dir), "ready")))
	return g.startRootIn(t, project, name, dir)
}

// writeProgram writes an executable program printing "ready" and returns its path.
func writeProgram(t *testing.T) string {
	t.Helper()
	path := filepath.Join(NewTempHome(t), "printer")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\necho ready\nexec sleep 300\n"), 0o755))
	return path
}

// ---- window: what the Developer sees and presses -----------------------------------------------

type rect struct{ X, Y, W, H int }

type window struct {
	t      *testing.T
	prog   *tea.Program
	input  *io.PipeWriter
	done   chan struct{}
	mu     sync.Mutex
	em     *cvt.Emulator
	width  int
	height int
}

type windowOutput struct{ w *window }

func (o windowOutput) Write(p []byte) (int, error) {
	o.w.mu.Lock()
	defer o.w.mu.Unlock()
	return o.w.em.Write(p)
}

func openWindow(t *testing.T, handle *Daemon) *window {
	t.Helper()
	return openWindowSized(t, handle, wsWidth, wsHeight)
}

// openWindowSized opens the workspace window of the Daemon behind handle in a terminal of the given size.
func openWindowSized(t *testing.T, handle *Daemon, width, height int) *window {
	t.Helper()
	model := tui.New(tui.Config{
		HTTPClient:      handle.HTTPClient,
		BaseURL:         handle.BaseURL,
		SocketPath:      handle.SocketPath,
		RefreshInterval: 200 * time.Millisecond,
		RetryInterval:   200 * time.Millisecond,
		CountsInterval:  300 * time.Millisecond,
	})
	reader, writer := io.Pipe()
	w := &window{t: t, input: writer, done: make(chan struct{}), em: cvt.NewEmulator(width, height), width: width, height: height}
	// the renderer emits bare LF and expects line-feed/newline mode
	_, _ = w.em.Write([]byte("\x1b[20h"))
	// drain the emulator's replies (device attributes etc.), otherwise Write blocks
	go func() { _, _ = io.Copy(io.Discard, w.em) }()
	w.prog = tea.NewProgram(model,
		tea.WithInput(reader),
		tea.WithOutput(windowOutput{w}),
		tea.WithWindowSize(width, height),
		tea.WithoutSignals(),
		tea.WithColorProfile(colorprofile.TrueColor),
		// The emulator is an xterm, so the program is told so, as a real terminal would; otherwise the renderer picks
		// its output from whatever TERM the test run happens to have (none on a CI runner).
		tea.WithEnvironment(append(os.Environ(), "TERM=xterm-256color")),
	)
	go func() {
		_, _ = w.prog.Run()
		close(w.done)
	}()
	t.Cleanup(func() {
		w.prog.Quit()
		select {
		case <-w.done:
		case <-time.After(10 * time.Second):
			w.prog.Kill()
			select {
			case <-w.done:
			case <-time.After(5 * time.Second):
			}
		}
		_ = writer.Close()
		_ = reader.Close()
		_ = w.em.Close()
	})
	return w
}

func (w *window) closed() bool {
	select {
	case <-w.done:
		return true
	default:
		return false
	}
}

// raw writes bytes on the window's terminal input, exactly as a terminal would send them.
func (w *window) raw(bytes string) {
	w.t.Helper()
	if w.closed() {
		w.t.Fatalf("the window has already ended")
	}
	result := make(chan error, 1)
	go func() {
		_, err := w.input.Write([]byte(bytes))
		result <- err
	}()
	select {
	case err := <-result:
		if err != nil {
			w.t.Fatalf("the window could not take its input: %v", err)
		}
	case <-time.After(5 * time.Second):
		w.t.Fatalf("the window did not read its input")
	}
}

func (w *window) typeText(text string) { w.raw(text) }
func (w *window) enter()               { w.raw("\r") }
func (w *window) tab()                 { w.raw("\t") }
func (w *window) escape()              { w.prog.Send(tea.KeyPressMsg{Code: tea.KeyEscape}) }
func (w *window) alt(digit int)        { w.raw(fmt.Sprintf("\x1b%d", digit)) }
func (w *window) ctrlK()               { w.raw("\x0b") }
func (w *window) ctrlP()               { w.raw("\x10") }
func (w *window) right()               { w.raw("\x1b[C") }
func (w *window) down()                { w.raw("\x1b[B") }

// eraseField clears a focused text field by backspacing more times than it can hold.
func (w *window) eraseField(times int) {
	for i := 0; i < times; i++ {
		w.raw("\x7f")
	}
}

// resize changes the size of the Developer's terminal.
func (w *window) resize(width, height int) {
	w.mu.Lock()
	w.em.Resize(width, height)
	w.width, w.height = width, height
	w.mu.Unlock()
	w.prog.Send(tea.WindowSizeMsg{Width: width, Height: height})
}

// cells is the screen as one string per column of each row.
func (w *window) cells() [][]string {
	w.mu.Lock()
	defer w.mu.Unlock()
	rows := make([][]string, w.height)
	for y := range rows {
		row := make([]string, w.width)
		for x := range row {
			cell := w.em.CellAt(x, y)
			if cell == nil || cell.Content == "" {
				row[x] = " "
				continue
			}
			row[x] = cell.Content
		}
		rows[y] = row
	}
	return rows
}

func (w *window) lines() []string {
	rows := w.cells()
	lines := make([]string, len(rows))
	for y, row := range rows {
		lines[y] = strings.TrimRight(strings.Join(row, ""), " ")
	}
	return lines
}

func (w *window) text() string { return strings.Join(w.lines(), "\n") }

func normalise(line string) string { return strings.Join(strings.Fields(line), " ") }

// top is the top bar (first line), whitespace collapsed.
func (w *window) top() string { return normalise(w.lines()[0]) }

// bottom is the bottom line (last line), whitespace collapsed.
func (w *window) bottom() string {
	lines := w.lines()
	return normalise(lines[len(lines)-1])
}

// strip is the line above the bottom line, whitespace collapsed.
func (w *window) strip() string {
	lines := w.lines()
	return normalise(lines[len(lines)-2])
}

// pageText is everything between the top bar and the bottom line.
func (w *window) pageText() string {
	lines := w.lines()
	return strings.Join(lines[1:len(lines)-1], "\n")
}

func (w *window) waitCond(timeout time.Duration, what string, cond func() bool) {
	w.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if w.closed() {
			w.t.Fatalf("the window ended while waiting for %s\n--- screen ---\n%s\n--------------", what, w.text())
		}
		if time.Now().After(deadline) {
			w.t.Fatalf("timed out after %s waiting for %s\n--- screen ---\n%s\n--------------", timeout, what, w.text())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (w *window) waitFor(what string, cond func() bool) {
	w.t.Helper()
	w.waitCond(wsShowsWithin, what, cond)
}

func (w *window) waitShows(text string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("the screen to show %q", text), func() bool { return strings.Contains(w.text(), text) })
}

func (w *window) waitGone(text string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("the screen to stop showing %q", text), func() bool { return !strings.Contains(w.text(), text) })
}

func (w *window) waitMatch(pattern string) []string {
	w.t.Helper()
	re := regexp.MustCompile(pattern)
	var found []string
	w.waitFor(fmt.Sprintf("the screen to match /%s/", pattern), func() bool {
		found = re.FindStringSubmatch(w.text())
		return found != nil
	})
	return found
}

func hasAll(line string, parts ...string) bool {
	for _, part := range parts {
		if !strings.Contains(line, part) {
			return false
		}
	}
	return true
}

func (w *window) waitTop(parts ...string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("the top bar to show %q", parts), func() bool { return hasAll(w.top(), parts...) })
}

func (w *window) waitTopGone(part string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("the top bar to stop showing %q", part), func() bool { return !strings.Contains(w.top(), part) })
}

func (w *window) waitBottom(parts ...string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("the bottom line to show %q", parts), func() bool { return hasAll(w.bottom(), parts...) })
}

// ---- window: colours ---------------------------------------------------------------------------

func hexOf(c interface {
	RGBA() (r, g, b, a uint32)
}) string {
	if c == nil {
		return ""
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// colourAt is the foreground and background colour of the cell at column x, row y ("" = terminal default).
func (w *window) colourAt(x, y int) (foreground, background string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	cell := w.em.CellAt(x, y)
	if cell == nil {
		return "", ""
	}
	return hexOf(cell.Style.Fg), hexOf(cell.Style.Bg)
}

// colourOf is the colour of the first character of text, searched in row y.
func (w *window) colourOf(y int, text string) (foreground, background string, found bool) {
	line := w.lines()[y]
	index := strings.Index(line, text)
	if index < 0 {
		return "", "", false
	}
	foreground, background = w.colourAt(utf8.RuneCountInString(line[:index]), y)
	return foreground, background, true
}

// ---- window: tiles ------------------------------------------------------------------------------

func tileTitleRe(name string) *regexp.Regexp {
	return regexp.MustCompile(`┌[─ ]*[●○] ` + regexp.QuoteMeta(name) + `\s+(?:RUN|START|QUEUE|FROZEN|EXIT)`)
}

// tile finds the tile of the agent called name (a box whose title names the agent) and returns its outer rectangle.
func (w *window) tile(name string) (rect, bool) {
	rows := w.cells()
	re := tileTitleRe(name)
	for y := 1; y < len(rows)-1; y++ {
		line := strings.Join(rows[y], "")
		loc := re.FindStringIndex(line)
		if loc == nil {
			continue
		}
		x := utf8.RuneCountInString(line[:loc[0]])
		right := -1
		for column := x + 1; column < len(rows[y]); column++ {
			if rows[y][column] == "┐" {
				right = column
				break
			}
		}
		bottom := -1
		for row := y + 1; row < len(rows)-1; row++ {
			if rows[row][x] == "└" {
				bottom = row
				break
			}
		}
		if right < 0 || bottom < 0 {
			continue
		}
		return rect{X: x, Y: y, W: right - x + 1, H: bottom - y + 1}, true
	}
	return rect{}, false
}

func (w *window) waitTile(name string) rect {
	w.t.Helper()
	var found rect
	w.waitFor(fmt.Sprintf("a tile of %q", name), func() bool {
		var ok bool
		found, ok = w.tile(name)
		return ok
	})
	return found
}

func (w *window) waitNoTile(name string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("no tile of %q", name), func() bool {
		_, ok := w.tile(name)
		return !ok
	})
}

// waitTileRect waits until the tile of name has the rectangle satisfying cond.
func (w *window) waitTileRect(name, what string, cond func(rect) bool) rect {
	w.t.Helper()
	var found rect
	w.waitFor(fmt.Sprintf("the tile of %q to be %s", name, what), func() bool {
		var ok bool
		found, ok = w.tile(name)
		return ok && cond(found)
	})
	return found
}

// tileCount counts the tiles on the page.
func (w *window) tileCount() int {
	rows := w.cells()
	count := 0
	for y := 1; y < len(rows)-1; y++ {
		for _, cell := range rows[y] {
			if cell == "┌" {
				count++
			}
		}
	}
	return count
}

// title is the title row of the tile of name (whitespace collapsed); "" if there is no such tile.
func (w *window) title(name string) string {
	area, ok := w.tile(name)
	if !ok {
		return ""
	}
	row := w.cells()[area.Y]
	return normalise(strings.Join(row[area.X:area.X+area.W], ""))
}

func (w *window) waitTitle(name string, parts ...string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("the title of %q to show %q", name, parts), func() bool { return hasAll(w.title(name), parts...) })
}

func (w *window) typing(name string) bool {
	return strings.Contains(w.title(name), "TYPING")
}

// focused reports whether the tile of name has focus (amber border).
func (w *window) focused(name string) bool {
	area, ok := w.tile(name)
	if !ok {
		return false
	}
	foreground, _ := w.colourAt(area.X, area.Y)
	return foreground == wsAmber
}

func (w *window) waitFocus(name string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("the tile of %q to have focus", name), func() bool { return w.focused(name) })
}

// ---- US-01 -------------------------------------------------------------------------------------

func TestWorkspace_US01_Frame(t *testing.T) {
	t.Run("The window opens on the Agents page", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.startRoot(t, "alpha", "r")

		w := openWindow(t, g.daemon)

		w.waitTop("cajex", "alpha ▾", "1 Agents", "2 Terminals", "3 Review")
		w.waitTop("● daemon · 1 live")
		_, highlighted, _ := w.colourOf(0, "1 Agents")
		_, other, _ := w.colourOf(0, "2 Terminals")
		assert.Equal(t, wsAmber, highlighted, "1 Agents should be highlighted")
		assert.NotEqual(t, wsAmber, other, "2 Terminals should not be highlighted")
		w.waitTile("r")
	})

	t.Run("alt+2 shows the Terminals page and alt+3 a page that is not available yet", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.startRoot(t, "alpha", "r")
		w := openWindow(t, g.daemon)
		w.waitTile("r")

		w.alt(2)

		w.waitShows("No terminals")
		w.waitShows("ctrl+t opens one")
		w.waitFor("2 Terminals to be highlighted", func() bool {
			_, background, _ := w.colourOf(0, "2 Terminals")
			return background == wsAmber
		})

		w.alt(3)

		w.waitShows("No worktrees in alpha yet.") // the Review page (review-page feature) replaced the placeholder
		w.waitFor("3 Review to be highlighted", func() bool {
			_, background, _ := w.colourOf(0, "3 Review")
			return background == wsAmber
		})

		w.alt(1)

		w.waitTile("r")
		w.waitGone("is not available yet")
	})

	t.Run("The running count counts only the current project's live agents", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.shAgent(t, "alpha", "a1", wsHoldScript)
		g.shAgent(t, "alpha", "a2", wsHoldScript)
		ending := g.shAgent(t, "alpha", "a3", wsEndsOnInput(0))
		w := openWindow(t, g.daemon)
		w.waitTop("alpha ▾", "3 live")

		require.NoError(t, g.rig.sendInput(ending.AgentId, "go\n"))

		g.rig.waitExited(t, ending.AgentId)
		w.waitTop("2 live")
	})
}

// ---- US-02 -------------------------------------------------------------------------------------

func TestWorkspace_US02_KeysActOnFocus(t *testing.T) {
	t.Run("A key that belongs elsewhere does nothing on the Agents page", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.startRoot(t, "alpha", "r")
		w := openWindow(t, g.daemon)
		w.waitTile("r")
		w.waitFocus("r")
		topBefore, bottomBefore := w.top(), w.bottom()

		w.typeText("a")
		time.Sleep(500 * time.Millisecond)

		assert.NotContains(t, w.text(), "Folder", "no add-project form should open")
		assert.Equal(t, topBefore, w.top())
		assert.Equal(t, bottomBefore, w.bottom())
		assert.True(t, w.focused("r"))
		assert.False(t, w.typing("r"))
	})

	t.Run("Adding a project is offered from the command palette", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		w := openWindow(t, g.daemon)
		w.waitTop("alpha ▾")

		w.ctrlK()
		w.waitShows("Add project")
		w.typeText("Add project")
		w.enter()

		w.waitShows("Folder")
		w.waitShows("Name")
	})

	t.Run("While typing, the window's keys go to the agent", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		x := g.shAgent(t, "alpha", "x", wsRawScript)
		watcher := g.rig.watch(t, x.AgentId)
		w := openWindow(t, g.daemon)
		w.waitTile("x")
		watcher.waitFor(t, "rawready")
		w.enter()
		w.waitFor("x to be typed into", func() bool { return w.typing("x") })

		w.typeText("q")
		w.typeText("a")

		watcher.waitFor(t, "BYTE 71")
		watcher.waitFor(t, "BYTE 61")
		assert.False(t, w.closed(), "the window should still be open")
		assert.NotContains(t, w.text(), "Folder", "no form should open")
		assert.True(t, w.typing("x"))
	})

	t.Run("Page keys still work while typing", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		x := g.shAgent(t, "alpha", "x", wsRawScript)
		watcher := g.rig.watch(t, x.AgentId)
		w := openWindow(t, g.daemon)
		w.waitTile("x")
		watcher.waitFor(t, "rawready")
		w.enter()
		w.waitFor("x to be typed into", func() bool { return w.typing("x") })

		w.alt(2)

		w.waitShows("No terminals")
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, g.get(t, x.AgentId).Status)
	})

	t.Run("The full key list of the current page", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.startRoot(t, "alpha", "r")
		w := openWindow(t, g.daemon)
		w.waitTile("r")
		w.waitFocus("r")

		w.typeText("?")

		for _, key := range []string{
			"enter", "type", "z", "zoom", "x", "stop", "s", "start", "d", "review changes",
			"f", "freeze project", "F", "freeze all", "v", "messages", "move",
			"ctrl+k", "ctrl+p", "alt+1-3",
		} {
			w.waitShows(key)
		}
	})

	t.Run("The bottom line follows the focus", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.startRoot(t, "alpha", "r")
		w := openWindow(t, g.daemon)
		w.waitTile("r")
		w.waitFocus("r")
		w.waitBottom("enter type · z zoom · d review changes · x stop · ←↑↓→ move · ctrl+p projects · ctrl+k commands · alt+1-3 pages")

		w.ctrlP()

		w.waitBottom("enter choose", "esc close")
		bottom := w.bottom()
		assert.NotContains(t, bottom, "z zoom")
		assert.NotContains(t, bottom, "x stop")
		assert.NotContains(t, bottom, "d review changes")
		assert.NotContains(t, bottom, "enter type")
	})
}

// ---- US-03 -------------------------------------------------------------------------------------

func TestWorkspace_US03_CurrentProject(t *testing.T) {
	t.Run("Only the current project's agents have tiles", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.project(t, "beta")
		a1 := g.startRoot(t, "alpha", "a1")
		g.sub(t, a1, "a2")
		g.sub(t, a1, "a3")
		g.startRoot(t, "beta", "b1")

		w := openWindow(t, g.daemon)

		w.waitTop("alpha ▾")
		w.waitTile("a1")
		w.waitTile("a2")
		w.waitTile("a3")
		assert.Equal(t, 3, w.tileCount())
		_, found := w.tile("b1")
		assert.False(t, found, "no agent of beta should have a tile")
	})

	t.Run("Switching project from the project switcher", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.project(t, "beta")
		g.startRoot(t, "alpha", "a1")
		g.startRoot(t, "beta", "b1")
		w := openWindow(t, g.daemon)
		w.waitTile("a1")

		w.ctrlP()
		w.waitShows("Projects")
		w.typeText("be")
		w.enter()

		w.waitTop("beta ▾")
		w.waitTile("b1")
		w.waitNoTile("a1")
		assert.Equal(t, 1, w.tileCount())
	})

	t.Run("Choosing a closed project opens it", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		mustRegister(t, g.projects, newNamedRepo(t, "gamma"), nil)
		w := openWindow(t, g.daemon)
		w.waitTop("alpha ▾")

		w.ctrlP()
		w.waitShows("gamma")
		w.typeText("gamma")
		w.enter()

		w.waitTop("gamma ▾")
		pollUntil(t, wsShowsWithin, "gamma to be open", func() bool { return getProject(t, g.projects, "gamma").Open })
	})

	t.Run("A project without agents", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.project(t, "beta")
		g.startRoot(t, "alpha", "a1")
		w := openWindow(t, g.daemon)
		w.waitTile("a1")

		w.ctrlP()
		w.waitShows("Projects")
		w.typeText("beta")
		w.enter()

		w.waitTop("beta ▾")
		w.waitShows("No agents")
		w.waitShows("press s to start one")
	})

	t.Run("Adding a project from the project switcher", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		w := openWindow(t, g.daemon)
		w.waitTop("alpha ▾")

		w.ctrlP()
		w.waitShows("Add project")
		w.down() // alpha is the first row, "+ Add project" the last one
		w.enter()

		w.waitShows("Folder")
		w.waitShows("Name")
	})
}

// ---- US-04 -------------------------------------------------------------------------------------

func TestWorkspace_US04_TileLayout(t *testing.T) {
	t.Run("A single root agent fills the page", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.startRoot(t, "alpha", "r")
		w := openWindow(t, g.daemon)

		area := w.waitTileRect("r", "the whole page", func(a rect) bool { return a == rect{X: 0, Y: 1, W: wsWidth, H: wsHeight - 2} })

		assert.Contains(t, w.title("r"), "root")
		assert.Equal(t, 1, w.tileCount())
		assert.Equal(t, wsWidth, area.W)
	})

	t.Run("A root agent and the two agents it started", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		g.sub(t, r, "a")
		g.sub(t, r, "b")
		w := openWindow(t, g.daemon)

		left := w.waitTileRect("r", "the left half", func(a rect) bool { return a.X == 0 && a.W == wsWidth/2 && a.H == wsHeight-2 })
		a := w.waitTile("a")
		b := w.waitTile("b")

		assert.Equal(t, 1, left.Y)
		assert.Equal(t, wsWidth/2+1, a.X, "a is in the right half, after the blank column")
		assert.Equal(t, wsWidth/2+1, b.X, "b is in the right half, after the blank column")
		assert.Less(t, a.Y, b.Y, "a is above b")
	})

	t.Run("A newly started agent appears by itself", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		g.sub(t, r, "a")
		w := openWindow(t, g.daemon)
		w.waitTile("r")
		w.waitTile("a")

		g.sub(t, r, "c")

		c := w.waitTile("c")
		a := w.waitTileRect("a", "in the right half", func(a rect) bool { return a.X >= wsWidth/2 })
		assert.Equal(t, a.X, c.X, "a and c share the right half")
		assert.Less(t, a.Y, c.Y, "a is above c")
	})

	t.Run("Agents that do not fit wait in the strip", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		for _, name := range []string{"a1", "a2", "a3", "a4"} {
			g.sub(t, r, name)
		}
		w := openWindow(t, g.daemon)

		for _, name := range []string{"a1", "a2", "a3"} {
			area := w.waitTileRect(name, "stacked in the right half, at least 12 rows tall", func(a rect) bool {
				return a.X >= wsWidth/2 && a.H >= 12
			})
			assert.GreaterOrEqual(t, area.H, 12, name)
		}
		w.waitFor("the strip to show the a4 card", func() bool {
			return regexp.MustCompile(`\+1 more.*a4 (?:RUN|START)`).MatchString(w.strip())
		})
		_, found := w.tile("a4")
		assert.False(t, found, "a4 waits in the strip")
	})

	t.Run("A wide right half uses two columns", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		for _, name := range []string{"a1", "a2", "a3", "a4"} {
			g.sub(t, r, name)
		}
		w := openWindowSized(t, g.daemon, 260, wsHeight)

		columns := map[int]bool{}
		for _, name := range []string{"a1", "a2", "a3", "a4"} {
			area := w.waitTileRect(name, "in the right half", func(a rect) bool { return a.X > 130 })
			columns[area.X] = true
		}

		assert.Len(t, columns, 2, "the 4 agents are shown in two columns")
		assert.NotContains(t, w.strip(), "more", "the strip is not shown")
	})

	t.Run("Two root agents form two groups side by side", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		r1 := g.startRoot(t, "alpha", "r1")
		r2 := g.otherRoot(t, "alpha", "r2")
		g.sub(t, r1, "a")
		g.sub(t, r2, "b")
		w := openWindow(t, g.daemon)

		left := w.waitTile("r1")
		right := w.waitTile("r2")
		a := w.waitTile("a")
		b := w.waitTile("b")

		assert.Equal(t, 0, left.X, "r1 is in the left group")
		assert.Equal(t, wsWidth/2+1, right.X, "r2 is in the right group, after the blank column")
		assert.Equal(t, left.X, a.X, "a is below r1")
		assert.Greater(t, a.Y, left.Y)
		assert.Equal(t, right.X, b.X, "b is below r2")
		assert.Greater(t, b.Y, right.Y)
		assert.Contains(t, w.title("r1"), "root")
		assert.Contains(t, w.title("r2"), "root")
	})

	t.Run("Swapping an agent in from the strip", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		for _, name := range []string{"a1", "a2", "a3", "a4"} {
			g.sub(t, r, name)
		}
		w := openWindow(t, g.daemon)
		w.waitTile("a3")
		w.waitFocus("r")
		w.right() // the focus moves to the agent next to r: a1
		w.waitFocus("a1")
		a1, _ := w.tile("a1")

		w.tab()
		w.waitFor("the a4 card to be highlighted", func() bool {
			foreground, background, found := w.colourOf(wsHeight-2, "a4")
			return found && (foreground == wsAmber || background == wsAmber)
		})
		w.enter()

		w.waitTileRect("a4", "where a1 was", func(a rect) bool { return a == a1 })
		w.waitFocus("a4")
		w.waitFor("the strip to show a card for a1 instead of a4", func() bool {
			strip := w.strip()
			return strings.Contains(strip, "a1") && !strings.Contains(strip, "a4")
		})
	})
}

// ---- US-05 -------------------------------------------------------------------------------------

func TestWorkspace_US05_Zoom(t *testing.T) {
	zoomed := func(t *testing.T) (*guardRig, *window) {
		t.Helper()
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		g.sub(t, r, "a")
		g.sub(t, r, "b")
		w := openWindow(t, g.daemon)
		w.waitTile("b")
		w.waitFocus("r")
		w.right() // the focus moves to the agent next to r: a
		w.waitFocus("a")
		return g, w
	}

	t.Run("Zooming the focused tile", func(t *testing.T) {
		_, w := zoomed(t)

		w.typeText("z")

		w.waitTileRect("a", "the whole page", func(a rect) bool { return a == rect{X: 0, Y: 1, W: wsWidth, H: wsHeight - 2} })
		assert.Equal(t, 1, w.tileCount(), "no other tile is shown")
		w.waitShows("ZOOMED · 2 more agents · z to restore")
	})

	t.Run("Restoring the layout", func(t *testing.T) {
		_, w := zoomed(t)
		w.typeText("z")
		w.waitShows("ZOOMED · 2 more agents · z to restore")

		w.typeText("z")

		w.waitFor("the 3 tiles to show again", func() bool { return w.tileCount() == 3 })
		w.waitFocus("a")
		w.waitGone("ZOOMED")
	})
}

// ---- US-06 -------------------------------------------------------------------------------------

func TestWorkspace_US06_Typing(t *testing.T) {
	typingInto := func(t *testing.T, script string) (*guardRig, *window, *agentv1.Agent, *agentWatcher) {
		t.Helper()
		g := newWsRig(t)
		g.project(t, "alpha")
		x := g.shAgent(t, "alpha", "x", script)
		watcher := g.rig.watch(t, x.AgentId)
		w := openWindow(t, g.daemon)
		w.waitTile("x")
		w.waitFocus("x")
		return g, w, x, watcher
	}

	t.Run("Starting to type into an agent", func(t *testing.T) {
		_, w, _, watcher := typingInto(t, wsEchoScript)
		watcher.waitFor(t, "ready")

		w.enter()

		w.waitTitle("x", "TYPING · ctrl+g to leave")
		w.waitBottom("Every key goes to x. ctrl+g back to Cajex")

		w.typeText("hello")
		w.enter()

		watcher.waitFor(t, "got:hello")
		w.waitShows("got:hello")
	})

	t.Run("Leaving with ctrl+g", func(t *testing.T) {
		g, w, x, watcher := typingInto(t, wsEchoScript)
		watcher.waitFor(t, "ready")
		w.enter()
		w.waitTitle("x", "TYPING")

		w.raw("\x07")

		w.waitFor("x to no longer show TYPING", func() bool { return w.title("x") != "" && !w.typing("x") })
		w.waitBottom("enter type")
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, g.get(t, x.AgentId).Status)
	})

	encodings := []struct {
		key, encoding, bytes string
	}{
		{"ctrl+g", "the plain control character", "\x07"},
		{"ctrl+g", "the kitty keyboard protocol form", "\x1b[103;5u"},
		{"ctrl+g", "the xterm modifyOtherKeys form", "\x1b[27;5;103~"},
		{"ctrl+]", "the plain control character", "\x1d"},
		{"ctrl+]", "the kitty keyboard protocol form", "\x1b[93;5u"},
		{"ctrl+]", "the xterm modifyOtherKeys form", "\x1b[27;5;93~"},
	}
	for _, tc := range encodings {
		t.Run(fmt.Sprintf("Leaving works in every keyboard encoding: %s as %s", tc.key, tc.encoding), func(t *testing.T) {
			g, w, x, watcher := typingInto(t, wsRawScript)
			watcher.waitFor(t, "rawready")
			w.enter()
			w.waitTitle("x", "TYPING")
			w.typeText("z")
			watcher.waitFor(t, "BYTE 7a") // the agent does read what is typed

			w.raw(tc.bytes)

			w.waitFor("the window to be back to navigating", func() bool { return w.title("x") != "" && !w.typing("x") })
			w.waitBottom("enter type")
			time.Sleep(500 * time.Millisecond)
			assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, g.get(t, x.AgentId).Status)
			received := watcher.output()
			for _, leaked := range []string{"BYTE 07", "BYTE 1d", "BYTE 1b"} {
				assert.NotContains(t, received, leaked, "the agent should not receive the leave key")
			}
		})
	}

	t.Run("The agent ends while the Developer is typing", func(t *testing.T) {
		g, w, x, watcher := typingInto(t, wsEchoScript)
		watcher.waitFor(t, "ready")
		w.enter()
		w.waitTitle("x", "TYPING")

		_, err := g.rig.stop(x.AgentId)
		require.NoError(t, err)

		w.waitBottom("x ended")
		w.waitFor("the window to be back to navigating", func() bool { return w.title("x") != "" && !w.typing("x") })
	})

	t.Run("Typing into an agent that has ended is refused", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		u := g.shAgent(t, "alpha", "u", wsEndsOnInput(0))
		w := openWindow(t, g.daemon)
		w.waitTile("u")
		w.waitFocus("u")
		require.NoError(t, g.rig.sendInput(u.AgentId, "go\n"))
		g.rig.waitExited(t, u.AgentId)
		w.waitTitle("u", "EXIT")

		w.enter()

		w.waitBottom("u has ended")
		assert.False(t, w.typing("u"))
	})
}

// ---- US-07 -------------------------------------------------------------------------------------

func TestWorkspace_US07_AgentSize(t *testing.T) {
	t.Run("A single agent gets the whole page's size", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		watcher := g.rig.watch(t, r.ID)
		openWindow(t, g.daemon)

		waitAgentSize(t, watcher, 158, 42)
	})

	t.Run("Agents side by side get half the width", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		a := g.sub(t, r, "a")
		rWatcher := g.rig.watch(t, r.ID)
		aWatcher := g.rig.watch(t, a.ID)
		w := openWindow(t, g.daemon)

		waitAgentSize(t, rWatcher, 78, 42)
		waitAgentSize(t, aWatcher, 77, 42)
		w.waitFor("one blank column between the two tiles", func() bool {
			for _, row := range []int{1, 20, 44} {
				cells := w.cells()[row]
				if cells[79] == " " || cells[80] != " " || cells[81] == " " {
					return false
				}
			}
			return true
		})
	})

	t.Run("A zoomed agent gets the zoomed size and gets its tile size back", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		a := g.sub(t, r, "a")
		g.sub(t, r, "b")
		aWatcher := g.rig.watch(t, a.ID)
		w := openWindow(t, g.daemon)
		waitAgentSize(t, aWatcher, 77, 20)
		w.waitFocus("r")
		w.right() // the focus moves to the agent next to r: a
		w.waitFocus("a")

		w.typeText("z")

		waitAgentSize(t, aWatcher, 158, 42)

		w.typeText("z")

		waitAgentSize(t, aWatcher, 77, 20)
	})

	t.Run("Resizing the window resizes the agents", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		watcher := g.rig.watch(t, r.ID)
		w := openWindow(t, g.daemon)
		waitAgentSize(t, watcher, 158, 42)

		w.resize(120, 40)

		waitAgentSize(t, watcher, 118, 36)
	})
}

// ---- US-08 -------------------------------------------------------------------------------------

func TestWorkspace_US08_FinishedAgents(t *testing.T) {
	t.Run("An agent that ends with code 0 keeps its tile", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		u := g.shAgent(t, "alpha", "u", wsEndsOnInput(0))
		w := openWindow(t, g.daemon)
		w.waitTile("u")
		w.waitShows("all done")

		require.NoError(t, g.rig.sendInput(u.AgentId, "go\n"))

		w.waitTitle("u", "○ u EXIT 0")
		assert.Contains(t, w.text(), "all done")
		foreground, _, found := w.colourOf(titleRowOf(w, "all done"), "all done")
		assert.True(t, found)
		assert.Equal(t, wsMuted, foreground, "the screen of a finished agent is dimmed")
	})

	t.Run("A failing exit code is shown in rose", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		u := g.shAgent(t, "alpha", "u", wsEndsOnInput(1))
		w := openWindow(t, g.daemon)
		w.waitTile("u")

		require.NoError(t, g.rig.sendInput(u.AgentId, "go\n"))

		w.waitTitle("u", "EXIT 1")
		area, _ := w.tile("u")
		foreground, _, found := w.colourOf(area.Y, "EXIT 1")
		assert.True(t, found)
		assert.Equal(t, wsRose, foreground)
	})

	t.Run("Closing a finished tile", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.shAgent(t, "alpha", "r", wsHoldScript)
		u := g.shAgent(t, "alpha", "u", wsEndsOnInput(0))
		w := openWindow(t, g.daemon)
		w.waitTile("r")
		w.waitTile("u")
		require.NoError(t, g.rig.sendInput(u.AgentId, "go\n"))
		w.waitTitle("u", "EXIT 0")
		w.waitFocus("r")
		w.right() // the focus moves to the finished tile next to r
		w.waitFocus("u")

		w.typeText("x")

		w.waitNoTile("u")
		w.waitTileRect("r", "the whole page", func(a rect) bool { return a == rect{X: 0, Y: 1, W: wsWidth, H: wsHeight - 2} })
	})

	t.Run("A closed finished tile stays closed after switching project and back", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.project(t, "beta")
		g.shAgent(t, "alpha", "r", wsHoldScript)
		u := g.shAgent(t, "alpha", "u", wsEndsOnInput(0))
		g.shAgent(t, "beta", "b1", wsHoldScript)
		w := openWindow(t, g.daemon)
		w.waitTile("r")
		w.waitTile("u")
		require.NoError(t, g.rig.sendInput(u.AgentId, "go\n"))
		w.waitTitle("u", "EXIT 0")
		w.waitFocus("r")
		w.right()
		w.waitFocus("u")
		w.typeText("x")
		w.waitNoTile("u")

		w.ctrlP()
		w.waitShows("Projects")
		w.typeText("beta")
		w.enter()
		w.waitTop("beta ▾")
		w.waitTile("b1")
		w.ctrlP()
		w.waitShows("Projects")
		w.typeText("alpha")
		w.enter()

		w.waitTop("alpha ▾")
		w.waitTile("r")
		w.waitNoTile("b1")
		time.Sleep(time.Second) // give a wrongly reopened tile the time to appear
		_, found := w.tile("u")
		assert.False(t, found, "the closed finished tile must not come back")
		assert.Equal(t, 1, w.tileCount())
	})

	t.Run("Stopping a running agent first", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		a := g.shAgent(t, "alpha", "a", wsHoldScript)
		w := openWindow(t, g.daemon)
		w.waitTile("a")
		w.waitFocus("a")

		w.typeText("x")

		g.rig.waitExited(t, a.AgentId)
		w.waitTitle("a", "EXIT")
		_, found := w.tile("a")
		assert.True(t, found, "the tile stays")
	})
}

// titleRowOf is the screen row (page area) whose text contains part.
func titleRowOf(w *window, part string) int {
	for y, line := range w.lines() {
		if strings.Contains(line, part) {
			return y
		}
	}
	return 0
}

// ---- US-09 -------------------------------------------------------------------------------------

func TestWorkspace_US09_TileTitles(t *testing.T) {
	t.Run("An agent working in a worktree", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		worker := g.sub(t, r, "auth-worker")
		var content strings.Builder
		for i := 1; i <= 42; i++ {
			fmt.Fprintf(&content, "line %d\n", i)
		}
		commitFile(t, worker.Directory, "auth.txt", content.String())

		w := openWindow(t, g.daemon)

		w.waitFor("the title of auth-worker to show its branch and counts", func() bool {
			return regexp.MustCompile(`● auth-worker RUN · cajex/auth-worker \+42 −0`).MatchString(w.title("auth-worker"))
		})
	})

	t.Run("The counts include work that is not committed yet", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		worker := g.sub(t, r, "auth-worker")
		commitFile(t, worker.Directory, "auth.txt", "one\ntwo\nthree\n")
		require.NoError(t, os.WriteFile(filepath.Join(worker.Directory, "auth.txt"), []byte("one\nTWO\nthree\nfour\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(worker.Directory, "notes.txt"), []byte("a\nb\n"), 0o600))

		w := openWindow(t, g.daemon)

		// committed: +3; uncommitted on top: two→TWO and four; new file: +2 → against the base: +6 −0
		w.waitFor("the title of auth-worker to count committed, uncommitted and new lines", func() bool {
			return regexp.MustCompile(`● auth-worker RUN · cajex/auth-worker \+6 −0`).MatchString(w.title("auth-worker"))
		})
	})

	t.Run("A root agent working in the project folder", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.startRoot(t, "alpha", "r")

		w := openWindow(t, g.daemon)

		w.waitFor("the title of r to show the folder's branch", func() bool {
			return regexp.MustCompile(`● r RUN · main`).MatchString(w.title("r"))
		})
		title := w.title("r")
		assert.Contains(t, title, "root")
		assert.NotRegexp(t, `[+−]\d`, title, "no line counts")
	})

	t.Run("An agent name with control characters is shown as plain text", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.shAgent(t, "alpha", "r", wsHoldScript)
		req := shRequest(g.repos["alpha"], g.ids["alpha"], wsHoldScript)
		req.Name = "evil\x1b[2Jname"
		started, err := g.rig.tryStart(req)
		if err != nil {
			t.Skipf("the daemon refuses an agent name with control characters (%v), so no such name can reach the window", err)
		}
		g.rig.stopOnCleanup(t, started.AgentId)

		w := openWindow(t, g.daemon)

		w.waitShows("evil")
		w.waitShows("name")
		w.waitTile("r")
		w.waitTop("alpha ▾")
		assert.NotContains(t, w.text(), "\x1b", "no control character is drawn")
		assert.Equal(t, 2, w.tileCount(), "an escape sequence in a name must not clear or disturb the screen")
	})
}

// ---- US-10 -------------------------------------------------------------------------------------

func TestWorkspace_US10_AgentActions(t *testing.T) {
	t.Run("Starting a new root agent", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		program := writeProgram(t)
		w := openWindow(t, g.daemon)
		w.waitShows("No agents")

		w.typeText("s")
		w.waitShows("Folder")
		w.tab()
		w.eraseField(40)
		w.typeText(program)
		w.enter()

		w.waitGone("Program")
		w.waitShows("ready")
		w.waitFor("a tile labelled root", func() bool { return strings.Contains(w.pageText(), "root") && w.tileCount() == 1 })
		agents := g.rig.list(t, g.ids["alpha"])
		require.Len(t, agents, 1)
		g.rig.stopOnCleanup(t, agents[0].AgentId)
	})

	t.Run("Starting an agent in a closed project is refused", func(t *testing.T) {
		g := newWsRig(t)
		mustRegister(t, g.projects, newNamedRepo(t, "gamma"), nil)
		w := openWindow(t, g.daemon)
		w.waitShows("gamma is closed")

		w.typeText("s")

		w.waitBottom("open the project first")
		assert.NotContains(t, w.text(), "Program", "no form opens")
	})

	t.Run("Reviewing an agent's worktree", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		g.sub(t, r, "a")
		w := openWindow(t, g.daemon)
		w.waitTile("a")
		w.waitTitle("a", "cajex/a") // the worktree is known once its branch shows in the title
		w.waitFocus("r")
		w.right() // the focus moves to the agent next to r: a
		w.waitFocus("a")

		w.typeText("d")

		w.waitFor("the Review page to show a's worktree", func() bool { return strings.Contains(normalise(w.lines()[1]), "a ▾") })
		w.waitFor("3 Review to be highlighted", func() bool {
			_, background, _ := w.colourOf(0, "3 Review")
			return background == wsAmber
		})
	})

	mergeAgentWorktree := func(t *testing.T, change func(g *guardRig, worktree string)) *window {
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		a := g.sub(t, r, "a")
		change(g, a.Directory)
		w := openWindow(t, g.daemon)
		w.waitTile("a")
		w.waitTitle("a", "cajex/a")
		w.waitFocus("r")
		w.right()
		w.waitFocus("a")

		w.ctrlK()
		w.typeText("merge")
		w.enter()
		return w
	}

	t.Run("Merging an agent's worktree reports the merged change", func(t *testing.T) {
		w := mergeAgentWorktree(t, func(_ *guardRig, worktree string) { mgCommit(t, worktree, "merged.txt", "work\n") })

		w.waitBottom("merged cajex/a into main as")
		assert.Regexp(t, `merged cajex/a into main as [0-9a-f]{12}`, w.bottom())
	})

	t.Run("A conflicting merge lists the conflicting files", func(t *testing.T) {
		w := mergeAgentWorktree(t, func(g *guardRig, worktree string) {
			mgCommit(t, g.repos["alpha"], "shared.txt", "main version\n")
			mgCommit(t, worktree, "shared.txt", "worktree version\n")
		})

		w.waitBottom("conflict merging cajex/a into main, nothing was merged: shared.txt")
	})

	t.Run("A refused merge shows the Daemon's reason", func(t *testing.T) {
		w := mergeAgentWorktree(t, func(*guardRig, string) {})

		w.waitBottom("cannot merge cajex/a: nothing to merge")
	})

	t.Run("Reviewing an agent without a worktree", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.startRoot(t, "alpha", "r")
		w := openWindow(t, g.daemon)
		w.waitTile("r")
		w.waitFocus("r")

		w.typeText("d")

		w.waitBottom("r has no worktree to review")
		_, found := w.tile("r")
		assert.True(t, found, "the Agents page stays")
		assert.NotContains(t, w.text(), "Review is not available yet")
	})
}

// ---- US-11 -------------------------------------------------------------------------------------

func TestWorkspace_US11_DaemonAndGuardrails(t *testing.T) {
	t.Run("Opening the window without a Daemon", func(t *testing.T) {
		handle := NewDaemonHandle(NewTempHome(t))

		w := openWindow(t, handle)

		w.waitShows("Cannot reach the Cajex daemon")
		w.waitShows(handle.SocketPath)
		w.waitMatch(`start it with:\s+cajex daemon`)
	})

	t.Run("The window recovers when the Daemon starts", func(t *testing.T) {
		home := NewTempHome(t)
		w := openWindow(t, NewDaemonHandle(home))
		w.waitShows("Cannot reach the Cajex daemon")

		StartDaemon(t, WithHome(home))

		w.waitTop("cajex", "1 Agents")
		w.waitGone("Cannot reach the Cajex daemon")
	})

	t.Run("The Daemon stops while the window is in use", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.startRoot(t, "alpha", "r")
		w := openWindow(t, g.daemon)
		w.waitTile("r")

		g.daemon.Stop(t)

		w.waitShows("Cannot reach the Cajex daemon")
	})

	t.Run("Freezing the current project", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		a := g.startRoot(t, "alpha", "a")
		w := openWindow(t, g.daemon)
		w.waitTitle("a", "RUN")

		w.typeText("f")

		g.waitStatus(t, a.ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
		w.waitTop("alpha ▾ ‖ frozen")
		w.waitTitle("a", "FROZEN")

		w.typeText("f")

		g.waitStatus(t, a.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		w.waitTopGone("‖ frozen")
		w.waitTitle("a", "RUN")
		assert.NotContains(t, w.title("a"), "FROZEN")
	})

	t.Run("Freezing all projects", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		g.project(t, "beta")
		a := g.startRoot(t, "alpha", "a")
		b := g.startRoot(t, "beta", "b")
		w := openWindow(t, g.daemon)
		w.waitTile("a")

		w.typeText("F")

		w.waitBottom("✓ froze all projects")
		g.waitStatus(t, a.ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
		g.waitStatus(t, b.ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
	})

	t.Run("Viewing the project's messages", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		a := g.startRoot(t, "alpha", "a")
		b := g.sub(t, a, "b")
		require.NoError(t, g.send(a.Token, b.ID, "use JWT"))
		w := openWindow(t, g.daemon)
		w.waitTile("b")

		w.typeText("v")

		w.waitShows("Messages · alpha · 1")
		w.waitMatch(`a\s+→\s+b`)
		w.waitShows("use JWT")

		w.escape()

		w.waitGone("Messages · alpha")
		w.waitTile("a")
		w.waitTile("b")
	})

	t.Run("A rate-limit warning shows and can be cleared", func(t *testing.T) {
		g := newWsRig(t, "--message-rate", "3")
		g.project(t, "alpha")
		r1 := g.startRoot(t, "alpha", "r1")
		h1 := g.sub(t, r1, "h1")
		g.sendMany(t, r1.Token, h1.ID, 3)
		require.Error(t, g.send(r1.Token, h1.ID, "fourth"))
		require.Error(t, g.send(r1.Token, h1.ID, "fifth"))

		w := openWindow(t, g.daemon)

		w.waitTop("! rate limit hit (2 refused) · c clear")

		w.typeText("c")

		w.waitTopGone("rate limit hit")
		assert.Nil(t, g.listMessages(t, "alpha").Warning)
	})

	t.Run("A queued agent", func(t *testing.T) {
		g := newWsRig(t, "--project-concurrency", "2")
		g.project(t, "alpha")
		roots := g.roots(t, "alpha", 2)
		g.spawnQueued(t, roots[0], "q")

		w := openWindow(t, g.daemon)

		w.waitMatch(`q\s+QUEUE #1`)
	})
}
