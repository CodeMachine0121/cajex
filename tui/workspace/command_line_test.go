package workspace

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewCommandLineVo(t *testing.T) {
	tests := []struct {
		name          string
		line          string
		expected      CommandLineVo
		expectedError error
	}{
		{name: "Success: blanks separate the program and its arguments", line: "  claude   --model\topus ", expected: CommandLineVo{Program: "claude", Args: []string{"--model", "opus"}}},
		{name: "Success: a program alone has no arguments", line: "claude", expected: CommandLineVo{Program: "claude", Args: []string{}}},
		{name: "Success: double quotes keep blanks in one argument", line: `claude -p "fix the login bug"`, expected: CommandLineVo{Program: "claude", Args: []string{"-p", "fix the login bug"}}},
		{name: "Success: single quotes keep everything as it is", line: `sh -c 'echo "$HOME" \n'`, expected: CommandLineVo{Program: "sh", Args: []string{"-c", `echo "$HOME" \n`}}},
		{name: "Success: quotes join the text around them", line: `--name=a" b"'c d'e`, expected: CommandLineVo{Program: `--name=a b` + "c de", Args: []string{}}},
		{name: "Success: a backslash keeps a blank or a quote", line: `ls my\ folder \"x\" \'y\'`, expected: CommandLineVo{Program: "ls", Args: []string{"my folder", `"x"`, "'y'"}}},
		{name: "Success: in double quotes a backslash escapes only what a shell escapes there", line: `echo "a\"b" "c\\d" "e\nf" "g\$h"`, expected: CommandLineVo{Program: "echo", Args: []string{`a"b`, `c\d`, `e\nf`, "g$h"}}},
		{name: "Success: a single quote inside an argument the shell way", line: `echo 'it'\''s'`, expected: CommandLineVo{Program: "echo", Args: []string{"it's"}}},
		{name: "Success: an empty pair of quotes is an empty argument", line: `tool "" ''`, expected: CommandLineVo{Program: "tool", Args: []string{"", ""}}},
		{name: "Success: text beyond ASCII is kept", line: "echo 「日本語」 'é è'", expected: CommandLineVo{Program: "echo", Args: []string{"「日本語」", "é è"}}},
		{name: "Edge: a line of blanks has no program", line: " \t ", expected: CommandLineVo{Args: []string{}}},
		{name: "Fail: a double quote that is not closed", line: `claude -p "fix it`, expectedError: ErrUnclosedQuote},
		{name: "Fail: a single quote that is not closed", line: `claude -p 'fix it`, expectedError: ErrUnclosedQuote},
		{name: "Fail: an empty program name with arguments", line: `"" --model opus`, expectedError: ErrEmptyProgram},
		{name: "Fail: a backslash at the very end", line: `claude \`, expectedError: ErrTrailingEscape},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			commandLine, err := NewCommandLineVo(tt.line)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, commandLine)
		})
	}
}

func TestCommandLineVo_ToStartAgentDto(t *testing.T) {
	commandLine := CommandLineVo{Program: "claude", Args: []string{"-p", "fix it"}}

	request := commandLine.ToStartAgentDto("p1", "/alpha")

	assert.Equal(t, StartAgentDto{ProjectID: "p1", WorkingDirectory: "/alpha", Command: "claude", Args: []string{"-p", "fix it"}}, request)
}
