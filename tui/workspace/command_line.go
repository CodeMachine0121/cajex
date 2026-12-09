package workspace

import (
	"errors"

	"github.com/CodeMachine0121/cajex/internal/utilities/shellwords"
)

// ErrEmptyProgram refuses a line whose program name is an empty pair of quotes; it is shown verbatim on the bottom line.
var ErrEmptyProgram = errors.New("the program name is empty")

// CommandLineVo is a program and its arguments, read from one line the way a shell splits words (shellwords): blanks
// separate arguments, quotes keep blanks inside one, and a backslash keeps the next character as it is. The line is
// never run by a shell.
type CommandLineVo struct {
	// Program is empty for a line of blanks only.
	Program string
	// Args is never nil: a program alone has an empty list.
	Args []string
}

// ToStartAgentDto is the request to start the program with its arguments for a project, in a folder.
func (c CommandLineVo) ToStartAgentDto(projectID, workingDirectory string) StartAgentDto {
	return StartAgentDto{ProjectID: projectID, WorkingDirectory: workingDirectory, Command: c.Program, Args: c.Args}
}

// NewCommandLineVo splits a line into the program and its arguments; a line shellwords refuses, or an empty program
// name ("" --model opus), is refused.
func NewCommandLineVo(line string) (CommandLineVo, error) {
	words, err := shellwords.Split(line)
	if err != nil {
		return CommandLineVo{}, err
	}
	if len(words) == 0 {
		return CommandLineVo{Args: []string{}}, nil
	}
	if words[0] == "" {
		return CommandLineVo{}, ErrEmptyProgram
	}
	return CommandLineVo{Program: words[0], Args: words[1:]}, nil
}
