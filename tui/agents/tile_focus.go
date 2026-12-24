package agents

import "github.com/CodeMachine0121/cajex/tui/canvas"

// TileFocusDomain is the agent whose tile has the focus.
type TileFocusDomain struct{ agentID string }

// NewTileFocusDomain starts on no agent.
func NewTileFocusDomain() *TileFocusDomain { return &TileFocusDomain{} }

// AgentID is the focused agent; empty for none.
func (f *TileFocusDomain) AgentID() string { return f.agentID }

// On puts the focus on an agent's tile.
func (f *TileFocusDomain) On(agentID string) { f.agentID = agentID }

// KeepIn keeps the focus on the same agent; when it has no tile any more the first tile gets the focus.
func (f *TileFocusDomain) KeepIn(layout LayoutVo) {
	if layout.IndexOf(f.agentID) >= 0 {
		return
	}
	f.agentID = ""
	if len(layout.Tiles) > 0 {
		f.agentID = layout.Tiles[0].AgentID
	}
}

// Move goes to the next tile in a direction; a zoomed tile has none.
func (f *TileFocusDomain) Move(layout LayoutVo, direction canvas.DirectionVo) {
	if layout.IsZoomed {
		return
	}
	if neighbour, found := layout.Neighbour(f.agentID, direction); found {
		f.agentID = neighbour
	}
}
