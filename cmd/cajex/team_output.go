package main

import (
	"fmt"
	"strings"
	"time"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
)

// messageKindNames say what a message is to a reader; a kind of a newer Daemon reads as a message.
var messageKindNames = map[orchestratorv1.MessageKind]string{
	orchestratorv1.MessageKind_MESSAGE_KIND_MESSAGE:             "request",
	orchestratorv1.MessageKind_MESSAGE_KIND_REPLY:               "reply",
	orchestratorv1.MessageKind_MESSAGE_KIND_NOTE:                "note",
	orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT:       "result report",
	orchestratorv1.MessageKind_MESSAGE_KIND_QUIET_NOTICE:        "quiet notice",
	orchestratorv1.MessageKind_MESSAGE_KIND_WAKE_FAILURE_NOTICE: "wake failure notice",
}

func messageKindName(kind orchestratorv1.MessageKind) string {
	if name, known := messageKindNames[kind]; known {
		return name
	}
	return "message"
}

// countOf is a count with the word for what is counted: "1 file changed".
func countOf(count int, singular, plural string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, singular)
	}
	return fmt.Sprintf("%d %s", count, plural)
}

// utcTime is a moment the Daemon tells in milliseconds as a reader sees it.
func utcTime(unixMilli int64) string {
	return time.UnixMilli(unixMilli).UTC().Format(time.RFC3339)
}

// cannotBeWokenNote is what an agent list says about an agent that three tries did not wake.
const cannotBeWokenNote = "cannot be woken"

// wakeText is whether something is woken, in words: "not woken".
func wakeText(outlook string) string {
	return strings.ReplaceAll(dash(outlook), "_", " ")
}

// stateText is a report's state and, when it gives one, the reason.
func stateText(state, reason string) string {
	text := strings.ReplaceAll(dash(state), "_", " ")
	if reason != "" {
		text += ": " + dash(reason)
	}
	return text
}

// everyLineBreak turns whatever a reader may take for the end of a line into a line break.
var everyLineBreak = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\v", "\n", "\f", "\n", "\u0085", "\n", "\u2028", "\n", "\u2029", "\n")

// messageBody is a message's text as it stands below its heading: every line is indented, so that none can pass for the
// heading of another message.
func messageBody(body string) string {
	return "  " + strings.ReplaceAll(everyLineBreak.Replace(body), "\n", "\n  ")
}
