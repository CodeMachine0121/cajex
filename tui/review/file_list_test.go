package review

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/window"
)

func file(path string) ChangedFileDto {
	return ChangedFileDto{Path: path, Kind: ChangeKindModified, AddedLines: 1, RemovedLines: 1}
}

func rowLabels(rows []FileListRowVo) []string {
	labels := make([]string, 0, len(rows))
	for _, row := range rows {
		switch row.Kind {
		case FileListFolder:
			labels = append(labels, "▾ "+row.Folder+"/")
		case FileListFile:
			labels = append(labels, row.Name)
		default:
			labels = append(labels, "· "+row.Note)
		}
	}
	return labels
}

func TestFileListDomain_Rows(t *testing.T) {
	t.Run("Files of the top folder come first, then each folder in byte order with its files", func(t *testing.T) {
		list := NewFileListDomain()

		list.Apply(ChangeListDto{Files: []ChangedFileDto{file("internal/auth/login.go"), file("internal/auth/attempts.go"), file("README.md"), file("web/card.tsx"), file("go.sum")}})

		assert.Equal(t, []string{"README.md", "go.sum", "▾ internal/auth/", "login.go", "attempts.go", "▾ web/", "card.tsx"}, rowLabels(list.Rows()))
	})
	t.Run("A folder whose name sorts below a dot still comes after the files of the top folder", func(t *testing.T) {
		list := NewFileListDomain()

		list.Apply(ChangeListDto{Files: []ChangedFileDto{file("-docs/a.md"), file("(old)/b.go"), file("main.go")}})

		assert.Equal(t, []string{"main.go", "▾ (old)/", "b.go", "▾ -docs/", "a.md"}, rowLabels(list.Rows()))
	})
	t.Run("A rename shows old to new, with the old folder when the file moved", func(t *testing.T) {
		list := NewFileListDomain()
		sameFolder := ChangedFileDto{Path: "web/card.css", OldPath: "web/old.css", Kind: ChangeKindRenamed}
		moved := ChangedFileDto{Path: "ui/card.css", OldPath: "web/old.css", Kind: ChangeKindRenamed}

		list.Apply(ChangeListDto{Files: []ChangedFileDto{sameFolder, moved}})

		assert.Equal(t, []string{"▾ ui/", "web/old.css → card.css", "▾ web/", "old.css → card.css"}, rowLabels(list.Rows()))
	})
	t.Run("Notes come under a file in a fixed order", func(t *testing.T) {
		list := NewFileListDomain()
		noted := file("a.go")
		noted.WhitespaceOnly, noted.ChangedSinceViewed, noted.Large = true, true, true

		list.Apply(ChangeListDto{Files: []ChangedFileDto{noted, file("b.go")}})

		assert.Equal(t, []string{"a.go", "· whitespace only", "· changed since viewed", "· large · confirm to open", "b.go"}, rowLabels(list.Rows()))
		rows := list.Rows()
		assert.False(t, rows[1].NoteAmber)
		assert.True(t, rows[2].NoteAmber)
		assert.True(t, rows[3].NoteAmber)
	})
	t.Run("A file an agent viewed says by whom, muted, and is not the Developer's", func(t *testing.T) {
		list := NewFileListDomain()
		seen := file("a.go")
		seen.ViewedByAgent = "le\x1b[2Jad"

		list.Apply(ChangeListDto{Files: []ChangedFileDto{seen}, FileCount: 1})

		assert.Equal(t, []string{"a.go", "· viewed by lead"}, rowLabels(list.Rows()))
		assert.False(t, list.Rows()[1].NoteAmber)
		assert.Contains(t, list.Title(), "0/1 viewed")
	})
	t.Run("A large file confirmed by the Developer loses its note", func(t *testing.T) {
		list := NewFileListDomain()
		large := file("go.sum")
		large.Large = true
		list.Apply(ChangeListDto{Files: []ChangedFileDto{large}})

		list.Confirm("go.sum")

		assert.Equal(t, []string{"go.sum"}, rowLabels(list.Rows()))
		assert.True(t, list.Confirmed("go.sum"))
		assert.False(t, list.Confirmed("other"))
	})
	t.Run("The title counts viewed files and lines left", func(t *testing.T) {
		list := NewFileListDomain()
		assert.Equal(t, "Files · 0/0 viewed · 0 lines left", list.Title())

		list.Apply(ChangeListDto{FileCount: 7, ViewedCount: 1, LinesLeft: 312})

		assert.Equal(t, "Files · 1/7 viewed · 312 lines left", list.Title())

		list.Apply(ChangeListDto{FileCount: 7, ViewedCount: 6, LinesLeft: 1})

		assert.Equal(t, "Files · 6/7 viewed · 1 line left", list.Title())
	})
}

func TestFileListDomain_Deselect(t *testing.T) {
	list := NewFileListDomain()
	list.Apply(ChangeListDto{Files: []ChangedFileDto{file("a.go"), file("b.go"), file("c.go")}})
	list.Select("b.go")

	list.Deselect()
	list.Apply(ChangeListDto{Files: []ChangedFileDto{file("a.go"), file("c.go")}})

	_, selected := list.Selected()
	assert.False(t, selected, "nothing is highlighted and a new list does not change that")
	assert.Equal(t, []string{"a.go", "c.go"}, list.Paths())
	assert.True(t, list.Next(), "stepping from nothing starts at the first file")
	assert.Equal(t, "a.go", list.Files()[list.SelectedIndex()].Path)
	list.Deselect()
	assert.True(t, list.Prev(), "and backwards at the last")
	assert.Equal(t, "c.go", list.Files()[list.SelectedIndex()].Path)
	list.Deselect()
	assert.True(t, list.Select("a.go"))
	list.Apply(ChangeListDto{})
	assert.False(t, list.Next())
}

func TestFileListDomain_Selection(t *testing.T) {
	files := ChangeListDto{Files: []ChangedFileDto{file("a.go"), file("b.go"), file("c.go")}}

	t.Run("The first file is selected and the selection steps through the list", func(t *testing.T) {
		list := NewFileListDomain()
		list.Apply(files)

		selected, found := list.Selected()
		assert.True(t, found)
		assert.Equal(t, "a.go", selected.Path)
		assert.False(t, list.Prev())
		assert.True(t, list.Next())
		assert.True(t, list.Next())
		assert.False(t, list.Next())
		assert.Equal(t, 2, list.SelectedIndex())
		assert.True(t, list.Prev())
		assert.Equal(t, 1, list.SelectedIndex())
	})
	t.Run("The selection stays on its path when files appear above it", func(t *testing.T) {
		list := NewFileListDomain()
		list.Apply(files)
		list.Select("b.go")

		list.Apply(ChangeListDto{Files: []ChangedFileDto{file("0.go"), file("a.go"), file("b.go")}})

		selected, _ := list.Selected()
		assert.Equal(t, "b.go", selected.Path)
	})
	t.Run("When the selected file is gone the selection keeps its place in the list", func(t *testing.T) {
		list := NewFileListDomain()
		list.Apply(files)
		list.Select("c.go")

		list.Apply(ChangeListDto{Files: []ChangedFileDto{file("a.go"), file("b.go")}})

		selected, _ := list.Selected()
		assert.Equal(t, "b.go", selected.Path)
	})
	t.Run("An empty list selects nothing and cannot move", func(t *testing.T) {
		list := NewFileListDomain()
		list.Apply(ChangeListDto{})

		_, found := list.Selected()
		_, lookedUp := list.Lookup("a.go")
		assert.False(t, found)
		assert.False(t, lookedUp)
		assert.False(t, list.Next())
		assert.False(t, list.Select("a.go"))
		assert.False(t, list.Has("a.go"))
		assert.Equal(t, 0, list.SelectedIndex())
	})
	t.Run("Lookup and Files follow the order shown, and Reset forgets everything", func(t *testing.T) {
		list := NewFileListDomain()
		list.Apply(ChangeListDto{Files: []ChangedFileDto{file("z/a.go"), file("b.go")}})
		list.Confirm("b.go")

		found, ok := list.Lookup("z/a.go")
		assert.True(t, ok)
		assert.Equal(t, "z/a.go", found.Path)
		assert.Equal(t, "b.go", list.Files()[0].Path)

		list.Reset()
		assert.Empty(t, list.Files())
		assert.False(t, list.Confirmed("b.go"))
	})
}

func TestWorktreePickerDomain(t *testing.T) {
	worktrees := []window.WorktreeDto{{WorktreeID: "w1", OwnerName: "auth-worker", Branch: "cajex/auth-worker"}, {WorktreeID: "w2", OwnerName: "docs-writer", Branch: "cajex/docs-writer"}, {WorktreeID: "w3", OwnerName: "ui", Branch: "cajex/ui"}}
	counts := map[string]ChangeListDto{
		"w1": {FileCount: 3, AddedLines: 71, RemovedLines: 2},
		"w2": {},
		"w3": {FileCount: 1, AddedLines: 1},
	}

	t.Run("Rows say how many files each Worktree changed", func(t *testing.T) {
		picker := NewWorktreePickerDomain()

		picker.Apply(worktrees, counts)

		rows := picker.Rows()
		assert.Equal(t, PickerRowVo{WorktreeID: "w1", Owner: "auth-worker", Branch: "cajex/auth-worker", Summary: "3 files", Added: 71, Removed: 2, HasCounts: true}, rows[0])
		assert.Equal(t, "no changes", rows[1].Summary)
		assert.Equal(t, "1 file", rows[2].Summary)
	})
	t.Run("A Worktree whose changes could not be read shows an ellipsis", func(t *testing.T) {
		picker := NewWorktreePickerDomain()

		picker.Apply(worktrees, nil)

		assert.Equal(t, "…", picker.Rows()[0].Summary)
		assert.False(t, picker.Rows()[0].HasCounts)
	})
	t.Run("The selection moves, stops at the ends and stays on its Worktree when counts arrive", func(t *testing.T) {
		picker := NewWorktreePickerDomain()
		picker.Apply(worktrees, nil)

		picker.Move(1)
		picker.Move(5)
		assert.Equal(t, 2, picker.SelectedIndex())
		picker.Move(-1)
		picker.Apply(worktrees, counts)
		selected, found := picker.Selected()

		assert.True(t, found)
		assert.Equal(t, "w2", selected.WorktreeID)
		picker.Move(-9)
		assert.Equal(t, 0, picker.SelectedIndex())
	})
	t.Run("Select puts the selection on a Worktree and ignores an unknown one", func(t *testing.T) {
		picker := NewWorktreePickerDomain()
		picker.Apply(worktrees, counts)

		picker.Select("w3")
		picker.Select("nope")

		selected, _ := picker.Selected()
		assert.Equal(t, "w3", selected.WorktreeID)
	})
	t.Run("The Worktree Picker groups worktrees by repository", func(t *testing.T) {
		picker := NewWorktreePickerDomain()

		picker.Apply([]window.WorktreeDto{
			{WorktreeID: "w-ui", OwnerName: "ui-dev", Branch: "feature/login", RepositoryPlace: "frontend"},
			{WorktreeID: "w-api", OwnerName: "api-dev", Branch: "feature/login", RepositoryPlace: "backend"},
			{WorktreeID: "w-db", OwnerName: "db-dev", Branch: "fix-1", RepositoryPlace: "backend"},
		}, nil)

		owners, headings := []string{}, []string{}
		for index, row := range picker.Rows() {
			owners = append(owners, row.Owner)
			if heading, shown := picker.HeadingBefore(index); shown {
				headings = append(headings, heading)
			}
		}
		assert.Equal(t, []string{"api-dev", "db-dev", "ui-dev"}, owners)
		assert.Equal(t, []string{"backend", "frontend"}, headings)
		selected, _ := picker.Selected()
		assert.Equal(t, "w-api", selected.WorktreeID, "the selection follows the grouped order")
	})
	t.Run("Worktrees of the repository at the Project Folder itself need no heading", func(t *testing.T) {
		picker := NewWorktreePickerDomain()

		picker.Apply([]window.WorktreeDto{{WorktreeID: "w1", RepositoryPlace: "."}, {WorktreeID: "w2", RepositoryPlace: "."}}, nil)

		_, shown := picker.HeadingBefore(0)
		assert.False(t, shown)
		_, outside := picker.HeadingBefore(5)
		assert.False(t, outside)
	})
	t.Run("A picker without Worktrees selects nothing", func(t *testing.T) {
		picker := NewWorktreePickerDomain()
		picker.Apply(nil, nil)

		_, found := picker.Selected()

		assert.False(t, found)
		assert.Empty(t, picker.Rows())
	})
}

func TestReviewSettingsDomain(t *testing.T) {
	tests := []struct {
		name          string
		width         int
		expectedSplit bool
	}{
		{name: "119 columns is unified", width: 119, expectedSplit: false},
		{name: "120 columns is split", width: 120, expectedSplit: true},
		{name: "160 columns is split", width: 160, expectedSplit: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expectedSplit, NewReviewSettingsDomain().IsSplit(tt.width))
		})
	}
	t.Run("Toggling flips the chosen view and is refused below 120 columns", func(t *testing.T) {
		settings := NewReviewSettingsDomain()

		assert.False(t, settings.ToggleView(119))
		assert.True(t, settings.IsSplit(160))
		assert.True(t, settings.ToggleView(160))
		assert.False(t, settings.IsSplit(160))
		assert.True(t, settings.ToggleView(160))
		assert.True(t, settings.IsSplit(160))
	})
	t.Run("The chosen view returns when the window is wide enough again", func(t *testing.T) {
		settings := NewReviewSettingsDomain()

		assert.False(t, settings.IsSplit(100))
		assert.True(t, settings.IsSplit(160))
	})
	t.Run("The Range and the whitespace setting are remembered", func(t *testing.T) {
		settings := NewReviewSettingsDomain()
		assert.Equal(t, ChangeRangeAll, settings.Range())
		assert.False(t, settings.IgnoreWhitespace())

		settings.ChooseRange(ChangeRangeCommitted)
		settings.ToggleWhitespace()

		assert.Equal(t, ChangeRangeCommitted, settings.Range())
		assert.True(t, settings.IgnoreWhitespace())
	})
	t.Run("The file list is 40 columns from 110 and a third of the window below", func(t *testing.T) {
		assert.Equal(t, 40, ReviewLayoutVo{Width: 160}.FileListWidth())
		assert.Equal(t, 40, ReviewLayoutVo{Width: 110}.FileListWidth())
		assert.Equal(t, 36, ReviewLayoutVo{Width: 109}.FileListWidth())
		assert.Equal(t, 36, ReviewLayoutVo{Width: 108}.FileListWidth())
		assert.Equal(t, 26, ReviewLayoutVo{Width: 80}.FileListWidth())
	})
}
