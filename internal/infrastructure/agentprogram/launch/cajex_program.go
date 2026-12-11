package launch

import "strings"

// CajexProgram is the absolute place of the running cajex program, as an agent's program calls it back.
type CajexProgram string

// HookCommand is the shell command line a program's hook runs to show the agent's unread messages in that program's
// hook protocol: the place single-quoted so blanks and quotes in it stay one word.
func (c CajexProgram) HookCommand(protocol string) string {
	return "'" + strings.ReplaceAll(string(c), "'", `'\''`) + "' inbox --hook " + protocol
}
