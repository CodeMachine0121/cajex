package terminals

import (
	"context"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
)

func TestTerminalsPage_GivesUpOnADaemonThatDoesNotAnswer(t *testing.T) {
	main := ShellDto{ShellID: "sh-1", ProjectID: "p1", Name: "main", WorkingDirectory: "/alpha"}
	press := func(keys ...string) func(terminals *TerminalsPage) tea.Cmd {
		return func(terminals *TerminalsPage) tea.Cmd {
			for _, key := range keys[:len(keys)-1] {
				settle(terminals, terminals.HandleKey(tuitest.Key(key)))
			}
			return terminals.HandleKey(tuitest.Key(keys[len(keys)-1]))
		}
	}
	tests := []struct {
		name   string
		method string
		// arguments is how many the method takes.
		arguments int
		answer    []any
		ask       func(terminals *TerminalsPage) tea.Cmd
		expected  time.Duration
	}{
		{name: "Success: listing is given up after three seconds", method: "ListShells", arguments: 2, answer: []any{[]ShellDto{main}, nil, nil}, expected: 3 * time.Second,
			ask: func(terminals *TerminalsPage) tea.Cmd { return terminals.Update(page.SnapshotChangedMsg{}) }},
		{name: "Success: opening is given up after ten seconds", method: "OpenShell", arguments: 2, answer: []any{ShellDto{ShellID: "sh-2", ProjectID: "p1", Name: "main (2)"}, nil},
			expected: 10 * time.Second, ask: press("v")},
		{name: "Success: renaming is given up after five seconds", method: "RenameShell", arguments: 3, answer: []any{main, nil}, expected: 5 * time.Second, ask: press("n", "x", "enter")},
		{name: "Success: closing is given up after ten seconds", method: "CloseShell", arguments: 2, answer: []any{nil}, expected: 10 * time.Second, ask: press("ctrl+w")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			terminals, proxy := openPage(t, main)
			contexts := make(chan context.Context, 1)
			anything := make([]any, tt.arguments)
			for index := range anything {
				anything[index] = mock.Anything
			}
			call := proxy.On(tt.method, anything...).Run(func(args mock.Arguments) { contexts <- args.Get(0).(context.Context) }).Return(tt.answer...)
			proxy.ExpectedCalls = append([]*mock.Call{call}, proxy.ExpectedCalls[:len(proxy.ExpectedCalls)-1]...)

			earliest := time.Now().Add(tt.expected)
			tuitest.MessagesOf(tt.ask(terminals))
			latest := time.Now().Add(tt.expected)

			require.NotEmpty(t, contexts, "the Daemon was asked")
			deadline, isLimited := (<-contexts).Deadline()
			assert.True(t, isLimited)
			assert.WithinRange(t, deadline, earliest, latest)
		})
	}
}
