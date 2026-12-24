package agents

import (
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// started lists agents in start order; parents maps each to the agent that started it ("" for a root).
func started(ids ...string) []TileAgentVo {
	agents := make([]TileAgentVo, len(ids))
	for index, id := range ids {
		agents[index] = TileAgentVo{AgentID: id, CreatedAtUnixMilli: int64(index + 1)}
	}
	return agents
}

func rectsOf(layout LayoutVo) map[string]canvas.RectVo {
	rects := map[string]canvas.RectVo{}
	for _, tile := range layout.Tiles {
		rects[tile.AgentID] = tile.Rect
	}
	return rects
}

func TestTileLayoutDomain_Arrange(t *testing.T) {
	page := canvas.RectVo{Width: 160, Height: 44}
	tests := []struct {
		name            string
		agents          []TileAgentVo
		parents         map[string]string
		area            canvas.RectVo
		expectedRects   map[string]canvas.RectVo
		expectedWaiting []string
	}{
		{
			name: "No agents place nothing", agents: nil, area: page, expectedRects: map[string]canvas.RectVo{},
		},
		{
			name: "A lone root fills the page", agents: started("r"), parents: map[string]string{"r": ""}, area: page,
			expectedRects: map[string]canvas.RectVo{"r": {X: 0, Y: 0, Width: 160, Height: 44}},
		},
		{
			name: "A root and the one agent it started share the width", agents: started("r", "a"), parents: map[string]string{"r": "", "a": "r"}, area: page,
			expectedRects: map[string]canvas.RectVo{"r": {X: 0, Y: 0, Width: 80, Height: 44}, "a": {X: 81, Y: 0, Width: 79, Height: 44}},
		},
		{
			name: "A root and two agents: the agents are stacked in the right half in start order", agents: started("r", "a", "b"),
			parents:       map[string]string{"r": "", "a": "r", "b": "r"},
			area:          page,
			expectedRects: map[string]canvas.RectVo{"r": {X: 0, Y: 0, Width: 80, Height: 44}, "a": {X: 81, Y: 0, Width: 79, Height: 22}, "b": {X: 81, Y: 22, Width: 79, Height: 22}},
		},
		{
			name: "Three agents fit stacked at 12 rows or more each", agents: started("r", "a1", "a2", "a3"),
			parents:       map[string]string{"r": "", "a1": "r", "a2": "r", "a3": "r"},
			area:          page,
			expectedRects: map[string]canvas.RectVo{"r": {X: 0, Y: 0, Width: 80, Height: 44}, "a1": {X: 81, Y: 0, Width: 79, Height: 15}, "a2": {X: 81, Y: 15, Width: 79, Height: 15}, "a3": {X: 81, Y: 30, Width: 79, Height: 14}},
		},
		{
			name: "The fourth agent waits; the tiles keep the whole page", agents: started("r", "a1", "a2", "a3", "a4"),
			parents:         map[string]string{"r": "", "a1": "r", "a2": "r", "a3": "r", "a4": "r"},
			area:            page,
			expectedRects:   map[string]canvas.RectVo{"r": {X: 0, Y: 0, Width: 80, Height: 44}, "a1": {X: 81, Y: 0, Width: 79, Height: 15}, "a2": {X: 81, Y: 15, Width: 79, Height: 15}, "a3": {X: 81, Y: 30, Width: 79, Height: 14}},
			expectedWaiting: []string{"a4"},
		},
		{
			name: "A wide right half uses two columns so none waits", agents: started("r", "a1", "a2", "a3", "a4"),
			parents:       map[string]string{"r": "", "a1": "r", "a2": "r", "a3": "r", "a4": "r"},
			area:          canvas.RectVo{Width: 260, Height: 44},
			expectedRects: map[string]canvas.RectVo{"r": {X: 0, Y: 0, Width: 130, Height: 44}, "a1": {X: 131, Y: 0, Width: 64, Height: 22}, "a2": {X: 131, Y: 22, Width: 64, Height: 22}, "a3": {X: 196, Y: 0, Width: 64, Height: 22}, "a4": {X: 196, Y: 22, Width: 64, Height: 22}},
		},
		{
			name: "Agents started by an agent are in the same group, depth first", agents: started("r", "a", "b", "a1"),
			parents:       map[string]string{"r": "", "a": "r", "b": "r", "a1": "a"},
			area:          page,
			expectedRects: map[string]canvas.RectVo{"r": {X: 0, Y: 0, Width: 80, Height: 44}, "a": {X: 81, Y: 0, Width: 79, Height: 15}, "a1": {X: 81, Y: 15, Width: 79, Height: 15}, "b": {X: 81, Y: 30, Width: 79, Height: 14}},
		},
		{
			name: "Two roots form two groups, each root on top of its agent", agents: started("r1", "a", "r2", "b"),
			parents:       map[string]string{"r1": "", "a": "r1", "r2": "", "b": "r2"},
			area:          page,
			expectedRects: map[string]canvas.RectVo{"r1": {X: 0, Y: 0, Width: 80, Height: 22}, "a": {X: 0, Y: 22, Width: 80, Height: 22}, "r2": {X: 81, Y: 0, Width: 79, Height: 22}, "b": {X: 81, Y: 22, Width: 79, Height: 22}},
		},
		{
			name: "A root without agents fills its group", agents: started("r1", "r2", "b"),
			parents:       map[string]string{"r1": "", "r2": "", "b": "r2"},
			area:          page,
			expectedRects: map[string]canvas.RectVo{"r1": {X: 0, Y: 0, Width: 80, Height: 44}, "r2": {X: 81, Y: 0, Width: 79, Height: 22}, "b": {X: 81, Y: 22, Width: 79, Height: 22}},
		},
		{
			name: "A group that does not fit 60 columns waits", agents: started("r1", "r2", "r3"),
			parents:         map[string]string{"r1": "", "r2": "", "r3": ""},
			area:            canvas.RectVo{Width: 100, Height: 30},
			expectedRects:   map[string]canvas.RectVo{"r1": {X: 0, Y: 0, Width: 100, Height: 30}},
			expectedWaiting: []string{"r2", "r3"},
		},
		{
			name: "Two groups need 60 columns each plus the 1-column gap: 120 columns show one", agents: started("r1", "r2"),
			parents:         map[string]string{"r1": "", "r2": ""},
			area:            canvas.RectVo{Width: 120, Height: 30},
			expectedRects:   map[string]canvas.RectVo{"r1": {X: 0, Y: 0, Width: 120, Height: 30}},
			expectedWaiting: []string{"r2"},
		},
		{
			name: "Two groups need 60 columns each plus the 1-column gap: 121 columns show both", agents: started("r1", "r2"),
			parents:       map[string]string{"r1": "", "r2": ""},
			area:          canvas.RectVo{Width: 121, Height: 30},
			expectedRects: map[string]canvas.RectVo{"r1": {X: 0, Y: 0, Width: 60, Height: 30}, "r2": {X: 61, Y: 0, Width: 60, Height: 30}},
		},
		{
			name: "A lone root keeps the full width above its agent when the halves would be under 60 columns", agents: started("r", "a"),
			parents:       map[string]string{"r": "", "a": "r"},
			area:          canvas.RectVo{Width: 120, Height: 30},
			expectedRects: map[string]canvas.RectVo{"r": {X: 0, Y: 0, Width: 120, Height: 15}, "a": {X: 0, Y: 15, Width: 120, Height: 15}},
		},
		{
			name: "Agents under a closed parent attach to the closest agent still shown", agents: started("r", "c"),
			parents:       map[string]string{"r": "", "closed": "r", "c": "closed"},
			area:          page,
			expectedRects: map[string]canvas.RectVo{"r": {X: 0, Y: 0, Width: 80, Height: 44}, "c": {X: 81, Y: 0, Width: 79, Height: 44}},
		},
		{
			name: "Agents whose ancestors are all closed form their own group", agents: started("a", "b"),
			parents:       map[string]string{"closed": "", "a": "closed", "b": "closed"},
			area:          page,
			expectedRects: map[string]canvas.RectVo{"a": {X: 0, Y: 0, Width: 80, Height: 44}, "b": {X: 81, Y: 0, Width: 79, Height: 44}},
		},
		{
			name: "A narrow window stacks the root over its agents", agents: started("r", "a"),
			parents:       map[string]string{"r": "", "a": "r"},
			area:          canvas.RectVo{Width: 100, Height: 30},
			expectedRects: map[string]canvas.RectVo{"r": {X: 0, Y: 0, Width: 100, Height: 15}, "a": {X: 0, Y: 15, Width: 100, Height: 15}},
		},
		{
			name: "Without 12 rows for an agent below the root the root fills the group and the agent waits", agents: started("r", "a"),
			parents:         map[string]string{"r": "", "a": "r"},
			area:            canvas.RectVo{Width: 100, Height: 20},
			expectedRects:   map[string]canvas.RectVo{"r": {X: 0, Y: 0, Width: 100, Height: 20}},
			expectedWaiting: []string{"a"},
		},
		{
			name: "A single agent gets a tile whatever the size", agents: started("r"), parents: map[string]string{"r": ""},
			area:          canvas.RectVo{Width: 30, Height: 5},
			expectedRects: map[string]canvas.RectVo{"r": {X: 0, Y: 0, Width: 30, Height: 5}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			layout := NewTileLayoutDomain().Arrange(tt.agents, tt.parents, tt.area, "")

			assert.Equal(t, tt.expectedRects, rectsOf(layout))
			assert.Equal(t, tt.expectedWaiting, layout.Waiting)
			assert.False(t, layout.IsZoomed)
		})
	}
}

func TestTileLayoutDomain_ArrangeMarksGroupRoots(t *testing.T) {
	layout := NewTileLayoutDomain().Arrange(started("r", "a"), map[string]string{"r": "", "a": "r"}, canvas.RectVo{Width: 160, Height: 44}, "")

	roots := map[string]bool{}
	for _, tile := range layout.Tiles {
		roots[tile.AgentID] = tile.IsRoot
	}
	assert.Equal(t, map[string]bool{"r": true, "a": false}, roots)
}

func TestTileLayoutDomain_Zoom(t *testing.T) {
	page := canvas.RectVo{Width: 160, Height: 44}
	parents := map[string]string{"r": "", "a": "r", "b": "r"}

	t.Run("A zoomed agent fills the page alone", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.ToggleZoom("a")

		arranged := layout.Arrange(started("r", "a", "b"), parents, page, "")

		assert.True(t, arranged.IsZoomed)
		assert.Equal(t, map[string]canvas.RectVo{"a": page}, rectsOf(arranged))
		assert.Empty(t, arranged.Waiting)
	})
	t.Run("Zooming again restores the layout", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.ToggleZoom("a")
		layout.ToggleZoom("a")

		arranged := layout.Arrange(started("r", "a", "b"), parents, page, "")

		assert.False(t, arranged.IsZoomed)
		assert.Len(t, arranged.Tiles, 3)
		assert.Equal(t, canvas.RectVo{X: 81, Y: 0, Width: 79, Height: 22}, rectsOf(arranged)["a"])
	})
	t.Run("Zooming another agent moves the zoom", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.ToggleZoom("a")
		layout.ToggleZoom("b")

		arranged := layout.Arrange(started("r", "a", "b"), map[string]string{"r": "", "a": "r", "b": "r"}, page, "")
		assert.True(t, arranged.IsZoomed)
		require.Len(t, arranged.Tiles, 1)
		assert.Equal(t, "b", arranged.Tiles[0].AgentID)
	})
	t.Run("The zoom ends when the zoomed agent is gone", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.ToggleZoom("a")

		arranged := layout.Arrange(started("r", "b"), map[string]string{"r": "", "b": "r"}, page, "")

		assert.False(t, arranged.IsZoomed)
		assert.Len(t, arranged.Tiles, 2)
	})
}

func TestTileLayoutDomain_BringIn(t *testing.T) {
	page := canvas.RectVo{Width: 160, Height: 44}
	parents := map[string]string{"r": "", "a1": "r", "a2": "r", "a3": "r", "a4": "r", "a5": "r"}
	agents := started("r", "a1", "a2", "a3", "a4", "a5")
	original := NewTileLayoutDomain().Arrange(agents, parents, page, "")

	tests := []struct {
		name            string
		focusedID       string
		agentID         string
		expectedTileOf  string // the agent that had the tile before
		expectedWaiting []string
	}{
		{"A waiting agent takes the tile of the focused one", "a1", "a4", "a1", []string{"a1", "a5"}},
		{"Without a focused tile it takes the first one", "", "a4", "r", []string{"r", "a5"}},
		{"An agent with a tile stays where it is", "a1", "a2", "a2", []string{"a4", "a5"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			layout := NewTileLayoutDomain()

			layout.BringIn(tt.agentID, tt.focusedID, agents, parents, page)

			layout.Arrange(agents, parents, page, "")
			after := layout.Arrange(agents, parents, page, "") // it lasts
			assert.Equal(t, rectsOf(original)[tt.expectedTileOf], rectsOf(after)[tt.agentID])
			assert.Equal(t, tt.expectedWaiting, after.Waiting)
			assert.False(t, after.IsZoomed)
		})
	}

	t.Run("A zoomed page is zoomed on the agent, which has the tile once restored", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.ToggleZoom("a1")

		layout.BringIn("a4", "a1", agents, parents, page)

		zoomed := layout.Arrange(agents, parents, page, "")
		assert.True(t, zoomed.IsZoomed)
		assert.Equal(t, map[string]canvas.RectVo{"a4": page}, rectsOf(zoomed))
		layout.ToggleZoom("a4")
		assert.Equal(t, rectsOf(original)["a1"], rectsOf(layout.Arrange(agents, parents, page, ""))["a4"])
	})
	t.Run("An agent that had a tile is not moved later either, when a smaller page leaves it without one", func(t *testing.T) {
		smaller := canvas.RectVo{Width: 160, Height: 30}
		expected := NewTileLayoutDomain().Arrange(agents, parents, smaller, "")
		require.Contains(t, expected.Waiting, "a3")
		layout := NewTileLayoutDomain()

		layout.BringIn("a3", "a1", agents, parents, page)

		assert.Equal(t, expected, layout.Arrange(agents, parents, smaller, ""))
	})
	t.Run("Bringing the first agent back restores the layout", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.BringIn("a4", "a1", agents, parents, page)

		layout.BringIn("a1", "a4", agents, parents, page)

		assert.Equal(t, original, layout.Arrange(agents, parents, page, ""))
	})
	t.Run("An agent back at its own place moves on with the others", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.BringIn("a4", "a2", agents, parents, page)
		layout.BringIn("a2", "a4", agents, parents, page)
		layout.Arrange(agents, parents, page, "")

		grown, grownParents := started("r", "a1", "a2", "a3", "a4", "a5", "n"), map[string]string{"n": "a1"}
		maps.Copy(grownParents, parents)

		assert.Equal(t, NewTileLayoutDomain().Arrange(grown, grownParents, page, ""), layout.Arrange(grown, grownParents, page, ""))
	})
	t.Run("An agent chosen again in a smaller window has one tile when the window grows", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.BringIn("a5", "a3", agents, parents, page)
		layout.BringIn("a5", "a1", agents, parents, canvas.RectVo{Width: 160, Height: 30})

		after := layout.Arrange(agents, parents, page, "")

		assert.Len(t, rectsOf(after), len(after.Tiles))
		assert.Equal(t, rectsOf(original)["a1"], rectsOf(after)["a5"])
	})
	t.Run("The layout forgets the chosen agent when it is gone", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.BringIn("a4", "a1", agents, parents, page)

		layout.Arrange(started("r", "a1", "a2", "a3", "a5"), parents, page, "")

		assert.Equal(t, original, layout.Arrange(agents, parents, page, ""))
	})
	t.Run("The chosen agent keeps its tile when the one it replaced is gone", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.BringIn("a4", "a1", agents, parents, page)

		after := layout.Arrange(started("r", "a2", "a3", "a4", "a5"), parents, page, "a4")

		assert.Equal(t, rectsOf(original)["a1"], rectsOf(after)["a4"])
		assert.Equal(t, []string{"a5"}, after.Waiting)
	})
	t.Run("The replaced agent can take another tile", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.BringIn("a4", "a1", agents, parents, page)

		layout.BringIn("a1", "r", agents, parents, page)

		after := layout.Arrange(agents, parents, page, "a1")
		assert.Equal(t, rectsOf(original)["r"], rectsOf(after)["a1"])
		assert.Equal(t, rectsOf(original)["a1"], rectsOf(after)["a4"])
		assert.Equal(t, []string{"r", "a5"}, after.Waiting)
	})
	t.Run("With room for everyone each agent has one tile, the chosen one its own", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.BringIn("a4", "a1", agents, parents, page)

		after := layout.Arrange(agents, parents, canvas.RectVo{Width: 260, Height: 44}, "a4")

		assert.Len(t, rectsOf(after), len(agents))
		assert.Equal(t, "a4", after.Tiles[1].AgentID)
		assert.Empty(t, after.Waiting)
	})
	t.Run("After going back and forth many times the layout is that of the last step", func(t *testing.T) {
		expected, layout := NewTileLayoutDomain(), NewTileLayoutDomain()
		expected.BringIn("a5", "a1", agents, parents, page)
		layout.BringIn("a5", "a1", agents, parents, page)
		for range 50 {
			layout.BringIn("a4", "a5", agents, parents, page)
			layout.BringIn("a5", "a4", agents, parents, page)
		}

		assert.Equal(t, expected.Arrange(agents, parents, page, "a5"), layout.Arrange(agents, parents, page, "a5"))
		assert.Equal(t, expected, layout, "nothing is remembered of the way there")
	})
}

func TestTileLayoutDomain_FocusedAgentKeepsATile(t *testing.T) {
	page := canvas.RectVo{Width: 160, Height: 44}
	parents := map[string]string{"r": "", "a": "r", "a1": "a", "b": "r", "c": "r", "d": "r"}
	team := started("r", "a", "b", "c", "d") // tiles for r, a, b and c

	tests := []struct {
		name            string
		focusedID       string
		agents          []TileAgentVo
		area            canvas.RectVo
		expectedPlace   int
		expectedWaiting []string
	}{
		{"A new agent that belongs before it waits instead", "c", started("r", "a", "b", "c", "d", "a1"), page, 3, []string{"b", "d"}},
		{"In a smaller window it takes the last tile", "c", team, canvas.RectVo{Width: 160, Height: 30}, 2, []string{"b", "d"}},
		{"In a window with one tile it has that one", "b", team, canvas.RectVo{Width: 100, Height: 20}, 0, []string{"r", "a", "c", "d"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			layout := NewTileLayoutDomain()
			before := layout.Arrange(team, parents, page, tt.focusedID)

			after := layout.Arrange(tt.agents, parents, tt.area, tt.focusedID)

			assert.Equal(t, tt.expectedPlace, after.IndexOf(tt.focusedID))
			assert.ElementsMatch(t, tt.expectedWaiting, after.Waiting)
			assert.Equal(t, before, layout.Arrange(team, parents, page, tt.focusedID), "with room again everyone is back")
		})
	}
	t.Run("Without the focus it waits like any other", func(t *testing.T) {
		layout := NewTileLayoutDomain()
		layout.Arrange(team, parents, page, "c")

		after := layout.Arrange(started("r", "a", "b", "c", "d", "a1"), parents, page, "r")

		assert.Contains(t, after.Waiting, "c")
	})
}

func TestAgentTreeDomain_Branches(t *testing.T) {
	parents := map[string]string{"r": "", "a": "r", "b": "r", "a1": "a", "a2": "a1", "s": "", "elsewhere": "", "c": "elsewhere"}
	tests := []struct {
		name     string
		agentIDs []string
		expected []BranchVo
	}{
		{"Nobody", nil, nil},
		{"Every agent stands under the one that started it, in start order", []string{"r", "a", "b", "a1", "a2", "s"},
			[]BranchVo{{"r", 0}, {"a", 1}, {"a1", 2}, {"a2", 3}, {"b", 1}, {"s", 0}}},
		{"Without its starter it hangs from the closest agent above that is there", []string{"r", "b", "a2"},
			[]BranchVo{{"r", 0}, {"b", 1}, {"a2", 1}}},
		{"With nobody above it is a root", []string{"c", "a1"}, []BranchVo{{"c", 0}, {"a1", 0}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, NewAgentTreeDomain(tt.agentIDs, parents).Branches())
		})
	}
}

func TestLayoutVo_Neighbour(t *testing.T) {
	// r | a1 over a2 | wide right column b1 over b2 (two columns of children)
	layout := LayoutVo{Tiles: []TileVo{
		{AgentID: "r", Rect: canvas.RectVo{X: 0, Y: 0, Width: 130, Height: 44}},
		{AgentID: "a1", Rect: canvas.RectVo{X: 130, Y: 0, Width: 65, Height: 22}},
		{AgentID: "a2", Rect: canvas.RectVo{X: 130, Y: 22, Width: 65, Height: 22}},
		{AgentID: "b1", Rect: canvas.RectVo{X: 195, Y: 0, Width: 65, Height: 22}},
		{AgentID: "b2", Rect: canvas.RectVo{X: 195, Y: 22, Width: 65, Height: 22}},
	}}
	tests := []struct {
		name      string
		from      string
		direction canvas.DirectionVo
		expected  string
		found     bool
	}{
		{"Right from the root reaches the topmost tile of the next column", "r", canvas.DirectionRight, "a1", true},
		{"Down stays in the column", "a1", canvas.DirectionDown, "a2", true},
		{"Up goes back", "a2", canvas.DirectionUp, "a1", true},
		{"Left from the lower child reaches the root, which overlaps it", "a2", canvas.DirectionLeft, "r", true},
		{"Right across columns keeps the row", "a2", canvas.DirectionRight, "b2", true},
		{"Nothing right of the last column", "b1", canvas.DirectionRight, "", false},
		{"Nothing above the top row", "a1", canvas.DirectionUp, "", false},
		{"Nothing left of the root", "r", canvas.DirectionLeft, "", false},
		{"An unknown agent has no neighbour", "ghost", canvas.DirectionRight, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			neighbour, found := layout.Neighbour(tt.from, tt.direction)

			assert.Equal(t, tt.found, found)
			assert.Equal(t, tt.expected, neighbour)
		})
	}

	t.Run("Tiles overlapping on the other axis win over nearer ones that do not", func(t *testing.T) {
		offset := LayoutVo{Tiles: []TileVo{
			{AgentID: "from", Rect: canvas.RectVo{X: 0, Y: 0, Width: 40, Height: 10}},
			{AgentID: "near-but-below", Rect: canvas.RectVo{X: 40, Y: 20, Width: 40, Height: 10}},
			{AgentID: "far-but-level", Rect: canvas.RectVo{X: 60, Y: 0, Width: 40, Height: 10}},
		}}

		neighbour, _ := offset.Neighbour("from", canvas.DirectionRight)

		assert.Equal(t, "far-but-level", neighbour)
	})
	t.Run("Equal candidates go to the topmost, then the leftmost", func(t *testing.T) {
		tied := LayoutVo{Tiles: []TileVo{
			{AgentID: "from", Rect: canvas.RectVo{X: 0, Y: 5, Width: 40, Height: 10}},
			{AgentID: "lower", Rect: canvas.RectVo{X: 40, Y: 10, Width: 40, Height: 10}},
			{AgentID: "upper", Rect: canvas.RectVo{X: 40, Y: 0, Width: 40, Height: 10}},
		}}

		neighbour, _ := tied.Neighbour("from", canvas.DirectionRight)

		assert.Equal(t, "upper", neighbour)
	})
}

func TestRectVo_ContainsAndInside(t *testing.T) {
	rect := canvas.RectVo{X: 10, Y: 5, Width: 4, Height: 3}
	tests := []struct {
		name           string
		column, row    int
		expectContains bool
		expectInside   canvas.CursorPositionVo
	}{
		{name: "The top left cell", column: 10, row: 5, expectContains: true, expectInside: canvas.CursorPositionVo{Column: 0, Row: 0}},
		{name: "The bottom right cell", column: 13, row: 7, expectContains: true, expectInside: canvas.CursorPositionVo{Column: 3, Row: 2}},
		{name: "Left of it is held on the first column", column: 9, row: 6, expectInside: canvas.CursorPositionVo{Column: 0, Row: 1}},
		{name: "Right of it is held on the last column", column: 14, row: 6, expectInside: canvas.CursorPositionVo{Column: 3, Row: 1}},
		{name: "Below it is held on the last row", column: 11, row: 8, expectInside: canvas.CursorPositionVo{Column: 1, Row: 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expectContains, rect.Contains(tt.column, tt.row))
			assert.Equal(t, tt.expectInside, rect.Inside(tt.column, tt.row))
		})
	}
}
