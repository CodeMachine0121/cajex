package workspace

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/utilities/shellwords"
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
		{name: "Success: words are split the shell way", line: `claude -p "fix the login bug"`, expected: CommandLineVo{Program: "claude", Args: []string{"-p", "fix the login bug"}}},
		{name: "Edge: a line of blanks has no program", line: " \t ", expected: CommandLineVo{Args: []string{}}},
		{name: "Fail: a quote that is not closed", line: `claude -p "fix it`, expectedError: shellwords.ErrUnclosedQuote},
		{name: "Fail: an empty program name with arguments", line: `"" --model opus`, expectedError: ErrEmptyProgram},
		{name: "Fail: a backslash at the very end", line: `claude \`, expectedError: shellwords.ErrTrailingEscape},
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
