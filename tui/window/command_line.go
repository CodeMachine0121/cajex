package window

import (
	"github.com/CodeMachine0121/cajex/internal/utilities/shellwords"
)

// ProgramOptionsVo are the extra options a Root Agent starts with, read from one line the way a shell splits words
// (shellwords): blanks separate options, quotes keep blanks inside one, and a backslash keeps the next character as it
// is. The line is never run by a shell.
type ProgramOptionsVo struct {
	// Args is never nil: an empty line has an empty list.
	Args []string
}

// NewProgramOptionsVo splits the line; a line shellwords refuses (an unclosed quote) is refused.
func NewProgramOptionsVo(line string) (ProgramOptionsVo, error) {
	words, err := shellwords.Split(line)
	if err != nil {
		return ProgramOptionsVo{}, err
	}
	return ProgramOptionsVo{Args: append([]string{}, words...)}, nil
}

// ToStartAgentDto is the request to start the Agent Program at the level with these options for a project, in a
// folder.
func (o ProgramOptionsVo) ToStartAgentDto(projectID, workingDirectory, program, permissionLevel string) StartAgentDto {
	return StartAgentDto{
		ProjectID: projectID, WorkingDirectory: workingDirectory, Command: program, Args: o.Args, PermissionLevel: permissionLevel,
	}
}
