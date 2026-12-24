package daemon

import "context"

// IStopRequester asks the running Daemon to begin its stop. It returns at once; the stop runs in the background.
type IStopRequester interface {
	RequestStop()
}

// IDaemonControlProxy reaches a Daemon through its socket. Without a Daemon listening there the error is
// ErrDaemonUnreachable, with one whose answer broke off ErrDaemonConnectionLost; a refusal is a domain error carrying the
// Daemon's reason.
type IDaemonControlProxy interface {
	// Check asks the Daemon for a Health Check; nil means it answered, and processID is the answering Daemon's process.
	Check(ctx context.Context, socketPath string) (processID int, err error)
	// StopDaemon asks the Daemon to stop and returns its process id.
	StopDaemon(ctx context.Context, socketPath string) (processID int, err error)
}

// IDetachedProcessProxy starts programs detached from the starting terminal and probes processes.
type IDetachedProcessProxy interface {
	// Start starts the program in a session of its own, input from nowhere, output appended to the log.
	Start(launch DetachedLaunchVo) (IDetachedProcess, error)
	// IsAlive says whether the process still exists.
	IsAlive(processID int) bool
}

// IDetachedProcess is one started detached program. It is reaped in the background, so it never lingers once ended.
type IDetachedProcess interface {
	ProcessID() int
	// Exited delivers the exit code once the program has ended (128 plus the signal when a signal ended it).
	Exited() <-chan int
	// NewOutput is what was written to the log since this start.
	NewOutput() string
	// Terminate asks the program to end.
	Terminate()
	// Kill ends the program by force.
	Kill()
}
