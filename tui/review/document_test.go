package review

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// gapFile is a file with changes on line first (a 1-for-1 change) and on line second, 3 context lines around each, and
// total lines in the new version.
func gapFile(first, second, total int) (FileChangeDto, []DiffLineDto) {
	var all []DiffLineDto
	for number := 1; number <= total; number++ {
		text := fmt.Sprintf("line %d", number)
		if number == first || number == second {
			text = fmt.Sprintf("new %d", number)
		}
		all = append(all, DiffLineDto{Kind: LineUnchanged, OldNumber: number, NewNumber: number, Text: text})
	}
	section := func(at int) ChangedSectionDto {
		var lines []DiffLineDto
		for number := max(at-3, 1); number < at; number++ {
			lines = append(lines, all[number-1])
		}
		lines = append(lines,
			DiffLineDto{Kind: LineRemoved, OldNumber: at, Text: fmt.Sprintf("line %d", at)},
			DiffLineDto{Kind: LineAdded, NewNumber: at, Text: fmt.Sprintf("new %d", at)})
		for number := at + 1; number <= min(at+3, total); number++ {
			lines = append(lines, all[number-1])
		}
		return ChangedSectionDto{Lines: lines}
	}
	sections := []ChangedSectionDto{section(first)}
	if second > 0 {
		sections = append(sections, section(second))
	}
	all[first-1].Kind, all[first-1].OldNumber = LineAdded, 0
	if second > 0 {
		all[second-1].Kind, all[second-1].OldNumber = LineAdded, 0
	}
	return FileChangeDto{File: ChangedFileDto{Path: "a.txt", Kind: ChangeKindModified}, Sections: sections}, all
}

func foldsOf(rows []ReviewRowVo) []FoldVo {
	var folds []FoldVo
	for _, row := range rows {
		if row.Kind == RowFold {
			folds = append(folds, row.Fold)
		}
	}
	return folds
}

func TestFileDocumentDomain_Folds(t *testing.T) {
	t.Run("A first change on line 15 hides 11 lines and shows lines 12 to 14", func(t *testing.T) {
		change, all := gapFile(15, 0, 20)

		rows := NewFileDocumentDomain(change, all, SyntaxColourer{}).Rows(ViewSplit)

		require.Equal(t, RowFold, rows[0].Kind)
		assert.Equal(t, FoldVo{FromNew: 1, ToNew: 11, Count: 11}, rows[0].Fold)
		assert.Equal(t, 12, rows[1].Right.Number)
		assert.Equal(t, 14, rows[3].Right.Number)
	})
	t.Run("40 unchanged lines between two changes fold 34 lines", func(t *testing.T) {
		change, all := gapFile(5, 49, 60)

		folds := foldsOf(NewFileDocumentDomain(change, all, SyntaxColourer{}).Rows(ViewSplit))

		assert.Contains(t, folds, FoldVo{FromNew: 9, ToNew: 45, Count: 37})
	})
	t.Run("Exactly 34 hidden lines are reported as 34", func(t *testing.T) {
		change, all := gapFile(5, 46, 60)

		folds := foldsOf(NewFileDocumentDomain(change, all, SyntaxColourer{}).Rows(ViewSplit))

		assert.Equal(t, FoldVo{FromNew: 9, ToNew: 42, Count: 34}, folds[0])
	})
	tests := []struct {
		name         string
		gap          int
		expectedFold bool
	}{
		{name: "A stretch of 8 lines is shown", gap: 8, expectedFold: false},
		{name: "A stretch of 9 lines is folded", gap: 9, expectedFold: true},
		{name: "A stretch of 6 lines is shown", gap: 6, expectedFold: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// changes on 4 and on 4+3+gap+3+1: the gap between the two sections' contexts is tt.gap lines
			second := 4 + 3 + tt.gap + 3 + 1
			change, all := gapFile(4, second, second+3)

			rows := NewFileDocumentDomain(change, all, SyntaxColourer{}).Rows(ViewSplit)

			assert.Equal(t, tt.expectedFold, len(foldsOf(rows)) > 0)
		})
	}
	t.Run("Expanding a fold shows its lines with both numbers and keeps them across a restore", func(t *testing.T) {
		change, all := gapFile(15, 0, 20)
		document := NewFileDocumentDomain(change, all, SyntaxColourer{})
		fold := document.Rows(ViewSplit)[0].Fold

		document.Expand(fold)
		document.Expand(fold)
		rows := document.Rows(ViewSplit)

		assert.Empty(t, foldsOf(rows))
		assert.Equal(t, 1, rows[0].Left.Number)
		assert.Equal(t, 1, rows[0].Right.Number)
		assert.Equal(t, []int{1}, document.ExpandedFolds())

		reread := NewFileDocumentDomain(change, all, SyntaxColourer{})
		reread.RestoreFolds(document.ExpandedFolds())
		assert.Empty(t, foldsOf(reread.Rows(ViewUnified)))
	})
	t.Run("The last stretch after the final change folds too", func(t *testing.T) {
		change, all := gapFile(5, 0, 40)

		folds := foldsOf(NewFileDocumentDomain(change, all, SyntaxColourer{}).Rows(ViewSplit))

		assert.Equal(t, []FoldVo{{FromNew: 9, ToNew: 40, Count: 32}}, folds)
	})
}

func TestFileDocumentDomain_Rows(t *testing.T) {
	removed := func(old int, text string) DiffLineDto {
		return DiffLineDto{Kind: LineRemoved, OldNumber: old, Text: text}
	}
	added := func(number int, text string) DiffLineDto {
		return DiffLineDto{Kind: LineAdded, NewNumber: number, Text: text}
	}
	change := FileChangeDto{File: ChangedFileDto{Path: "a.txt"}, Sections: []ChangedSectionDto{{Lines: []DiffLineDto{
		removed(1, "old one"), added(1, "new one"), added(2, "new two"),
		{Kind: LineUnchanged, OldNumber: 2, NewNumber: 3, Text: "same"},
		removed(3, "gone"),
		{Kind: LineUnchanged, OldNumber: 4, NewNumber: 4, Text: "tail"},
	}}}}
	newVersion := []DiffLineDto{added(1, "new one"), added(2, "new two"), {Kind: LineUnchanged, OldNumber: 2, NewNumber: 3, Text: "same"}, {Kind: LineUnchanged, OldNumber: 4, NewNumber: 4, Text: "tail"}}

	t.Run("Split pairs the removed and the added lines and leaves a blank side", func(t *testing.T) {
		rows := NewFileDocumentDomain(change, newVersion, SyntaxColourer{}).Rows(ViewSplit)

		require.Len(t, rows, 5)
		assert.Equal(t, "old one", rows[0].Left.Text)
		assert.Equal(t, "new one", rows[0].Right.Text)
		assert.Nil(t, rows[1].Left)
		assert.Equal(t, "new two", rows[1].Right.Text)
		assert.Equal(t, 2, rows[2].Left.Number)
		assert.Equal(t, 3, rows[2].Right.Number)
		assert.Equal(t, "gone", rows[3].Left.Text)
		assert.Nil(t, rows[3].Right)
	})
	t.Run("Unified shows the removed lines above the added lines", func(t *testing.T) {
		rows := NewFileDocumentDomain(change, newVersion, SyntaxColourer{}).Rows(ViewUnified)

		texts := make([]string, 0, len(rows))
		for _, row := range rows {
			assert.Nil(t, row.Right)
			texts = append(texts, row.Left.Text)
		}
		assert.Equal(t, []string{"old one", "new one", "new two", "same", "gone", "tail"}, texts)
		assert.Equal(t, 3, rows[3].Left.Number)
	})
	t.Run("Changes are numbered in file order and unchanged rows have none", func(t *testing.T) {
		document := NewFileDocumentDomain(change, newVersion, SyntaxColourer{})

		rows := document.Rows(ViewUnified)

		assert.Equal(t, []int{0, 0, 0, -1, 1, -1}, []int{rows[0].ChangeIndex, rows[1].ChangeIndex, rows[2].ChangeIndex, rows[3].ChangeIndex, rows[4].ChangeIndex, rows[5].ChangeIndex})
	})
	t.Run("A deleted file has only removed lines and no gaps", func(t *testing.T) {
		deleted := FileChangeDto{File: ChangedFileDto{Path: "gone.go", Kind: ChangeKindDeleted}, Sections: []ChangedSectionDto{{Lines: []DiffLineDto{removed(1, "package x"), removed(2, "")}}}}

		rows := NewFileDocumentDomain(deleted, nil, SyntaxColourer{}).Rows(ViewSplit)

		require.Len(t, rows, 2)
		assert.Equal(t, LineRemoved, rows[0].Left.Kind)
		assert.Nil(t, rows[0].Right)
	})
	t.Run("An added file has only added lines", func(t *testing.T) {
		file := FileChangeDto{File: ChangedFileDto{Path: "new.go", Kind: ChangeKindAdded}, Sections: []ChangedSectionDto{{Lines: []DiffLineDto{added(1, "package x")}}}}

		rows := NewFileDocumentDomain(file, []DiffLineDto{added(1, "package x")}, SyntaxColourer{}).Rows(ViewSplit)

		require.Len(t, rows, 1)
		assert.Nil(t, rows[0].Left)
		assert.Equal(t, 1, rows[0].Right.Number)
	})
	t.Run("A section of removed lines only keeps the gap logic going", func(t *testing.T) {
		pure := FileChangeDto{File: ChangedFileDto{Path: "a.txt"}, Sections: []ChangedSectionDto{{Lines: []DiffLineDto{removed(1, "x")}}}}
		tail := fillerLines(1, 12)

		rows := NewFileDocumentDomain(pure, tail, SyntaxColourer{}).Rows(ViewSplit)

		assert.Equal(t, RowLine, rows[0].Kind)
		assert.Equal(t, RowFold, rows[1].Kind)
	})
	t.Run("Notes come first and the whitespace note names the key", func(t *testing.T) {
		document := NewFileDocumentDomain(change, newVersion, SyntaxColourer{}).AddWhitespaceNote().AddNote("another")

		rows := document.Rows(ViewSplit)

		assert.Equal(t, RowNote, rows[0].Kind)
		assert.Equal(t, "only whitespace changed · press i to hide it", rows[0].Note)
		assert.Equal(t, "another", rows[1].Note)
		assert.Equal(t, -1, rows[0].ChangeIndex)
	})
	t.Run("A dimmed document has no bands on any line", func(t *testing.T) {
		document := NewFileDocumentDomain(change, newVersion, SyntaxColourer{})
		document.Dim()

		for _, row := range document.Rows(ViewSplit) {
			if row.Left != nil {
				assert.True(t, row.Left.Dimmed)
			}
		}
	})
	t.Run("The number column follows the longest version", func(t *testing.T) {
		document := NewFileDocumentDomain(FileChangeDto{File: ChangedFileDto{Path: "a.go"}}, fillerLines(1, 123), SyntaxColourer{})

		assert.Equal(t, 123, document.MaxNumber())
	})
}

func TestFileDocumentDomain_LinesNeverSeenInAFullVersionHaveNoSpans(t *testing.T) {
	withheld := FileChangeDto{File: ChangedFileDto{Path: "a.go"}, Sections: []ChangedSectionDto{{Lines: []DiffLineDto{{Kind: LineAdded, NewNumber: 7, Text: "package main"}}}}}

	rows := NewFileDocumentDomain(withheld, nil, SyntaxColourer{}).Rows(ViewSplit)

	assert.Empty(t, rows[0].Right.Spans)
}

func TestFileDocumentDomain_SyntaxSpansFollowTheNumbersOfEachSide(t *testing.T) {
	change := FileChangeDto{File: ChangedFileDto{Path: "a.go"}, Sections: []ChangedSectionDto{{Lines: []DiffLineDto{
		{Kind: LineRemoved, OldNumber: 1, Text: "// old comment"},
		{Kind: LineAdded, NewNumber: 1, Text: "package main"},
		{Kind: LineUnchanged, OldNumber: 2, NewNumber: 2, Text: "func main() {}"},
	}}}}
	newVersion := []DiffLineDto{{Kind: LineAdded, NewNumber: 1, Text: "package main"}, {Kind: LineUnchanged, OldNumber: 2, NewNumber: 2, Text: "func main() {}"}}

	rows := NewFileDocumentDomain(change, newVersion, SyntaxColourer{}).Rows(ViewSplit)

	require.Len(t, rows, 2)
	assert.Equal(t, canvas.ColourSyntaxComment, rows[0].Left.Spans[0].Colour, "the old side is coloured from the old version")
	assert.Equal(t, canvas.ColourSyntaxKeyword, rows[0].Right.Spans[0].Colour, "the new side is coloured from the new version")
	assert.Equal(t, canvas.ColourSyntaxKeyword, rows[1].Left.Spans[0].Colour)
	assert.Equal(t, canvas.ColourSyntaxKeyword, rows[1].Right.Spans[0].Colour)
}
