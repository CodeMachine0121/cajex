package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
)

func TestRun_RefusesACallItDoesNotUnderstand(t *testing.T) {
	tests := []struct {
		name     string
		args     string
		expected string
	}{
		{name: "project: no action", args: "project", expected: projectUsage},
		{name: "project: unknown action", args: "project x", expected: "cajex project: unknown action \"x\"\n\n" + projectUsage},
		{name: "project: an unknown action comes before a bad flag", args: "project x --bad", expected: "cajex project: unknown action \"x\"\n\n" + projectUsage},
		{name: "project: bad flag", args: "project list --bad", expected: projectUsage},
		{name: "project: help", args: "project list -h", expected: projectUsage},
		{name: "project: too few", args: "project open", expected: projectUsage},
		{name: "project: too many", args: "project list a", expected: projectUsage},
		{name: "project: a name only for add", args: "project list --name x", expected: projectUsage},
		{name: "project: an empty name is a name", args: "project list --name=", expected: projectUsage},
		{name: "project: resume nothing", args: "project resume", expected: "cajex project resume: exactly one project is required\n\n" + projectUsage},
		{name: "project: resume two with a name", args: "project resume a b --name x", expected: "cajex project resume: exactly one project is required\n\n" + projectUsage},
		{name: "project: resume one with a name", args: "project resume a --name x", expected: projectUsage},
		{name: "project: resume with a bad flag", args: "project resume --bad", expected: projectUsage},

		{name: "remote: no action", args: "remote", expected: remoteUsage},
		{name: "remote: unknown action", args: "remote x", expected: "cajex remote: unknown action \"x\"\n\n" + remoteUsage},
		{name: "remote: unknown action with arguments", args: "remote x a b --all --ttl 3", expected: "cajex remote: unknown action \"x\"\n\n" + remoteUsage},
		{name: "remote: an unknown action comes before a bad flag", args: "remote x --bad", expected: "cajex remote: unknown action \"x\"\n\n" + remoteUsage},
		{name: "remote: bad number", args: "remote pair --ttl=-1", expected: remoteUsage},
		{name: "remote: too many", args: "remote status a", expected: remoteUsage},
		{name: "remote: revoke nothing", args: "remote revoke", expected: remoteUsage},
		{name: "remote: revoke two", args: "remote revoke a b", expected: remoteUsage},
		{name: "remote: revoke one and all", args: "remote revoke a --all", expected: remoteUsage},

		{name: "board: no action", args: "board", expected: boardUsage},
		{name: "board: unknown action", args: "board x --bad", expected: "cajex board: unknown action \"x\"\n\n" + boardUsage},
		{name: "board: bad flag", args: "board list --bad", expected: boardUsage},
		{name: "board: too few", args: "board open", expected: boardUsage},
		{name: "board: too many", args: "board list a", expected: boardUsage},

		{name: "worktree: no action", args: "worktree", expected: worktreeUsage},
		{name: "worktree: unknown action", args: "worktree x --bad", expected: "cajex worktree: unknown action \"x\"\n\n" + worktreeUsage},
		{name: "worktree: bad flag", args: "worktree list /r --force", expected: worktreeUsage},
		{name: "worktree: too few", args: "worktree create /r", expected: worktreeUsage},
		{name: "worktree: too many", args: "worktree diff a b", expected: worktreeUsage},
		{name: "worktree: changes with an unknown range", args: "worktree changes p w --range x", expected: worktreeUsage},
		{name: "worktree: changes with large but no file", args: "worktree changes p w --show-large", expected: worktreeUsage},
		{name: "worktree: changes with bad lines", args: "worktree changes p w --file f --lines 1", expected: worktreeUsage},
		{name: "worktree: viewed without a path", args: "worktree viewed p w", expected: worktreeUsage},

		{name: "orchestrator: no action", args: "orchestrator", expected: orchestratorUsage},
		{name: "orchestrator: unknown action", args: "orchestrator x --bad", expected: "cajex orchestrator: unknown action \"x\"\n\n" + orchestratorUsage},
		{name: "orchestrator: bad flag", args: "orchestrator list --fresh", expected: orchestratorUsage},
		{name: "orchestrator: too few", args: "orchestrator send a", expected: orchestratorUsage},
		{name: "orchestrator: too many", args: "orchestrator list a", expected: orchestratorUsage},

		{name: "agent: no action", args: "agent", expected: agentUsage},
		{name: "agent: unknown action", args: "agent x --bad", expected: "cajex agent: unknown action \"x\"\n\n" + agentUsage},
		{name: "agent: start without its flags", args: "agent start --project p", expected: "cajex agent start: --project, --directory and --board are required\n"},
		{name: "agent: stop two", args: "agent stop a b", expected: "cajex agent stop: exactly one agent id is required\n\n" + agentUsage},
		{name: "agent: logs of nothing", args: "agent logs", expected: "cajex agent logs: exactly one agent id is required\n\n" + agentUsage},

		{name: "daemon: no action", args: "daemon", expected: daemonUsage},
		{name: "daemon: unknown action", args: "daemon x --bad", expected: "cajex daemon: unknown action \"x\"\n\n" + daemonUsage},
		{name: "daemon: a flag is no action", args: "daemon --home /h", expected: "cajex daemon: unknown action \"--home\"\n\n" + daemonUsage},

		{name: "messages: no project", args: "messages", expected: messagesUsage},
		{name: "messages: bad flag", args: "messages p --bad", expected: messagesUsage},
		{name: "freeze: one and all", args: "freeze --project p --all", expected: freezeUsage},
		{name: "thaw: an argument", args: "thaw --all a", expected: freezeUsage},
		{name: "attach: two", args: "attach a b", expected: attachUsage},
		{name: "inbox: an argument", args: "inbox a", expected: inboxUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A usage error comes before the Agent Token is looked for.
			t.Setenv("CAJEX_AGENT_TOKEN", "")
			var stdout, stderr bytes.Buffer

			code := run(strings.Fields(tt.args), &stdout, &stderr)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout.String())
			assert.Equal(t, tt.expected, stderr.String())
		})
	}
}

func TestRun_SaysThatTheDaemonCannotBeReached(t *testing.T) {
	// breakOff ends the connection while the Daemon is answering.
	type connectionKey struct{}
	breakOff := func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", r.Header.Get("Content-Type"))
		_, _ = w.Write([]byte{0, 0})
		_ = http.NewResponseController(w).Flush()
		_ = r.Context().Value(connectionKey{}).(net.Conn).Close()
	}
	withConnection := func(ctx context.Context, connection net.Conn) context.Context {
		return context.WithValue(ctx, connectionKey{}, connection)
	}
	tests := []struct {
		args    string
		command string
	}{
		{args: "project list", command: "project"},
		{args: "project resume p", command: "project"},
		{args: "remote status", command: "remote"},
		{args: "remote revoke --all", command: "remote"},
		{args: "worktree list /r", command: "worktree"},
		{args: "worktree changes p w", command: "worktree"},
		{args: "worktree viewed p w f", command: "worktree"},
		{args: "worktree viewed p w f --unmark", command: "worktree"},
		{args: "orchestrator list", command: "orchestrator"},
		{args: "inbox", command: "inbox"},
		{args: "board list", command: "board"},
		{args: "agent list", command: "agent"},
		{args: "agent logs a", command: "agent"},
		{args: "messages p", command: "messages"},
		{args: "messages p --clear-warning", command: "messages"},
		{args: "freeze --all", command: "freeze"},
		{args: "thaw --all", command: "thaw"},
	}
	for _, tt := range tests {
		for _, answers := range []bool{false, true} {
			name := tt.args + ", nobody answers"
			if answers {
				name = tt.args + ", the answer breaks off"
			}
			t.Run(name, func(t *testing.T) {
				home := shortHome(t)
				socketPath := filepath.Join(home, "cajex.sock")
				if answers {
					listener, err := net.Listen("unix", socketPath)
					require.NoError(t, err)
					ctx, stopServing := context.WithCancel(context.Background())
					t.Cleanup(stopServing)
					go func() { _ = uds.Serve(ctx, listener, http.HandlerFunc(breakOff), withConnection) }()
				}
				t.Setenv("CAJEX_AGENT_TOKEN", "tok")
				t.Setenv("CAJEX_HOME", home)
				var stdout, stderr bytes.Buffer

				code := run(strings.Fields(tt.args), &stdout, &stderr)

				assert.Equal(t, 1, code)
				assert.Empty(t, stdout.String())
				assert.Equal(t, "cajex "+tt.command+": cannot reach the cajex daemon at "+socketPath+"\n", stderr.String())
			})
		}
	}
}

func TestRunOrchestrator_WithoutAnAgentToken(t *testing.T) {
	t.Setenv("CAJEX_AGENT_TOKEN", "")
	var stdout, stderr bytes.Buffer

	code := runOrchestrator([]string{"list"}, &stdout, &stderr)

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout.String())
	assert.Equal(t, "cajex orchestrator: CAJEX_AGENT_TOKEN is not set\n", stderr.String())
}
