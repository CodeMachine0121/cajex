package canvas

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestPlaceAt(t *testing.T) {
	page := []string{"aaaaaa", "bbbbbb"}

	placed := PlaceAt(page, []string{"XX", "YY", "ZZ"}, 2, 1)

	assert.Equal(t, []string{"aaaaaa", "bbXXbb"}, placed, "rows below the page are dropped and the page is not changed")
	assert.Equal(t, []string{"aaaaaa", "bbbbbb"}, page)
}

func TestPlaceOver(t *testing.T) {
	page := []string{"..........", "..........", "..........", ".........."}
	tests := []struct {
		name     string
		how      PlacementVo
		expected []string
	}{
		{name: "Centred sits in the middle columns, a third down", how: Centred, expected: []string{"..........", "....XX....", "..........", ".........."}},
		{name: "Inset sits two columns in and one row down", how: Inset, expected: []string{"..........", "..XX......", "..........", ".........."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, PlaceOver(page, []string{"XX"}, 10, 4, tt.how))
		})
	}
}

func TestLines(t *testing.T) {
	tests := []struct {
		name     string
		actual   string
		expected string
	}{
		{name: "Fit pads a short line", actual: Fit("ab", 4), expected: "ab  "},
		{name: "Fit cuts a long line with an ellipsis", actual: Fit("abcdef", 4), expected: "abc…"},
		{name: "Spread puts the right part at the edge", actual: Spread("left", "right", 12), expected: "left   right"},
		{name: "Spread cuts the left part to make room", actual: Spread("a long left", "right", 10), expected: "a l… right"},
		{name: "A selected focused row has the bar", actual: Gutter(true, true), expected: "▌"},
		{name: "Any other row has none", actual: Gutter(true, false), expected: " "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, ansi.Strip(tt.actual))
		})
	}
}

func TestPane(t *testing.T) {
	box := Pane("Files", []string{"a.go", "a very long file name.go"}, 12, 4, false)

	plain := make([]string, len(box))
	for index, line := range box {
		plain[index] = ansi.Strip(line)
	}
	assert.Equal(t, []string{"┌─ Files ──┐", "│a.go      │", "│a very lo…│", "└──────────┘"}, plain)
	assert.True(t, strings.Contains(Pane("x", nil, 8, 3, true)[0], "\x1b["), "a focused pane is coloured")
}

func TestPopUp(t *testing.T) {
	assert.Equal(t, Pane("Files", []string{"a", "b"}, 12, 4, true), PopUp("Files", []string{"a", "b"}, 12), "a focused box around all of its lines")
	assert.Len(t, PopUp("Files", nil, 12), 2, "without lines only the border is left")
}

func TestCentre(t *testing.T) {
	assert.Equal(t, "  "+StyleAmber.Render("abc"), Centre(StyleAmber.Render("abc"), 8), "an odd column goes to the right, styles do not count")
	assert.Equal(t, "abcdef", Centre("abcdef", 4), "a line that is too wide is not cut")
}

func TestRectVo(t *testing.T) {
	rect := RectVo{X: 2, Y: 1, Width: 4, Height: 3}

	assert.True(t, rect.Contains(2, 1))
	assert.False(t, rect.Contains(6, 1), "the right edge is outside")
	assert.Equal(t, CursorPositionVo{Column: 3, Row: 2}, rect.Inside(5, 9), "a cell outside is held inside")
	gap, beyond := rect.GapTo(RectVo{X: 8, Y: 1, Width: 2, Height: 1}, DirectionRight)
	assert.Equal(t, 2, gap)
	assert.True(t, beyond)
	assert.True(t, rect.OverlapsOnOtherAxis(RectVo{X: 8, Y: 3, Width: 2, Height: 1}, DirectionRight))
	assert.False(t, rect.OverlapsOnOtherAxis(RectVo{X: 8, Y: 4, Width: 2, Height: 1}, DirectionRight))
}
