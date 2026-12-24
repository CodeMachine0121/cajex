package agents

import (
	"cmp"
	"slices"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// The smallest tile an agent gets; agents without room wait in the strip.
const (
	tileMinWidth  = 60
	tileMinHeight = 12
	// tileGap is the blank column between two tiles side by side (the approved mock-ups); tiles above one another touch.
	tileGap = 1
	// twoColumnWidth is how wide a region must be before its tiles may use two columns.
	twoColumnWidth = 2*tileMinWidth + tileGap
)

// TileAgentVo is an agent to place, with its start time.
type TileAgentVo struct {
	AgentID            string
	CreatedAtUnixMilli int64
}

// TileVo is one placed agent.
type TileVo struct {
	AgentID string
	Rect    canvas.RectVo
	// Root is true for the agent that heads its group.
	Root bool
}

// ScreenArea is the cells inside the tile's border.
func (t TileVo) ScreenArea() canvas.RectVo {
	return canvas.RectVo{X: t.Rect.X + 1, Y: t.Rect.Y + 1, Width: max(t.Rect.Width-2, 1), Height: max(t.Rect.Height-2, 1)}
}

// LayoutVo is where every agent goes: tiles on the page, or the strip below it.
type LayoutVo struct {
	Tiles  []TileVo
	Strip  []string
	Zoomed bool
}

// IndexOf is the index of the agent's tile; -1 when it has none.
func (l LayoutVo) IndexOf(agentID string) int {
	return slices.IndexFunc(l.Tiles, func(tile TileVo) bool { return tile.AgentID == agentID })
}

// Swap puts the waiting agent in the tile of the shown one, which then waits; nothing happens when either is elsewhere.
func (l LayoutVo) Swap(swap swapVo) {
	tileIndex, stripIndex := l.IndexOf(swap.shown), slices.Index(l.Strip, swap.waiting)
	if tileIndex < 0 || stripIndex < 0 {
		return
	}
	l.Tiles[tileIndex].AgentID, l.Strip[stripIndex] = swap.waiting, swap.shown
}

// swapVo records that a waiting agent took the place of a shown one.
type swapVo struct{ shown, waiting string }

// TileLayoutDomain arranges agents into tiles by who started whom. Arrange is a pure function of its inputs plus the
// swaps and the zoom the Developer asked for.
type TileLayoutDomain struct {
	swaps    []swapVo
	zoomedID string
}

// NewTileLayoutDomain starts with no swaps and no zoom.
func NewTileLayoutDomain() *TileLayoutDomain {
	return &TileLayoutDomain{}
}

// Swap makes the waiting agent take the place of the shown one on the next Arrange; the swap lasts until one of the two
// agents is gone.
func (d *TileLayoutDomain) Swap(shownAgentID, stripAgentID string) {
	d.swaps = append(d.swaps, swapVo{shown: shownAgentID, waiting: stripAgentID})
}

// ToggleZoom zooms the agent, or restores the layout when it is the zoomed one.
func (d *TileLayoutDomain) ToggleZoom(agentID string) {
	if d.zoomedID == agentID {
		d.zoomedID = ""
		return
	}
	d.zoomedID = agentID
}

// Arrange places the agents in the area. ancestors maps every known agent of the project, closed ones included, to the
// agent that started it; an agent's parent is its closest ancestor that is among the agents to place.
func (d *TileLayoutDomain) Arrange(agents []TileAgentVo, ancestors map[string]string, area canvas.RectVo) LayoutVo {
	ordered := slices.Clone(agents)
	slices.SortStableFunc(ordered, func(a, b TileAgentVo) int { return cmp.Compare(a.CreatedAtUnixMilli, b.CreatedAtUnixMilli) })
	agentIDs := make([]string, 0, len(ordered))
	for _, agent := range ordered {
		agentIDs = append(agentIDs, agent.AgentID)
	}
	d.swaps = slices.DeleteFunc(d.swaps, func(swap swapVo) bool {
		return !slices.Contains(agentIDs, swap.shown) || !slices.Contains(agentIDs, swap.waiting)
	})
	if !slices.Contains(agentIDs, d.zoomedID) {
		d.zoomedID = ""
	}

	if d.zoomedID != "" {
		return LayoutVo{Tiles: []TileVo{{AgentID: d.zoomedID, Rect: area, Root: true}}, Zoomed: true}
	}

	tree := NewAgentTreeDomain(agentIDs, ancestors)
	layout := tree.PlaceIn(area)
	if len(layout.Strip) > 0 {
		area.Height--
		layout = tree.PlaceIn(area)
	}
	for _, swap := range d.swaps {
		layout.Swap(swap)
	}
	return layout
}

// Neighbour is the tile next to the one of fromAgentID in a direction: tiles that overlap it on the other axis first,
// then the nearest, then the topmost and leftmost.
func (d *TileLayoutDomain) Neighbour(layout LayoutVo, fromAgentID string, direction canvas.DirectionVo) (string, bool) {
	fromIndex := layout.IndexOf(fromAgentID)
	if fromIndex < 0 {
		return "", false
	}
	rects := make([]canvas.RectVo, 0, len(layout.Tiles))
	for _, tile := range layout.Tiles {
		rects = append(rects, tile.Rect)
	}
	nearest, found := canvas.Nearest(layout.Tiles[fromIndex].Rect, rects, direction)
	if !found {
		return "", false
	}
	return layout.Tiles[nearest].AgentID, true
}
