package terminaltext

import "github.com/charmbracelet/x/ansi"

// controlStringState is where ControlStringDomain is in the output: in plain text, right after an ESC, or inside a
// control string.
type controlStringState int

const (
	outsideControlString controlStringState = iota
	afterEscape
	insideControlString
)

// controlStringPlaceholder takes the place of a non-ASCII character inside a control string.
const controlStringPlaceholder = '?'

// ControlStringDomain keeps non-ASCII text inside a control string (OSC, DCS, SOS, PM, APC — a window title, say)
// from ending the string early. The emulator's parser takes the byte 0x9C as the 8-bit String Terminator even when it
// is part of a UTF-8 character, so a title such as "✳ Fix login" (✳ is E2 9C B3) ends after its first byte pair and the
// rest of the title is printed on the screen at the cursor. Inside a control string every non-ASCII character becomes
// "?"; nothing the window shows reads a control string's text. Outside one, output passes unchanged. It keeps its
// state between writes, since a sequence can be split across them.
type ControlStringDomain struct {
	state controlStringState
	// continuations is how many continuation bytes the current non-ASCII character inside a control string still has.
	continuations int
}

// Clean returns output with every non-ASCII character inside a control string replaced. Whenever a byte is anything
// other than what a well-formed control string holds, it goes back to passing output through unchanged, so plain text
// is never altered.
func (c *ControlStringDomain) Clean(output []byte) []byte {
	cleaned := make([]byte, 0, len(output))
	for _, b := range output {
		if c.state == insideControlString && c.continuations > 0 {
			if b >= 0x80 && b <= 0xBF {
				c.continuations--
				continue
			}
			c.continuations = 0
		}
		switch {
		case b == ansi.ESC:
			c.state = afterEscape
		case c.state == afterEscape:
			c.state = outsideControlString
			if b == ']' || b == 'P' || b == 'X' || b == '^' || b == '_' {
				c.state = insideControlString
			}
		case c.state != insideControlString:
		case b >= 0xC2 && b <= 0xDF:
			b, c.continuations = controlStringPlaceholder, 1
		case b >= 0xE0 && b <= 0xEF:
			b, c.continuations = controlStringPlaceholder, 2
		case b >= 0xF0 && b <= 0xF4:
			b, c.continuations = controlStringPlaceholder, 3
		case b >= 0x80 || b == ansi.BEL || b == ansi.CAN || b == ansi.SUB:
			c.state = outsideControlString
		}
		cleaned = append(cleaned, b)
	}
	return cleaned
}
