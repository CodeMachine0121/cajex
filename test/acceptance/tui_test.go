//go:build acceptance

package acceptance

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"connectrpc.com/connect"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/charmbracelet/x/vt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/tui"
)

// ---- layout constants (DESIGN §2): rail 20 cols, middle 32 cols, preview = the rest --------------

const (
	tuiRailWidth   = 20
	tuiMiddleWidth = 32
	tuiShowsWithin = 5 * time.Second
)

// ---- screen: what the Developer currently sees ------------------------------------------------

// screen pumps the program's output into a terminal emulator so assertions see the CURRENT screen,
// not the byte stream.
type screen struct {
	t  *testing.T
	tm *teatest.TestModel
	mu sync.Mutex
	em *vt.Emulator
}

func newScreen(t *testing.T, tm *teatest.TestModel, width, height int) *screen {
	t.Helper()
	s := &screen{t: t, tm: tm, em: vt.NewEmulator(width, height)}
	// the renderer emits bare LF and expects line-feed/newline mode (LNM)
	_, _ = s.em.Write([]byte("\x1b[20h"))
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	// drain the emulator's reply reader (device-attribute answers etc.), otherwise Write blocks
	go func() {
		defer wg.Done()
		_, _ = io.Copy(io.Discard, s.em)
	}()
	go func() {
		defer wg.Done()
		buf := make([]byte, 32*1024)
		for {
			select {
			case <-stop:
				return
			default:
			}
			n, _ := tm.Output().Read(buf)
			if n > 0 {
				s.mu.Lock()
				_, _ = s.em.Write(buf[:n])
				s.mu.Unlock()
				continue
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	t.Cleanup(func() {
		_ = tm.Quit()
		tm.WaitFinished(t, teatest.WithFinalTimeout(10*time.Second))
		close(stop)
		_ = s.em.Close()
		wg.Wait()
	})
	return s
}

func (s *screen) text() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.em.String()
}

func (s *screen) lines() []string {
	raw := strings.Split(s.text(), "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		out = append(out, strings.TrimRight(line, " "))
	}
	return out
}

// region returns the lines of the screen restricted to columns [from, to) (to < 0 = to the end).
func (s *screen) region(from, to int) []string {
	lines := s.lines()
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		runes := []rune(line)
		if from >= len(runes) {
			out = append(out, "")
			continue
		}
		end := len(runes)
		if to >= 0 && to < end {
			end = to
		}
		out = append(out, strings.TrimRight(string(runes[from:end]), " "))
	}
	return out
}

func (s *screen) rail() []string { return s.region(0, tuiRailWidth) }
func (s *screen) middle() []string {
	return s.region(tuiRailWidth, tuiRailWidth+tuiMiddleWidth)
}
func (s *screen) preview() []string { return s.region(tuiRailWidth+tuiMiddleWidth, -1) }

// statusBar is the last non-empty line of the screen.
func (s *screen) statusBar() string {
	lines := s.lines()
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			return lines[i]
		}
	}
	return ""
}

func (s *screen) waitFor(timeout time.Duration, what string, cond func() bool) {
	s.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("timed out after %s waiting for %s\n--- screen ---\n%s\n--------------", timeout, what, s.text())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (s *screen) waitShows(text string) {
	s.t.Helper()
	s.waitFor(tuiShowsWithin, fmt.Sprintf("screen to show %q", text), func() bool { return strings.Contains(s.text(), text) })
}

func (s *screen) waitGone(text string) {
	s.t.Helper()
	s.waitFor(tuiShowsWithin, fmt.Sprintf("screen to stop showing %q", text), func() bool { return !strings.Contains(s.text(), text) })
}

func (s *screen) waitStatus(text string) {
	s.t.Helper()
	s.waitFor(tuiShowsWithin, fmt.Sprintf("status bar to show %q", text), func() bool {
		return strings.Contains(s.statusBar(), text)
	})
}

func (s *screen) waitMatch(lines func() []string, pattern string) {
	s.t.Helper()
	re := regexp.MustCompile(pattern)
	s.waitFor(tuiShowsWithin, fmt.Sprintf("a line matching /%s/", pattern), func() bool { return anyMatch(lines(), re) })
}

func (s *screen) waitMatchWithin(timeout time.Duration, lines func() []string, pattern string) {
	s.t.Helper()
	re := regexp.MustCompile(pattern)
	s.waitFor(timeout, fmt.Sprintf("a line matching /%s/", pattern), func() bool { return anyMatch(lines(), re) })
}

func (s *screen) waitNoMatch(lines func() []string, pattern string) {
	s.t.Helper()
	re := regexp.MustCompile(pattern)
	s.waitFor(tuiShowsWithin, fmt.Sprintf("no line matching /%s/", pattern), func() bool { return !anyMatch(lines(), re) })
}

func anyMatch(lines []string, re *regexp.Regexp) bool {
	for _, line := range lines {
		if re.MatchString(line) {
			return true
		}
	}
	return false
}

func joined(lines []string) string { return strings.Join(lines, "\n") }

// railRow matches a rail line like "● alpha  2": marker, name, then the live count and nothing else.
func railRowPattern(marker, name string, count int) string {
	return fmt.Sprintf(`^[│▌\s]*%s\s+%s\s+%d[\s│]*$`, marker, regexp.QuoteMeta(name), count)
}

func agentRowPattern(badge, name string) string {
	return fmt.Sprintf(`\b%s\s+%s\b`, badge, regexp.QuoteMeta(name))
}

// ---- key presses ------------------------------------------------------------------------------

func (s *screen) press(code rune)      { s.tm.Send(tea.KeyPressMsg{Code: code}) }
func (s *screen) enter()               { s.press(tea.KeyEnter) }
func (s *screen) tab()                 { s.press(tea.KeyTab) }
func (s *screen) escape()              { s.press(tea.KeyEscape) }
func (s *screen) typeText(text string) { s.tm.Type(text) }
func (s *screen) paletteKey()          { s.tm.Send(tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl}) }

// eraseField clears a focused text field by backspacing more times than it can hold.
func (s *screen) eraseField(times int) {
	for i := 0; i < times; i++ {
		s.press(tea.KeyBackspace)
	}
}

// ---- environment ------------------------------------------------------------------------------

type tuiEnv struct {
	rig       *agentRig
	d         *Daemon
	projects  projectv1connect.ProjectServiceClient
	worktrees worktreev1connect.WorktreeServiceClient
}

func newTuiEnv(t *testing.T) *tuiEnv {
	t.Helper()
	rig := newAgentRig(t)
	return &tuiEnv{
		rig:       rig,
		d:         rig.daemon,
		projects:  NewClient(rig.daemon, projectv1connect.NewProjectServiceClient),
		worktrees: NewClient(rig.daemon, worktreev1connect.NewWorktreeServiceClient),
	}
}

// project registers a repository folder called name, optionally open.
func (e *tuiEnv) project(t *testing.T, name string, open bool) *projectv1.Project {
	t.Helper()
	repo := newNamedRepo(t, name)
	p := mustRegister(t, e.projects, repo, strPtr(name))
	if open {
		opened, err := openProject(e.projects, p.ProjectId)
		require.NoError(t, err)
		return opened
	}
	return p
}

// agent starts an agent named name running a shell script in the project's folder.
func (e *tuiEnv) agent(t *testing.T, p *projectv1.Project, name, script string) *agentv1.Agent {
	t.Helper()
	req := shRequest(p.RootPath, p.ProjectId, script)
	req.Name = name
	return e.rig.start(t, req)
}

func (e *tuiEnv) running(t *testing.T, p *projectv1.Project, name string) *agentv1.Agent {
	t.Helper()
	return e.agent(t, p, name, "sleep 300")
}

func (e *tuiEnv) exited(t *testing.T, p *projectv1.Project, name, script string) *agentv1.Agent {
	t.Helper()
	a := e.agent(t, p, name, script)
	return e.rig.waitExited(t, a.AgentId)
}

type launchOptions struct {
	handle         *Daemon // defaults to the env's daemon
	width, height  int
	executablePath string
	attachEnabled  bool
	mergeEnabled   bool
}

func (e *tuiEnv) launch(t *testing.T, opts ...func(*launchOptions)) *screen {
	t.Helper()
	o := &launchOptions{handle: e.d, width: 140, height: 40, executablePath: BinaryPath}
	for _, opt := range opts {
		opt(o)
	}
	return launchTUI(t, o)
}

func launchTUI(t *testing.T, o *launchOptions) *screen {
	t.Helper()
	model := tui.New(tui.Config{
		HTTPClient:      o.handle.HTTPClient,
		BaseURL:         o.handle.BaseURL,
		SocketPath:      o.handle.SocketPath,
		Home:            o.handle.Home,
		ExecutablePath:  o.executablePath,
		AttachEnabled:   o.attachEnabled,
		MergeEnabled:    o.mergeEnabled,
		RefreshInterval: 200 * time.Millisecond,
		RetryInterval:   200 * time.Millisecond,
	})
	tm := teatest.NewTestModel(t, model, teatest.WithInitialTermSize(o.width, o.height))
	return newScreen(t, tm, o.width, o.height)
}

func wide(o *launchOptions) { o.width = 200 }

func withCommands(path string, attach, merge bool) func(*launchOptions) {
	return func(o *launchOptions) {
		o.executablePath = path
		o.attachEnabled = attach
		o.mergeEnabled = merge
	}
}

// recordingCajex writes a fake `cajex` that appends its arguments to a file and then runs body.
func recordingCajex(t *testing.T, body string) (path, recordFile string) {
	t.Helper()
	dir := NewTempHome(t)
	path = filepath.Join(dir, "cajex")
	recordFile = filepath.Join(dir, "calls.txt")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + recordFile + "\n" + body + "\n"
	require.NoError(t, os.WriteFile(path, []byte(script), 0o755))
	return path, recordFile
}

func readRecord(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return ""
	}
	require.NoError(t, err)
	return string(data)
}

func (e *tuiEnv) worktree(t *testing.T, p *projectv1.Project, owner string) *worktreev1.Worktree {
	t.Helper()
	return wtCreate(t, e.worktrees, p.RootPath, owner, "")
}

func (e *tuiEnv) listAgents(t *testing.T, projectID string) []*agentv1.Agent {
	t.Helper()
	res, err := e.rig.client.ListAgents(context.Background(), connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: projectID}))
	require.NoError(t, err)
	return res.Msg.Agents
}

// ---- US-01 ------------------------------------------------------------------------------------

func TestTUI_US01_RailShowsProjects(t *testing.T) {
	t.Run("An open project shows its live agent count", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		e.running(t, alpha, "r1")
		e.running(t, alpha, "r2")
		e.exited(t, alpha, "x1", "exit 0")

		s := e.launch(t)

		s.waitMatch(s.rail, railRowPattern("●", "alpha", 2))
	})

	t.Run("A closed project without agents shows zero", func(t *testing.T) {
		e := newTuiEnv(t)
		e.project(t, "beta", false)

		s := e.launch(t)

		s.waitMatch(s.rail, railRowPattern("○", "beta", 0))
	})

	t.Run("No projects registered", func(t *testing.T) {
		e := newTuiEnv(t)

		s := e.launch(t)

		s.waitShows("No projects")
		s.waitShows("press a to add one")
	})
}

// ---- US-02 ------------------------------------------------------------------------------------

func TestTUI_US02_ManageProjects(t *testing.T) {
	t.Run("Adding a repository folder registers it", func(t *testing.T) {
		e := newTuiEnv(t)
		gamma := newNamedRepo(t, "gamma")
		s := e.launch(t)
		s.waitShows("No projects")

		s.typeText("a")
		s.waitShows("Folder")
		s.eraseField(400)
		s.typeText(gamma)
		s.enter()

		s.waitMatch(s.rail, railRowPattern("○", "gamma", 0))
	})

	t.Run("Opening a closed project", func(t *testing.T) {
		e := newTuiEnv(t)
		e.project(t, "alpha", false)
		s := e.launch(t)
		s.waitMatch(s.rail, railRowPattern("○", "alpha", 0))

		s.typeText("o")

		s.waitMatch(s.rail, railRowPattern("●", "alpha", 0))
	})

	t.Run("Closing an open project", func(t *testing.T) {
		e := newTuiEnv(t)
		e.project(t, "alpha", true)
		s := e.launch(t)
		s.waitMatch(s.rail, railRowPattern("●", "alpha", 0))

		s.typeText("o")

		s.waitMatch(s.rail, railRowPattern("○", "alpha", 0))
	})

	t.Run("Adding a folder that is not a repository is refused", func(t *testing.T) {
		e := newTuiEnv(t)
		e.project(t, "alpha", false)
		notARepo := NewTempHome(t)
		s := e.launch(t)
		s.waitMatch(s.rail, railRowPattern("○", "alpha", 0))

		s.typeText("a")
		s.waitShows("Folder")
		s.eraseField(400)
		s.typeText(notARepo)
		s.enter()

		s.waitStatus("folder is not a repository")
		assert.Len(t, listProjects(t, e.projects), 1)
		assert.NotContains(t, joined(s.rail()), filepath.Base(notARepo))
	})
}

// ---- US-03 ------------------------------------------------------------------------------------

func TestTUI_US03_ProjectAgentsAndWorktrees(t *testing.T) {
	t.Run("Only the selected project's agents are listed", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		beta := e.project(t, "beta", true)
		e.running(t, alpha, "a1")
		e.exited(t, alpha, "a2", "exit 0")
		e.running(t, beta, "b1")

		s := e.launch(t)

		s.waitMatch(s.middle, agentRowPattern("RUN", "a1"))
		s.waitMatch(s.middle, agentRowPattern("EXIT", "a2"))
		assert.NotRegexp(t, `\bb1\b`, joined(s.middle()))
	})

	t.Run("A project without agents", func(t *testing.T) {
		e := newTuiEnv(t)
		e.project(t, "alpha", true)

		s := e.launch(t)

		s.waitShows("No agents")
		s.waitShows("press s to start one")
	})

	t.Run("Agents that record who started them are shown as a tree", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "alpha")
		p1 := rig.startRoot(t, "alpha", "p1")
		rig.spawn(t, p1, "c1", "coder", "do the thing", "")
		s := launchTUI(t, &launchOptions{handle: rig.daemon, width: 140, height: 40, executablePath: BinaryPath})

		s.waitMatch(s.middle, agentRowPattern("RUN", "p1"))
		s.waitMatch(s.middle, agentRowPattern("RUN", "c1"))

		rowOf := func(pattern string) (int, string) {
			re := regexp.MustCompile(pattern)
			for i, row := range s.middle() {
				if re.MatchString(row) {
					return i, row
				}
			}
			return -1, ""
		}
		parentLine, parentRow := rowOf(agentRowPattern("RUN", "p1"))
		childLine, childRow := rowOf(agentRowPattern("RUN", "c1"))
		require.GreaterOrEqual(t, parentLine, 0)
		require.GreaterOrEqual(t, childLine, 0)
		assert.Equal(t, parentLine+1, childLine, "c1 is shown directly below p1")
		parentColumn := len([]rune(parentRow[:strings.Index(parentRow, "p1")]))
		childColumn := len([]rune(childRow[:strings.Index(childRow, "c1")]))
		assert.Greater(t, childColumn, parentColumn, "c1 is indented further than p1")
	})

	t.Run("Agents without a recorded starter are listed flat, oldest first", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		e.running(t, alpha, "first")
		time.Sleep(30 * time.Millisecond)
		e.running(t, alpha, "second")

		s := e.launch(t)

		s.waitMatch(s.middle, agentRowPattern("RUN", "first"))
		s.waitMatch(s.middle, agentRowPattern("RUN", "second"))
		rows := s.middle()
		firstLine, secondLine := -1, -1
		for i, row := range rows {
			if strings.Contains(row, "first") && firstLine < 0 {
				firstLine = i
			}
			if strings.Contains(row, "second") && secondLine < 0 {
				secondLine = i
			}
		}
		require.GreaterOrEqual(t, firstLine, 0)
		require.GreaterOrEqual(t, secondLine, 0)
		assert.Less(t, firstLine, secondLine, "first is above second")
		assert.Equal(t,
			len([]rune(rows[firstLine][:strings.Index(rows[firstLine], "first")])),
			len([]rune(rows[secondLine][:strings.Index(rows[secondLine], "second")])),
			"same indentation")
	})

	t.Run("The selected project's worktrees are listed", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		e.worktree(t, alpha, "feature-x")

		s := e.launch(t)

		s.waitShows("cajex/feature-x")
	})
}

// ---- US-04 ------------------------------------------------------------------------------------

func TestTUI_US04_StartAndStopAgents(t *testing.T) {
	t.Run("Starting an agent in an open project", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		s := e.launch(t)
		s.waitShows("No agents")

		s.typeText("s")
		s.waitShows("Folder")
		s.tab()
		s.eraseField(20)
		s.typeText("sleep 30")
		s.enter()

		s.waitMatch(s.middle, agentRowPattern("RUN", "sleep"))
		agents := e.listAgents(t, alpha.ProjectId)
		require.Len(t, agents, 1)
		e.rig.stopOnCleanup(t, agents[0].AgentId)
		assert.Equal(t, "sleep", agents[0].Command)
		assert.Equal(t, realPath(t, alpha.RootPath), realPath(t, agents[0].WorkingDirectory))
	})

	t.Run("Leaving the program empty starts the Claude Code agent", func(t *testing.T) {
		e := newTuiEnv(t)
		e.project(t, "alpha", true)
		s := e.launch(t)
		s.waitShows("No agents")
		assert.NotContains(t, s.text(), "claude")

		s.typeText("s")

		s.waitShows("Program")
		s.waitShows("claude")
	})

	t.Run("Starting an agent in a closed project is refused by the window", func(t *testing.T) {
		e := newTuiEnv(t)
		e.project(t, "alpha", false)
		s := e.launch(t)
		s.waitMatch(s.rail, railRowPattern("○", "alpha", 0))

		s.typeText("s")

		s.waitStatus("open the project first")
		assert.NotContains(t, s.text(), "Program")
	})

	t.Run("Starting an agent in a missing folder is refused", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		s := e.launch(t)
		s.waitShows("No agents")

		s.typeText("s")
		s.waitShows("Folder")
		s.eraseField(400)
		s.typeText(filepath.Join(NewTempHome(t), "does-not-exist"))
		s.enter()

		s.waitStatus("working directory does not exist")
		assert.Empty(t, e.listAgents(t, alpha.ProjectId))
		assert.NotRegexp(t, `\b(RUN|START|EXIT)\s+\S`, joined(s.middle()))
	})

	t.Run("Stopping a running agent", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		e.running(t, alpha, "a1")
		s := e.launch(t)
		s.waitMatch(s.middle, agentRowPattern("RUN", "a1"))
		s.tab()

		s.typeText("x")

		s.waitMatch(s.middle, agentRowPattern("EXIT", "a1"))
	})
}

// ---- US-05 ------------------------------------------------------------------------------------

func TestTUI_US05_Preview(t *testing.T) {
	t.Run("The preview shows live output", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		e.agent(t, alpha, "ticker", "echo tick 1; sleep 1; echo tick 2; sleep 300")
		s := e.launch(t)
		s.waitMatch(s.middle, agentRowPattern("RUN", "ticker"))

		s.waitFor(tuiShowsWithin, `the preview to show "tick 1"`, func() bool { return strings.Contains(joined(s.preview()), "tick 1") })
		s.waitFor(tuiShowsWithin, `the preview to show "tick 2"`, func() bool { return strings.Contains(joined(s.preview()), "tick 2") })
	})

	t.Run("Switching agents switches the preview", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		e.agent(t, alpha, "a1", "echo AAA; sleep 300")
		time.Sleep(30 * time.Millisecond)
		e.agent(t, alpha, "a2", "echo BBB; sleep 300")
		s := e.launch(t)
		s.waitFor(tuiShowsWithin, `the preview of "a1" to show "AAA"`, func() bool { return strings.Contains(joined(s.preview()), "AAA") })

		s.tab()
		s.typeText("j")

		s.waitFor(tuiShowsWithin, `the preview to show "BBB"`, func() bool { return strings.Contains(joined(s.preview()), "BBB") })
		s.waitFor(tuiShowsWithin, `the preview to stop showing "AAA"`, func() bool { return !strings.Contains(joined(s.preview()), "AAA") })
	})

	t.Run("An exited agent's output stays visible", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		e.exited(t, alpha, "short", "echo done")

		s := e.launch(t)

		s.waitMatch(s.middle, agentRowPattern("EXIT", "short"))
		s.waitFor(tuiShowsWithin, `the preview to show "done"`, func() bool { return strings.Contains(joined(s.preview()), "done") })
	})

	t.Run("Nothing selected", func(t *testing.T) {
		e := newTuiEnv(t)
		e.project(t, "alpha", true)

		s := e.launch(t)

		s.waitShows("Select an agent to preview its output")
	})
}

// ---- US-06 ------------------------------------------------------------------------------------

func TestTUI_US06_AttachAndMerge(t *testing.T) {
	t.Run("Attaching hands the terminal to the agent and comes back", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		a1 := e.running(t, alpha, "a1")
		cajex, record := recordingCajex(t, "exit 0")
		s := e.launch(t, withCommands(cajex, true, false))
		s.waitMatch(s.middle, agentRowPattern("RUN", "a1"))
		s.tab()

		s.enter()

		s.waitFor(tuiShowsWithin, "the attach command to run for a1", func() bool {
			return strings.Contains(readRecord(t, record), "attach "+a1.AgentId)
		})
		s.waitShows("Projects")
		s.waitMatch(s.middle, agentRowPattern("RUN", "a1"))
		s.waitFor(tuiShowsWithin, "a1 to be selected again (preview header)", func() bool {
			return strings.Contains(joined(s.preview()), "a1")
		})
	})

	t.Run("Merging a worktree reports its outcome", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		wt := e.worktree(t, alpha, "feature-x")
		cajex, record := recordingCajex(t, "echo merged")
		s := e.launch(t, wide, withCommands(cajex, false, true))
		s.waitShows("cajex/feature-x")
		s.tab()

		s.typeText("m")

		s.waitFor(tuiShowsWithin, "the merge command to run for the worktree", func() bool {
			return strings.Contains(readRecord(t, record), "worktree merge "+wt.WorktreeId)
		})
		s.waitStatus("merge " + wt.WorktreeId + " succeeded")
		s.waitStatus("merged")
	})

	t.Run("A failed merge is reported", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		wt := e.worktree(t, alpha, "feature-x")
		cajex, _ := recordingCajex(t, "echo 'conflict in a.txt' >&2; exit 1")
		s := e.launch(t, wide, withCommands(cajex, false, true))
		s.waitShows("cajex/feature-x")
		s.tab()

		s.typeText("m")

		s.waitStatus("merge " + wt.WorktreeId + " failed")
		s.waitStatus("conflict in a.txt")
	})

	t.Run("Attach or merge not available yet", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		e.running(t, alpha, "a1")
		e.worktree(t, alpha, "feature-x")
		cajex, record := recordingCajex(t, "exit 0")
		s := e.launch(t, withCommands(cajex, false, false))
		s.waitMatch(s.middle, agentRowPattern("RUN", "a1"))
		s.waitShows("cajex/feature-x")
		s.tab()

		s.enter()
		s.waitStatus("not available yet")

		s.typeText("j") // from the agent to the worktree
		s.typeText("m")
		s.waitStatus("not available yet")
		assert.Empty(t, readRecord(t, record), "nothing runs")
	})
}

// ---- US-07 ------------------------------------------------------------------------------------

func TestTUI_US07_CommandPalette(t *testing.T) {
	t.Run("The palette filters as the Developer types", func(t *testing.T) {
		e := newTuiEnv(t)
		e.project(t, "alpha", true)
		s := e.launch(t)
		s.waitShows("alpha")
		s.paletteKey()
		s.waitShows("Cajex Everywhere")
		s.waitShows("Open project")

		s.typeText("stop")

		s.waitShows("Stop agent")
		s.waitGone("Open project")
	})

	t.Run("Choosing an action runs it and closes the palette", func(t *testing.T) {
		e := newTuiEnv(t)
		e.project(t, "beta", false)
		s := e.launch(t)
		s.waitMatch(s.rail, railRowPattern("○", "beta", 0))
		s.paletteKey()
		s.waitShows("Cajex Everywhere")

		s.typeText("open project")
		s.enter()

		s.waitGone("Cajex Everywhere")
		s.waitMatch(s.rail, railRowPattern("●", "beta", 0))
	})

	t.Run("Text matching nothing", func(t *testing.T) {
		e := newTuiEnv(t)
		e.project(t, "alpha", true)
		s := e.launch(t)
		s.waitShows("alpha")
		s.paletteKey()
		s.waitShows("Cajex Everywhere")

		s.typeText("zzzz")

		s.waitShows("No matching actions")
	})

	t.Run("An action that cannot run explains why", func(t *testing.T) {
		e := newTuiEnv(t)
		alpha := e.project(t, "alpha", true)
		s := e.launch(t)
		s.waitShows("No agents")
		s.paletteKey()
		s.waitShows("Cajex Everywhere")

		s.typeText("stop agent")
		s.enter()

		s.waitStatus("select an agent first")
		assert.Empty(t, e.listAgents(t, alpha.ProjectId))
	})
}

// ---- US-08 ------------------------------------------------------------------------------------

func TestTUI_US08_DaemonMayBeAway(t *testing.T) {
	t.Run("Opening the window without a Daemon", func(t *testing.T) {
		home := NewTempHome(t)
		handle := NewDaemonHandle(home)

		s := launchTUI(t, &launchOptions{handle: handle, width: 140, height: 40, executablePath: BinaryPath})

		s.waitShows("Cannot reach the Cajex daemon")
		s.waitShows(handle.SocketPath)
		s.waitShows("cajex daemon")
	})

	t.Run("The window recovers when the Daemon starts", func(t *testing.T) {
		home := NewTempHome(t)
		handle := NewDaemonHandle(home)
		s := launchTUI(t, &launchOptions{handle: handle, width: 140, height: 40, executablePath: BinaryPath})
		s.waitShows("Cannot reach the Cajex daemon")

		StartDaemon(t, WithHome(home))

		s.waitShows("No projects")
		s.waitGone("Cannot reach the Cajex daemon")
	})

	t.Run("The Daemon stops while the window is in use", func(t *testing.T) {
		e := newTuiEnv(t)
		e.project(t, "alpha", true)
		s := e.launch(t)
		s.waitMatch(s.rail, railRowPattern("●", "alpha", 0))

		e.d.Stop(t)

		s.waitShows("Cannot reach the Cajex daemon")
	})
}

// ---- US-09 ------------------------------------------------------------------------------------

func TestTUI_US09_FullWorkspace(t *testing.T) {
	t.Run("Five projects and fifteen agents", func(t *testing.T) {
		e := newTuiEnv(t)
		for i := 1; i <= 5; i++ {
			p := e.project(t, fmt.Sprintf("proj%d", i), true)
			for j := 1; j <= 3; j++ {
				e.running(t, p, fmt.Sprintf("p%da%d", i, j))
			}
		}

		s := e.launch(t)

		for i := 1; i <= 5; i++ {
			s.waitMatch(s.rail, railRowPattern("●", fmt.Sprintf("proj%d", i), 3))
		}

		for i := 0; i < 4; i++ {
			s.typeText("j")
		}
		for j := 1; j <= 3; j++ {
			s.waitMatchWithin(2*time.Second, s.middle, agentRowPattern("RUN", fmt.Sprintf("p5a%d", j)))
		}
	})
}

// ---- US-10 ------------------------------------------------------------------------------------

func TestTUI_US10_Leave(t *testing.T) {
	t.Run("Leaving the window", func(t *testing.T) {
		e := newTuiEnv(t)
		e.project(t, "alpha", true)
		s := e.launch(t)
		s.waitMatch(s.rail, railRowPattern("●", "alpha", 0))

		s.typeText("q")

		s.tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))
	})
}
