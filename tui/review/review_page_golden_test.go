package review

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// TestReviewPage_Golden holds the drawn page byte for byte. How to rewrite the files: see tuitest.AssertGolden.
func TestReviewPage_Golden(t *testing.T) {
	size := func(value int64) *int64 { return &value }
	docsWorktree := window.WorktreeDto{WorktreeID: "wt-docs", OwnerName: "docs-writer", Branch: "cajex/docs-writer", BaseBranch: "main"}
	openOnly := func(rig *reviewRig, listed ChangedFileDto, fixture fileFixture) {
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{listed}, FileCount: 1}
		rig.files[listed.Path] = fixture
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
	}
	tests := []struct {
		name          string
		width, height int
		arrange       func(rig *reviewRig)
	}{
		{"split", rigWidth, rigHeight, func(rig *reviewRig) { rig.open() }},
		{"split-second-change", rigWidth, rigHeight, func(rig *reviewRig) { rig.open(); rig.press("n") }},
		{"split-sideways", rigWidth, rigHeight, func(rig *reviewRig) { rig.open(); rig.press("right", "right") }},
		{"split-dimmed", rigWidth, rigHeight, func(rig *reviewRig) { rig.open(); rig.press("tab") }},
		{"split-bottom-short", rigWidth, 12, func(rig *reviewRig) {
			rig.page.Update(tea.WindowSizeMsg{Width: rigWidth, Height: 12})
			rig.open()
			rig.press("G")
		}},
		{"unified", rigWidth, rigHeight, func(rig *reviewRig) { rig.open(); rig.press("s") }},
		{"unified-dimmed", rigWidth, rigHeight, func(rig *reviewRig) { rig.open(); rig.press("s", "tab") }},
		{"unified-narrow", 100, 30, func(rig *reviewRig) {
			rig.page.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
			rig.open()
		}},
		{"smallest-with-panes", 40, 5, func(rig *reviewRig) {
			rig.page.Update(tea.WindowSizeMsg{Width: 40, Height: 5})
			rig.open()
		}},
		{"fold-expanded", rigWidth, rigHeight, func(rig *reviewRig) { rig.open(); rig.press("enter") }},
		{"search-typing", rigWidth, rigHeight, func(rig *reviewRig) { rig.open(); rig.press("/"); rig.typeText("return") }},
		{"search-empty", rigWidth, rigHeight, func(rig *reviewRig) { rig.open(); rig.press("/") }},
		{"search-next", rigWidth, rigHeight, func(rig *reviewRig) {
			rig.open()
			rig.press("/")
			rig.typeText("return")
			rig.press("enter", "n")
		}},
		{"search-next-unified", rigWidth, rigHeight, func(rig *reviewRig) {
			rig.open()
			rig.press("s", "/")
			rig.typeText("return")
			rig.press("enter", "n")
		}},
		{"search-nothing", rigWidth, rigHeight, func(rig *reviewRig) { rig.open(); rig.press("/"); rig.typeText("zzz") }},
		{"scope-committed-whitespace-hidden", rigWidth, rigHeight, func(rig *reviewRig) { rig.open(); rig.press("c", "i") }},
		{"no-changes", rigWidth, rigHeight, func(rig *reviewRig) {
			rig.lists["wt-auth"] = ChangeListDto{}
			rig.answer()
			rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
		}},
		{"list-of-every-kind", rigWidth, rigHeight, func(rig *reviewRig) {
			viewed, viewedBinary := file("docs/viewed.md"), ChangedFileDto{Path: "docs/viewed.png", Kind: ChangeKindModified, Binary: true, Viewed: true}
			viewed.Viewed = true
			rig.lists["wt-auth"] = ChangeListDto{FileCount: 7, AddedLines: 9, RemovedLines: 9, Files: []ChangedFileDto{
				file("a.txt"), viewed, viewedBinary,
				{Path: "src/added.go", Kind: ChangeKindAdded, AddedLines: 7},
				{Path: "src/deleted.go", Kind: ChangeKindDeleted, RemovedLines: 7},
				{Path: "src/a-name-that-is-far-too-long-for-the-file-list-of-the-page.go", OldPath: "src/old.go", Kind: ChangeKindRenamed},
				{Path: "src/日本語.go", Kind: ChangeKindModified, AddedLines: 1},
			}}
			change, all := gapFile(5, 0, 10)
			rig.files["a.txt"] = fileFixture{change: change, newVersion: all}
			rig.answer()
			rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
		}},
		{"tabs-and-wide-characters", 121, 20, func(rig *reviewRig) {
			rig.page.Update(tea.WindowSizeMsg{Width: 121, Height: 20})
			listed := ChangedFileDto{Path: "wide.go", Kind: ChangeKindModified, AddedLines: 2, RemovedLines: 1}
			openOnly(rig, listed, fileFixture{change: FileChangeDto{File: listed, Sections: []ChangedSectionDto{{Lines: []DiffLineDto{
				{Kind: LineUnchanged, OldNumber: 1, NewNumber: 1, Text: ""},
				{Kind: LineRemoved, OldNumber: 2, Text: "\ta\tb := \"日本語のとても長いテキストがここにあります、端を越えて続きます\"", ChangedWords: []WordRangeDto{{Start: 1, End: 4}}},
				{Kind: LineAdded, NewNumber: 2, Text: "\ta\tc := \"日本語のとても長いテキストがここにあります、端を越えて続きます\"", ChangedWords: []WordRangeDto{{Start: 1, End: 4}}},
				{Kind: LineAdded, NewNumber: 3, Text: "e\u0301 // combining"},
			}}}}, newVersion: []DiffLineDto{
				{Kind: LineUnchanged, OldNumber: 1, NewNumber: 1, Text: ""},
				{Kind: LineAdded, NewNumber: 2, Text: "\ta\tc := \"日本語のとても長いテキストがここにあります、端を越えて続きます\""},
				{Kind: LineAdded, NewNumber: 3, Text: "e\u0301 // combining"},
			}})
		}},
		{"notice-large", rigWidth, rigHeight, func(rig *reviewRig) {
			large := ChangedFileDto{Path: "go.sum", Kind: ChangeKindModified, AddedLines: 5001, Large: true}
			openOnly(rig, large, fileFixture{change: FileChangeDto{File: large, LinesWithheld: true}})
		}},
		{"notice-binary", rigWidth, rigHeight, func(rig *reviewRig) {
			binary := ChangedFileDto{Path: "logo.png", Kind: ChangeKindModified, Binary: true, OldSize: size(12698), NewSize: size(13414)}
			openOnly(rig, binary, fileFixture{change: FileChangeDto{File: binary}})
		}},
		{"notice-renamed", rigWidth, rigHeight, func(rig *reviewRig) {
			renamed := ChangedFileDto{Path: "card.css", OldPath: "old.css", Kind: ChangeKindRenamed}
			openOnly(rig, renamed, fileFixture{change: FileChangeDto{File: renamed}})
		}},
		{"notice-unreadable", rigWidth, rigHeight, func(rig *reviewRig) {
			openOnly(rig, file("broken.go"), fileFixture{err: errors.New("file is not readable")})
		}},
		{"notice-loading", rigWidth, rigHeight, func(rig *reviewRig) {
			rig.reviewSample()
			for _, msg := range tuitest.MessagesOf(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"})) {
				rig.page.Update(msg)
			}
		}},
		{"note-deleted-while-reading", rigWidth, rigHeight, func(rig *reviewRig) {
			rig.open()
			rig.withoutFile("internal/auth/login.go")
			rig.refresh()
		}},
		{"nothing-chosen", rigWidth, rigHeight, func(rig *reviewRig) {
			rig.answer()
			rig.settle(rig.page.Show(page.TargetVo{}))
			rig.press("esc")
		}},
		{"picker", rigWidth, rigHeight, func(rig *reviewRig) {
			rig.lists["wt-auth"] = ChangeListDto{FileCount: 3, AddedLines: 71, RemovedLines: 2}
			rig.answer()
			rig.settle(rig.page.Show(page.TargetVo{}))
			rig.press("down")
		}},
		{"picker-over-review", rigWidth, rigHeight, func(rig *reviewRig) { rig.open(); rig.press("w") }},
		{"picker-narrow", 50, 12, func(rig *reviewRig) {
			rig.answer()
			rig.settle(rig.page.Show(page.TargetVo{}))
		}},
		{"toolbar-without-branch", 125, 6, func(rig *reviewRig) { rig.open() }},
		{"toolbar-without-labels", 90, 6, func(rig *reviewRig) { rig.open() }},
		{"rows-0", rigWidth, 0, func(rig *reviewRig) { rig.open() }},
		{"rows-1", rigWidth, 1, func(rig *reviewRig) { rig.open() }},
		{"rows-4", rigWidth, 4, func(rig *reviewRig) { rig.open() }},
		{"rows-5-search", rigWidth, 5, func(rig *reviewRig) {
			rig.page.Update(tea.WindowSizeMsg{Width: rigWidth, Height: 5})
			rig.open()
			rig.press("/")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rig := newReviewRig(t, authWorktree, docsWorktree)

			tt.arrange(rig)

			tuitest.AssertGolden(t, tt.name, rig.page.View(tt.width, tt.height))
		})
	}
}
