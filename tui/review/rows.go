package review

import "math"

// RowKindVo says what a row of the changes area is.
type RowKindVo int

// The kinds of row.
const (
	RowLine RowKindVo = iota
	RowFold
	RowNote
)

// RowViewVo is how rows show the two versions of a line.
type RowViewVo int

// The views: old and new side by side, or one below the other.
const (
	ViewSplit RowViewVo = iota
	ViewUnified
)

// FoldVo is a hidden stretch of unchanged lines, by the new numbers of the lines.
type FoldVo struct {
	FromNew int
	ToNew   int
	Count   int
}

// ReviewRowVo is one row of the changes area.
type ReviewRowVo struct {
	Kind RowKindVo
	// Left is the old side in split view (nil: blank) and the one line in unified view.
	Left *ReviewLineDomain
	// Right is the new side in split view; nil in unified view.
	Right *ReviewLineDomain
	// Fold is the hidden stretch of a RowFold.
	Fold FoldVo
	// Hidden are the unchanged lines a RowFold hides, so a search finds them.
	Hidden []DiffLineDto
	// Note is the text of a RowNote.
	Note string
	// ChangeIndex numbers the change a row belongs to; -1 for unchanged, fold and note rows.
	ChangeIndex int
}

// NewNumber is the new-version number the row shows, if it shows one.
func (r ReviewRowVo) NewNumber() (int, bool) {
	switch {
	case r.Kind != RowLine:
		return 0, false
	case r.Right != nil:
		return r.Right.Number, true
	case r.Left != nil && r.Left.Kind != LineRemoved:
		return r.Left.Number, true
	}
	return 0, false
}

// IsAt is true for the row that shows the very line, or the fold, the anchor names.
func (r ReviewRowVo) IsAt(anchor LineAnchorVo) bool {
	number, shown := r.NewNumber()
	switch {
	case anchor.NewNumber > 0 && shown && number == anchor.NewNumber:
		return true
	case anchor.OldNumber > 0 && r.Kind == RowLine && r.Left != nil && r.Left.Kind == LineRemoved && r.Left.Number == anchor.OldNumber:
		return true
	}
	return anchor.FoldFromNew > 0 && r.Kind == RowFold && r.Fold.FromNew == anchor.FoldFromNew
}

// SearchedLines are the lines of the row a search looks through: those a fold hides, else those it shows. An unchanged
// line shows on both sides of a split row but is one line: only its new side counts.
func (r ReviewRowVo) SearchedLines() []searchedLineVo {
	var lines []searchedLineVo
	switch r.Kind {
	case RowFold:
		for _, line := range r.Hidden {
			lines = append(lines, searchedLineVo{Side: sideRight, Kind: LineUnchanged, Number: line.NewNumber, Text: line.Text, InFold: true})
		}
	case RowLine:
		if r.Left != nil && (r.Right == nil || r.Left.Kind != LineUnchanged) {
			lines = append(lines, searchedLineVo{Side: sideLeft, Kind: r.Left.Kind, Number: r.Left.Number, Text: r.Left.Text})
		}
		if r.Right != nil {
			lines = append(lines, searchedLineVo{Side: sideRight, Kind: r.Right.Kind, Number: r.Right.Number, Text: r.Right.Text})
		}
	}
	return lines
}

// ReviewRowsVo are the rows of a document in one view, top to bottom.
type ReviewRowsVo []ReviewRowVo

// FirstRowsOfChanges lists the first row of every change, in order.
func (r ReviewRowsVo) FirstRowsOfChanges() []int {
	var firsts []int
	for index, row := range r {
		if row.ChangeIndex >= 0 && (index == 0 || r[index-1].ChangeIndex != row.ChangeIndex) {
			firsts = append(firsts, index)
		}
	}
	return firsts
}

// NewNumberNear is the new number of the first row after index that shows one, else of the last row before it.
func (r ReviewRowsVo) NewNumberNear(index int) int {
	for after := index + 1; after < len(r); after++ {
		if number, shown := r[after].NewNumber(); shown {
			return number
		}
	}
	for before := index - 1; before >= 0; before-- {
		if number, shown := r[before].NewNumber(); shown {
			return number
		}
	}
	return 0
}

// IndexNear is the row of the line the anchor names, or, when that line is gone, the row whose new number is nearest.
func (r ReviewRowsVo) IndexNear(anchor LineAnchorVo) int {
	nearest, distance := 0, math.MaxInt
	nearTo := max(anchor.NewNumber, anchor.NeighbourNew)
	for index, row := range r {
		if row.IsAt(anchor) {
			return index
		}
		number, shown := row.NewNumber()
		if gap := max(number-nearTo, nearTo-number); shown && nearTo > 0 && gap < distance {
			nearest, distance = index, gap
		}
	}
	return nearest
}
