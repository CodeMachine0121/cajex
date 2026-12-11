package launch

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOptions_Without(t *testing.T) {
	tests := []struct {
		name     string
		options  Options
		expected Options
	}{
		{name: "Success: an option and its value go", options: Options{"--model", "opus", "--verbose"}, expected: Options{"--verbose"}},
		{name: "Success: an option written with its value goes", options: Options{"-m=o4", "--verbose", "--model=x"}, expected: Options{"--verbose"}},
		{name: "Edge: an option at the very end goes alone", options: Options{"--verbose", "-m"}, expected: Options{"--verbose"}},
		{name: "Edge: a longer option sharing the name's start stays", options: Options{"--models", "a"}, expected: Options{"--models", "a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.options.Without("-m", "--model"))
		})
	}
}
