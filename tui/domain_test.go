package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func agentOf(id, project, parent string, status AgentStatus, created int64) AgentDto {
	return AgentDto{AgentID: id, ProjectID: project, ParentAgentID: parent, Name: id, Status: status, CreatedAtUnixMilli: created}
}

func rowIDs(rows []AgentRowVo) []string {
	ids := make([]string, len(rows))
	for index, row := range rows {
		ids[index] = row.Agent.AgentID
	}
	return ids
}

func TestWorkspaceDomain_LiveAgentCount(t *testing.T) {
	workspace := NewWorkspaceDomain()
	workspace.Apply(WorkspaceSnapshotDto{
		Projects: []ProjectDto{{ProjectID: "p1", Open: true}, {ProjectID: "p2"}},
		Agents: []AgentDto{
			agentOf("a1", "p1", "", AgentStatusRunning, 1),
			agentOf("a2", "p1", "", AgentStatusStarting, 2),
			agentOf("a3", "p1", "", AgentStatusExited, 3),
			agentOf("b1", "other", "", AgentStatusRunning, 4),
		},
	})

	tests := []struct {
		name      string
		projectID string
		expected  int
	}{
		{"Starting and running agents are live, exited ones are not", "p1", 2},
		{"A project without agents has none", "p2", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, workspace.LiveAgentCount(tt.projectID))
		})
	}
}

func TestWorkspaceDomain_AgentRows(t *testing.T) {
	tests := []struct {
		name           string
		agents         []AgentDto
		expectedIDs    []string
		expectedDepths []int
	}{
		{
			name: "Only the selected project's agents, flat, oldest first",
			agents: []AgentDto{
				agentOf("second", "p1", "", AgentStatusRunning, 20),
				agentOf("first", "p1", "", AgentStatusRunning, 10),
				agentOf("b1", "p2", "", AgentStatusRunning, 5),
			},
			expectedIDs:    []string{"first", "second"},
			expectedDepths: []int{0, 0},
		},
		{
			name: "Children sit directly below their parent and are indented",
			agents: []AgentDto{
				agentOf("p", "p1", "", AgentStatusRunning, 1),
				agentOf("other", "p1", "", AgentStatusRunning, 2),
				agentOf("c1", "p1", "p", AgentStatusRunning, 3),
				agentOf("g1", "p1", "c1", AgentStatusRunning, 4),
			},
			expectedIDs:    []string{"p", "c1", "g1", "other"},
			expectedDepths: []int{0, 1, 2, 0},
		},
		{
			name: "An agent whose parent is not in the project is a root",
			agents: []AgentDto{
				agentOf("orphan", "p1", "elsewhere", AgentStatusRunning, 1),
			},
			expectedIDs:    []string{"orphan"},
			expectedDepths: []int{0},
		},
		{
			name: "Equal creation times keep the order the Daemon listed them in",
			agents: []AgentDto{
				agentOf("zz-first", "p1", "", AgentStatusRunning, 1),
				agentOf("aa-second", "p1", "", AgentStatusRunning, 1),
			},
			expectedIDs:    []string{"zz-first", "aa-second"},
			expectedDepths: []int{0, 0},
		},
		{name: "No agents", expectedIDs: []string{}, expectedDepths: []int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspace := NewWorkspaceDomain()
			workspace.Apply(WorkspaceSnapshotDto{Projects: []ProjectDto{{ProjectID: "p1"}, {ProjectID: "p2"}}, Agents: tt.agents})

			rows := workspace.AgentRows()

			depths := make([]int, len(rows))
			for index, row := range rows {
				depths[index] = row.Depth
			}
			assert.Equal(t, tt.expectedIDs, rowIDs(rows))
			assert.Equal(t, tt.expectedDepths, depths)
		})
	}
}

func TestWorkspaceDomain_Selection(t *testing.T) {
	snapshot := WorkspaceSnapshotDto{
		Projects:  []ProjectDto{{ProjectID: "p1", Open: true}, {ProjectID: "p2", Open: true}},
		Agents:    []AgentDto{agentOf("a1", "p1", "", AgentStatusRunning, 1), agentOf("a2", "p1", "", AgentStatusRunning, 2), agentOf("b1", "p2", "", AgentStatusRunning, 3)},
		Worktrees: []WorktreeDto{{WorktreeID: "wt-1", Branch: "cajex/x"}},
	}

	t.Run("The first project and first agent are selected initially", func(t *testing.T) {
		workspace := NewWorkspaceDomain()
		workspace.Apply(snapshot)

		project, _ := workspace.SelectedProject()
		agent, found := workspace.SelectedAgent()

		assert.Equal(t, "p1", project.ProjectID)
		assert.True(t, found)
		assert.Equal(t, "a1", agent.AgentID)
	})

	t.Run("The cursor moves across agents then worktrees and clamps", func(t *testing.T) {
		workspace := NewWorkspaceDomain()
		workspace.Apply(snapshot)

		workspace.MoveRow(-1)
		first, _ := workspace.SelectedAgent()
		workspace.MoveRow(1)
		second, _ := workspace.SelectedAgent()
		workspace.MoveRow(1)
		worktree, onWorktree := workspace.SelectedWorktree()
		_, onAgent := workspace.SelectedAgent()
		workspace.MoveRow(5)
		clamped, _ := workspace.SelectedWorktree()

		assert.Equal(t, "a1", first.AgentID)
		assert.Equal(t, "a2", second.AgentID)
		assert.True(t, onWorktree)
		assert.False(t, onAgent)
		assert.Equal(t, "wt-1", worktree.WorktreeID)
		assert.Equal(t, "wt-1", clamped.WorktreeID)
	})

	t.Run("Selection survives a refresh by id even when order changes", func(t *testing.T) {
		workspace := NewWorkspaceDomain()
		workspace.Apply(snapshot)
		workspace.MoveProject(1)
		workspace.MoveRow(0)

		reordered := snapshot
		reordered.Projects = []ProjectDto{{ProjectID: "p2", Open: true}, {ProjectID: "p1", Open: true}}
		workspace.Apply(reordered)

		project, _ := workspace.SelectedProject()
		assert.Equal(t, "p2", project.ProjectID)
	})

	t.Run("When the selected agent disappears the first remaining one is selected", func(t *testing.T) {
		workspace := NewWorkspaceDomain()
		workspace.Apply(snapshot)
		workspace.MoveRow(1)

		remaining := snapshot
		remaining.Agents = []AgentDto{agentOf("a1", "p1", "", AgentStatusRunning, 1)}
		workspace.Apply(remaining)

		agent, _ := workspace.SelectedAgent()
		assert.Equal(t, "a1", agent.AgentID)
	})

	t.Run("When the selected project disappears the first project is selected", func(t *testing.T) {
		workspace := NewWorkspaceDomain()
		workspace.Apply(snapshot)
		workspace.MoveProject(1)

		workspace.Apply(WorkspaceSnapshotDto{Projects: []ProjectDto{{ProjectID: "p1"}}})

		project, _ := workspace.SelectedProject()
		assert.Equal(t, "p1", project.ProjectID)
	})

	t.Run("Moving the project resets the row, drops worktrees and clamps", func(t *testing.T) {
		workspace := NewWorkspaceDomain()
		workspace.Apply(snapshot)
		workspace.MoveRow(1)

		workspace.MoveProject(1)
		workspace.MoveProject(1)
		agent, _ := workspace.SelectedAgent()
		project, _ := workspace.SelectedProject()
		workspace.MoveProject(-5)
		back, _ := workspace.SelectedProject()

		assert.Equal(t, "b1", agent.AgentID)
		assert.Equal(t, "p2", project.ProjectID)
		assert.Empty(t, workspace.Worktrees())
		assert.Equal(t, "p1", back.ProjectID)
	})

	t.Run("Worktrees listed for another project's repository are dropped", func(t *testing.T) {
		tests := []struct {
			name              string
			repositoryPath    string
			expectedWorktrees int
		}{
			{"Worktrees of the selected project's repository are kept", "/alpha", 1},
			{"Worktrees of another repository are dropped", "/beta", 0},
			{"A snapshot asked for no repository carries no worktrees", "", 0},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				workspace := NewWorkspaceDomain()

				workspace.Apply(WorkspaceSnapshotDto{
					RepositoryPath: tt.repositoryPath,
					Projects:       []ProjectDto{{ProjectID: "p1", RootPath: "/alpha"}},
					Worktrees:      []WorktreeDto{{WorktreeID: "wt-1"}},
				})

				assert.Len(t, workspace.Worktrees(), tt.expectedWorktrees)
			})
		}
	})

	t.Run("Moving with nothing to move over does nothing", func(t *testing.T) {
		workspace := NewWorkspaceDomain()

		workspace.MoveProject(1)
		workspace.MoveRow(1)

		_, projectFound := workspace.SelectedProject()
		assert.False(t, projectFound)
		assert.Equal(t, 0, workspace.SelectedRow())
	})

	t.Run("Focus toggles between the rail and the middle", func(t *testing.T) {
		workspace := NewWorkspaceDomain()

		workspace.ToggleFocus()
		middle := workspace.Focus()
		workspace.ToggleFocus()

		assert.Equal(t, FocusMiddle, middle)
		assert.Equal(t, FocusRail, workspace.Focus())
	})
}

func TestWorkspaceDomain_Availability(t *testing.T) {
	tests := []struct {
		name     string
		snapshot WorkspaceSnapshotDto
		move     int
		action   func(*WorkspaceDomain) error
		expected error
	}{
		{"Start without a project", WorkspaceSnapshotDto{}, 0, (*WorkspaceDomain).CanStartAgent, ErrSelectProject},
		{"Start in a closed project", WorkspaceSnapshotDto{Projects: []ProjectDto{{ProjectID: "p1"}}}, 0, (*WorkspaceDomain).CanStartAgent, ErrOpenProject},
		{"Start in an open project", WorkspaceSnapshotDto{Projects: []ProjectDto{{ProjectID: "p1", Open: true}}}, 0, (*WorkspaceDomain).CanStartAgent, nil},
		{"Stop without an agent", WorkspaceSnapshotDto{Projects: []ProjectDto{{ProjectID: "p1"}}}, 0, (*WorkspaceDomain).CanStopAgent, ErrSelectAgent},
		{"Stop with an agent", WorkspaceSnapshotDto{Projects: []ProjectDto{{ProjectID: "p1"}}, Agents: []AgentDto{agentOf("a1", "p1", "", AgentStatusRunning, 1)}}, 0, (*WorkspaceDomain).CanStopAgent, nil},
		{"Attach without an agent", WorkspaceSnapshotDto{}, 0, (*WorkspaceDomain).CanAttach, ErrSelectAgent},
		{"Merge without a worktree", WorkspaceSnapshotDto{Projects: []ProjectDto{{ProjectID: "p1"}}}, 0, (*WorkspaceDomain).CanMerge, ErrSelectWorktree},
		{"Merge with a worktree selected", WorkspaceSnapshotDto{Projects: []ProjectDto{{ProjectID: "p1"}}, Worktrees: []WorktreeDto{{WorktreeID: "wt-1"}}}, 0, (*WorkspaceDomain).CanMerge, nil},
		{"Toggle without a project", WorkspaceSnapshotDto{}, 0, (*WorkspaceDomain).CanToggleProject, ErrSelectProject},
		{"Toggle with a project", WorkspaceSnapshotDto{Projects: []ProjectDto{{ProjectID: "p1"}}}, 0, (*WorkspaceDomain).CanToggleProject, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspace := NewWorkspaceDomain()
			workspace.Apply(tt.snapshot)

			err := tt.action(workspace)

			assert.Equal(t, tt.expected, err)
		})
	}
}
