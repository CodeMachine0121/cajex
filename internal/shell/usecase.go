package shell

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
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
}

// ShellUseCase opens, lists, feeds and closes the Developer's shells. Shells live in memory for as long as the Daemon.
type ShellUseCase struct {
	processProxy       IShellProcessProxy
	projectReader      IProjectReader
	worktreeLister     IWorktreeLister
	program            string
	scrollbackCapacity int
	closeGracePeriod   time.Duration
	clock              func() time.Time
	naming             ShellNamingDomain

	mutex  sync.Mutex
	shells map[string]*liveShell
	order  []string
	// pending holds the names reserved by terminals that are being started, so two opens never choose the same name.
	pending map[string][]ShellDto
}

// NewShellUseCase creates the use case; program is the shell every terminal runs.
func NewShellUseCase(processProxy IShellProcessProxy, projectReader IProjectReader, worktreeLister IWorktreeLister,
	program string, scrollbackCapacity int, closeGracePeriod time.Duration, clock func() time.Time) *ShellUseCase {
	return &ShellUseCase{
		processProxy: processProxy, projectReader: projectReader, worktreeLister: worktreeLister,
		program: program, scrollbackCapacity: scrollbackCapacity, closeGracePeriod: closeGracePeriod, clock: clock,
		shells: map[string]*liveShell{}, pending: map[string][]ShellDto{},
	}
}

// Open starts a shell in the project folder or in one of the Project's worktrees.
func (u *ShellUseCase) Open(ctx context.Context, dto OpenShellDto) (ShellDto, error) {
	owner, err := u.projectReader.Get(ctx, dto.ProjectID)
	if err != nil {
		return ShellDto{}, err
	}
	if !owner.IsOpen {
		return ShellDto{}, ErrProjectNotOpen
	}
	place := NewProjectFolderPlaceVo(owner.RootPath)
	if dto.WorktreeID != "" {
		worktrees, err := u.worktreeLister.List(ctx, owner.RootPath)
		if err != nil {
			return ShellDto{}, err
		}
		place = ShellPlaceVo{}
		for _, candidate := range worktrees {
			if candidate.WorktreeID == dto.WorktreeID {
				place = NewWorktreePlaceVo(candidate.WorktreeID, candidate.CheckoutPath, candidate.OwnerName)
			}
		}
		if place.WorktreeID == "" {
			return ShellDto{}, ErrWorktreeNotInProject
		}
	}
	size := agent.DefaultTerminalSize
	if dto.Size != nil {
		size = *dto.Size
	}

	// The name is reserved under the lock; the program starts outside it, so a slow start never stalls other shells.
	u.mutex.Lock()
	number, name := u.naming.Choose(place.PlaceName, append(u.projectShellDtos(owner.ProjectID), u.pending[owner.ProjectID]...))
	reservation := ShellDto{PlaceName: place.PlaceName, Number: number}
	u.pending[owner.ProjectID] = append(u.pending[owner.ProjectID], reservation)
	u.mutex.Unlock()
	process, err := u.processProxy.Start(agent.ProcessSpecDto{
		Command: u.program, WorkingDirectory: place.Directory, Size: size,
		Environment: map[string]string{"CAJEX_AGENT_TOKEN": ""},
	})
	live := &liveShell{
		domain:     NewShellDomain(newShellID(), owner.ProjectID, place, name, number, u.clock()),
		process:    process,
		scrollback: agent.NewScrollbackDomain(u.scrollbackCapacity),
		done:       make(chan struct{}),
	}
	u.mutex.Lock()
	u.pending[owner.ProjectID] = slices.DeleteFunc(u.pending[owner.ProjectID], func(other ShellDto) bool { return other == reservation })
	if err == nil {
		u.shells[live.domain.ID()] = live
		u.order = append(u.order, live.domain.ID())
	}
	u.mutex.Unlock()
	if err != nil {
		return ShellDto{}, err
	}
	go u.run(live)

	// A project closed while the program was starting has already looked for its shells; look at the project again now
	// that this one can be found, and end the shell when the project is gone.
	stillOwner, err := u.projectReader.Get(ctx, owner.ProjectID)
	if err != nil || !stillOwner.IsOpen {
		_ = u.Close(context.WithoutCancel(ctx), live.domain.ID())
		if err != nil {
			return ShellDto{}, err
		}
		return ShellDto{}, ErrProjectNotOpen
	}
	return live.domain.ToDto(), nil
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
	u.mutex.Lock()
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
// when it is still alive after the grace period.
func (u *ShellUseCase) Close(ctx context.Context, shellID string) error {
	u.mutex.Lock()
	live, found := u.shells[shellID]
	if found {
		delete(u.shells, shellID)
		u.order = slices.DeleteFunc(u.order, func(other string) bool { return other == shellID })
	}
	exited := found && live.domain.IsExited()
	u.mutex.Unlock()
	if !found {
		return ErrShellNotFound
	}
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
	_, err = live.process.Write(data)
	return notRunningWhenGone(err)
}

// Resize changes the terminal size of a running shell.
func (u *ShellUseCase) Resize(_ context.Context, shellID string, size agent.TerminalSizeVo) error {
	live, err := u.runningShell(shellID)
	if err != nil {
		return err
	}
	return notRunningWhenGone(live.process.Resize(size))
}

// runningShell finds a shell that has not exited.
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

func notRunningWhenGone(err error) error {
	if errors.Is(err, agent.ErrAgentNotRunning) {
		return ErrShellNotRunning
	}
	return err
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

// ProjectClosed ends every shell of a Project that has just been closed (project.IProjectCloseListener).
func (u *ShellUseCase) ProjectClosed(ctx context.Context, projectID string) {
	u.closeAll(ctx, func(dto ShellDto) bool { return dto.ProjectID == projectID })
}

// StopAll ends every shell; it is the Daemon's stop hook.
func (u *ShellUseCase) StopAll(ctx context.Context) {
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

func newShellID() string {
	random := make([]byte, 4)
	_, _ = rand.Read(random)
	return "sh-" + hex.EncodeToString(random)
}
