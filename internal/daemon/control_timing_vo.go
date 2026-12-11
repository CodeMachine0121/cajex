package daemon

import "time"

// ControlTimingVo bounds starting and stopping a Daemon.
type ControlTimingVo struct {
	// StartLimit is how long a new Daemon has to answer a Health Check.
	StartLimit time.Duration
	// StopLimit is how long a Daemon asked to stop has to end.
	StopLimit time.Duration
	// KillGrace is how long a Daemon told to terminate has before it is killed.
	KillGrace time.Duration
	// PollInterval is the time between two looks.
	PollInterval time.Duration
}
