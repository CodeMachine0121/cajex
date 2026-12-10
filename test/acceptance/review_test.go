//go:build acceptance

package acceptance

// Acceptance tests of the Review page (.sdd/2026-12-09-review-page/PRD.md, US-01 .. US-08) plus the golden views of
// ARCH §7. Black-box: the window is tui.New(tui.Config{...}) in a real tea.Program (raw-byte input, output into a vt
// emulator, see openWindowSized in workspace_test.go); the Daemon is real; worktrees are made through
// WorktreeService; files are edited with plain git / the file system in the worktree folder.
//
// Geometry used below comes from ARCH §4 (the binding spec): row 0 top bar, row 1 toolbar, panes from row 2 (top
// border) with the file bar on row 3 and the document from row 4, the last row the bottom line, the row above it the
// search line when it shows. The file list is 40 columns wide when the window is at least 110 columns wide.

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	projectv1connect "github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
)

// rvUpdate rewrites the golden views after a reviewed spec change: go test -tags acceptance ./test/acceptance/ -run Golden -update
var rvUpdate = flag.Bool("update", false, "rewrite the Review page golden views in testdata/review")

// colour tokens of ARCH §3.8
const (
	rvSoftRed       = "#3a1621"
	rvStrongRed     = "#7a1f35"
	rvSoftGreen     = "#0f3a2c"
	rvStrongGreen   = "#17694a"
	rvSearch        = "#6b4e0e"
	rvSearchCurrent = "#a16207"
	rvBar           = "#1e293b"
	rvAmber         = "#f59e0b"
	rvCyan          = "#38bdf8"
	rvGrey          = "#94a3b8"
	rvDark          = "#0b1220"
	rvKeyword       = "#38bdf8"
	rvString        = "#86efac"
	rvComment       = "#94a3b8"
	rvText          = "#f1f5f9"
)

// ---- environment: a Daemon with projects, worktrees and files ---------------------------------------------

type rvProject struct {
	t        *testing.T
	d        *Daemon
	name     string
	repo     string
	projects projectv1connect.ProjectServiceClient
	dirs     map[string]string
}

// rvAddProject registers and opens a project called name on d; its main branch holds seed.
func rvAddProject(t *testing.T, d *Daemon, name string, seed map[string]string) *rvProject {
	t.Helper()
	repo := newNamedRepo(t, name)
	projects := NewClient(d, projectv1connect.NewProjectServiceClient)
	mustRegister(t, projects, repo, nil)
	_, err := openProject(projects, name)
	require.NoError(t, err)
	for file, content := range seed {
		chWriteFile(t, repo, file, content)
	}
	if len(seed) > 0 {
		wtGit(t, repo, "add", "-A")
		wtGit(t, repo, "commit", "-m", "seed")
	}
	return &rvProject{t: t, d: d, name: name, repo: repo, projects: projects, dirs: map[string]string{}}
}

func rvStart(t *testing.T, name string, seed map[string]string) *rvProject {
	t.Helper()
	return rvAddProject(t, StartDaemon(t), name, seed)
}

// worktree creates the Worktree of agent owner (branch cajex/<owner> from main) and returns its folder.
func (p *rvProject) worktree(owner string) string {
	p.t.Helper()
	wt := wtCreate(p.t, wtClient(p.d), p.repo, owner, "main")
	p.dirs[owner] = wt.CheckoutPath
	return wt.CheckoutPath
}

func (p *rvProject) write(owner, file, content string) {
	p.t.Helper()
	chWriteFile(p.t, p.dirs[owner], file, content)
}

func (p *rvProject) remove(owner, file string) {
	p.t.Helper()
	require.NoError(p.t, os.Remove(filepath.Join(p.dirs[owner], file)))
}

func (p *rvProject) git(owner string, args ...string) string {
	p.t.Helper()
	return wtGit(p.t, p.dirs[owner], args...)
}

func (p *rvProject) commitAll(owner, message string) {
	p.t.Helper()
	p.git(owner, "add", "-A")
	p.git(owner, "commit", "-m", message)
}

func (p *rvProject) window() *window { return openWindow(p.t, p.d) }

// rvTimeout is the file of the colour scenarios: line 3 changes from 30 to 60.
const (
	rvTimeoutOld = "package a\n\nvar timeout = 30\n\nfunc run() {}\n"
	rvTimeoutNew = "package a\n\nvar timeout = 60\n\nfunc run() {}\n"
)

// rvOnTimeout starts a project whose worktree "auth-worker" changed a.go from rvTimeoutOld to rvTimeoutNew.
func rvOnTimeout(t *testing.T) *rvProject {
	t.Helper()
	p := rvStart(t, "alpha", map[string]string{"a.go": rvTimeoutOld})
	p.worktree("auth-worker")
	p.write("auth-worker", "a.go", rvTimeoutNew)
	return p
}

// rvFiles starts a project whose worktree "auth-worker" changed the given files (all uncommitted).
func rvFiles(t *testing.T, seed, changed map[string]string) *rvProject {
	t.Helper()
	p := rvStart(t, "alpha", seed)
	p.worktree("auth-worker")
	for file, content := range changed {
		p.write("auth-worker", file, content)
	}
	return p
}

// ---- window: reading the Review page ------------------------------------------------------------------------

type rvPoint struct{ x, y int }

// rvListWidth is the width of the file list pane (ARCH §4.2).
func rvListWidth(width int) int {
	if width >= 110 {
		return 40
	}
	return max(26, width/3)
}

// rvDocTop is the first screen row of the document; rvDocBottom the last one the document can use (the search line
// is drawn on the row below the panes' last row, so searches use rows up to 43).
const (
	rvDocTop    = 4
	rvDocBottom = 43
)

func (w *window) rvToolbar() string { return normalise(w.lines()[1]) }

func (w *window) rvSearchLine() string { return w.strip() }

// rvChanges is the inside of the changes pane on row y.
func (w *window) rvChanges(y int) string {
	rows := w.cells()
	if y < 0 || y >= len(rows) {
		return ""
	}
	return strings.Join(rows[y][rvListWidth(w.width)+1:w.width-1], "")
}

// rvList is the inside of the file list pane on row y.
func (w *window) rvList(y int) string {
	rows := w.cells()
	if y < 0 || y >= len(rows) {
		return ""
	}
	return strings.Join(rows[y][1:rvListWidth(w.width)-1], "")
}

// rvListRows are the non-empty rows inside the file list, whitespace collapsed.
func (w *window) rvListRows() []string {
	var rows []string
	for y := 3; y < w.height-2; y++ {
		if row := normalise(w.rvList(y)); row != "" {
			rows = append(rows, row)
		}
	}
	return rows
}

// rvListTitle is the title in the top border of the file list.
func (w *window) rvListTitle() string {
	return normalise(strings.Join(w.cells()[2][1:rvListWidth(w.width)-1], ""))
}

// rvListText is the title and the rows of the file list.
func (w *window) rvListText() string {
	return strings.Join(append([]string{w.rvListTitle()}, w.rvListRows()...), "\n")
}

// rvWaitTitle waits until the title of the file list is exactly "Files · <viewed> viewed · <left> lines left".
func (w *window) rvWaitTitle(viewed string, left int) {
	w.t.Helper()
	want := fmt.Sprintf("Files · %s viewed · %d lines left", viewed, left)
	w.waitFor(fmt.Sprintf("the list title to say %q", want), func() bool { return strings.Contains(w.rvListTitle(), want) })
}

// rvAreaShows reports whether a row of the changes area, whitespace collapsed, contains text.
func (w *window) rvAreaShows(text string) bool {
	for y := rvDocTop; y <= rvDocBottom && y < w.height; y++ {
		if strings.Contains(normalise(w.rvChanges(y)), text) {
			return true
		}
	}
	return false
}

func (w *window) rvWaitArea(text string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("the changes area to show %q", text), func() bool { return w.rvAreaShows(text) })
}

// rvListRow is the row of the file list holding text (whitespace collapsed).
func (w *window) rvListRow(text string) (string, int, bool) {
	for y := 3; y < w.height-2; y++ {
		if row := normalise(w.rvList(y)); strings.Contains(row, text) {
			return row, y, true
		}
	}
	return "", 0, false
}

// rvListSelected is the selected row of the file list (the amber gutter bar).
func (w *window) rvListSelected() string {
	cells := w.cells()
	for y := 3; y < w.height-2; y++ {
		if cells[y][1] == "▌" {
			return normalise(w.rvList(y))
		}
	}
	return ""
}

var rvFileBarRe = regexp.MustCompile(`[□✓] viewed \(v\)`)

// rvFileBar is the file bar of the changes pane (whitespace collapsed); "" while there is none.
func (w *window) rvFileBar() string {
	lines := w.lines()
	if len(lines) > 3 && rvFileBarRe.MatchString(lines[3]) {
		return normalise(w.rvChanges(3))
	}
	return ""
}

// rvCursorRow is the row of the Current Line (the amber bar in the first column of the changes area).
func (w *window) rvCursorRow() (int, bool) {
	cells := w.cells()
	x := rvListWidth(w.width) + 1
	for y := rvDocTop; y <= rvDocBottom && y < len(cells); y++ {
		if cells[y][x] == "▌" {
			return y, true
		}
	}
	return 0, false
}

func (w *window) rvCursorText() string {
	y, ok := w.rvCursorRow()
	if !ok {
		return ""
	}
	return normalise(w.rvChanges(y))
}

// rvFind lists every place text appears on rows y0..y1 (column, row).
func (w *window) rvFind(text string, y0, y1 int) []rvPoint {
	lines := w.lines()
	var found []rvPoint
	for y := y0; y <= y1 && y < len(lines); y++ {
		line := lines[y]
		from := 0
		for {
			index := strings.Index(line[from:], text)
			if index < 0 {
				break
			}
			at := from + index
			found = append(found, rvPoint{x: utf8.RuneCountInString(line[:at]), y: y})
			from = at + len(text)
		}
	}
	return found
}

// rvFindDoc finds text in the document rows of the changes area.
func (w *window) rvFindDoc(text string) []rvPoint { return w.rvFind(text, rvDocTop, rvDocBottom) }

func (w *window) rvFirst(text string) rvPoint {
	w.t.Helper()
	found := w.rvFindDoc(text)
	if len(found) == 0 {
		w.t.Fatalf("%q is not on the screen\n--- screen ---\n%s\n--------------", text, w.text())
	}
	return found[0]
}

// rvHasLine reports whether some screen row, whitespace collapsed, contains text.
func (w *window) rvHasLine(text string) bool {
	for _, line := range w.lines() {
		if strings.Contains(normalise(line), text) {
			return true
		}
	}
	return false
}

func (w *window) rvWaitLine(text string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("a screen row to show %q", text), func() bool { return w.rvHasLine(text) })
}

// rvDocShows reports whether the document of the changes area shows a line containing text.
func (w *window) rvDocShows(pattern string) bool {
	re := regexp.MustCompile(pattern)
	for y := rvDocTop; y <= rvDocBottom && y < w.height; y++ {
		if re.MatchString(w.lines()[y]) {
			return true
		}
	}
	return false
}

func (w *window) rvWaitDoc(pattern string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("the document to show /%s/", pattern), func() bool { return w.rvDocShows(pattern) })
}

func (w *window) rvWaitNoDoc(pattern string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("the document to stop showing /%s/", pattern), func() bool { return !w.rvDocShows(pattern) })
}

// rvWaitFile waits until the file bar names path.
func (w *window) rvWaitFile(path string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("the file bar to show %q", path), func() bool { return strings.Contains(w.rvFileBar(), path) })
}

// rvWaitList waits until the file list shows every part.
func (w *window) rvWaitList(parts ...string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("the file list to show %q", parts), func() bool { return hasAll(w.rvListText(), parts...) })
}

func (w *window) rvWaitListGone(part string) {
	w.t.Helper()
	w.waitFor(fmt.Sprintf("the file list to stop showing %q", part), func() bool { return !strings.Contains(w.rvListText(), part) })
}

// rvBg is the background colour of the cell at x, y.
func (w *window) rvBg(x, y int) string {
	_, background := w.colourAt(x, y)
	return background
}

func (w *window) rvFg(x, y int) string {
	foreground, _ := w.colourAt(x, y)
	return foreground
}

// rvFilled reports whether the toolbar button label is filled with the given colour.
func (w *window) rvFilled(label, fill string) bool {
	foreground, background, found := w.colourOf(1, label)
	return found && background == fill && foreground == rvDark
}

// rvOutlined reports whether the toolbar button label is an unfilled (grey on bar) button.
func (w *window) rvOutlined(label string) bool {
	foreground, background, found := w.colourOf(1, label)
	return found && background == rvBar && foreground == rvGrey
}

var rvPickerSelectedRe = regexp.MustCompile(`▌ (\S+)\s+cajex/`)

// rvPickerSelected is the owner whose row of the picker is selected.
func (w *window) rvPickerSelected() string {
	for _, line := range w.lines() {
		if found := rvPickerSelectedRe.FindStringSubmatch(line); found != nil {
			return found[1]
		}
	}
	return ""
}

// rvPick moves the picker's selection to owner and presses enter.
func (w *window) rvPick(owner string) {
	w.t.Helper()
	w.waitShows("Pick a worktree to review")
	w.waitFor("the picker to list "+owner, func() bool { return w.rvPickerSelected() != "" && w.rvHasLine("cajex/"+owner) })
	for i := 0; i < 10 && w.rvPickerSelected() != owner; i++ {
		before := w.rvPickerSelected()
		w.typeText("j")
		w.waitFor("the picker selection to move", func() bool { return w.rvPickerSelected() != before })
	}
	require.Equal(w.t, owner, w.rvPickerSelected(), "the picker should select %s", owner)
	w.enter()
}

// rvReview opens the Review page and reviews the Worktree of owner.
func (w *window) rvReview(owner string) {
	w.t.Helper()
	w.alt(3)
	w.rvPick(owner)
	w.waitTop("3 Review")
	w.waitFor("the toolbar to show "+owner, func() bool { return strings.Contains(w.rvToolbar(), owner+" ▾") })
}

// rvReviewFiles is rvReview for a worktree with Changes: it also waits for the first file to open.
func (w *window) rvReviewFiles(owner string) {
	w.t.Helper()
	w.rvReview(owner)
	w.waitFor("the first file to open", func() bool { return w.rvFileBar() != "" })
}

// rvMoveCursorTo presses j until the Current Line shows text.
func (w *window) rvMoveCursorTo(text string) {
	w.t.Helper()
	for i := 0; i < 60; i++ {
		if strings.Contains(w.rvCursorText(), text) {
			return
		}
		before, _ := w.rvCursorRow()
		w.typeText("j")
		w.waitFor("the Current Line to move", func() bool {
			y, ok := w.rvCursorRow()
			return ok && y != before
		})
	}
	w.t.Fatalf("the Current Line never reached %q\n--- screen ---\n%s\n--------------", text, w.text())
}

// rvStable waits until the screen stops changing (live refresh and loads are quiet).
func (w *window) rvStable() {
	w.t.Helper()
	previous := ""
	stableSince := time.Time{}
	w.waitFor("the screen to settle", func() bool {
		current := w.text()
		if current != previous {
			previous = current
			stableSince = time.Now()
			return false
		}
		return time.Since(stableSince) > 700*time.Millisecond
	})
}

// rvSplitRow reports whether one screen row shows old to the left of new.
func (w *window) rvSplitRow(old, new string) bool {
	for _, line := range w.lines()[rvDocTop : rvDocBottom+1] {
		o, n := strings.Index(line, old), strings.Index(line, new)
		if o >= 0 && n > o {
			return true
		}
	}
	return false
}

// rvUnifiedPair reports whether old is shown in one row and new right below it, in one column.
func (w *window) rvUnifiedPair(old, new string) bool {
	lines := w.lines()
	for y := rvDocTop; y < rvDocBottom; y++ {
		if strings.Contains(lines[y], old) && !strings.Contains(lines[y], new) &&
			strings.Contains(lines[y+1], new) && !strings.Contains(lines[y+1], old) {
			return true
		}
	}
	return false
}

// ---- US-01 -------------------------------------------------------------------------------------------------

func TestReview_US01_ChooseTheWorktree(t *testing.T) {
	// auth-worker: 3 changed files, 71 lines added, 2 removed; docs-writer: no Changes.
	pickerProject := func(t *testing.T) *rvProject {
		t.Helper()
		p := rvStart(t, "alpha", map[string]string{"a.txt": chBuild(10, nil, nil), "b.txt": chBuild(10, nil, nil)})
		p.worktree("auth-worker")
		p.worktree("docs-writer")
		p.write("auth-worker", "a.txt", chBuild(10, map[int]string{2: "two"}, nil))
		p.write("auth-worker", "b.txt", chBuild(10, map[int]string{2: "two"}, nil))
		p.write("auth-worker", "c.txt", chBuild(69, nil, nil))
		return p
	}

	t.Run("The picker shows by itself when nothing is chosen", func(t *testing.T) {
		p := pickerProject(t)
		w := p.window()

		w.alt(3)

		w.waitShows("Pick a worktree to review")
		w.rvWaitLine("auth-worker cajex/auth-worker 3 files +71 −2")
		w.rvWaitLine("docs-writer cajex/docs-writer no changes")
		w.waitShows("Only worktrees of alpha are listed.")
		assert.Contains(t, w.rvToolbar(), "Reviewing nothing yet")
		w.waitBottom("↑↓ choose · enter review · esc back")
	})

	t.Run("Choosing a Worktree in the picker", func(t *testing.T) {
		p := pickerProject(t)
		w := p.window()
		w.alt(3)
		w.waitShows("Pick a worktree to review")

		w.rvPick("auth-worker")

		w.waitFor("the toolbar to show the worktree", func() bool {
			return strings.Contains(w.rvToolbar(), "auth-worker ▾") && strings.Contains(w.rvToolbar(), "cajex/auth-worker → main")
		})
		w.waitFor("the first changed file to open", func() bool {
			return strings.Contains(w.rvFileBar(), "a.txt")
		})
		w.waitGone("Pick a worktree to review")
	})

	t.Run("w opens the picker again", func(t *testing.T) {
		p := pickerProject(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")

		w.typeText("w")

		w.waitShows("Pick a worktree to review")
		w.waitFor("auth-worker to be selected", func() bool { return w.rvPickerSelected() == "auth-worker" })
		w.escape()
		w.waitGone("Pick a worktree to review")
		assert.Contains(t, w.rvToolbar(), "auth-worker ▾")
		assert.Contains(t, w.rvFileBar(), "a.txt", "the review of auth-worker is unchanged")
	})

	t.Run("d on an agent tile opens that agent's Worktree", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "alpha")
		r := g.startRoot(t, "alpha", "r")
		g.sub(t, r, "auth-worker")
		w := openWindow(t, g.daemon)
		w.waitTile("auth-worker")
		w.waitTitle("auth-worker", "cajex/auth-worker")
		w.waitFocus("r")
		w.right() // the focus moves to the agent next to r: auth-worker
		w.waitFocus("auth-worker")

		w.typeText("d")

		w.waitFor("3 Review to be highlighted", func() bool {
			_, background, _ := w.colourOf(0, "3 Review")
			return background == wsAmber
		})
		w.waitFor("the toolbar to show auth-worker", func() bool { return strings.Contains(w.rvToolbar(), "auth-worker ▾") })
		assert.NotContains(t, w.text(), "Pick a worktree to review", "no picker is shown")
	})

	t.Run("A Worktree without Changes", func(t *testing.T) {
		p := pickerProject(t)
		w := p.window()

		w.rvReview("docs-writer")

		w.waitShows("No changes")
		w.rvWaitLine("Files · 0/0 viewed · 0 lines left")
	})

	t.Run("Switching project clears the page", func(t *testing.T) {
		alpha := rvStart(t, "alpha", map[string]string{"alpha-only.txt": "one\ntwo\n"})
		alpha.worktree("auth-worker")
		alpha.write("auth-worker", "alpha-only.txt", "one\nTWO\n")
		beta := rvAddProject(t, alpha.d, "beta", map[string]string{"beta-only.txt": "one\n"})
		beta.worktree("ui-worker")
		w := alpha.window()
		w.rvReviewFiles("auth-worker")
		w.rvWaitLine("alpha-only.txt")

		w.ctrlP()
		w.waitShows("Projects")
		w.typeText("be")
		w.enter()

		w.waitTop("beta ▾")
		w.waitShows("Pick a worktree to review")
		w.rvWaitLine("ui-worker cajex/ui-worker")
		w.waitShows("Only worktrees of beta are listed.")
		assert.NotContains(t, w.text(), "alpha-only.txt", "nothing of alpha is shown any more")
		assert.NotContains(t, w.text(), "auth-worker", "alpha's worktree is not listed")
	})

	t.Run("A project without Worktrees", func(t *testing.T) {
		p := rvStart(t, "alpha", nil)
		w := p.window()

		w.alt(3)

		w.waitShows("No worktrees in alpha yet.")
	})
}

// ---- US-02 -------------------------------------------------------------------------------------------------

func TestReview_US02_ToolbarAndRange(t *testing.T) {
	t.Run("The toolbar of a wide terminal", func(t *testing.T) {
		p := rvOnTimeout(t)
		w := p.window()

		w.rvReviewFiles("auth-worker")

		toolbar := w.rvToolbar()
		assert.Contains(t, toolbar, "auth-worker ▾ cajex/auth-worker → main")
		assert.Contains(t, toolbar, "scope All Committed Uncommitted │ view Split Unified │ whitespace Show Hide")
		w.waitFor("All, Split and Show to be filled", func() bool {
			return w.rvFilled("All", rvAmber) && w.rvFilled("Split", rvCyan) && w.rvFilled("Show", rvGrey)
		})
		assert.True(t, w.rvOutlined("Committed"), "Committed is grey")
		assert.True(t, w.rvOutlined("Uncommitted"), "Uncommitted is grey")
		assert.True(t, w.rvOutlined("Unified"), "Unified is grey")
		assert.True(t, w.rvOutlined("Hide"), "Hide is grey")
	})

	rangeProject := func(t *testing.T) *rvProject {
		t.Helper()
		p := rvStart(t, "alpha", map[string]string{"a.go": "one\ntwo\n", "b.go": "one\ntwo\n"})
		p.worktree("auth-worker")
		p.write("auth-worker", "a.go", "one\nTWO\n")
		p.commitAll("auth-worker", "change a.go")
		p.write("auth-worker", "b.go", "one\nTWO\n")
		return p
	}

	t.Run("All Changes hold committed and uncommitted files", func(t *testing.T) {
		p := rangeProject(t)
		w := p.window()

		w.rvReviewFiles("auth-worker")

		w.rvWaitList("a.go", "b.go")
		w.waitFor("All to be filled", func() bool { return w.rvFilled("All", rvAmber) })
	})

	t.Run("c shows committed Changes only, u uncommitted only", func(t *testing.T) {
		p := rangeProject(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.rvWaitList("a.go", "b.go")

		w.typeText("c")

		w.rvWaitListGone("b.go")
		w.rvWaitList("a.go")
		w.waitFor("Committed to be filled", func() bool { return w.rvFilled("Committed", rvAmber) })

		w.typeText("u")

		w.rvWaitListGone("a.go")
		w.rvWaitList("b.go")
		w.waitFor("Uncommitted to be filled", func() bool { return w.rvFilled("Uncommitted", rvAmber) })

		w.typeText("a")

		w.rvWaitList("a.go", "b.go")
		w.waitFor("All to be filled again", func() bool { return w.rvFilled("All", rvAmber) })
	})
}

// ---- US-03 -------------------------------------------------------------------------------------------------

const (
	rvOldTimeout = "− var timeout = 30"
	rvNewTimeout = "+ var timeout = 60"
)

func TestReview_US03_LayoutFollowsWidth(t *testing.T) {
	t.Run("Split view at 160 columns", func(t *testing.T) {
		p := rvOnTimeout(t)
		w := p.window()

		w.rvReviewFiles("auth-worker")

		w.waitFor("old on the left and new on the right", func() bool { return w.rvSplitRow(rvOldTimeout, rvNewTimeout) })
		w.rvWaitDoc(`\s3 − var timeout = 30\s+│\s+3 \+ var timeout = 60`)
		w.waitFor("Split to be filled", func() bool { return w.rvFilled("Split", rvCyan) })
	})

	t.Run("s switches to the unified view", func(t *testing.T) {
		p := rvOnTimeout(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.waitFor("the split view", func() bool { return w.rvSplitRow(rvOldTimeout, rvNewTimeout) })

		w.typeText("s")

		w.waitFor("removed above added in one column", func() bool { return w.rvUnifiedPair(rvOldTimeout, rvNewTimeout) })
		w.rvWaitDoc(`\s3 − var timeout = 30`)
		w.rvWaitDoc(`\s3 \+ var timeout = 60`)
		w.waitFor("Unified to be filled", func() bool { return w.rvFilled("Unified", rvCyan) })

		w.typeText("s")

		w.waitFor("the split view again", func() bool { return w.rvSplitRow(rvOldTimeout, rvNewTimeout) })
		w.waitFor("Split to be filled again", func() bool { return w.rvFilled("Split", rvCyan) })
	})

	t.Run("119 columns is unified automatically", func(t *testing.T) {
		p := rvOnTimeout(t)
		w := openWindowSized(t, p.d, 119, 46)

		w.rvReviewFiles("auth-worker")

		w.waitFor("the unified view", func() bool { return w.rvUnifiedPair(rvOldTimeout, rvNewTimeout) })
		w.waitFor("the toolbar to explain", func() bool { return strings.Contains(w.rvToolbar(), "auto: terminal is 119 cols") })

		w.typeText("s")

		w.waitBottom("split needs 120 columns")
		assert.True(t, w.rvUnifiedPair(rvOldTimeout, rvNewTimeout), "s keeps the unified view")
	})

	t.Run("120 columns is split", func(t *testing.T) {
		p := rvOnTimeout(t)
		w := openWindowSized(t, p.d, 120, 46)

		w.rvReviewFiles("auth-worker")

		w.waitFor("the split view", func() bool { return w.rvSplitRow(rvOldTimeout, rvNewTimeout) })
		assert.NotContains(t, w.rvToolbar(), "auto: terminal is")
	})

	t.Run("The view follows a resize", func(t *testing.T) {
		p := rvOnTimeout(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.waitFor("the split view", func() bool { return w.rvSplitRow(rvOldTimeout, rvNewTimeout) })

		w.resize(100, 46)

		w.waitFor("the unified view at 100 columns", func() bool {
			return w.rvUnifiedPair(rvOldTimeout, rvNewTimeout) && !w.rvSplitRow(rvOldTimeout, rvNewTimeout)
		})

		w.resize(160, 46)

		w.waitFor("the split view at 160 columns", func() bool { return w.rvSplitRow(rvOldTimeout, rvNewTimeout) })
	})
}

// ---- US-04 -------------------------------------------------------------------------------------------------

func TestReview_US04_ReadingQuality(t *testing.T) {
	t.Run("Only the changed word carries the strong band", func(t *testing.T) {
		p := rvOnTimeout(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.waitFor("the split view", func() bool { return w.rvSplitRow(rvOldTimeout, rvNewTimeout) })

		oldLine := w.rvFirst("timeout = 30")
		newLine := w.rvFirst("timeout = 60")

		assert.Equal(t, rvSoftRed, w.rvBg(oldLine.x, oldLine.y), "the old line has the soft red band")
		assert.Equal(t, rvSoftRed, w.rvBg(oldLine.x+8, oldLine.y), "the = of the old line has the soft red band")
		assert.Equal(t, rvStrongRed, w.rvBg(oldLine.x+10, oldLine.y), "3 of 30 carries the strong red band")
		assert.Equal(t, rvStrongRed, w.rvBg(oldLine.x+11, oldLine.y), "0 of 30 carries the strong red band")
		assert.Equal(t, rvText, w.rvFg(oldLine.x+10, oldLine.y), "a Changed Word has the plain text colour")
		assert.Equal(t, rvText, w.rvFg(newLine.x+10, newLine.y), "a Changed Word has the plain text colour")
		assert.Equal(t, rvSoftGreen, w.rvBg(newLine.x, newLine.y), "the new line has the soft green band")
		assert.Equal(t, rvSoftGreen, w.rvBg(newLine.x+8, newLine.y), "the = of the new line has the soft green band")
		assert.Equal(t, rvStrongGreen, w.rvBg(newLine.x+10, newLine.y), "6 of 60 carries the strong green band")
		assert.Equal(t, rvStrongGreen, w.rvBg(newLine.x+11, newLine.y), "0 of 60 carries the strong green band")
	})

	t.Run("A Go file is coloured and the bands stay distinct", func(t *testing.T) {
		var old strings.Builder
		old.WriteString("package a\n\n// old comment about login\n")
		for i := 4; i <= 30; i++ {
			fmt.Fprintf(&old, "var v%d = %d\n", i, i)
		}
		var updated strings.Builder
		updated.WriteString("package a\n\n")
		for i := 4; i <= 30; i++ {
			fmt.Fprintf(&updated, "var v%d = %d\n", i, i)
		}
		updated.WriteString("// Login checks the token.\nfunc Login() string {\n\treturn \"ok\"\n}\n")
		p := rvFiles(t, map[string]string{"a.go": old.String()}, map[string]string{"a.go": updated.String()})
		w := p.window()

		w.rvReviewFiles("auth-worker")

		w.rvWaitDoc(`func Login`)
		w.rvWaitDoc(`old comment`)
		// colours are read once they settle (within 5 s); the asserts below name what is wrong when they do not
		coloured := func() bool {
			removed, keyword, comment := w.rvFindDoc("old comment"), w.rvFindDoc("func Login"), w.rvFindDoc("Login checks")
			return len(removed) > 0 && len(keyword) > 0 && len(comment) > 0 &&
				w.rvFg(removed[0].x, removed[0].y) == rvComment && w.rvFg(keyword[0].x, keyword[0].y) == rvKeyword &&
				w.rvFg(comment[0].x, comment[0].y) == rvComment
		}
		for deadline := time.Now().Add(wsShowsWithin); time.Now().Before(deadline) && !coloured(); {
			time.Sleep(50 * time.Millisecond)
		}
		removed := w.rvFirst("old comment")
		assert.Equal(t, rvComment, w.rvFg(removed.x, removed.y), "a comment is coloured as a comment")
		assert.Equal(t, rvSoftRed, w.rvBg(removed.x, removed.y), "a removed line keeps its red background")
		keyword := w.rvFirst("func Login")
		assert.Equal(t, rvKeyword, w.rvFg(keyword.x, keyword.y), "a keyword has its colour")
		assert.Equal(t, rvSoftGreen, w.rvBg(keyword.x, keyword.y), "an added line keeps its green background")
		text := w.rvFirst(`"ok"`)
		assert.Equal(t, rvString, w.rvFg(text.x+1, text.y), "a string has its colour")
		assert.Equal(t, rvSoftGreen, w.rvBg(text.x+1, text.y), "the string sits on the green background")
		comment := w.rvFirst("Login checks")
		assert.Equal(t, rvComment, w.rvFg(comment.x, comment.y), "an added comment has the comment colour")
		assert.Equal(t, rvSoftGreen, w.rvBg(comment.x, comment.y), "the added comment sits on the green background")
		assert.NotEqual(t, w.rvFg(keyword.x, keyword.y), w.rvFg(text.x+1, text.y), "keywords and strings differ")
		assert.NotEqual(t, w.rvFg(text.x+1, text.y), w.rvFg(comment.x, comment.y), "strings and comments differ")
	})

	t.Run("Line numbers on both sides and a blank side for an added line", func(t *testing.T) {
		p := rvFiles(t,
			map[string]string{"a.txt": chBuild(9, map[int]string{5: "one"}, nil)},
			map[string]string{"a.txt": chBuild(9, map[int]string{5: "uno"}, map[int][]string{5: {"dos"}})})
		w := p.window()

		w.rvReviewFiles("auth-worker")

		w.rvWaitDoc(`\s5 − one\s+│\s+5 \+ uno`)
		w.rvWaitDoc(`│\s+6 \+ dos`)
		var blankLeft bool
		for y := rvDocTop; y <= rvDocBottom; y++ {
			if regexp.MustCompile(`│\s+6 \+ dos`).MatchString(w.lines()[y]) {
				inner := w.width - rvListWidth(w.width) - 2
				leftWidth := (inner - 1) / 2
				left := strings.Join(w.cells()[y][rvListWidth(w.width)+1:rvListWidth(w.width)+1+leftWidth], "")
				blankLeft = strings.TrimSpace(left) == ""
			}
		}
		assert.True(t, blankLeft, "the left side of the second added line is blank")
	})

	foldProject := func(t *testing.T, lines int, overrides map[int]string, insertAfter map[int][]string) *rvProject {
		t.Helper()
		return rvFiles(t, map[string]string{"a.txt": chBuild(lines, nil, nil)}, map[string]string{"a.txt": chBuild(lines, overrides, insertAfter)})
	}
	linePattern := func(n int) string { return fmt.Sprintf(`\bline %d\b`, n) }

	t.Run("A long unchanged stretch is folded", func(t *testing.T) {
		p := foldProject(t, 52, map[int]string{5: "FIVE", 46: "FORTY-SIX"}, nil)
		w := p.window()

		w.rvReviewFiles("auth-worker")

		w.rvWaitDoc(`⋯ 34 unchanged lines · enter to expand`)
		for _, n := range []int{6, 7, 8, 43, 44, 45} {
			assert.True(t, w.rvDocShows(linePattern(n)), "line %d is shown next to a change", n)
		}
		for n := 9; n <= 42; n++ {
			assert.False(t, w.rvDocShows(linePattern(n)), "line %d is folded", n)
		}
	})

	t.Run("Enter expands a fold", func(t *testing.T) {
		// line 5 becomes two lines, so the old and the new numbers differ below it
		p := foldProject(t, 52, map[int]string{5: "FIVE", 46: "FORTY-SIX"}, map[int][]string{5: {"FIVE B"}})
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.rvWaitDoc(`⋯ 34 unchanged lines · enter to expand`)
		w.rvMoveCursorTo("⋯ 34 unchanged lines")

		w.enter()

		w.rvWaitNoDoc(`⋯ 34 unchanged lines`)
		w.rvWaitDoc(`\b9 +line 9\b.*│.*\b10 +line 9\b`)
		w.rvWaitDoc(`\b30 +line 30\b.*│.*\b31 +line 30\b`)
	})

	t.Run("A short unchanged stretch is not folded", func(t *testing.T) {
		p := foldProject(t, 22, map[int]string{10: "TEN", 17: "SEVENTEEN"}, nil)
		w := p.window()

		w.rvReviewFiles("auth-worker")

		w.rvWaitDoc(`\bSEVENTEEN\b`)
		for n := 11; n <= 16; n++ {
			assert.True(t, w.rvDocShows(linePattern(n)), "line %d is shown", n)
		}
		assert.NotContains(t, w.text(), "unchanged lines", "there is no fold")
	})

	t.Run("Unchanged lines before the first change are folded", func(t *testing.T) {
		p := foldProject(t, 18, map[int]string{15: "FIFTEEN"}, nil)
		w := p.window()

		w.rvReviewFiles("auth-worker")

		w.waitFor("the fold to open the changes area", func() bool {
			return strings.Contains(w.rvChanges(rvDocTop), "⋯ 11 unchanged lines · enter to expand")
		})
		for _, n := range []int{12, 13, 14} {
			assert.True(t, w.rvDocShows(linePattern(n)), "line %d is shown before the change", n)
		}
		assert.False(t, w.rvDocShows(linePattern(11)), "line 11 is folded")
	})

	t.Run("A long line is cut and can be scrolled sideways", func(t *testing.T) {
		long := "HEAD" + strings.Repeat("0123456789", 18) + "012345678" + "TAILEND" // 200 characters
		require.Len(t, long, 200)
		p := rvFiles(t, map[string]string{"a.txt": "one\ntwo\n"}, map[string]string{"a.txt": "one\ntwo\n" + long + "\n"})
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.rvWaitDoc(`HEAD`)
		row := w.rvFirst("HEAD").y
		cutAtEnd := func() bool {
			for _, point := range w.rvFind("›", row, row) {
				if point.x > 100 && w.rvFg(point.x, point.y) == rvAmber {
					return true
				}
			}
			return false
		}
		cutAtStart := func() bool {
			for _, point := range w.rvFind("‹", row, row) {
				if point.x > 100 && w.rvFg(point.x, point.y) == rvAmber {
					return true
				}
			}
			return false
		}
		assert.True(t, cutAtEnd(), "the line ends at the edge of its side with an amber ›")
		assert.False(t, cutAtStart(), "there is no ‹ before moving")

		presses := 0
		w.right()
		presses++
		w.waitFor("an amber ‹ at the start of the line", cutAtStart)
		for !strings.Contains(w.lines()[row], "TAILEND") && presses < 40 {
			w.right()
			presses++
			time.Sleep(60 * time.Millisecond)
		}
		w.waitFor("the end of the line to be visible", func() bool { return strings.Contains(w.lines()[row], "TAILEND") })
		assert.True(t, cutAtStart(), "the line starts with an amber ‹")

		for i := 0; i < presses; i++ {
			w.raw("\x1b[D")
			time.Sleep(60 * time.Millisecond)
		}
		w.waitFor("the ‹ to be gone", func() bool { return !cutAtStart() && cutAtEnd() })
		assert.Contains(t, w.lines()[row], "HEAD", "the line starts at its beginning again")
	})

	t.Run("Whitespace hidden turns a re-indented line into no change", func(t *testing.T) {
		oldFile, newFile := chReindentSeed()
		p := rvFiles(t, map[string]string{"a.go": oldFile}, map[string]string{"a.go": newFile})
		w := p.window()
		w.rvReviewFiles("auth-worker")

		w.typeText("i")

		w.waitFor("Hide to be filled", func() bool { return w.rvFilled("Hide", rvGrey) && w.rvOutlined("Show") })
		w.waitShows("only whitespace changed · press i to show it")
		w.rvWaitList("whitespace only")
	})
}

// ---- US-05 -------------------------------------------------------------------------------------------------

// rvThreeFiles: f1.txt, f2.txt and f3.txt, two changes each (lines 5 and 30 of 40).
func rvThreeFiles(t *testing.T) *rvProject {
	t.Helper()
	seed := map[string]string{}
	changed := map[string]string{}
	for _, name := range []string{"f1", "f2", "f3"} {
		seed[name+".txt"] = chBuild(40, nil, nil)
		changed[name+".txt"] = chBuild(40, map[int]string{5: name + " change A", 30: name + " change B"}, nil)
	}
	return rvFiles(t, seed, changed)
}

func TestReview_US05_MovingThroughChanges(t *testing.T) {
	t.Run("n continues into the next file", func(t *testing.T) {
		p := rvThreeFiles(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.rvWaitFile("f1.txt")
		w.typeText("n")
		w.waitFor("the first change of file 1", func() bool { return strings.Contains(w.rvCursorText(), "f1 change A") })
		w.typeText("n")
		w.waitFor("the last change of file 1", func() bool { return strings.Contains(w.rvCursorText(), "f1 change B") })

		w.typeText("n")

		w.rvWaitFile("f2.txt")
		w.waitFor("the first change of file 2", func() bool { return strings.Contains(w.rvCursorText(), "f2 change A") })

		w.typeText("N")

		w.rvWaitFile("f1.txt")
		w.waitFor("the last change of file 1 again", func() bool { return strings.Contains(w.rvCursorText(), "f1 change B") })
	})

	t.Run("n after the last change of the last file", func(t *testing.T) {
		p := rvThreeFiles(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.typeText("]")
		w.rvWaitFile("f2.txt")
		w.typeText("]")
		w.rvWaitFile("f3.txt")
		w.typeText("n")
		w.waitFor("the first change", func() bool { return strings.Contains(w.rvCursorText(), "f3 change A") })
		w.typeText("n")
		w.waitFor("the last change", func() bool { return strings.Contains(w.rvCursorText(), "f3 change B") })

		w.typeText("n")

		w.waitBottom("no more changes")
		assert.Contains(t, w.rvFileBar(), "f3.txt", "nothing moves")
		assert.Contains(t, w.rvCursorText(), "f3 change B", "the current line stays")
	})

	t.Run("] and [ move between files", func(t *testing.T) {
		p := rvThreeFiles(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.rvWaitFile("f1.txt")

		w.typeText("]")

		w.rvWaitFile("f2.txt")
		w.waitFor("file 2 to be selected in the list", func() bool { return strings.Contains(w.rvListSelected(), "f2.txt") })

		w.typeText("[")

		w.rvWaitFile("f1.txt")
		w.waitFor("file 1 to be selected in the list", func() bool { return strings.Contains(w.rvListSelected(), "f1.txt") })
	})

	t.Run("tab moves the focus between the file list and the changes", func(t *testing.T) {
		p := rvThreeFiles(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		listCorner := func() string { return w.rvFg(0, 2) }
		changesCorner := func() string { return w.rvFg(rvListWidth(w.width), 2) }
		w.waitFor("the changes area to have the amber border", func() bool { return changesCorner() == rvAmber })
		assert.NotEqual(t, rvAmber, listCorner(), "the file list border is not amber")

		w.tab()

		w.waitFor("the file list to have the amber border", func() bool { return listCorner() == rvAmber })
		assert.NotEqual(t, rvAmber, changesCorner(), "the changes border is no longer amber")

		w.typeText("j")

		w.waitFor("the next file to be selected", func() bool { return strings.Contains(w.rvListSelected(), "f2.txt") })
		w.rvWaitFile("f2.txt")
	})

	t.Run("The bottom line lists the keys of the focused part", func(t *testing.T) {
		p := rvThreeFiles(t)
		w := p.window()

		w.rvReviewFiles("auth-worker")

		w.waitBottom("w worktree · j/k scroll · n/N next/prev change · ]/[ next/prev file · v viewed · " +
			"s split/unified · a/c/u scope · i whitespace · / search · tab files ⇄ diff")
	})
}

// ---- US-06 -------------------------------------------------------------------------------------------------

// rvSearchProject: three added lines holding "token" after line 5, and a later change on line 35.
func rvSearchProject(t *testing.T) *rvProject {
	t.Helper()
	return rvFiles(t,
		map[string]string{"a.txt": chBuild(40, nil, nil)},
		map[string]string{"a.txt": chBuild(40, map[int]string{35: "later change"}, map[int][]string{5: {"access token", "refresh token", "session token"}})})
}

func (w *window) rvSearch(query string) {
	w.t.Helper()
	w.typeText("/")
	w.typeText(query)
	w.enter()
	// The search counts matches while it is typed, so the count alone does not say enter has arrived; a key sent
	// past the terminal's input (escape) could otherwise overtake it. The kept search's hints do say so.
	w.waitBottom("n/N next match")
}

func TestReview_US06_Search(t *testing.T) {
	t.Run("Searching marks every match", func(t *testing.T) {
		p := rvSearchProject(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.rvWaitDoc(`session token`)

		w.rvSearch("token")

		w.waitFor("the search line", func() bool {
			return strings.Contains(w.rvSearchLine(), "/token match 1 of 3 · n next · N previous · esc close")
		})
		matches := w.rvFindDoc("token")
		require.Len(t, matches, 3, "token is on 3 shown lines")
		for i, match := range matches {
			want := rvSearch
			if i == 0 {
				want = rvSearchCurrent
			}
			for offset := 0; offset < len("token"); offset++ {
				assert.Equal(t, want, w.rvBg(match.x+offset, match.y), "match %d carries the search mark", i+1)
				assert.Equal(t, rvText, w.rvFg(match.x+offset, match.y), "match %d has the plain text colour", i+1)
			}
		}
		assert.Contains(t, w.rvCursorText(), "access token", "the current line is the first match")
	})

	t.Run("n and N move between matches", func(t *testing.T) {
		p := rvSearchProject(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.rvWaitDoc(`session token`)
		w.rvSearch("token")
		w.waitFor("match 1", func() bool { return strings.Contains(w.rvSearchLine(), "match 1 of 3") })

		w.typeText("n")
		w.waitFor("match 2", func() bool { return strings.Contains(w.rvSearchLine(), "match 2 of 3") })
		w.typeText("n")
		w.waitFor("match 3", func() bool { return strings.Contains(w.rvSearchLine(), "match 3 of 3") })
		w.typeText("N")

		w.waitFor("match 2 again", func() bool { return strings.Contains(w.rvSearchLine(), "match 2 of 3") })
		assert.Contains(t, w.rvCursorText(), "refresh token", "the current line follows the match")
	})

	t.Run("Keys type into the search line", func(t *testing.T) {
		p := rvSearchProject(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.typeText("/")
		w.waitFor("the search line to open", func() bool { return strings.Contains(w.rvSearchLine(), "/") })

		w.typeText("q")

		w.typeText("w") // keys are handled in order: once "w" shows, the q before it was typed, not obeyed

		w.waitFor("the search line to show /qw", func() bool { return strings.Contains(w.rvSearchLine(), "/qw") })
		assert.False(t, w.closed(), "the window does not quit")
	})

	t.Run("esc closes the search", func(t *testing.T) {
		p := rvSearchProject(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.rvWaitDoc(`session token`)
		w.rvSearch("token")
		w.waitFor("the search marks", func() bool { return strings.Contains(w.rvSearchLine(), "match 1 of 3") })

		w.escape()

		w.waitFor("the search line to go", func() bool { return !strings.Contains(w.rvSearchLine(), "/token") })
		w.waitFor("the search marks to go", func() bool {
			for _, match := range w.rvFindDoc("token") {
				if bg := w.rvBg(match.x, match.y); bg == rvSearch || bg == rvSearchCurrent {
					return false
				}
			}
			return true
		})

		w.typeText("n")

		w.waitFor("n to move to the next change", func() bool { return strings.Contains(w.rvCursorText(), "later change") })
		assert.NotContains(t, w.rvSearchLine(), "match", "n no longer searches")
	})

	t.Run("A match inside a fold is found and its fold opens", func(t *testing.T) {
		p := rvFiles(t, map[string]string{"a.txt": chBuild(52, nil, nil)}, map[string]string{"a.txt": chBuild(52, map[int]string{5: "FIVE", 46: "FORTY-SIX"}, nil)})
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.rvWaitDoc(`⋯ 34 unchanged lines · enter to expand`)

		w.rvSearch("line 20")

		w.waitFor("match 1 of 1", func() bool { return strings.Contains(w.rvSearchLine(), "match 1 of 1") })
		w.rvWaitNoDoc(`⋯ 34 unchanged lines`)
		w.waitFor("the current line to be line 20", func() bool { return strings.Contains(w.rvCursorText(), "line 20") })
	})

	t.Run("A search without matches", func(t *testing.T) {
		p := rvSearchProject(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")

		w.rvSearch("zzz")

		w.waitFor("no matches", func() bool { return strings.Contains(w.rvSearchLine(), "no matches") })
	})
}

// ---- US-07 -------------------------------------------------------------------------------------------------

func TestReview_US07_FilesAndViewedMarks(t *testing.T) {
	t.Run("Each kind of change has its letter", func(t *testing.T) {
		css := "a {\n  color: red;\n}\nb {\n  color: blue;\n}\nc {\n  margin: 0;\n}\nd {\n  padding: 0;\n}\n"
		p := rvStart(t, "alpha", map[string]string{
			"web/forecast/gone.txt": "g1\ng2\ng3\ng4\n",
			"web/forecast/old.css":  css,
			"web/forecast/logo.png": chBinary(2000, 1),
		})
		p.worktree("auth-worker")
		p.remove("auth-worker", "web/forecast/gone.txt")
		p.write("auth-worker", "web/forecast/added.go", "package forecast\n\nvar added = 1\n")
		p.git("auth-worker", "mv", "web/forecast/old.css", "web/forecast/card.css")
		p.write("auth-worker", "web/forecast/card.css", strings.Replace(css, "color: red", "color: green", 1))
		p.write("auth-worker", "web/forecast/logo.png", chBinary(2100, 2))
		p.commitAll("auth-worker", "forecast")
		w := p.window()

		w.rvReviewFiles("auth-worker")

		w.rvWaitList("▾ web/forecast/", "A added.go +3 −0", "D gone.txt +0 −4", "R old.css → card.css", "B logo.png binary")
	})

	viewedProject := func(t *testing.T) *rvProject {
		t.Helper()
		seed := map[string]string{"login.go": chBuild(30, nil, nil)}
		changed := map[string]string{}
		overrides := map[int]string{3: "line three", 4: "line four"}
		extra := make([]string, 0, 38)
		for i := 1; i <= 38; i++ {
			extra = append(extra, fmt.Sprintf("added %d", i))
		}
		changed["login.go"] = chBuild(30, overrides, map[int][]string{30: extra}) // +40 −2
		for i := 1; i <= 6; i++ {
			name := fmt.Sprintf("m%d.go", i)
			seed[name] = "one\n"
			changed[name] = "one\ntwo\n"
		}
		return rvFiles(t, seed, changed)
	}

	t.Run("v ticks the open file", func(t *testing.T) {
		p := viewedProject(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.rvWaitFile("login.go")
		w.rvWaitTitle("0/7", 48)
		w.rvWaitList("login.go +40 −2")

		w.typeText("v")

		w.rvWaitTitle("1/7", 6) // 42 lower than before
		row, y, _ := w.rvListRow("login.go")
		assert.Contains(t, row, "✓", "the row of login.go shows the tick")
		other, otherY, _ := w.rvListRow("m1.go")
		nameX := strings.Index(w.lines()[y], "login.go")
		otherX := strings.Index(w.lines()[otherY], "m1.go")
		assert.NotEqual(t, w.rvFg(utf8.RuneCountInString(w.lines()[y][:nameX]), y), w.rvFg(utf8.RuneCountInString(w.lines()[otherY][:otherX]), otherY),
			"the viewed row is dimmed (%q vs %q)", row, other)
		w.waitFor("the file bar to say viewed", func() bool { return strings.Contains(w.rvFileBar(), "✓ viewed (v)") })

		w.typeText("v")

		w.rvWaitTitle("0/7", 48)
		w.waitFor("the file bar to say not viewed", func() bool { return strings.Contains(w.rvFileBar(), "□ viewed (v)") })
		row, _, _ = w.rvListRow("login.go")
		assert.NotContains(t, row, "✓", "the tick is gone")
	})

	t.Run("An edit by the agent withdraws the tick", func(t *testing.T) {
		p := viewedProject(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.rvWaitFile("login.go")
		w.typeText("v")
		w.rvWaitList("Files · 1/7 viewed")

		p.write("auth-worker", "login.go", chBuild(30, map[int]string{3: "line three", 4: "line four", 10: "edited by the agent"}, nil))

		w.rvWaitList("changed since viewed")
		w.rvWaitList("Files · 0/7 viewed")
		note := w.rvFind("changed since viewed", 3, w.height-3)
		require.NotEmpty(t, note)
		assert.Equal(t, rvAmber, w.rvFg(note[0].x, note[0].y), "the note is amber")
		row, _, _ := w.rvListRow("login.go")
		assert.NotContains(t, row, "✓", "the tick is gone")
	})

	t.Run("A large file needs confirming", func(t *testing.T) {
		var sum strings.Builder
		for i := 1; i <= 5001; i++ {
			fmt.Fprintf(&sum, "h1:%06d\n", i)
		}
		p := rvFiles(t, map[string]string{"z.txt": "one\n"}, map[string]string{"go.sum": sum.String(), "z.txt": "one\ntwo\n"})

		t.Run("the screen asks first", func(t *testing.T) {
			w := p.window()
			w.rvReviewFiles("auth-worker")
			w.waitShows("This file changed 5001 lines.")
			w.rvWaitArea("enter open anyway")
			w.rvWaitArea("] next file")
			w.rvWaitList("large · confirm to open")
			note := w.rvFind("large · confirm to open", 3, w.height-3)
			require.NotEmpty(t, note)
			assert.Equal(t, rvAmber, w.rvFg(note[0].x, note[0].y), "the note is amber")

			w.enter()

			w.rvWaitDoc(`h1:000001`)
			w.rvWaitNoDoc(`This file changed 5001 lines`)
		})

		t.Run("] opens the next file instead", func(t *testing.T) {
			w := p.window()
			w.rvReviewFiles("auth-worker")
			w.waitShows("This file changed 5001 lines.")

			w.typeText("]")

			w.rvWaitFile("z.txt")
			w.waitGone("This file changed 5001 lines.")
		})
	})

	t.Run("Special files explain themselves", func(t *testing.T) {
		content := "alpha\nbeta\ngamma\ndelta\n"
		p := rvStart(t, "alpha", map[string]string{"a_old.txt": content, "b.bin": chBinary(12698, 1)})
		p.worktree("auth-worker")
		p.git("auth-worker", "mv", "a_old.txt", "a_new.txt")
		p.write("auth-worker", "b.bin", chBinary(13414, 2))
		p.commitAll("auth-worker", "rename and rebuild")
		w := p.window()

		w.rvReviewFiles("auth-worker")

		w.rvWaitFile("a_new.txt")
		w.waitShows("renamed, content unchanged")

		w.typeText("]")

		w.rvWaitFile("b.bin")
		w.waitShows("binary file changed (12.4 KB → 13.1 KB), no line view")
	})
}

// ---- US-08 -------------------------------------------------------------------------------------------------

func TestReview_US08_LiveAndReadOnly(t *testing.T) {
	t.Run("Lines added further down keep the reader's place", func(t *testing.T) {
		p := rvFiles(t,
			map[string]string{"login.go": chBuild(400, nil, nil)},
			map[string]string{"login.go": chBuild(400, map[int]string{120: "CHANGED 120"}, nil)})
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.rvWaitList("login.go +1 −1")
		w.typeText("n")
		w.waitFor("the current line on new line 120", func() bool { return strings.Contains(w.rvCursorText(), "CHANGED 120") })
		before, _ := w.rvCursorRow()

		p.write("auth-worker", "login.go", chBuild(400, map[int]string{120: "CHANGED 120"}, map[int][]string{300: {"extra one", "extra two"}}))

		w.rvWaitList("login.go +3 −1")
		time.Sleep(600 * time.Millisecond)
		after, ok := w.rvCursorRow()
		require.True(t, ok, "there is a current line")
		assert.Equal(t, before, after, "the current line is at the same place on screen")
		assert.Contains(t, w.rvCursorText(), "CHANGED 120", "the current line is still new line 120")
	})

	deleted := func(name string, seedFile bool) {
		t.Run(name, func(t *testing.T) {
			seed := map[string]string{"z.go": "one\n"}
			if seedFile {
				seed["login.go"] = chBuild(10, nil, nil)
			}
			p := rvStart(t, "alpha", seed)
			p.worktree("auth-worker")
			p.write("auth-worker", "login.go", chBuild(10, map[int]string{4: "changed"}, nil))
			p.write("auth-worker", "z.go", "one\ntwo\n")
			w := p.window()
			w.rvReviewFiles("auth-worker")
			w.rvWaitFile("login.go")
			w.rvWaitDoc(`changed`)

			p.remove("auth-worker", "login.go")

			w.waitShows("deleted while you were reading · ] next file")
			assert.Contains(t, w.rvFileBar(), "login.go", "the file stays on screen")
		})
	}
	deleted("The open file is deleted by the agent", true)
	deleted("The open file leaves the Changes altogether", false)

	t.Run("A new file appears unviewed", func(t *testing.T) {
		seed := map[string]string{"a.go": "one\n", "b.go": "one\n", "c.go": "one\n"}
		p := rvFiles(t, seed, map[string]string{"a.go": "one\ntwo\n", "b.go": "one\ntwo\n", "c.go": "one\ntwo\n"})
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.rvWaitList("Files · 0/3 viewed")

		p.write("auth-worker", "d.go", "package d\n")

		w.rvWaitList("d.go", "Files · 0/4 viewed")
		row, _, _ := w.rvListRow("d.go")
		assert.NotContains(t, row, "✓", "the new file is not ticked")
	})

	t.Run("The page changes nothing", func(t *testing.T) {
		p := rvOnTimeout(t)
		w := p.window()
		w.rvReviewFiles("auth-worker")
		w.waitFor("the split view", func() bool { return w.rvSplitRow(rvOldTimeout, rvNewTimeout) })
		worktreeBefore := chSnapshot(t, p.dirs["auth-worker"])
		repoBefore := chSnapshot(t, p.repo)

		for _, key := range []string{"m", "x", "d", "f", "e", "r", "y", "z"} {
			w.typeText(key)
			time.Sleep(60 * time.Millisecond)
		}
		time.Sleep(800 * time.Millisecond)

		assert.Equal(t, worktreeBefore, chSnapshot(t, p.dirs["auth-worker"]), "the worktree's files, branch and commits are unchanged")
		assert.Equal(t, repoBefore, chSnapshot(t, p.repo), "the project folder is unchanged")
		assert.Contains(t, w.rvToolbar(), "auth-worker ▾", "the review goes on")
		assert.False(t, w.closed())
	})
}

// ---- golden views (ARCH §7) --------------------------------------------------------------------------------

// rvGoldenProject: one Go file whose changes cover a timeout 30 → 60, a 2-for-1 change, a long added line and 40
// unchanged lines between the first two changes.
func rvGoldenProject(t *testing.T) *rvProject {
	t.Helper()
	var oldFile, newFile strings.Builder
	oldLines := []string{"package auth", "", `import "time"`, "", "var timeout = 30", "", "func Login(user string) bool {", `    if user == "" {`}
	for n := 9; n <= 45; n++ {
		oldLines = append(oldLines, fmt.Sprintf("    check(%d)", n))
	}
	oldLines = append(oldLines, "    return verify(user)", "}", "", "func Logout(user string) {", "    forget(user)", "}", "// end of file")
	require.Len(t, oldLines, 52)
	for _, line := range oldLines {
		oldFile.WriteString(line + "\n")
	}
	for i, line := range oldLines {
		switch i + 1 {
		case 5:
			line = "var timeout = 60"
		case 46:
			newFile.WriteString("    ok := verify(user)\n    return ok\n")
			continue
		}
		newFile.WriteString(line + "\n")
	}
	newFile.WriteString("// " + strings.Repeat("abcdefghij", 19) + "klmnopq\n")
	p := rvStart(t, "alpha", map[string]string{"auth/login.go": oldFile.String()})
	p.worktree("auth-worker")
	p.write("auth-worker", "auth/login.go", newFile.String())
	return p
}

// rvCompareGolden compares the page area (toolbar down to the panes' bottom border; the top bar and the bottom line
// belong to the frame) with testdata/review/<name>, or rewrites it under -update.
func rvCompareGolden(t *testing.T, w *window, name string) {
	t.Helper()
	lines := w.lines()
	got := strings.Join(lines[1:len(lines)-1], "\n") + "\n"
	path := filepath.Join("testdata", "review", name)
	if *rvUpdate {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err, "the golden file is part of the spec")
	if string(want) != got {
		wantLines, gotLines := strings.Split(string(want), "\n"), strings.Split(got, "\n")
		for i := 0; i < len(wantLines) || i < len(gotLines); i++ {
			var wantLine, gotLine string
			if i < len(wantLines) {
				wantLine = wantLines[i]
			}
			if i < len(gotLines) {
				gotLine = gotLines[i]
			}
			if wantLine != gotLine {
				t.Errorf("%s line %d differs\n want: %q\n  got: %q", name, i+1, wantLine, gotLine)
			}
		}
		t.Fatalf("the screen differs from %s\n--- screen ---\n%s\n--------------", path, got)
	}
}

func TestReview_Golden(t *testing.T) {
	t.Run("split view at 160 x 46", func(t *testing.T) {
		p := rvGoldenProject(t)
		w := openWindowSized(t, p.d, 160, 46)
		w.rvReviewFiles("auth-worker")
		w.rvWaitDoc(`⋯ 34 unchanged lines`)
		w.rvWaitDoc(`HEAD|abcdefghij`)
		w.rvStable()

		rvCompareGolden(t, w, "split-160.golden")
	})

	t.Run("unified view at 112 x 46", func(t *testing.T) {
		p := rvGoldenProject(t)
		w := openWindowSized(t, p.d, 112, 46)
		w.rvReviewFiles("auth-worker")
		w.rvWaitDoc(`⋯ 34 unchanged lines`)
		w.rvWaitDoc(`abcdefghij`)
		w.rvStable()

		rvCompareGolden(t, w, "unified-112.golden")
	})
}
