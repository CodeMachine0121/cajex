package shellwords

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplit(t *testing.T) {
	tests := []struct {
		name          string
		line          string
		expected      []string
		expectedError error
	}{
		{name: "Success: blanks separate the words", line: "  claude   --model\topus ", expected: []string{"claude", "--model", "opus"}},
		{name: "Success: one word", line: "claude", expected: []string{"claude"}},
		{name: "Success: double quotes keep blanks in one word", line: `claude -p "fix the login bug"`, expected: []string{"claude", "-p", "fix the login bug"}},
		{name: "Success: single quotes keep everything as it is", line: `sh -c 'echo "$HOME" \n'`, expected: []string{"sh", "-c", `echo "$HOME" \n`}},
		{name: "Success: quotes join the text around them", line: `--name=a" b"'c d'e`, expected: []string{`--name=a b` + "c de"}},
		{name: "Success: a backslash keeps a blank or a quote", line: `ls my\ folder \"x\" \'y\'`, expected: []string{"ls", "my folder", `"x"`, "'y'"}},
		{name: "Success: in double quotes a backslash escapes only what a shell escapes there", line: `echo "a\"b" "c\\d" "e\nf" "g\$h"`, expected: []string{"echo", `a"b`, `c\d`, `e\nf`, "g$h"}},
		{name: "Success: a single quote inside a word the shell way", line: `echo 'it'\''s'`, expected: []string{"echo", "it's"}},
		{name: "Success: an empty pair of quotes is an empty word", line: `tool "" ''`, expected: []string{"tool", "", ""}},
		{name: "Success: text beyond ASCII is kept", line: "echo 「日本語」 'é è'", expected: []string{"echo", "「日本語」", "é è"}},
		{name: "Edge: a line of blanks has no words", line: " \t ", expected: []string{}},
		{name: "Edge: an empty line has no words", line: "", expected: []string{}},
		{name: "Fail: a double quote that is not closed", line: `claude -p "fix it`, expectedError: ErrUnclosedQuote},
		{name: "Fail: a single quote that is not closed", line: `claude -p 'fix it`, expectedError: ErrUnclosedQuote},
		{name: "Fail: a backslash at the very end", line: `claude \`, expectedError: ErrTrailingEscape},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			words, err := Split(tt.line)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, words)
		})
	}
}
