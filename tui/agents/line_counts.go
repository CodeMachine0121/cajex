package agents

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// countsTimeout is how long one question for the lines changed may take.
const countsTimeout = 2 * time.Second

type (
	// CountsTickMsg asks the page to fetch the lines-changed counts again.
	CountsTickMsg struct{}
	countsMsg     struct {
		counts map[string]window.ChangeCountsVo
	}
)

// LineCountsDomain are the lines every worktree added and removed: asked for on a tick while the page is visible, and at
// once for a worktree nobody asked about yet.
type LineCountsDomain struct {
	proxy     IAgentProxy
	interval  time.Duration
	counts    map[string]window.ChangeCountsVo
	asked     map[string]bool
	isTicking bool
}

// NewLineCountsDomain knows no counts and does not tick yet.
func NewLineCountsDomain(proxy IAgentProxy, interval time.Duration) *LineCountsDomain {
	return &LineCountsDomain{proxy: proxy, interval: interval, counts: map[string]window.ChangeCountsVo{}, asked: map[string]bool{}}
}

// ByWorktree are the counts that arrived, by worktree id.
func (c *LineCountsDomain) ByWorktree() map[string]window.ChangeCountsVo { return c.counts }

// Forget drops the counts of the previous project; the tick goes on.
func (c *LineCountsDomain) Forget() {
	c.counts, c.asked = map[string]window.ChangeCountsVo{}, map[string]bool{}
}

// Start begins to tick; nil when it already does.
func (c *LineCountsDomain) Start() tea.Cmd {
	if c.isTicking {
		return nil
	}
	c.isTicking = true
	return c.tick()
}

// Stop ends ticking: the tick that just came was the last one.
func (c *LineCountsDomain) Stop() { c.isTicking = false }

// Refresh asks again for the worktrees and schedules the next tick.
func (c *LineCountsDomain) Refresh(projectID string, worktreeIDs []string) tea.Cmd {
	return tea.Batch(c.ask(projectID, worktreeIDs), c.tick())
}

// AskForNew asks at once when one of the worktrees was never asked about, so a new tile does not wait for the next tick.
func (c *LineCountsDomain) AskForNew(projectID string, worktreeIDs []string) tea.Cmd {
	hasNew := false
	for _, id := range worktreeIDs {
		hasNew = hasNew || !c.asked[id]
		c.asked[id] = true
	}
	if !hasNew {
		return nil
	}
	return c.ask(projectID, worktreeIDs)
}

// Take keeps the counts that arrived.
func (c *LineCountsDomain) Take(counts map[string]window.ChangeCountsVo) {
	for worktreeID, count := range counts {
		c.counts[worktreeID] = count
	}
}

func (c *LineCountsDomain) tick() tea.Cmd {
	return tea.Tick(c.interval, func(time.Time) tea.Msg { return CountsTickMsg{} })
}

func (c *LineCountsDomain) ask(projectID string, worktreeIDs []string) tea.Cmd {
	if len(worktreeIDs) == 0 {
		return nil
	}
	return page.DaemonCmd(countsTimeout, func(ctx context.Context) tea.Msg {
		counts, err := c.proxy.ChangeCounts(ctx, projectID, worktreeIDs)
		if err != nil {
			return nil
		}
		return countsMsg{counts: counts}
	})
}
