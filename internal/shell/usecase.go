package shell

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

const (
	outputReadBytes = 32 * 1024
	// drainWindow bounds how long the end of a shell waits for its last output to be collected.
	drainWindow = time.Second
)

// liveShell is a shell the Daemon holds: the record, its program and its kept output.
type liveShell struct {
	domain     *ShellDomain
	process    agent.IRunningProcess
	scrollback *agent.ScrollbackDomain
	done       chan struct{}
	// dropped is closed when the shell's tab is closed, which ends the wait before a shell's own end is forgotten.
	dropped chan struct{}
}

// write types into the shell's program; a program that has gone is a shell that is not running.
func (s *liveShell) write(data []byte) error {
	_, err := s.process.Write(data)
	if errors.Is(err, agent.ErrAgentNotRunning) {
		return ErrShellNotRunning
	}
	return err
}

// resize changes the size of the shell's terminal; a program that has gone is a shell that is not running.
func (s *liveShell) resize(size agent.TerminalSizeVo) error {
	err := s.process.Resize(size)
	if errors.Is(err, agent.ErrAgentNotRunning) {
		return ErrShellNotRunning
	}
	return err
}

// ShellUseCase opens, lists, feeds and closes the Developer's shells. Shells live in memory for as long as the Daemon;
// the Terminals left open are remembered in the record store and come back when their Project is next opened.
type ShellUseCase struct {
	processProxy       IShellProcessProxy
	repository         IShellRepository
	projectReader      IProjectReader
	worktreeLister     IWorktreeLister
	program            string
	scrollbackCapacity int
	closeGracePeriod   time.Duration
	// exitForgetDelay is how long a shell that ended by itself waits before it is forgotten (drainWindow).
	exitForgetDelay time.Duration
	clock           func() time.Time
	naming          ShellNamingDomain

	mutex  sync.Mutex
	shells map[string]*liveShell
	order  []string
	// pending holds the names reserved by terminals that are being started, so two opens never choose the same name.
	pending map[string][]ShellDto
	// stopping is set once the Daemon begins to stop; from then on no new shell is opened and none is forgotten.
	stopping bool
	// stopBegun is closed with stopping set, so a shell waiting before its end is forgotten stops waiting.
	stopBegun chan struct{}
	// restoring holds, per Project, the lock that lets one bringing back of its Terminals run at a time.
	restoring map[string]*sync.Mutex
	// opening counts the opens accepted before stopping began, so StopAll can wait for their shells to be held.
	opening sync.WaitGroup
}

// NewShellUseCase creates the use case; program is the shell every terminal runs.
func NewShellUseCase(processProxy IShellProcessProxy, repository IShellRepository, projectReader IProjectReader,
	worktreeLister IWorktreeLister, program string, scrollbackCapacity int, closeGracePeriod time.Duration, clock func() time.Time) *ShellUseCase {
	return &ShellUseCase{
		processProxy: processProxy, repository: repository, projectReader: projectReader, worktreeLister: worktreeLister,
		program: program, scrollbackCapacity: scrollbackCapacity, closeGracePeriod: closeGracePeriod, exitForgetDelay: drainWindow, clock: clock,
		shells: map[string]*liveShell{}, pending: map[string][]ShellDto{}, restoring: map[string]*sync.Mutex{}, stopBegun: make(chan struct{}),
	}
}

// Open starts a shell in the project folder, in a Project Repository's folder or in one of the Project's worktrees and
// remembers it while it stays open.
func (u *ShellUseCase) Open(ctx context.Context, dto OpenShellDto) (ShellDto, error) {
	if dto.WorktreeID != "" && dto.RepositoryPlace != "" {
		return ShellDto{}, ErrPlaceAmbiguous
	}
	owner, err := u.projectReader.Get(ctx, dto.ProjectID)
	if err != nil {
		return ShellDto{}, err
	}
	if !owner.IsOpen {
		return ShellDto{}, ErrProjectNotOpen
	}
	place := NewProjectFolderPlaceVo(owner.RootPath)
	switch {
	case dto.WorktreeID != "":
		worktrees, err := u.worktreeLister.ListByProject(ctx, owner.ProjectID)
		if err != nil {
			return ShellDto{}, err
		}
		worktreePlace, found := u.worktreePlace(worktrees, dto.WorktreeID)
		if !found {
			return ShellDto{}, ErrWorktreeNotInProject
		}
		place = worktreePlace
	case dto.RepositoryPlace != "":
		repositories, err := u.projectReader.Repositories(ctx, owner.ProjectID)
		if err != nil {
			return ShellDto{}, err
		}
		repositoryPlace, found := u.repositoryPlace(owner, repositories, dto.RepositoryPlace)
		if !found {
			return ShellDto{}, ErrRepositoryNotInProject
		}
		place = repositoryPlace
	}
	size := agent.DefaultTerminalSize
	if dto.Size != nil {
		size = *dto.Size
	}
	return u.start(ctx, owner.ProjectID, place, size, nil)
}

// ProjectOpened brings back, in their opening order, the Terminals the Developer left open in a Project that has just
// been opened (project.IProjectOpenListener). A Terminal whose place is gone or that cannot start is forgotten; the
// others still come back. Nothing comes back in a Project that is not open. The bringing back of one Project waits for
// an earlier one still under way (a close and an open overlapping it), so a Terminal never comes back twice.
func (u *ShellUseCase) ProjectOpened(ctx context.Context, projectID string) {
	u.mutex.Lock()
	restoring, found := u.restoring[projectID]
	if !found {
		restoring = &sync.Mutex{}
		u.restoring[projectID] = restoring
	}
	u.mutex.Unlock()
	restoring.Lock()
	defer restoring.Unlock()

	// Bringing the Terminals back does not depend on the caller that opened the Project staying.
	ctx = context.WithoutCancel(ctx)
	owner, err := u.projectReader.Get(ctx, projectID)
	if err != nil || !owner.IsOpen {
		return
	}
	records, err := u.repository.ListByProject(ctx, projectID)
	if err != nil {
		slog.Error("list the terminals to bring back", "project", projectID, "error", err)
		return
	}
	// The worktrees and repositories are only looked up when a Terminal worked in one.
	worktrees, worktreesErr := []worktree.WorktreeDto(nil), error(nil)
	if slices.ContainsFunc(records, func(record Shell) bool { return record.WorktreeID != "" }) {
		worktrees, worktreesErr = u.worktreeLister.ListByProject(ctx, owner.ProjectID)
	}
	if worktreesErr != nil {
		slog.Error("list the worktrees of the terminals to bring back", "project", projectID, "error", worktreesErr)
	}
	repositories, repositoriesErr := []project.ProjectRepositoryDto(nil), error(nil)
	if slices.ContainsFunc(records, func(record Shell) bool { return record.RepositoryPlace != "" }) {
		repositories, repositoriesErr = u.projectReader.Repositories(ctx, owner.ProjectID)
	}
	if repositoriesErr != nil {
		slog.Error("find the repositories of the terminals to bring back", "project", projectID, "error", repositoriesErr)
	}
	for _, record := range records {
		u.mutex.Lock()
		_, held := u.shells[record.ID]
		u.mutex.Unlock()
		if held {
			continue
		}
		place := NewProjectFolderPlaceVo(owner.RootPath)
		switch {
		case record.WorktreeID != "":
			if worktreesErr != nil {
				// Whether the worktree is still there is unknown: the Terminal is kept for the next open.
				continue
			}
			worktreePlace, found := u.worktreePlace(worktrees, record.WorktreeID)
			if !found {
				u.forget(ctx, record.ID)
				continue
			}
			place = worktreePlace
		case record.RepositoryPlace != "":
			if repositoriesErr != nil {
				// Whether the repository is still there is unknown: the Terminal is kept for the next open.
				continue
			}
			repositoryPlace, found := u.repositoryPlace(owner, repositories, record.RepositoryPlace)
			if !found {
				u.forget(ctx, record.ID)
				continue
			}
			place = repositoryPlace
		}
		// A Terminal that cannot come back is forgotten, except while the Daemon stops (forget keeps it then).
		if _, err := u.start(ctx, projectID, place, agent.DefaultTerminalSize, &record); err != nil {
			slog.Warn("bring back a terminal", "project", projectID, "shell", record.ID, "error", err)
			u.forget(ctx, record.ID)
		}
	}
}

// worktreePlace is the place of a shell in the worktree with that identifier, when the worktree is in the list.
func (u *ShellUseCase) worktreePlace(worktrees []worktree.WorktreeDto, worktreeID string) (ShellPlaceVo, bool) {
	for _, candidate := range worktrees {
		if candidate.WorktreeID == worktreeID {
			return NewWorktreePlaceVo(candidate.WorktreeID, candidate.CheckoutPath, candidate.OwnerName), true
		}
	}
	return ShellPlaceVo{}, false
}

// repositoryPlace is the place of a shell in the folder of the Project Repository at that Repository Place, when it is
// one of the Project's. The repository at the Project Folder's own place is the Project Folder.
func (u *ShellUseCase) repositoryPlace(owner project.ProjectDto, repositories []project.ProjectRepositoryDto, repositoryPlace string) (ShellPlaceVo, bool) {
	for _, candidate := range repositories {
		if candidate.Place != repositoryPlace {
			continue
		}
		if candidate.Place == "." {
			return NewProjectFolderPlaceVo(owner.RootPath), true
		}
		return NewRepositoryPlaceVo(candidate.Place, candidate.Folder), true
	}
	return ShellPlaceVo{}, false
}

// start runs a shell in its place: a new Terminal when remembered is nil, else a remembered one coming back with its
// identity (and a new number only when another shell of its place took its number meanwhile). The record is written
// before the shell can end by itself, so the end of a shell always forgets it.
func (u *ShellUseCase) start(ctx context.Context, projectID string, place ShellPlaceVo, size agent.TerminalSizeVo, remembered *Shell) (ShellDto, error) {
	// The name is reserved under the lock; the program starts outside it, so a slow start never stalls other shells.
	// An open accepted before the Daemon began stopping is waited for, so StopAll ends its shell too.
	u.mutex.Lock()
	if u.stopping {
		u.mutex.Unlock()
		return ShellDto{}, ErrDaemonStopping
	}
	u.opening.Add(1)
	defer u.opening.Done()
	existing := append(u.projectShellDtos(projectID), u.pending[projectID]...)
	number, name := u.naming.Choose(place.PlaceName, existing)
	if remembered != nil {
		number, name = u.naming.Keep(place.PlaceName, remembered.Number, existing)
	}
	reservation := ShellDto{PlaceName: place.PlaceName, Number: number}
	u.pending[projectID] = append(u.pending[projectID], reservation)
	u.mutex.Unlock()
	process, err := u.processProxy.Start(agent.ProcessSpecDto{
		Command: u.program, WorkingDirectory: place.Directory, Size: size,
		Environment: map[string]string{agent.EnvironmentToken: ""},
	})
	domain := NewShellDomain(projectID, place, name, number, u.clock())
	if remembered != nil {
		renumbered := *remembered
		renumbered.Number, renumbered.Name = number, name
		domain = renumbered.ToDomain(place)
	}
	// Every shell is remembered before anyone can see it, so closing its tab always comes after its record exists. A
	// restored one is remembered again too: its number may have changed, and a Project close that overlapped the
	// restore may have forgotten it.
	saveErr := err
	if err == nil {
		saveErr = u.repository.Save(ctx, domain.ToEntity())
	}
	live := &liveShell{
		domain:     domain,
		process:    process,
		scrollback: agent.NewScrollbackDomain(u.scrollbackCapacity),
		done:       make(chan struct{}),
		dropped:    make(chan struct{}),
	}
	u.mutex.Lock()
	u.pending[projectID] = slices.DeleteFunc(u.pending[projectID], func(other ShellDto) bool { return other == reservation })
	if err == nil {
		u.shells[live.domain.ID()] = live
		u.order = append(u.order, live.domain.ID())
	}
	u.mutex.Unlock()
	if err != nil {
		return ShellDto{}, err
	}
	go u.run(live)
	if err := saveErr; err != nil {
		_ = u.Close(context.WithoutCancel(ctx), live.domain.ID())
		return ShellDto{}, err
	}

	// A project closed while the program was starting has already looked for its shells; look at the project again now
	// that this one can be found, and end the shell when the project is gone.
	stillOwner, err := u.projectReader.Get(ctx, projectID)
	if err != nil || !stillOwner.IsOpen {
		_ = u.Close(context.WithoutCancel(ctx), live.domain.ID())
		if err != nil {
			return ShellDto{}, err
		}
		return ShellDto{}, ErrProjectNotOpen
	}
	return live.domain.ToDto(), nil
}

// forget drops a Terminal's record so it does not come back, unless the Daemon is stopping: a stop keeps every
// Terminal for the next start. A record that cannot be dropped only costs a Terminal coming back, so it is logged.
func (u *ShellUseCase) forget(ctx context.Context, shellID string) {
	if u.isStopping() {
		return
	}
	if err := u.repository.Delete(ctx, shellID); err != nil {
		slog.Error("forget a terminal", "shell", shellID, "error", err)
	}
}

// run pumps the shell's output into its scrollback and records the end of the program.
func (u *ShellUseCase) run(live *liveShell) {
	pumped := make(chan struct{})
	go func() {
		defer close(pumped)
		buffer := make([]byte, outputReadBytes)
		for {
			count, err := live.process.Read(buffer)
			if count > 0 {
				live.scrollback.Write(buffer[:count])
			}
			if err != nil {
				return
			}
		}
	}()

	code := live.process.Wait()
	select {
	case <-pumped:
	case <-time.After(drainWindow):
	}
	// Releasing the terminal waits for a reader that is still blocked (a job may hold the terminal open), so it must
	// not hold up recording that the shell ended.
	released := make(chan struct{})
	go func() {
		defer close(released)
		_ = live.process.Close()
	}()
	select {
	case <-released:
	case <-time.After(drainWindow):
	}
	// A shell that ended by itself does not come back; a closed one was forgotten when its tab closed. The end is only
	// taken as the shell's own after a short wait, which a closed tab cuts short: a system shutdown ends the shells a
	// moment before the Daemon is told to stop, and those must come back. The record is decided before the shell shows
	// as exited, so a shell seen exited is never brought back.
	select {
	case <-time.After(u.exitForgetDelay):
	case <-live.dropped:
	case <-u.stopBegun:
	}
	// One decision under the lock: a tab close or a Daemon stop either comes before it (and the record stays, or was
	// already dropped by the close) or after the record is gone and the shell shows exited; never in between. The record
	// store write is local and short, so holding the lock for it stalls nothing noticeably.
	u.mutex.Lock()
	if _, held := u.shells[live.domain.ID()]; held && !u.stopping {
		if err := u.repository.Delete(context.Background(), live.domain.ID()); err != nil {
			slog.Error("forget a terminal", "shell", live.domain.ID(), "error", err)
		}
	}
	live.domain.MarkExited(code)
	u.mutex.Unlock()
	live.scrollback.Close()
	close(live.done)
}

// List shows the Project's shells oldest first, exited ones included.
func (u *ShellUseCase) List(projectID string) []ShellDto {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	return u.projectShellDtos(projectID)
}

// projectShellDtos lists a Project's shells in opening order; the caller holds the mutex.
func (u *ShellUseCase) projectShellDtos(projectID string) []ShellDto {
	dtos := []ShellDto{}
	for _, id := range u.order {
		if live := u.shells[id]; live.domain.ProjectID() == projectID {
			dtos = append(dtos, live.domain.ToDto())
		}
	}
	return dtos
}

// Close ends a shell and removes its tab: a running shell is hung up (its programs end with it) and forced to end
// when it is still alive after the grace period; then every process its session still holds is hung up, as when a
// terminal goes away.
func (u *ShellUseCase) Close(ctx context.Context, shellID string) error {
	u.mutex.Lock()
	live, found := u.shells[shellID]
	if found {
		delete(u.shells, shellID)
		u.order = slices.DeleteFunc(u.order, func(other string) bool { return other == shellID })
		close(live.dropped)
	}
	exited := found && live.domain.IsExited()
	u.mutex.Unlock()
	if !found {
		return ErrShellNotFound
	}
	u.forget(ctx, shellID)
	// Once the shell has ended, whatever its session still holds is hung up as a closing terminal would: a job that
	// missed the shell's own hang-up, or that the shell never passed it to, ends too; a nohup job keeps running.
	defer live.process.HangUpSession()
	if exited {
		return nil
	}
	// Hang up first: an interactive shell passes the hang-up on to its jobs, so background programs end with it. The
	// terminal itself is released by the shell's own waiter once the shell has ended.
	_ = live.process.Signal(agent.ProcessSignalHangUp)
	select {
	case <-live.done:
		return nil
	case <-time.After(u.closeGracePeriod):
	case <-ctx.Done():
	}
	_ = live.process.Signal(agent.ProcessSignalKill)
	select {
	case <-live.done:
	case <-time.After(drainWindow * 3):
	}
	return nil
}

// SendInput types into a running shell.
func (u *ShellUseCase) SendInput(_ context.Context, shellID string, data []byte) error {
	live, err := u.runningShell(shellID)
	if err != nil {
		return err
	}
	return live.write(data)
}

// Resize changes the terminal size of a running shell.
func (u *ShellUseCase) Resize(_ context.Context, shellID string, size agent.TerminalSizeVo) error {
	live, err := u.runningShell(shellID)
	if err != nil {
		return err
	}
	return live.resize(size)
}

// HasLiveShellAmongProcessIDs reports whether one of the identifiers is the program of a shell that has not ended.
func (u *ShellUseCase) HasLiveShellAmongProcessIDs(ids []int) bool {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	for _, live := range u.shells {
		if !live.domain.IsExited() && slices.Contains(ids, live.process.ProcessID()) {
			return true
		}
	}
	return false
}

// runningShell finds a shell that has not exited.
func (u *ShellUseCase) runningShell(shellID string) (*liveShell, error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	live, found := u.shells[shellID]
	if !found {
		return nil, ErrShellNotFound
	}
	if live.domain.IsExited() {
		return nil, ErrShellNotRunning
	}
	return live, nil
}

// Watch returns the output kept so far and a watcher for what comes next; an exited shell still replays its last
// output until it is closed.
func (u *ShellUseCase) Watch(_ context.Context, shellID string) ([]byte, *agent.WatchDomain, error) {
	u.mutex.Lock()
	live, found := u.shells[shellID]
	u.mutex.Unlock()
	if !found {
		return nil, nil, ErrShellNotFound
	}
	replay, watcher := live.scrollback.Watch()
	return replay, watcher, nil
}

// ProjectClosed forgets and ends every shell of a Project that has just been closed (project.IProjectCloseListener).
func (u *ShellUseCase) ProjectClosed(ctx context.Context, projectID string) {
	if !u.isStopping() {
		u.forgetProject(ctx, projectID)
	}
	u.closeAll(ctx, func(dto ShellDto) bool { return dto.ProjectID == projectID })
}

// ProjectUnregistered forgets the Terminals of a Project that has just been forgotten
// (project.IProjectUnregisterListener).
func (u *ShellUseCase) ProjectUnregistered(ctx context.Context, projectID string) {
	u.forgetProject(ctx, projectID)
}

// isStopping says whether the Daemon has begun to stop.
func (u *ShellUseCase) isStopping() bool {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	return u.stopping
}

// forgetProject drops the records of every Terminal of a Project; a failure is logged, the Project is gone either way.
func (u *ShellUseCase) forgetProject(ctx context.Context, projectID string) {
	if err := u.repository.DeleteByProject(ctx, projectID); err != nil {
		slog.Error("forget the terminals of a project", "project", projectID, "error", err)
	}
}

// BeginStop is called the moment the Daemon begins to stop, before anything else stops: from then on no shell is opened
// and none is forgotten, so a shell that ends while the Daemon stops (a system shutdown ends them all) still comes back.
func (u *ShellUseCase) BeginStop() {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if !u.stopping {
		u.stopping = true
		close(u.stopBegun)
	}
}

// StopAll ends every shell, including those whose open was in progress, and refuses new ones; it is the Daemon's
// stop hook.
func (u *ShellUseCase) StopAll(ctx context.Context) {
	u.BeginStop()
	u.opening.Wait()
	u.closeAll(ctx, func(ShellDto) bool { return true })
}

func (u *ShellUseCase) closeAll(ctx context.Context, wanted func(ShellDto) bool) {
	u.mutex.Lock()
	ids := []string{}
	for _, id := range u.order {
		if wanted(u.shells[id].domain.ToDto()) {
			ids = append(ids, id)
		}
	}
	u.mutex.Unlock()

	var group sync.WaitGroup
	for _, id := range ids {
		group.Add(1)
		go func() {
			defer group.Done()
			// A shell closed meanwhile by someone else is already gone, which is what was asked for.
			_ = u.Close(ctx, id)
		}()
	}
	group.Wait()
}
