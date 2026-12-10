package terminals

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/window"
)

func TestPlaceChooserDomain(t *testing.T) {
	project := window.ProjectDto{ProjectID: "p1", RootPath: "/alpha"}
	worktrees := []window.WorktreeDto{
		{WorktreeID: "w1", OwnerName: "auth-worker", CheckoutPath: "/alpha/.worktrees/w1"},
		{WorktreeID: "w2", OwnerName: "evil\x1b[2Jname", CheckoutPath: "/alpha/.worktrees/w2"},
	}

	t.Run("Success: the project folder comes first, then each worktree", func(t *testing.T) {
		chooser := NewPlaceChooserDomain(project, nil, worktrees)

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
		chooser := NewPlaceChooserDomain(project, nil, nil)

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
			chooser := NewPlaceChooserDomain(project, nil, worktrees)

			for _, step := range tt.steps {
				chooser.Move(step)
			}

			assert.Equal(t, tt.expectedIndex, chooser.Index())
			assert.Equal(t, chooser.Rows()[tt.expectedIndex], chooser.Selected())
		})
	}
}

func TestPlaceChooserDomain_Refresh(t *testing.T) {
	project := window.ProjectDto{ProjectID: "p1", RootPath: "/alpha"}
	first := window.WorktreeDto{WorktreeID: "w1", OwnerName: "auth-worker", CheckoutPath: "/wt/1"}
	second := window.WorktreeDto{WorktreeID: "w2", OwnerName: "docs", CheckoutPath: "/wt/2"}
	tests := []struct {
		name          string
		before        []window.WorktreeDto
		moveDown      int
		after         []window.WorktreeDto
		expectedRows  int
		expectedLabel string
	}{
		{name: "Success: a worktree learned later is offered", before: nil, after: []window.WorktreeDto{first}, expectedRows: 2, expectedLabel: "project folder"},
		{name: "Success: the highlight stays on the same worktree when another one appears before it", before: []window.WorktreeDto{second}, moveDown: 1, after: []window.WorktreeDto{first, second}, expectedRows: 3, expectedLabel: "docs"},
		{name: "Success: the highlight stays within the list when its worktree is gone", before: []window.WorktreeDto{first, second}, moveDown: 2, after: []window.WorktreeDto{first}, expectedRows: 2, expectedLabel: "auth-worker"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chooser := NewPlaceChooserDomain(project, nil, tt.before)
			for range tt.moveDown {
				chooser.Move(1)
			}

			chooser.Refresh(project, nil, tt.after)

			assert.Len(t, chooser.Rows(), tt.expectedRows)
			assert.Equal(t, tt.expectedLabel, chooser.Selected().Label)
		})
	}
}

func TestPlaceChooserDomain_Repositories(t *testing.T) {
	workspace := window.ProjectDto{ProjectID: "p1", RootPath: "/home/workspace"}
	repositories := []window.RepositoryDto{{Place: "backend", Folder: "/home/workspace/backend"}, {Place: "frontend", Folder: "/home/workspace/frontend"}}
	worktrees := []window.WorktreeDto{
		{WorktreeID: "w-ui", OwnerName: "ui-dev", CheckoutPath: "/trees/workspace/frontend/feature/login", RepositoryPlace: "frontend"},
		{WorktreeID: "w-api", OwnerName: "api-dev", CheckoutPath: "/trees/workspace/backend/feature/login", RepositoryPlace: "backend"},
		{WorktreeID: "w-old", OwnerName: "old", CheckoutPath: "/trees/workspace/gone/x", RepositoryPlace: "gone"},
	}

	t.Run("A Terminal can be opened in the Project Folder, a Project Repository's folder or a worktree", func(t *testing.T) {
		chooser := NewPlaceChooserDomain(workspace, repositories, worktrees)

		assert.Equal(t, []PlaceRowVo{
			{Label: "project folder", Folder: "/home/workspace"},
			{Label: "backend", Folder: "/home/workspace/backend", RepositoryPlace: "backend"},
			{Label: "api-dev", Folder: "/trees/workspace/backend/feature/login", WorktreeID: "w-api", Indented: true},
			{Label: "frontend", Folder: "/home/workspace/frontend", RepositoryPlace: "frontend"},
			{Label: "ui-dev", Folder: "/trees/workspace/frontend/feature/login", WorktreeID: "w-ui", Indented: true},
			{Label: "old", Folder: "/trees/workspace/gone/x", WorktreeID: "w-old"},
		}, chooser.Rows())
		assert.Equal(t, "  api-dev", chooser.Rows()[2].DisplayLabel())
		assert.Equal(t, "backend", chooser.Rows()[1].DisplayLabel())
	})
	t.Run("A Project with no repository offers only its folder", func(t *testing.T) {
		notes := window.ProjectDto{ProjectID: "p2", RootPath: "/home/notes"}

		chooser := NewPlaceChooserDomain(notes, []window.RepositoryDto{}, nil)

		assert.Equal(t, []PlaceRowVo{{Label: "project folder", Folder: "/home/notes"}}, chooser.Rows())
	})
	t.Run("The repository at the Project Folder itself is the project folder row, its worktrees follow it", func(t *testing.T) {
		shop := window.ProjectDto{ProjectID: "p3", RootPath: "/work/shop"}

		chooser := NewPlaceChooserDomain(shop, []window.RepositoryDto{{Place: ".", Folder: "/work/shop"}},
			[]window.WorktreeDto{{WorktreeID: "w1", OwnerName: "fixer", CheckoutPath: "/trees/shop/fix-2", RepositoryPlace: "."}})

		assert.Equal(t, []PlaceRowVo{
			{Label: "project folder", Folder: "/work/shop"},
			{Label: "fixer", Folder: "/trees/shop/fix-2", WorktreeID: "w1"},
		}, chooser.Rows())
	})
	t.Run("The highlight stays on a repository's row when the places are listed again", func(t *testing.T) {
		chooser := NewPlaceChooserDomain(workspace, repositories, nil)
		chooser.Move(2)
		require.Equal(t, "frontend", chooser.Selected().RepositoryPlace)

		chooser.Refresh(workspace, append([]window.RepositoryDto{{Place: "api", Folder: "/home/workspace/api"}}, repositories...), nil)

		assert.Equal(t, "frontend", chooser.Selected().RepositoryPlace)
	})
}
