package agent

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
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
	// lastReportSeq is the highest Session Report sequence taken during this launch (guarded by AgentUseCase.mutex).
	lastReportSeq int64
	// typing keeps one typed text and its Enter together.
	typing sync.Mutex
	// workGivenAt is when the Parent Agent last gave the agent work, by a Message or by typing, and settledSpell the
	// quiet spell nobody has to be told about any more (both guarded by AgentUseCase.mutex).
	workGivenAt, settledSpell time.Time
	// resumed is true when the program was started to go on with an earlier conversation.
	resumed bool
	// restWatch numbers the newest watch for the program to come to rest; an older one gives up (guarded by
	// AgentUseCase.mutex).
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

// AgentUseCase starts, stops, lists and watches agents. Its mutex guards the live bookkeeping and the agents' states;
// records are written after it is released, in each agent's own order (orderedRecords).
type AgentUseCase struct {
	records            *orderedRecords
	repository         IAgentRepository
	boards             IBoardRepository
	proxy              IProcessProxy
	projects           IProjectReader
	preparer           IAgentLaunchPreparer
	chooser            IAgentProgramChooser
	folders            IFolderProxy
	screens            IScreenProxy
	stopGracePeriod    time.Duration
	closerStopDelay    time.Duration
	scrollbackCapacity int
	queue              *SpawnQueueDomain
	mutex              sync.Mutex
	boardMutex         sync.Mutex
	running            map[string]*runningAgent
	// starting maps the program of an agent being launched to its agent, until it is in running (or the launch failed).
	starting map[int]string
	// resuming tracks agents currently in the middle of Resume so concurrent double-resumes are refused.
	resuming map[string]struct{}
	// lastQueuedAt guarantees strictly increasing QueuedAt timestamps so queue order survives a restart even when two
	// agents enqueue within the same clock tick.
	lastQueuedAt time.Time
	endedOutputs *EndedOutputsDomain
	endListeners []IAgentEndListener
	// activityListeners are told what decides whether an agent can be woken.
	activityListeners []IAgentActivityListener
	wakeOutlooks      IWakeOutlookReader
	// stopping is set once StopAll begins; from then on no new start is accepted.
	stopping bool
	// inFlight counts the starts accepted before stopping began and not yet registered, so StopAll can wait for them.
	inFlight sync.WaitGroup
}

// NewAgentUseCase creates the use case. chooser checks the Agent Program of a Root Agent; stopGracePeriod is how long
// a polite stop waits before forcing the end; concurrencyCap is the most live agents a project may have (0 for no
// limit).
func NewAgentUseCase(repository IAgentRepository, boards IBoardRepository, proxy IProcessProxy, projects IProjectReader, preparer IAgentLaunchPreparer,
	chooser IAgentProgramChooser, folders IFolderProxy, screens IScreenProxy, stopGracePeriod time.Duration, scrollbackCapacity, concurrencyCap int) *AgentUseCase {
	return &AgentUseCase{
		records:            newOrderedRecords(repository),
		repository:         repository,
		boards:             boards,
		proxy:              proxy,
		projects:           projects,
		preparer:           preparer,
		chooser:            chooser,
		folders:            folders,
		screens:            screens,
		stopGracePeriod:    stopGracePeriod,
		closerStopDelay:    closerStopDelay,
		scrollbackCapacity: scrollbackCapacity,
		queue:              NewSpawnQueueDomain(concurrencyCap),
		running:            map[string]*runningAgent{},
		starting:           map[int]string{},
		resuming:           map[string]struct{}{},
		endedOutputs:       NewEndedOutputsDomain(KeptEndedOutputCount),
	}
}

// AddEndListener tells the listener whenever an agent ends by itself; only the composition root calls it.
func (u *AgentUseCase) AddEndListener(listener IAgentEndListener) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.endListeners = append(u.endListeners, listener)
}

// AddActivityListener tells the listener whatever decides whether an agent can be woken; only the composition root calls
// it.
func (u *AgentUseCase) AddActivityListener(listener IAgentActivityListener) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.activityListeners = append(u.activityListeners, listener)
}

// UseWakeOutlookReader sets who tells whether agents can be woken; only the composition root calls it.
func (u *AgentUseCase) UseWakeOutlookReader(reader IWakeOutlookReader) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.wakeOutlooks = reader
}

// WakeOutlook tells whether what arrives for the agent wakes it when it is idle; nobody is woken while nothing tells.
func (u *AgentUseCase) WakeOutlook(dto AgentDto) agentprogram.WakeOutlook {
	u.mutex.Lock()
	reader := u.wakeOutlooks
	u.mutex.Unlock()
	if reader == nil {
		return agentprogram.WakeOutlookNotWoken
	}
	return reader.Outlook(dto)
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
	if strings.TrimSpace(dto.Board) != "" {
		if _, err := NewBoardNameVo(dto.Board); err != nil {
			return AgentDto{}, err
		}
	}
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
	if u.IsProjectFrozen(project.ProjectID) {
		return AgentDto{}, ErrProjectFrozen
	}
	plan, err := u.planBoard(ctx, project.ProjectID, dto.Board, dto.ParentAgentID)
	if err != nil {
		return AgentDto{}, err
	}

	u.mutex.Lock()
	admission, err := u.queue.Admit(project.ProjectID, dto.QueueWhenFull)
	u.mutex.Unlock()
	if err != nil {
		return AgentDto{}, err
	}
	if admission == AdmissionQueue {
		// Serialize Board commit + enqueue + record write under boardMutex (always acquired before mutex) so
		// CloseBoard cannot close the Board without seeing and stopping this queued agent.
		u.boardMutex.Lock()
		u.mutex.Lock()
		if u.stopping {
			u.mutex.Unlock()
			u.boardMutex.Unlock()
			return AgentDto{}, ErrDaemonStopping
		}
		admission, err = u.queue.Admit(project.ProjectID, true)
		u.mutex.Unlock()
		if err != nil {
			u.boardMutex.Unlock()
			return AgentDto{}, err
		}
		if admission == AdmissionQueue {
			boardID, boardName, createdBoardID, err := u.commitBoardLocked(ctx, project.ProjectID, plan)
			if err != nil {
				u.boardMutex.Unlock()
				return AgentDto{}, err
			}
			domain.AssignBoard(boardID)
			u.mutex.Lock()
			if u.stopping {
				u.mutex.Unlock()
				u.rollbackBoardLocked(ctx, createdBoardID)
				u.boardMutex.Unlock()
				return AgentDto{}, ErrDaemonStopping
			}
			domain.MarkQueued(u.nextQueuedAtLocked())
			position := u.queue.Enqueue(project.ProjectID, domain)
			queued := domain.ToDto()
			queued.QueuePosition = position
			queued.BoardName = boardName
			staged := u.records.stage(domain, true)
			u.mutex.Unlock()

			writeErr := u.records.write(ctx, staged)
			if writeErr != nil {
				u.mutex.Lock()
				removed := u.queue.Remove(project.ProjectID, domain.ID())
				u.mutex.Unlock()
				if removed {
					u.rollbackBoardLocked(ctx, createdBoardID)
					u.boardMutex.Unlock()
					return AgentDto{}, writeErr
				}
				slog.Error("record queued agent", "agent", domain.ID(), "error", writeErr)
			}
			u.boardMutex.Unlock()
			go u.startWaiting(project.ProjectID)
			return queued, nil
		}
		u.boardMutex.Unlock()
	}

	started, err := u.launch(ctx, domain, true, plan)
	if err != nil {
		u.mutex.Lock()
		u.queue.Release(project.ProjectID)
		u.mutex.Unlock()
		return AgentDto{}, err
	}
	return started, nil
}

// launch starts the program of an admitted agent, verifies or creates its Board and records it atomically under
// boardMutex (created, or updated when it waited in the queue), and begins following its output and its end. A project
// that is frozen by the time the agent is running freezes it too.
func (u *AgentUseCase) launch(ctx context.Context, domain *AgentDomain, create bool, plan boardPlanVo) (started AgentDto, err error) {
	request := domain.LaunchRequest()
	additions, err := u.preparer.Prepare(ctx, request)
	if err != nil {
		return AgentDto{}, err
	}
	domain.FixProgramSession(additions.ProgramSessionID)
	domain.RunBelowHost(len(additions.Host) > 0)
	defer func() {
		if err != nil {
			// The launch files hold the agent's token: a launch that fails after they were made must not leave them.
			u.releaseLaunchFiles(context.WithoutCancel(ctx), domain)
		}
	}()
	process, err := u.proxy.Start(domain.ProcessSpecWith(additions))
	if err != nil {
		return AgentDto{}, err
	}
	// The program runs from now on: register its pid immediately before taking boardMutex so calls from the new
	// process are matched to this agent even while waiting on boardMutex.
	u.mutex.Lock()
	u.starting[process.ProcessID()] = domain.ID()
	u.mutex.Unlock()
	defer func() {
		u.mutex.Lock()
		delete(u.starting, process.ProcessID())
		u.mutex.Unlock()
	}()
	killStarted := func() {
		_ = process.Signal(ProcessSignalKill)
		process.Wait()
		go func() { _ = process.Close() }()
	}

	// Commit Board + record + live registration under boardMutex so CloseBoard either closes the Board first (causing
	// commitBoardLocked to refuse with ErrBoardClosed and killing the process) or sees the recorded agent and stops it.
	u.boardMutex.Lock()
	boardID, boardName, createdBoardID, err := u.commitBoardLocked(ctx, domain.ProjectID(), plan)
	if err != nil {
		u.boardMutex.Unlock()
		killStarted()
		return AgentDto{}, err
	}
	if create {
		domain.AssignBoard(boardID)
	}
	u.mutex.Lock()
	domain.MarkRunning()
	staged := u.records.stage(domain, create)
	u.mutex.Unlock()
	if err := u.records.write(ctx, staged); err != nil {
		u.rollbackBoardLocked(ctx, createdBoardID)
		u.boardMutex.Unlock()
		// The program has ended by the time the start fails, so whatever the caller set up for it can be undone.
		killStarted()
		return AgentDto{}, err
	}

	live := &runningAgent{
		domain:     domain,
		process:    process,
		scrollback: NewScrollbackDomain(u.scrollbackCapacity),
		screen:     NewAgentScreenDomain(u.screens, domain.ID(), domain.Size()),
		resumed:    request.Resume,
		done:       make(chan struct{}),
	}
	u.mutex.Lock()
	u.running[domain.ID()] = live
	var frozen []stagedRecord
	if u.queue.IsFrozen(domain.ProjectID()) {
		_ = process.Signal(ProcessSignalPause)
		domain.MarkFrozen()
		live.screen.Freeze()
		frozen = append(frozen, u.records.stage(domain, false))
	}
	started = domain.ToDto()
	started.BoardName = boardName
	u.mutex.Unlock()
	u.boardMutex.Unlock()
	slog.Info("agent started", "agent", started.ID, "program", started.Program, "permission_level", started.PermissionLevel)
	u.records.writeAll(ctx, frozen, "record agent freeze")
	if live.resumed {
		// A resumed program goes on with nothing by itself.
		u.watchForRest(live, resumeRestPatience)
	}

	// The pump copies the program's output into the scrollback, then onto the screen, until the output ends.
	pumped := make(chan struct{})
	go func() {
		defer close(pumped)
		buffer := make([]byte, outputReadBytes)
		for {
			count, err := process.Read(buffer)
			if count > 0 {
				live.scrollback.Write(buffer[:count])
				live.screen.Write(buffer[:count])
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

		u.mutex.Lock()
		live.domain.MarkExited(code, reason, time.Now())
		staged := u.records.stage(live.domain, false)
		u.mutex.Unlock()
		u.records.writeAll(context.Background(), []stagedRecord{staged}, "record agent exit")
		live.screen.End()
		// The agent stays live until its exit is recorded, so it is never "running" in the store while unknown here.
		u.mutex.Lock()
		delete(u.running, live.domain.ID())
		u.endedOutputs.Keep(live.domain.ID(), EndedOutputVo{Scrollback: live.scrollback, Screen: live.screen})
		ended, listeners := EndedAgentDto{Agent: live.domain.ToDto(), WorkGivenAt: live.workGivenAt}, slices.Clone(u.endListeners)
		if reason != ExitReasonProcessExited || u.stopping {
			listeners = nil
		}
		activityListeners := slices.Clone(u.activityListeners)
		u.mutex.Unlock()
		for _, listener := range activityListeners {
			listener.AgentGone(live.domain.ID())
		}
		live.scrollback.Close()
		// The launch files go before the end is announced, so a Stop or StopAll that returns has left nothing behind.
		u.releaseLaunchFiles(context.Background(), live.domain)
		for _, listener := range listeners {
			listener.AgentEnded(context.Background(), ended)
		}
		close(live.done)
	}()
	return started, nil
}

// releaseLaunchFiles removes what the launch preparer made for the agent.
func (u *AgentUseCase) releaseLaunchFiles(ctx context.Context, domain *AgentDomain) {
	if err := u.preparer.Release(ctx, domain.LaunchRequest()); err != nil {
		slog.Error("remove agent launch files", "agent", domain.ID(), "error", err)
	}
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

		// A waiting agent on no Board (queued before Boards became flat) or on a closed Board never starts.
		onNoOpenBoard := next.BoardID() == ""
		if !onNoOpenBoard {
			u.boardMutex.Lock()
			_, boardErr := u.findOpenBoardLocked(context.Background(), next.BoardID())
			u.boardMutex.Unlock()
			onNoOpenBoard = errors.Is(boardErr, ErrBoardClosed)
		}
		if onNoOpenBoard {
			u.mutex.Lock()
			u.queue.Release(projectID)
			next.MarkStoppedWhileQueued(time.Now())
			staged := u.records.stage(next, false)
			u.mutex.Unlock()
			u.records.writeAll(context.Background(), []stagedRecord{staged}, "record queued agent stop on closed board")
			u.inFlight.Done()
			continue
		}

		isResume := next.LaunchRequest().Resume
		var err error
		if isResume && !u.folders.Exists(next.WorkingDirectory()) {
			err = ErrWorkingDirectoryMissing
		} else {
			_, err = u.launch(context.Background(), next, false, boardPlanVo{boardID: next.BoardID()})
		}
		if err != nil {
			u.mutex.Lock()
			u.queue.Release(projectID)
			switch {
			case errors.Is(err, ErrBoardClosed):
				next.MarkStoppedWhileQueued(time.Now())
			case isResume:
				next.MarkInterrupted(time.Now())
			default:
				next.MarkStartFailed(time.Now())
			}
			staged := u.records.stage(next, false)
			u.mutex.Unlock()
			u.records.writeAll(context.Background(), []stagedRecord{staged}, "record agent start failure")
			if !errors.Is(err, ErrBoardClosed) {
				slog.Error("start queued agent", "agent", next.ID(), "error", err)
			}
		}
		u.inFlight.Done()
	}
}
