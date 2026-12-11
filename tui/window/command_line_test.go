package window

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/utilities/shellwords"
)

func TestNewProgramOptionsVo(t *testing.T) {
	tests := []struct {
		name          string
		line          string
		expected      []string
		expectedError error
	}{
		{name: "Success: words are split the shell way", line: `  --model opus -p "fix the login bug" `, expected: []string{"--model", "opus", "-p", "fix the login bug"}},
		{name: "Edge: a line of blanks has no options", line: " \t ", expected: []string{}},
		{name: "Fail: a quote that is not closed", line: `-p "fix it`, expectedError: shellwords.ErrUnclosedQuote},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			options, err := NewProgramOptionsVo(tt.line)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, options.ToStartAgentDto("p1", "/alpha", "codex", "auto").Args)
		})
	}
}

func TestProgramOptionsVo_ToStartAgentDto(t *testing.T) {
	request := ProgramOptionsVo{Args: []string{"-p", "fix it"}}.ToStartAgentDto("p1", "/alpha", "codex", "approve_edits")

	assert.Equal(t, StartAgentDto{
		ProjectID: "p1", WorkingDirectory: "/alpha", Command: "codex", Args: []string{"-p", "fix it"}, PermissionLevel: "approve_edits",
	}, request)
}
