package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
)

func runMessagesCommand(args ...string) (int, string, string) {
	var stdout, stderr lockedBuffer
	code := runMessages(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRunMessages_UsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "no project", args: nil},
		{name: "two projects", args: []string{"shop", "blog"}},
		{name: "a bad flag", args: []string{"shop", "--nope"}},
		{name: "a limit that is not a number", args: []string{"shop", "--limit", "many"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := runMessagesCommand(tt.args...)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, "usage: cajex messages")
		})
	}
}

func TestRunMessages_WithoutADaemon(t *testing.T) {
	home := filepath.Join(shortHome(t), "nothing")

	code, _, stderr := runMessagesCommand("shop", "--home", home)

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "cajex messages: cannot reach the daemon at "+filepath.Join(home, "cajex.sock"))
}

func TestRunMessages_AgainstADaemon(t *testing.T) {
	home := startTestDaemon(t)
	openProject(t, home, "shop")

	t.Run("a project without messages says so", func(t *testing.T) {
		code, stdout, stderr := runMessagesCommand("shop", "--home", home, "--limit", "10")

		assert.Equal(t, 0, code, stderr)
		assert.Equal(t, "no messages\n", stdout)
	})
	t.Run("clearing the warning of a project without one is fine", func(t *testing.T) {
		code, stdout, stderr := runMessagesCommand("--clear-warning", "--home", home, "shop")

		assert.Equal(t, 0, code, stderr)
		assert.Equal(t, "warning cleared\n", stdout)
	})
	t.Run("clearing the warning of an unknown project is refused", func(t *testing.T) {
		code, stdout, stderr := runMessagesCommand("ghost", "--clear-warning", "--home", home)

		assert.Equal(t, 1, code)
		assert.Empty(t, stdout)
		assert.Equal(t, "cajex messages: project not found\n", stderr)
	})
	t.Run("an unknown project is refused", func(t *testing.T) {
		code, stdout, stderr := runMessagesCommand("ghost", "--home", home)

		assert.Equal(t, 1, code)
		assert.Empty(t, stdout)
		assert.Equal(t, "cajex messages: project not found\n", stderr)
	})
}

type fakeMessageClient struct {
	orchestratorv1connect.MessageServiceClient
	response *orchestratorv1.ListMessagesResponse
}

func (f fakeMessageClient) ListMessages(context.Context, *connect.Request[orchestratorv1.ListMessagesRequest]) (*connect.Response[orchestratorv1.ListMessagesResponse], error) {
	return connect.NewResponse(f.response), nil
}

func TestMessagesOutput_ShowsTheWarningThenEachMessageOldestFirst(t *testing.T) {
	sent := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	client := fakeMessageClient{response: &orchestratorv1.ListMessagesResponse{
		Warning: &orchestratorv1.RateLimitWarning{ProjectId: "p1", RefusedCount: 2, LastRefusedAtUnixMilli: sent.Add(time.Minute).UnixMilli(), LimitPerMinute: 3},
		Messages: []*orchestratorv1.ProjectMessage{
			{SenderAgentId: "r1", SenderName: "R1", RecipientAgentId: "h1", RecipientName: "H1", Kind: orchestratorv1.MessageKind_MESSAGE_KIND_MESSAGE, Body: "use JWT", SentAtUnixMilli: sent.UnixMilli()},
			{SenderAgentId: "h1", SenderName: "H1", RecipientAgentId: "r1", RecipientName: "R1", Kind: orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT, Body: "login done", SentAtUnixMilli: sent.Add(time.Second).UnixMilli()},
		},
	}}

	output, err := messagesOutput(context.Background(), client, "shop", 0, false)

	assert.NoError(t, err)
	assert.Equal(t, "! rate limit hit: 2 message(s) refused, last at 2026-12-09T10:01:00Z (limit 3/min)\n"+
		"--- 2026-12-09T10:00:00Z request from R1 (r1) to H1 (h1) ---\n  use JWT\n"+
		"--- 2026-12-09T10:00:01Z result report from H1 (h1) to R1 (r1) ---\n  login done\n", output)
}

func TestMessagesOutput_WarningWithoutMessages(t *testing.T) {
	client := fakeMessageClient{response: &orchestratorv1.ListMessagesResponse{
		Warning: &orchestratorv1.RateLimitWarning{RefusedCount: 1, LastRefusedAtUnixMilli: 0, LimitPerMinute: 1},
	}}

	output, err := messagesOutput(context.Background(), client, "shop", 0, false)

	assert.NoError(t, err)
	assert.Equal(t, "! rate limit hit: 1 message(s) refused, last at 1970-01-01T00:00:00Z (limit 1/min)\nno messages\n", output)
}

func TestMessagesOutput_ShowsAgentTextInert(t *testing.T) {
	client := fakeMessageClient{response: &orchestratorv1.ListMessagesResponse{
		Messages: []*orchestratorv1.ProjectMessage{{
			SenderAgentId: "r1", SenderName: "R1\x1b[2K\nforged line", RecipientAgentId: "h1", RecipientName: "H1\x1b]52;c;aGk=\x07",
			Kind: orchestratorv1.MessageKind_MESSAGE_KIND_MESSAGE, SentAtUnixMilli: 0,
			Body: "\x1b[2K\x1b[1A\x1b[2Khidden\r\x1b]52;c;aGVsbG8=\x07 done\nsecond line",
		}},
	}}

	output, err := messagesOutput(context.Background(), client, "shop", 0, false)

	assert.NoError(t, err)
	assert.NotContains(t, output, "\x1b")
	assert.NotContains(t, output, "\r")
	assert.Equal(t, "--- 1970-01-01T00:00:00Z request from R1 forged line (r1) to H1 (h1) ---\n  hidden done\n  second line\n", output)
}
