package page

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestKeyPauseDomain(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		drive    func(pause *KeyPauseDomain, wait func(time.Duration))
		expected bool
	}{
		{"No pause runs at first", func(*KeyPauseDomain, func(time.Duration)) {}, false},
		{"It runs for less than its length", func(pause *KeyPauseDomain, wait func(time.Duration)) {
			pause.Begin()
			wait(KeyPauseLength - time.Millisecond)
		}, true},
		{"It ends after its length", func(pause *KeyPauseDomain, wait func(time.Duration)) {
			pause.Begin()
			wait(KeyPauseLength)
		}, false},
		{"Beginning it again starts the whole length again", func(pause *KeyPauseDomain, wait func(time.Duration)) {
			pause.Begin()
			wait(KeyPauseLength - time.Millisecond)
			pause.Begin()
			wait(KeyPauseLength - time.Millisecond)
		}, true},
		{"Ended early, keys count at once", func(pause *KeyPauseDomain, _ func(time.Duration)) {
			pause.Begin()
			pause.End()
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := now
			pause := NewKeyPauseDomain(func() time.Time { return clock })

			tt.drive(pause, func(length time.Duration) { clock = clock.Add(length) })

			assert.Equal(t, tt.expected, pause.IsRunning())
		})
	}
}
