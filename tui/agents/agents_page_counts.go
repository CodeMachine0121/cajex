package agents

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
)

// countsTick schedules the next refresh of the lines-changed counts.
func (p *AgentsPage) countsTick() tea.Cmd {
	return tea.Tick(p.countsInterval, func(time.Time) tea.Msg { return CountsTickMsg{} })
}

func (p *AgentsPage) worktreeIDs() []string {
	var ids []string
	for _, agent := range p.agents {
		if worktree, found := p.window.WorktreeOf(agent); found && !slices.Contains(ids, worktree.WorktreeID) {
			ids = append(ids, worktree.WorktreeID)
		}
	}
	return ids
}

func (p *AgentsPage) fetchCounts() tea.Cmd {
	ids := p.worktreeIDs()
	project, found := p.window.CurrentProject()
	if len(ids) == 0 || !found {
		return nil
	}
	daemon := p.proxy
	return page.DaemonCmd(countsTimeout, func(ctx context.Context) tea.Msg {
		counts, err := daemon.ChangeCounts(ctx, project.ProjectID, ids)
		if err != nil {
			return nil
		}
		return countsMsg{counts: counts}
	})
}

// fetchNewCounts asks at once for the worktrees whose counts were never asked for, so a new tile does not wait for the
// next tick.
func (p *AgentsPage) fetchNewCounts() tea.Cmd {
	fresh := false
	for _, id := range p.worktreeIDs() {
		if !p.countsAttempted[id] {
			p.countsAttempted[id] = true
			fresh = true
		}
	}
	if !fresh {
		return nil
	}
	return p.fetchCounts()
}
