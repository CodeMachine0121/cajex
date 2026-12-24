package page

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
)

// DaemonCmd asks the Daemon something off the update loop; the question is given up after the timeout.
func DaemonCmd(timeout time.Duration, ask func(ctx context.Context) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		return ask(ctx)
	}
}

// ChangeCmd makes one change at the Daemon that answers with its own message; a refusal or failure becomes
// ActionFailedMsg.
func ChangeCmd(timeout time.Duration, change func(ctx context.Context) (tea.Msg, error)) tea.Cmd {
	return DaemonCmd(timeout, func(ctx context.Context) tea.Msg {
		done, err := change(ctx)
		if err != nil {
			return ActionFailedMsg{Err: err}
		}
		return done
	})
}

// ActionCmd makes one change at the Daemon and says it was done; a refusal or failure becomes ActionFailedMsg.
func ActionCmd(timeout time.Duration, done string, change func(ctx context.Context) error) tea.Cmd {
	return ChangeCmd(timeout, func(ctx context.Context) (tea.Msg, error) {
		return ActionDoneMsg{Text: done}, change(ctx)
	})
}
