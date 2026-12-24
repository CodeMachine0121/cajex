package agent

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// programState is how far an agent's program is on its way to its end.
type programState int32

const (
	programRunning programState = iota
	programStopRequested
	programDaemonStopRequested
	programEnded
)

// runningAgent is the live bookkeeping of one agent that has not exited yet.
type runningAgent struct {
	domain     *AgentDomain
	process    IRunningProcess
	scrollback *ScrollbackDomain
	screen     *AgentScreenDomain
	// programState moves running → stop requested (or daemon stop requested), or running → ended; a program that ended
	// on its own is never counted as stopped, and a stop that reached a running program always keeps its kind.
	programState atomic.Int32
	// lastReportSeq is the highest Session Report sequence taken during this launch (guarded by liveAgents.mutex).
	lastReportSeq int64
	// typing keeps one typed text and its Enter together.
	typing sync.Mutex
	// workGivenAt is when the Parent Agent last gave the agent work, by a Message or by typing, and settledSpell the
	// quiet spell nobody has to be told about any more (both guarded by liveAgents.mutex).
	workGivenAt, settledSpell time.Time
	// resumed is true when the program was started to go on with an earlier conversation.
	resumed bool
	// restWatch numbers the newest watch for the program to come to rest; an older one gives up (guarded by
	// liveAgents.mutex).
	restWatch int
	// done is closed once the exit has been recorded.
	done chan struct{}
}

// RequestStop reports whether the program was still running when a stop reached it; the first stop decides which kind it
// is: programStopRequested for one by the Developer or an agent, programDaemonStopRequested for the Daemon's own.
func (r *runningAgent) RequestStop(kind programState) bool {
	r.programState.CompareAndSwap(int32(programRunning), int32(kind))
	return programState(r.programState.Load()) != programEnded
}

// markProgramEnded records that the program ended and returns the ExitReason for how it ended.
func (r *runningAgent) markProgramEnded() ExitReason {
	r.programState.CompareAndSwap(int32(programRunning), int32(programEnded))
	switch programState(r.programState.Load()) {
	case programDaemonStopRequested:
		return ExitReasonDaemonStopped
	case programStopRequested:
		return ExitReasonStopped
	default:
		return ExitReasonProcessExited
	}
}

// isProgramRunning reports whether the program can still take input.
func (r *runningAgent) isProgramRunning() bool {
	return programState(r.programState.Load()) != programEnded
}

// Pause stops the program in its tracks. The caller holds the lock that guards the agent's state.
func (r *runningAgent) Pause() {
	_ = r.process.Signal(ProcessSignalPause)
	r.domain.MarkFrozen()
	r.screen.Freeze()
}

// Continue lets a paused program run again. The caller holds the lock that guards the agent's state.
func (r *runningAgent) Continue() {
	_ = r.process.Signal(ProcessSignalResume)
	r.domain.MarkThawed()
	r.screen.Thaw()
}

// AwaitEnd returns once the exit of an agent that was asked to end is recorded; the program is forced to end after the
// grace period, or when ctx ends.
func (r *runningAgent) AwaitEnd(ctx context.Context, gracePeriod time.Duration) {
	select {
	case <-r.done:
		return
	case <-time.After(gracePeriod):
	case <-ctx.Done():
	}
	select {
	case <-r.done:
	default:
		_ = r.process.Signal(ProcessSignalKill)
		<-r.done
	}
}
