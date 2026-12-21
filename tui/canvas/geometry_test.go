package canvas

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNearest(t *testing.T) {
	// A 2 × 2 grid with a gap: left column, then a right column split top and bottom, and a far tile to the right.
	left := RectVo{X: 0, Y: 0, Width: 10, Height: 20}
	topRight := RectVo{X: 11, Y: 0, Width: 10, Height: 10}
	bottomRight := RectVo{X: 11, Y: 10, Width: 10, Height: 10}
	farRight := RectVo{X: 30, Y: 0, Width: 10, Height: 20}
	unrelated := RectVo{X: 22, Y: 30, Width: 5, Height: 5}
	candidates := []RectVo{left, topRight, bottomRight, farRight, unrelated}
	tests := []struct {
		name      string
		from      RectVo
		direction DirectionVo
		expected  int
		found     bool
	}{
		{name: "right from the left column: the overlapping nearest, top first", from: left, direction: DirectionRight, expected: 1, found: true},
		{name: "left from the bottom right: the left column", from: bottomRight, direction: DirectionLeft, expected: 0, found: true},
		{name: "down from the top right: the one below", from: topRight, direction: DirectionDown, expected: 2, found: true},
		{name: "up from the bottom right: the one above", from: bottomRight, direction: DirectionUp, expected: 1, found: true},
		{name: "an overlapping candidate wins over a nearer one that does not overlap", from: RectVo{X: 22, Y: 0, Width: 5, Height: 20}, direction: DirectionRight, expected: 3, found: true},
		{name: "a candidate that does not overlap is still found when none overlaps", from: bottomRight, direction: DirectionDown, expected: 4, found: true},
		{name: "nothing left of the left column", from: left, direction: DirectionLeft, expected: -1, found: false},
		{name: "nothing above the top right", from: topRight, direction: DirectionUp, expected: -1, found: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			index, found := Nearest(tt.from, candidates, tt.direction)

			assert.Equal(t, tt.found, found)
			assert.Equal(t, tt.expected, index)
		})
	}
}
