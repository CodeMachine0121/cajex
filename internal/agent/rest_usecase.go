package agent

import (
	"context"
	"regexp"
	"slices"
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

// watchForRest tells the activity listeners when the program's screen comes to a stand from now on, for a program that
// has no hook to tell it by itself. A newer watch replaces it; so does the end of the agent or of the patience.
func (u *AgentUseCase) watchForRest(live *runningAgent, patience time.Duration) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if !live.domain.HidesIdleness() {
		return
	}
	live.restWatch++
	watch, since := live.restWatch, time.Now()
	go func() {
		ticker := time.NewTicker(restCheckInterval)
		defer ticker.Stop()
		for waited := time.Duration(0); waited < patience; {
			select {
			case <-live.done:
				return
			case <-ticker.C:
			}
			u.mutex.Lock()
			current, frozen := live.restWatch == watch, live.domain.IsFrozen()
			resting, listeners := live.domain.ToDto(), slices.Clone(u.activityListeners)
			u.mutex.Unlock()
			if !current {
				return
			}
			if frozen {
				continue
			}
			waited += restCheckInterval
			if live.screen.HasStoodStill(since, restStillness) {
				for _, listener := range listeners {
					listener.AgentCameToRest(context.Background(), resting, since)
				}
				return
			}
		}
	}()
}

// RunningProgram tells which process the agent's program is, or ErrAgentNotRunning.
func (u *AgentUseCase) RunningProgram(id string) (RunningProgramDto, error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	live, found := u.running[id]
	if !found || !live.isProgramRunning() {
		return RunningProgramDto{}, ErrAgentNotRunning
	}
	request := live.domain.LaunchRequest()
	return RunningProgramDto{
		ProcessID: live.process.ProcessID(), Executable: live.domain.command, WorkingDirectory: request.WorkingDirectory,
		Environment: request.Environment, ProgramSessionID: request.ProgramSessionID, Resumed: live.resumed,
	}, nil
}
