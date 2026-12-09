package terminals

import (
	"slices"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
	"github.com/CodeMachine0121/cajex/tui/workspace"
)

// projectFolderLabel is the first row of the chooser: the folder of the project itself.
const projectFolderLabel = "project folder"

// PlaceRowVo is one place a terminal can start in.
type PlaceRowVo struct {
	Label  string
	Folder string
	// WorktreeID is empty for the project folder.
	WorktreeID string
}

// PlaceChooserDomain lists where a new terminal may start (the project folder, then each worktree) and tracks the
// highlighted row.
type PlaceChooserDomain struct {
	rows   []PlaceRowVo
	cursor int
}

// NewPlaceChooserDomain offers the project folder first, then one row per worktree in the given order. Names and
// folders are made safe to draw.
func NewPlaceChooserDomain(project workspace.ProjectDto, worktrees []workspace.WorktreeDto) *PlaceChooserDomain {
	chooser := &PlaceChooserDomain{}
	chooser.Refresh(project, worktrees)
	return chooser
}

// Refresh lists the places again (the Daemon may have learned of worktrees since the chooser opened) and keeps the
// highlight on the same place; when that place is gone it stays on the same row number, within the new list.
func (d *PlaceChooserDomain) Refresh(project workspace.ProjectDto, worktrees []workspace.WorktreeDto) {
	var sanitizer terminaltext.TerminalTextSanitizer
	highlighted := PlaceRowVo{}
	if len(d.rows) > 0 {
		highlighted = d.rows[d.cursor]
	}
	d.rows = []PlaceRowVo{{Label: projectFolderLabel, Folder: sanitizer.SanitizeLine(project.RootPath)}}
	for _, worktree := range worktrees {
		d.rows = append(d.rows, PlaceRowVo{
			Label: sanitizer.SanitizeLine(worktree.OwnerName), Folder: sanitizer.SanitizeLine(worktree.CheckoutPath), WorktreeID: worktree.WorktreeID,
		})
	}
	if index := slices.IndexFunc(d.rows, func(row PlaceRowVo) bool { return row.WorktreeID == highlighted.WorktreeID }); index >= 0 {
		d.cursor = index
	}
	d.cursor = min(d.cursor, len(d.rows)-1)
}

// Rows are the places, the project folder first.
func (d *PlaceChooserDomain) Rows() []PlaceRowVo { return d.rows }

// Index is the highlighted row.
func (d *PlaceChooserDomain) Index() int { return d.cursor }

// Move moves the highlight, clamped at both ends.
func (d *PlaceChooserDomain) Move(step int) {
	d.cursor = min(max(d.cursor+step, 0), len(d.rows)-1)
}

// Selected is the highlighted row.
func (d *PlaceChooserDomain) Selected() PlaceRowVo { return d.rows[d.cursor] }
