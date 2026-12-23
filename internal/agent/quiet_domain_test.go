package agent

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestQuietDomain(t *testing.T) {
	start := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	at := func(seconds int) time.Time { return start.Add(time.Duration(seconds) * time.Second) }
	tests := []struct {
		name            string
		happen          func(quiet *QuietDomain)
		expectedQuiet   time.Duration
		expectedChanged time.Time
	}{
		{
			name:          "Success: a screen that never changed is quiet since it was opened",
			happen:        func(*QuietDomain) {},
			expectedQuiet: 120 * time.Second, expectedChanged: at(0),
		},
		{
			name:          "Success: a different screen is activity",
			happen:        func(quiet *QuietDomain) { quiet.Observe("working", at(1)) },
			expectedQuiet: 119 * time.Second, expectedChanged: at(1),
		},
		{
			name: "Success: a timer that counts up is activity",
			happen: func(quiet *QuietDomain) {
				quiet.Observe("12s", at(12))
				quiet.Observe("120s", at(120))
			},
			expectedQuiet: 0, expectedChanged: at(120),
		},
		{
			name: "Success: the same content drawn again is not activity",
			happen: func(quiet *QuietDomain) {
				quiet.Observe("done", at(10))
				quiet.Observe("done", at(60))
			},
			expectedQuiet: 110 * time.Second, expectedChanged: at(10),
		},
		{
			name: "Success: what a resize redraws is not activity",
			happen: func(quiet *QuietDomain) {
				quiet.Observe("done", at(10))
				quiet.Resize(at(60))
				quiet.Observe("do\nne", at(62))
				quiet.Observe("do\nne", at(70))
			},
			expectedQuiet: 110 * time.Second, expectedChanged: at(10),
		},
		{
			name: "Success: a change well after a resize is activity",
			happen: func(quiet *QuietDomain) {
				quiet.Resize(at(60))
				quiet.Observe("more", at(63))
			},
			expectedQuiet: 57 * time.Second, expectedChanged: at(63),
		},
		{
			name: "Success: time spent frozen does not count",
			happen: func(quiet *QuietDomain) {
				quiet.Observe("done", at(10))
				quiet.Freeze(at(20))
				quiet.Thaw(at(50))
				quiet.Freeze(at(60))
				quiet.Thaw(at(65))
			},
			expectedQuiet: 75 * time.Second, expectedChanged: at(10),
		},
		{
			name: "Success: the counting stands still while frozen",
			happen: func(quiet *QuietDomain) {
				quiet.Observe("done", at(10))
				quiet.Freeze(at(20))
			},
			expectedQuiet: 10 * time.Second, expectedChanged: at(10),
		},
		{
			name: "Success: time frozen before a change is forgotten with it",
			happen: func(quiet *QuietDomain) {
				quiet.Freeze(at(10))
				quiet.Thaw(at(40))
				quiet.Observe("again", at(100))
			},
			expectedQuiet: 20 * time.Second, expectedChanged: at(100),
		},
		{
			name: "Success: a change seen just after the freeze counts from the freeze's side of it",
			happen: func(quiet *QuietDomain) {
				quiet.Freeze(at(20))
				quiet.Observe("last words", at(21))
				quiet.Thaw(at(100))
			},
			expectedQuiet: 20 * time.Second, expectedChanged: at(21),
		},
		{
			name:          "Success: a thaw without a freeze changes nothing",
			happen:        func(quiet *QuietDomain) { quiet.Thaw(at(50)) },
			expectedQuiet: 120 * time.Second, expectedChanged: at(0),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			quiet := NewQuietDomain(start)

			tt.happen(&quiet)

			since := quiet.SpellSince(time.Time{})
			assert.Equal(t, tt.expectedChanged, since)
			assert.Equal(t, tt.expectedQuiet, quiet.QuietFor(since, at(120)))
		})
	}
}

func TestQuietDomain_CountsFromWorkGivenLater(t *testing.T) {
	start := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	at := func(seconds int) time.Time { return start.Add(time.Duration(seconds) * time.Second) }
	quiet := NewQuietDomain(start)
	quiet.Freeze(at(10))
	quiet.Thaw(at(20))
	quiet.Freeze(at(100))
	quiet.Thaw(at(160))

	tests := []struct {
		name          string
		moment        time.Time
		expectedSince time.Time
		expectedQuiet time.Duration
	}{
		{name: "work given before the last change does not count", moment: at(-5), expectedSince: at(0), expectedQuiet: 130 * time.Second},
		{name: "work given after it begins a spell", moment: at(50), expectedSince: at(50), expectedQuiet: 90 * time.Second},
		{name: "work given while frozen counts from the thaw", moment: at(130), expectedSince: at(130), expectedQuiet: 40 * time.Second},
		{name: "work given after the thaw counts whole", moment: at(170), expectedSince: at(170), expectedQuiet: 30 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			since := quiet.SpellSince(tt.moment)

			assert.Equal(t, tt.expectedSince, since)
			assert.Equal(t, tt.expectedQuiet, quiet.QuietFor(since, at(200)))
		})
	}
}
