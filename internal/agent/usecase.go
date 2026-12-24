package agent

import (
	"context"
	"errors"
	"log/slog"
	"strings"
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

// AgentUseCase starts, stops, lists and watches agents. It coordinates the Boards (openBoards) and the agents that have not
// ended (liveAgents), which guard themselves; a lock on the Boards is always taken before one on the live agents.
type AgentUseCase struct {
	live               *liveAgents
	repository         IAgentRepository
	boards             *openBoards
	proxy              IProcessProxy
	projects           IProjectReader
	preparer           IAgentLaunchPreparer
	chooser            IAgentProgramChooser
	folders            IFolderProxy
	screens            IScreenProxy
	stopGracePeriod    time.Duration
	closerStopDelay    time.Duration
	scrollbackCapacity int
	listeners          *agentListeners
	wakeOutlooks       atomic.Pointer[IWakeOutlookReader]
}

// NewAgentUseCase creates the use case. chooser checks the Agent Program of a Root Agent; stopGracePeriod is how long
// a polite stop waits before forcing the end; concurrencyCap is the most live agents a project may have (0 for no
// limit).
func NewAgentUseCase(repository IAgentRepository, boards IBoardRepository, proxy IProcessProxy, projects IProjectReader, preparer IAgentLaunchPreparer,
	chooser IAgentProgramChooser, folders IFolderProxy, screens IScreenProxy, stopGracePeriod time.Duration, scrollbackCapacity, concurrencyCap int) *AgentUseCase {
	listeners := &agentListeners{}
	return &AgentUseCase{
		live:               newLiveAgents(repository, concurrencyCap, listeners),
		repository:         repository,
		boards:             newOpenBoards(boards, repository),
		proxy:              proxy,
		projects:           projects,
		preparer:           preparer,
		chooser:            chooser,
		folders:            folders,
		screens:            screens,
		stopGracePeriod:    stopGracePeriod,
		closerStopDelay:    closerStopDelay,
		scrollbackCapacity: scrollbackCapacity,
		listeners:          listeners,
	}
}

// AddEndListener tells the listener whenever an agent ends by itself; only the composition root calls it.
func (u *AgentUseCase) AddEndListener(listener IAgentEndListener) {
	u.listeners.AddEnd(listener)
}

// AddActivityListener tells the listener whatever decides whether an agent can be woken; only the composition root calls
// it.
func (u *AgentUseCase) AddActivityListener(listener IAgentActivityListener) {
	u.listeners.AddActivity(listener)
}

// UseWakeOutlookReader sets who tells whether agents can be woken; only the composition root calls it.
func (u *AgentUseCase) UseWakeOutlookReader(reader IWakeOutlookReader) {
	u.wakeOutlooks.Store(&reader)
}

// WakeOutlook tells whether what arrives for the agent wakes it when it is idle; nobody is woken while nothing tells.
func (u *AgentUseCase) WakeOutlook(dto AgentDto) agentprogram.WakeOutlook {
	reader := u.wakeOutlooks.Load()
	if reader == nil {
		return agentprogram.WakeOutlookNotWoken
	}
	return (*reader).Outlook(dto)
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
	u.live.mutex.Lock()
	if u.live.stopping {
		u.live.mutex.Unlock()
		return AgentDto{}, ErrDaemonStopping
	}
	u.live.inFlight.Add(1)
	u.live.mutex.Unlock()
	defer u.live.inFlight.Done()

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
	plan, err := u.boards.Plan(ctx, project.ProjectID, dto.Board, dto.ParentAgentID)
	if err != nil {
		return AgentDto{}, err
	}

	u.live.mutex.Lock()
	admission, err := u.live.queue.Admit(project.ProjectID, dto.QueueWhenFull)
	u.live.mutex.Unlock()
	if err != nil {
		return AgentDto{}, err
	}
	if admission == AdmissionQueue {
		queued := AgentDto{}
		err = u.boards.Hold(ctx, plan, func(commit func() (BoardDomain, error)) error {
			u.live.mutex.Lock()
			if u.live.stopping {
				u.live.mutex.Unlock()
				return ErrDaemonStopping
			}
			admission, err = u.live.queue.Admit(project.ProjectID, true)
			u.live.mutex.Unlock()
			if err != nil || admission == AdmissionStart {
				return err
			}
			queued, err = u.waitInLine(ctx, domain, commit)
			return err
		})
		if err != nil {
			return AgentDto{}, err
		}
		if admission == AdmissionQueue {
			go u.startWaiting(project.ProjectID)
			return queued, nil
		}
	}

	started, err := u.launch(ctx, domain, plan)
	if err != nil {
		u.live.mutex.Lock()
		u.live.queue.Release(project.ProjectID)
		u.live.mutex.Unlock()
		return AgentDto{}, err
	}
	return started, nil
}

// waitInLine puts an agent on its Board and at the end of its project's line, and records it as queued. It runs while the
// Boards are held, so closing the Board cannot miss the waiting agent. An agent that cannot be recorded leaves the line
// again and is refused with an unrecordedError.
func (u *AgentUseCase) waitInLine(ctx context.Context, domain *AgentDomain, commit func() (BoardDomain, error)) (AgentDto, error) {
	board, err := commit()
	if err != nil {
		return AgentDto{}, err
	}
	domain.AssignBoard(board.ID())
	u.live.mutex.Lock()
	if u.live.stopping {
		u.live.mutex.Unlock()
		return AgentDto{}, ErrDaemonStopping
	}
	domain.MarkQueued(u.live.queue.NextQueuedAt())
	position := u.live.queue.Enqueue(domain.ProjectID(), domain)
	queued := domain.ToDto()
	queued.QueuePosition = position
	queued.BoardName = board.Name()
	staged := u.live.records.stage(domain)
	u.live.mutex.Unlock()

	if err := u.live.records.write(ctx, staged); err != nil {
		u.live.mutex.Lock()
		removed := u.live.queue.Remove(queued.ProjectID, queued.ID)
		u.live.mutex.Unlock()
		if removed {
			return AgentDto{}, unrecordedError{cause: err}
		}
		// It was taken out of the line meanwhile and is starting.
		slog.Error("record queued agent", "agent", queued.ID, "error", err)
	}
	return queued, nil
}

// launch starts the program of an admitted agent, verifies or creates its Board and records it atomically under
// boardMutex (created, or updated when it waited in the queue), and begins following its output and its end. A project
// that is frozen by the time the agent is running freezes it too.
func (u *AgentUseCase) launch(ctx context.Context, domain *AgentDomain, plan boardPlanVo) (started AgentDto, err error) {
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
	u.live.mutex.Lock()
	u.live.starting[process.ProcessID()] = domain.ID()
	u.live.mutex.Unlock()
	defer func() {
		u.live.mutex.Lock()
		delete(u.live.starting, process.ProcessID())
		u.live.mutex.Unlock()
	}()

	live := &runningAgent{
		domain:     domain,
		process:    process,
		scrollback: NewScrollbackDomain(u.scrollbackCapacity),
		resumed:    request.Resume,
		done:       make(chan struct{}),
	}
	frozen := []stagedRecord{}
	err = u.boards.Hold(ctx, plan, func(commit func() (BoardDomain, error)) error {
		board, err := commit()
		if err != nil {
			return err
		}
		domain.AssignBoard(board.ID())
		u.live.mutex.Lock()
		domain.MarkRunning()
		staged := u.live.records.stage(domain)
		u.live.mutex.Unlock()
		if err := u.live.records.write(ctx, staged); err != nil {
			return err
		}
		live.screen = NewAgentScreenDomain(u.screens, domain.ID(), domain.Size())
		u.live.mutex.Lock()
		defer u.live.mutex.Unlock()
		u.live.running[domain.ID()] = live
		if u.live.queue.IsFrozen(domain.ProjectID()) {
			live.Pause()
			frozen = append(frozen, u.live.records.stage(domain))
		}
		started = domain.ToDto()
		started.BoardName = board.Name()
		return nil
	})
	if err != nil {
		// The program has ended by the time the start fails, so whatever the caller set up for it can be undone.
		_ = process.Signal(ProcessSignalKill)
		process.Wait()
		go func() { _ = process.Close() }()
		return AgentDto{}, err
	}
	slog.Info("agent started", "agent", started.ID, "program", started.Program, "permission_level", started.PermissionLevel)
	u.live.records.writeAll(ctx, frozen, "record agent freeze")
	if live.resumed {
		// A resumed program goes on with nothing by itself.
		u.live.WatchForRest(live, resumeRestPatience)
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
		u.live.mutex.Lock()
		u.live.queue.Release(projectID)
		u.live.mutex.Unlock()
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

		u.live.mutex.Lock()
		live.domain.MarkExited(code, reason, time.Now())
		staged := u.live.records.stage(live.domain)
		u.live.mutex.Unlock()
		u.live.records.writeAll(context.Background(), []stagedRecord{staged}, "record agent exit")
		live.screen.End()
		// The agent stays live until its exit is recorded, so it is never "running" in the store while unknown here.
		u.live.mutex.Lock()
		delete(u.live.running, live.domain.ID())
		u.live.endedOutputs.Keep(live.domain.ID(), EndedOutputVo{Scrollback: live.scrollback, Screen: live.screen})
		ended := EndedAgentDto{Agent: live.domain.ToDto(), WorkGivenAt: live.workGivenAt}
		byItself := reason == ExitReasonProcessExited && !u.live.stopping
		u.live.mutex.Unlock()
		u.listeners.Gone(live.domain.ID())
		live.scrollback.Close()
		// The launch files go before the end is announced, so a Stop or StopAll that returns has left nothing behind.
		u.releaseLaunchFiles(context.Background(), live.domain)
		if byItself {
			u.listeners.Ended(context.Background(), ended)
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
		u.live.mutex.Lock()
		if u.live.stopping {
			u.live.mutex.Unlock()
			return
		}
		next, found := u.live.queue.NextToStart(projectID)
		if !found {
			u.live.mutex.Unlock()
			return
		}
		u.live.inFlight.Add(1)
		u.live.mutex.Unlock()

		// A waiting agent on no Board (queued before Boards became flat) or on a closed Board never starts.
		onNoOpenBoard := next.BoardID() == ""
		if !onNoOpenBoard {
			_, boardErr := u.boards.Find(context.Background(), next.BoardID())
			onNoOpenBoard = errors.Is(boardErr, ErrBoardClosed)
		}
		if onNoOpenBoard {
			u.live.mutex.Lock()
			u.live.queue.Release(projectID)
			next.MarkStoppedWhileQueued(time.Now())
			staged := u.live.records.stage(next)
			u.live.mutex.Unlock()
			u.live.records.writeAll(context.Background(), []stagedRecord{staged}, "record queued agent stop on closed board")
			u.live.inFlight.Done()
			continue
		}

		isResume := next.LaunchRequest().Resume
		var err error
		if isResume && !u.folders.Exists(next.WorkingDirectory()) {
			err = ErrWorkingDirectoryMissing
		} else {
			_, err = u.launch(context.Background(), next, boardPlanVo{projectID: projectID, boardID: next.BoardID()})
		}
		if err != nil {
			u.live.mutex.Lock()
			u.live.queue.Release(projectID)
			switch {
			case errors.Is(err, ErrBoardClosed):
				next.MarkStoppedWhileQueued(time.Now())
			case isResume:
				next.MarkInterrupted(time.Now())
			default:
				next.MarkStartFailed(time.Now())
			}
			staged := u.live.records.stage(next)
			u.live.mutex.Unlock()
			u.live.records.writeAll(context.Background(), []stagedRecord{staged}, "record agent start failure")
			if !errors.Is(err, ErrBoardClosed) {
				slog.Error("start queued agent", "agent", next.ID(), "error", err)
			}
		}
		u.live.inFlight.Done()
	}
}
