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
	"github.com/CodeMachine0121/cajex/internal/agent"
)

const inboxUsage = "usage: cajex inbox [--home <folder>] [--hook [claude-code|codex|antigravity]]\n"

// Hook protocols "cajex inbox --hook" speaks; a bare --hook is Claude Code's, which launch files written before
// Agent Programs were known still name.
const (
	hookProtocolClaudeCode  = "claude-code"
	hookProtocolCodex       = "codex"
	hookProtocolAntigravity = "antigravity"
)

// hookFlag is --hook: given alone it is Claude Code's protocol, given a value ("--hook=codex", or "--hook codex" as
// the next word) it is that protocol.
type hookFlag struct {
	protocol string
}

// String is the chosen protocol.
func (h *hookFlag) String() string { return h.protocol }

// Set takes "true" for a bare --hook, else the protocol.
func (h *hookFlag) Set(value string) error {
	if value == "true" {
		value = hookProtocolClaudeCode
	}
	h.protocol = value
	return nil
}

// IsBoolFlag lets --hook stand alone.
func (h *hookFlag) IsBoolFlag() bool { return true }

// hookInput is the part of a hook's input the inbox command reads: Claude Code and Codex name the event in snake case,
// Antigravity in camel case with the model call's number and whether a Stop hook already kept the agent going.
type hookInput struct {
	EventName          string `json:"hook_event_name"`
	EventNameCamel     string `json:"hookEventName"`
	InvocationNumber   int    `json:"invocationNum"`
	ContinuationActive bool   `json:"continuationActive"`
}

// stopDecision tells Claude Code or Codex not to stop yet ("block"), or Antigravity to go on ("continue").
type stopDecision struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

// antigravitySystemMessage, antigravityStep and antigravityInjection are Antigravity's PreInvocation answer.
type antigravitySystemMessage struct {
	SystemMessage string `json:"systemMessage"`
}

type antigravityStep struct {
	SystemMessage antigravitySystemMessage `json:"systemMessage"`
}

type antigravityInjection struct {
	InjectSteps []antigravityStep `json:"injectSteps"`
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

// runInbox shows the calling agent's unread messages and returns the exit code. With --hook it speaks an Agent
// Program's hook protocol and never fails the agent: every problem goes to stderr and the exit code stays 0. In
// Antigravity's protocol, nothing is read but at a turn's first model call or at a stop no Stop hook caused, and
// "nothing to say" is an empty JSON object, which Antigravity reads strictly.
func runInbox(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex inbox", flag.ContinueOnError)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	hook := &hookFlag{}
	flags.Var(hook, "hook", "speak an Agent Program's hook protocol: claude-code (alone), codex or antigravity")
	positionals, err := parseInterspersed(flags, args)
	if err == nil && hook.protocol == hookProtocolClaudeCode && len(positionals) == 1 {
		hook.protocol, positionals = positionals[0], nil
	}
	known := hook.protocol == "" || hook.protocol == hookProtocolClaudeCode || hook.protocol == hookProtocolCodex || hook.protocol == hookProtocolAntigravity
	if err != nil || len(positionals) != 0 || !known {
		_, _ = io.WriteString(stderr, inboxUsage)
		return 2
	}
	hooked := hook.protocol != ""
	antigravity := hook.protocol == hookProtocolAntigravity
	failureCode := 1
	if hooked {
		failureCode = 0
	}
	// fail reports a problem; Antigravity reads its hooks' output strictly, so it is still told "nothing to say".
	fail := func(problem string) int {
		_, _ = fmt.Fprintln(stderr, problem)
		if antigravity {
			_, _ = fmt.Fprintln(stdout, "{}")
		}
		return failureCode
	}
	session := newOrchestratorSession(*chosenHome)
	if session.token == "" {
		return fail(fmt.Sprintf("cajex inbox: %s is not set", agent.EnvironmentToken))
	}
	input := hookInput{}
	if hooked {
		// Best effort: a hook with no readable input is treated like a turn that begins.
		_ = json.NewDecoder(stdin).Decode(&input)
	}
	stopping := input.EventName == "Stop" || input.EventNameCamel == "Stop"
	if antigravity && ((stopping && input.ContinuationActive) || (!stopping && input.InvocationNumber > 0)) {
		_, _ = fmt.Fprintln(stdout, "{}")
		return 0
	}
	response, err := session.client.ReadInbox(context.Background(), authorize(session, &orchestratorv1.ReadInboxRequest{HookProtocol: hook.protocol}))
	if err != nil {
		return fail(session.describeFailure("inbox", err))
	}
	messages := response.Msg.GetMessages()
	// Structs of strings always encode, so there is no failure to report.
	switch {
	case len(messages) == 0 && !hooked:
		_, _ = fmt.Fprintln(stdout, "no unread messages")
	case len(messages) == 0 && antigravity:
		_, _ = fmt.Fprintln(stdout, "{}")
	case len(messages) == 0:
	case antigravity && stopping:
		decision, _ := json.Marshal(stopDecision{Decision: "continue", Reason: reminderText(messages)})
		_, _ = fmt.Fprintln(stdout, string(decision))
	case antigravity:
		injection, _ := json.Marshal(antigravityInjection{InjectSteps: []antigravityStep{{SystemMessage: antigravitySystemMessage{SystemMessage: reminderText(messages)}}}})
		_, _ = fmt.Fprintln(stdout, string(injection))
	case stopping:
		decision, _ := json.Marshal(stopDecision{Decision: "block", Reason: reminderText(messages)})
		_, _ = fmt.Fprintln(stdout, string(decision))
	default:
		_, _ = fmt.Fprintln(stdout, reminderText(messages))
	}
	return 0
}
