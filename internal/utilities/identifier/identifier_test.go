package identifier

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNew(t *testing.T) {
	tests := []struct {
		name      string
		prefix    string
		byteCount int
		want      string
	}{
		{name: "prefix and random part", prefix: "wt-", byteCount: 4, want: `^wt-[0-9a-f]{8}$`},
		{name: "no prefix", byteCount: 6, want: `^[0-9a-f]{12}$`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			first, second := New(tt.prefix, tt.byteCount), New(tt.prefix, tt.byteCount)

			assert.Regexp(t, tt.want, first)
			assert.Regexp(t, tt.want, second)
			assert.NotEqual(t, first, second)
		})
	}
}
