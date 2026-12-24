package agents

import (
	"maps"
	"slices"
)

// TileSeatingDomain decides who has which tile of a layout: whoever the tree puts there, except for the agents the
// Developer went to and the focused one.
type TileSeatingDomain struct {
	// chosen are the agents the Developer went to, by the place of the tile they took: its index among the tiles.
	chosen map[int]string
	// last is the layout seated last.
	last LayoutVo
}

// NewTileSeatingDomain starts with no chosen agent.
func NewTileSeatingDomain() *TileSeatingDomain { return &TileSeatingDomain{chosen: map[int]string{}} }

// Choose gives an agent that waited in the last layout the tile the focused one had there, or the first tile when that one
// had none. The agent keeps it until the Developer gives it to another.
func (d *TileSeatingDomain) Choose(agentID, focusedID string) {
	if slices.Contains(d.last.Waiting, agentID) {
		d.chosen = d.chosenWith(agentID, max(d.last.IndexOf(focusedID), 0))
	}
}

// Seat puts the chosen agents in their tiles of the layout the tree gives. The focused agent always gets a tile when it is
// among them: without one of its own it takes the tile now at its last place, or the last tile when there are fewer now.
func (d *TileSeatingDomain) Seat(byTree LayoutVo, focusedID string) LayoutVo {
	maps.DeleteFunc(d.chosen, func(place int, agentID string) bool {
		isThereAnyway := byTree.IndexOf(agentID) == place
		return isThereAnyway || !slices.Contains(byTree.AgentIDs(), agentID)
	})
	layout := byTree.Seat(d.chosen)
	if slices.Contains(layout.Waiting, focusedID) {
		lastPlace := max(d.last.IndexOf(focusedID), 0)
		layout = byTree.Seat(d.chosenWith(focusedID, min(lastPlace, len(layout.Tiles)-1)))
	}
	d.last = layout
	return layout
}

// chosenWith is the chosen agents with this one at a place, and at no other.
func (d *TileSeatingDomain) chosenWith(agentID string, place int) map[int]string {
	chosen := maps.Clone(d.chosen)
	maps.DeleteFunc(chosen, func(_ int, chosenID string) bool { return chosenID == agentID })
	chosen[place] = agentID
	return chosen
}
