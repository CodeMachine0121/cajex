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

// startRaceInterval is how often Stop looks again for an agent that left the Spawn Queue as it was being stopped.
const startRaceInterval = 5 * time.Millisecond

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
	program := dto.Launch
	if program == nil {
		chosen, err := u.chooser.Choose(agentprogram.ProgramChoiceDto{Program: dto.Command, PermissionLevel: dto.PermissionLevel, Root: true})
		if err != nil {
			return AgentDto{}, err
		}
		program = &chosen
	}
	domain, err := NewAgentDomain(dto, *program, time.Now())
	if err != nil {
		return AgentDto{}, err
	}
	done, err := u.live.Accept()
	if err != nil {
		return AgentDto{}, err
	}
	defer done()

	owner, err := u.projects.Get(ctx, dto.ProjectID)
	if err != nil {
		return AgentDto{}, err
	}
	if !owner.IsOpen {
		return AgentDto{}, ErrProjectNotOpen
	}
	domain.AssignProject(owner.ProjectID)
	if u.IsProjectFrozen(owner.ProjectID) {
		return AgentDto{}, ErrProjectFrozen
	}
	plan, err := u.boards.Plan(ctx, owner.ProjectID, dto.Board, dto.ParentAgentID)
	if err != nil {
		return AgentDto{}, err
	}

	admit := u.live.AdmitNow
	if dto.QueueWhenFull {
		admit = u.live.Admit
	}
	admission, err := admit(owner.ProjectID)
	if err != nil {
		return AgentDto{}, err
	}
	if admission == AdmissionQueue {
		queued := AgentDto{}
		err = u.boards.Hold(ctx, plan, func(commit func() (BoardDomain, error)) error {
			// No Board is opened for an agent that need not wait any more.
			if admission, err = u.live.AdmitAgain(owner.ProjectID); err != nil || admission == AdmissionStart {
				return err
			}
			queued, err = u.waitInLine(ctx, domain, commit)
			return err
		})
		if err != nil {
			return AgentDto{}, err
		}
		if admission == AdmissionQueue {
			go u.startWaiting(owner.ProjectID)
			return queued, nil
		}
	}

	started, err := u.launch(ctx, domain, plan)
	if err != nil {
		u.live.Release(owner.ProjectID)
		return AgentDto{}, err
	}
	return started, nil
}

// waitInLine puts an agent on its Board and at the end of its project's line. It runs while the Boards are held, so
// closing the Board cannot miss the waiting agent.
func (u *AgentUseCase) waitInLine(ctx context.Context, domain *AgentDomain, commit func() (BoardDomain, error)) (AgentDto, error) {
	board, err := commit()
	if err != nil {
		return AgentDto{}, err
	}
	domain.AssignBoard(board.ID())
	queued, err := u.live.JoinLine(ctx, domain)
	queued.BoardName = board.Name()
	return queued, err
}

// launch starts the program of an admitted agent, puts the agent on its Board, records it as running and follows its
// output and its end. A project that is frozen by the time the agent is running freezes it too.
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
	// The program runs from now on, and may call before the Boards are free.
	defer u.live.Announce(process.ProcessID(), domain.ID())()

	live, recordFreeze := (*runningAgent)(nil), func(context.Context) {}
	err = u.boards.Hold(ctx, plan, func(commit func() (BoardDomain, error)) error {
		board, err := commit()
		if err != nil {
			return err
		}
		domain.AssignBoard(board.ID())
		if err := u.live.Change(ctx, domain, domain.MarkRunning); err != nil {
			return err
		}
		live = newRunningAgent(domain, process, u.screens, u.scrollbackCapacity, request.Resume)
		started, recordFreeze = u.live.Enter(live)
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
	recordFreeze(ctx)
	if live.resumed {
		// A resumed program goes on with nothing by itself.
		u.live.WatchForRest(live, resumeRestPatience)
	}

	go live.CollectOutput()
	// The record says exited before any watcher's stream ends, and before Stop or StopAll return.
	go func() {
		defer close(live.done)
		exit := u.live.AwaitProgramEnd(live)
		go u.startWaiting(domain.ProjectID())
		ended, byItself := u.live.Retire(live, exit)
		// The launch files go before the end is announced, so a Stop or StopAll that returns has left nothing behind.
		u.releaseLaunchFiles(context.Background(), domain)
		if byItself {
			u.listeners.Ended(context.Background(), ended)
		}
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
		next, done, found := u.live.TakeNext(projectID)
		if !found {
			return
		}
		isResume := next.LaunchRequest().Resume // a fresh agent gets its conversation only when it is launched
		_, err := u.boards.Find(context.Background(), next.BoardID())
		switch {
		case errors.Is(err, ErrBoardClosed):
			// A waiting agent on a closed Board, or on none, never starts.
		case isResume && !u.folders.Exists(next.WorkingDirectory()):
			err = ErrWorkingDirectoryMissing
		default:
			// Launching looks the Board up again, so a lookup that failed just now does not matter.
			_, err = u.launch(context.Background(), next, boardPlanVo{projectID: projectID, boardID: next.BoardID()})
		}
		switch {
		case errors.Is(err, ErrBoardClosed):
			u.live.AbandonStart(context.Background(), next, next.MarkStoppedWhileQueued)
		case err != nil && isResume:
			u.live.AbandonStart(context.Background(), next, next.MarkInterrupted)
		case err != nil:
			u.live.AbandonStart(context.Background(), next, next.MarkStartFailed)
		}
		if err != nil && !errors.Is(err, ErrBoardClosed) {
			slog.Error("start queued agent", "agent", next.ID(), "error", err)
		}
		done()
	}
}
