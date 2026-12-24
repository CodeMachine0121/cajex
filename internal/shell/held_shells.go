package shell

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

// reservedNameVo is the Terminal Name held for a shell while its program starts.
type reservedNameVo struct {
	projectID string
	placeName string
	number    int
	name      string
}

// reservedNames is the names held, per Project, by terminals that are being started.
type reservedNames map[string][]reservedNameVo

// Add holds the name.
func (r reservedNames) Add(name reservedNameVo) {
	r[name.projectID] = append(r[name.projectID], name)
}

// Remove lets the name go.
func (r reservedNames) Remove(name reservedNameVo) {
	r[name.projectID] = slices.DeleteFunc(r[name.projectID], func(other reservedNameVo) bool { return other == name })
}

// ToDtos shows the names held in a Project as shells that hold them.
func (r reservedNames) ToDtos(projectID string) []ShellDto {
	dtos := make([]ShellDto, 0, len(r[projectID]))
	for _, name := range r[projectID] {
		dtos = append(dtos, ShellDto{PlaceName: name.placeName, Number: name.number})
	}
	return dtos
}

// heldShells is the shells the Daemon holds, in opening order, the tab each is in, and what is remembered of them. A
// method takes the lock by itself and never calls another one that does while it holds it; the private ones, except
// isStopping, belong to a caller that holds it.
type heldShells struct {
	naming ShellNamingDomain

	mutex  sync.Mutex
	shells map[string]*liveShell
	order  []string
	// records holds the tabs too, which change in the same critical section as the shells they name.
	records shellRecords
	// pending holds the names reserved by terminals that are being started, so two opens never choose the same name.
	pending reservedNames
	// stopping is set once the Daemon begins to stop; from then on no new shell is opened and none is forgotten.
	stopping bool
	// stopBegun is closed with stopping set, so a shell waiting before its end is forgotten stops waiting.
	stopBegun chan struct{}
	// opening counts the opens accepted before stopping began, so a stop can wait for their shells to be held.
	opening sync.WaitGroup
}

// newHeldShells holds no shell yet.
func newHeldShells(repository IShellRepository, tabRepository IShellTabRepository) *heldShells {
	return &heldShells{
		shells: map[string]*liveShell{}, pending: reservedNames{}, stopBegun: make(chan struct{}),
		records: shellRecords{shells: repository, tabs: tabRepository, loadedTabs: map[string]*ShellTabsDomain{}},
	}
}

// isStopping says whether the Daemon has begun to stop; it takes the lock.
func (h *heldShells) isStopping() bool {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	return h.stopping
}

// changeTabs remembers a change to the tabs, except while the Daemon stops: a stop keeps every tab as it was.
func (h *heldShells) changeTabs(ctx context.Context, change ShellTabChangeVo) {
	if !h.stopping {
		h.records.SaveTabs(ctx, change)
	}
}

// drop lets go of a shell: it is no longer listed or found.
func (h *heldShells) drop(shellID string) {
	delete(h.shells, shellID)
	h.order = slices.DeleteFunc(h.order, func(other string) bool { return other == shellID })
}

// idsOf are the shells held for a Project, in opening order.
func (h *heldShells) idsOf(projectID string) []string {
	ids := []string{}
	for _, id := range h.order {
		if h.shells[id].domain.ProjectID() == projectID {
			ids = append(ids, id)
		}
	}
	return ids
}

// dtosOf shows the shells held for a Project, in opening order.
func (h *heldShells) dtosOf(projectID string) []ShellDto {
	dtos := []ShellDto{}
	for _, id := range h.idsOf(projectID) {
		dtos = append(dtos, h.dtoOf(h.shells[id]))
	}
	return dtos
}

// dtoOf shows a shell with its tab.
func (h *heldShells) dtoOf(live *liveShell) ShellDto {
	dto := live.domain.ToDto()
	if tabs := h.records.LoadedTabs(dto.ProjectID); tabs != nil {
		dto.TabID, _ = tabs.TabOf(dto.ShellID)
	}
	return dto
}

// Reserve chooses the name of a shell that is about to start, so no other takes it: a new one, or, for a remembered
// Terminal, its own unless another shell of its place took its number meanwhile. It refuses while the Daemon stops.
// A stop accepted from now on waits until finished is called.
func (h *heldShells) Reserve(dto StartShellDto) (reserved reservedNameVo, finished func(), err error) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	if h.stopping {
		return reservedNameVo{}, nil, ErrDaemonStopping
	}
	h.opening.Add(1)
	existing := append(h.dtosOf(dto.ProjectID), h.pending.ToDtos(dto.ProjectID)...)
	number, name := h.naming.Choose(dto.Place.PlaceName, existing)
	if dto.Remembered != nil {
		number, name = h.naming.Keep(dto.Place.PlaceName, dto.Remembered.Number, dto.Remembered.Name, existing)
	}
	reserved = reservedNameVo{projectID: dto.ProjectID, placeName: dto.Place.PlaceName, number: number, name: name}
	h.pending.Add(reserved)
	return reserved, h.opening.Done, nil
}

// Release gives a reserved name back: its shell did not start.
func (h *heldShells) Release(reserved reservedNameVo) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	h.pending.Remove(reserved)
}

// Remember writes the record of a shell nobody can see yet, so closing its tab always comes after its record exists.
func (h *heldShells) Remember(ctx context.Context, live *liveShell) error {
	return h.records.Save(ctx, live.domain.ToEntity())
}

// Remembered lists the Terminals remembered of a Project, in their opening order.
func (h *heldShells) Remembered(ctx context.Context, projectID string) ([]Shell, error) {
	return h.records.List(ctx, projectID)
}

// Hold holds a shell that has started, its name no longer only reserved, and shows it as it is then. A new shell is put
// in a tab; a remembered one goes back to its own in SettleTabs. Letting the reserved name go and holding the shell is
// one critical section: between the two another open would find the name free.
func (h *heldShells) Hold(ctx context.Context, live *liveShell, reserved reservedNameVo, dto StartShellDto) ShellDto {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	h.pending.Remove(reserved)
	h.shells[live.domain.ID()] = live
	h.order = append(h.order, live.domain.ID())
	if dto.Remembered == nil {
		h.changeTabs(ctx, h.records.Tabs(ctx, dto.ProjectID).PlaceNew(live.domain.ID(), dto.SplitOf))
	}
	return h.dtoOf(live)
}

// RecordEnd records that a shell ended. A shell that ended by itself does not come back; a closed one was forgotten when
// its tab closed. One decision under the lock: a tab close or a Daemon stop either comes before it (and the record
// stays, or was already dropped by the close) or after the record is gone and the shell shows exited; never in between.
// The record store write is local and short, so holding the lock for it stalls nothing noticeably. A shell of a split
// that ended by itself leaves its tab, its sibling taking its half, and is let go as a closed one is; the last shell of
// a tab stays, exited, until its tab is closed.
func (h *heldShells) RecordEnd(live *liveShell, exitCode int) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	shellID := live.domain.ID()
	if _, held := h.shells[shellID]; held && !h.stopping {
		h.records.Delete(context.Background(), shellID)
		if tabs := h.records.LoadedTabs(live.domain.ProjectID()); tabs != nil && !tabs.IsAlone(shellID) {
			h.changeTabs(context.Background(), tabs.Remove(shellID))
			h.drop(shellID)
		}
	}
	live.domain.MarkExited(exitCode)
}

// SettleTabs ends the bringing back of a Project's Terminals: a Terminal that is neither held nor waiting for the next
// open leaves its tab, and one in no tab gets a tab of its own at the end.
func (h *heldShells) SettleTabs(ctx context.Context, projectID string, waiting []string) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	tabs, held := h.records.Tabs(ctx, projectID), h.idsOf(projectID)
	h.changeTabs(ctx, tabs.Keep(append(slices.Clone(held), waiting...)))
	for _, shellID := range held {
		if _, placed := tabs.TabOf(shellID); !placed {
			h.changeTabs(ctx, tabs.Place(shellID))
		}
	}
}

// LetGo takes a shell out of its tab and no longer holds it, and tells whether it had ended by itself before.
func (h *heldShells) LetGo(ctx context.Context, shellID string) (live *liveShell, hasExited bool, err error) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	live, found := h.shells[shellID]
	if !found {
		return nil, false, ErrShellNotFound
	}
	h.drop(shellID)
	close(live.dropped)
	if tabs := h.records.LoadedTabs(live.domain.ProjectID()); tabs != nil && !h.stopping {
		h.changeTabs(ctx, tabs.Remove(shellID))
	}
	return live, live.domain.IsExited(), nil
}

// Forget drops a Terminal's record so it does not come back, unless the Daemon is stopping: a stop keeps every Terminal
// for the next start.
func (h *heldShells) Forget(ctx context.Context, shellID string) {
	if !h.isStopping() {
		h.records.Delete(ctx, shellID)
	}
}

// ForgetProject drops the records of every Terminal of a Project.
func (h *heldShells) ForgetProject(ctx context.Context, projectID string) {
	// The tabs held in memory go first, so a shell ending meanwhile cannot write a tab back once the records are gone.
	h.mutex.Lock()
	h.records.DropTabs(projectID)
	h.mutex.Unlock()
	h.records.DeleteProject(ctx, projectID)
}

// CloseProject forgets a Project's Terminals, unless the Daemon is stopping, and lets go of their tabs: a shell of the
// Project that ends from now on changes no tab.
func (h *heldShells) CloseProject(ctx context.Context, projectID string) {
	if !h.isStopping() {
		h.ForgetProject(ctx, projectID)
	}
	h.mutex.Lock()
	defer h.mutex.Unlock()
	h.records.DropTabs(projectID)
}

// Rename gives a running shell the Developer's Terminal Name and remembers it.
func (h *heldShells) Rename(ctx context.Context, dto RenameShellDto) (ShellDto, error) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	live, found := h.shells[dto.ShellID]
	if !found {
		return ShellDto{}, ErrShellNotFound
	}
	if err := live.domain.Rename(dto.Name); err != nil {
		return ShellDto{}, err
	}
	if err := h.records.Save(ctx, live.domain.ToEntity()); err != nil {
		return ShellDto{}, err
	}
	return h.dtoOf(live), nil
}

// List shows the Project's shells in opening order, exited ones included, each with its tab.
func (h *heldShells) List(projectID string) []ShellDto {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	return h.dtosOf(projectID)
}

// Tabs shows the Project's tabs in order.
func (h *heldShells) Tabs(projectID string) []ShellTabDto {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	if tabs := h.records.LoadedTabs(projectID); tabs != nil {
		return tabs.ToDtos(h.idsOf(projectID))
	}
	return []ShellTabDto{}
}

// Find finds a shell, exited or not.
func (h *heldShells) Find(shellID string) (*liveShell, bool) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	live, found := h.shells[shellID]
	return live, found
}

// Running finds a shell that has not exited.
func (h *heldShells) Running(shellID string) (*liveShell, error) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	live, found := h.shells[shellID]
	if !found {
		return nil, ErrShellNotFound
	}
	if live.domain.IsExited() {
		return nil, ErrShellNotRunning
	}
	return live, nil
}

// ActOnRunning lets act work on the program of a running shell; one that has gone is a shell that is not running.
func (h *heldShells) ActOnRunning(shellID string, act func(process agent.IRunningProcess) error) error {
	live, err := h.Running(shellID)
	if err != nil {
		return err
	}
	if err := act(live.process); !errors.Is(err, agent.ErrAgentNotRunning) {
		return err
	}
	return ErrShellNotRunning
}

// HasLiveAmongProcessIDs reports whether one of the identifiers is the program of a shell that has not ended.
func (h *heldShells) HasLiveAmongProcessIDs(ids []int) bool {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	for _, live := range h.shells {
		if !live.domain.IsExited() && slices.Contains(ids, live.process.ProcessID()) {
			return true
		}
	}
	return false
}

// IDsOf are the shells held for a Project, in opening order.
func (h *heldShells) IDsOf(projectID string) []string {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	return h.idsOf(projectID)
}

// AllIDs are the shells held, in opening order.
func (h *heldShells) AllIDs() []string {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	return slices.Clone(h.order)
}

// BeginStop refuses new shells and forgets none from now on.
func (h *heldShells) BeginStop() {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	if !h.stopping {
		h.stopping = true
		close(h.stopBegun)
	}
}

// StopBegun is closed once the Daemon begins to stop.
func (h *heldShells) StopBegun() <-chan struct{} {
	return h.stopBegun
}

// WaitForOpens waits for the shells whose open was accepted before the Daemon began to stop.
func (h *heldShells) WaitForOpens() {
	h.opening.Wait()
}
