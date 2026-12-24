package launch

import "strings"

// CajexProgram is the absolute place of the running cajex program, as an agent's program calls it back.
type CajexProgram string

// InboxHookCommand is the shell command line a program's hook runs to show the agent's unread messages in that program's
// hook protocol: the place single-quoted so blanks and quotes in it stay one word.
func (c CajexProgram) InboxHookCommand(protocol string) string {
	return shellQuoted(string(c)) + " inbox --hook " + protocol
}

// WaitCommand is the shell command line that waits until the agent is to be woken and then tells it so in the program's
// hook protocol.
func (c CajexProgram) WaitCommand(protocol string) string {
	return shellQuoted(string(c)) + " inbox --wait --hook " + protocol
}

// SessionHookCommand is the shell command line a program's hook runs to report the agent's current Program Session in
// that program's hook protocol: the place single-quoted so blanks and quotes in it stay one word.
func (c CajexProgram) SessionHookCommand(protocol string) string {
	return shellQuoted(string(c)) + " agent report-session --hook " + protocol
}

// StatusLineCommand is the shell command line a program runs to draw its status line; agentFilesFolder is where the
// status line the Developer set is found.
func (c CajexProgram) StatusLineCommand(protocol, agentFilesFolder string) string {
	return shellQuoted(string(c)) + " agent status-line --hook " + protocol + " --files " + shellQuoted(agentFilesFolder)
}

// shellQuoted is the text as one word of a shell command line.
func shellQuoted(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}
