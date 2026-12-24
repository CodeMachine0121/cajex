package agents

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// The smallest tile an agent gets; agents without room wait.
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
	// IsRoot is true for the agent that heads its group.
	IsRoot bool
}

// ScreenArea is the cells inside the tile's border.
func (t TileVo) ScreenArea() canvas.RectVo {
	return canvas.RectVo{X: t.Rect.X + 1, Y: t.Rect.Y + 1, Width: max(t.Rect.Width-2, 1), Height: max(t.Rect.Height-2, 1)}
}

// LayoutVo is where every agent goes: to a tile on the page, or among those that wait for one.
type LayoutVo struct {
	Tiles    []TileVo
	Waiting  []string
	IsZoomed bool
}

// IndexOf is the index of the agent's tile; -1 when it has none.
func (l LayoutVo) IndexOf(agentID string) int {
	return slices.IndexFunc(l.Tiles, func(tile TileVo) bool { return tile.AgentID == agentID })
}

// Seat puts agents in the tiles at the given places. Every other agent stays in its tile when that is free; those that
// lost theirs take what is left, and the rest wait.
func (l LayoutVo) Seat(places map[int]string) LayoutVo {
	seated := make([]string, len(l.Tiles)) // by place; empty while nobody has it
	for place := range seated {
		seated[place] = places[place]
	}
	everyone := make([]string, 0, len(l.Tiles)+len(l.Waiting))
	for place, tile := range l.Tiles {
		everyone = append(everyone, tile.AgentID)
		if seated[place] == "" && !slices.Contains(seated, tile.AgentID) {
			seated[place] = tile.AgentID
		}
	}
	layout := LayoutVo{Tiles: slices.Clone(l.Tiles)}
	for _, agentID := range append(everyone, l.Waiting...) {
		if slices.Contains(seated, agentID) {
			continue
		}
		if free := slices.Index(seated, ""); free >= 0 {
			seated[free] = agentID
			continue
		}
		layout.Waiting = append(layout.Waiting, agentID)
	}
	for place, agentID := range seated {
		layout.Tiles[place].AgentID = agentID
	}
	return layout
}

// Neighbour is the tile next to the one of fromAgentID in a direction: tiles that overlap it on the other axis first,
// then the nearest, then the topmost and leftmost.
func (l LayoutVo) Neighbour(fromAgentID string, direction canvas.DirectionVo) (string, bool) {
	fromIndex := l.IndexOf(fromAgentID)
	if fromIndex < 0 {
		return "", false
	}
	rects := make([]canvas.RectVo, 0, len(l.Tiles))
	for _, tile := range l.Tiles {
		rects = append(rects, tile.Rect)
	}
	nearest, found := canvas.Nearest(l.Tiles[fromIndex].Rect, rects, direction)
	if !found {
		return "", false
	}
	return l.Tiles[nearest].AgentID, true
}

// Draw puts the drawn tiles, one block of lines for each, on a page of width x height cells.
func (l LayoutVo) Draw(blocks [][]string, width, height int) []string {
	lines := make([]string, height)
	ends := make([]int, height) // the column each line reaches so far
	byColumn := make([]int, len(l.Tiles))
	for index := range byColumn {
		byColumn[index] = index
	}
	slices.SortStableFunc(byColumn, func(a, b int) int { return cmp.Compare(l.Tiles[a].Rect.X, l.Tiles[b].Rect.X) })
	for _, index := range byColumn {
		area := l.Tiles[index].Rect
		for offset, line := range blocks[index] {
			if row := area.Y + offset; row < height {
				lines[row] += strings.Repeat(" ", max(area.X-ends[row], 0)) + line
				ends[row] = area.X + area.Width
			}
		}
	}
	for row, line := range lines {
		lines[row] = canvas.Fit(line, width)
	}
	return lines
}

// TileLayoutDomain arranges agents into tiles by who started whom, except for the agents the Developer went to.
type TileLayoutDomain struct {
	// chosen are the agents the Developer went to, by the place of the tile they took: its index among the tiles.
	chosen map[int]string
	// lastTiles are the tiles of the last layout that was not zoomed.
	lastTiles []TileVo
	zoomedID  string
}

// NewTileLayoutDomain starts with no chosen agent and no zoom.
func NewTileLayoutDomain() *TileLayoutDomain {
	return &TileLayoutDomain{chosen: map[int]string{}}
}

// BringIn gives the agent a tile from the next Arrange of these agents on. One that waits takes the tile of the focused
// agent, or the first tile when that one is not among them, and keeps it until the Developer gives it to another; any
// other stays where it is. A page that was zoomed is zoomed on the agent.
func (d *TileLayoutDomain) BringIn(agentID, focusedID string, agents []TileAgentVo, parents parentsVo, area canvas.RectVo) {
	wasZoomed := d.zoomedID != ""
	d.zoomedID = ""
	layout := d.Arrange(agents, parents, area, focusedID)
	if slices.Contains(layout.Waiting, agentID) {
		d.chosen = d.chosenWith(agentID, max(layout.IndexOf(focusedID), 0))
	}
	if wasZoomed {
		d.zoomedID = agentID
	}
}

// ToggleZoom zooms the agent, or restores the layout when it is the zoomed one.
func (d *TileLayoutDomain) ToggleZoom(agentID string) {
	if d.zoomedID == agentID {
		d.zoomedID = ""
		return
	}
	d.zoomedID = agentID
}

// Arrange places the agents in the area. The focused agent always gets a tile when it is among them: without one of its
// own it takes the tile now at its last place, or the last tile when there are fewer now.
func (d *TileLayoutDomain) Arrange(agents []TileAgentVo, parents parentsVo, area canvas.RectVo, focusedID string) LayoutVo {
	ordered := slices.Clone(agents)
	slices.SortStableFunc(ordered, func(a, b TileAgentVo) int { return cmp.Compare(a.CreatedAtUnixMilli, b.CreatedAtUnixMilli) })
	agentIDs := make([]string, 0, len(ordered))
	for _, agent := range ordered {
		agentIDs = append(agentIDs, agent.AgentID)
	}
	if !slices.Contains(agentIDs, d.zoomedID) {
		d.zoomedID = ""
	}

	if d.zoomedID != "" {
		return LayoutVo{Tiles: []TileVo{{AgentID: d.zoomedID, Rect: area, IsRoot: true}}, IsZoomed: true}
	}

	byTree := NewAgentTreeDomain(agentIDs, parents).PlaceIn(area)
	maps.DeleteFunc(d.chosen, func(place int, agentID string) bool {
		isThereAnyway := place < len(byTree.Tiles) && byTree.Tiles[place].AgentID == agentID
		return isThereAnyway || !slices.Contains(agentIDs, agentID)
	})
	layout := byTree.Seat(d.chosen)
	if slices.Contains(layout.Waiting, focusedID) {
		lastPlace := max(LayoutVo{Tiles: d.lastTiles}.IndexOf(focusedID), 0)
		layout = byTree.Seat(d.chosenWith(focusedID, min(lastPlace, len(layout.Tiles)-1)))
	}
	d.lastTiles = layout.Tiles
	return layout
}

// chosenWith is the chosen agents with this one at a place, and at no other.
func (d *TileLayoutDomain) chosenWith(agentID string, place int) map[int]string {
	chosen := maps.Clone(d.chosen)
	maps.DeleteFunc(chosen, func(_ int, chosenID string) bool { return chosenID == agentID })
	chosen[place] = agentID
	return chosen
}
