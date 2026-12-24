//go:build acceptance

package acceptance

// What the Agent Switcher tests share: the team of the PRD's common ground, its stand-in program, and how the pop-up is
// read from the screen (.sdd/2026-12-24-agent-switcher/ARCH.md, section 7).

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"charm.land/cvt"
	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
)

const (
	// In a window of this size the right half has room for two tiles, so of lead's team only core and api have one.
	switcherWidth  = 160
	switcherHeight = 36

	// switcherPause is longer than the second without a key after which keys work again (PRD, section 4).
	switcherPause = 1500 * time.Millisecond

	keyUp      = "\x1b[A"
	keyAltZero = "\x1b0"
	// macOptionZero is what a Mac terminal types for Option+0.
	macOptionZero = "º"

	// endsByItself, typed to a stand-in, makes its program end with code 3.
	endsByItself = "!"
)

// switcherAgentBehavior shows every byte it receives as "BYTE <hex>" and ends with code 3 on endsByItself.
const switcherAgentBehavior = `stty -icanon -echo min 1 time 0
echo awake
while :; do
  b=$(dd bs=1 count=1 2>/dev/null | od -An -tx1 | tr -d ' ')
  case "$b" in
    "") exit 0 ;;
    21) echo "last words"; exit 3 ;;
  esac
  echo "BYTE $b"
done
`

// switcherProgramDir holds the stand-in Claude Code of these tests, written once.
var switcherProgramDir = sync.OnceValues(func() (string, error) {
	dir := filepath.Join(ScriptDir, "agent-switcher")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	script := strings.Replace(guardClaudeScript, standInFraming, standInFramingThen(switcherAgentBehavior), 1)
	// Linux refuses to start a file that is still open for writing, also in a program another test starts meanwhile.
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	return dir, os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0o700) // #nosec G306 -- a program the tests run
})

// zeroKeyLabel is how the window names the key of the Agent Switcher on this machine.
func zeroKeyLabel() string {
	if runtime.GOOS == "darwin" {
		return "opt+0"
	}
	return "alt+0"
}

// ---- the team --------------------------------------------------------------------------------------

func switcherConfig(t *testing.T) *guardConfig {
	t.Helper()
	dir, err := switcherProgramDir()
	require.NoError(t, err)
	config := newGuardConfig("--project-concurrency", "40")
	config.binDir, config.dump, config.home = dir, NewTempHome(t), NewTempHome(t)
	return config
}

// switcherTeam is the Project "shop" with lead's team on the Board "search": lead started core, api, web and docs, and
// api started api-test.
type switcherTeam struct {
	*guardRig
	members map[string]agentHandle
}

func newSwitcherTeam(t *testing.T) *switcherTeam {
	t.Helper()
	return switcherTeamOn(t, switcherConfig(t).start(t))
}

func switcherTeamOn(t *testing.T, g *guardRig) *switcherTeam {
	t.Helper()
	team := &switcherTeam{guardRig: g, members: map[string]agentHandle{}}
	g.project(t, "shop")
	team.members["lead"] = g.bdRoot(t, "shop", "lead", "search")
	for _, name := range []string{"core", "api", "web", "docs"} {
		team.starts(t, "lead", name, "")
	}
	team.starts(t, "api", "api-test", "")
	return team
}

// starts makes the member called starter start another agent on the Board ("": the starter's own).
func (s *switcherTeam) starts(t *testing.T, starter, name, board string) {
	t.Helper()
	s.members[name], _ = s.bdSpawn(t, s.members[starter], name, board)
}

// withRelease adds the Board "release": pack, started by the Developer, notes, started by pack, and audit, started by
// lead.
func (s *switcherTeam) withRelease(t *testing.T) *switcherTeam {
	t.Helper()
	// pack works in the Project's folder, as lead does: the worktree of notes mirrors the place of pack.
	folder := s.repos["shop"]
	started, err := s.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
		ProjectId: s.ids["shop"], Name: "pack", WorkingDirectory: folder, Board: "release",
	}))
	require.NoError(t, err)
	s.members["pack"] = agentHandle{
		ID: started.Msg.GetAgent().GetAgentId(), Name: "pack", Directory: folder,
		Token: s.tokenOfSharer(t, folder, s.members["lead"].Token),
	}
	s.starts(t, "pack", "notes", "")
	s.starts(t, "lead", "audit", "release")
	return s
}

// toolsOf are the Agent Tools of the member.
func (s *switcherTeam) toolsOf(t *testing.T, name string) teamTools {
	t.Helper()
	return (&teamRig{guardRig: s.guardRig}).toolsFor(t, s.members[name].Token)
}

// leadStops makes lead stop the member.
func (s *switcherTeam) leadStops(t *testing.T, name string) {
	t.Helper()
	ask[stopAnswer](t, s.toolsOf(t, "lead"), "cajex_stop_agent", map[string]any{"agent_id": s.members[name].ID})
	s.waitStatus(t, s.members[name].ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
}

// endsWithCode3 makes the member's program end by itself.
func (s *switcherTeam) endsWithCode3(t *testing.T, name string) {
	t.Helper()
	require.NoError(t, s.rig.sendInput(s.members[name].ID, endsByItself))
	ended := s.waitStatus(t, s.members[name].ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
	require.Equal(t, agentv1.ExitReason_EXIT_REASON_PROCESS_EXITED, ended.GetExitReason(), "setup: %s ended by itself", name)
}

// leadStopsApi makes lead stop api and waits until its tile closed: by then the window has heard about every end before.
func (s *switcherTeam) leadStopsApi(t *testing.T, w *window) {
	t.Helper()
	s.leadStops(t, "api")
	w.waitNoTile("api")
}

// requireOthersRunning checks that every member but those named is still running.
func (s *switcherTeam) requireOthersRunning(t *testing.T, ended ...string) {
	t.Helper()
	for name, member := range s.members {
		if !slices.Contains(ended, name) {
			assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, s.get(t, member.ID).GetStatus(), "%s is still running", name)
		}
	}
}

// window opens the window on the Board "search": lead, core and api have tiles, lead is focused.
func (s *switcherTeam) window(t *testing.T) *window {
	t.Helper()
	w := openWindowSized(t, s.daemon, switcherWidth, switcherHeight)
	w.waitTop("shop ▾")
	w.waitBoardTabs(`\bsearch\b`)
	if _, shown := w.tile("lead"); !shown && len(s.bdBoards(t, "shop")) > 1 {
		w.goToBoard("search")
	}
	w.waitTeamTiles()
	return w
}

// openProgram runs the program "cajex tui" itself in a terminal of the given size. Only the program knows whether it runs
// on a Mac. It is read and typed to like the other windows; escape, resize and quit are not for it.
func (s *switcherTeam) openProgram(t *testing.T, width, height int) *window {
	t.Helper()
	session := StartCLIInPTY(t, append(developerEnv(s.daemon), "TERM=xterm-256color", "COLORTERM=truecolor"),
		uint16(width), uint16(height), "tui") // #nosec G115 -- small constants of the tests
	reader, writer := io.Pipe()
	w := &window{t: t, input: writer, done: session.done, em: cvt.NewEmulator(width, height), width: width, height: height}
	go func() { _, _ = io.Copy(io.Discard, w.em) }()
	go func() { _, _ = io.Copy(session.master, reader) }()
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for shown := 0; ; {
			output := session.Output()
			_, _ = windowOutput{w}.Write([]byte(output[shown:]))
			shown = len(output)
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-stopped
		_ = writer.Close()
		_ = reader.Close()
		_ = w.em.Close()
	})
	w.waitTop("shop ▾")
	w.waitFocus("lead")
	return w
}

// waitTeamTiles waits until exactly lead, core and api have tiles and lead is focused.
func (w *window) waitTeamTiles() {
	w.t.Helper()
	for _, name := range []string{"lead", "core", "api"} {
		w.waitTile(name)
	}
	require.Equal(w.t, 3, w.tileCount(), "setup: only lead, core and api have tiles\n%s", w.text())
	w.waitFocus("lead")
}

// focusCore moves the focus from lead to core, the tile next to it.
func (w *window) focusCore() {
	w.t.Helper()
	w.right()
	w.waitFocus("core")
}

// waitAnyFocus waits until an agent of lead's team is focused and returns its name.
func (w *window) waitAnyFocus() string {
	w.t.Helper()
	focused := ""
	w.waitFor("an agent to have focus", func() bool {
		names := []string{"lead", "core", "api", "api-test", "web", "docs"}
		at := slices.IndexFunc(names, w.focused)
		if at >= 0 {
			focused = names[at]
		}
		return at >= 0
	})
	return focused
}

func (w *window) startTyping(name string) {
	w.t.Helper()
	w.enter()
	w.waitFor(name+" to be typed into", func() bool { return w.typing(name) })
}

// wholePage is the place of a zoomed tile.
func (w *window) wholePage() rect { return rect{X: 0, Y: 2, W: w.width, H: w.height - 3} }

// waitZoomed waits until the agent's tile fills the page and says that it is zoomed.
func (w *window) waitZoomed(name string) {
	w.t.Helper()
	w.waitTileRect(name, "zoomed", func(place rect) bool {
		return place == w.wholePage() && strings.Contains(w.pageText(), "ZOOMED")
	})
}

// places are the tiles of the agents that have one.
func (w *window) places(names ...string) map[string]rect {
	found := map[string]rect{}
	for _, name := range names {
		if place, ok := w.tile(name); ok {
			found[name] = place
		}
	}
	return found
}

// tileStatus is the status word in the title of the agent's tile.
func (w *window) tileStatus(name string) string {
	found := regexp.MustCompile(`[●○] ` + regexp.QuoteMeta(name) + ` (` + statusWord + `)`).FindStringSubmatch(w.title(name))
	if found == nil {
		return ""
	}
	return found[1]
}

// ---- the pop-up --------------------------------------------------------------------------------------

const statusWord = `RUN|START|FROZEN|QUEUE #\d+|EXIT \d+|EXIT`

var (
	switcherTitle = regexp.MustCompile(`┌[─ ]* Agents [─ ]*┐`)
	switcherAgent = regexp.MustCompile(`^\s*(▌?)([\s│├└─]*)([●○]) (\S+)(?:\s+by (\S+))?(?:\s+(current|on screen))?\s+(` + statusWord + `)\s*$`)
	switcherBoard = regexp.MustCompile(`^\s*(\S+)\s*$`)
)

// agentRow is one agent in the Agent Switcher.
type agentRow struct {
	Board       string
	Name        string
	Branch      string // the branch lines in front of it, "" at the top level
	By          string // the agent named after "by"
	Place       string // "current", "on screen" or ""
	Status      string
	Highlighted bool

	x, y int // where its name begins on the screen
}

// switcher is the place of the open pop-up titled "Agents".
func (w *window) switcher() (rect, bool) {
	rows := w.cells()
	for y, row := range rows {
		line := strings.Join(row, "")
		found := switcherTitle.FindStringIndex(line)
		if found == nil {
			continue
		}
		left := utf8.RuneCountInString(line[:found[0]])
		width := utf8.RuneCountInString(line[found[0]:found[1]])
		for bottom := y + 1; bottom < len(rows); bottom++ {
			if rows[bottom][left] == "└" {
				return rect{X: left, Y: y, W: width, H: bottom - y + 1}, true
			}
		}
	}
	return rect{}, false
}

func (w *window) switcherOpen() bool {
	_, open := w.switcher()
	return open
}

// switcherLines are the lines inside the pop-up, the filter first.
func (w *window) switcherLines() []string {
	place, open := w.switcher()
	if !open {
		return nil
	}
	lines := []string{}
	for _, row := range w.cells()[place.Y+1 : place.Y+place.H-1] {
		lines = append(lines, strings.Join(row[place.X+1:place.X+place.W-1], ""))
	}
	return lines
}

func (w *window) switcherText() string { return strings.Join(w.switcherLines(), "\n") }

// switcherBoards are the Boards the pop-up names, from top to bottom.
func (w *window) switcherBoards() []string {
	boards := []string{}
	for i, line := range w.switcherLines() {
		if found := switcherBoard.FindStringSubmatch(line); i > 0 && found != nil {
			boards = append(boards, found[1])
		}
	}
	return boards
}

// agentRows are the agents the pop-up shows, from top to bottom.
func (w *window) agentRows() []agentRow {
	place, open := w.switcher()
	if !open {
		return nil
	}
	rows, board := []agentRow{}, ""
	for i, line := range w.switcherLines() {
		if i == 0 {
			continue
		}
		if found := switcherAgent.FindStringSubmatchIndex(line); found != nil {
			part := func(n int) string {
				if found[2*n] < 0 {
					return ""
				}
				return line[found[2*n]:found[2*n+1]]
			}
			rows = append(rows, agentRow{
				Board: board, Highlighted: part(1) != "", Branch: strings.TrimSpace(part(2)), Name: part(4), By: part(5),
				Place: part(6), Status: part(7),
				x: place.X + 1 + utf8.RuneCountInString(line[:found[8]]), y: place.Y + 1 + i,
			})
			continue
		}
		if found := switcherBoard.FindStringSubmatch(line); found != nil {
			board = found[1]
		}
	}
	return rows
}

func namesOf(rows []agentRow) []string {
	names := []string{}
	for _, row := range rows {
		names = append(names, row.Name)
	}
	return names
}

func (w *window) agentRow(name string) (agentRow, bool) {
	rows := w.agentRows()
	at := slices.IndexFunc(rows, func(row agentRow) bool { return row.Name == name })
	if at < 0 {
		return agentRow{}, false
	}
	return rows[at], true
}

func (w *window) highlighted() string {
	for _, row := range w.agentRows() {
		if row.Highlighted {
			return row.Name
		}
	}
	return ""
}

func (w *window) nameColour(row agentRow) string {
	foreground, _ := w.colourAt(row.x, row.y)
	return foreground
}

func (w *window) waitSwitcher() {
	w.t.Helper()
	w.waitFor(`the pop-up titled "Agents"`, w.switcherOpen)
}

func (w *window) waitSwitcherClosed() {
	w.t.Helper()
	w.waitFor(`the pop-up titled "Agents" to close`, func() bool { return !w.switcherOpen() })
}

// openSwitcher presses the key of the Agent Switcher and waits for the pop-up.
func (w *window) openSwitcher() {
	w.t.Helper()
	w.alt(0)
	w.waitSwitcher()
}

// waitListed waits until the pop-up shows exactly these agents in this order.
func (w *window) waitListed(names ...string) []agentRow {
	w.t.Helper()
	var rows []agentRow
	w.waitFor(fmt.Sprintf("the pop-up to list %v", names), func() bool {
		rows = w.agentRows()
		return slices.Equal(namesOf(rows), names)
	})
	return rows
}

func (w *window) waitHighlighted(name string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("%q to be highlighted", name), func() bool { return w.highlighted() == name })
}

// highlight moves the highlight to the agent with the arrow keys.
func (w *window) highlight(name string) {
	w.t.Helper()
	for range 60 {
		names, at := namesOf(w.agentRows()), w.highlighted()
		if at == name {
			return
		}
		key := "\x1b[B"
		if slices.Index(names, name) < slices.Index(names, at) {
			key = keyUp
		}
		w.raw(key)
		w.waitFor("the highlight to move on from "+at, func() bool { return w.highlighted() != "" && w.highlighted() != at })
	}
	w.t.Fatalf("%q cannot be highlighted\n%s", name, w.text())
}

// choose goes to the agent through the Agent Switcher.
func (w *window) choose(name string) {
	w.t.Helper()
	w.openSwitcher()
	w.highlight(name)
	w.enter()
	w.waitSwitcherClosed()
}

// requireNoSwitcher checks that the pop-up is not open. A key sent before must have had its chance: call it after the
// window has shown what a later key does.
func (w *window) requireNoSwitcher(why string) {
	w.t.Helper()
	require.False(w.t, w.switcherOpen(), "%s\n%s", why, w.text())
}

// insideTile is what the agent's tile shows of its screen.
func (w *window) insideTile(name string) string {
	place, ok := w.tile(name)
	if !ok {
		return ""
	}
	lines := []string{}
	for _, row := range w.cells()[place.Y+1 : place.Y+place.H-1] {
		lines = append(lines, strings.Join(row[place.X+1:place.X+place.W-1], ""))
	}
	return strings.Join(lines, "\n")
}
