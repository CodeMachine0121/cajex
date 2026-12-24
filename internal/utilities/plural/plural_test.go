package plural

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCount(t *testing.T) {
	tests := []struct {
		name     string
		count    int
		expected string
	}{
		{name: "none", count: 0, expected: "0 files changed"},
		{name: "one", count: 1, expected: "1 file changed"},
		{name: "many", count: 2, expected: "2 files changed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, Count(tt.count, "file changed", "files changed"))
		})
	}
}
