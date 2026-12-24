package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"time"

	"connectrpc.com/connect"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/daemonclient"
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
	chosenHome := flags.String("home", "", homeFlagUsage)
	limit := flags.Uint("limit", 0, "")
	clearWarning := flags.Bool("clear-warning", false, "")
	positionals, err := parseInterspersed(flags, args)
	if err != nil || len(positionals) != 1 {
		_, _ = io.WriteString(stderr, messagesUsage)
		return 2
	}

	session := newCommandSession("messages", unreachableDaemonVo{name: "the daemon"}, *chosenHome, stdout, stderr)
	client := orchestratorv1connect.NewMessageServiceClient(session.httpClient, daemonclient.BaseURL)
	ctx, project := context.Background(), positionals[0]
	if *clearWarning {
		if _, err := client.ClearRateLimitWarning(ctx, connect.NewRequest(&orchestratorv1.ClearRateLimitWarningRequest{Project: project})); err != nil {
			return session.reportFailure(err)
		}
		_, _ = fmt.Fprintln(stdout, "warning cleared")
		return 0
	}
	response, err := client.ListMessages(ctx, connect.NewRequest(&orchestratorv1.ListMessagesRequest{Project: project, Limit: uint32(*limit)}))
	if err != nil {
		return session.reportFailure(err)
	}
	_, _ = io.WriteString(stdout, messageListText(response.Msg))
	return 0
}

// messageListText shows the project's rate-limit warning, if any, then each message.
func messageListText(list *orchestratorv1.ListMessagesResponse) string {
	var sanitizer terminaltext.TerminalTextSanitizer
	text := ""
	if warning := list.GetWarning(); warning != nil {
		text += fmt.Sprintf("! rate limit hit: %d message(s) refused, last at %s (limit %d/min)\n", warning.GetRefusedCount(),
			time.UnixMilli(warning.GetLastRefusedAtUnixMilli()).UTC().Format(time.RFC3339), warning.GetLimitPerMinute())
	}
	if len(list.GetMessages()) == 0 {
		return text + "no messages\n"
	}
	for _, message := range list.GetMessages() {
		text += fmt.Sprintf("--- %s %s from %s (%s) to %s (%s) ---\n%s\n", time.UnixMilli(message.GetSentAtUnixMilli()).UTC().Format(time.RFC3339),
			messageKindName(message.GetKind()), sanitizer.SanitizeLine(message.GetSenderName()), sanitizer.SanitizeLine(message.GetSenderAgentId()),
			sanitizer.SanitizeLine(message.GetRecipientName()), sanitizer.SanitizeLine(message.GetRecipientAgentId()), messageBody(sanitizer.Sanitize(message.GetBody())))
	}
	return text
}
