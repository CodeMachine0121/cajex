package page

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

func TestDaemonCommands(t *testing.T) {
	refused := errors.New("refused")
	tests := []struct {
		name     string
		command  tea.Cmd
		expected tea.Msg
	}{
		{name: "Success: a question gives its own message", expected: StatusMsg{Text: "answered"},
			command: DaemonCmd(time.Minute, func(context.Context) tea.Msg { return StatusMsg{Text: "answered"} })},
		{name: "Success: a change gives its own message", expected: PageSwitchMsg{Page: 2},
			command: ChangeCmd(time.Minute, func(context.Context) (tea.Msg, error) { return PageSwitchMsg{Page: 2}, nil })},
		{name: "Fail: a refused change says why", expected: ActionFailedMsg{Err: refused},
			command: ChangeCmd(time.Minute, func(context.Context) (tea.Msg, error) { return PageSwitchMsg{Page: 2}, refused })},
		{name: "Success: an action says that it was done", expected: ActionDoneMsg{Text: "froze alpha"},
			command: ActionCmd(time.Minute, "froze alpha", func(context.Context) error { return nil })},
		{name: "Fail: a refused action says why", expected: ActionFailedMsg{Err: refused},
			command: ActionCmd(time.Minute, "froze alpha", func(context.Context) error { return refused })},
		{name: "Fail: a Daemon that does not answer is given up", expected: ActionFailedMsg{Err: context.DeadlineExceeded},
			command: ActionCmd(time.Millisecond, "froze alpha", func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			})},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.command())
		})
	}
}
