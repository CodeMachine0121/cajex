package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
)

type recordedSessionCall struct {
	token        string
	sessionID    string
	sequence     int64
	oldSequence  int64
	hookProtocol string
}

type standInSessionServer struct {
	orchestratorv1connect.UnimplementedOrchestratorServiceHandler
	mutex  sync.Mutex
	calls  []recordedSessionCall
	err    error
	errSeq []error
	block  <-chan struct{}
}

func (s *standInSessionServer) ReportProgramSession(ctx context.Context, req *connect.Request[orchestratorv1.ReportProgramSessionRequest]) (*connect.Response[orchestratorv1.ReportProgramSessionResponse], error) {
	if s.block != nil {
		select {
		case <-s.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	s.mutex.Lock()
	attempt := len(s.calls)
	s.calls = append(s.calls, recordedSessionCall{
		token:        req.Header().Get("Authorization"),
		sessionID:    req.Msg.GetProgramSessionId(),
		sequence:     req.Msg.GetSequence(),
		oldSequence:  req.Msg.GetSeq(),
		hookProtocol: req.Msg.GetHookProtocol(),
	})
	err := s.err
	if attempt < len(s.errSeq) {
		err = s.errSeq[attempt]
	}
	s.mutex.Unlock()
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&orchestratorv1.ReportProgramSessionResponse{Recorded: true}), nil
}

func (s *standInSessionServer) recorded() []recordedSessionCall {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return append([]recordedSessionCall{}, s.calls...)
}

// startStandInSessionDaemon serves a stand-in of the orchestrator service on a new home's socket and returns the home.
func startStandInSessionDaemon(t *testing.T, server orchestratorv1connect.OrchestratorServiceHandler) string {
	t.Helper()
	home := shortHome(t)
	listener, err := uds.Listen(filepath.Join(home, "cajex.sock"), filepath.Join(home, "cajex.lock"))
	require.NoError(t, err)
	mux := http.NewServeMux()
	path, handler := orchestratorv1connect.NewOrchestratorServiceHandler(server)
	mux.Handle(path, handler)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- uds.Serve(ctx, listener.NetListener(), mux, func(c context.Context, _ net.Conn) context.Context { return c })
	}()
	t.Cleanup(func() {
		cancel()
		assert.NoError(t, <-done)
		_ = listener.Close()
	})
	return home
}

func TestRunAgent_ReportSession_Protocols(t *testing.T) {
	tests := []struct {
		name           string
		protocol       string
		input          string
		codexThreadID  string
		expectedID     string
		expectedStdout string
	}{
		{
			name:       "Claude Code SessionStart reports session_id and prints nothing",
			protocol:   "claude-code",
			input:      `{"hook_event_name":"SessionStart","source":"clear","session_id":"0f8fad5b-d9cb-469f-a165-70867728950e"}`,
			expectedID: "0f8fad5b-d9cb-469f-a165-70867728950e",
		},
		{
			name:     "Claude Code sub-agent payload with agent_id is ignored",
			protocol: "claude-code",
			input:    `{"hook_event_name":"SessionStart","session_id":"sub-session","agent_id":"sub-1"}`,
		},
		{
			name:       "Codex SessionStart reports session_id when CODEX_THREAD_ID is unset",
			protocol:   "codex",
			input:      `{"hook_event_name":"SessionStart","session_id":"codex-sess-1"}`,
			expectedID: "codex-sess-1",
		},
		{
			name:          "Codex SessionStart reports session_id when CODEX_THREAD_ID matches",
			protocol:      "codex",
			input:         `{"hook_event_name":"SessionStart","session_id":"codex-sess-1"}`,
			codexThreadID: "codex-sess-1",
			expectedID:    "codex-sess-1",
		},
		{
			name:          "Codex nested session with differing CODEX_THREAD_ID is ignored",
			protocol:      "codex",
			input:         `{"hook_event_name":"SessionStart","session_id":"inner-sess"}`,
			codexThreadID: "outer-thread",
		},
		{
			name:           "Antigravity SessionStart reports conversationId and prints empty JSON object",
			protocol:       "antigravity",
			input:          `{"hookEventName":"SessionStart","conversationId":"conv-ag-1"}`,
			expectedID:     "conv-ag-1",
			expectedStdout: "{}\n",
		},
		{
			name:           "Antigravity PreInvocation invocation 0 reports conversationId and prints empty JSON object",
			protocol:       "antigravity",
			input:          `{"hookEventName":"PreInvocation","invocationNum":0,"conversationId":"conv-ag-2"}`,
			expectedID:     "conv-ag-2",
			expectedStdout: "{}\n",
		},
		{
			name:           "Antigravity PreInvocation invocation > 0 is skipped and prints empty JSON object",
			protocol:       "antigravity",
			input:          `{"hookEventName":"PreInvocation","invocationNum":2,"conversationId":"conv-ag-2"}`,
			expectedStdout: "{}\n",
		},
		{
			name:       "OpenCode reports sessionID and prints nothing",
			protocol:   "opencode",
			input:      `{"sessionID":"ses_01JABCDEFGHJKMNPQRSTVWXYZ0"}`,
			expectedID: "ses_01JABCDEFGHJKMNPQRSTVWXYZ0",
		},
		{
			name:       "Junie SessionStart reports session_id and prints nothing",
			protocol:   "junie",
			input:      `{"hook_event_name":"SessionStart","session_id":"session-261213-203444-nthi","cwd":"/home/.junie","project_path":"/work/shop","source":"resume"}`,
			expectedID: "session-261213-203444-nthi",
		},
		{
			name:     "Junie without a session id reports nothing",
			protocol: "junie",
			input:    `{"hook_event_name":"SessionStart","source":"startup"}`,
		},
		{
			name:     "Empty session id reports nothing",
			protocol: "claude-code",
			input:    `{"hook_event_name":"SessionStart"}`,
		},
		{
			name:     "Empty stdin reports nothing cleanly",
			protocol: "codex",
			input:    "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := &standInSessionServer{}
			home := startStandInSessionDaemon(t, server)
			t.Setenv("CAJEX_AGENT_TOKEN", "tok-123")
			t.Setenv("CODEX_THREAD_ID", tt.codexThreadID)

			var stdout, stderr bytes.Buffer
			code := runAgent([]string{"report-session", "--hook", tt.protocol, "--home", home}, strings.NewReader(tt.input), &stdout, &stderr)

			assert.Equal(t, 0, code)
			assert.Equal(t, tt.expectedStdout, stdout.String())
			assert.Empty(t, stderr.String())
			calls := server.recorded()
			if tt.expectedID == "" {
				assert.Empty(t, calls)
				return
			}
			require.Len(t, calls, 1)
			assert.Equal(t, "Bearer tok-123", calls[0].token)
			assert.Equal(t, tt.expectedID, calls[0].sessionID)
			assert.Equal(t, tt.protocol, calls[0].hookProtocol)
			assert.Positive(t, calls[0].sequence)
			assert.Equal(t, calls[0].sequence, calls[0].oldSequence, "an older Daemon reads the old name")
		})
	}
}

func TestRunAgent_TheProtocolIsNamedByTheNewAndTheOldFlag(t *testing.T) {
	for _, tt := range []struct {
		args    string
		refused bool
	}{
		{args: "--hook-protocol claude-code"},
		{args: "--hook claude-code"},
		{args: "--hook-protocol aider --hook claude-code"},
		{args: "--hook aider --hook-protocol claude-code"},
		{args: "--hook claude-code --hook-protocol aider", refused: true},
		{args: "--hook-protocol claude-code --hook aider", refused: true},
	} {
		t.Run(tt.args, func(t *testing.T) {
			sessions, allowances := &standInSessionServer{}, &standInAllowanceServer{}
			t.Setenv("CAJEX_AGENT_TOKEN", "tok")
			t.Setenv("CODEX_THREAD_ID", "")
			arguments := strings.Fields(tt.args)
			var stdout, stderr bytes.Buffer

			reported := runAgent(append([]string{"report-session", "--home", startStandInSessionDaemon(t, sessions)}, arguments...), strings.NewReader(`{"session_id":"s1"}`), &stdout, &stderr)
			drawn := runAgent(append([]string{"status-line", "--home", startStandInSessionDaemon(t, allowances)}, arguments...), strings.NewReader(rateLimitsInput), &stdout, &stderr)

			if tt.refused {
				assert.Equal(t, []int{2, 2}, []int{reported, drawn})
				assert.Equal(t, reportSessionUsage+statusLineUsage, stderr.String())
				return
			}
			assert.Equal(t, []int{0, 0}, []int{reported, drawn}, stderr.String())
			require.Len(t, sessions.recorded(), 1)
			assert.Equal(t, "claude-code", sessions.recorded()[0].hookProtocol)
			assert.Len(t, allowances.reports(), 1)
		})
	}
}

func TestRunAgent_ReportSession_UsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "missing --hook-protocol", args: []string{"report-session"}},
		{name: "unknown protocol by the new flag", args: []string{"report-session", "--hook-protocol", "aider"}},
		{name: "unknown protocol", args: []string{"report-session", "--hook", "aider"}},
		{name: "unknown protocol with =", args: []string{"report-session", "--hook=aider"}},
		{name: "extra positional argument", args: []string{"report-session", "--hook", "codex", "extra"}},
		{name: "bad flag", args: []string{"report-session", "--nope"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := runAgent(tt.args, strings.NewReader(`{"session_id":"s1"}`), &stdout, &stderr)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout.String())
			assert.Contains(t, stderr.String(), "usage: cajex agent report-session")
		})
	}
}

func TestRunAgent_ReportSession_FailuresNeverDisturbAgent(t *testing.T) {
	t.Run("missing token exits 0; Antigravity prints {} and others print nothing", func(t *testing.T) {
		t.Setenv("CAJEX_AGENT_TOKEN", "")
		home := filepath.Join(shortHome(t), "nothing")

		for _, protocol := range []string{"claude-code", "codex", "opencode", "junie", "antigravity"} {
			var stdout, stderr bytes.Buffer
			code := runAgent([]string{"report-session", "--hook", protocol, "--home", home}, strings.NewReader(`{"session_id":"s1","conversationId":"c1","sessionID":"o1"}`), &stdout, &stderr)

			assert.Equal(t, 0, code, protocol)
			assert.Contains(t, stderr.String(), "CAJEX_AGENT_TOKEN is not set")
			if protocol == "antigravity" {
				assert.Equal(t, "{}\n", stdout.String())
			} else {
				assert.Empty(t, stdout.String())
			}
		}
	})

	t.Run("unreachable daemon exits 0; Antigravity prints {} and others print nothing", func(t *testing.T) {
		t.Setenv("CAJEX_AGENT_TOKEN", "tok-1")
		home := filepath.Join(shortHome(t), "nothing")

		for _, protocol := range []string{"claude-code", "codex", "opencode", "junie", "antigravity"} {
			var stdout, stderr bytes.Buffer
			code := runAgent([]string{"report-session", "--hook", protocol, "--home", home}, strings.NewReader(`{"session_id":"s1","conversationId":"c1","sessionID":"o1"}`), &stdout, &stderr)

			assert.Equal(t, 0, code, protocol)
			assert.Contains(t, stderr.String(), "cannot reach the cajex daemon")
			if protocol == "antigravity" {
				assert.Equal(t, "{}\n", stdout.String())
			} else {
				assert.Empty(t, stdout.String())
			}
		}
	})

	t.Run("invalid JSON on stdin exits 0 with stderr note and Antigravity still prints {}", func(t *testing.T) {
		t.Setenv("CAJEX_AGENT_TOKEN", "tok-1")
		home := filepath.Join(shortHome(t), "nothing")

		var stdout, stderr bytes.Buffer
		code := runAgent([]string{"report-session", "--hook", "antigravity", "--home", home}, strings.NewReader("not json"), &stdout, &stderr)

		assert.Equal(t, 0, code)
		assert.Equal(t, "{}\n", stdout.String())
		assert.Contains(t, stderr.String(), "cannot read hook input")
	})

	t.Run("server refusal exits 0 with stderr note", func(t *testing.T) {
		server := &standInSessionServer{err: connect.NewError(connect.CodeInvalidArgument, assert.AnError)}
		home := startStandInSessionDaemon(t, server)
		t.Setenv("CAJEX_AGENT_TOKEN", "tok-1")

		var stdout, stderr bytes.Buffer
		code := runAgent([]string{"report-session", "--hook", "claude-code", "--home", home}, strings.NewReader(`{"session_id":"--bad"}`), &stdout, &stderr)

		assert.Equal(t, 0, code)
		assert.Empty(t, stdout.String())
		assert.Contains(t, stderr.String(), "cajex agent report-session:")
	})

	t.Run("unresponsive daemon finishes within 2 seconds and exits 0", func(t *testing.T) {
		unblock := make(chan struct{})
		defer close(unblock)
		server := &standInSessionServer{block: unblock}
		home := startStandInSessionDaemon(t, server)
		t.Setenv("CAJEX_AGENT_TOKEN", "tok-1")

		start := time.Now()
		var stdout, stderr bytes.Buffer
		code := runAgent([]string{"report-session", "--hook", "antigravity", "--home", home}, strings.NewReader(`{"conversationId":"conv-slow"}`), &stdout, &stderr)
		elapsed := time.Since(start)

		assert.Equal(t, 0, code)
		assert.Equal(t, "{}\n", stdout.String())
		assert.NotEmpty(t, stderr.String())
		assert.Less(t, elapsed, 2*time.Second+500*time.Millisecond)
	})

	t.Run("retries Unauthenticated, NotFound and FailedPrecondition until accepted with the same sequence", func(t *testing.T) {
		origInterval, origWindow := reportSessionRetryInterval, reportSessionRetryWindow
		reportSessionRetryInterval = 10 * time.Millisecond
		reportSessionRetryWindow = time.Second
		t.Cleanup(func() {
			reportSessionRetryInterval, reportSessionRetryWindow = origInterval, origWindow
		})

		server := &standInSessionServer{errSeq: []error{
			connect.NewError(connect.CodeUnauthenticated, assert.AnError),
			connect.NewError(connect.CodeNotFound, assert.AnError),
			connect.NewError(connect.CodeFailedPrecondition, assert.AnError),
			nil,
		}}
		home := startStandInSessionDaemon(t, server)
		t.Setenv("CAJEX_AGENT_TOKEN", "tok-1")

		var stdout, stderr bytes.Buffer
		code := runAgent([]string{"report-session", "--hook", "codex", "--home", home}, strings.NewReader(`{"session_id":"codex-first"}`), &stdout, &stderr)

		assert.Equal(t, 0, code)
		assert.Empty(t, stdout.String())
		assert.Empty(t, stderr.String())
		calls := server.recorded()
		require.Len(t, calls, 4)
		for _, call := range calls {
			assert.Equal(t, "codex-first", call.sessionID)
			assert.Equal(t, "codex", call.hookProtocol)
			assert.Equal(t, calls[0].sequence, call.sequence, "retries keep the sequence of the first try")
		}
	})

	t.Run("gives up with exit 0 after retry window expires and never retries non-transient refusals", func(t *testing.T) {
		origInterval, origWindow := reportSessionRetryInterval, reportSessionRetryWindow
		reportSessionRetryInterval = 15 * time.Millisecond
		reportSessionRetryWindow = 60 * time.Millisecond
		t.Cleanup(func() {
			reportSessionRetryInterval, reportSessionRetryWindow = origInterval, origWindow
		})

		// Exhausted retries on FailedPrecondition
		retryServer := &standInSessionServer{err: connect.NewError(connect.CodeFailedPrecondition, assert.AnError)}
		retryHome := startStandInSessionDaemon(t, retryServer)
		t.Setenv("CAJEX_AGENT_TOKEN", "tok-1")

		var stdout, stderr bytes.Buffer
		code := runAgent([]string{"report-session", "--hook", "antigravity", "--home", retryHome}, strings.NewReader(`{"conversationId":"conv-late"}`), &stdout, &stderr)

		assert.Equal(t, 0, code)
		assert.Equal(t, "{}\n", stdout.String())
		assert.GreaterOrEqual(t, len(retryServer.recorded()), 2)

		// PermissionDenied is never retried
		deniedServer := &standInSessionServer{err: connect.NewError(connect.CodePermissionDenied, assert.AnError)}
		deniedHome := startStandInSessionDaemon(t, deniedServer)
		stdout.Reset()
		stderr.Reset()
		code = runAgent([]string{"report-session", "--hook", "antigravity", "--home", deniedHome}, strings.NewReader(`{"conversationId":"conv-nested"}`), &stdout, &stderr)

		assert.Equal(t, 0, code)
		assert.Equal(t, "{}\n", stdout.String())
		assert.Len(t, deniedServer.recorded(), 1)
	})
}
