package agent

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

const (
	outputReadBytes = 32 * 1024
	// drainWindow is how long output may keep flowing after the program ended: a helper that inherited the terminal
	// would otherwise keep the agent running forever.
	drainWindow = time.Second
)

const (
	programRunning int32 = iota
	programStopRequested
	programEnded
)

// runningAgent is the live bookkeeping of one agent that has not exited yet.
type runningAgent struct {
	domain     *AgentDomain
	process    IRunningProcess
	scrollback *ScrollbackDomain
	// programState moves running → stop requested, or running → ended; a program that ended on its own is never
	// counted as stopped, and a stop that reached a running program always is.
	programState atomic.Int32
	// done is closed once the exit has been recorded.
	done chan struct{}
}

// requestStop reports whether the program was still running when the stop reached it.
func (r *runningAgent) requestStop() bool {
	r.programState.CompareAndSwap(programRunning, programStopRequested)
	return r.programState.Load() == programStopRequested
}

// markProgramEnded records that the program ended and reports whether a stop had reached it first.
func (r *runningAgent) markProgramEnded() (stopped bool) {
	r.programState.CompareAndSwap(programRunning, programEnded)
	return r.programState.Load() == programStopRequested
}

// isProgramRunning reports whether the program can still take input.
func (r *runningAgent) isProgramRunning() bool {
	return r.programState.Load() != programEnded
}

// AgentUseCase starts, stops, lists and watches agents.
type AgentUseCase struct {
	repository         IAgentRepository
	proxy              IProcessProxy
	projects           IProjectReader
	preparer           IAgentLaunchPreparer
	stopGracePeriod    time.Duration
	scrollbackCapacity int
	mutex              sync.Mutex
	running            map[string]*runningAgent
	exitedScrollbacks  map[string]*ScrollbackDomain
	// stopping is set once StopAll begins; from then on no new start is accepted.
	stopping bool
	// inFlight counts the starts accepted before stopping began and not yet registered, so StopAll can wait for them.
	inFlight sync.WaitGroup
}

// NewAgentUseCase creates the use case. stopGracePeriod is how long a polite stop waits before forcing the end.
func NewAgentUseCase(repository IAgentRepository, proxy IProcessProxy, projects IProjectReader, preparer IAgentLaunchPreparer, stopGracePeriod time.Duration, scrollbackCapacity int) *AgentUseCase {
	return &AgentUseCase{
		repository:         repository,
		proxy:              proxy,
		projects:           projects,
		preparer:           preparer,
		stopGracePeriod:    stopGracePeriod,
		scrollbackCapacity: scrollbackCapacity,
		running:            map[string]*runningAgent{},
		exitedScrollbacks:  map[string]*ScrollbackDomain{},
	}
}

// Start runs the program as a new agent of a registered, open project. A failed start records nothing.
func (u *AgentUseCase) Start(ctx context.Context, dto StartAgentDto) (AgentDto, error) {
	domain, err := NewAgentDomain(dto, time.Now())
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
	additions, err := u.preparer.Prepare(ctx, domain.LaunchRequest())
	if err != nil {
		return AgentDto{}, err
	}

	process, err := u.proxy.Start(domain.ProcessSpecWith(additions))
	if err != nil {
		return AgentDto{}, err
	}
	domain.MarkRunning()
	record := domain.ToEntity()
	if err := u.repository.Create(ctx, &record); err != nil {
		_ = process.Signal(ProcessSignalKill)
		go func() {
			process.Wait()
			_ = process.Close()
		}()
		return AgentDto{}, err
	}

	live := &runningAgent{
		domain:     domain,
		process:    process,
		scrollback: NewScrollbackDomain(u.scrollbackCapacity),
		done:       make(chan struct{}),
	}
	started := domain.ToDto()
	u.mutex.Lock()
	refused := u.stopping
	u.running[record.ID] = live
	u.mutex.Unlock()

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

	// The waiter records the end of the program; the record says exited before any watcher's stream ends.
	go func() {
		code := process.Wait()
		reason := ExitReasonProcessExited
		if live.markProgramEnded() {
			reason = ExitReasonStopped
		}
		select {
		case <-pumped:
		case <-time.After(drainWindow):
		}
		_ = process.Close()
		select {
		case <-pumped:
		case <-time.After(drainWindow):
		}

		domain.MarkExited(code, reason, time.Now())
		exited := domain.ToEntity()
		if err := u.repository.Update(context.Background(), &exited); err != nil {
			slog.Error("record agent exit", "agent", exited.ID, "error", err)
		}

		u.mutex.Lock()
		delete(u.running, exited.ID)
		u.exitedScrollbacks[exited.ID] = live.scrollback
		u.mutex.Unlock()
		live.scrollback.Close()
		close(live.done)
	}()

	if refused {
		// The daemon began stopping while this start was in progress: the agent is registered, so StopAll (which
		// waits for in-flight starts) stops it within its own budget.
		return AgentDto{}, ErrDaemonStopping
	}
	return started, nil
}

// List returns the agents oldest first; an empty projectID lists every project.
func (u *AgentUseCase) List(ctx context.Context, projectID string) ([]AgentDto, error) {
	records, err := u.repository.FindAll(ctx, projectID)
	if err != nil {
		return nil, err
	}
	dtos := make([]AgentDto, 0, len(records))
	for index := range records {
		dtos = append(dtos, records[index].ToDomain().ToDto())
	}
	return dtos, nil
}

// Get returns one agent or ErrAgentNotFound.
func (u *AgentUseCase) Get(ctx context.Context, id string) (AgentDto, error) {
	record, err := u.repository.FindByID(ctx, id)
	if err != nil {
		return AgentDto{}, err
	}
	return record.ToDomain().ToDto(), nil
}

// Stop ends a running agent and everything it started: a polite request first, forced after the grace period or
// when ctx ends. Stopping an exited agent changes nothing.
func (u *AgentUseCase) Stop(ctx context.Context, id string) (AgentDto, error) {
	live, found := u.liveAgent(id)
	if !found {
		return u.Get(ctx, id)
	}
	if !live.requestStop() {
		// The program already ended on its own; only its output is still being collected.
		select {
		case <-live.done:
		case <-ctx.Done():
		}
		return u.Get(context.WithoutCancel(ctx), id)
	}
	_ = live.process.Signal(ProcessSignalTerminate)
	select {
	case <-live.done:
	case <-time.After(u.stopGracePeriod):
	case <-ctx.Done():
	}
	select {
	case <-live.done:
	default:
		_ = live.process.Signal(ProcessSignalKill)
		<-live.done
	}
	return u.Get(context.WithoutCancel(ctx), id)
}

// StopAll stops every running agent concurrently and waits for all of them.
func (u *AgentUseCase) StopAll(ctx context.Context) {
	u.mutex.Lock()
	u.stopping = true
	u.mutex.Unlock()
	u.inFlight.Wait()

	u.mutex.Lock()
	ids := make([]string, 0, len(u.running))
	for id := range u.running {
		ids = append(ids, id)
	}
	u.mutex.Unlock()

	var group sync.WaitGroup
	for _, id := range ids {
		group.Add(1)
		go func() {
			defer group.Done()
			if _, err := u.Stop(ctx, id); err != nil {
				slog.Error("stop agent", "agent", id, "error", err)
			}
		}()
	}
	group.Wait()
}

// SendInput types into a running agent.
func (u *AgentUseCase) SendInput(ctx context.Context, id string, data []byte) error {
	live, found := u.liveAgent(id)
	if !found {
		return u.requireExisting(ctx, id)
	}
	if !live.isProgramRunning() {
		return ErrAgentNotRunning
	}
	_, err := live.process.Write(data)
	return err
}

// Resize changes the terminal size of a running agent.
func (u *AgentUseCase) Resize(ctx context.Context, id string, size TerminalSizeVo) error {
	live, found := u.liveAgent(id)
	if !found {
		return u.requireExisting(ctx, id)
	}
	if !live.isProgramRunning() {
		return ErrAgentNotRunning
	}
	return live.process.Resize(size)
}

// Watch returns the recent output and a watcher for what comes next. Watching an agent that exited during this
// daemon's life replays its output and ends; after a restart the replay is empty.
func (u *AgentUseCase) Watch(ctx context.Context, id string) ([]byte, *WatchDomain, error) {
	u.mutex.Lock()
	live, isLive := u.running[id]
	kept, isKept := u.exitedScrollbacks[id]
	u.mutex.Unlock()
	if isLive {
		replay, watcher := live.scrollback.Watch()
		return replay, watcher, nil
	}
	if !isKept {
		if _, err := u.repository.FindByID(ctx, id); err != nil {
			return nil, nil, err
		}
		kept = NewScrollbackDomain(u.scrollbackCapacity)
		kept.Close()
	}
	replay, watcher := kept.Watch()
	return replay, watcher, nil
}

// RecoverInterrupted marks every agent recorded as starting or running as interrupted by a restart.
func (u *AgentUseCase) RecoverInterrupted(ctx context.Context) error {
	records, err := u.repository.FindActive(ctx)
	if err != nil {
		return err
	}
	now := time.Now()
	for index := range records {
		domain := records[index].ToDomain()
		domain.MarkInterrupted(now)
		record := domain.ToEntity()
		if err := u.repository.Update(ctx, &record); err != nil {
			return err
		}
	}
	return nil
}

func (u *AgentUseCase) liveAgent(id string) (*runningAgent, bool) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	live, found := u.running[id]
	return live, found
}

// requireExisting turns "not live" into the right refusal: known agents are not running, unknown ones are not found.
func (u *AgentUseCase) requireExisting(ctx context.Context, id string) error {
	if _, err := u.repository.FindByID(ctx, id); err != nil {
		return err
	}
	return ErrAgentNotRunning
}
