package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"connectrpc.com/connect"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
	"github.com/CodeMachine0121/cajex/internal/utilities/plural"
)

const inboxUsage = "usage: cajex inbox [--home <folder>] [--hook [claude-code|codex|antigravity|opencode]]\n       cajex inbox [--home <folder>] --wait --hook <claude-code|opencode>\n"

// unreadMessages are the messages an agent has not seen yet, oldest first.
type unreadMessages []*orchestratorv1.InboxMessage

// Reminder is what the agent reads about them. Only Cajex's own lines begin at the margin.
func (m unreadMessages) Reminder() string {
	text := strings.Builder{}
	_, _ = fmt.Fprintf(&text, "[cajex] %s\n", plural.Count(len(m), "unread message", "unread messages"))
	for _, message := range m {
		_, _ = fmt.Fprintf(&text, "--- %s from %s (%s) at %s, message %s ---\n", messageKindName(message.GetKind()), dash(message.GetSenderName()), message.GetSenderAgentId(),
			utcTime(message.GetSentAtUnixMilli()), message.GetMessageId())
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
	chosenHome := flags.String("home", "", homeFlagUsage)
	hook := &hookFlag{}
	flags.Var(hook, "hook", "speak an Agent Program's hook protocol: claude-code (alone), codex, antigravity or opencode")
	wait := flags.Bool("wait", false, "wait until the agent is to be woken, then tell its program so")
	positionals, err := parseInterspersed(flags, args)
	if err == nil && hook.protocol == hookProtocolClaudeCode && len(positionals) == 1 {
		hook.protocol, positionals = hookProtocol(positionals[0]), nil
	}
	protocol := hook.protocol
	if err != nil || len(positionals) != 0 || !protocol.ReadsInbox() || (*wait && !protocol.CanWait()) {
		_, _ = io.WriteString(stderr, inboxUsage)
		return 2
	}

	fail := func(problem string) int {
		_, _ = fmt.Fprintln(stderr, problem)
		_, _ = io.WriteString(stdout, protocol.NothingToSay())
		return protocol.FailureCode()
	}
	session := newOrchestratorSession("inbox", *chosenHome, stdout, stderr)
	if session.token == "" {
		return fail(fmt.Sprintf("cajex inbox: %s is not set", agent.EnvironmentToken))
	}
	if *wait {
		return session.AwaitWake(protocol)
	}
	moment, told := protocol.ReadMoment(stdin)
	if !told {
		_, _ = io.WriteString(stdout, protocol.NothingToSay())
		return 0
	}
	messages, err := session.ReadInbox(protocol, moment)
	if err != nil {
		return fail(session.describeFailure(err))
	}
	_, _ = io.WriteString(stdout, protocol.Answer(messages, moment))
	return 0
}

// ReadInbox reads the agent's unread messages and tells the Daemon the moment of its turn. A session that starts is
// told again for a while, as the agent may not be known to run yet.
func (s orchestratorSession) ReadInbox(protocol hookProtocol, moment orchestrator.TurnMoment) (unreadMessages, error) {
	read := func(time.Duration) (unreadMessages, error) {
		response, err := s.client.ReadInbox(context.Background(), authorize(s, &orchestratorv1.ReadInboxRequest{HookProtocol: string(protocol), TurnMoment: string(moment)}))
		if err != nil {
			return nil, err
		}
		return response.Msg.GetMessages(), nil
	}
	if moment == orchestrator.TurnMomentSessionStarted {
		return whileAgentStarts(read)
	}
	return read(0)
}

// wakeExitCode makes Claude Code begin a turn with what a waiting command wrote to its error output.
const wakeExitCode = 2

// AwaitWake waits until the agent is to be woken and tells its program so: Claude Code by the exit code and the error
// output, OpenCode's plugin by the output. When there is nothing to wait for any more it ends without a word.
func (s orchestratorSession) AwaitWake(protocol hookProtocol) int {
	response, err := whileAgentStarts(func(time.Duration) (*connect.Response[orchestratorv1.AwaitWakeResponse], error) {
		return s.client.AwaitWake(context.Background(), authorize(s, &orchestratorv1.AwaitWakeRequest{HookProtocol: string(protocol)}))
	})
	if err != nil || response.Msg.GetOutcome() != string(orchestrator.WakeCallWake) {
		return 0
	}
	if protocol == hookProtocolClaudeCode {
		_, _ = fmt.Fprintln(s.stderr, response.Msg.GetText())
		return wakeExitCode
	}
	_, _ = fmt.Fprintln(s.stdout, response.Msg.GetText())
	return 0
}
