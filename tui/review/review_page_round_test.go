package review

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
)

// namedFiles sets up top-level files with one change each, and shows the first.
func namedFiles(rig *reviewRig, names ...string) {
	var listed []ChangedFileDto
	for _, name := range names {
		change, all := gapFile(5, 0, 10)
		change.File.Path = name
		listed = append(listed, change.File)
		rig.files[name] = fileFixture{change: change, newVersion: all}
	}
	rig.lists["wt-auth"] = ChangeListDto{Files: listed, FileCount: len(listed)}
	rig.answer()
	rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
}

// withoutFile drops a file from what the Daemon lists.
func (r *reviewRig) withoutFile(name string) {
	list := r.lists["wt-auth"]
	var kept []ChangedFileDto
	for _, listed := range list.Files {
		if listed.Path != name {
			kept = append(kept, listed)
		}
	}
	list.Files, list.FileCount = kept, len(kept)
	r.lists["wt-auth"] = list
	r.answer()
}

func (r *reviewRig) listHighlights() bool {
	for _, line := range r.lines() {
		if runes := []rune(line); len(runes) > 3 && runes[1] == '▌' && runes[0] == '│' {
			return true
		}
	}
	return false
}

func TestReviewPage_KeysFollowTheOpenFile(t *testing.T) {
	t.Run("] and [ open the files that were next to the one that vanished, and the list highlights nothing", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		namedFiles(rig, "a.go", "b.go", "c.go", "d.go")
		rig.press("]")
		assert.Contains(t, rig.screen(), "M b.go")
		rig.withoutFile("b.go")

		rig.refresh()

		assert.Contains(t, rig.screen(), "deleted while you were reading")
		assert.False(t, rig.listHighlights(), "no file of the list is the open one")
		rig.press("]")
		assert.Contains(t, rig.screen(), "M c.go +")
		assert.NotContains(t, rig.screen(), "deleted while you were reading")
		assert.True(t, rig.listHighlights())
	})
	t.Run("[ opens the file before the vanished one", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		namedFiles(rig, "a.go", "b.go", "c.go")
		rig.press("]")
		rig.withoutFile("b.go")
		rig.refresh()

		rig.press("[")

		assert.Contains(t, rig.screen(), "M a.go +")
	})
	t.Run("] after the last file does nothing even when the open file vanished", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		namedFiles(rig, "a.go", "b.go", "c.go")
		rig.press("]", "]")
		rig.withoutFile("c.go")
		rig.refresh()
		before := rig.screen()

		rig.press("]")

		assert.Equal(t, before, rig.screen())
	})
	t.Run("A neighbour that vanished too is skipped", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		namedFiles(rig, "a.go", "b.go", "c.go", "d.go")
		rig.press("]")
		rig.withoutFile("b.go")
		rig.refresh()
		rig.withoutFile("c.go")
		rig.refresh()

		rig.press("]")

		assert.Contains(t, rig.screen(), "M d.go +")
	})
	t.Run("n at the end of a vanished file goes on to the file after it", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		namedFiles(rig, "a.go", "b.go", "c.go")
		rig.press("]")
		rig.withoutFile("b.go")
		rig.refresh()

		rig.press("G", "n")

		assert.Contains(t, rig.screen(), "M c.go +")
	})
	t.Run("v on a vanished file writes no Viewed Mark and says why", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		namedFiles(rig, "a.go", "b.go", "c.go")
		rig.press("]")
		rig.withoutFile("b.go")
		rig.refresh()

		cmd := rig.page.HandleKey(tuitest.Key("v"))

		assert.Equal(t, []tea.Msg{page.StatusMsg{Text: "deleted while you were reading", Level: page.LevelWarning}}, tuitest.MessagesOf(cmd))
		rig.changes.AssertNotCalled(t, "MarkViewed", mock.Anything, mock.Anything)
		rig.changes.AssertNotCalled(t, "UnmarkViewed", mock.Anything, mock.Anything)
	})
	t.Run("v ticks the open file even when the list selection moved elsewhere", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		namedFiles(rig, "a.go", "b.go")
		rig.changes.On("MarkViewed", anyContext, ViewedQueryDto{ProjectID: "p1", WorktreeID: "wt-auth", Path: "a.go"}).Return(nil)
		rig.page.files.Select("b.go")

		rig.press("v")

		rig.changes.AssertCalled(t, "MarkViewed", anyContext, ViewedQueryDto{ProjectID: "p1", WorktreeID: "wt-auth", Path: "a.go"})
	})
}

func TestReviewPage_LiveRefreshRereadsEveryScreen(t *testing.T) {
	linesOf := func(name string) fileFixture {
		change, all := gapFile(5, 0, 10)
		change.File.Path = name
		return fileFixture{change: change, newVersion: all}
	}
	t.Run("A whitespace-only screen turns into lines when the agent adds a real change", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		spaced := ChangedFileDto{Path: "a.go", Kind: ChangeKindModified, WhitespaceOnly: true, AddedLines: 1, RemovedLines: 1}
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{spaced}, FileCount: 1}
		rig.files["a.go"] = fileFixture{change: FileChangeDto{File: spaced}}
		rig.answer()
		rig.page.settings.ToggleWhitespace()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
		rig.page.settings.ToggleWhitespace()
		rig.page.settings.ToggleWhitespace()
		rig.prefer(rig.changes.On("ListChanges", anyContext, mock.Anything).Return(ChangeListDto{Files: []ChangedFileDto{spaced}, FileCount: 1}, nil))
		rig.prefer(rig.changes.On("GetFileChange", anyContext, mock.Anything).Return(FileChangeDto{File: spaced}, nil))
		rig.refresh()
		assert.Contains(t, rig.screen(), "only whitespace changed · press i to show it")

		real := linesOf("a.go")
		rig.files["a.go"] = real
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{real.change.File}, FileCount: 1}
		rig.answer()
		// The rig lists nothing while whitespace is hidden, as if the file had left the Changes.
		rig.prefer(rig.changes.On("ListChanges", anyContext, mock.Anything).Return(rig.lists["wt-auth"], nil))
		rig.refresh()

		assert.NotContains(t, rig.screen(), "only whitespace changed")
		assert.Contains(t, rig.screen(), "5 −")
	})
	t.Run("A renamed file without changes shows its lines once it is edited", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		renamed := ChangedFileDto{Path: "card.css", OldPath: "old.css", Kind: ChangeKindRenamed}
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{renamed}, FileCount: 1}
		rig.files["card.css"] = fileFixture{change: FileChangeDto{File: renamed}}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
		assert.Contains(t, rig.screen(), "renamed, content unchanged")

		edited := linesOf("card.css")
		edited.change.File.Kind, edited.change.File.OldPath = ChangeKindRenamed, "old.css"
		rig.files["card.css"] = edited
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{edited.change.File}, FileCount: 1}
		rig.answer()
		rig.refresh()

		assert.NotContains(t, rig.screen(), "renamed, content unchanged")
		assert.Contains(t, rig.screen(), "5 −")
	})
	t.Run("A binary file shows its new size and No changes shows lines when a change appears", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		size := func(value int64) *int64 { return &value }
		binary := ChangedFileDto{Path: "logo.png", Kind: ChangeKindModified, Binary: true, OldSize: size(1024), NewSize: size(2048)}
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{binary}, FileCount: 1}
		rig.files["logo.png"] = fileFixture{change: FileChangeDto{File: binary}}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
		assert.Contains(t, rig.screen(), "(1.0 KB → 2.0 KB)")

		grown := binary
		grown.NewSize = size(4096)
		rig.files["logo.png"] = fileFixture{change: FileChangeDto{File: grown}}
		rig.answer()
		rig.refresh()

		assert.Contains(t, rig.screen(), "(1.0 KB → 4.0 KB)")
	})
	t.Run("A refusal is retried on the next refresh", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		broken := file("a.go")
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{broken}, FileCount: 1}
		rig.files["a.go"] = fileFixture{err: errors.New("busy")}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
		assert.Contains(t, rig.screen(), "busy")

		rig.files["a.go"] = linesOf("a.go")
		rig.answer()
		rig.refresh()

		assert.NotContains(t, rig.screen(), "busy")
		assert.Contains(t, rig.screen(), "5 −")
	})
	t.Run("A large file's screen turns into its size when the agent changes it", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		large := ChangedFileDto{Path: "go.sum", Kind: ChangeKindModified, Large: true, AddedLines: 5001}
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{large}, FileCount: 1}
		rig.files["go.sum"] = fileFixture{change: FileChangeDto{File: large, LinesWithheld: true}}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
		assert.Contains(t, rig.screen(), "This file changed 5001 lines.")

		large.AddedLines = 5002
		rig.files["go.sum"] = fileFixture{change: FileChangeDto{File: large, LinesWithheld: true}}
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{large}, FileCount: 1}
		rig.answer()
		rig.refresh()

		assert.Contains(t, rig.screen(), "This file changed 5002 lines.")
	})
}

func TestReviewPage_DocumentIsBuiltWhereTheAnswerIsRead(t *testing.T) {
	t.Run("The load command hands over a finished document", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.reviewSample()
		rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"})
		load := rig.page.Update(reviewListMsg{generation: rig.page.reader.List.generation, list: rig.lists["wt-auth"]})

		answer, isAnswer := tuitest.MessagesOf(load)[0].(reviewFileMsg)

		assert.True(t, isAnswer)
		assert.NotNil(t, answer.document, "built in the command, not in Update")
		assert.False(t, answer.unchanged)
	})
	t.Run("An answer equal to the one on screen swaps nothing", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		onScreen := rig.page.changes.File().Document()
		rig.press("enter")
		expanded := rig.page.changes.File().Document()

		messages := tuitest.MessagesOf(rig.page.readOpenFile())
		answer := messages[0].(reviewFileMsg)
		rig.page.Update(answer)

		assert.True(t, answer.unchanged)
		assert.Nil(t, answer.document)
		assert.Same(t, expanded, rig.page.changes.File().Document())
		assert.Same(t, onScreen, expanded)
	})
	t.Run("An answer that differs replaces the document and keeps the open folds", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.press("enter")
		onScreen := rig.page.changes.File().Document()
		login, _ := sampleLogin()
		login.Sections[0].Lines[0].Text = "func Login() {"
		rig.files["internal/auth/login.go"] = fileFixture{change: login, newVersion: loginNewVersion(login)}
		rig.answer()

		rig.refresh()

		assert.NotSame(t, onScreen, rig.page.changes.File().Document())
		assert.Contains(t, rig.screen(), "func Login() {")
		assert.NotContains(t, rig.screen(), "unchanged lines", "the fold that was open stays open")
	})
	t.Run("Changing the whitespace setting rebuilds even when the lines are equal", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		onScreen := rig.page.changes.File().Document()
		rig.page.settings.ToggleWhitespace()

		answer := tuitest.MessagesOf(rig.page.readOpenFile())[0].(reviewFileMsg)

		assert.False(t, answer.unchanged)
		assert.NotNil(t, answer.document)
		assert.NotNil(t, onScreen)
	})
}

func TestReviewPage_ListFocusStopsAtTheEnds(t *testing.T) {
	rig := newReviewRig(t, authWorktree)
	namedFiles(rig, "a.go", "b.go")
	rig.press("tab")
	before := rig.screen()

	assert.Nil(t, rig.page.HandleKey(tuitest.Key("k")), "nothing before the first file")
	rig.press("j")
	assert.Contains(t, rig.screen(), "M b.go +")
	assert.Nil(t, rig.page.HandleKey(tuitest.Key("j")), "nothing after the last file")
	assert.NotEqual(t, before, rig.screen())
}

func TestReviewPage_AFileThatComesBackShowsAsADocumentAgain(t *testing.T) {
	rig := newReviewRig(t, authWorktree)
	namedFiles(rig, "a.go", "b.go")
	normal := rig.page.View(rigWidth, rigHeight)
	original := rig.files["a.go"]
	rig.withoutFile("a.go")
	rig.refresh()
	assert.Contains(t, rig.screen(), "deleted while you were reading")
	assert.NotContains(t, rig.page.View(rigWidth, rigHeight), paint("5", canvas.ColourTextSecondary, canvas.ColourRemovedSoft))

	rig.files["a.go"] = original
	list := rig.lists["wt-auth"]
	list.Files = append([]ChangedFileDto{original.change.File}, list.Files...)
	list.FileCount = len(list.Files)
	rig.lists["wt-auth"] = list
	rig.answer()
	rig.refresh()
	rig.refresh()

	assert.NotContains(t, rig.screen(), "deleted while you were reading")
	assert.Contains(t, rig.page.View(rigWidth, rigHeight), paint("new 5", canvas.ColourText, canvas.ColourAddedStrong)[:0]+paint("+", canvas.ColourEmerald, canvas.ColourAddedSoft), "the markers and bands are back")
	assert.Equal(t, normal, rig.page.View(rigWidth, rigHeight))
}

func TestReviewPage_FileLeavesTheChangesWhileItIsLoading(t *testing.T) {
	screens := map[string]string{}
	for _, first := range []string{"list", "file"} {
		t.Run("The lines are dimmed under the note when the "+first+" arrives first", func(t *testing.T) {
			rig := newReviewRig(t, authWorktree)
			rig.reviewSample()
			rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"})
			load := rig.page.Update(reviewListMsg{generation: rig.page.reader.List.generation, list: rig.lists["wt-auth"]})
			require.Contains(t, rig.screen(), "loading…")
			rig.lists["wt-auth"] = ChangeListDto{Files: rig.lists["wt-auth"].Files[1:], FileCount: 2}
			rig.answer()

			if first == "list" {
				rig.refresh()
				rig.settle(load)
			} else {
				reload := rig.page.Update(page.SnapshotChangedMsg{})
				rig.settle(load)
				rig.settle(reload)
			}

			assert.Contains(t, rig.screen(), "deleted while you were reading · ] next file")
			assert.Contains(t, rig.screen(), "func ")
			screens[first] = rig.page.View(rigWidth, rigHeight)
		})
	}
	assert.Equal(t, screens["file"], screens["list"], "both orders draw the same")
}
