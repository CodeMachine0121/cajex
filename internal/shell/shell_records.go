package shell

import (
	"context"
	"log/slog"
)

// shellRecords is what is remembered of the Terminals: their records, and the tabs of each Project, which are read from
// the record store once. What cannot be written or dropped only costs a Terminal or a layout after a restart, so it is
// logged. The tabs are used only under the lock of heldShells.
type shellRecords struct {
	shells     IShellRepository
	tabs       IShellTabRepository
	loadedTabs map[string]*ShellTabsDomain
}

// Save remembers a Terminal.
func (r *shellRecords) Save(ctx context.Context, record Shell) error {
	return r.shells.Save(ctx, record)
}

// List returns the Terminals remembered of a Project, in their opening order.
func (r *shellRecords) List(ctx context.Context, projectID string) ([]Shell, error) {
	return r.shells.ListByProject(ctx, projectID)
}

// Delete forgets a Terminal.
func (r *shellRecords) Delete(ctx context.Context, shellID string) {
	if err := r.shells.Delete(ctx, shellID); err != nil {
		slog.Error("forget a terminal", "terminal", shellID, "error", err)
	}
}

// DeleteProject forgets every Terminal and every tab of a Project.
func (r *shellRecords) DeleteProject(ctx context.Context, projectID string) {
	if err := r.shells.DeleteByProject(ctx, projectID); err != nil {
		slog.Error("forget the terminals of a project", "project", projectID, "error", err)
	}
	if err := r.tabs.DeleteByProject(ctx, projectID); err != nil {
		slog.Error("forget the tabs of the terminals of a project", "project", projectID, "error", err)
	}
}

// Tabs is the Project's tabs, read from the record store the first time. Tabs that cannot be read start empty, and
// every shell then gets a tab of its own.
func (r *shellRecords) Tabs(ctx context.Context, projectID string) *ShellTabsDomain {
	if tabs, found := r.loadedTabs[projectID]; found {
		return tabs
	}
	records, err := r.tabs.ListByProject(ctx, projectID)
	if err != nil {
		slog.Error("read the tabs of the terminals", "project", projectID, "error", err)
	}
	remembered := make([]ShellTabVo, 0, len(records))
	for _, record := range records {
		remembered = append(remembered, record.ToVo())
	}
	tabs := NewShellTabsDomain(projectID, remembered)
	r.loadedTabs[projectID] = tabs
	return tabs
}

// LoadedTabs is the Project's tabs when they were read already, else nil.
func (r *shellRecords) LoadedTabs(projectID string) *ShellTabsDomain {
	return r.loadedTabs[projectID]
}

// DropTabs lets go of the Project's tabs in memory; the record store keeps them.
func (r *shellRecords) DropTabs(projectID string) {
	delete(r.loadedTabs, projectID)
}

// SaveTabs writes a change to the tabs.
func (r *shellRecords) SaveTabs(ctx context.Context, change ShellTabChangeVo) {
	for _, record := range change.Saved {
		if err := r.tabs.Save(ctx, record); err != nil {
			slog.Error("remember a tab of terminals", "tab", record.ID, "error", err)
		}
	}
	for _, tabID := range change.Deleted {
		if err := r.tabs.Delete(ctx, tabID); err != nil {
			slog.Error("forget a tab of terminals", "tab", tabID, "error", err)
		}
	}
}
