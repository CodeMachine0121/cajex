package main

import (
	"cmp"
	"encoding/json"
	"io"

	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

// hookProtocol is how an Agent Program talks to the commands its hooks run; empty for a person at a terminal.
type hookProtocol string

// The protocols of the Agent Programs. A bare --hook, the old form, of "cajex inbox" is Claude Code's, which launch files
// written before Agent Programs were known still name.
const (
	hookProtocolNone        hookProtocol = ""
	hookProtocolClaudeCode  hookProtocol = "claude-code"
	hookProtocolCodex       hookProtocol = "codex"
	hookProtocolAntigravity hookProtocol = "antigravity"
	hookProtocolOpenCode    hookProtocol = "opencode"
	hookProtocolJunie       hookProtocol = "junie"
)

// ReadsInbox tells whether the inbox command speaks the protocol.
func (p hookProtocol) ReadsInbox() bool {
	switch p {
	case hookProtocolNone, hookProtocolClaudeCode, hookProtocolCodex, hookProtocolAntigravity, hookProtocolOpenCode:
		return true
	}
	return false
}

// CanWait tells whether the program can be woken by a command that waits.
func (p hookProtocol) CanWait() bool { return p == hookProtocolClaudeCode || p == hookProtocolOpenCode }

// ReportsSession tells whether the program's hooks report its Program Session.
func (p hookProtocol) ReportsSession() bool {
	switch p {
	case hookProtocolClaudeCode, hookProtocolCodex, hookProtocolAntigravity, hookProtocolOpenCode, hookProtocolJunie:
		return true
	}
	return false
}

// FailureCode is the exit code of a command that failed: a hook never fails the agent.
func (p hookProtocol) FailureCode() int {
	if p == hookProtocolNone {
		return 1
	}
	return 0
}

// NothingToSay is what a hook without an answer prints: Antigravity reads its hooks' output strictly and is told so
// with an empty JSON object.
func (p hookProtocol) NothingToSay() string {
	if p == hookProtocolAntigravity {
		return "{}\n"
	}
	return ""
}

// ReadMoment reads from a hook's input what its event says about the agent's turn; false when it says nothing. Best
// effort: a hook with no readable input is treated like a turn that begins.
func (p hookProtocol) ReadMoment(stdin io.Reader) (orchestrator.TurnMoment, bool) {
	if p == hookProtocolNone {
		return orchestrator.TurnMomentNone, true
	}
	input := hookInput{}
	_ = json.NewDecoder(stdin).Decode(&input)
	return input.moment(p)
}

// Answer is what the inbox command prints about the unread messages at that moment of the agent's turn.
func (p hookProtocol) Answer(messages unreadMessages, moment orchestrator.TurnMoment) string {
	if len(messages) == 0 && p == hookProtocolNone {
		return "no unread messages\n"
	}
	if len(messages) == 0 {
		return p.NothingToSay()
	}
	reminder, stopping := messages.Reminder(), moment == orchestrator.TurnMomentTurnEnded
	// Structs of strings always encode, so there is no failure to report.
	switch {
	case p == hookProtocolAntigravity && stopping:
		decision, _ := json.Marshal(stopDecision{Decision: "continue", Reason: reminder})
		return string(decision) + "\n"
	case p == hookProtocolAntigravity:
		injection, _ := json.Marshal(antigravityInjection{InjectSteps: []antigravityStep{{SystemMessage: antigravitySystemMessage{SystemMessage: reminder}}}})
		return string(injection) + "\n"
	case p != hookProtocolOpenCode && stopping:
		decision, _ := json.Marshal(stopDecision{Decision: "block", Reason: reminder})
		return string(decision) + "\n"
	}
	return reminder + "\n"
}

// hookFlag is --hook, the old way to name the protocol, which running agents and written launch files still use, joined
// with --hook-protocol: the later of the two counts. Given alone --hook is Claude Code's protocol, given a value
// ("--hook=codex", or "--hook codex" as the next word) it is that protocol.
type hookFlag struct {
	protocol hookProtocol
	// takesWord: --hook stood alone, so a word among the arguments is its protocol.
	takesWord bool
	// named: --hook-protocol came later than --hook.
	named bool
}

// String is the chosen protocol.
func (h *hookFlag) String() string { return string(h.protocol) }

// Set takes "true" for a bare --hook, else the protocol.
func (h *hookFlag) Set(value string) error {
	h.protocol = hookProtocol(value)
	if value == "true" {
		h.protocol = hookProtocolClaudeCode
	}
	h.takesWord, h.named = h.protocol == hookProtocolClaudeCode, false
	return nil
}

// SetProtocol takes the value of --hook-protocol.
func (h *hookFlag) SetProtocol(value string) error {
	h.protocol, h.named = hookProtocol(value), true
	return nil
}

// TakeWord gives a --hook that stood alone the one word among the arguments, and returns the arguments left.
func (h *hookFlag) TakeWord(positionals []string) []string {
	if !h.takesWord || len(positionals) != 1 {
		return positionals
	}
	if !h.named {
		h.protocol = hookProtocol(positionals[0])
	}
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
func (i hookInput) moment(protocol hookProtocol) (orchestrator.TurnMoment, bool) {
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
