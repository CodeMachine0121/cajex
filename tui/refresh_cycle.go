package tui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// refreshTimeout is how long everything one refresh asks for may take.
const refreshTimeout = 2 * time.Second

// Messages of the refresh cycle.
type (
	tickMsg     struct{}
	snapshotMsg struct {
		snapshot window.WindowSnapshotDto
		messages []window.MessageDto
	}
	refreshFailedMsg struct{ err error }
)

// RefreshCycleDomain keeps the window up to date with the Daemon: one refresh at a time, at most one more waiting for
// it, and a tick for the next one, which comes at another pace while the Daemon is away.
type RefreshCycleDomain struct {
	proxy           IWindowProxy
	refreshInterval time.Duration
	retryInterval   time.Duration

	isRunning     bool
	isQueued      bool
	isTickPending bool
	isAway        bool
}

// NewRefreshCycleDomain starts with nothing asked for and the Daemon taken to be there.
func NewRefreshCycleDomain(proxy IWindowProxy, refreshInterval, retryInterval time.Duration) *RefreshCycleDomain {
	return &RefreshCycleDomain{proxy: proxy, refreshInterval: refreshInterval, retryInterval: retryInterval}
}

// IsAway reports whether the last refresh could not reach the Daemon.
func (r *RefreshCycleDomain) IsAway() bool { return r.isAway }

// Ask asks the Daemon for a snapshot, and for the messages of messagesOf unless that is empty. While a refresh is on its
// way the next one is queued instead.
func (r *RefreshCycleDomain) Ask(projectID, messagesOf string) tea.Cmd {
	if r.isRunning {
		r.isQueued = true
		return nil
	}
	r.isRunning = true
	return page.DaemonCmd(refreshTimeout, func(ctx context.Context) tea.Msg {
		overview, err := r.proxy.Overview(ctx)
		if err != nil {
			return refreshFailedMsg{err: err}
		}
		snapshot := overview.ToSnapshot(window.ProjectDetailsDto{})
		if projectID != "" {
			details, err := r.proxy.ProjectDetails(ctx, projectID)
			if err != nil {
				return refreshFailedMsg{err: err}
			}
			snapshot = overview.ToSnapshot(details)
		}
		if messagesOf == "" {
			return snapshotMsg{snapshot: snapshot}
		}
		messages, err := r.proxy.ListMessages(ctx, messagesOf)
		if err != nil {
			return refreshFailedMsg{err: err}
		}
		return snapshotMsg{snapshot: snapshot, messages: messages}
	})
}

// End takes note that the refresh on its way ended; an error other than an unreachable Daemon tells nothing about
// whether the Daemon is there.
func (r *RefreshCycleDomain) End(err error) {
	r.isRunning = false
	switch {
	case err == nil:
		r.isAway = false
	case errors.Is(err, ErrDaemonUnreachable):
		r.isAway = true
	}
}

// TakeQueued takes the refresh that waited out of the queue; false when none did.
func (r *RefreshCycleDomain) TakeQueued() bool {
	waited := r.isQueued
	r.isQueued = false
	return waited
}

// ScheduleTick makes sure that a tick comes; one that is pending already is enough.
func (r *RefreshCycleDomain) ScheduleTick() tea.Cmd {
	if r.isTickPending {
		return nil
	}
	r.isTickPending = true
	interval := r.refreshInterval
	if r.isAway {
		interval = r.retryInterval
	}
	return tea.Tick(interval, func(time.Time) tea.Msg { return tickMsg{} })
}

// EndTick takes note that the pending tick came.
func (r *RefreshCycleDomain) EndTick() { r.isTickPending = false }
