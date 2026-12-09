package agent

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CodeMachine0121/cajex/internal/authorization"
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
	queue              *SpawnQueueDomain
	mutex              sync.Mutex
	running            map[string]*runningAgent
	// starting maps the program of an agent being launched to its agent, until it is in running (or the launch failed).
	starting     map[int]string
	endedOutputs *EndedOutputsDomain
	// stopping is set once StopAll begins; from then on no new start is accepted.
	stopping bool
	// inFlight counts the starts accepted before stopping began and not yet registered, so StopAll can wait for them.
	inFlight sync.WaitGroup
}

// NewAgentUseCase creates the use case. stopGracePeriod is how long a polite stop waits before forcing the end;
// concurrencyCap is the most live agents a project may have (0 for no limit).
func NewAgentUseCase(repository IAgentRepository, proxy IProcessProxy, projects IProjectReader, preparer IAgentLaunchPreparer, stopGracePeriod time.Duration, scrollbackCapacity, concurrencyCap int) *AgentUseCase {
	return &AgentUseCase{
		repository:         repository,
		proxy:              proxy,
		projects:           projects,
		preparer:           preparer,
		stopGracePeriod:    stopGracePeriod,
		scrollbackCapacity: scrollbackCapacity,
		queue:              NewSpawnQueueDomain(concurrencyCap),
		running:            map[string]*runningAgent{},
		starting:           map[int]string{},
		endedOutputs:       NewEndedOutputsDomain(KeptEndedOutputCount),
	}
}

// Start runs the program as a new agent of a registered, open project, or queues it when the project is full and the
// caller allows waiting. A failed start records nothing.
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
		// The record is written while the lock is held so it exists before any exit can dequeue the agent.
		domain.MarkQueued()
		position := u.queue.Enqueue(project.ProjectID, domain)
		record := domain.ToEntity()
		if err := u.repository.Create(ctx, &record); err != nil {
			u.queue.Remove(project.ProjectID, domain.ID())
			u.mutex.Unlock()
			return AgentDto{}, err
		}
		u.mutex.Unlock()
		queued := domain.ToDto()
		queued.QueuePosition = position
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
	u.mutex.Lock()
	refused := u.stopping
	u.mutex.Unlock()
	if refused {
		// The daemon began stopping while this start was in progress: the agent is registered, so StopAll (which
		// waits for in-flight starts) stops it within its own budget.
		return AgentDto{}, ErrDaemonStopping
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
	defer func() {
		if err != nil {
			// The launch files hold the agent's token: a launch that fails after they were made must not leave them.
			if releaseErr := u.preparer.Release(context.WithoutCancel(ctx), domain.ID()); releaseErr != nil {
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
	u.mutex.Unlock()
	defer func() {
		u.mutex.Lock()
		delete(u.starting, process.ProcessID())
		u.mutex.Unlock()
	}()
	domain.MarkRunning()
	record := domain.ToEntity()
	save := u.repository.Update
	if create {
		save = u.repository.Create
	}
	if err := save(ctx, &record); err != nil {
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
	u.mutex.Lock()
	u.running[record.ID] = live
	if u.queue.IsFrozen(domain.ProjectID()) {
		_ = process.Signal(ProcessSignalPause)
		domain.MarkFrozen()
		frozen := domain.ToEntity()
		if err := u.repository.Update(ctx, &frozen); err != nil {
			slog.Error("record agent freeze", "agent", frozen.ID, "error", err)
		}
	}
	started = domain.ToDto()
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
		// The place is free as soon as the program is over; collecting its last output must not delay the next one.
		u.mutex.Lock()
		u.queue.Release(domain.ProjectID())
		u.mutex.Unlock()
		go u.startWaiting(domain.ProjectID())
		select {
		case <-pumped:
		case <-time.After(drainWindow):
		}
		_ = process.Close()
		select {
		case <-pumped:
		case <-time.After(drainWindow):
		}

		u.mutex.Lock()
		domain.MarkExited(code, reason, time.Now())
		exited := domain.ToEntity()
		if err := u.repository.Update(context.Background(), &exited); err != nil {
			slog.Error("record agent exit", "agent", exited.ID, "error", err)
		}
		delete(u.running, exited.ID)
		u.endedOutputs.Keep(exited.ID, live.scrollback)
		u.mutex.Unlock()
		live.scrollback.Close()
		// The launch files go before the end is announced, so a Stop or StopAll that returns has left nothing behind.
		if err := u.preparer.Release(context.Background(), exited.ID); err != nil {
			slog.Error("remove agent launch files", "agent", exited.ID, "error", err)
		}
		close(live.done)
	}()
	return started, nil
}

// startWaiting starts the agents at the head of a project's line while it has room and is not frozen. A program that
// cannot start ends as "start failed" and the next one is tried.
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

		_, err := u.launch(context.Background(), next, false)
		if err != nil {
			u.mutex.Lock()
			u.queue.Release(projectID)
			next.MarkStartFailed(time.Now())
			failed := next.ToEntity()
			if updateErr := u.repository.Update(context.Background(), &failed); updateErr != nil {
				slog.Error("record agent start failure", "agent", failed.ID, "error", updateErr)
			}
			u.mutex.Unlock()
			slog.Error("start queued agent", "agent", failed.ID, "error", err)
		}
		u.inFlight.Done()
	}
}

// List returns the agents oldest first, queued ones with their place in line; an empty projectID lists every project.
func (u *AgentUseCase) List(ctx context.Context, projectID string) ([]AgentDto, error) {
	records, err := u.repository.FindAll(ctx, projectID)
	if err != nil {
		return nil, err
	}
	dtos := make([]AgentDto, 0, len(records))
	for index := range records {
		dtos = append(dtos, u.withQueuePosition(records[index].ToDomain().ToDto()))
	}
	return dtos, nil
}

// FrozenProjectIDs lists the projects that are frozen right now, sorted.
func (u *AgentUseCase) FrozenProjectIDs() []string {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	return u.queue.FrozenProjectIDs()
}

// HasProgramEnded reports whether the agent's program has ended while its exit is still being recorded; an agent that
// is queued, running, frozen, already recorded as exited, or unknown has not.
func (u *AgentUseCase) HasProgramEnded(id string) bool {
	live, found := u.liveAgent(id)
	return found && !live.isProgramRunning()
}

// IsProjectFrozen reports whether the project is frozen right now.
func (u *AgentUseCase) IsProjectFrozen(projectID string) bool {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	return u.queue.IsFrozen(projectID)
}

func (u *AgentUseCase) withQueuePosition(dto AgentDto) AgentDto {
	if dto.Status == AgentStatusQueued {
		u.mutex.Lock()
		dto.QueuePosition = u.queue.Position(dto.ProjectID, dto.ID)
		u.mutex.Unlock()
	}
	return dto
}

// Get returns one agent or ErrAgentNotFound.
func (u *AgentUseCase) Get(ctx context.Context, id string) (AgentDto, error) {
	record, err := u.repository.FindByID(ctx, id)
	if err != nil {
		return AgentDto{}, err
	}
	return u.withQueuePosition(record.ToDomain().ToDto()), nil
}

// Stop ends a running agent and everything it started: a polite request first, forced after the grace period or
// when ctx ends. Stopping an exited agent changes nothing.
func (u *AgentUseCase) Stop(ctx context.Context, id string) (AgentDto, error) {
	live, found := u.liveAgent(id)
	if !found {
		record, err := u.repository.FindByID(ctx, id)
		if err != nil {
			return AgentDto{}, err
		}
		domain := record.ToDomain()
		if !domain.IsQueued() {
			return domain.ToDto(), nil
		}
		// A waiting agent leaves its line and ends as stopped without ever running.
		u.mutex.Lock()
		removed := u.queue.Remove(domain.ProjectID(), id)
		u.mutex.Unlock()
		if removed {
			domain.MarkStoppedWhileQueued(time.Now())
			stopped := domain.ToEntity()
			if err := u.repository.Update(ctx, &stopped); err != nil {
				return AgentDto{}, err
			}
			return domain.ToDto(), nil
		}
		// It was taken out of the line at this very moment and is starting: stop it once it is live, or report it
		// when its start failed.
		giveUp := time.After(u.stopGracePeriod)
		for !found {
			select {
			case <-ctx.Done():
				return u.Get(context.WithoutCancel(ctx), id)
			case <-giveUp:
				return u.Get(ctx, id)
			case <-time.After(startRaceInterval):
			}
			if live, found = u.liveAgent(id); !found {
				if current, err := u.Get(ctx, id); err == nil && current.Status == AgentStatusExited {
					return current, nil
				}
			}
		}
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
	u.mutex.Lock()
	frozen := live.domain.IsFrozen()
	u.mutex.Unlock()
	if frozen {
		// A paused group must run to act on the request.
		_ = live.process.Signal(ProcessSignalResume)
	}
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

// Freeze pauses every live agent of one project, or of every project that has agents, and keeps the project from
// admitting new agents until it is thawed. Freezing a project without agents only marks it.
func (u *AgentUseCase) Freeze(ctx context.Context, dto FreezeDto) (FreezeResultDto, error) {
	projectIDs, err := u.targetProjects(ctx, dto, func() []string { return u.queue.ProjectIDsWithAgents() })
	if err != nil {
		return FreezeResultDto{}, err
	}
	changed := 0
	u.mutex.Lock()
	for _, projectID := range projectIDs {
		u.queue.Freeze(projectID)
		for _, live := range u.running {
			if live.domain.ProjectID() == projectID && !live.domain.IsExited() && !live.domain.IsFrozen() {
				_ = live.process.Signal(ProcessSignalPause)
				live.domain.MarkFrozen()
				u.recordFreezeState(ctx, live.domain)
				changed++
			}
		}
	}
	u.mutex.Unlock()
	return FreezeResultDto{ProjectIDs: projectIDs, AgentCount: changed}, nil
}

// Thaw resumes the frozen agents of one project, or of every frozen project, and lets their Spawn Queues run.
func (u *AgentUseCase) Thaw(ctx context.Context, dto FreezeDto) (FreezeResultDto, error) {
	projectIDs, err := u.targetProjects(ctx, dto, func() []string { return u.queue.FrozenProjectIDs() })
	if err != nil {
		return FreezeResultDto{}, err
	}
	changed := 0
	u.mutex.Lock()
	for _, projectID := range projectIDs {
		u.queue.Thaw(projectID)
		for _, live := range u.running {
			if live.domain.ProjectID() == projectID && live.domain.IsFrozen() {
				_ = live.process.Signal(ProcessSignalResume)
				live.domain.MarkThawed()
				u.recordFreezeState(ctx, live.domain)
				changed++
			}
		}
	}
	u.mutex.Unlock()
	for _, projectID := range projectIDs {
		u.startWaiting(projectID)
	}
	return FreezeResultDto{ProjectIDs: projectIDs, AgentCount: changed}, nil
}

// targetProjects resolves what a freeze or thaw names: exactly one project (found through the project reader), or
// the projects allProjects lists, which is asked while the lock is held.
func (u *AgentUseCase) targetProjects(ctx context.Context, dto FreezeDto, allProjects func() []string) ([]string, error) {
	if (dto.ProjectReference != "") == dto.All {
		return nil, ErrFreezeTargetRequired
	}
	if dto.All {
		u.mutex.Lock()
		defer u.mutex.Unlock()
		return allProjects(), nil
	}
	project, err := u.projects.Get(ctx, dto.ProjectReference)
	if err != nil {
		return nil, err
	}
	return []string{project.ProjectID}, nil
}

// recordFreezeState stores the agent's new state; a failure is logged because the process has already changed state.
func (u *AgentUseCase) recordFreezeState(ctx context.Context, domain *AgentDomain) {
	record := domain.ToEntity()
	if err := u.repository.Update(ctx, &record); err != nil {
		slog.Error("record agent freeze state", "agent", record.ID, "error", err)
	}
}

// StopAll stops every running agent concurrently and waits for all of them; agents still waiting in a Spawn Queue
// end as stopped without ever starting.
func (u *AgentUseCase) StopAll(ctx context.Context) {
	u.mutex.Lock()
	u.stopping = true
	for _, waiting := range u.queue.DrainAll() {
		waiting.MarkStoppedWhileQueued(time.Now())
		record := waiting.ToEntity()
		if err := u.repository.Update(ctx, &record); err != nil {
			slog.Error("record queued agent stop", "agent", record.ID, "error", err)
		}
	}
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

// Watch returns the recent output and a watcher for what comes next. Watching one of the most recently ended agents
// replays its output and ends; for an agent that ended earlier, or before a restart, the replay is empty.
func (u *AgentUseCase) Watch(ctx context.Context, id string) ([]byte, *WatchDomain, error) {
	u.mutex.Lock()
	live, isLive := u.running[id]
	kept, isKept := u.endedOutputs.Find(id)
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

// NamesWorkingIn returns the names, oldest first, of the agents that have not ended and start in the folder or in a
// folder inside it.
func (u *AgentUseCase) NamesWorkingIn(ctx context.Context, folder string) ([]string, error) {
	workers, err := u.activeWorkingIn(ctx, folder)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(workers))
	for _, worker := range workers {
		names = append(names, worker.ToDto().Name)
	}
	return names, nil
}

// LiveAgentIDsWorkingIn returns the identifiers, oldest first, of the agents of any project that have not exited and
// start in the folder or in a folder inside it.
func (u *AgentUseCase) LiveAgentIDsWorkingIn(ctx context.Context, folder string) ([]string, error) {
	workers, err := u.activeWorkingIn(ctx, folder)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(workers))
	for _, worker := range workers {
		ids = append(ids, worker.ID())
	}
	return ids, nil
}

// activeWorkingIn returns the agents that have not ended and start in the folder or in a folder inside it.
func (u *AgentUseCase) activeWorkingIn(ctx context.Context, folder string) ([]*AgentDomain, error) {
	records, err := u.repository.FindActive(ctx)
	if err != nil {
		return nil, err
	}
	workers := []*AgentDomain{}
	for index := range records {
		if domain := records[index].ToDomain(); domain.WorksIn(folder) {
			workers = append(workers, domain)
		}
	}
	return workers, nil
}

// ProjectAgentsOf returns every agent, whatever its status, of the project the agent belongs to, as the agent tree
// knows them; an unknown agent is ErrAgentNotFound.
func (u *AgentUseCase) ProjectAgentsOf(ctx context.Context, agentID string) ([]authorization.AgentNodeVo, error) {
	owner, err := u.repository.FindByID(ctx, agentID)
	if err != nil {
		return nil, err
	}
	records, err := u.repository.FindAll(ctx, owner.ProjectID)
	if err != nil {
		return nil, err
	}
	nodes := make([]authorization.AgentNodeVo, 0, len(records))
	for index := range records {
		nodes = append(nodes, records[index].ToAgentNode())
	}
	return nodes, nil
}

// RecoverInterrupted marks every agent recorded as queued, starting, running or frozen as interrupted by a restart
// and removes the launch files it left behind.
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
		if err := u.preparer.Release(ctx, record.ID); err != nil {
			slog.Error("remove agent launch files", "agent", record.ID, "error", err)
		}
	}
	return nil
}

// LiveAgentByProcessIDs returns the agent whose program has one of the process identifiers and has not ended:
// running, frozen or being launched. Queued and exited agents have no program.
func (u *AgentUseCase) LiveAgentByProcessIDs(ids []int) (string, bool) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	for _, id := range ids {
		if agentID, found := u.starting[id]; found {
			return agentID, true
		}
	}
	for agentID, live := range u.running {
		if live.isProgramRunning() && slices.Contains(ids, live.process.ProcessID()) {
			return agentID, true
		}
	}
	return "", false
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
