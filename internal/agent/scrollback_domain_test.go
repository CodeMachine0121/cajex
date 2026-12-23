package agent

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestScrollbackDomain_KeepsTheNewestOutput(t *testing.T) {
	tests := []struct {
		name     string
		capacity int
		writes   []string
		expected string
	}{
		{name: "Success: everything fits", capacity: 10, writes: []string{"abc", "def"}, expected: "abcdef"},
		{name: "Success: exactly full", capacity: 6, writes: []string{"abc", "def"}, expected: "abcdef"},
		{name: "Success: oldest bytes dropped past capacity", capacity: 6, writes: []string{"abcd", "efgh"}, expected: "cdefgh"},
		{name: "Success: wraps repeatedly", capacity: 4, writes: []string{"ab", "cd", "ef", "g"}, expected: "defg"},
		{name: "Success: one write larger than capacity", capacity: 4, writes: []string{"ab", "cdefghij"}, expected: "ghij"},
		{name: "Success: empty", capacity: 4, writes: nil, expected: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scrollback := NewScrollbackDomain(tt.capacity)
			for _, chunk := range tt.writes {
				scrollback.Write([]byte(chunk))
			}
			replay, watcher := scrollback.Watch()
			defer watcher.Stop()
			assert.Equal(t, tt.expected, string(replay))
		})
	}
}

func TestScrollbackDomain_WatchersSeeReplayThenLiveOutput(t *testing.T) {
	scrollback := NewScrollbackDomain(100)
	scrollback.Write([]byte("ready"))

	replay, first := scrollback.Watch()
	_, second := scrollback.Watch()
	assert.Equal(t, "ready", string(replay))

	scrollback.Write([]byte("next"))
	assert.Equal(t, "next", string(<-first.Output()))
	assert.Equal(t, "next", string(<-second.Output()))

	second.Stop()
	_, open := <-second.Output()
	assert.False(t, open, "a stopped watcher's output ends")
	scrollback.Write([]byte("more"))
	assert.Equal(t, "more", string(<-first.Output()), "the other watcher is unaffected")

	scrollback.Close()
	_, open = <-first.Output()
	assert.False(t, open)
	assert.NoError(t, first.Err())
	first.Stop()
}

func TestScrollbackDomain_WatchAfterCloseReplaysAndEnds(t *testing.T) {
	scrollback := NewScrollbackDomain(100)
	scrollback.Write([]byte("bye"))
	scrollback.Close()
	scrollback.Close()
	scrollback.Write([]byte("ignored"))

	replay, watcher := scrollback.Watch()
	assert.Equal(t, "bye", string(replay))
	_, open := <-watcher.Output()
	assert.False(t, open)
	assert.NoError(t, watcher.Err())
}

func TestScrollbackDomain_SlowWatcherIsDroppedWithoutHurtingOthers(t *testing.T) {
	scrollback := NewScrollbackDomain(1 << 20)
	_, slow := scrollback.Watch()
	_, quick := scrollback.Watch()

	for range watcherBufferChunks + 1 {
		scrollback.Write([]byte("x"))
		<-quick.Output()
	}

	assert.ErrorIs(t, slow.Err(), ErrWatcherTooSlow)
	for range watcherBufferChunks {
		<-slow.Output()
	}
	_, open := <-slow.Output()
	assert.False(t, open)
	scrollback.Write([]byte("y"))
	assert.Equal(t, "y", string(<-quick.Output()))
}

func TestEndedOutputsDomain(t *testing.T) {
	scrollbackWith := func(text string) EndedOutputVo {
		scrollback := NewScrollbackDomain(64)
		scrollback.Write([]byte(text))
		return EndedOutputVo{Scrollback: scrollback}
	}
	tests := []struct {
		name         string
		endedAfterA  int
		keptAgain    bool
		expectedKept bool
	}{
		{name: "Success: the only ended agent keeps its output", endedAfterA: 0, expectedKept: true},
		{name: "Success: the 20th most recently ended agent keeps its output", endedAfterA: 19, expectedKept: true},
		{name: "Success: the 21st most recently ended agent has lost its output", endedAfterA: 20, expectedKept: false},
		{name: "Success: keeping an agent again makes it the most recent", endedAfterA: 19, keptAgain: true, expectedKept: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outputs := NewEndedOutputsDomain(KeptEndedOutputCount)
			outputs.Keep("A", scrollbackWith("hello"))
			for index := range tt.endedAfterA {
				outputs.Keep(fmt.Sprintf("other-%d", index), scrollbackWith("other"))
			}
			if tt.keptAgain {
				outputs.Keep("A", scrollbackWith("hello"))
				outputs.Keep("one-more", scrollbackWith("other"))
			}

			kept, found := outputs.Find("A")

			assert.Equal(t, tt.expectedKept, found)
			if tt.expectedKept {
				replay, _ := kept.Scrollback.Watch()
				assert.Equal(t, "hello", string(replay))
			}
		})
	}

	t.Run("Success: the bound is 20", func(t *testing.T) {
		assert.Equal(t, 20, KeptEndedOutputCount)
	})
}
