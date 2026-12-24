package agents

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

func TestTileLayoutDomain_NoAgentIsLostWhateverHappens(t *testing.T) {
	random := rand.New(rand.NewPCG(20261225, 1)) //nolint:gosec // the same steps on every run
	areas := []canvas.RectVo{{Width: 260, Height: 44}, {Width: 160, Height: 44}, {Width: 160, Height: 30}, {Width: 100, Height: 30}, {Width: 60, Height: 12}}
	var everyone []string
	parents := map[string]string{}
	for index := range 14 {
		agentID := fmt.Sprintf("agent-%d", index)
		if index > 0 && random.IntN(4) > 0 {
			parents[agentID] = everyone[random.IntN(index)]
		}
		everyone = append(everyone, agentID)
	}
	layout, team, area, focusedID := NewTileLayoutDomain(), slices.Clone(everyone[:6]), areas[0], everyone[0]

	for step := range 5000 {
		action, picked := "", everyone[random.IntN(len(everyone))]
		position := slices.Index(team, picked)
		switch choice := random.IntN(5); {
		case choice == 0 && position < 0:
			action, team = "starts", append(team, picked)
		case choice == 0 && len(team) > 1:
			action, team = "leaves", slices.Delete(team, position, position+1)
			if picked == focusedID {
				focusedID = ""
			}
		case choice == 1:
			action, area = "area changes", areas[random.IntN(len(areas))]
		case choice == 2 && position >= 0:
			action = "is brought in"
			layout.BringIn(picked, focusedID, startedAs(everyone, team), parents, area)
			focusedID = picked
		case choice == 3 && focusedID != "":
			action = "zoom"
			layout.ToggleZoom(focusedID)
		}

		arranged := layout.Arrange(startedAs(everyone, team), parents, area, focusedID)

		message := fmt.Sprintf("step %d: %s %s", step, picked, action)
		var placed []string
		for _, tile := range arranged.Tiles {
			placed = append(placed, tile.AgentID)
		}
		if arranged.IsZoomed {
			require.Equal(t, []string{focusedID}, placed, message)
			continue
		}
		require.ElementsMatch(t, team, append(slices.Clone(placed), arranged.Waiting...), message)
		if focusedID != "" {
			require.Contains(t, placed, focusedID, message)
		} else {
			focusedID = placed[random.IntN(len(placed))]
		}
	}
}

// startedAs are the agents of the team with the start times they have among everyone.
func startedAs(everyone, team []string) []TileAgentVo {
	return slices.DeleteFunc(started(everyone...), func(agent TileAgentVo) bool { return !slices.Contains(team, agent.AgentID) })
}
