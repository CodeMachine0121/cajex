package window

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func agentOf(id, project, parent string, status AgentStatus, created int64) AgentDto {
	return AgentDto{AgentID: id, ProjectID: project, ParentAgentID: parent, Name: id, Status: status, CreatedAtUnixMilli: created}
}

func idsOf(agents []AgentDto) []string {
	ids := make([]string, len(agents))
	for index, agent := range agents {
		ids[index] = agent.AgentID
	}
	return ids
}

func TestWindowDomain_CurrentProject(t *testing.T) {
	alpha, beta := ProjectDto{ProjectID: "p1", Name: "alpha", RootPath: "/alpha"}, ProjectDto{ProjectID: "p2", Name: "beta", RootPath: "/beta", Open: true}
	tests := []struct {
		name     string
		steps    func(w *WindowDomain)
		expected string
	}{
		{"Nothing registered means no current project", func(w *WindowDomain) { w.Apply(WindowSnapshotDto{}) }, ""},
		{"The first open project is current at the start", func(w *WindowDomain) {
			w.Apply(WindowSnapshotDto{Projects: []ProjectDto{alpha, beta}, ProjectID: "p2"})
		}, "p2"},
		{"With nothing open the first registered project is current", func(w *WindowDomain) {
			w.Apply(WindowSnapshotDto{Projects: []ProjectDto{alpha, {ProjectID: "p3", Name: "gamma"}}})
		}, "p1"},
		{"The current project is kept by id across refreshes", func(w *WindowDomain) {
			w.Apply(WindowSnapshotDto{Projects: []ProjectDto{alpha, beta}})
			w.SetCurrentProject("p1")
			w.Apply(WindowSnapshotDto{Projects: []ProjectDto{beta, alpha}})
		}, "p1"},
		{"A removed current project falls back to the first project", func(w *WindowDomain) {
			w.Apply(WindowSnapshotDto{Projects: []ProjectDto{alpha, beta}})
			w.SetCurrentProject("p2")
			w.Apply(WindowSnapshotDto{Projects: []ProjectDto{alpha}})
		}, "p1"},
		{"Choosing an unknown project changes nothing", func(w *WindowDomain) {
			w.Apply(WindowSnapshotDto{Projects: []ProjectDto{alpha, beta}})
			w.SetCurrentProject("ghost")
		}, "p2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			window := NewWindowDomain()

			tt.steps(window)

			current, found := window.CurrentProject()
			assert.Equal(t, tt.expected != "", found)
			assert.Equal(t, tt.expected, current.ProjectID)
		})
	}
}

func TestWindowDomain_StaleWorktreesAreDropped(t *testing.T) {
	window := NewWindowDomain()
	projects := []ProjectDto{{ProjectID: "p1", RootPath: "/alpha", Open: true}, {ProjectID: "p2", RootPath: "/beta", Open: true}}
	worktrees := []WorktreeDto{{WorktreeID: "wt-1", CheckoutPath: "/alpha/.worktrees/wt-1"}}

	window.Apply(WindowSnapshotDto{Projects: projects, ProjectID: "p1", Worktrees: worktrees})
	_, shownForCurrent := window.WorktreeOf(AgentDto{WorkingDirectory: "/alpha/.worktrees/wt-1"})
	window.SetCurrentProject("p2")
	_, shownAfterSwitch := window.WorktreeOf(AgentDto{WorkingDirectory: "/alpha/.worktrees/wt-1"})
	window.Apply(WindowSnapshotDto{Projects: projects, ProjectID: "p1", Worktrees: worktrees})
	_, shownForStaleRefresh := window.WorktreeOf(AgentDto{WorkingDirectory: "/alpha/.worktrees/wt-1"})

	assert.True(t, shownForCurrent)
	assert.False(t, shownAfterSwitch, "switching forgets the old project's worktrees")
	assert.False(t, shownForStaleRefresh, "a refresh listed for another project is not shown")
}

func TestWindowDomain_AgentsOfCurrent(t *testing.T) {
	window := NewWindowDomain()
	window.Apply(WindowSnapshotDto{
		Projects: []ProjectDto{{ProjectID: "p1", Open: true}, {ProjectID: "p2", Open: true}},
		Agents: []AgentDto{
			agentOf("second", "p1", "", AgentStatusRunning, 20),
			agentOf("first", "p1", "", AgentStatusRunning, 10),
			agentOf("tie-a", "p1", "", AgentStatusRunning, 30),
			agentOf("tie-b", "p1", "", AgentStatusRunning, 30),
			agentOf("b1", "p2", "", AgentStatusRunning, 5),
		},
	})

	assert.Equal(t, []string{"first", "second", "tie-a", "tie-b"}, idsOf(window.AgentsOfCurrent()), "only the current project, oldest first, ties in the Daemon's order")
	window.SetCurrentProject("p2")
	assert.Equal(t, []string{"b1"}, idsOf(window.AgentsOfCurrent()))
}

func TestWindowDomain_LiveAgentCount(t *testing.T) {
	window := NewWindowDomain()
	window.Apply(WindowSnapshotDto{
		Projects: []ProjectDto{{ProjectID: "p1", Open: true}},
		Agents: []AgentDto{
			agentOf("run", "p1", "", AgentStatusRunning, 1),
			agentOf("start", "p1", "", AgentStatusStarting, 2),
			agentOf("frozen", "p1", "", AgentStatusFrozen, 3),
			agentOf("queued", "p1", "", AgentStatusQueued, 4),
			agentOf("ended", "p1", "", AgentStatusExited, 5),
			agentOf("elsewhere", "p2", "", AgentStatusRunning, 6),
		},
	})

	assert.Equal(t, 3, window.LiveAgentCount(), "starting, running and frozen agents of the current project")
}

func TestWindowDomain_Parents(t *testing.T) {
	window := NewWindowDomain()
	window.Apply(WindowSnapshotDto{
		Projects: []ProjectDto{{ProjectID: "p1", Open: true}},
		Agents:   []AgentDto{agentOf("r", "p1", "", AgentStatusRunning, 1), agentOf("a", "p1", "r", AgentStatusRunning, 2), agentOf("x", "p2", "", AgentStatusRunning, 3)},
	})

	assert.Equal(t, map[string]string{"r": "", "a": "r"}, window.Parents())
}

func TestWindowDomain_TileTitle(t *testing.T) {
	project := ProjectDto{ProjectID: "p1", Name: "alpha", RootPath: "/alpha", Open: true, CurrentBranch: "main"}
	worktrees := []WorktreeDto{{WorktreeID: "wt-1", Branch: "cajex/auth-worker", CheckoutPath: "/alpha/.worktrees/wt-1"}}
	counts := map[string]ChangeCountsVo{"wt-1": {Added: 42}}
	inWorktree := AgentDto{AgentID: "a", ParentAgentID: "r", WorkingDirectory: "/alpha/.worktrees/wt-1"}
	tests := []struct {
		name     string
		agent    AgentDto
		counts   map[string]ChangeCountsVo
		expected TileTitleVo
	}{
		{"A worktree agent shows its branch and counts", inWorktree, counts, TileTitleVo{Branch: "cajex/auth-worker", Counts: &ChangeCountsVo{Added: 42}}},
		{"Counts are absent until the first fetch", inWorktree, nil, TileTitleVo{Branch: "cajex/auth-worker"}},
		{"A root agent in the project folder shows the folder's branch, no counts", AgentDto{AgentID: "r", WorkingDirectory: "/alpha"}, counts, TileTitleVo{Branch: "main", IsRoot: true}},
		{"A Sub-agent sharing the worktree shows the same branch and counts", AgentDto{AgentID: "b", ParentAgentID: "a", WorkingDirectory: "/alpha/.worktrees/wt-1"}, counts, TileTitleVo{Branch: "cajex/auth-worker", Counts: &ChangeCountsVo{Added: 42}}},
		{"A Sub-agent spawned into the project folder shows the folder's branch, no counts", AgentDto{AgentID: "c", ParentAgentID: "r", WorkingDirectory: "/alpha"}, counts, TileTitleVo{Branch: "main"}},
		{"An agent in any other folder shows no branch", AgentDto{AgentID: "z", ParentAgentID: "r", WorkingDirectory: "/elsewhere"}, counts, TileTitleVo{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			window := NewWindowDomain()
			window.Apply(WindowSnapshotDto{Projects: []ProjectDto{project}, ProjectID: "p1", Worktrees: worktrees})

			assert.Equal(t, tt.expected, window.TileTitle(tt.agent, tt.counts))
		})
	}
}

func TestWindowDomain_TileTitle_Repositories(t *testing.T) {
	workspace := ProjectDto{ProjectID: "p1", Name: "workspace", RootPath: "/home/workspace", Open: true}
	snapshot := WindowSnapshotDto{
		Projects: []ProjectDto{workspace}, ProjectID: "p1",
		Repositories: []RepositoryDto{{Place: "backend", Folder: "/home/workspace/backend"}, {Place: "frontend", Folder: "/home/workspace/frontend"}},
		Worktrees: []WorktreeDto{
			{WorktreeID: "wt-ui", Branch: "feature/login", CheckoutPath: "/trees/workspace/frontend/feature/login", RepositoryPlace: "frontend"},
			{WorktreeID: "wt-shop", Branch: "fix-2", CheckoutPath: "/trees/shop/fix-2", RepositoryPlace: "."},
		},
	}
	tests := []struct {
		name     string
		agent    AgentDto
		expected TileTitleVo
	}{
		{"An Agent Tile names its Project Repository before the branch", AgentDto{AgentID: "ui", ParentAgentID: "r", WorkingDirectory: "/trees/workspace/frontend/feature/login"}, TileTitleVo{Repository: "frontend", Branch: "feature/login"}},
		{"An agent in no repository shows no repository and no branch", AgentDto{AgentID: "r", WorkingDirectory: "/home/workspace"}, TileTitleVo{IsRoot: true}},
		{"An agent in a repository's own folder names that repository", AgentDto{AgentID: "x", ParentAgentID: "r", WorkingDirectory: "/home/workspace/backend/src"}, TileTitleVo{Repository: "backend"}},
		{"A folder sharing the start of a repository's name is not in it", AgentDto{AgentID: "y", ParentAgentID: "r", WorkingDirectory: "/home/workspace/backend-old"}, TileTitleVo{}},
		{"The repository at the Project Folder itself is not named", AgentDto{AgentID: "s", ParentAgentID: "r", WorkingDirectory: "/trees/shop/fix-2"}, TileTitleVo{Branch: "fix-2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			window := NewWindowDomain()
			window.Apply(snapshot)

			assert.Equal(t, tt.expected, window.TileTitle(tt.agent, nil))
		})
	}
	t.Run("the repositories of another project are dropped", func(t *testing.T) {
		window := NewWindowDomain()
		window.Apply(snapshot)
		assert.Len(t, window.Repositories(), 2)

		window.Apply(WindowSnapshotDto{Projects: snapshot.Projects, ProjectID: "p9", Repositories: snapshot.Repositories})

		assert.Empty(t, window.Repositories())
	})
	t.Run("a folder is in no repository only once the repositories are known", func(t *testing.T) {
		window := NewWindowDomain()
		window.Apply(WindowSnapshotDto{Projects: snapshot.Projects, ProjectID: "p1"})
		assert.False(t, window.WorksInNoRepository("/home/workspace"), "not known yet")

		known := snapshot
		known.RepositoriesKnown = true
		window.Apply(known)

		assert.True(t, window.WorksInNoRepository("/home/workspace"))
		assert.False(t, window.WorksInNoRepository("/home/workspace/backend"))
	})
	t.Run("switching projects forgets the repositories", func(t *testing.T) {
		window := NewWindowDomain()
		window.Apply(WindowSnapshotDto{Projects: append(snapshot.Projects, ProjectDto{ProjectID: "p2"}), ProjectID: "p1", Repositories: snapshot.Repositories})

		window.SetCurrentProject("p2")

		assert.Empty(t, window.Repositories())
	})
}

func TestTileTitleVo_DisplayRepository(t *testing.T) {
	shown := TileTitleVo{Repository: "front\x1b[2Jend"}.DisplayRepository()

	assert.NotContains(t, shown, "\x1b", "a repository's place is made inert before drawing")
	assert.True(t, strings.HasPrefix(shown, "front"))
}

func TestWindowDomain_Guardrails(t *testing.T) {
	window := NewWindowDomain()
	window.Apply(WindowSnapshotDto{
		Projects:         []ProjectDto{{ProjectID: "p1", Open: true}, {ProjectID: "p2"}},
		FrozenProjectIDs: []string{"p1"},
		Warnings:         []RateLimitWarningDto{{ProjectID: "p1", RefusedCount: 2}},
	})

	warning, flagged := window.WarningOf("p1")
	_, otherFlagged := window.WarningOf("p2")

	assert.True(t, window.IsFrozen("p1"))
	assert.False(t, window.IsFrozen("p2"))
	assert.True(t, flagged)
	assert.Equal(t, 2, warning.RefusedCount)
	assert.False(t, otherFlagged)
}

func TestWindowDomain_CanStartAgent(t *testing.T) {
	tests := []struct {
		name     string
		projects []ProjectDto
		expected error
	}{
		{"No project is refused", nil, ErrSelectProject},
		{"A closed project is refused", []ProjectDto{{ProjectID: "p1"}}, ErrOpenProject},
		{"An open project is allowed", []ProjectDto{{ProjectID: "p1", Open: true}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			window := NewWindowDomain()
			window.Apply(WindowSnapshotDto{Projects: tt.projects})

			assert.Equal(t, tt.expected, window.CanStartAgent())
		})
	}

	t.Run("Acting on a project needs one", func(t *testing.T) {
		window := NewWindowDomain()
		assert.Equal(t, ErrSelectProject, window.CheckProjectChosen())
		window.Apply(WindowSnapshotDto{Projects: []ProjectDto{{ProjectID: "p1"}}})
		assert.NoError(t, window.CheckProjectChosen())
	})
}

func TestWindowDomain_WorktreesOfCurrent(t *testing.T) {
	window := NewWindowDomain()
	projects := []ProjectDto{{ProjectID: "p1", RootPath: "/alpha", Open: true}, {ProjectID: "p2", RootPath: "/beta", Open: true}}
	worktrees := []WorktreeDto{{WorktreeID: "wt-1", OwnerName: "auth-worker"}, {WorktreeID: "wt-2", OwnerName: "docs"}}

	window.Apply(WindowSnapshotDto{Projects: projects, ProjectID: "p1", Worktrees: worktrees})
	listed := window.WorktreesOfCurrent()
	window.SetCurrentProject("p2")

	assert.Equal(t, worktrees, listed, "in the order the Daemon gave them")
	assert.Empty(t, window.WorktreesOfCurrent(), "another project's worktrees are not offered")
}

func TestTileTitleVo_DisplayBranch(t *testing.T) {
	assert.Equal(t, "cajex/2Jauth", TileTitleVo{Branch: "cajex/\u009b2Jauth"}.DisplayBranch(), "the C1 control a branch name may hold is dropped, so the rest is plain text")
}

func TestWindowDomain_AgentOfCurrent(t *testing.T) {
	window := NewWindowDomain()
	window.Apply(WindowSnapshotDto{
		Projects: []ProjectDto{{ProjectID: "p1", Open: true}},
		Agents:   []AgentDto{agentOf("a", "p1", "", AgentStatusRunning, 1), agentOf("x", "p2", "", AgentStatusRunning, 2)},
	})

	member, found := window.AgentOfCurrent("a")
	_, foundElsewhere := window.AgentOfCurrent("x")

	assert.True(t, found)
	assert.Equal(t, "a", member.AgentID)
	assert.False(t, foundElsewhere, "an agent of another project")
}
