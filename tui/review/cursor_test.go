package review

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// unifiedRows builds unified rows: "=" unchanged, "-" removed, "+" added; changes[i] numbers the change of row i.
func unifiedRows(kinds string, changes []int) []ReviewRowVo {
	rows := make([]ReviewRowVo, 0, len(kinds))
	oldNumber, newNumber := 0, 0
	for index, kind := range kinds {
		line := &ReviewLineDomain{}
		switch kind {
		case '=':
			oldNumber, newNumber = oldNumber+1, newNumber+1
			line.Kind, line.Number = LineUnchanged, newNumber
		case '-':
			oldNumber++
			line.Kind, line.Number = LineRemoved, oldNumber
		case '+':
			newNumber++
			line.Kind, line.Number = LineAdded, newNumber
		}
		rows = append(rows, ReviewRowVo{Kind: RowLine, Left: line, ChangeIndex: changes[index]})
	}
	return rows
}

func TestReviewCursorDomain_Moving(t *testing.T) {
	rows := unifiedRows("==========", []int{-1, -1, -1, -1, -1, -1, -1, -1, -1, -1})

	t.Run("Moving scrolls only when the cursor reaches an edge", func(t *testing.T) {
		cursor := NewReviewCursorDomain()

		cursor.Move(rows, 3, 4)
		assert.Equal(t, 0, cursor.Top())
		cursor.Move(rows, 1, 4)
		assert.Equal(t, 1, cursor.Top())
		cursor.Move(rows, -4, 4)
		assert.Equal(t, 0, cursor.Index())
		assert.Equal(t, 0, cursor.Top())
	})
	t.Run("The cursor stops at both ends", func(t *testing.T) {
		cursor := NewReviewCursorDomain()

		cursor.Move(rows, 99, 4)
		assert.Equal(t, 9, cursor.Index())
		cursor.Move(rows, -99, 4)
		assert.Equal(t, 0, cursor.Index())
	})
	t.Run("Half a view moves by half the height", func(t *testing.T) {
		cursor := NewReviewCursorDomain()

		cursor.MoveHalfViews(rows, 1, 6)
		assert.Equal(t, 3, cursor.Index())
		cursor.MoveHalfViews(rows, -1, 6)
		assert.Equal(t, 0, cursor.Index())
		cursor.MoveHalfViews(rows, 1, 1)
		assert.Equal(t, 1, cursor.Index())
	})
	t.Run("Sideways moves by the step and never below the start", func(t *testing.T) {
		cursor := NewReviewCursorDomain()

		cursor.ScrollSideways(sidewaysStep)
		assert.Equal(t, 8, cursor.Offset())
		cursor.ScrollSideways(-sidewaysStep * 3)
		assert.Equal(t, 0, cursor.Offset())
	})
	t.Run("Goto puts a row that was off screen a third of the way down and leaves a visible one alone", func(t *testing.T) {
		cursor := NewReviewCursorDomain()

		cursor.GoTo(rows, 8, 6)
		assert.Equal(t, 8, cursor.Index())
		assert.Equal(t, 4, cursor.Top(), "clamped so the view is full")
		cursor.GoTo(rows, 5, 6)
		assert.Equal(t, 4, cursor.Top())
		cursor.GoTo(rows, 99, 6)
		assert.Equal(t, 9, cursor.Index())
	})
	t.Run("Fit pulls the view back when the rows got shorter", func(t *testing.T) {
		cursor := NewReviewCursorDomain()
		cursor.GoTo(rows, 9, 4)

		cursor.Fit(rows[:5], 4)

		assert.Equal(t, 4, cursor.Index())
		assert.Equal(t, 1, cursor.Top())
	})
	t.Run("Reset goes back to the start", func(t *testing.T) {
		cursor := NewReviewCursorDomain()
		cursor.GoTo(rows, 9, 4)
		cursor.ScrollSideways(8)

		cursor.Reset()

		assert.Equal(t, 0, cursor.Index()+cursor.Top()+cursor.Offset())
	})
}

func TestReviewCursorDomain_Changes(t *testing.T) {
	//                       0    1   2   3   4    5   6   7   8
	rows := unifiedRows("=-+==-=+=", []int{-1, 0, 0, -1, -1, 1, -1, 2, -1})

	t.Run("n goes to the first row of each change in turn and then reports none", func(t *testing.T) {
		cursor := NewReviewCursorDomain()

		assert.True(t, cursor.NextChange(rows, 20))
		assert.Equal(t, 1, cursor.Index())
		assert.True(t, cursor.NextChange(rows, 20))
		assert.Equal(t, 5, cursor.Index())
		assert.True(t, cursor.NextChange(rows, 20))
		assert.Equal(t, 7, cursor.Index())
		assert.False(t, cursor.NextChange(rows, 20))
		assert.Equal(t, 7, cursor.Index())
	})
	t.Run("From the middle of a change n goes to the next change", func(t *testing.T) {
		cursor := NewReviewCursorDomain()
		cursor.Move(rows, 2, 20)

		assert.True(t, cursor.NextChange(rows, 20))
		assert.Equal(t, 5, cursor.Index())
	})
	t.Run("N goes back one change at a time and never lands in the change it is in", func(t *testing.T) {
		cursor := NewReviewCursorDomain()
		cursor.Move(rows, 8, 20)

		assert.True(t, cursor.PrevChange(rows, 20))
		assert.Equal(t, 7, cursor.Index())
		assert.True(t, cursor.PrevChange(rows, 20))
		assert.Equal(t, 5, cursor.Index())
		assert.True(t, cursor.PrevChange(rows, 20))
		assert.Equal(t, 1, cursor.Index())
		assert.False(t, cursor.PrevChange(rows, 20))
		cursor.Move(rows, 1, 20)
		assert.False(t, cursor.PrevChange(rows, 20), "the second row of the first change has no earlier change")
	})
	t.Run("First and last change", func(t *testing.T) {
		cursor := NewReviewCursorDomain()

		assert.True(t, cursor.LastChange(rows, 20))
		assert.Equal(t, 7, cursor.Index())
		assert.True(t, cursor.FirstChange(rows, 20))
		assert.Equal(t, 1, cursor.Index())
	})
	t.Run("A file without changes has none to go to", func(t *testing.T) {
		quiet := unifiedRows("===", []int{-1, -1, -1})
		cursor := NewReviewCursorDomain()

		assert.False(t, cursor.NextChange(quiet, 20))
		assert.False(t, cursor.PrevChange(quiet, 20))
		assert.False(t, cursor.FirstChange(quiet, 20))
		assert.False(t, cursor.LastChange(quiet, 20))
		assert.False(t, cursor.PrevChange(nil, 20))
	})
}

// numberedRows are unchanged unified rows with the given new numbers.
func numberedRows(numbers ...int) []ReviewRowVo {
	rows := make([]ReviewRowVo, 0, len(numbers))
	for _, number := range numbers {
		rows = append(rows, ReviewRowVo{Kind: RowLine, Left: &ReviewLineDomain{Kind: LineUnchanged, Number: number}, ChangeIndex: -1})
	}
	return rows
}

func TestReviewCursorDomain_Anchor(t *testing.T) {
	t.Run("Rows added below keep the reader on the same line at the same place on screen", func(t *testing.T) {
		before := numberedRows(1, 2, 3, 4, 5, 6, 7, 8, 9, 10)
		cursor := NewReviewCursorDomain()
		cursor.GoTo(before, 6, 4)
		anchor := cursor.Anchor(before)

		after := NewReviewCursorDomain()
		after.Restore(numberedRows(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13), anchor, 4)

		assert.Equal(t, LineAnchorVo{NewNumber: 7, ScreenRow: cursor.Index() - cursor.Top()}, anchor)
		assert.Equal(t, cursor.Index(), after.Index())
		assert.Equal(t, cursor.Top(), after.Top())
	})
	t.Run("Rows added above move the reader's row but keep its number and screen row", func(t *testing.T) {
		before := []ReviewRowVo{{Kind: RowFold, Fold: FoldVo{FromNew: 1, ToNew: 5, Count: 5}, ChangeIndex: -1}}
		before = append(before, numberedRows(6, 7, 8, 9, 10, 11)...)
		cursor := NewReviewCursorDomain()
		cursor.GoTo(before, 4, 3)
		anchor := cursor.Anchor(before)

		after := NewReviewCursorDomain()
		after.Restore(append(before[:1:1], append(numberedRows(100, 101, 102), numberedRows(6, 7, 8, 9, 10, 11)...)...), anchor, 3)

		assert.Equal(t, 7, after.Index())
		assert.Equal(t, anchor.ScreenRow, after.Index()-after.Top())
	})
	t.Run("A removed line is found by its old number", func(t *testing.T) {
		rows := unifiedRows("=-=", []int{-1, 0, -1})
		cursor := NewReviewCursorDomain()
		cursor.Move(rows, 1, 5)

		anchor := cursor.Anchor(rows)
		restored := NewReviewCursorDomain()
		restored.Restore(unifiedRows("=+-=", []int{-1, 0, 0, -1}), LineAnchorVo{OldNumber: anchor.OldNumber, ScreenRow: 0}, 5)

		assert.Equal(t, 2, anchor.OldNumber)
		assert.Equal(t, 0, anchor.NewNumber)
		assert.Equal(t, 2, restored.Index())
	})
	t.Run("A removed line that is gone is replaced by the line next to it, not the top of the file", func(t *testing.T) {
		before := unifiedRows("====-=====", []int{-1, -1, -1, -1, 0, -1, -1, -1, -1, -1})
		cursor := NewReviewCursorDomain()
		cursor.Move(before, 4, 20)

		anchor := cursor.Anchor(before)
		restored := NewReviewCursorDomain()
		restored.Restore(unifiedRows("=========", []int{-1, -1, -1, -1, -1, -1, -1, -1, -1}), anchor, 20)

		assert.Equal(t, 5, anchor.NeighbourNew)
		assert.Equal(t, 4, restored.Index(), "new line 5 sits at row 4 now")
	})
	t.Run("A removed line at the very end looks back for its neighbour", func(t *testing.T) {
		rows := unifiedRows("==-", []int{-1, -1, 0})
		cursor := NewReviewCursorDomain()
		cursor.Move(rows, 2, 20)

		assert.Equal(t, 2, cursor.Anchor(rows).NeighbourNew)
		assert.Equal(t, 0, ReviewRowsVo(unifiedRows("-", []int{0})).NewNumberNear(0))
	})
	t.Run("A fold is found by the first line it hid, even in split rows", func(t *testing.T) {
		split := []ReviewRowVo{
			{Kind: RowFold, Fold: FoldVo{FromNew: 12, ToNew: 20, Count: 9}, ChangeIndex: -1},
			{Kind: RowLine, Left: &ReviewLineDomain{Kind: LineRemoved, Number: 3}, ChangeIndex: 0},
			{Kind: RowLine, Left: &ReviewLineDomain{Kind: LineUnchanged, Number: 40}, Right: &ReviewLineDomain{Kind: LineUnchanged, Number: 42}, ChangeIndex: -1},
		}
		cursor := NewReviewCursorDomain()

		folded := cursor.Anchor(split)
		cursor.Move(split, 2, 5)
		onLine := cursor.Anchor(split)
		restored := NewReviewCursorDomain()
		restored.Restore(split, LineAnchorVo{FoldFromNew: 12}, 5)

		assert.Equal(t, LineAnchorVo{FoldFromNew: 12}, folded)
		assert.Equal(t, 42, onLine.NewNumber)
		assert.Equal(t, 0, restored.Index())
	})
	t.Run("A line that is gone is replaced by the nearest one", func(t *testing.T) {
		restored := NewReviewCursorDomain()

		restored.Restore(numberedRows(1, 2, 3, 20, 21), LineAnchorVo{NewNumber: 19}, 5)

		assert.Equal(t, 3, restored.Index())
	})
	t.Run("No rows resets the cursor and a note row anchors nothing", func(t *testing.T) {
		cursor := NewReviewCursorDomain()
		cursor.ScrollSideways(8)
		cursor.Restore(nil, LineAnchorVo{NewNumber: 3}, 5)
		notes := []ReviewRowVo{{Kind: RowNote, Note: "x", ChangeIndex: -1}}

		assert.Equal(t, 0, cursor.Offset())
		assert.Equal(t, LineAnchorVo{}, NewReviewCursorDomain().Anchor(notes))
		assert.Equal(t, LineAnchorVo{}, NewReviewCursorDomain().Anchor(nil))
	})
	t.Run("Restore clamps the screen row to the rows there are", func(t *testing.T) {
		restored := NewReviewCursorDomain()

		restored.Restore(numberedRows(1, 2, 3), LineAnchorVo{NewNumber: 1, ScreenRow: 9}, 5)

		assert.Equal(t, 0, restored.Index())
		assert.Equal(t, 0, restored.Top())
	})
}

func TestReviewCursorDomain_Scroll(t *testing.T) {
	rows := unifiedRows("====================", make([]int, 20))
	tests := []struct {
		name                   string
		startIndex, startTop   int
		delta                  int
		rows                   []ReviewRowVo
		expectIndex, expectTop int
	}{
		{name: "Scrolling down takes the Current Line along when it would leave the top", startIndex: 0, delta: 3, rows: rows, expectIndex: 3, expectTop: 3},
		{name: "A Current Line still on screen stays where it is", startIndex: 4, delta: 3, rows: rows, expectIndex: 4, expectTop: 3},
		{name: "Scrolling never goes past the last screenful", startIndex: 0, delta: 100, rows: rows, expectIndex: 15, expectTop: 15},
		{name: "Scrolling up takes the Current Line along when it would leave the bottom", startIndex: 19, startTop: 15, delta: -3, rows: rows, expectIndex: 16, expectTop: 12},
		{name: "Scrolling up never goes past the first row", startIndex: 2, startTop: 1, delta: -3, rows: rows, expectIndex: 2, expectTop: 0},
		{name: "A file shorter than the view does not scroll", startIndex: 1, delta: 3, rows: rows[:3], expectIndex: 1, expectTop: 0},
		{name: "No rows leave the cursor at the start", delta: 3, rows: nil, expectIndex: 0, expectTop: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cursor := NewReviewCursorDomain()
			cursor.GoTo(tt.rows, tt.startTop, 5)
			cursor.Move(tt.rows, tt.startIndex-cursor.Index(), 5)

			cursor.Scroll(tt.rows, tt.delta, 5)

			assert.Equal(t, tt.expectIndex, cursor.Index())
			assert.Equal(t, tt.expectTop, cursor.Top())
		})
	}
}
