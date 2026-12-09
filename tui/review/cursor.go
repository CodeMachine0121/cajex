package review

import "math"

// LineAnchorVo names the line the Developer reads, so it can be found again after the rows changed.
type LineAnchorVo struct {
	OldNumber   int
	NewNumber   int
	FoldFromNew int
	// NeighbourNew is the new number of the nearest line with one, for a removed line that has none.
	NeighbourNew int
	ScreenRow    int
}

// ReviewCursorDomain is the Current Line and the scroll position of the changes area.
type ReviewCursorDomain struct {
	index  int
	top    int
	offset int
}

// NewReviewCursorDomain starts on the first row.
func NewReviewCursorDomain() *ReviewCursorDomain { return &ReviewCursorDomain{} }

// Index is the Current Line's row.
func (c *ReviewCursorDomain) Index() int { return c.index }

// Top is the first row on screen.
func (c *ReviewCursorDomain) Top() int { return c.top }

// Offset is how many columns long lines are scrolled sideways.
func (c *ReviewCursorDomain) Offset() int { return c.offset }

// Reset puts the cursor back on the first row of the first screen, unscrolled.
func (c *ReviewCursorDomain) Reset() { *c = ReviewCursorDomain{} }

// Move moves the Current Line by delta rows and scrolls when it reaches an edge.
func (c *ReviewCursorDomain) Move(rows []ReviewRowVo, delta, viewHeight int) {
	c.index = max(min(c.index+delta, len(rows)-1), 0)
	c.top = max(min(c.top, c.index), c.index-viewHeight+1, 0)
}

// Scroll moves the view by delta rows, never past the first or the last row, and keeps the Current Line on screen by
// taking it along when it would leave the view: what the mouse wheel does.
func (c *ReviewCursorDomain) Scroll(rows []ReviewRowVo, delta, viewHeight int) {
	viewHeight = max(viewHeight, 1)
	c.top = max(min(c.top+delta, len(rows)-viewHeight), 0)
	c.index = max(min(c.index, c.top+viewHeight-1, len(rows)-1), c.top, 0)
	if len(rows) == 0 {
		c.index = 0
	}
}

// Page moves by half a view.
func (c *ReviewCursorDomain) Page(rows []ReviewRowVo, delta, viewHeight int) {
	c.Move(rows, delta*max(viewHeight/2, 1), viewHeight)
}

// Fit keeps the cursor and the scroll position valid after the rows or the view changed size.
func (c *ReviewCursorDomain) Fit(rows []ReviewRowVo, viewHeight int) {
	c.Move(rows, 0, viewHeight)
	c.top = min(c.top, max(len(rows)-viewHeight, 0))
}

// Goto puts the Current Line on a row; when the row is off screen it lands a third of the way down the view.
func (c *ReviewCursorDomain) Goto(rows []ReviewRowVo, index, viewHeight int) {
	c.index = max(min(index, len(rows)-1), 0)
	if c.index < c.top || c.index >= c.top+viewHeight {
		c.top = max(c.index-viewHeight/3, 0)
	}
	c.Fit(rows, viewHeight)
}

// firstRowsOfChanges lists the first row of every change, in order.
func firstRowsOfChanges(rows []ReviewRowVo) []int {
	var firsts []int
	for index, row := range rows {
		if row.ChangeIndex >= 0 && (index == 0 || rows[index-1].ChangeIndex != row.ChangeIndex) {
			firsts = append(firsts, index)
		}
	}
	return firsts
}

// NextChange puts the Current Line on the first row of the next change; false when there is none.
func (c *ReviewCursorDomain) NextChange(rows []ReviewRowVo, viewHeight int) bool {
	for _, first := range firstRowsOfChanges(rows) {
		if first > c.index {
			c.Goto(rows, first, viewHeight)
			return true
		}
	}
	return false
}

// PrevChange puts the Current Line on the first row of the change before the current one; false when there is none.
func (c *ReviewCursorDomain) PrevChange(rows []ReviewRowVo, viewHeight int) bool {
	here := -1
	if c.index < len(rows) {
		here = rows[c.index].ChangeIndex
	}
	previous := -1
	for _, first := range firstRowsOfChanges(rows) {
		if first < c.index && rows[first].ChangeIndex != here {
			previous = first
		}
	}
	if previous < 0 {
		return false
	}
	c.Goto(rows, previous, viewHeight)
	return true
}

// FirstChange puts the Current Line on the first change; false when the file has none.
func (c *ReviewCursorDomain) FirstChange(rows []ReviewRowVo, viewHeight int) bool {
	firsts := firstRowsOfChanges(rows)
	if len(firsts) == 0 {
		return false
	}
	c.Goto(rows, firsts[0], viewHeight)
	return true
}

// LastChange puts the Current Line on the last change; false when the file has none.
func (c *ReviewCursorDomain) LastChange(rows []ReviewRowVo, viewHeight int) bool {
	firsts := firstRowsOfChanges(rows)
	if len(firsts) == 0 {
		return false
	}
	c.Goto(rows, firsts[len(firsts)-1], viewHeight)
	return true
}

// Sideways scrolls long lines by delta columns, never past the start.
func (c *ReviewCursorDomain) Sideways(delta int) { c.offset = max(c.offset+delta, 0) }

// rowNewNumber is the new-version number a row shows, if it shows one.
func rowNewNumber(row ReviewRowVo) (int, bool) {
	switch {
	case row.Kind != RowLine:
		return 0, false
	case row.Right != nil:
		return row.Right.Number, true
	case row.Left != nil && row.Left.Kind != LineRemoved:
		return row.Left.Number, true
	}
	return 0, false
}

// Anchor names the Current Line by its new number (its old number for a removed line, the fold's first line for a fold).
func (c *ReviewCursorDomain) Anchor(rows []ReviewRowVo) LineAnchorVo {
	anchor := LineAnchorVo{ScreenRow: c.index - c.top}
	if c.index >= len(rows) {
		return anchor
	}
	row := rows[c.index]
	if number, shown := rowNewNumber(row); shown {
		anchor.NewNumber = number
	} else if row.Kind == RowLine && row.Left != nil {
		anchor.OldNumber = row.Left.Number
		anchor.NeighbourNew = neighbourNewNumber(rows, c.index)
	} else if row.Kind == RowFold {
		anchor.FoldFromNew = row.Fold.FromNew
	}
	return anchor
}

// Restore puts the Current Line back on the line the anchor names, on the same screen row; a line that is gone is
// replaced by the nearest one.
func (c *ReviewCursorDomain) Restore(rows []ReviewRowVo, anchor LineAnchorVo, viewHeight int) {
	if len(rows) == 0 {
		c.Reset()
		return
	}
	found, nearest, distance := -1, 0, math.MaxInt
	nearTo := max(anchor.NewNumber, anchor.NeighbourNew)
	for index, row := range rows {
		number, shown := rowNewNumber(row)
		switch {
		case anchor.NewNumber > 0 && shown && number == anchor.NewNumber:
			found = index
		case anchor.OldNumber > 0 && row.Kind == RowLine && row.Left != nil && row.Left.Kind == LineRemoved && row.Left.Number == anchor.OldNumber:
			found = index
		case anchor.FoldFromNew > 0 && row.Kind == RowFold && row.Fold.FromNew == anchor.FoldFromNew:
			found = index
		}
		if found >= 0 {
			break
		}
		if shown && nearTo > 0 {
			if gap := abs(number - nearTo); gap < distance {
				nearest, distance = index, gap
			}
		}
	}
	if found < 0 {
		found = nearest
	}
	c.index = found
	c.top = max(found-anchor.ScreenRow, 0)
	c.Fit(rows, viewHeight)
}

// neighbourNewNumber is the new number of the first row after index that shows one, else of the last row before it.
func neighbourNewNumber(rows []ReviewRowVo, index int) int {
	for after := index + 1; after < len(rows); after++ {
		if number, shown := rowNewNumber(rows[after]); shown {
			return number
		}
	}
	for before := index - 1; before >= 0; before-- {
		if number, shown := rowNewNumber(rows[before]); shown {
			return number
		}
	}
	return 0
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
