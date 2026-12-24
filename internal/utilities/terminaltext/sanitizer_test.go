package terminaltext

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTerminalTextSanitizer(t *testing.T) {
	tests := []struct {
		name         string
		text         string
		expected     string
		expectedLine string
	}{
		{name: "Plain text is untouched", text: "use JWT", expected: "use JWT", expectedLine: "use JWT"},
		{name: "Line breaks stay, tabs become spaces", text: "a\n\tb", expected: "a\n b", expectedLine: "a  b"},
		{name: "Erase and cursor sequences are dropped", text: "\x1b[2K\x1b[1Avisible", expected: "visible", expectedLine: "visible"},
		{name: "A clipboard write (OSC 52) is dropped whole", text: "\x1b]52;c;aGVsbG8=\x07after", expected: "after", expectedLine: "after"},
		{name: "Carriage returns and other control characters are dropped", text: "over\rwrite\x00\x07\x7f", expected: "overwrite", expectedLine: "overwrite"},
		{name: "A short escape sequence is dropped with its final byte", text: "a\x1bb", expected: "a", expectedLine: "a"},
		{name: "Unicode's own line breaks end no line of a name", text: "a\u2028b\u2029c", expected: "a\u2028b\u2029c", expectedLine: "a b c"},
		{name: "Non-ASCII text survives", text: "登入完成 ✓", expected: "登入完成 ✓", expectedLine: "登入完成 ✓"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var sanitizer TerminalTextSanitizer

			assert.Equal(t, tt.expected, sanitizer.Sanitize(tt.text))
			assert.Equal(t, tt.expectedLine, sanitizer.SanitizeLine(tt.text))
		})
	}
}

func TestTerminalTextSanitizer_SanitizeLineKeepingTabs(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		expected string
	}{
		{name: "Tabs stay where they are", text: "\tif a {\t\t// why", expected: "\tif a {\t\t// why"},
		{name: "Line breaks become spaces", text: "a\n\tb\u2028c", expected: "a \tb c"},
		{name: "Everything a terminal acts on is dropped", text: "\t\x1b[2Kover\r\x07write", expected: "\toverwrite"},
		{name: "A sequence around a tab leaves nothing a terminal acts on", text: "a\x1b]0;ti\ttle\x07b", expected: "a\ttleb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, TerminalTextSanitizer{}.SanitizeLineKeepingTabs(tt.text))
		})
	}
}
