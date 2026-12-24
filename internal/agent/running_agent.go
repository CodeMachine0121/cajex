package agent

import (
	"sync"
	"sync/atomic"
	"time"
)

const (
	programRunning int32 = iota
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

// requestStop reports whether the program was still running when the stop reached it; daemonStop distinguishes a
// Daemon stop from a Developer or spawner stop.
func (r *runningAgent) requestStop(daemonStop bool) bool {
	target := programStopRequested
	if daemonStop {
		target = programDaemonStopRequested
	}
	r.programState.CompareAndSwap(programRunning, target)
	state := r.programState.Load()
	return state == programStopRequested || state == programDaemonStopRequested
}

// markProgramEnded records that the program ended and returns the ExitReason for how it ended.
func (r *runningAgent) markProgramEnded() ExitReason {
	r.programState.CompareAndSwap(programRunning, programEnded)
	switch r.programState.Load() {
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
	return r.programState.Load() != programEnded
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
