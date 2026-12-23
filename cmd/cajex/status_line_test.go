package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
)

const rateLimitsInput = `{"model":{"id":"x"},"rate_limits":{"five_hour":{"used_percentage":40,"resets_at":1760000000},"seven_day":{"used_percentage":78}}}`

// standInAllowanceServer records the Allowance reports it gets.
type standInAllowanceServer struct {
	orchestratorv1connect.UnimplementedOrchestratorServiceHandler
	mutex  sync.Mutex
	tokens []string
	told   []string
	err    error
}

func (s *standInAllowanceServer) ReportAllowance(_ context.Context, request *connect.Request[orchestratorv1.ReportAllowanceRequest]) (*connect.Response[orchestratorv1.ReportAllowanceResponse], error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.tokens = append(s.tokens, request.Header().Get("Authorization"))
	limits := []string{request.Msg.GetHookProtocol()}
	for _, limit := range request.Msg.GetLimits() {
		reset := "never"
		if limit.GetResetsAtUnixMilli() != 0 {
			reset = time.UnixMilli(limit.GetResetsAtUnixMilli()).UTC().Format(time.RFC3339)
		}
		limits = append(limits, strings.Join([]string{limit.GetName(), time.Duration(limit.GetPercentLeft()).String(), reset}, "|"))
	}
	s.told = append(s.told, strings.Join(limits, "; "))
	if s.err != nil {
		return nil, s.err
	}
	return connect.NewResponse(&orchestratorv1.ReportAllowanceResponse{}), nil
}

func (s *standInAllowanceServer) reports() []string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return append([]string{}, s.told...)
}

func TestRunAgent_StatusLine(t *testing.T) {
	const report = "claude-code; Five hour limit|60ns|2025-10-09T08:53:20Z; Weekly limit|22ns|never"
	tests := []struct {
		name            string
		command         string
		input           string
		token           string
		refusal         error
		expectedCode    int
		expectedOutput  string
		expectedErrors  string
		expectedReports []string
	}{
		{name: "the Developer's line is printed unchanged, from the same input", command: `printf '\033[1mmine\033[0m '; cat`, input: rateLimitsInput, token: "tok",
			expectedOutput: "\x1b[1mmine\x1b[0m " + rateLimitsInput, expectedReports: []string{report}},
		{name: "without a Developer's line nothing is printed", input: rateLimitsInput, token: "tok", expectedReports: []string{report}},
		{name: "its exit code and complaint are passed on", command: "echo oops >&2; exit 3", input: rateLimitsInput, token: "tok",
			expectedCode: 3, expectedErrors: "oops\n", expectedReports: []string{report}},
		{name: "a line ended by a signal", command: "kill -9 $$", input: "{}", token: "tok", expectedCode: 1},
		{name: "a refused report is silent", input: rateLimitsInput, token: "tok", refusal: connect.NewError(connect.CodePermissionDenied, nil), expectedReports: []string{report}},
		{name: "no limits told, no report", command: "echo hi", input: `{"model":{}}`, token: "tok", expectedOutput: "hi\n"},
		{name: "input that is not understood", command: "echo hi", input: "nonsense", token: "tok", expectedOutput: "hi\n"},
		{name: "outside an agent nothing is reported", command: "echo hi", input: rateLimitsInput, expectedOutput: "hi\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := &standInAllowanceServer{err: tt.refusal}
			home, files := startStandInSessionDaemon(t, server), t.TempDir()
			t.Setenv("CAJEX_AGENT_TOKEN", tt.token)
			if tt.command != "" {
				require.NoError(t, os.WriteFile(filepath.Join(files, "status-line-command"), []byte(tt.command), 0o600))
			}

			var stdout, stderr bytes.Buffer
			code := runAgent([]string{"status-line", "--hook", "claude-code", "--files", files, "--home", home}, strings.NewReader(tt.input), &stdout, &stderr)

			assert.Equal(t, tt.expectedCode, code)
			assert.Equal(t, tt.expectedOutput, stdout.String())
			assert.Equal(t, tt.expectedErrors, stderr.String())
			assert.ElementsMatch(t, tt.expectedReports, server.reports())
			for _, token := range server.tokens {
				assert.Equal(t, "Bearer tok", token)
			}
		})
	}

	t.Run("reported again only when the last report is ten seconds old", func(t *testing.T) {
		server := &standInAllowanceServer{}
		home, files := startStandInSessionDaemon(t, server), t.TempDir()
		t.Setenv("CAJEX_AGENT_TOKEN", "tok")
		draw := func() {
			assert.Equal(t, 0, runAgent([]string{"status-line", "--hook", "claude-code", "--files", files, "--home", home}, strings.NewReader(rateLimitsInput), &bytes.Buffer{}, &bytes.Buffer{}))
		}

		draw()
		draw()
		assert.Len(t, server.reports(), 1)

		old := time.Now().Add(-11 * time.Second)
		require.NoError(t, os.Chtimes(filepath.Join(files, "allowance-reported"), old, old))
		draw()
		draw()
		assert.Len(t, server.reports(), 2)
	})

	t.Run("a line that is no longer wanted ends with everything it started", func(t *testing.T) {
		t.Setenv("CAJEX_AGENT_TOKEN", "")
		files := t.TempDir()
		started := filepath.Join(files, "started")
		require.NoError(t, os.WriteFile(filepath.Join(files, "status-line-command"), []byte(`sleep 300 & echo $! > "`+started+`.new"; mv "`+started+`.new" "`+started+`"; wait`), 0o600))
		drawn := make(chan int, 1)
		go func() {
			drawn <- runAgent([]string{"status-line", "--hook", "claude-code", "--files", files}, strings.NewReader("{}"), &bytes.Buffer{}, &bytes.Buffer{})
		}()
		require.Eventually(t, func() bool { _, err := os.Stat(started); return err == nil }, 10*time.Second, 5*time.Millisecond)
		written, err := os.ReadFile(started)
		require.NoError(t, err)
		helper, err := strconv.Atoi(strings.TrimSpace(string(written)))
		require.NoError(t, err)

		require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))

		assert.Equal(t, 1, <-drawn)
		assert.Eventually(t, func() bool { return errors.Is(syscall.Kill(helper, 0), syscall.ESRCH) }, 10*time.Second, 5*time.Millisecond)
	})

	t.Run("an unreachable daemon is silent", func(t *testing.T) {
		t.Setenv("CAJEX_AGENT_TOKEN", "tok")
		var stdout, stderr bytes.Buffer

		code := runAgent([]string{"status-line", "--hook", "claude-code", "--home", shortHome(t)}, strings.NewReader(rateLimitsInput), &stdout, &stderr)

		assert.Equal(t, 0, code)
		assert.Empty(t, stdout.String()+stderr.String())
	})

	for _, args := range [][]string{{}, {"--hook", "codex"}, {"--hook", "claude-code", "extra"}, {"--unknown"}} {
		t.Run("a wrong call: "+strings.Join(args, " "), func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := runAgent(append([]string{"status-line"}, args...), strings.NewReader(""), &stdout, &stderr)

			assert.Equal(t, 2, code)
			assert.Equal(t, statusLineUsage, stderr.String())
		})
	}
}
