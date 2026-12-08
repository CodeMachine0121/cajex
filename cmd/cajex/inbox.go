package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

const inboxUsage = "usage: cajex inbox [--home <folder>] [--hook]\n"

// hookInput is the part of Claude Code's hook input the inbox command reads.
type hookInput struct {
	EventName string `json:"hook_event_name"`
}

// stopDecision tells Claude Code not to stop yet.
type stopDecision struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

// reminderText is what an agent reads about its unread messages.
func reminderText(messages []*orchestratorv1.InboxMessage) string {
	text := strings.Builder{}
	_, _ = fmt.Fprintf(&text, "[cajex] %d unread message(s)\n", len(messages))
	for _, message := range messages {
		kind := "message"
		if message.GetKind() == orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT {
			kind = "result report"
		}
		_, _ = fmt.Fprintf(&text, "--- %s from %s (%s) at %s ---\n%s\n", kind, message.GetSenderName(), message.GetSenderAgentId(),
			time.UnixMilli(message.GetSentAtUnixMilli()).UTC().Format(time.RFC3339), message.GetBody())
	}
	return strings.TrimRight(text.String(), "\n")
}

// runInbox shows the calling agent's unread messages and returns the exit code. With --hook it speaks Claude Code's
// hook protocol and never fails the agent: every problem goes to stderr and the exit code stays 0.
func runInbox(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex inbox", flag.ContinueOnError)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	hook := flags.Bool("hook", false, "speak Claude Code's hook protocol")
	positionals, err := parseInterspersed(flags, args)
	if err != nil || len(positionals) != 0 {
		_, _ = io.WriteString(stderr, inboxUsage)
		return 2
	}
	failureCode := 1
	if *hook {
		failureCode = 0
	}
	session := newOrchestratorSession(*chosenHome)
	if session.token == "" {
		_, _ = fmt.Fprintf(stderr, "cajex inbox: %s is not set\n", orchestrator.EnvironmentToken)
		return failureCode
	}
	input := hookInput{}
	if *hook {
		// Best effort: a hook with no readable input is treated like a turn that begins.
		_ = json.NewDecoder(stdin).Decode(&input)
	}
	response, err := session.client.ReadInbox(context.Background(), authorize(session, &orchestratorv1.ReadInboxRequest{}))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, session.describeFailure("inbox", err))
		return failureCode
	}
	messages := response.Msg.GetMessages()
	switch {
	case len(messages) == 0 && !*hook:
		_, _ = fmt.Fprintln(stdout, "no unread messages")
	case len(messages) == 0:
	case *hook && input.EventName == "Stop":
		decision, _ := json.Marshal(stopDecision{Decision: "block", Reason: reminderText(messages)})
		_, _ = fmt.Fprintln(stdout, string(decision))
	default:
		_, _ = fmt.Fprintln(stdout, reminderText(messages))
	}
	return 0
}
