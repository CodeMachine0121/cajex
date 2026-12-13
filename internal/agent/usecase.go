package agent

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

const (
	outputReadBytes = 32 * 1024
	// drainWindow is how long output may keep flowing after the program ended: a helper that inherited the terminal
	// would otherwise keep the agent running forever.
	drainWindow = time.Second
	// startRaceInterval is how often Stop looks again for an agent that left the Spawn Queue as it was being stopped.
	startRaceInterval = 5 * time.Millisecond
	// defaultSessionDiscoveryInterval is how often Cajex polls a session-discovering program for a new conversation id.
	defaultSessionDiscoveryInterval = 2 * time.Second
	// defaultSessionDiscoveryTimeout bounds how long Cajex polls before giving up on discovering a conversation id.
	defaultSessionDiscoveryTimeout = 10 * time.Minute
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
	// programState moves running → stop requested (or daemon stop requested), or running → ended; a program that ended
	// on its own is never counted as stopped, and a stop that reached a running program always keeps its kind.
	programState atomic.Int32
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

// AgentUseCase starts, stops, lists and watches agents. Its mutex guards the live bookkeeping and the agents' states;
// records are written after it is released, in each agent's own order (orderedRecords).
type AgentUseCase struct {
	records                  *orderedRecords
	repository               IAgentRepository
	proxy                    IProcessProxy
	projects                 IProjectReader
	preparer                 IAgentLaunchPreparer
	chooser                  IAgentProgramChooser
	folders                  IFolderProxy
	stopGracePeriod          time.Duration
	scrollbackCapacity       int
	sessionDiscoveryInterval time.Duration
	sessionDiscoveryTimeout  time.Duration
	queue                    *SpawnQueueDomain
	mutex                    sync.Mutex
	running                  map[string]*runningAgent
	// starting maps the program of an agent being launched to its agent, until it is in running (or the launch failed).
	starting map[int]string
	// resuming tracks agents currently in the middle of Resume so concurrent double-resumes are refused.
	resuming map[string]struct{}
	// lastQueuedAt guarantees strictly increasing QueuedAt timestamps so queue order survives a restart even when two
	// agents enqueue within the same clock tick.
	lastQueuedAt time.Time
	endedOutputs *EndedOutputsDomain
	// stopping is set once StopAll begins; from then on no new start is accepted.
	stopping bool
	// inFlight counts the starts accepted before stopping began and not yet registered, so StopAll can wait for them.
	inFlight sync.WaitGroup
}

// NewAgentUseCase creates the use case. chooser checks the Agent Program of a Root Agent; stopGracePeriod is how long
// a polite stop waits before forcing the end; concurrencyCap is the most live agents a project may have (0 for no
// limit).
func NewAgentUseCase(repository IAgentRepository, proxy IProcessProxy, projects IProjectReader, preparer IAgentLaunchPreparer,
	chooser IAgentProgramChooser, folders IFolderProxy, stopGracePeriod time.Duration, scrollbackCapacity, concurrencyCap int) *AgentUseCase {
	return &AgentUseCase{
		records:                  newOrderedRecords(repository),
		repository:               repository,
		proxy:                    proxy,
		projects:                 projects,
		preparer:                 preparer,
		chooser:                  chooser,
		folders:                  folders,
		stopGracePeriod:          stopGracePeriod,
		scrollbackCapacity:       scrollbackCapacity,
		sessionDiscoveryInterval: defaultSessionDiscoveryInterval,
		sessionDiscoveryTimeout:  defaultSessionDiscoveryTimeout,
		queue:                    NewSpawnQueueDomain(concurrencyCap),
		running:                  map[string]*runningAgent{},
		starting:                 map[int]string{},
		resuming:                 map[string]struct{}{},
		endedOutputs:             NewEndedOutputsDomain(KeptEndedOutputCount),
	}
}

// isStartingLocked reports whether an agent with id is currently between process start and entering u.running.
// The caller must hold u.mutex.
func (u *AgentUseCase) isStartingLocked(id string) bool {
	for _, startingID := range u.starting {
		if startingID == id {
			return true
		}
	}
	return false
}

// nextQueuedAtLocked returns a timestamp strictly after every earlier enqueue, keeping Spawn Queue order across a
// restart even when agents enqueue within the same clock tick. The caller must hold u.mutex.
func (u *AgentUseCase) nextQueuedAtLocked() time.Time {
	now := time.Now()
	if !now.After(u.lastQueuedAt) {
		now = u.lastQueuedAt.Add(time.Nanosecond)
	}
	u.lastQueuedAt = now
	return now
}

// Start runs an Agent Program as a new agent of a registered, open project, or queues it when the project is full and
// the caller allows waiting. A Root Agent's program and level are checked first (a Sub-agent's were checked by its
// spawn). A failed start records nothing. A start accepted before the Daemon began stopping returns the
// agent it started: the agent is the Daemon's to stop, and the caller may rely on it (and on what it set up for it)
// until then.
func (u *AgentUseCase) Start(ctx context.Context, dto StartAgentDto) (AgentDto, error) {
	launch := dto.Launch
	if launch == nil {
		chosen, err := u.chooser.Choose(agentprogram.ProgramChoiceDto{Program: dto.Command, PermissionLevel: dto.PermissionLevel, Root: true})
		if err != nil {
			return AgentDto{}, err
		}
		launch = &chosen
	}
	domain, err := NewAgentDomain(dto, *launch, time.Now())
	if err != nil {
		return AgentDto{}, err
	}
	u.mutex.Lock()
	if u.stopping {
		u.mutex.Unlock()
		return AgentDto{}, ErrDaemonStopping
	}
	u.inFlight.Add(1)
	u.mutex.Unlock()
	defer u.inFlight.Done()

	project, err := u.projects.Get(ctx, dto.ProjectID)
	if err != nil {
		return AgentDto{}, err
	}
	if !project.IsOpen {
		return AgentDto{}, ErrProjectNotOpen
	}
	domain.AssignProject(project.ProjectID)

	u.mutex.Lock()
	admission, err := u.queue.Admit(project.ProjectID, dto.QueueWhenFull)
	if err != nil {
		u.mutex.Unlock()
		return AgentDto{}, err
	}
	if admission == AdmissionQueue {
		if u.stopping {
			// StopAll has already drained the lines: a late arrival would stay queued through shutdown.
			u.mutex.Unlock()
			return AgentDto{}, ErrDaemonStopping
		}
		// The agent is in line before its record is written, so it keeps its place. When the record cannot be written,
		// an agent still in line leaves it and the start fails; one an exit already took out of the line goes on
		// starting (its later states are recorded) and is reported as queued.
		domain.MarkQueued(u.nextQueuedAtLocked())
		position := u.queue.Enqueue(project.ProjectID, domain)
		queued := domain.ToDto()
		queued.QueuePosition = position
		staged := u.records.stage(domain, true)
		u.mutex.Unlock()
		if err := u.records.write(ctx, staged); err != nil {
			u.mutex.Lock()
			removed := u.queue.Remove(project.ProjectID, domain.ID())
			u.mutex.Unlock()
			if removed {
				return AgentDto{}, err
			}
			slog.Error("record queued agent", "agent", domain.ID(), "error", err)
		}
		return queued, nil
	}
	u.mutex.Unlock()

	started, err := u.launch(ctx, domain, true)
	if err != nil {
		u.mutex.Lock()
		u.queue.Release(project.ProjectID)
		u.mutex.Unlock()
		return AgentDto{}, err
	}
	return started, nil
}

// launch starts the program of an admitted agent, records it (created, or updated when it waited in the queue) and
// begins following its output and its end. A project that is frozen by the time the agent is running freezes it too.
func (u *AgentUseCase) launch(ctx context.Context, domain *AgentDomain, create bool) (started AgentDto, err error) {
	additions, err := u.preparer.Prepare(ctx, domain.LaunchRequest())
	if err != nil {
		return AgentDto{}, err
	}
	domain.FixProgramSession(additions.ProgramSessionID)
	defer func() {
		if err != nil {
			// The launch files hold the agent's token: a launch that fails after they were made must not leave them.
			if releaseErr := u.preparer.Release(context.WithoutCancel(ctx), domain.LaunchRequest()); releaseErr != nil {
				slog.Error("remove agent launch files", "agent", domain.ID(), "error", releaseErr)
			}
		}
	}()
	process, err := u.proxy.Start(domain.ProcessSpecWith(additions))
	if err != nil {
		return AgentDto{}, err
	}
	// The program runs from now on: what it starts belongs to the agent even before the agent is recorded.
	u.mutex.Lock()
	u.starting[process.ProcessID()] = domain.ID()
	domain.MarkRunning()
	staged := u.records.stage(domain, create)
	u.mutex.Unlock()
	defer func() {
		u.mutex.Lock()
		delete(u.starting, process.ProcessID())
		u.mutex.Unlock()
	}()
	if err := u.records.write(ctx, staged); err != nil {
		// The program has ended by the time the start fails, so whatever the caller set up for it can be undone.
		_ = process.Signal(ProcessSignalKill)
		process.Wait()
		go func() { _ = process.Close() }()
		return AgentDto{}, err
	}

	live := &runningAgent{
		domain:     domain,
		process:    process,
		scrollback: NewScrollbackDomain(u.scrollbackCapacity),
		done:       make(chan struct{}),
	}
	u.mutex.Lock()
	u.running[domain.ID()] = live
	var frozen []stagedRecord
	if u.queue.IsFrozen(domain.ProjectID()) {
		_ = process.Signal(ProcessSignalPause)
		domain.MarkFrozen()
		frozen = append(frozen, u.records.stage(domain, false))
	}
	discover := domain.NeedsSessionDiscovery()
	launchReq := domain.LaunchRequest()
	started = domain.ToDto()
	u.mutex.Unlock()
	slog.Info("agent started", "agent", started.ID, "program", started.Program, "permission_level", started.PermissionLevel)
	u.records.writeAll(ctx, frozen, "record agent freeze")

	var cancelDiscovery context.CancelFunc
	var discoveryDone chan struct{}
	var discoverySettled atomic.Bool
	if discover {
		var discoveryCtx context.Context
		discoveryCtx, cancelDiscovery = context.WithCancel(context.Background())
		discoveryDone = make(chan struct{})
		go u.discoverSession(discoveryCtx, live, launchReq, &discoverySettled, discoveryDone)
	}

	// The pump copies the program's output into the scrollback until the output ends.
	pumped := make(chan struct{})
	go func() {
		defer close(pumped)
		buffer := make([]byte, outputReadBytes)
		for {
			count, err := process.Read(buffer)
			if count > 0 {
				live.scrollback.Write(buffer[:count])
			}
			if err != nil {
				return
			}
		}
	}()
	// The waiter records the end of the program once its output is collected; the record says exited before any
	// watcher's stream ends, and before Stop or StopAll return.
	go func() {
		code := live.process.Wait()
		reason := live.markProgramEnded()
		projectID := live.domain.ProjectID()
		// The place is free as soon as the program is over; collecting its last output must not delay the next one.
		u.mutex.Lock()
		u.queue.Release(projectID)
		u.mutex.Unlock()
		go u.startWaiting(projectID)
		select {
		case <-pumped:
		case <-time.After(drainWindow):
		}
		_ = live.process.Close()
		select {
		case <-pumped:
		case <-time.After(drainWindow):
		}

		if cancelDiscovery != nil {
			cancelDiscovery()
			<-discoveryDone
			if !discoverySettled.Load() {
				if finding, err := u.preparer.FindSession(context.Background(), launchReq); err == nil && finding.Status == SessionDiscoveryFound && finding.SessionID != "" {
					u.mutex.Lock()
					live.domain.FixProgramSession(finding.SessionID)
					u.mutex.Unlock()
				}
			}
		}

		u.mutex.Lock()
		live.domain.MarkExited(code, reason, time.Now())
		staged := u.records.stage(live.domain, false)
		u.mutex.Unlock()
		u.records.writeAll(context.Background(), []stagedRecord{staged}, "record agent exit")
		// The agent stays live until its exit is recorded, so it is never "running" in the store while unknown here.
		u.mutex.Lock()
		delete(u.running, live.domain.ID())
		u.endedOutputs.Keep(live.domain.ID(), live.scrollback)
		u.mutex.Unlock()
		live.scrollback.Close()
		// The launch files go before the end is announced, so a Stop or StopAll that returns has left nothing behind.
		if err := u.preparer.Release(context.Background(), live.domain.LaunchRequest()); err != nil {
			slog.Error("remove agent launch files", "agent", live.domain.ID(), "error", err)
		}
		close(live.done)
	}()
	return started, nil
}

// startWaiting starts the agents at the head of a project's line while it has room and is not frozen. A fresh agent
// whose program cannot start ends as "start failed"; a resuming agent whose folder disappeared or whose program cannot
// start returns to an interrupted, resumable state so the Developer can resume it again later.
func (u *AgentUseCase) startWaiting(projectID string) {
	for {
		u.mutex.Lock()
		if u.stopping {
			u.mutex.Unlock()
			return
		}
		next, found := u.queue.NextToStart(projectID)
		if !found {
			u.mutex.Unlock()
			return
		}
		u.inFlight.Add(1)
		u.mutex.Unlock()

		isResume := next.LaunchRequest().Resume
		var err error
		if isResume && !u.folders.Exists(next.WorkingDirectory()) {
			err = ErrWorkingDirectoryMissing
		} else {
			_, err = u.launch(context.Background(), next, false)
		}
		if err != nil {
			u.mutex.Lock()
			u.queue.Release(projectID)
			if isResume {
				next.MarkInterrupted(time.Now())
			} else {
				next.MarkStartFailed(time.Now())
			}
			staged := u.records.stage(next, false)
			u.mutex.Unlock()
			u.records.writeAll(context.Background(), []stagedRecord{staged}, "record agent start failure")
			slog.Error("start queued agent", "agent", next.ID(), "error", err)
		}
		u.inFlight.Done()
	}
}

// discoverSession polls a session-discovering Agent Program until its conversation id is found, marked ambiguous, the
// agent ends (ctx cancelled), or the discovery timeout expires.
func (u *AgentUseCase) discoverSession(ctx context.Context, live *runningAgent, launchReq LaunchDto, settled *atomic.Bool, done chan struct{}) {
	defer close(done)
	ticker := time.NewTicker(u.sessionDiscoveryInterval)
	defer ticker.Stop()
	deadline := time.NewTimer(u.sessionDiscoveryTimeout)
	defer deadline.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-deadline.C:
			settled.Store(true)
			return
		case <-ticker.C:
			finding, err := u.preparer.FindSession(ctx, launchReq)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				slog.Warn("discover agent session", "agent", launchReq.AgentID, "error", err)
				continue
			}
			switch finding.Status {
			case SessionDiscoveryFound:
				if finding.SessionID == "" {
					continue
				}
				u.mutex.Lock()
				live.domain.FixProgramSession(finding.SessionID)
				staged := u.records.stage(live.domain, false)
				u.mutex.Unlock()
				u.records.writeAll(context.Background(), []stagedRecord{staged}, "record agent session")
				settled.Store(true)
				return
			case SessionDiscoveryAmbiguous:
				settled.Store(true)
				return
			}
		}
	}
}
