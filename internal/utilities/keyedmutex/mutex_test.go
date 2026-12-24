package keyedmutex

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMutex_OneAtATimePerKey(t *testing.T) {
	locks := Mutex{}
	// Counted without any other protection: the race detector and the sums tell when two were in at once.
	counts := map[string]*int{"a": new(int), "b": new(int)}

	var group sync.WaitGroup
	for key, count := range counts {
		for range 50 {
			group.Go(func() {
				defer locks.Lock(key)()
				*count++
			})
		}
	}
	group.Wait()

	assert.Equal(t, 50, *counts["a"])
	assert.Equal(t, 50, *counts["b"])
}

func TestMutex_AnotherKeyDoesNotWait(t *testing.T) {
	locks := Mutex{}
	unlockA := locks.Lock("a")
	defer unlockA()

	entered := make(chan struct{})
	go func() {
		defer locks.Lock("b")()
		close(entered)
	}()

	<-entered
}
