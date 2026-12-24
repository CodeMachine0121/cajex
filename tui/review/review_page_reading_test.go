package review

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
	"github.com/CodeMachine0121/cajex/tui/window"
)

func (r *reviewRig) lineWith(text string) (string, bool) {
	for _, line := range r.lines() {
		if strings.Contains(line, text) {
			return line, true
		}
	}
	return "", false
}

// rowIn is the row of the first line of a screen that holds text, -1 when none.
func rowIn(screen, text string) int {
	for index, line := range strings.Split(screen, "\n") {
		if strings.Contains(line, text) {
			return index
		}
	}
	return -1
}

func (r *reviewRig) rowOf(text string) int {
	for index, line := range r.lines() {
		if strings.Contains(line, text) {
			return index
		}
	}
	return -1
}

func TestReviewPage_SplitAndUnifiedViews(t *testing.T) {
	t.Run("At 160 columns the old version is on the left and the new on the right with their own numbers", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()

		line, _ := rig.lineWith("15 −")
		assert.Contains(t, line, "return errors.New(\"login failed\")")
		assert.Contains(t, line, "│ 15 +")
		assert.Contains(t, line, "return ErrUnknownEmail")
		blank, _ := rig.lineWith("19 +")
		assert.Contains(t, blank, "│ 19 +")
		leftSide := blank[strings.Index(blank, "││")+len("││") : strings.Index(blank, "│ 19 +")]
		assert.Empty(t, strings.TrimSpace(leftSide), "the left side of the second added line is blank")
	})
	t.Run("s switches to the unified view and back, keeping the reader's line", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.press("j", "j", "j", "j")

		rig.press("s")
		assert.NotEqual(t, rig.rowOf("15 −"), rig.rowOf("15 +"), "removed above added, one column now")
		assert.GreaterOrEqual(t, rig.rowOf("15 +"), 0)
		assert.Contains(t, rig.lines()[0], "Unified")
		rig.press("s")

		assert.Contains(t, rig.screen(), "│ 15 +")
	})
	t.Run("119 columns is unified automatically and s says why it stays", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.resize(119)

		cmd := rig.page.HandleKey(tuitest.Key("s"))

		unified := screenOf(rig.page, 119, rigHeight)
		assert.Contains(t, unified, "split needs 120 columns")
		assert.NotEqual(t, rowIn(unified, "15 −"), rowIn(unified, "15 +"))
		messages := tuitest.MessagesOf(cmd)
		assert.Equal(t, []tea.Msg{page.StatusMsg{Text: "split needs 120 columns", Level: page.LevelWarning}}, messages)
	})
	t.Run("120 columns is split", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.resize(120)

		split := screenOf(rig.page, 120, rigHeight)
		assert.Equal(t, rowIn(split, "15 −"), rowIn(split, "15 +"))
	})
	t.Run("The view follows a resize and the chosen view comes back", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.press("j", "j", "j", "j")
		current := rig.cursorLine()

		rig.resize(100)
		narrow := screenOf(rig.page, 100, rigHeight)
		assert.NotEqual(t, rowIn(narrow, "15 −"), rowIn(narrow, "15 +"))
		rig.resize(rigWidth)

		assert.Equal(t, rowIn(rig.screen(), "15 −"), rowIn(rig.screen(), "15 +"))
		assert.Equal(t, current, rig.cursorLine(), "the Current Line did not move on screen")
	})
	t.Run("The toolbar fills the chosen options", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()

		toolbar := rig.page.target.View(rigWidth)

		assert.Contains(t, toolbar, ButtonVo{"All", true, canvas.ColourAmber}.View())
		assert.Contains(t, toolbar, ButtonVo{"Committed", false, canvas.ColourAmber}.View())
		assert.Contains(t, toolbar, ButtonVo{"Split", true, canvas.ColourCyan}.View())
		assert.Contains(t, toolbar, ButtonVo{"Unified", false, canvas.ColourCyan}.View())
		assert.Contains(t, toolbar, ButtonVo{"Show", true, canvas.ColourButtonGrey}.View())
		assert.Contains(t, toolbar, ButtonVo{"Hide", false, canvas.ColourButtonGrey}.View())
		assert.Contains(t, rig.lines()[0], "range  All   Committed   Uncommitted   │  view  Split   Unified   │  whitespace  Show   Hide")
		assert.Equal(t, rigWidth, len([]rune(rig.lines()[0])))
	})
	t.Run("A narrow toolbar drops the branch and then the labels to make room", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()

		wide := strings.Split(screenOf(rig.page, 140, rigHeight), "\n")[0]
		medium := strings.Split(screenOf(rig.page, 125, rigHeight), "\n")[0]
		narrow := strings.Split(screenOf(rig.page, 112, rigHeight), "\n")[0]

		assert.Contains(t, wide, "cajex/auth-worker → main")
		assert.Contains(t, wide, "range")
		assert.NotContains(t, medium, "→ main")
		assert.Contains(t, medium, "range")
		assert.Contains(t, narrow, "split needs 120 columns")
		assert.NotContains(t, narrow, "range")
		assert.Contains(t, narrow, "Uncommitted")
	})
	t.Run("A Worktree without an owner shows its branch in the chip", func(t *testing.T) {
		rig := newReviewRig(t, window.WorktreeDto{WorktreeID: "wt-x", Branch: "cajex/x", BaseBranch: "main"})
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-x"}))

		assert.Contains(t, rig.lines()[0], " cajex/x ▾ ")
	})
	t.Run("Names are drawn without control sequences", func(t *testing.T) {
		rig := newReviewRig(t, window.WorktreeDto{WorktreeID: "wt-x", OwnerName: "evil\x1b[2Jname", Branch: "cajex/x\x07", BaseBranch: "main"})
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-x"}))

		raw := rig.page.View(rigWidth, rigHeight)

		assert.NotContains(t, raw, "\x1b[2J")
		assert.NotContains(t, raw, "\x07")
		assert.Contains(t, rig.lines()[0], "evilname")
	})
}

func TestReviewPage_Folds(t *testing.T) {
	t.Run("A long unchanged stretch is one line and enter expands it with both numbers", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()

		assert.Contains(t, rig.screen(), "⋯ 11 unchanged lines · enter to expand")
		rig.press("enter")

		assert.NotContains(t, rig.screen(), "unchanged lines")
		line, _ := rig.lineWith(" 1   line 1 ")
		assert.Contains(t, line, "│  1   line 1")
	})
	t.Run("enter on a line does nothing", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.press("j")
		before := rig.screen()

		rig.press("enter")

		assert.Equal(t, before, rig.screen())
	})
}

func TestReviewPage_MovingInAFile(t *testing.T) {
	t.Run("j and k move the Current Line, g and G jump to the ends", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		first := rig.cursorRow()

		rig.press("j", "j")
		assert.Equal(t, first+2, rig.cursorRow())
		rig.press("down", "up", "k")
		assert.Equal(t, first+1, rig.cursorRow())
		rig.press("G")
		last := rig.cursorRow()
		rig.press("g")

		assert.Greater(t, last, first)
		assert.Equal(t, first, rig.cursorRow())
	})
	t.Run("ctrl+d and ctrl+u move half a view", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.press("g")

		rig.press("ctrl+d")
		down := rig.cursorRow()
		rig.press("ctrl+u")

		assert.Greater(t, down, rig.cursorRow())
	})
	t.Run("A long line is cut at the edge and → and ← scroll it", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		long := strings.Repeat("0123456789", 20)
		change := FileChangeDto{File: ChangedFileDto{Path: "long.txt", Kind: ChangeKindAdded}, Sections: []ChangedSectionDto{{Lines: []DiffLineDto{{Kind: LineAdded, NewNumber: 1, Text: long}}}}}
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{change.File}, FileCount: 1}
		rig.files["long.txt"] = fileFixture{change: change, newVersion: []DiffLineDto{{Kind: LineAdded, NewNumber: 1, Text: long}}}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))

		line, _ := rig.lineWith(" 1 +")
		assert.True(t, strings.HasSuffix(strings.TrimRight(line, "│ "), "›"), line)
		assert.NotContains(t, line, "‹")
		for range 25 {
			rig.press("right")
		}
		scrolled, _ := rig.lineWith(" 1 +")
		assert.Contains(t, scrolled, "‹")
		assert.NotContains(t, scrolled, "›")
		for range 25 {
			rig.press("left")
		}
		back, _ := rig.lineWith(" 1 +")
		assert.NotContains(t, back, "‹")
	})
}

func TestReviewPage_MovingBetweenFiles(t *testing.T) {
	// three files of two changes each: lines 5 and 20 changed
	threeFiles := func(rig *reviewRig) {
		var files []ChangedFileDto
		for _, name := range []string{"f1.go", "f2.go", "f3.go"} {
			change, all := gapFile(5, 20, 30)
			change.File.Path = name
			files = append(files, change.File)
			rig.files[name] = fileFixture{change: change, newVersion: all}
		}
		rig.lists["wt-auth"] = ChangeListDto{Files: files, FileCount: 3}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
	}
	currentLine := func(rig *reviewRig) string { return rig.cursorLine() }

	t.Run("n continues into the next file and N comes back to the last change of the first", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		threeFiles(rig)
		rig.press("n", "n")
		assert.Contains(t, currentLine(rig), "20 −")

		rig.press("n")
		assert.Contains(t, rig.screen(), "M f2.go +0 −0", "file 2 is open")
		assert.Contains(t, currentLine(rig), "5 −", "on its first change")
		rig.press("N")

		assert.Contains(t, rig.screen(), "M f1.go")
		assert.Contains(t, currentLine(rig), "20 −")
	})
	t.Run("n after the last change of the last file says there is no more", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		threeFiles(rig)
		rig.press("]", "]", "n", "n")
		before := rig.screen()

		cmd := rig.page.HandleKey(tuitest.Key("n"))

		assert.Equal(t, []tea.Msg{page.StatusMsg{Text: "no later changes", Level: page.LevelWarning}}, tuitest.MessagesOf(cmd))
		assert.Equal(t, before, rig.screen())
	})
	t.Run("N before the first change of the first file says there is no earlier one", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		threeFiles(rig)
		rig.press("n")

		cmd := rig.page.HandleKey(tuitest.Key("N"))

		assert.Equal(t, []tea.Msg{page.StatusMsg{Text: "no earlier changes", Level: page.LevelWarning}}, tuitest.MessagesOf(cmd))
	})
	t.Run("] and [ open the next and the previous file and select it in the list", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		threeFiles(rig)

		rig.press("]")
		assert.Contains(t, rig.screen(), "M f2.go +")
		assert.Contains(t, rig.screen(), "▌   M f2.go")
		rig.press("[")
		assert.Contains(t, rig.screen(), "▌   M f1.go")
		rig.press("[")

		assert.Contains(t, rig.screen(), "▌   M f1.go", "nothing before the first file")
	})
	t.Run("tab moves the focus and j in the list opens the next file at once", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		threeFiles(rig)
		assert.Equal(t, "w worktree · j/k scroll · n/N next/prev change · ]/[ next/prev file · v viewed · s split/unified · a/c/u range · i whitespace · / search · tab files ⇄ changes", rig.hints())

		rig.press("tab")
		assert.Equal(t, "w worktree · j/k move · enter read · ]/[ next/prev file · v viewed · s split/unified · a/c/u range · i whitespace · / search · tab files ⇄ changes", rig.hints())
		rig.press("j")
		assert.Contains(t, rig.screen(), "M f2.go +")
		rig.press("down", "k")
		assert.Contains(t, rig.screen(), "▌   M f2.go")
		rig.press("up")
		assert.Contains(t, rig.screen(), "▌   M f1.go")
		rig.press("enter")

		assert.Contains(t, rig.hints(), "j/k scroll")
	})
	t.Run("The focused pane has the amber border", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		threeFiles(rig)

		inChanges := rig.page.View(rigWidth, rigHeight)
		rig.press("tab")
		inList := rig.page.View(rigWidth, rigHeight)

		amber, plain := canvas.StyleAmber.Render("┌─"), canvas.StyleBorder.Render("┌─")
		assert.Less(t, strings.Index(inList, amber), strings.Index(inList, plain), "the file list comes first and is amber")
		assert.Less(t, strings.Index(inChanges, plain), strings.Index(inChanges, amber), "the changes pane is amber")
	})
	t.Run("n on a file with no lines to show moves on to the next file", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		binary := ChangedFileDto{Path: "a.png", Kind: ChangeKindModified, Binary: true}
		change, all := gapFile(5, 0, 10)
		change.File.Path = "b.go"
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{binary, change.File}, FileCount: 2}
		rig.files["a.png"] = fileFixture{change: FileChangeDto{File: binary}}
		rig.files["b.go"] = fileFixture{change: change, newVersion: all}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))

		rig.press("n")

		assert.Contains(t, rig.screen(), "M b.go")
	})
}

func TestReviewPage_RangeAndWhitespace(t *testing.T) {
	rangeOf := func(rig *reviewRig) []ChangeRangeVo {
		var ranges []ChangeRangeVo
		for _, call := range rig.changes.Calls {
			if call.Method == "ListChanges" {
				ranges = append(ranges, call.Arguments.Get(1).(ChangeQueryDto).Range)
			}
		}
		return ranges
	}
	t.Run("a, c and u choose the Range and reload the list", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		committed := ChangeListDto{Files: []ChangedFileDto{file("only/a.go")}, FileCount: 1}
		change, all := gapFile(5, 0, 10)
		change.File.Path = "only/a.go"
		rig.files["only/a.go"] = fileFixture{change: change, newVersion: all}
		rig.answer()
		rig.prefer(rig.changes.On("ListChanges", anyContext, mock.MatchedBy(func(q ChangeQueryDto) bool { return q.Range == ChangeRangeCommitted })).Return(committed, nil))

		rig.press("c")
		assert.Contains(t, rig.screen(), "a.go")
		assert.NotContains(t, rig.screen(), "login.go")
		assert.Contains(t, rig.lines()[0], ButtonVo{"Committed", true, canvas.ColourAmber}.View()[:0]+"Committed")
		assert.Contains(t, rig.page.target.View(rigWidth), ButtonVo{"Committed", true, canvas.ColourAmber}.View())
		rig.press("u")
		assert.Contains(t, rig.page.target.View(rigWidth), ButtonVo{"Uncommitted", true, canvas.ColourAmber}.View())
		rig.press("a")

		assert.Contains(t, rig.page.target.View(rigWidth), ButtonVo{"All", true, canvas.ColourAmber}.View())
		assert.Equal(t, ChangeRangeCommitted, rangeOf(rig)[len(rangeOf(rig))-3])
		assert.Equal(t, ChangeRangeAll, rangeOf(rig)[len(rangeOf(rig))-1])
	})
	t.Run("i hides whitespace and a file with only whitespace changes says so", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		spaced := ChangedFileDto{Path: "card.tsx", Kind: ChangeKindModified, WhitespaceOnly: true, AddedLines: 1, RemovedLines: 1}
		reindented := FileChangeDto{File: spaced, Sections: []ChangedSectionDto{{Lines: []DiffLineDto{
			{Kind: LineRemoved, OldNumber: 1, Text: "    x"}, {Kind: LineAdded, NewNumber: 1, Text: "        x"}}}}}
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{spaced}, FileCount: 1}
		rig.files["card.tsx"] = fileFixture{change: reindented, newVersion: []DiffLineDto{{Kind: LineAdded, NewNumber: 1, Text: "        x"}}}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
		assert.Contains(t, rig.screen(), "only whitespace changed · press i to hide it")
		assert.Contains(t, rig.screen(), "whitespace only")

		hiddenList := ChangeListDto{Files: []ChangedFileDto{spaced}, FileCount: 1}
		rig.prefer(rig.changes.On("ListChanges", anyContext, mock.MatchedBy(func(q ChangeQueryDto) bool { return q.IgnoreWhitespace })).Return(hiddenList, nil))
		rig.prefer(rig.changes.On("GetFileChange", anyContext, mock.MatchedBy(func(q FileChangeQueryDto) bool { return q.IgnoreWhitespace })).Return(FileChangeDto{File: spaced}, nil))
		rig.press("i")

		assert.Contains(t, rig.screen(), "only whitespace changed · press i to show it")
		assert.Contains(t, rig.screen(), "whitespace only", "its row in the list keeps the note")
		assert.Contains(t, rig.page.target.View(rigWidth), ButtonVo{"Hide", true, canvas.ColourButtonGrey}.View())
	})
	t.Run("A Range that no longer lists the open file opens the first file of the new list", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		other := file("other.go")
		change, all := gapFile(5, 0, 10)
		change.File.Path = "other.go"
		rig.files["other.go"] = fileFixture{change: change, newVersion: all}
		rig.answer()
		rig.prefer(rig.changes.On("ListChanges", anyContext, mock.MatchedBy(func(q ChangeQueryDto) bool { return q.Range == ChangeRangeUncommitted })).Return(ChangeListDto{Files: []ChangedFileDto{other}, FileCount: 1}, nil))

		rig.press("u")

		assert.Contains(t, rig.screen(), "M other.go")
		assert.NotContains(t, rig.screen(), "deleted while you were reading")
	})
}

func TestReviewPage_Search(t *testing.T) {
	tokenFile := func(rig *reviewRig) {
		lines := []DiffLineDto{
			{Kind: LineUnchanged, OldNumber: 1, NewNumber: 1, Text: "first token"},
			{Kind: LineRemoved, OldNumber: 2, Text: "old token"},
			{Kind: LineAdded, NewNumber: 2, Text: "new token here"},
			{Kind: LineUnchanged, OldNumber: 3, NewNumber: 3, Text: "plain"},
		}
		change := FileChangeDto{File: ChangedFileDto{Path: "t.go", Kind: ChangeKindModified}, Sections: []ChangedSectionDto{{Lines: lines}}}
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{change.File}, FileCount: 1}
		rig.files["t.go"] = fileFixture{change: change, newVersion: []DiffLineDto{lines[0], lines[2], lines[3]}}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
	}
	t.Run("Searching marks every match and the search line says which one is current", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		tokenFile(rig)

		rig.press("/")
		rig.typeText("token")
		rig.press("enter")

		lines := rig.lines()
		assert.Equal(t, "/token  match 1 of 3 · n next · N previous · esc close", strings.TrimSpace(lines[rigHeight-1]))
		assert.Contains(t, rig.page.View(rigWidth, rigHeight), paint("token", canvas.ColourText, canvas.ColourSearchCurrent))
		assert.Contains(t, rig.page.View(rigWidth, rigHeight), paint("token", canvas.ColourText, canvas.ColourSearchMatch))
		assert.Equal(t, "n/N next/prev match · s split/unified · esc close search", rig.hints())
	})
	t.Run("A match inside a fold is counted, and jumping to it opens the fold on the matched line", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()

		rig.press("/")
		rig.typeText("line 7")
		assert.Contains(t, rig.lines()[rigHeight-1], "match 1 of 1")
		assert.Contains(t, rig.screen(), "⋯ 11 unchanged lines", "typing does not open the fold")
		rig.press("enter")

		assert.NotContains(t, rig.screen(), "⋯ 11 unchanged lines")
		assert.Contains(t, rig.cursorLine(), "line 7")
		assert.Contains(t, rig.lines()[rigHeight-1], "match 1 of 1")
	})
	t.Run("n moves on to the next match inside the opened fold", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.press("/")
		rig.typeText("line 1")
		rig.press("enter")
		assert.Contains(t, rig.cursorLine(), " line 1 ")

		rig.press("n")

		assert.Contains(t, rig.cursorLine(), "line 10")
		assert.Contains(t, rig.lines()[rigHeight-1], "match 2 of 3")
	})
	t.Run("n and N move between matches instead of changes", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		tokenFile(rig)
		rig.press("/")
		rig.typeText("token")
		rig.press("enter", "n", "n", "N")

		assert.Contains(t, rig.lines()[rigHeight-1], "match 2 of 3")
	})
	t.Run("Keys type into the search line and q does not quit", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		tokenFile(rig)

		rig.press("/")
		assert.True(t, rig.page.CapturesInput())
		rig.typeText("q")

		assert.Contains(t, rig.lines()[rigHeight-1], "/q▏")
		assert.Equal(t, "enter done · esc close search", rig.hints())
	})
	t.Run("Backspace deletes and a paste appends", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		tokenFile(rig)
		rig.press("/")
		rig.typeText("tokex")

		rig.press("backspace")
		rig.page.HandlePaste("\nn")

		assert.Contains(t, rig.lines()[rigHeight-1], "/toke n")
	})
	t.Run("Backspace on an empty search line does nothing", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		tokenFile(rig)
		rig.press("/", "backspace")

		assert.Contains(t, rig.lines()[rigHeight-1], "/▏")
	})
	t.Run("esc closes the search and n moves between changes again", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		tokenFile(rig)
		rig.press("/")
		rig.typeText("token")
		rig.press("enter", "esc")

		assert.NotContains(t, rig.screen(), "match 1")
		assert.False(t, rig.page.CapturesInput())
		assert.NotContains(t, rig.page.View(rigWidth, rigHeight), paint("token", canvas.ColourText, canvas.ColourSearchMatch))
		rig.press("n")
		assert.Contains(t, rig.cursorLine(), "2 −")
	})
	t.Run("esc while typing closes the search too and enter on an empty line closes it", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		tokenFile(rig)

		rig.press("/", "esc")
		assert.False(t, rig.page.changes.Search().IsOpen())
		rig.press("/", "enter")

		assert.False(t, rig.page.changes.Search().IsOpen())
	})
	t.Run("A search without matches says so", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		tokenFile(rig)

		rig.press("/")
		rig.typeText("zzz")
		rig.press("enter", "n", "N")

		assert.Equal(t, "/zzz  no matches", strings.TrimSpace(rig.lines()[rigHeight-1]))
	})
	t.Run("A paste outside typing is ignored and a key without text types nothing", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		tokenFile(rig)

		rig.page.HandlePaste("abc")
		rig.press("/", "left")

		assert.Contains(t, rig.lines()[rigHeight-1], "/▏")
	})
	t.Run("Hiding the page ends typing", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		tokenFile(rig)
		rig.press("/")

		rig.page.Hide()

		assert.False(t, rig.page.CapturesInput())
	})
	t.Run("The search line narrows the changes area by one row", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		tokenFile(rig)

		before := rig.rowOf("└")
		rig.press("/")

		assert.Equal(t, before-1, rig.rowOf("└"))
	})
}

func TestReviewPage_FilesAndViewedMarks(t *testing.T) {
	t.Run("Each kind of change has its letter, counts and folder", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		size := func(value int64) *int64 { return &value }
		files := []ChangedFileDto{
			{Path: "web/forecast/card.tsx", Kind: ChangeKindModified, AddedLines: 4, RemovedLines: 4, WhitespaceOnly: true},
			{Path: "web/forecast/card.css", OldPath: "web/forecast/old.css", Kind: ChangeKindRenamed},
			{Path: "web/forecast/new.go", Kind: ChangeKindAdded, AddedLines: 31},
			{Path: "web/forecast/legacy.go", Kind: ChangeKindDeleted, RemovedLines: 88, ChangedSinceViewed: true},
			{Path: "web/forecast/logo.png", Kind: ChangeKindModified, Binary: true, OldSize: size(12698), NewSize: size(13414)},
			{Path: "web/forecast/seen.png", Kind: ChangeKindAdded, Binary: true, Viewed: true},
			{Path: "go.sum", Kind: ChangeKindModified, AddedLines: 5212, RemovedLines: 3, Large: true},
		}
		rig.lists["wt-auth"] = ChangeListDto{Files: files, FileCount: 7, LinesLeft: 100}
		rig.files["go.sum"] = fileFixture{change: FileChangeDto{File: files[6], LinesWithheld: true}}
		rig.answer()

		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))

		assert.Contains(t, rig.page.View(rigWidth, rigHeight), paint("binary", canvas.ColourTextMuted, nil), "a viewed binary file is dimmed")
		assert.Contains(t, rig.page.View(rigWidth, rigHeight), paintBold("D", canvas.ColourRose, nil), "status letters are bold")
		assert.Contains(t, rig.page.changes.File().View(100), paintBold("M", canvas.ColourAmber, canvas.ColourBar), "and so is the one in the file bar")
		screen := rig.screen()
		for _, expected := range []string{
			"▾ web/forecast/", "M card.tsx", "+4 −4", "whitespace only", "R old.css → card.css", "A new.go", "+31 −0",
			"D legacy.go", "+0 −88", "changed since viewed", "B logo.png", "binary", "M go.sum", "+5212 −3", "large · confirm to open",
		} {
			assert.Contains(t, screen, expected)
		}
	})
	t.Run("The list scrolls to keep the selection in view", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		var files []ChangedFileDto
		for number := 0; number < 60; number++ {
			name := fmt.Sprintf("f%02d.go", number)
			files = append(files, file(name))
			change, all := gapFile(5, 0, 10)
			change.File.Path = name
			rig.files[name] = fileFixture{change: change, newVersion: all}
		}
		rig.lists["wt-auth"] = ChangeListDto{Files: files, FileCount: 60}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))

		rig.press("tab")
		for range 50 {
			rig.press("j")
		}

		assert.Contains(t, rig.screen(), "▌   M f50.go")
		assert.NotContains(t, rig.screen(), "f00.go +")
	})
	t.Run("v ticks the open file and v again takes the tick back", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		viewed := rig.lists["wt-auth"]
		viewed.Files = append([]ChangedFileDto{}, viewed.Files...)
		viewed.Files[0].Viewed = true
		viewed.ViewedCount, viewed.LinesLeft = 1, 4
		rig.changes.On("MarkViewed", anyContext, ViewedQueryDto{ProjectID: "p1", WorktreeID: "wt-auth", Path: "internal/auth/login.go"}).Return(nil).Run(func(mock.Arguments) {
			rig.lists["wt-auth"] = viewed
			rig.answer()
			rig.changes.On("UnmarkViewed", anyContext, mock.Anything).Return(nil).Run(func(mock.Arguments) {
				rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{viewed.Files[0], file("util/a.go")}, FileCount: 2}
			})
		})
		assert.Contains(t, rig.screen(), "□ viewed (v)")

		rig.press("v")

		assert.Contains(t, rig.screen(), "✓ viewed (v)")
		assert.Contains(t, rig.screen(), "Files · 1/3 viewed · 4 lines left")
		assert.Contains(t, rig.screen(), "▌ ✓ M login.go")
		rig.changes.AssertCalled(t, "MarkViewed", anyContext, ViewedQueryDto{ProjectID: "p1", WorktreeID: "wt-auth", Path: "internal/auth/login.go"})
		rig.press("v")
		rig.changes.AssertCalled(t, "UnmarkViewed", anyContext, ViewedQueryDto{ProjectID: "p1", WorktreeID: "wt-auth", Path: "internal/auth/login.go"})
	})
	t.Run("A refused tick says why and the list is read again", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.changes.On("MarkViewed", anyContext, mock.Anything).Return(errors.New("worktree not found"))

		cmd := rig.page.HandleKey(tuitest.Key("v"))
		messages := tuitest.MessagesOf(cmd)

		assert.Equal(t, []tea.Msg{reviewViewedMsg{err: errors.New("worktree not found")}}, messages)
		follow := rig.page.Update(messages[0])
		assert.Contains(t, tuitest.MessagesOf(follow), page.StatusMsg{Text: "worktree not found", Level: page.LevelError})
	})
	t.Run("v with nothing open does nothing", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.lists["wt-auth"] = ChangeListDto{}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))

		assert.Nil(t, rig.page.HandleKey(tuitest.Key("v")))
	})
}

func TestReviewPage_SpecialFiles(t *testing.T) {
	size := func(value int64) *int64 { return &value }
	open := func(rig *reviewRig, listed ChangedFileDto, change FileChangeDto) {
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{listed}, FileCount: 1}
		rig.files[listed.Path] = fileFixture{change: change}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
	}
	t.Run("A large file asks first and enter opens it anyway", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		large := ChangedFileDto{Path: "go.sum", Kind: ChangeKindModified, AddedLines: 5001, RemovedLines: 0, Large: true}
		open(rig, large, FileChangeDto{File: large, LinesWithheld: true})

		screen := rig.screen()
		assert.Contains(t, screen, "This file changed 5001 lines.")
		assert.Contains(t, screen, "Opening it may take a moment.")
		assert.Contains(t, screen, " enter  open anyway "+"   "+" ]  next file ")
		assert.Contains(t, screen, "large · confirm to open")
		assert.Equal(t, "enter open anyway", rig.hints()[:17])

		change, all := gapFile(5, 0, 10)
		change.File = large
		rig.files["go.sum"] = fileFixture{change: change, newVersion: all}
		rig.answer()
		rig.prefer(rig.changes.On("GetFileChange", anyContext, mock.MatchedBy(func(q FileChangeQueryDto) bool { return q.IncludeLarge })).Return(change, nil))
		rig.press("enter")

		assert.Contains(t, rig.screen(), "5 −")
		assert.NotContains(t, rig.screen(), "large · confirm to open")
	})
	t.Run("A binary file says how its size changed", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		binary := ChangedFileDto{Path: "logo.png", Kind: ChangeKindModified, Binary: true, OldSize: size(12698), NewSize: size(13414)}
		open(rig, binary, FileChangeDto{File: binary})

		assert.Contains(t, rig.screen(), "binary file changed (12.4 KB → 13.1 KB), no line view")
		assert.Contains(t, rig.screen(), "B logo.png")
	})
	t.Run("The wording follows which sides the binary file has, with sizes in bytes, KB or MB", func(t *testing.T) {
		tests := []struct {
			name     string
			file     ChangedFileDto
			expected string
		}{
			{"both sides", ChangedFileDto{OldSize: size(12698), NewSize: size(13414)}, "binary file changed (12.4 KB → 13.1 KB), no line view"},
			{"added", ChangedFileDto{NewSize: size(95437)}, "binary file added (93.2 KB), no line view"},
			{"deleted", ChangedFileDto{OldSize: size(12698)}, "binary file deleted (12.4 KB), no line view"},
			{"bytes", ChangedFileDto{OldSize: size(512), NewSize: size(1024)}, "binary file changed (512 B → 1.0 KB), no line view"},
			{"megabytes", ChangedFileDto{NewSize: size(2621440)}, "binary file added (2.5 MB), no line view"},
			{"no sizes", ChangedFileDto{}, "binary file changed, no line view"},
		}
		for _, tt := range tests {
			assert.Equal(t, tt.expected, tt.file.BinaryText(), tt.name)
		}
	})
	t.Run("A renamed file without changes says so", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		renamed := ChangedFileDto{Path: "card.css", OldPath: "old.css", Kind: ChangeKindRenamed}
		open(rig, renamed, FileChangeDto{File: renamed})

		assert.Contains(t, rig.screen(), "renamed, content unchanged")
		assert.Contains(t, rig.screen(), "R old.css → card.css")
	})
	t.Run("A file with nothing to show says no changes", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		empty := ChangedFileDto{Path: "empty.txt", Kind: ChangeKindAdded}
		open(rig, empty, FileChangeDto{File: empty})

		assert.Contains(t, rig.screen(), "No changes")
	})
	t.Run("A file the Daemon cannot read shows its reason in the changes area while the list keeps working", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		broken := file("broken.go")
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{broken, file("fine.go")}, FileCount: 2}
		rig.files["broken.go"] = fileFixture{err: errors.New("file is not readable")}
		change, all := gapFile(5, 0, 10)
		change.File.Path = "fine.go"
		rig.files["fine.go"] = fileFixture{change: change, newVersion: all}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))

		assert.Contains(t, rig.screen(), "file is not readable")
		rig.press("]")
		assert.Contains(t, rig.screen(), "5 −")
	})
	t.Run("While the first answer is on its way the changes area says loading", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.reviewSample()
		rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"})
		rig.page.Update(reviewListMsg{generation: rig.page.reader.List.generation, list: rig.lists["wt-auth"]})

		assert.Contains(t, rig.screen(), "loading…")
	})
}

func TestReviewPage_StaysCurrentWhileTheAgentWrites(t *testing.T) {
	t.Run("Lines added further down keep the reader's line in place", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		change, all := gapFile(15, 0, 60)
		change.File.Path = "login.go"
		grown, grownAll := gapFile(15, 55, 70)
		grown.File.Path = "login.go"
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{change.File}, FileCount: 1}
		rig.files["login.go"] = fileFixture{change: change, newVersion: all}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
		rig.press("j", "j", "j", "j")
		line := rig.cursorLine()
		row := rig.cursorRow()

		rig.files["login.go"] = fileFixture{change: grown, newVersion: grownAll}
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{grown.File}, FileCount: 1, AddedLines: 2}
		rig.answer()
		rig.refresh()

		assert.Equal(t, line, rig.cursorLine())
		assert.Equal(t, row, rig.cursorRow())
		assert.Contains(t, rig.screen(), "new 55")
	})
	t.Run("Folds that were expanded stay expanded across a reload", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.press("enter")
		assert.NotContains(t, rig.screen(), "unchanged lines")

		rig.refresh()

		assert.NotContains(t, rig.screen(), "unchanged lines")
	})
	t.Run("The open file deleted by the agent stays on screen dimmed with a note", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		list := rig.lists["wt-auth"]
		list.Files = list.Files[1:]
		rig.lists["wt-auth"] = list
		rig.answer()

		rig.refresh()

		assert.Contains(t, rig.screen(), "deleted while you were reading · ] next file")
		assert.Contains(t, rig.screen(), "return errors.New")
		rig.refresh()
		assert.Equal(t, 1, strings.Count(rig.screen(), "deleted while you were reading"))
	})
	t.Run("A file listed as deleted shows the note above its lines", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		deleted := FileChangeDto{File: ChangedFileDto{Path: "internal/auth/login.go", Kind: ChangeKindDeleted, RemovedLines: 1}, Sections: []ChangedSectionDto{{Lines: []DiffLineDto{{Kind: LineRemoved, OldNumber: 1, Text: "package auth"}}}}}
		list := rig.lists["wt-auth"]
		list.Files = append([]ChangedFileDto{deleted.File}, list.Files[1:]...)
		rig.lists["wt-auth"] = list
		rig.files[deleted.File.Path] = fileFixture{change: deleted}
		rig.answer()

		rig.refresh()

		assert.Contains(t, rig.screen(), "deleted while you were reading · ] next file")
		assert.Contains(t, rig.screen(), "package auth")
	})
	t.Run("A new file appears in the list unviewed and the selection stays", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		list := rig.lists["wt-auth"]
		list.Files = append(append([]ChangedFileDto{}, list.Files...), file("d.go"))
		list.FileCount++
		rig.lists["wt-auth"] = list
		rig.answer()

		rig.refresh()

		assert.Contains(t, rig.screen(), "M d.go")
		assert.Contains(t, rig.screen(), "▌   M login.go")
		assert.Contains(t, rig.screen(), "Files · 0/4 viewed")
	})
	t.Run("An edit by the agent shows changed since viewed", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		list := rig.lists["wt-auth"]
		list.Files = append([]ChangedFileDto{}, list.Files...)
		list.Files[0].ChangedSinceViewed = true
		rig.lists["wt-auth"] = list
		rig.answer()

		rig.refresh()

		assert.Contains(t, rig.screen(), "changed since viewed")
	})
	t.Run("A file an agent viewed says so in the list and above its lines, and v makes the mark the Developer's", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		list := rig.lists["wt-auth"]
		list.Files = append([]ChangedFileDto{}, list.Files...)
		for index := range list.Files {
			list.Files[index].Viewed, list.Files[index].ViewedByAgent = false, "lead"
		}
		rig.lists["wt-auth"] = list
		rig.answer()
		rig.changes.On("MarkViewed", anyContext, mock.Anything).Return(nil)

		rig.refresh()

		assert.Contains(t, rig.screen(), "      viewed by lead")
		assert.Contains(t, rig.screen(), "viewed by lead · □ viewed (v)")
		rig.press("v")
		rig.changes.AssertCalled(t, "MarkViewed", anyContext, ViewedQueryDto{ProjectID: "p1", WorktreeID: "wt-auth", Path: rig.page.changes.File().Path()})
	})
	t.Run("An answer that is no longer the latest is dropped", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		before := rig.screen()

		rig.page.Update(reviewListMsg{generation: rig.page.reader.List.generation - 1, list: ChangeListDto{Files: []ChangedFileDto{file("stale.go")}, FileCount: 1}})
		rig.page.Update(reviewFileMsg{generation: rig.page.reader.File.generation - 1, path: rig.page.changes.File().Path(), err: errors.New("stale")})
		rig.page.Update(reviewFileMsg{generation: rig.page.reader.File.generation, path: "other.go", err: errors.New("other")})

		assert.Equal(t, before, rig.screen())
	})
	t.Run("A list failing later keeps what is on screen", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		before := rig.screen()
		rig.changes.ExpectedCalls = nil
		rig.changes.On("ListChanges", anyContext, mock.Anything).Return(ChangeListDto{}, errors.New("busy"))
		rig.changes.On("GetFileChange", anyContext, mock.Anything).Return(FileChangeDto{}, errors.New("busy"))

		rig.refresh()

		assert.Equal(t, before, rig.screen(), "the reader's document stays")
	})
	t.Run("A reload is not started while one is in flight", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()

		first := rig.page.Update(page.SnapshotChangedMsg{})
		second := rig.page.Update(page.SnapshotChangedMsg{})

		assert.NotNil(t, first)
		assert.Nil(t, second)
		rig.settle(first)
	})
}

func TestReviewPage_LoadFailures(t *testing.T) {
	t.Run("A new version the Daemon cannot give shows the reason", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		login, _ := sampleLogin()
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{login.File}, FileCount: 1}
		rig.answer()
		rig.prefer(rig.changes.On("GetFileChange", anyContext, mock.Anything).Return(login, nil))
		rig.prefer(rig.changes.On("GetNewVersion", anyContext, mock.Anything).Return(nil, errors.New("file vanished")))

		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))

		assert.Contains(t, rig.screen(), "file vanished")
	})
}

func TestReviewPage_PickerFollowsRenamedWorktrees(t *testing.T) {
	rig := newReviewRig(t, authWorktree)
	rig.answer()
	rig.settle(rig.page.Show(page.TargetVo{}))

	rig.window.Apply(projectSnapshot("p1", "weather-portal", window.WorktreeDto{WorktreeID: "wt-other", OwnerName: "other-worker", Branch: "cajex/other", BaseBranch: "main"}))
	rig.refresh()

	assert.Contains(t, rig.screen(), "other-worker")
	assert.NotContains(t, rig.screen(), "auth-worker")
}

func TestReviewPage_HintPolicy(t *testing.T) {
	rig := newReviewRig(t, authWorktree)
	rig.answer()

	assert.Equal(t, page.HintsAppendIfFit, rig.page.HintPolicy())
	rig.settle(rig.page.Show(page.TargetVo{}))
	assert.Equal(t, page.HintsOnly, rig.page.HintPolicy())
}

func TestReviewPage_ReaderMovesWhileAReloadIsOnItsWay(t *testing.T) {
	t.Run("The reload puts the reader where they are when the answer arrives, not where they were when it was asked", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		reload := rig.page.Update(page.SnapshotChangedMsg{})
		rig.press("j", "j", "j")
		moved := rig.cursorLine()

		rig.settle(reload)

		assert.Equal(t, moved, rig.cursorLine())
	})
	t.Run("n pressed while a reload is in flight is not swallowed", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		reload := rig.page.Update(page.SnapshotChangedMsg{})

		rig.press("n")
		rig.settle(reload)

		assert.Contains(t, rig.cursorLine(), "15 −")
	})
	t.Run("n pressed while the first answer of a file is on its way is remembered and acts when it arrives", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.reviewSample()
		rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"})
		load := rig.page.Update(reviewListMsg{generation: rig.page.reader.List.generation, list: rig.lists["wt-auth"]})

		assert.Nil(t, rig.page.HandleKey(tuitest.Key("n")))
		assert.Nil(t, rig.page.HandleKey(tuitest.Key("n")))
		assert.Equal(t, "internal/auth/login.go", rig.page.changes.File().Path())
		rig.settle(load)

		assert.Contains(t, rig.cursorLine(), "18 −", "the second change, after two presses")
	})
	t.Run("N pressed while the first answer is on its way goes to the last change", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.reviewSample()
		rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"})
		load := rig.page.Update(reviewListMsg{generation: rig.page.reader.List.generation, list: rig.lists["wt-auth"]})

		assert.Nil(t, rig.page.HandleKey(tuitest.Key("N")))
		assert.Nil(t, rig.page.HandleKey(tuitest.Key("n")))
		rig.settle(load)

		assert.Contains(t, rig.cursorLine(), "18 −")
	})
	t.Run("A file that leaves the Changes keeps its dimmed document even when the reload of it fails", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		list := rig.lists["wt-auth"]
		list.Files = list.Files[1:]
		rig.lists["wt-auth"] = list
		rig.answer()
		rig.prefer(rig.changes.On("GetFileChange", anyContext, mock.MatchedBy(func(q FileChangeQueryDto) bool { return q.Path == "internal/auth/login.go" })).Return(FileChangeDto{}, errors.New("file is not in the changes")))
		reload := rig.page.Update(page.SnapshotChangedMsg{})

		rig.settle(reload)

		assert.Contains(t, rig.screen(), "deleted while you were reading · ] next file")
		assert.Contains(t, rig.screen(), "return errors.New")
		assert.NotContains(t, rig.screen(), "file is not in the changes")
	})
}

func TestReviewPage_ReadOnly(t *testing.T) {
	t.Run("Keys the page does not list do nothing and ask nothing", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		calls, before := len(rig.changes.Calls), rig.screen()

		for _, name := range []string{"m", "x", "d", "f", "z", "p"} {
			assert.Nil(t, rig.page.HandleKey(tuitest.Key(name)), name)
		}
		rig.press("esc")
		rig.press("tab")
		for _, name := range []string{"m", "x", "d", "f"} {
			assert.Nil(t, rig.page.HandleKey(tuitest.Key(name)), name)
		}
		rig.press("tab")

		assert.Equal(t, calls, len(rig.changes.Calls))
		assert.Equal(t, before, rig.screen())
	})
	t.Run("The page runs no palette action", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)

		for _, action := range []string{page.ActionMergeWorktree, page.ActionStopAgent, page.ActionReviewChanges, page.ActionZoom} {
			cmd, handled := rig.page.RunAction(action)
			assert.Nil(t, cmd)
			assert.False(t, handled)
		}
		name, typing := rig.page.Typing()
		assert.Empty(t, name)
		assert.False(t, typing)
		assert.Nil(t, rig.page.StopTyping())
		assert.Equal(t, "Review", rig.page.Title())
	})
	t.Run("The key list names every key of the page", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)

		var keys []string
		for _, hint := range rig.page.HelpKeys() {
			keys = append(keys, hint.Key)
		}

		assert.Contains(t, keys, "g/G")
		assert.Contains(t, keys, "ctrl+d/u")
		assert.Contains(t, keys, "←/→")
		assert.Contains(t, keys, "enter")
	})
	t.Run("A narrow window tells the search hint that split needs 120 columns", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.resize(100)
		rig.press("/")
		rig.typeText("x")
		rig.press("enter")

		assert.Equal(t, "n/N next/prev match · s split (needs 120 columns) · esc close search", rig.hints())
	})
	t.Run("A tiny window still draws something", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()

		assert.NotPanics(t, func() {
			rig.page.View(80, 24)
			rig.page.View(20, 3)
			rig.page.View(10, 1)
			rig.page.View(10, 0)
		})
	})
}
