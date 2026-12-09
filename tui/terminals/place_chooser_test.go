package terminals

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/workspace"
)

func TestPlaceChooserDomain(t *testing.T) {
	project := workspace.ProjectDto{ProjectID: "p1", RootPath: "/alpha"}
	worktrees := []workspace.WorktreeDto{
		{WorktreeID: "w1", OwnerName: "auth-worker", CheckoutPath: "/alpha/.worktrees/w1"},
		{WorktreeID: "w2", OwnerName: "evil\x1b[2Jname", CheckoutPath: "/alpha/.worktrees/w2"},
	}

	t.Run("Success: the project folder comes first, then each worktree", func(t *testing.T) {
		chooser := NewPlaceChooserDomain(project, worktrees)

		assert.Equal(t, []PlaceRowVo{
			{Label: "project folder", Folder: "/alpha"},
			{Label: "auth-worker", Folder: "/alpha/.worktrees/w1", WorktreeID: "w1"},
			{Label: chooser.Rows()[2].Label, Folder: "/alpha/.worktrees/w2", WorktreeID: "w2"},
		}, chooser.Rows())
		assert.NotContains(t, chooser.Rows()[2].Label, "\x1b", "owner names are made inert before drawing")
		assert.Equal(t, 0, chooser.Index())
		assert.Equal(t, "project folder", chooser.Selected().Label)
	})
	t.Run("Success: a project without worktrees offers only the project folder", func(t *testing.T) {
		chooser := NewPlaceChooserDomain(project, nil)

		assert.Len(t, chooser.Rows(), 1)
		chooser.Move(1)
		assert.Equal(t, 0, chooser.Index())
	})
	moves := []struct {
		name          string
		steps         []int
		expectedIndex int
	}{
		{name: "Success: down moves to the next row", steps: []int{1}, expectedIndex: 1},
		{name: "Success: down stops on the last row", steps: []int{1, 1, 1, 1}, expectedIndex: 2},
		{name: "Success: up stops on the first row", steps: []int{-1}, expectedIndex: 0},
		{name: "Success: up comes back", steps: []int{1, 1, -1}, expectedIndex: 1},
	}
	for _, tt := range moves {
		t.Run(tt.name, func(t *testing.T) {
			chooser := NewPlaceChooserDomain(project, worktrees)

			for _, step := range tt.steps {
				chooser.Move(step)
			}

			assert.Equal(t, tt.expectedIndex, chooser.Index())
			assert.Equal(t, chooser.Rows()[tt.expectedIndex], chooser.Selected())
		})
	}
}

func TestPlaceChooserDomain_Refresh(t *testing.T) {
	project := workspace.ProjectDto{ProjectID: "p1", RootPath: "/alpha"}
	first := workspace.WorktreeDto{WorktreeID: "w1", OwnerName: "auth-worker", CheckoutPath: "/wt/1"}
	second := workspace.WorktreeDto{WorktreeID: "w2", OwnerName: "docs", CheckoutPath: "/wt/2"}
	tests := []struct {
		name          string
		before        []workspace.WorktreeDto
		moveDown      int
		after         []workspace.WorktreeDto
		expectedRows  int
		expectedLabel string
	}{
		{name: "Success: a worktree learned later is offered", before: nil, after: []workspace.WorktreeDto{first}, expectedRows: 2, expectedLabel: "project folder"},
		{name: "Success: the highlight stays on the same worktree when another one appears before it", before: []workspace.WorktreeDto{second}, moveDown: 1, after: []workspace.WorktreeDto{first, second}, expectedRows: 3, expectedLabel: "docs"},
		{name: "Success: the highlight stays within the list when its worktree is gone", before: []workspace.WorktreeDto{first, second}, moveDown: 2, after: []workspace.WorktreeDto{first}, expectedRows: 2, expectedLabel: "auth-worker"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chooser := NewPlaceChooserDomain(project, tt.before)
			for range tt.moveDown {
				chooser.Move(1)
			}

			chooser.Refresh(project, tt.after)

			assert.Len(t, chooser.Rows(), tt.expectedRows)
			assert.Equal(t, tt.expectedLabel, chooser.Selected().Label)
		})
	}
}
