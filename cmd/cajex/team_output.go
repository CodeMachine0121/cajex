package main

import (
	"fmt"
	"io"
	"strings"
	"time"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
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

// printPrograms shows every Agent Program with its Permission Levels, models and Allowance.
func printPrograms(stdout io.Writer, seen *orchestratorv1.LookAtProgramsResponse) {
	for _, program := range seen.GetPrograms() {
		heading := fmt.Sprintf("%s (%s)", dash(program.GetId()), dash(program.GetName()))
		if program.GetDefault() {
			heading += ", default"
		}
		if !program.GetInstalled() {
			_, _ = fmt.Fprintln(stdout, heading+", not installed")
			continue
		}
		wake := wakeText(program.GetWake())
		if program.GetWake() == string(agentprogram.WakeOutlookWoken) && !program.GetWakeTried() {
			wake += ", not yet tried"
		}
		models, allowance := program.GetModels(), program.GetAllowance()
		_, _ = fmt.Fprintf(stdout, "%s\n  permission levels: %s\n  idle agents: %s\n  models: %s\n", heading, dash(strings.Join(program.GetPermissionLevels(), ", ")), wake, stateText(models.GetState(), models.GetReason()))
		for _, name := range models.GetNames() {
			_, _ = fmt.Fprintf(stdout, "    %s\n", dash(name))
		}
		learned := ""
		if allowance.GetState() == "known" {
			learned = fmt.Sprintf(", learned %s ago", (time.Duration(allowance.GetLearnedAgoMilli()) * time.Millisecond).Truncate(time.Second))
		}
		_, _ = fmt.Fprintf(stdout, "  allowance: %s%s\n", stateText(allowance.GetState(), allowance.GetReason()), learned)
		for _, limit := range allowance.GetLimits() {
			resets := ""
			if limit.GetResetsAtUnixMilli() != 0 {
				resets = ", resets at " + time.UnixMilli(limit.GetResetsAtUnixMilli()).UTC().Format(time.RFC3339)
			}
			_, _ = fmt.Fprintf(stdout, "    %s: %g%% left%s\n", dash(limit.GetName()), limit.GetPercentLeft(), resets)
		}
	}
	_, _ = fmt.Fprintf(stdout, "highest permission level: %s\n", dash(seen.GetHighestPermissionLevel()))
}

// printLook shows how an agent is doing, then its output.
func printLook(stdout io.Writer, seen *orchestratorv1.LookAtAgentResponse) {
	var sanitizer terminaltext.TerminalTextSanitizer
	_, _ = fmt.Fprintf(stdout, "%s (%s)\nstatus: %s\n", dash(seen.GetName()), dash(seen.GetAgentId()), stateText(seen.GetStatus(), seen.GetExitReason()))
	if seen.QuietMilli != nil {
		_, _ = fmt.Fprintf(stdout, "quiet for: %s\n", (time.Duration(seen.GetQuietMilli()) * time.Millisecond).Truncate(time.Second))
	}
	if seen.GetWake() != "" {
		_, _ = fmt.Fprintf(stdout, "when idle: %s\n", wakeText(seen.GetWake()))
	}
	_, _ = fmt.Fprintf(stdout, "task: %s\n", dash(sanitizer.Sanitize(seen.GetTask())))
	if seen.GetLastReportAtUnixMilli() != 0 {
		_, _ = fmt.Fprintf(stdout, "last result report at %s:\n%s\n", time.UnixMilli(seen.GetLastReportAtUnixMilli()).UTC().Format(time.RFC3339), sanitizer.Sanitize(seen.GetLastReport()))
	}
	_, _ = fmt.Fprintf(stdout, "output: %s\n", stateText(seen.GetOutputState(), ""))
	for _, line := range seen.GetOutput() {
		_, _ = fmt.Fprintln(stdout, sanitizer.SanitizeLine(line))
	}
}

// everyLineBreak turns whatever a reader may take for the end of a line into a line break.
var everyLineBreak = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\v", "\n", "\f", "\n", "\u0085", "\n", "\u2028", "\n", "\u2029", "\n")

// messageBody is a message's text as it stands below its heading: every line is indented, so that none can pass for the
// heading of another message.
func messageBody(body string) string {
	return "  " + strings.ReplaceAll(everyLineBreak.Replace(body), "\n", "\n  ")
}
