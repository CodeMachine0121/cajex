package main

import (
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

const inboxUsage = "usage: cajex inbox [--home <folder>] [--hook [claude-code|codex|antigravity|opencode]]\n       cajex inbox [--home <folder>] --wait --hook <claude-code|opencode>\n"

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
// Antigravity in camel case with the model call's number and whether a Stop hook already kept the agent going, and
// Cajex's own plugin in OpenCode passes OpenCode's event.
type hookInput struct {
	EventName          string `json:"hook_event_name"`
	EventNameCamel     string `json:"hookEventName"`
	InvocationNumber   int    `json:"invocationNum"`
	ContinuationActive bool   `json:"continuationActive"`
	OpenCodeEvent      string `json:"type"`
}

// openCodeMoments are the turn moments of the OpenCode events the plugin passes on, and of its own word that the
// conversation did not take what this command printed last.
var openCodeMoments = map[string]orchestrator.TurnMoment{
	"session.created":               orchestrator.TurnMomentSessionStarted,
	"session.execution.started":     orchestrator.TurnMomentTurnBegan,
	"session.execution.interrupted": orchestrator.TurnMomentInterrupted,
	"session.execution.succeeded":   orchestrator.TurnMomentTurnEnded,
	"session.execution.failed":      orchestrator.TurnMomentTurnEnded,
	"cajex.handout.refused":         orchestrator.TurnMomentHandOutRefused,
}

// moment is what the event says about the agent's turn; false when it says nothing. Input without an event is treated
// like a turn that begins.
func (i hookInput) moment(protocol string) (orchestrator.TurnMoment, bool) {
	if protocol == hookProtocolOpenCode {
		moment, known := openCodeMoments[i.OpenCodeEvent]
		return moment, known
	}
	switch cmp.Or(i.EventName, i.EventNameCamel) {
	case "SessionStart":
		return orchestrator.TurnMomentSessionStarted, true
	case "Interrupt":
		return orchestrator.TurnMomentInterrupted, true
	case "Stop":
		if i.ContinuationActive {
			// Antigravity keeps an agent going only once: what is unread now has to begin a turn of its own.
			return orchestrator.TurnMomentInterrupted, true
		}
		return orchestrator.TurnMomentTurnEnded, true
	}
	// A turn has many model calls; it begins with the first.
	return orchestrator.TurnMomentTurnBegan, i.InvocationNumber == 0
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

// reminderText is what an agent reads about its unread messages. Only Cajex's own lines begin at the margin.
func reminderText(messages []*orchestratorv1.InboxMessage) string {
	text := strings.Builder{}
	_, _ = fmt.Fprintf(&text, "[cajex] %d unread message(s)\n", len(messages))
	for _, message := range messages {
		_, _ = fmt.Fprintf(&text, "--- %s from %s (%s) at %s, message %s ---\n", messageKindName(message.GetKind()), dash(message.GetSenderName()), message.GetSenderAgentId(),
			time.UnixMilli(message.GetSentAtUnixMilli()).UTC().Format(time.RFC3339), message.GetMessageId())
		if message.GetReplyTo() != "" {
			_, _ = fmt.Fprintf(&text, "answers message %s: %s\n", message.GetReplyTo(), dash(message.GetReplyToExcerpt()))
		}
		_, _ = fmt.Fprintf(&text, "%s\n", messageBody(message.GetBody()))
	}
	return strings.TrimRight(text.String(), "\n")
}

// runInbox shows the calling agent's unread messages and returns the exit code. With --hook it speaks an Agent
// Program's hook protocol, tells the Daemon what the hook's event says about the agent's turn, and never fails the
// agent: every problem goes to stderr and the exit code stays 0. In Antigravity's protocol "nothing to say" is an empty
// JSON object, which Antigravity reads strictly. With --wait it shows nothing but waits until the agent is to be woken.
func runInbox(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex inbox", flag.ContinueOnError)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	hook := &hookFlag{}
	flags.Var(hook, "hook", "speak an Agent Program's hook protocol: claude-code (alone), codex, antigravity or opencode")
	wait := flags.Bool("wait", false, "wait until the agent is to be woken, then tell its program so")
	positionals, err := parseInterspersed(flags, args)
	if err == nil && hook.protocol == hookProtocolClaudeCode && len(positionals) == 1 {
		hook.protocol, positionals = positionals[0], nil
	}
	known := slices.Contains([]string{"", hookProtocolClaudeCode, hookProtocolCodex, hookProtocolAntigravity, hookProtocolOpenCode}, hook.protocol)
	if *wait {
		known = hook.protocol == hookProtocolClaudeCode || hook.protocol == hookProtocolOpenCode
	}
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
	if *wait {
		return waitForWake(session, hook.protocol, stdout, stderr)
	}
	input, moment := hookInput{}, orchestrator.TurnMomentNone
	if hooked {
		// Best effort: a hook with no readable input is treated like a turn that begins.
		_ = json.NewDecoder(stdin).Decode(&input)
		seen, told := input.moment(hook.protocol)
		if !told {
			if antigravity {
				_, _ = fmt.Fprintln(stdout, "{}")
			}
			return 0
		}
		moment = seen
	}
	stopping := moment == orchestrator.TurnMomentTurnEnded && hook.protocol != hookProtocolOpenCode
	var response *connect.Response[orchestratorv1.ReadInboxResponse]
	read := func(time.Duration) error {
		var err error
		response, err = session.client.ReadInbox(context.Background(), authorize(session, &orchestratorv1.ReadInboxRequest{HookProtocol: hook.protocol, TurnMoment: string(moment)}))
		return err
	}
	if moment == orchestrator.TurnMomentSessionStarted {
		err = whileAgentStarts(read)
	} else {
		err = read(0)
	}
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

// wakeExitCode makes Claude Code begin a turn with what a waiting command wrote to its error output.
const wakeExitCode = 2

// waitForWake waits until the agent is to be woken and tells its program so: Claude Code by the exit code and the error
// output, OpenCode's plugin by the output. When there is nothing to wait for any more it ends without a word.
func waitForWake(session orchestratorSession, protocol string, stdout, stderr io.Writer) int {
	var response *connect.Response[orchestratorv1.AwaitWakeResponse]
	err := whileAgentStarts(func(time.Duration) error {
		var err error
		response, err = session.client.AwaitWake(context.Background(), authorize(session, &orchestratorv1.AwaitWakeRequest{HookProtocol: protocol}))
		return err
	})
	if err != nil || response.Msg.GetOutcome() != string(orchestrator.WakeCallWake) {
		return 0
	}
	if protocol == hookProtocolClaudeCode {
		_, _ = fmt.Fprintln(stderr, response.Msg.GetText())
		return wakeExitCode
	}
	_, _ = fmt.Fprintln(stdout, response.Msg.GetText())
	return 0
}
