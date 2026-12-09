package attach

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestKeystrokeFilterDomain_Filter(t *testing.T) {
	tests := []struct {
		name            string
		keystrokes      []byte
		expectedForward []byte
		expectedDetach  bool
	}{
		{name: "ordinary keys are all forwarded", keystrokes: []byte("hello\r"), expectedForward: []byte("hello\r")},
		{name: "ctrl+c is forwarded to the agent", keystrokes: []byte{0x03}, expectedForward: []byte{0x03}},
		{name: "ctrl+] alone detaches", keystrokes: []byte{0x1d}, expectedForward: []byte{}, expectedDetach: true},
		{name: "keys before ctrl+] are forwarded and the rest is dropped", keystrokes: []byte("ab\x1dcd"), expectedForward: []byte("ab"), expectedDetach: true},
		{name: "nothing typed forwards nothing", keystrokes: nil, expectedForward: []byte{}},
		{name: "ctrl+] in the kitty form detaches", keystrokes: []byte("\x1b[93;5u"), expectedForward: []byte{}, expectedDetach: true},
		{name: "kitty form with an event type and lock modifiers detaches", keystrokes: []byte("\x1b[93;69:1u"), expectedForward: []byte{}, expectedDetach: true},
		{name: "kitty form with alternate key codes detaches", keystrokes: []byte("\x1b[93:93;5u"), expectedForward: []byte{}, expectedDetach: true},
		{name: "ctrl+] in the modifyOtherKeys form detaches", keystrokes: []byte("\x1b[27;5;93~"), expectedForward: []byte{}, expectedDetach: true},
		{name: "keys before a kitty ctrl+] are forwarded", keystrokes: []byte("hi\x1b[93;5ujunk"), expectedForward: []byte("hi"), expectedDetach: true},
		{name: "the release of kitty ctrl+] is swallowed", keystrokes: []byte("a\x1b[93;5:3ub"), expectedForward: []byte("ab")},
		{name: "kitty ] without ctrl is forwarded", keystrokes: []byte("\x1b[93u"), expectedForward: []byte("\x1b[93u")},
		{name: "kitty ctrl+shift+] is forwarded", keystrokes: []byte("\x1b[93;6u"), expectedForward: []byte("\x1b[93;6u")},
		{name: "kitty shift+a reaches the agent unchanged", keystrokes: []byte("hi\x1b[97;2u"), expectedForward: []byte("hi\x1b[97;2u")},
		{name: "modifyOtherKeys of another key is forwarded", keystrokes: []byte("\x1b[27;5;103~"), expectedForward: []byte("\x1b[27;5;103~")},
		{name: "a function key sequence is forwarded", keystrokes: []byte("\x1b[15~"), expectedForward: []byte("\x1b[15~")},
		{name: "an arrow key is forwarded", keystrokes: []byte("\x1b[A"), expectedForward: []byte("\x1b[A")},
		{name: "ctrl+] right after escape and bracket in one read still detaches", keystrokes: []byte("\x1b[\x1d"), expectedForward: []byte("\x1b["), expectedDetach: true},
		{name: "ctrl+] in the middle of an unfinished kitty sequence still detaches", keystrokes: []byte("\x1b[93;\x1dzzz"), expectedForward: []byte("\x1b[93;"), expectedDetach: true},
		{name: "a lone escape is forwarded at once", keystrokes: []byte("\x1b"), expectedForward: []byte("\x1b")},
		{name: "an escape followed by another key is forwarded", keystrokes: []byte("\x1bx"), expectedForward: []byte("\x1bx")},
		{name: "a very long unfinished sequence is forwarded instead of held back", keystrokes: append([]byte("\x1b["), make40Digits()...), expectedForward: append([]byte("\x1b["), make40Digits()...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			forward, detached := NewKeystrokeFilterDomain().Filter(tt.keystrokes)

			assert.Equal(t, tt.expectedForward, forward)
			assert.Equal(t, tt.expectedDetach, detached)
		})
	}
}

func make40Digits() []byte {
	digits := make([]byte, 40)
	for index := range digits {
		digits[index] = '1'
	}
	return digits
}

func TestKeystrokeFilterDomain_Filter_SplitReads(t *testing.T) {
	tests := []struct {
		name            string
		reads           []string
		expectedForward []string
		expectedDetach  []bool
	}{
		{
			name:            "the kitty form arriving in two parts detaches on the second",
			reads:           []string{"\x1b[93;", "5u"},
			expectedForward: []string{"", ""},
			expectedDetach:  []bool{false, true},
		},
		{
			name:            "a bare introducer is held back until the sequence is complete",
			reads:           []string{"x\x1b[", "27;5;93~"},
			expectedForward: []string{"x", ""},
			expectedDetach:  []bool{false, true},
		},
		{
			name:            "a held back sequence that is not the detach key is forwarded once complete",
			reads:           []string{"\x1b[97;", "2uz"},
			expectedForward: []string{"", "\x1b[97;2uz"},
			expectedDetach:  []bool{false, false},
		},
		{
			name:            "ctrl+] after a held escape and bracket detaches and the held bytes are forwarded",
			reads:           []string{"\x1b[", "\x1d"},
			expectedForward: []string{"", "\x1b["},
			expectedDetach:  []bool{false, true},
		},
		{
			name:            "ctrl+] after a held partial kitty sequence detaches and the held bytes are forwarded",
			reads:           []string{"\x1b[93;", "\x1d"},
			expectedForward: []string{"", "\x1b[93;"},
			expectedDetach:  []bool{false, true},
		},
		{
			name:            "three parts still detach",
			reads:           []string{"\x1b[", "93", ";5u"},
			expectedForward: []string{"", "", ""},
			expectedDetach:  []bool{false, false, true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filter := NewKeystrokeFilterDomain()
			for index, read := range tt.reads {
				forward, detached := filter.Filter([]byte(read))

				assert.Equal(t, tt.expectedForward[index], string(forward), "read %d", index)
				assert.Equal(t, tt.expectedDetach[index], detached, "read %d", index)
			}
		})
	}
}
