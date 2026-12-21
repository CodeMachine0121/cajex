package canvas

// RectVo is a rectangle of terminal cells.
type RectVo struct{ X, Y, Width, Height int }

// CursorPositionVo is a cell, counted from the top left corner of whatever it lies in.
type CursorPositionVo struct{ Column, Row int }

// TextCursorVo is where a program left its text cursor, and whether it hid it (DECTCEM off) to draw a cursor of its own
// there. A hidden cursor still marks the cell an input method composes at.
type TextCursorVo struct {
	Position CursorPositionVo
	Hidden   bool
}

// Contains is true when the cell lies inside the rectangle.
func (r RectVo) Contains(column, row int) bool {
	return column >= r.X && column < r.X+r.Width && row >= r.Y && row < r.Y+r.Height
}

// Inside is the cell translated into the rectangle's own cells, held inside it.
func (r RectVo) Inside(column, row int) CursorPositionVo {
	return CursorPositionVo{Column: max(min(column-r.X, r.Width-1), 0), Row: max(min(row-r.Y, r.Height-1), 0)}
}

// GapTo is the distance from this rectangle to the candidate in a direction, and whether the candidate lies wholly in
// that direction.
func (r RectVo) GapTo(candidate RectVo, direction DirectionVo) (int, bool) {
	switch direction {
	case DirectionRight:
		return candidate.X - (r.X + r.Width), candidate.X >= r.X+r.Width
	case DirectionLeft:
		return r.X - (candidate.X + candidate.Width), candidate.X+candidate.Width <= r.X
	case DirectionDown:
		return candidate.Y - (r.Y + r.Height), candidate.Y >= r.Y+r.Height
	default:
		return r.Y - (candidate.Y + candidate.Height), candidate.Y+candidate.Height <= r.Y
	}
}

// OverlapsOnOtherAxis is true when the candidate shares rows (moving left or right) or columns (moving up or down)
// with this rectangle.
func (r RectVo) OverlapsOnOtherAxis(candidate RectVo, direction DirectionVo) bool {
	if direction == DirectionLeft || direction == DirectionRight {
		return candidate.Y < r.Y+r.Height && r.Y < candidate.Y+candidate.Height
	}
	return candidate.X < r.X+r.Width && r.X < candidate.X+candidate.Width
}

// DirectionVo is a way to move between tiles.
type DirectionVo int

// The four ways to move between tiles.
const (
	DirectionLeft DirectionVo = iota
	DirectionRight
	DirectionUp
	DirectionDown
)

// Nearest is the index of the candidate next to from in a direction: candidates that overlap it on the other axis
// first, then the nearest, then the topmost and leftmost. A candidate not wholly in that direction (from itself
// included) is never chosen; false when none is left.
func Nearest(from RectVo, candidates []RectVo, direction DirectionVo) (int, bool) {
	best, bestOverlaps, bestGap := -1, false, 0
	for index, candidate := range candidates {
		gap, inDirection := from.GapTo(candidate, direction)
		if !inDirection {
			continue
		}
		overlaps := from.OverlapsOnOtherAxis(candidate, direction)
		switch {
		case best < 0,
			overlaps && !bestOverlaps,
			overlaps == bestOverlaps && gap < bestGap,
			overlaps == bestOverlaps && gap == bestGap &&
				(candidate.Y < candidates[best].Y || (candidate.Y == candidates[best].Y && candidate.X < candidates[best].X)):
			best, bestOverlaps, bestGap = index, overlaps, gap
		}
	}
	return best, best >= 0
}
