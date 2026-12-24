package launch

import "strings"

// CajexProgram is the absolute place of the running cajex program, as an agent's program calls it back.
type CajexProgram string

// HookCommand is the shell command line a program's hook runs to show the agent's unread messages in that program's
// hook protocol: the place single-quoted so blanks and quotes in it stay one word.
func (c CajexProgram) HookCommand(protocol string) string {
	return c.quoted() + " inbox --hook " + protocol
}

// WaitCommand is the shell command line that waits until the agent is to be woken and then tells it so in the program's
// hook protocol.
func (c CajexProgram) WaitCommand(protocol string) string {
	return c.quoted() + " inbox --wait --hook " + protocol
}

// SessionHookCommand is the shell command line a program's hook runs to report the agent's current Program Session in
// that program's hook protocol: the place single-quoted so blanks and quotes in it stay one word.
func (c CajexProgram) SessionHookCommand(protocol string) string {
	return c.quoted() + " agent report-session --hook " + protocol
}

// StatusLineCommand is the shell command line a program runs to draw its status line; agentFilesFolder is where the
// status line the Developer set is found.
func (c CajexProgram) StatusLineCommand(protocol, agentFilesFolder string) string {
	return c.quoted() + " agent status-line --hook " + protocol + " --files " + CajexProgram(agentFilesFolder).quoted()
}

func (c CajexProgram) quoted() string {
	return "'" + strings.ReplaceAll(string(c), "'", `'\''`) + "'"
}
