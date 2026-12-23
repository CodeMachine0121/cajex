package terminaltext

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestControlStringDomain_Clean(t *testing.T) {
	tests := []struct {
		name     string
		writes   []string
		expected string
	}{
		{name: "Plain text passes unchanged", writes: []string{"輸入框 ✳ Shift+Enter"}, expected: "輸入框 ✳ Shift+Enter"},
		{name: "Styles and other sequences pass unchanged", writes: []string{"\x1b[2;38;2;153;153;153m✳\x1b[m\x1b[?25h"}, expected: "\x1b[2;38;2;153;153;153m✳\x1b[m\x1b[?25h"},
		{name: "An ASCII title passes unchanged", writes: []string{"\x1b]0;cajex\x07"}, expected: "\x1b]0;cajex\x07"},
		{name: "Each non-ASCII character in a title becomes ?", writes: []string{"\x1b]0;✳ 斷行\x07"}, expected: "\x1b]0;? ??\x07"},
		{name: "Text after a title ended by BEL passes unchanged", writes: []string{"\x1b]0;✳\x07✳"}, expected: "\x1b]0;?\x07✳"},
		{name: "Text after a title ended by ESC \\ passes unchanged", writes: []string{"\x1b]2;✳\x1b\\✳"}, expected: "\x1b]2;?\x1b\\✳"},
		{name: "Text after a title ended by a lone 8-bit String Terminator passes unchanged", writes: []string{"\x1b]0;a\x9c✳"}, expected: "\x1b]0;a\x9c✳"},
		{name: "Text after a cancelled title passes unchanged", writes: []string{"\x1b]0;a\x18✳"}, expected: "\x1b]0;a\x18✳"},
		{name: "A character split across writes becomes one ?", writes: []string{"\x1b]0;\xe2", "\x9c", "\xb3\x07"}, expected: "\x1b]0;?\x07"},
		{name: "A sequence split after ESC is still recognised", writes: []string{"\x1b", "]0;✳\x07"}, expected: "\x1b]0;?\x07"},
		{name: "Non-ASCII text in a DCS string becomes ?", writes: []string{"\x1bPq✳\x1b\\"}, expected: "\x1bPq?\x1b\\"},
		{name: "Non-ASCII text in an APC string becomes ?", writes: []string{"\x1b_✳\x1b\\"}, expected: "\x1b_?\x1b\\"},
		{name: "A cut-off character inside a title does not swallow the terminator", writes: []string{"\x1b]0;\xe2\x07✳"}, expected: "\x1b]0;?\x07✳"},
		{name: "A stray byte inside a title ends the guarding, so later text is never altered", writes: []string{"\x1b]0;\xffa✳"}, expected: "\x1b]0;\xffa✳"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			controlStrings := ControlStringDomain{}

			cleaned := ""
			for _, write := range tt.writes {
				cleaned += string(controlStrings.Clean([]byte(write)))
			}

			assert.Equal(t, tt.expected, cleaned)
		})
	}
}
