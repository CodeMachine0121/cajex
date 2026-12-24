package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
)

// refresh asks the Daemon for a snapshot; while one is in flight the next one is queued instead.
func (m *Model) refresh() tea.Cmd {
	if m.refreshing {
		m.refreshQueued = true
		return nil
	}
	m.refreshing = true
	project, found := m.window.CurrentProject()
	projectID, messagesOf := "", ""
	if found {
		projectID = project.ProjectID
		if m.overlay == overlayMessages {
			messagesOf = project.ProjectID
		}
	}
	daemon := m.cfg.WindowProxy
	return page.DaemonCmd(refreshTimeout, func(ctx context.Context) tea.Msg {
		snapshot, err := daemon.Snapshot(ctx, projectID)
		if err != nil {
			return refreshFailedMsg{err: err}
		}
		if messagesOf == "" {
			return snapshotMsg{snapshot: snapshot}
		}
		messages, err := daemon.ListMessages(ctx, messagesOf)
		if err != nil {
			return refreshFailedMsg{err: err}
		}
		return snapshotMsg{snapshot: snapshot, messages: messages}
	})
}

// afterRefresh runs a queued refresh at once, otherwise makes sure the next tick is scheduled.
func (m *Model) afterRefresh() tea.Cmd {
	if m.refreshQueued {
		m.refreshQueued = false
		return m.refresh()
	}
	return m.scheduleTick()
}

func (m *Model) scheduleTick() tea.Cmd {
	if m.tickPending {
		return nil
	}
	m.tickPending = true
	interval := m.cfg.RefreshInterval
	if m.away {
		interval = m.cfg.RetryInterval
	}
	return tea.Tick(interval, func(time.Time) tea.Msg { return tickMsg{} })
}
