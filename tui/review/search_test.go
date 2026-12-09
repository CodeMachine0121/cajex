package review

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func textRow(kind LineKindVo, number int, text string) ReviewRowVo {
	return ReviewRowVo{Kind: RowLine, Left: &ReviewLineDomain{Kind: kind, Number: number, Text: text}, ChangeIndex: -1}
}

func TestReviewSearchDomain(t *testing.T) {
	rows := []ReviewRowVo{
		{Kind: RowNote, Note: "token in a note", ChangeIndex: -1},
		textRow(LineUnchanged, 1, "token and token"),
		{Kind: RowFold, Fold: FoldVo{Count: 9}, ChangeIndex: -1},
		textRow(LineUnchanged, 2, "none here"),
		textRow(LineAdded, 3, "a token"),
	}

	t.Run("Every occurrence on every shown line is a match; notes and folds are not searched", func(t *testing.T) {
		search := NewReviewSearchDomain()

		search.Set("token", rows)

		matches := search.Matches()
		assert.Len(t, matches, 3)
		assert.Equal(t, SearchMatchVo{Row: 1, Side: sideLeft, Number: 1, Range: CellMarkVo{Start: 0, End: 5}}, matches[0])
		assert.Equal(t, CellMarkVo{Start: 10, End: 15}, matches[1].Range)
		assert.Equal(t, "match 1 of 3", search.Status())
	})
	t.Run("The search is case-sensitive", func(t *testing.T) {
		search := NewReviewSearchDomain()

		search.Set("Token", rows)

		assert.Equal(t, "no matches", search.Status())
		_, found := search.Current()
		assert.False(t, found)
	})
	t.Run("n and N wrap round", func(t *testing.T) {
		search := NewReviewSearchDomain()
		search.Set("token", rows)

		search.Next()
		search.Next()
		search.Next()
		assert.Equal(t, "match 1 of 3", search.Status())
		search.Prev()
		assert.Equal(t, "match 3 of 3", search.Status())
		current, _ := search.Current()
		assert.Equal(t, 4, current.Row)
	})
	t.Run("Moving over no matches does nothing", func(t *testing.T) {
		search := NewReviewSearchDomain()
		search.Set("zzz", rows)

		search.Next()
		search.Prev()

		assert.Equal(t, "no matches", search.Status())
	})
	t.Run("An empty query matches nothing", func(t *testing.T) {
		search := NewReviewSearchDomain()

		search.Set("", rows)

		assert.Empty(t, search.Matches())
		assert.Equal(t, "", search.Query())
	})
	t.Run("In split view an unchanged line counts once, on its new side, and both sides of a change count", func(t *testing.T) {
		split := []ReviewRowVo{
			{Kind: RowLine, Left: &ReviewLineDomain{Kind: LineUnchanged, Number: 5, Text: "token"}, Right: &ReviewLineDomain{Kind: LineUnchanged, Number: 6, Text: "token"}, ChangeIndex: -1},
			{Kind: RowLine, Left: &ReviewLineDomain{Kind: LineRemoved, Number: 7, Text: "token"}, Right: &ReviewLineDomain{Kind: LineAdded, Number: 8, Text: "token"}, ChangeIndex: 0},
			{Kind: RowLine, Right: &ReviewLineDomain{Kind: LineAdded, Number: 9, Text: "token"}, ChangeIndex: 0},
		}
		search := NewReviewSearchDomain()

		search.Set("token", split)

		matches := search.Matches()
		assert.Len(t, matches, 4)
		assert.Equal(t, sideRight, matches[0].Side)
		assert.Equal(t, 6, matches[0].Number)
		assert.Equal(t, sideLeft, matches[1].Side)
		assert.Equal(t, sideRight, matches[2].Side)
	})
	t.Run("Marks of a side include the current match only on its own side", func(t *testing.T) {
		search := NewReviewSearchDomain()
		search.Set("token", rows)
		search.Next()

		marks, current := search.MarksOf(1, sideLeft)
		otherMarks, otherCurrent := search.MarksOf(1, sideRight)

		assert.Len(t, marks, 2)
		assert.Equal(t, &CellMarkVo{Start: 10, End: 15}, current)
		assert.Empty(t, otherMarks)
		assert.Nil(t, otherCurrent)
	})
	t.Run("Refresh keeps the current match where it still exists and otherwise starts over", func(t *testing.T) {
		search := NewReviewSearchDomain()
		search.Set("token", rows)
		search.Next()
		search.Next()

		search.Refresh(append([]ReviewRowVo{textRow(LineUnchanged, 0, "a token")}, rows...))
		assert.Equal(t, "match 4 of 4", search.Status())
		search.Refresh(rows[:2])
		assert.Equal(t, "match 1 of 2", search.Status())
		search.Refresh(nil)
		assert.Equal(t, "no matches", search.Status())
	})
	t.Run("Clear ends the search", func(t *testing.T) {
		search := NewReviewSearchDomain()
		search.Set("token", rows)

		search.Clear()

		assert.Equal(t, "", search.Query())
		assert.Empty(t, search.Matches())
	})
}
