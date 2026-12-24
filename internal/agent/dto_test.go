package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestProcessSpecDto_EnvironmentOver(t *testing.T) {
	tests := []struct {
		name     string
		extras   map[string]string
		base     []string
		expected []string
	}{
		{name: "Success: extra settings come last, by name", extras: map[string]string{"B": "2", "A": "1"}, base: []string{"HOME=/h"}, expected: []string{"HOME=/h", "A=1", "B=2"}},
		{name: "Success: an extra setting wins in the place of the one it replaces", extras: map[string]string{"TERM": "dumb"}, base: []string{"TERM=xterm", "HOME=/h"}, expected: []string{"TERM=dumb", "HOME=/h"}},
		{name: "Success: an empty extra setting takes its name out", extras: map[string]string{"SECRET": ""}, base: []string{"SECRET=x", "HOME=/h"}, expected: []string{"HOME=/h"}},
		{name: "Edge: the last of a repeated name counts, once", base: []string{"A=1", "A=2=3"}, expected: []string{"A=2=3"}},
		{name: "Edge: an empty setting of the base stays", base: []string{"A="}, expected: []string{"A="}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, ProcessSpecDto{Environment: tt.extras}.EnvironmentOver(tt.base))
		})
	}
}
