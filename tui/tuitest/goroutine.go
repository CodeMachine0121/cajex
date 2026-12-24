package tuitest

import (
	"bytes"
	"runtime"
)

// goroutineVo is a goroutine by the start of its heading in a stack dump: "goroutine 12 [".
type goroutineVo struct {
	heading []byte
}

// currentGoroutine is the goroutine that calls it.
func currentGoroutine() goroutineVo {
	stack := make([]byte, 64)
	stack = stack[:runtime.Stack(stack, false)]
	return goroutineVo{heading: stack[:bytes.IndexByte(stack, '[')+1]}
}

// IsWaiting reports whether the goroutine is blocked until something happens elsewhere: a timer, a channel. One that
// works, or has work and no processor yet, is not.
func (g goroutineVo) IsWaiting() bool {
	stacks := make([]byte, 1<<20)
	length := runtime.Stack(stacks, true)
	for length == len(stacks) {
		stacks = make([]byte, 2*len(stacks))
		length = runtime.Stack(stacks, true)
	}
	_, state, found := bytes.Cut(append([]byte("\n"), stacks[:length]...), append([]byte("\n"), g.heading...))
	if !found {
		return false
	}
	for _, waiting := range []string{"select", "chan receive", "sleep"} {
		if bytes.HasPrefix(state, []byte(waiting)) {
			return true
		}
	}
	return false
}
