package agents

import (
	"slices"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// GroupShapeVo is where a group's root goes when the agents it started have tiles too.
type GroupShapeVo int

const (
	// rootOnTop gives the root the upper half.
	rootOnTop GroupShapeVo = iota
	// rootBeside gives the root the left half when the group is wide enough, else the upper half.
	rootBeside
)

// groupVo is a root agent and everything it started, in depth-first start order.
type groupVo struct {
	root    string
	members []string
}

// parentsVo maps every known agent of the project, closed ones included, to the agent that started it.
type parentsVo map[string]string

// ClosestAmong is the closest agent above agentID that is one of agentIDs; empty when none is.
func (p parentsVo) ClosestAmong(agentIDs []string, agentID string) string {
	parent := p[agentID]
	for parent != "" && !slices.Contains(agentIDs, parent) {
		parent = p[parent]
	}
	return parent
}

// BranchVo is an agent in the tree and how many agents are above it; 0 for a root.
type BranchVo struct {
	AgentID string
	Depth   int
}

// AgentTreeDomain is a set of agents as groups: every agent that none of the others started, with what it started.
type AgentTreeDomain struct {
	groups []groupVo
	depths map[string]int
}

// NewAgentTreeDomain groups the agents, given in start order; an agent belongs under the closest agent above it that is
// among them.
func NewAgentTreeDomain(agentIDs []string, parents parentsVo) AgentTreeDomain {
	children := map[string][]string{}
	for _, agentID := range agentIDs {
		parent := parents.ClosestAmong(agentIDs, agentID)
		children[parent] = append(children[parent], agentID)
	}
	tree := AgentTreeDomain{depths: map[string]int{}}
	for _, root := range children[""] {
		group := groupVo{root: root}
		pending := slices.Clone(children[root])
		for len(pending) > 0 {
			next := pending[0]
			tree.depths[next] = tree.depths[parents.ClosestAmong(agentIDs, next)] + 1
			group.members = append(group.members, next)
			pending = slices.Concat(children[next], pending[1:])
		}
		tree.groups = append(tree.groups, group)
	}
	return tree
}

// Branches are the agents from top to bottom, each one followed by what it started.
func (t AgentTreeDomain) Branches() []BranchVo {
	var branches []BranchVo
	for _, group := range t.groups {
		for _, agentID := range append([]string{group.root}, group.members...) {
			branches = append(branches, BranchVo{AgentID: agentID, Depth: t.depths[agentID]})
		}
	}
	return branches
}

// PlaceIn splits the area into side-by-side groups (as many as fit 60 columns each with a blank column between them, the
// rest wait) and places each group inside its share.
func (t AgentTreeDomain) PlaceIn(area canvas.RectVo) LayoutVo {
	var layout LayoutVo
	if len(t.groups) == 0 {
		return layout
	}
	shown := min(len(t.groups), max(1, (area.Width+tileGap)/(tileMinWidth+tileGap)))
	shape := rootOnTop
	if shown == 1 {
		shape = rootBeside
	}
	widths := splitColumns(area.Width, shown)
	x := area.X
	for index, group := range t.groups[:shown] {
		tiles, waiting := group.PlaceIn(canvas.RectVo{X: x, Y: area.Y, Width: widths[index], Height: area.Height}, shape)
		x += widths[index] + tileGap
		layout.Tiles = append(layout.Tiles, tiles...)
		layout.Waiting = append(layout.Waiting, waiting...)
	}
	for _, group := range t.groups[shown:] {
		layout.Waiting = append(layout.Waiting, group.root)
		layout.Waiting = append(layout.Waiting, group.members...)
	}
	return layout
}

// PlaceIn gives the root its part of the area and the agents it started the rest; those without room are returned to
// wait. The root fills the area when there is no room for any of them.
func (g groupVo) PlaceIn(area canvas.RectVo, shape GroupShapeVo) ([]TileVo, []string) {
	rootFills := []TileVo{{AgentID: g.root, Rect: area, IsRoot: true}}
	if len(g.members) == 0 {
		return rootFills, nil
	}
	rootRect, region := area, area
	if shape == rootBeside && area.Width >= twoColumnWidth {
		halves := splitColumns(area.Width, 2)
		rootRect.Width = halves[0]
		region.X, region.Width = area.X+halves[0]+tileGap, halves[1]
	} else {
		rootRect.Height = area.Height / 2
		region.Y, region.Height = area.Y+rootRect.Height, area.Height-rootRect.Height
	}
	rowsMax := region.Height / tileMinHeight
	if rowsMax == 0 {
		return rootFills, g.members
	}
	columns := 1
	if region.Width >= twoColumnWidth && len(g.members) > rowsMax {
		columns = 2
	}
	count := min(len(g.members), columns*rowsMax)
	tiles := []TileVo{{AgentID: g.root, Rect: rootRect, IsRoot: true}}
	inColumns := splitEvenly(count, columns)
	x := region.X
	for column, width := range splitColumns(region.Width, columns) {
		y := region.Y
		for _, height := range splitEvenly(region.Height, inColumns[column]) {
			tiles = append(tiles, TileVo{AgentID: g.members[len(tiles)-1], Rect: canvas.RectVo{X: x, Y: y, Width: width, Height: height}})
			y += height
		}
		x += width + tileGap
	}
	return tiles, g.members[count:]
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
