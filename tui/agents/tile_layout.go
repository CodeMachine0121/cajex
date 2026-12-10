package agents

import (
	"slices"
	"sort"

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

// LayoutVo is where every agent goes: tiles on the page, or the strip below it.
type LayoutVo struct {
	Tiles  []TileVo
	Strip  []string
	Zoomed bool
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

// groupVo is a root agent and everything it started, in depth-first start order.
type groupVo struct {
	root    string
	members []string
}

// Arrange places the agents in the area. ancestors maps every known agent of the project, closed ones included, to the
// agent that started it; an agent's parent is its closest ancestor that is among the agents to place.
func (d *TileLayoutDomain) Arrange(agents []TileAgentVo, ancestors map[string]string, area canvas.RectVo) LayoutVo {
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
func (d *TileLayoutDomain) Neighbour(layout LayoutVo, fromAgentID string, direction canvas.DirectionVo) (string, bool) {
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

// placeGroups splits the area into side-by-side groups (as many as fit 60 columns each with a blank column between
// them, the rest wait in the strip) and places each group inside its share.
func (d *TileLayoutDomain) placeGroups(groups []groupVo, area canvas.RectVo) LayoutVo {
	var layout LayoutVo
	if len(groups) == 0 {
		return layout
	}
	shown := min(len(groups), max(1, (area.Width+tileGap)/(tileMinWidth+tileGap)))
	widths := splitColumns(area.Width, shown)
	x := area.X
	for index, group := range groups[:shown] {
		rect := canvas.RectVo{X: x, Y: area.Y, Width: widths[index], Height: area.Height}
		x += widths[index] + tileGap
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
func (d *TileLayoutDomain) placeGroup(group groupVo, rect canvas.RectVo, alone bool) ([]TileVo, []string) {
	rootFills := []TileVo{{AgentID: group.root, Rect: rect, Root: true}}
	if len(group.members) == 0 {
		return rootFills, nil
	}
	rootRect, region := rect, rect
	if alone && rect.Width >= twoColumnWidth {
		halves := splitColumns(rect.Width, 2)
		rootRect.Width = halves[0]
		region = canvas.RectVo{X: rect.X + halves[0] + tileGap, Y: rect.Y, Width: halves[1], Height: rect.Height}
	} else {
		rootRect.Height = rect.Height / 2
		region = canvas.RectVo{X: rect.X, Y: rect.Y + rootRect.Height, Width: rect.Width, Height: rect.Height - rootRect.Height}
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
	columnWidths := splitColumns(region.Width, columns)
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
			tiles = append(tiles, TileVo{AgentID: group.members[next], Rect: canvas.RectVo{X: x, Y: y, Width: columnWidths[column], Height: heights[row]}})
			next++
			y += heights[row]
		}
		x += columnWidths[column] + tileGap
	}
	return tiles, group.members[count:]
}

// splitColumns cuts total columns into parts side by side with a tileGap between each two, the first ones one larger.
func splitColumns(total, parts int) []int {
	return splitEvenly(max(total-tileGap*(parts-1), parts), parts)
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
