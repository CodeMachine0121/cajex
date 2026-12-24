package shell

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/utilities/keyedmutex"
)

// ShellUseCase opens, lists, feeds and closes the Developer's shells. Shells live in memory for as long as the Daemon;
// the Terminals left open are remembered in the record store and come back when their Project is next opened.
type ShellUseCase struct {
	processProxy   IShellProcessProxy
	projectReader  IProjectReader
	worktreeLister IWorktreeLister
	settings       ShellSettingsVo
	clock          func() time.Time
	held           *heldShells
	// restoring lets one bringing back of a Project's Terminals run at a time.
	restoring keyedmutex.Mutex
}

// NewShellUseCase creates the use case around its outside dependencies; clock is what a new shell's opening is stamped
// with.
func NewShellUseCase(processProxy IShellProcessProxy, repository IShellRepository, tabRepository IShellTabRepository,
	projectReader IProjectReader, worktreeLister IWorktreeLister, settings ShellSettingsVo, clock func() time.Time) *ShellUseCase {
	return &ShellUseCase{
		processProxy: processProxy, projectReader: projectReader, worktreeLister: worktreeLister, settings: settings, clock: clock,
		held: newHeldShells(repository, tabRepository),
	}
}

// Open starts a shell in the project folder, in a Project Repository's folder, in one of the Project's worktrees or,
// splitting a running shell, in that shell's place, and remembers it while it stays open. A new shell gets a tab of its
// own; a split one takes the second half of the shell it splits.
func (u *ShellUseCase) Open(ctx context.Context, dto OpenShellDto) (ShellDto, error) {
	if err := dto.Validate(); err != nil {
		return ShellDto{}, err
	}
	owner, err := u.openProject(ctx, dto.ProjectID)
	if err != nil {
		return ShellDto{}, err
	}
	if dto.SplitOf != nil {
		split, err := u.held.Running(dto.SplitOf.ShellID)
		if err != nil {
			return ShellDto{}, err
		}
		if split.domain.ProjectID() != owner.ProjectID {
			return ShellDto{}, ErrShellNotFound
		}
		return u.start(ctx, StartShellDto{ProjectID: owner.ProjectID, Place: split.domain.Place(), Size: dto.TerminalSize(), SplitOf: dto.SplitOf})
	}
	place, err := u.placesFor(ctx, owner, dto.PlaceReference()).PlaceOf(dto.PlaceReference())
	if err != nil {
		return ShellDto{}, err
	}
	return u.start(ctx, StartShellDto{ProjectID: owner.ProjectID, Place: place, Size: dto.TerminalSize()})
}

// openProject reads the Project, or refuses with ErrProjectNotOpen when it is closed.
func (u *ShellUseCase) openProject(ctx context.Context, projectID string) (project.ProjectDto, error) {
	owner, err := u.projectReader.Get(ctx, projectID)
	if err != nil {
		return project.ProjectDto{}, err
	}
	if !owner.IsOpen {
		return project.ProjectDto{}, ErrProjectNotOpen
	}
	return owner, nil
}

// placesFor looks up the places of the Project the references may mean: its worktrees and its repositories each only
// when a reference names one.
func (u *ShellUseCase) placesFor(ctx context.Context, owner project.ProjectDto, references ...ShellPlaceReferenceVo) ProjectPlacesDomain {
	places := NewProjectPlacesDomain(owner.RootPath)
	if slices.ContainsFunc(references, func(reference ShellPlaceReferenceVo) bool { return reference.WorktreeID != "" }) {
		places = places.WithWorktrees(u.worktreeLister.ListByProject(ctx, owner.ProjectID))
	}
	if slices.ContainsFunc(references, func(reference ShellPlaceReferenceVo) bool { return reference.RepositoryPlace != "" }) {
		places = places.WithRepositories(u.projectReader.Repositories(ctx, owner.ProjectID))
	}
	return places
}

// ProjectOpened brings back, in their opening order, the Terminals the Developer left open in a Project that has just
// been opened (project.IProjectOpenListener), and their tabs around them. A Terminal whose place is gone or that cannot
// start is forgotten and leaves its tab (its sibling takes its half, a tab left empty is gone); the others still come
// back, and one in no tab gets a tab of its own at the end. A Terminal whose place cannot be looked up now is kept, in
// its tab, for the next open. Nothing comes back in a Project that is not open. The bringing back of one Project waits
// for an earlier one still under way (a close and an open overlapping it), so a Terminal never comes back twice.
func (u *ShellUseCase) ProjectOpened(ctx context.Context, projectID string) {
	defer u.restoring.Lock(projectID)()

	// Bringing the Terminals back does not depend on the caller that opened the Project staying.
	ctx = context.WithoutCancel(ctx)
	owner, err := u.openProject(ctx, projectID)
	if err != nil {
		return
	}
	records, err := u.held.Remembered(ctx, projectID)
	if err != nil {
		slog.Error("list the terminals to bring back", "project", projectID, "error", err)
		return
	}
	references := make([]ShellPlaceReferenceVo, 0, len(records))
	for _, record := range records {
		references = append(references, record.PlaceReference())
	}
	places := u.placesFor(ctx, owner, references...)
	if err := places.WorktreesError(); err != nil {
		slog.Error("list the worktrees of the terminals to bring back", "project", projectID, "error", err)
	}
	if err := places.RepositoriesError(); err != nil {
		slog.Error("find the repositories of the terminals to bring back", "project", projectID, "error", err)
	}
	// waiting are the Terminals kept for the next open; their tabs keep them too.
	waiting := []string{}
	for _, record := range records {
		if _, held := u.held.Find(record.ID); held {
			continue
		}
		place, err := places.PlaceOf(record.PlaceReference())
		if err != nil && !places.IsGone(err) {
			// Whether the place is still there is unknown: the Terminal is kept for the next open.
			waiting = append(waiting, record.ID)
			continue
		}
		if err == nil {
			if _, err = u.start(ctx, record.ToStart(place)); err != nil {
				slog.Warn("bring back a terminal", "project", projectID, "terminal", record.ID, "error", err)
			}
		}
		// A Terminal that cannot come back is forgotten, except while the Daemon stops (Forget keeps it then).
		if err != nil {
			u.held.Forget(ctx, record.ID)
		}
	}
	u.held.SettleTabs(ctx, projectID, waiting)
}

// start runs a shell in its place: a new Terminal, or a remembered one coming back with its identity. The program starts
// while no lock is held, so a slow start never stalls other shells.
func (u *ShellUseCase) start(ctx context.Context, dto StartShellDto) (ShellDto, error) {
	reserved, finished, err := u.held.Reserve(dto)
	if err != nil {
		return ShellDto{}, err
	}
	defer finished()
	process, err := u.processProxy.Start(dto.ToProcessSpec(u.settings.Program))
	if err != nil {
		u.held.Release(reserved)
		return ShellDto{}, err
	}
	live := newLiveShell(dto.ToDomain(reserved, u.clock()), process, u.settings.ScrollbackCapacity)
	// A restored shell is remembered again too: its number may have changed, and a Project close that overlapped the
	// restore may have forgotten it. The record exists before the shell can end by itself, so its end always forgets it.
	refusal := u.held.Remember(ctx, live)
	opened := u.held.Hold(ctx, live, reserved, dto)
	go func() {
		exitCode := live.WaitUntilEnded(u.settings.ExitForgetDelay, u.held.StopBegun())
		// The record is decided before the shell shows as exited, so a shell seen exited is never brought back.
		u.held.RecordEnd(live, exitCode)
		live.LetWatchersGo()
	}()
	if refusal == nil {
		// A project closed while the program was starting has already looked for its shells; look at the project again
		// now that this one can be found, and end the shell when the project is gone.
		_, refusal = u.openProject(ctx, dto.ProjectID)
	}
	if refusal != nil {
		_ = u.Close(context.WithoutCancel(ctx), live.domain.ID())
		return ShellDto{}, refusal
	}
	return opened, nil
}

// List shows the Project's shells oldest first, exited ones included, each with its tab.
func (u *ShellUseCase) List(projectID string) []ShellDto {
	return u.held.List(projectID)
}

// Tabs shows the Project's tabs in order.
func (u *ShellUseCase) Tabs(projectID string) []ShellTabDto {
	return u.held.Tabs(projectID)
}

// Rename gives a running shell the Developer's Terminal Name and remembers it.
func (u *ShellUseCase) Rename(ctx context.Context, dto RenameShellDto) (ShellDto, error) {
	return u.held.Rename(ctx, dto)
}

// Close ends a shell and removes its tab: a running shell is hung up (its programs end with it) and forced to end
// when it is still alive after the grace period. Its session is hung up by the shell's waiter once the shell ended.
func (u *ShellUseCase) Close(ctx context.Context, shellID string) error {
	live, hasExited, err := u.held.LetGo(ctx, shellID)
	if err != nil {
		return err
	}
	u.held.Forget(ctx, shellID)
	if !hasExited {
		live.End(ctx, u.settings.CloseGracePeriod)
	}
	return nil
}

// SendInput types into a running shell.
func (u *ShellUseCase) SendInput(_ context.Context, shellID string, data []byte) error {
	return u.held.ActOnRunning(shellID, func(process agent.IRunningProcess) error {
		_, err := process.Write(data)
		return err
	})
}

// Resize changes the terminal size of a running shell.
func (u *ShellUseCase) Resize(_ context.Context, shellID string, size agent.TerminalSizeVo) error {
	return u.held.ActOnRunning(shellID, func(process agent.IRunningProcess) error { return process.Resize(size) })
}

// HasLiveShellAmongProcessIDs reports whether one of the identifiers is the program of a shell that has not ended.
func (u *ShellUseCase) HasLiveShellAmongProcessIDs(ids []int) bool {
	return u.held.HasLiveAmongProcessIDs(ids)
}

// Watch returns the output kept so far and a watcher for what comes next; an exited shell still replays its last
// output until it is closed.
func (u *ShellUseCase) Watch(_ context.Context, shellID string) ([]byte, *agent.WatchDomain, error) {
	live, found := u.held.Find(shellID)
	if !found {
		return nil, nil, ErrShellNotFound
	}
	replay, watcher := live.scrollback.Watch()
	return replay, watcher, nil
}

// ProjectClosed forgets and ends every shell of a Project that has just been closed (project.IProjectCloseListener).
func (u *ShellUseCase) ProjectClosed(ctx context.Context, projectID string) {
	u.held.CloseProject(ctx, projectID)
	u.closeEach(ctx, u.held.IDsOf(projectID))
}

// ProjectUnregistered forgets the Terminals of a Project that has just been forgotten
// (project.IProjectUnregisterListener).
func (u *ShellUseCase) ProjectUnregistered(ctx context.Context, projectID string) {
	u.held.ForgetProject(ctx, projectID)
}

// BeginStop is called the moment the Daemon begins to stop, before anything else stops: from then on no shell is opened
// and none is forgotten, so a shell that ends while the Daemon stops (a system shutdown ends them all) still comes back.
func (u *ShellUseCase) BeginStop() {
	u.held.BeginStop()
}

// StopAll ends every shell, including those whose open was in progress, and refuses new ones; it is the Daemon's
// stop hook.
func (u *ShellUseCase) StopAll(ctx context.Context) {
	u.held.BeginStop()
	u.held.WaitForOpens()
	u.closeEach(ctx, u.held.AllIDs())
}

// closeEach closes the shells side by side and returns once all have ended.
func (u *ShellUseCase) closeEach(ctx context.Context, shellIDs []string) {
	var group sync.WaitGroup
	for _, id := range shellIDs {
		group.Add(1)
		go func() {
			defer group.Done()
			// A shell closed meanwhile by someone else is already gone, which is what was asked for.
			_ = u.Close(ctx, id)
		}()
	}
	group.Wait()
}
