package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"connectrpc.com/connect"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

const messagesUsage = `usage: cajex messages <project> [--limit <n>] [--home <dir>]
       cajex messages <project> --clear-warning [--home <dir>]

lists the messages and result reports agents of a project sent each other, oldest first,
or clears the project's rate-limit warning.
`

// runMessages lists a project's messages or clears its rate-limit warning and returns the exit code.
func runMessages(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex messages", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	chosenHome := flags.String("home", "", "")
	limit := flags.Uint("limit", 0, "")
	clearWarning := flags.Bool("clear-warning", false, "")
	positional := []string{}
	for remaining := args; ; {
		if err := flags.Parse(remaining); err != nil {
			_, _ = io.WriteString(stderr, messagesUsage)
			return 2
		}
		remaining = flags.Args()
		if len(remaining) == 0 {
			break
		}
		positional = append(positional, remaining[0])
		remaining = remaining[1:]
	}
	if len(positional) != 1 {
		_, _ = io.WriteString(stderr, messagesUsage)
		return 2
	}

	userHome, _ := userHomeFolder() // without one, the daemon refused to start, so the client reports it cannot reach it
	socketPath := daemon.NewHomeDomain(*chosenHome, os.Getenv("CAJEX_HOME"), userHome).SocketPath()
	client := orchestratorv1connect.NewMessageServiceClient(uds.NewHTTPClient(socketPath), "http://cajex")

	output, err := messagesOutput(context.Background(), client, positional[0], uint32(*limit), *clearWarning)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeUnavailable {
			_, _ = fmt.Fprintf(stderr, "cajex messages: cannot reach the daemon at %s\n", socketPath)
			return 1
		}
		var connectError *connect.Error
		if errors.As(err, &connectError) {
			err = errors.New(connectError.Message())
		}
		_, _ = fmt.Fprintf(stderr, "cajex messages: %v\n", err)
		return 1
	}
	_, _ = io.WriteString(stdout, output)
	return 0
}

func messagesOutput(ctx context.Context, client orchestratorv1connect.MessageServiceClient, project string, limit uint32, clearWarning bool) (string, error) {
	if clearWarning {
		if _, err := client.ClearRateLimitWarning(ctx, connect.NewRequest(&orchestratorv1.ClearRateLimitWarningRequest{Project: project})); err != nil {
			return "", err
		}
		return "warning cleared\n", nil
	}
	response, err := client.ListMessages(ctx, connect.NewRequest(&orchestratorv1.ListMessagesRequest{Project: project, Limit: limit}))
	if err != nil {
		return "", err
	}
	var sanitizer terminaltext.TerminalTextSanitizer
	text := ""
	if warning := response.Msg.GetWarning(); warning != nil {
		text += fmt.Sprintf("! rate limit hit: %d message(s) refused, last at %s (limit %d/min)\n", warning.GetRefusedCount(),
			time.UnixMilli(warning.GetLastRefusedAtUnixMilli()).UTC().Format(time.RFC3339), warning.GetLimitPerMinute())
	}
	if len(response.Msg.GetMessages()) == 0 {
		return text + "no messages\n", nil
	}
	for _, message := range response.Msg.GetMessages() {
		kind := "message"
		if message.GetKind() == orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT {
			kind = "result report"
		}
		text += fmt.Sprintf("--- %s %s from %s (%s) to %s (%s) ---\n%s\n", time.UnixMilli(message.GetSentAtUnixMilli()).UTC().Format(time.RFC3339),
			kind, sanitizer.SanitizeLine(message.GetSenderName()), sanitizer.SanitizeLine(message.GetSenderAgentId()),
			sanitizer.SanitizeLine(message.GetRecipientName()), sanitizer.SanitizeLine(message.GetRecipientAgentId()), sanitizer.Sanitize(message.GetBody()))
	}
	return text, nil
}
