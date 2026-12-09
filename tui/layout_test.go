package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// started lists agents in start order; parents maps each to the agent that started it ("" for a root).
func started(ids ...string) []TileAgentVo {
	agents := make([]TileAgentVo, len(ids))
	for index, id := range ids {
		agents[index] = TileAgentVo{AgentID: id, CreatedAtUnixMilli: int64(index + 1)}
	}
	return agents
}

func rectsOf(layout LayoutVo) map[string]RectVo {
	rects := map[string]RectVo{}
	for _, tile := range layout.Tiles {
		rects[tile.AgentID] = tile.Rect
	}
	return rects
}

func TestTileLayoutDomain_Arrange(t *testing.T) {
	page := RectVo{Width: 160, Height: 44}
	tests := []struct {
		name          string
		agents        []TileAgentVo
		ancestors     map[string]string
		area          RectVo
		expectedRects map[string]RectVo
		expectedStrip []string
	}{
		{
			name: "No agents place nothing", agents: nil, area: page, expectedRects: map[string]RectVo{},
		},
		{
			name: "A lone root fills the page", agents: started("r"), ancestors: map[string]string{"r": ""}, area: page,
			expectedRects: map[string]RectVo{"r": {0, 0, 160, 44}},
		},
		{
			name: "A root and the one agent it started share the width", agents: started("r", "a"), ancestors: map[string]string{"r": "", "a": "r"}, area: page,
			expectedRects: map[string]RectVo{"r": {0, 0, 80, 44}, "a": {80, 0, 80, 44}},
		},
		{
			name: "A root and two agents: the agents are stacked in the right half in start order", agents: started("r", "a", "b"),
			ancestors:     map[string]string{"r": "", "a": "r", "b": "r"},
			area:          page,
			expectedRects: map[string]RectVo{"r": {0, 0, 80, 44}, "a": {80, 0, 80, 22}, "b": {80, 22, 80, 22}},
		},
		{
			name: "Three agents fit stacked at 12 rows or more each", agents: started("r", "a1", "a2", "a3"),
			ancestors:     map[string]string{"r": "", "a1": "r", "a2": "r", "a3": "r"},
			area:          page,
			expectedRects: map[string]RectVo{"r": {0, 0, 80, 44}, "a1": {80, 0, 80, 15}, "a2": {80, 15, 80, 15}, "a3": {80, 30, 80, 14}},
		},
		{
			name: "The fourth agent waits in the strip and the page loses a row to it", agents: started("r", "a1", "a2", "a3", "a4"),
			ancestors:     map[string]string{"r": "", "a1": "r", "a2": "r", "a3": "r", "a4": "r"},
			area:          page,
			expectedRects: map[string]RectVo{"r": {0, 0, 80, 43}, "a1": {80, 0, 80, 15}, "a2": {80, 15, 80, 14}, "a3": {80, 29, 80, 14}},
			expectedStrip: []string{"a4"},
		},
		{
			name: "A wide right half uses two columns and needs no strip", agents: started("r", "a1", "a2", "a3", "a4"),
			ancestors:     map[string]string{"r": "", "a1": "r", "a2": "r", "a3": "r", "a4": "r"},
			area:          RectVo{Width: 260, Height: 44},
			expectedRects: map[string]RectVo{"r": {0, 0, 130, 44}, "a1": {130, 0, 65, 22}, "a2": {130, 22, 65, 22}, "a3": {195, 0, 65, 22}, "a4": {195, 22, 65, 22}},
		},
		{
			name: "Agents started by an agent are in the same group, depth first", agents: started("r", "a", "b", "a1"),
			ancestors:     map[string]string{"r": "", "a": "r", "b": "r", "a1": "a"},
			area:          page,
			expectedRects: map[string]RectVo{"r": {0, 0, 80, 44}, "a": {80, 0, 80, 15}, "a1": {80, 15, 80, 15}, "b": {80, 30, 80, 14}},
		},
		{
			name: "Two roots form two groups, each root on top of its agent", agents: started("r1", "a", "r2", "b"),
			ancestors:     map[string]string{"r1": "", "a": "r1", "r2": "", "b": "r2"},
			area:          page,
			expectedRects: map[string]RectVo{"r1": {0, 0, 80, 22}, "a": {0, 22, 80, 22}, "r2": {80, 0, 80, 22}, "b": {80, 22, 80, 22}},
		},
		{
			name: "A root without agents fills its group", agents: started("r1", "r2", "b"),
			ancestors:     map[string]string{"r1": "", "r2": "", "b": "r2"},
			area:          page,
			expectedRects: map[string]RectVo{"r1": {0, 0, 80, 44}, "r2": {80, 0, 80, 22}, "b": {80, 22, 80, 22}},
		},
		{
			name: "A group that does not fit 60 columns waits in the strip", agents: started("r1", "r2", "r3"),
			ancestors:     map[string]string{"r1": "", "r2": "", "r3": ""},
			area:          RectVo{Width: 100, Height: 30},
			expectedRects: map[string]RectVo{"r1": {0, 0, 100, 29}},
			expectedStrip: []string{"r2", "r3"},
		},
		{
			name: "Agents under a closed parent attach to the closest agent still shown", agents: started("r", "c"),
			ancestors:     map[string]string{"r": "", "closed": "r", "c": "closed"},
			area:          page,
			expectedRects: map[string]RectVo{"r": {0, 0, 80, 44}, "c": {80, 0, 80, 44}},
		},
		{
			name: "Agents whose ancestors are all closed form their own group", agents: started("a", "b"),
			ancestors:     map[string]string{"closed": "", "a": "closed", "b": "closed"},
			area:          page,
			expectedRects: map[string]RectVo{"a": {0, 0, 80, 44}, "b": {80, 0, 80, 44}},
		},
		{
			name: "A narrow window stacks the root over its agents", agents: started("r", "a"),
			ancestors:     map[string]string{"r": "", "a": "r"},
			area:          RectVo{Width: 100, Height: 30},
			expectedRects: map[string]RectVo{"r": {0, 0, 100, 15}, "a": {0, 15, 100, 15}},
		},
		{
			name: "Without 12 rows for an agent below the root the root fills the group and the agent waits", agents: started("r", "a"),
			ancestors:     map[string]string{"r": "", "a": "r"},
			area:          RectVo{Width: 100, Height: 20},
			expectedRects: map[string]RectVo{"r": {0, 0, 100, 19}},
			expectedStrip: []string{"a"},
		},
		{
			name: "A single agent gets a tile whatever the size", agents: started("r"), ancestors: map[string]string{"r": ""},
			area:          RectVo{Width: 30, Height: 5},
			expectedRects: map[string]RectVo{"r": {0, 0, 30, 5}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			layout := NewTileLayoutDomain().Arrange(tt.agents, tt.ancestors, tt.area)

			assert.Equal(t, tt.expectedRects, rectsOf(layout))
			assert.Equal(t, tt.expectedStrip, layout.Strip)
			assert.False(t, layout.Zoomed)
		})
	}
}

func TestTileLayoutDomain_ArrangeMarksGroupRoots(t *testing.T) {
	layout := NewTileLayoutDomain().Arrange(started("r", "a"), map[string]string{"r": "", "a": "r"}, RectVo{Width: 160, Height: 44})

	roots := map[string]bool{}
	for _, tile := range layout.Tiles {
		roots[tile.AgentID] = tile.Root
	}
	assert.Equal(t, map[string]bool{"r": true, "a": false}, roots)
}

func TestTileLayoutDomain_Zoom(t *testing.T) {
	page := RectVo{Width: 160, Height: 44}
	ancestors := map[string]string{"r": "", "a": "r", "b": "r"}

	t.Run("A zoomed agent fills the page alone and the strip is empty", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.ToggleZoom("a")

		arranged := layout.Arrange(started("r", "a", "b"), ancestors, page)

		assert.True(t, arranged.Zoomed)
		assert.Equal(t, map[string]RectVo{"a": page}, rectsOf(arranged))
		assert.Empty(t, arranged.Strip)
	})
	t.Run("Zooming again restores the layout", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.ToggleZoom("a")
		layout.ToggleZoom("a")

		arranged := layout.Arrange(started("r", "a", "b"), ancestors, page)

		assert.False(t, arranged.Zoomed)
		assert.Len(t, arranged.Tiles, 3)
		assert.Equal(t, RectVo{80, 0, 80, 22}, rectsOf(arranged)["a"])
	})
	t.Run("Zooming another agent moves the zoom", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.ToggleZoom("a")
		layout.ToggleZoom("b")

		assert.Equal(t, "b", layout.ZoomedAgentID())
	})
	t.Run("The zoom ends when the zoomed agent is gone", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.ToggleZoom("a")

		arranged := layout.Arrange(started("r", "b"), map[string]string{"r": "", "b": "r"}, page)

		assert.False(t, arranged.Zoomed)
		assert.Equal(t, "", layout.ZoomedAgentID())
		assert.Len(t, arranged.Tiles, 2)
	})
}

func TestTileLayoutDomain_Swap(t *testing.T) {
	page := RectVo{Width: 160, Height: 44}
	ancestors := map[string]string{"r": "", "a1": "r", "a2": "r", "a3": "r", "a4": "r"}
	agents := started("r", "a1", "a2", "a3", "a4")

	t.Run("A waiting agent takes the tile of a shown one, which takes its place in the strip", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		before := layout.Arrange(agents, ancestors, page)
		layout.Swap("a1", "a4")

		after := layout.Arrange(agents, ancestors, page)

		assert.Equal(t, rectsOf(before)["a1"], rectsOf(after)["a4"])
		assert.NotContains(t, rectsOf(after), "a1")
		assert.Equal(t, []string{"a1"}, after.Strip)
	})
	t.Run("The swap survives later arrangements", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.Arrange(agents, ancestors, page)
		layout.Swap("a1", "a4")
		layout.Arrange(agents, ancestors, page)

		again := layout.Arrange(agents, ancestors, page)

		assert.Contains(t, rectsOf(again), "a4")
		assert.Equal(t, []string{"a1"}, again.Strip)
	})
	t.Run("Swapping back restores the original layout", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		original := layout.Arrange(agents, ancestors, page)
		layout.Swap("a1", "a4")
		layout.Swap("a4", "a1")

		assert.Equal(t, original, layout.Arrange(agents, ancestors, page))
	})
	t.Run("A swap ends when one of its two agents is gone", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.Swap("a1", "a4")
		layout.Arrange(started("r", "a2", "a3", "a4"), map[string]string{"r": "", "a2": "r", "a3": "r", "a4": "r"}, page)

		restored := layout.Arrange(agents, ancestors, page)

		assert.Contains(t, rectsOf(restored), "a1")
		assert.Equal(t, []string{"a4"}, restored.Strip)
	})
	t.Run("A swap whose waiting agent is not in the strip changes nothing", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		original := layout.Arrange(agents, ancestors, page)
		layout.Swap("a1", "a2")

		assert.Equal(t, original, layout.Arrange(agents, ancestors, page))
	})
}

func TestTileLayoutDomain_Neighbour(t *testing.T) {
	// r | a1 over a2 | wide right column b1 over b2 (two columns of children)
	layout := LayoutVo{Tiles: []TileVo{
		{AgentID: "r", Rect: RectVo{0, 0, 130, 44}},
		{AgentID: "a1", Rect: RectVo{130, 0, 65, 22}},
		{AgentID: "a2", Rect: RectVo{130, 22, 65, 22}},
		{AgentID: "b1", Rect: RectVo{195, 0, 65, 22}},
		{AgentID: "b2", Rect: RectVo{195, 22, 65, 22}},
	}}
	tests := []struct {
		name      string
		from      string
		direction DirectionVo
		expected  string
		found     bool
	}{
		{"Right from the root reaches the topmost tile of the next column", "r", DirectionRight, "a1", true},
		{"Down stays in the column", "a1", DirectionDown, "a2", true},
		{"Up goes back", "a2", DirectionUp, "a1", true},
		{"Left from the lower child reaches the root, which overlaps it", "a2", DirectionLeft, "r", true},
		{"Right across columns keeps the row", "a2", DirectionRight, "b2", true},
		{"Nothing right of the last column", "b1", DirectionRight, "", false},
		{"Nothing above the top row", "a1", DirectionUp, "", false},
		{"Nothing left of the root", "r", DirectionLeft, "", false},
		{"An unknown agent has no neighbour", "ghost", DirectionRight, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			neighbour, found := NewTileLayoutDomain().Neighbour(layout, tt.from, tt.direction)

			assert.Equal(t, tt.found, found)
			assert.Equal(t, tt.expected, neighbour)
		})
	}

	t.Run("Tiles overlapping on the other axis win over nearer ones that do not", func(t *testing.T) {
		offset := LayoutVo{Tiles: []TileVo{
			{AgentID: "from", Rect: RectVo{0, 0, 40, 10}},
			{AgentID: "near-but-below", Rect: RectVo{40, 20, 40, 10}},
			{AgentID: "far-but-level", Rect: RectVo{60, 0, 40, 10}},
		}}

		neighbour, _ := NewTileLayoutDomain().Neighbour(offset, "from", DirectionRight)

		assert.Equal(t, "far-but-level", neighbour)
	})
	t.Run("Equal candidates go to the topmost, then the leftmost", func(t *testing.T) {
		tied := LayoutVo{Tiles: []TileVo{
			{AgentID: "from", Rect: RectVo{0, 5, 40, 10}},
			{AgentID: "lower", Rect: RectVo{40, 10, 40, 10}},
			{AgentID: "upper", Rect: RectVo{40, 0, 40, 10}},
		}}

		neighbour, _ := NewTileLayoutDomain().Neighbour(tied, "from", DirectionRight)

		assert.Equal(t, "upper", neighbour)
	})
}

func TestRectVo_ContainsAndInside(t *testing.T) {
	rect := RectVo{X: 10, Y: 5, Width: 4, Height: 3}
	tests := []struct {
		name           string
		column, row    int
		expectContains bool
		expectInside   CursorPositionVo
	}{
		{name: "The top left cell", column: 10, row: 5, expectContains: true, expectInside: CursorPositionVo{Column: 0, Row: 0}},
		{name: "The bottom right cell", column: 13, row: 7, expectContains: true, expectInside: CursorPositionVo{Column: 3, Row: 2}},
		{name: "Left of it is held on the first column", column: 9, row: 6, expectInside: CursorPositionVo{Column: 0, Row: 1}},
		{name: "Right of it is held on the last column", column: 14, row: 6, expectInside: CursorPositionVo{Column: 3, Row: 1}},
		{name: "Below it is held on the last row", column: 11, row: 8, expectInside: CursorPositionVo{Column: 1, Row: 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expectContains, rect.Contains(tt.column, tt.row))
			assert.Equal(t, tt.expectInside, rect.Inside(tt.column, tt.row))
		})
	}
}
