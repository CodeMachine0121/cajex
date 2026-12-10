package terminals

import (
	"slices"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// projectFolderLabel is the first row of the chooser: the folder of the project itself.
const projectFolderLabel = "project folder"

// PlaceRowVo is one place a terminal can start in.
type PlaceRowVo struct {
	Label  string
	Folder string
	// WorktreeID is set for a worktree; RepositoryPlace for a Project Repository's own folder; neither for the
	// project folder.
	WorktreeID      string
	RepositoryPlace string
	// Indented rows are worktrees listed under their repository's row.
	Indented bool
}

// DisplayLabel is the label as the chooser draws it: a worktree under its repository's row is indented.
func (r PlaceRowVo) DisplayLabel() string {
	if r.Indented {
		return "  " + r.Label
	}
	return r.Label
}

// PlaceChooserDomain lists where a new terminal may start (the project folder, then each repository's folder with its
// worktrees under it) and tracks the highlighted row.
type PlaceChooserDomain struct {
	rows   []PlaceRowVo
	cursor int
}

// NewPlaceChooserDomain offers the project folder first, then each repository's folder with its worktrees under it.
// Names and folders are made safe to draw.
func NewPlaceChooserDomain(project window.ProjectDto, repositories []window.RepositoryDto, worktrees []window.WorktreeDto) *PlaceChooserDomain {
	chooser := &PlaceChooserDomain{}
	chooser.Refresh(project, repositories, worktrees)
	return chooser
}

// Refresh lists the places again (the Daemon may have learned of worktrees since the chooser opened) and keeps the
// highlight on the same place; when that place is gone it stays on the same row number, within the new list.
func (d *PlaceChooserDomain) Refresh(project window.ProjectDto, repositories []window.RepositoryDto, worktrees []window.WorktreeDto) {
	var sanitizer terminaltext.TerminalTextSanitizer
	highlighted := PlaceRowVo{}
	if len(d.rows) > 0 {
		highlighted = d.rows[d.cursor]
	}
	d.rows = []PlaceRowVo{{Label: projectFolderLabel, Folder: sanitizer.SanitizeLine(project.RootPath)}}
	worktreeRows := func(place string, indented bool) {
		for _, worktree := range worktrees {
			if worktree.RepositoryPlace == place {
				d.rows = append(d.rows, PlaceRowVo{
					Label: sanitizer.SanitizeLine(worktree.OwnerName), Folder: sanitizer.SanitizeLine(worktree.CheckoutPath),
					WorktreeID: worktree.WorktreeID, Indented: indented,
				})
			}
		}
	}
	listed := map[string]bool{}
	for _, repository := range repositories {
		listed[repository.Place] = true
		// The repository at the Project Folder itself is the project folder row.
		if repository.Place != "." {
			d.rows = append(d.rows, PlaceRowVo{
				Label: sanitizer.SanitizeLine(repository.Place), Folder: sanitizer.SanitizeLine(repository.Folder), RepositoryPlace: repository.Place,
			})
		}
		worktreeRows(repository.Place, repository.Place != ".")
	}
	// Worktrees of a repository that is not found any more (moved, or not searched yet) are still places.
	for _, worktree := range worktrees {
		if !listed[worktree.RepositoryPlace] {
			listed[worktree.RepositoryPlace] = true
			worktreeRows(worktree.RepositoryPlace, false)
		}
	}
	if index := slices.IndexFunc(d.rows, func(row PlaceRowVo) bool {
		return row.WorktreeID == highlighted.WorktreeID && row.RepositoryPlace == highlighted.RepositoryPlace
	}); index >= 0 {
		d.cursor = index
	}
	d.cursor = min(d.cursor, len(d.rows)-1)
}

// Rows are the places, the project folder first, then each repository's folder followed by its worktrees.
func (d *PlaceChooserDomain) Rows() []PlaceRowVo { return d.rows }

// Index is the highlighted row.
func (d *PlaceChooserDomain) Index() int { return d.cursor }

// Move moves the highlight, clamped at both ends.
func (d *PlaceChooserDomain) Move(step int) {
	d.cursor = min(max(d.cursor+step, 0), len(d.rows)-1)
}

// Selected is the highlighted row.
func (d *PlaceChooserDomain) Selected() PlaceRowVo { return d.rows[d.cursor] }
