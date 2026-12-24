package agent

import (
	"regexp"
	"time"
)

const (
	// restStillness is how long a screen must not change before its program counts as waiting: one that works moves its
	// screen several times a second.
	restStillness = 2 * time.Second
	// interruptRestPatience is how long after an interrupting key the screen may take to come to a stand. A program that
	// goes on longer was not interrupted, and a still screen then may be a question to the Developer.
	interruptRestPatience = 10 * time.Second
	// resumeRestPatience is how long a resumed program may take to show its conversation.
	resumeRestPatience = time.Minute
	// restCheckInterval is how often a screen is looked at meanwhile.
	restCheckInterval = 250 * time.Millisecond
)

// interruptKey finds the keys that interrupt a turn: Ctrl-C, and Esc on its own rather than at the beginning of another
// key's sequence; both also in the form of the extended keyboard protocol.
var interruptKey = regexp.MustCompile(`\x03|\x1b$|\x1b\[(?:27(?:;1(?::1)?)?|99;5(?::1)?)u`)
