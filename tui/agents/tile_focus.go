package agents

import "github.com/CodeMachine0121/cajex/tui/canvas"

// noCard is the strip index while no card is highlighted.
const noCard = -1

// TileFocusDomain is the agent whose tile has the focus and the strip card the Developer highlighted.
type TileFocusDomain struct {
	agentID string
	card    int
}

// NewTileFocusDomain starts on no agent and no card.
func NewTileFocusDomain() *TileFocusDomain { return &TileFocusDomain{card: noCard} }

// AgentID is the focused agent; empty for none.
func (f *TileFocusDomain) AgentID() string { return f.agentID }

// Card is the index of the highlighted strip card; negative for none.
func (f *TileFocusDomain) Card() int { return f.card }

// On puts the focus on an agent's tile.
func (f *TileFocusDomain) On(agentID string) { f.agentID, f.card = agentID, noCard }

// LeaveStrip highlights no card.
func (f *TileFocusDomain) LeaveStrip() { f.card = noCard }

// CycleStrip highlights the next card, after the last one the first.
func (f *TileFocusDomain) CycleStrip(layout LayoutVo) {
	if len(layout.Strip) > 0 {
		f.card = (f.card + 1) % len(layout.Strip)
	}
}

// WaitingCard is the agent of the highlighted card; false when none is highlighted.
func (f *TileFocusDomain) WaitingCard(layout LayoutVo) (string, bool) {
	if f.card < 0 || f.card >= len(layout.Strip) {
		return "", false
	}
	return layout.Strip[f.card], true
}

// KeepIn keeps the focus on the same agent; when it has no tile any more the first tile gets the focus.
func (f *TileFocusDomain) KeepIn(layout LayoutVo) {
	if layout.IndexOf(f.agentID) < 0 {
		f.agentID = ""
		if len(layout.Tiles) > 0 {
			f.agentID = layout.Tiles[0].AgentID
		}
	}
	if f.card >= len(layout.Strip) {
		f.card = noCard
	}
}

// Move goes to the next tile in a direction; a zoomed tile has none.
func (f *TileFocusDomain) Move(layout LayoutVo, direction canvas.DirectionVo) {
	if layout.IsZoomed {
		return
	}
	f.card = noCard
	if neighbour, found := layout.Neighbour(f.agentID, direction); found {
		f.agentID = neighbour
	}
}
