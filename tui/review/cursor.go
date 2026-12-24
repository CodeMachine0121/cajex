package review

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
func (c *ReviewCursorDomain) Move(rows ReviewRowsVo, delta, viewHeight int) {
	c.index = max(min(c.index+delta, len(rows)-1), 0)
	c.top = max(min(c.top, c.index), c.index-viewHeight+1, 0)
}

// Scroll moves the view by delta rows, never past the first or the last row, and keeps the Current Line on screen by
// taking it along when it would leave the view: what the mouse wheel does.
func (c *ReviewCursorDomain) Scroll(rows ReviewRowsVo, delta, viewHeight int) {
	viewHeight = max(viewHeight, 1)
	c.top = max(min(c.top+delta, len(rows)-viewHeight), 0)
	c.index = max(min(c.index, c.top+viewHeight-1, len(rows)-1), c.top, 0)
	if len(rows) == 0 {
		c.index = 0
	}
}

// MoveHalfViews moves by half a view.
func (c *ReviewCursorDomain) MoveHalfViews(rows ReviewRowsVo, delta, viewHeight int) {
	c.Move(rows, delta*max(viewHeight/2, 1), viewHeight)
}

// Fit keeps the cursor and the scroll position valid after the rows or the view changed size.
func (c *ReviewCursorDomain) Fit(rows ReviewRowsVo, viewHeight int) {
	c.Move(rows, 0, viewHeight)
	c.top = min(c.top, max(len(rows)-viewHeight, 0))
}

// GoTo puts the Current Line on a row; when the row is off screen it lands a third of the way down the view.
func (c *ReviewCursorDomain) GoTo(rows ReviewRowsVo, index, viewHeight int) {
	c.index = max(min(index, len(rows)-1), 0)
	if c.index < c.top || c.index >= c.top+viewHeight {
		c.top = max(c.index-viewHeight/3, 0)
	}
	c.Fit(rows, viewHeight)
}

// NextChange puts the Current Line on the first row of the next change; false when there is none.
func (c *ReviewCursorDomain) NextChange(rows ReviewRowsVo, viewHeight int) bool {
	for _, first := range rows.FirstRowsOfChanges() {
		if first > c.index {
			c.GoTo(rows, first, viewHeight)
			return true
		}
	}
	return false
}

// PrevChange puts the Current Line on the first row of the change before the current one; false when there is none.
func (c *ReviewCursorDomain) PrevChange(rows ReviewRowsVo, viewHeight int) bool {
	here := -1
	if c.index < len(rows) {
		here = rows[c.index].ChangeIndex
	}
	previous := -1
	for _, first := range rows.FirstRowsOfChanges() {
		if first < c.index && rows[first].ChangeIndex != here {
			previous = first
		}
	}
	if previous < 0 {
		return false
	}
	c.GoTo(rows, previous, viewHeight)
	return true
}

// FirstChange puts the Current Line on the first change; false when the file has none.
func (c *ReviewCursorDomain) FirstChange(rows ReviewRowsVo, viewHeight int) bool {
	firsts := rows.FirstRowsOfChanges()
	if len(firsts) == 0 {
		return false
	}
	c.GoTo(rows, firsts[0], viewHeight)
	return true
}

// LastChange puts the Current Line on the last change; false when the file has none.
func (c *ReviewCursorDomain) LastChange(rows ReviewRowsVo, viewHeight int) bool {
	firsts := rows.FirstRowsOfChanges()
	if len(firsts) == 0 {
		return false
	}
	c.GoTo(rows, firsts[len(firsts)-1], viewHeight)
	return true
}

// ScrollSideways scrolls long lines by delta columns, never past the start.
func (c *ReviewCursorDomain) ScrollSideways(delta int) { c.offset = max(c.offset+delta, 0) }

// Anchor names the Current Line by its new number (its old number for a removed line, the fold's first line for a
// fold).
func (c *ReviewCursorDomain) Anchor(rows ReviewRowsVo) LineAnchorVo {
	anchor := LineAnchorVo{ScreenRow: c.index - c.top}
	if c.index >= len(rows) {
		return anchor
	}
	row := rows[c.index]
	if number, shown := row.NewNumber(); shown {
		anchor.NewNumber = number
	} else if row.Kind == RowLine && row.Left != nil {
		anchor.OldNumber = row.Left.Number
		anchor.NeighbourNew = rows.NewNumberNear(c.index)
	} else if row.Kind == RowFold {
		anchor.FoldFromNew = row.Fold.FromNew
	}
	return anchor
}

// Restore puts the Current Line back on the line the anchor names, on the same screen row; a line that is gone is
// replaced by the nearest one.
func (c *ReviewCursorDomain) Restore(rows ReviewRowsVo, anchor LineAnchorVo, viewHeight int) {
	if len(rows) == 0 {
		c.Reset()
		return
	}
	found := rows.IndexNear(anchor)
	c.index = found
	c.top = max(found-anchor.ScreenRow, 0)
	c.Fit(rows, viewHeight)
}
