package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/window"
)

var switcherProjects = []window.ProjectDto{
	{ProjectID: "p1", Name: "alpha", Open: true},
	{ProjectID: "p2", Name: "beta", Open: true},
	{ProjectID: "p3", Name: "gamma"},
}

// windowOn is a window with the switcher's projects, this one current.
func windowOn(projectID string) *window.WindowDomain {
	current := window.NewWindowDomain()
	current.Apply(window.WindowSnapshotDto{Projects: switcherProjects})
	current.SetCurrentProject(projectID)
	return current
}

func rowNames(rows []SwitcherRowVo) []string {
	names := make([]string, len(rows))
	for index, row := range rows {
		names[index] = row.Project.Name
		if row.IsAdd {
			names[index] = "+ Add project"
		}
	}
	return names
}

func TestProjectSwitcherDomain_Filter(t *testing.T) {
	tests := []struct {
		name     string
		query    string
		expected []string
	}{
		{"An empty query lists every project and the add row last", "", []string{"alpha", "beta", "gamma", "+ Add project"}},
		{"A word matches case-insensitively", "BE", []string{"beta", "+ Add project"}},
		{"Every word must match", "a m", []string{"gamma", "+ Add project"}},
		{"No match leaves only the add row", "zzz", []string{"+ Add project"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			switcher := NewProjectSwitcherDomain(windowOn("p1"), SwitcherActionsVo{})

			switcher.Filter(tt.query)

			assert.Equal(t, tt.expected, rowNames(switcher.Rows()))
			assert.Equal(t, 0, switcher.Cursor(), "filtering highlights the first row")
		})
	}
}

func TestProjectSwitcherDomain_Cursor(t *testing.T) {
	t.Run("The cursor starts on the current project", func(t *testing.T) {
		assert.Equal(t, 1, NewProjectSwitcherDomain(windowOn("p2"), SwitcherActionsVo{}).Cursor())
	})
	t.Run("The cursor starts on the first row when the current project is unknown", func(t *testing.T) {
		assert.Equal(t, 0, NewProjectSwitcherDomain(windowOn(""), SwitcherActionsVo{}).Cursor())
	})
	t.Run("Moving is clamped at both ends and the last row is the add row", func(t *testing.T) {
		switcher := NewProjectSwitcherDomain(windowOn("p1"), SwitcherActionsVo{})

		switcher.Move(-1)
		first := switcher.Chosen()
		switcher.Move(10)
		last := switcher.Chosen()

		assert.Equal(t, "alpha", first.Project.Name)
		assert.True(t, last.IsAdd)
	})
	t.Run("Typing a name and choosing picks the first match", func(t *testing.T) {
		switcher := NewProjectSwitcherDomain(windowOn("p1"), SwitcherActionsVo{})
		switcher.Filter("be")

		assert.Equal(t, "p2", switcher.Chosen().Project.ProjectID)
	})
}
