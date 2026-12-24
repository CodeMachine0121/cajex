package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"connectrpc.com/connect"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/codex"
)

const (
	reportSessionUsage      = "usage: cajex agent report-session [--home <folder>] --hook-protocol <claude-code|codex|antigravity|opencode|junie>\n"
	reportSessionRPCTimeout = 1800 * time.Millisecond
)

var (
	reportSessionRetryInterval = 200 * time.Millisecond
	reportSessionRetryWindow   = 5 * time.Second
)

// sessionHookInput is the union of fields the five Agent Programs' session hooks pass on stdin.
type sessionHookInput struct {
	SessionID        string `json:"session_id"`
	AgentID          string `json:"agent_id"`
	ConversationID   string `json:"conversationId"`
	EventNameCamel   string `json:"hookEventName"`
	InvocationNumber int    `json:"invocationNum"`
	OpenCodeSession  string `json:"sessionID"`
}

// OwnSession is the Program Session the agent itself runs now; empty when the hook ran for something else, such as an
// agent within the program, or tells of none. codexThread is the thread of the Codex the command was started by, if any.
func (i sessionHookInput) OwnSession(protocol hookProtocol, codexThread string) string {
	sessionID := strings.TrimSpace(i.SessionID)
	switch protocol {
	case hookProtocolClaudeCode:
		if strings.TrimSpace(i.AgentID) == "" {
			return sessionID
		}
	case hookProtocolCodex:
		if codexThread == "" || codexThread == sessionID {
			return sessionID
		}
	case hookProtocolAntigravity:
		if i.EventNameCamel != "PreInvocation" || i.InvocationNumber == 0 {
			return strings.TrimSpace(i.ConversationID)
		}
	case hookProtocolOpenCode:
		return strings.TrimSpace(i.OpenCodeSession)
	case hookProtocolJunie:
		// The hook runs for the top-level session only (its "when" condition), so every report is the agent's own.
		return sessionID
	}
	return ""
}

// runReportSession parses a program hook's JSON input on stdin and reports the agent's current Program Session to the
// Daemon using the caller's Agent Token. Hook failures go to stderr and exit 0 so reporting never disturbs the agent;
// Antigravity always receives "{}" on stdout. Only a bad invocation (unknown protocol, bad flag, stray args) exits 2.
func runReportSession(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	sequence := time.Now().UnixNano()
	flags := flag.NewFlagSet("cajex agent report-session", flag.ContinueOnError)
	chosenHome := flags.String("home", "", homeFlagUsage)
	chosenProtocol := flags.String("hook-protocol", "", "Agent Program hook protocol: claude-code, codex, antigravity, opencode or junie")
	renamedFlags{"hook": "hook-protocol"}.DeclareOn(flags)
	positionals, err := parseInterspersed(flags, args)
	protocol := hookProtocol(*chosenProtocol)
	if err != nil || len(positionals) != 0 || !protocol.ReportsSession() {
		_, _ = io.WriteString(stderr, reportSessionUsage)
		return 2
	}
	defer func() { _, _ = io.WriteString(stdout, protocol.NothingToSay()) }()
	session := newOrchestratorSession("agent report-session", *chosenHome, stdout, stderr)
	if session.token == "" {
		_, _ = fmt.Fprintf(stderr, "cajex agent report-session: %s is not set\n", agent.EnvironmentToken)
		return 0
	}
	input := sessionHookInput{}
	if err := json.NewDecoder(stdin).Decode(&input); err != nil {
		if !errors.Is(err, io.EOF) {
			_, _ = fmt.Fprintf(stderr, "cajex agent report-session: cannot read hook input: %v\n", err)
		}
		return 0
	}
	sessionID := input.OwnSession(protocol, os.Getenv(codex.ThreadIDVariable))
	if sessionID == "" {
		return 0
	}
	_, err = whileAgentStarts(func(left time.Duration) (*connect.Response[orchestratorv1.ReportProgramSessionResponse], error) {
		ctx, cancel := context.WithTimeout(context.Background(), min(reportSessionRPCTimeout, max(left, time.Millisecond)))
		defer cancel()
		return session.client.ReportProgramSession(ctx, authorize(session, &orchestratorv1.ReportProgramSessionRequest{
			ProgramSessionId: sessionID,
			Sequence:         sequence,
			Seq:              sequence,
			HookProtocol:     string(protocol),
		}))
	})
	if err != nil {
		_, _ = fmt.Fprintln(stderr, session.describeFailure(err))
	}
	return 0
}

// whileAgentStarts makes a hook's call again for a while when the Daemon does not know the agent as running yet: a
// program may run its first hooks before its start is recorded. call is told how much of that while is left.
func whileAgentStarts[T any](call func(left time.Duration) (T, error)) (T, error) {
	deadline := time.Now().Add(reportSessionRetryWindow)
	for {
		answer, err := call(time.Until(deadline))
		code := connect.CodeOf(err)
		retryable := err != nil && (code == connect.CodeUnauthenticated || code == connect.CodeNotFound || code == connect.CodeFailedPrecondition)
		if !retryable || time.Until(deadline) <= reportSessionRetryInterval {
			return answer, err
		}
		time.Sleep(reportSessionRetryInterval)
	}
}
