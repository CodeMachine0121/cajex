package tui

import (
	"slices"
	"sort"
)

// The smallest tile an agent gets; agents without room wait in the strip.
const (
	tileMinWidth  = 60
	tileMinHeight = 12
	// twoColumnWidth is how wide a region must be before its tiles may use two columns.
	twoColumnWidth = 2 * tileMinWidth
)

// RectVo is a rectangle of terminal cells.
type RectVo struct{ X, Y, Width, Height int }

// CursorPositionVo is a cell, counted from the top left corner of whatever it lies in.
type CursorPositionVo struct{ Column, Row int }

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

// TileAgentVo is an agent to place, with its start time.
type TileAgentVo struct {
	AgentID            string
	CreatedAtUnixMilli int64
}

// TileVo is one placed agent.
type TileVo struct {
	AgentID string
	Rect    RectVo
	// Root is true for the agent that heads its group.
	Root bool
}

// LayoutVo is where every agent goes: tiles on the page, or the strip below it.
type LayoutVo struct {
	Tiles  []TileVo
	Strip  []string
	Zoomed bool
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

// ZoomedAgentID is the zoomed agent, "" when none.
func (d *TileLayoutDomain) ZoomedAgentID() string { return d.zoomedID }

// groupVo is a root agent and everything it started, in depth-first start order.
type groupVo struct {
	root    string
	members []string
}

// Arrange places the agents in the area. ancestors maps every known agent of the project, closed ones included, to the
// agent that started it; an agent's parent is its closest ancestor that is among the agents to place.
func (d *TileLayoutDomain) Arrange(agents []TileAgentVo, ancestors map[string]string, area RectVo) LayoutVo {
	ordered := slices.Clone(agents)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].CreatedAtUnixMilli < ordered[j].CreatedAtUnixMilli })
	placed := map[string]bool{}
	for _, agent := range ordered {
		placed[agent.AgentID] = true
	}
	d.dropStaleState(placed)

	if d.zoomedID != "" {
		return LayoutVo{Tiles: []TileVo{{AgentID: d.zoomedID, Rect: area, Root: true}}, Zoomed: true}
	}

	children := map[string][]string{}
	var roots []string
	for _, agent := range ordered {
		parent := ancestors[agent.AgentID]
		for parent != "" && !placed[parent] {
			parent = ancestors[parent]
		}
		if parent == "" {
			roots = append(roots, agent.AgentID)
			continue
		}
		children[parent] = append(children[parent], agent.AgentID)
	}
	groups := make([]groupVo, 0, len(roots))
	for _, root := range roots {
		group := groupVo{root: root}
		pending := slices.Clone(children[root])
		slices.Reverse(pending)
		for len(pending) > 0 {
			next := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			group.members = append(group.members, next)
			kids := slices.Clone(children[next])
			slices.Reverse(kids)
			pending = append(pending, kids...)
		}
		groups = append(groups, group)
	}

	layout := d.placeGroups(groups, area)
	if len(layout.Strip) > 0 {
		area.Height--
		layout = d.placeGroups(groups, area)
	}
	return d.applySwaps(layout)
}

// dropStaleState forgets the zoom and the swaps that name an agent that is gone.
func (d *TileLayoutDomain) dropStaleState(placed map[string]bool) {
	if d.zoomedID != "" && !placed[d.zoomedID] {
		d.zoomedID = ""
	}
	d.swaps = slices.DeleteFunc(d.swaps, func(swap swapVo) bool { return !placed[swap.shown] || !placed[swap.waiting] })
}

func (d *TileLayoutDomain) applySwaps(layout LayoutVo) LayoutVo {
	for _, swap := range d.swaps {
		tileIndex := slices.IndexFunc(layout.Tiles, func(tile TileVo) bool { return tile.AgentID == swap.shown })
		stripIndex := slices.Index(layout.Strip, swap.waiting)
		if tileIndex < 0 || stripIndex < 0 {
			continue
		}
		layout.Tiles[tileIndex].AgentID = swap.waiting
		layout.Strip[stripIndex] = swap.shown
	}
	return layout
}

// Neighbour is the tile next to the one of fromAgentID in a direction: tiles that overlap it on the other axis first,
// then the nearest, then the topmost and leftmost.
func (d *TileLayoutDomain) Neighbour(layout LayoutVo, fromAgentID string, direction DirectionVo) (string, bool) {
	fromIndex := slices.IndexFunc(layout.Tiles, func(tile TileVo) bool { return tile.AgentID == fromAgentID })
	if fromIndex < 0 {
		return "", false
	}
	from := layout.Tiles[fromIndex].Rect
	var best *TileVo
	var bestOverlaps bool
	var bestGap int
	for index := range layout.Tiles {
		candidate := &layout.Tiles[index]
		gap, inDirection := from.GapTo(candidate.Rect, direction)
		if index == fromIndex || !inDirection {
			continue
		}
		overlaps := from.OverlapsOnOtherAxis(candidate.Rect, direction)
		switch {
		case best == nil,
			overlaps && !bestOverlaps,
			overlaps == bestOverlaps && gap < bestGap,
			overlaps == bestOverlaps && gap == bestGap && (candidate.Rect.Y < best.Rect.Y || (candidate.Rect.Y == best.Rect.Y && candidate.Rect.X < best.Rect.X)):
			best, bestOverlaps, bestGap = candidate, overlaps, gap
		}
	}
	if best == nil {
		return "", false
	}
	return best.AgentID, true
}

// placeGroups splits the area into side-by-side groups (as many as fit 60 columns each, the rest wait in the strip) and
// places each group inside its share.
func (d *TileLayoutDomain) placeGroups(groups []groupVo, area RectVo) LayoutVo {
	var layout LayoutVo
	if len(groups) == 0 {
		return layout
	}
	shown := min(len(groups), max(1, area.Width/tileMinWidth))
	widths := splitEvenly(area.Width, shown)
	x := area.X
	for index, group := range groups[:shown] {
		rect := RectVo{X: x, Y: area.Y, Width: widths[index], Height: area.Height}
		x += widths[index]
		tiles, waiting := d.placeGroup(group, rect, shown == 1)
		layout.Tiles = append(layout.Tiles, tiles...)
		layout.Strip = append(layout.Strip, waiting...)
	}
	for _, group := range groups[shown:] {
		layout.Strip = append(layout.Strip, group.root)
		layout.Strip = append(layout.Strip, group.members...)
	}
	return layout
}

// placeGroup puts the root on the left half (a lone wide group) or on top, and the agents it started in the rest.
func (d *TileLayoutDomain) placeGroup(group groupVo, rect RectVo, alone bool) ([]TileVo, []string) {
	rootFills := []TileVo{{AgentID: group.root, Rect: rect, Root: true}}
	if len(group.members) == 0 {
		return rootFills, nil
	}
	rootRect, region := rect, rect
	if alone && rect.Width >= twoColumnWidth {
		rootRect.Width = rect.Width / 2
		region = RectVo{X: rect.X + rootRect.Width, Y: rect.Y, Width: rect.Width - rootRect.Width, Height: rect.Height}
	} else {
		rootRect.Height = rect.Height / 2
		region = RectVo{X: rect.X, Y: rect.Y + rootRect.Height, Width: rect.Width, Height: rect.Height - rootRect.Height}
	}
	rowsMax := region.Height / tileMinHeight
	if rowsMax == 0 {
		return rootFills, group.members
	}
	columns := 1
	if region.Width >= twoColumnWidth && len(group.members) > rowsMax {
		columns = 2
	}
	count := min(len(group.members), columns*rowsMax)
	tiles := []TileVo{{AgentID: group.root, Rect: rootRect, Root: true}}
	columnWidths := splitEvenly(region.Width, columns)
	next, x := 0, region.X
	for column := 0; column < columns; column++ {
		inColumn := count / columns
		if column < count%columns {
			inColumn++
		}
		if inColumn == 0 {
			continue
		}
		heights := splitEvenly(region.Height, inColumn)
		y := region.Y
		for row := 0; row < inColumn; row++ {
			tiles = append(tiles, TileVo{AgentID: group.members[next], Rect: RectVo{X: x, Y: y, Width: columnWidths[column], Height: heights[row]}})
			next++
			y += heights[row]
		}
		x += columnWidths[column]
	}
	return tiles, group.members[count:]
}

// splitEvenly cuts total into parts, the first total%parts of them one larger.
func splitEvenly(total, parts int) []int {
	sizes := make([]int, parts)
	for index := range sizes {
		sizes[index] = total / parts
		if index < total%parts {
			sizes[index]++
		}
	}
	return sizes
}
