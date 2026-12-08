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
		{name: "nothing typed forwards nothing", keystrokes: nil, expectedForward: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			forward, detached := NewKeystrokeFilterDomain().Filter(tt.keystrokes)

			assert.Equal(t, tt.expectedForward, forward)
			assert.Equal(t, tt.expectedDetach, detached)
		})
	}
}
