package review

import (
	"fmt"
	"slices"

	"github.com/CodeMachine0121/cajex/tui/workspace"
)

// PickerRowVo is one worktree of the picker with what it changed.
type PickerRowVo struct {
	WorktreeID string
	Owner      string
	Branch     string
	// Summary is "3 files", "1 file", "no changes", or "…" while the counts are not known.
	Summary   string
	Added     int
	Removed   int
	HasCounts bool
}

// WorktreePickerDomain lists the Current Project's worktrees with what each changed.
type WorktreePickerDomain struct {
	rows     []PickerRowVo
	worktree []workspace.WorktreeDto
	selected int
}

// NewWorktreePickerDomain starts empty.
func NewWorktreePickerDomain() *WorktreePickerDomain { return &WorktreePickerDomain{} }

// Apply fills the picker in the order of the worktrees; counts holds the Changes of those that could be read. The
// selection stays on the same worktree.
func (p *WorktreePickerDomain) Apply(worktrees []workspace.WorktreeDto, counts map[string]ChangeListDto) {
	chosen, _ := p.Selected()
	p.worktree = slices.Clone(worktrees)
	p.rows = make([]PickerRowVo, 0, len(worktrees))
	for _, worktree := range worktrees {
		row := PickerRowVo{WorktreeID: worktree.WorktreeID, Owner: worktree.OwnerName, Branch: worktree.Branch, Summary: "…"}
		if list, known := counts[worktree.WorktreeID]; known {
			row.HasCounts, row.Added, row.Removed = true, list.AddedLines, list.RemovedLines
			row.Summary = summaryOf(list)
		}
		p.rows = append(p.rows, row)
	}
	p.Select(chosen.WorktreeID)
}

func summaryOf(list ChangeListDto) string {
	switch list.FileCount {
	case 0:
		return "no changes"
	case 1:
		return "1 file"
	}
	return fmt.Sprintf("%d files", list.FileCount)
}

// Rows are the picker's rows.
func (p *WorktreePickerDomain) Rows() []PickerRowVo { return p.rows }

// Select puts the selection on a worktree; an unknown one leaves it where it is, clamped to the list.
func (p *WorktreePickerDomain) Select(worktreeID string) {
	if index := slices.IndexFunc(p.rows, func(row PickerRowVo) bool { return row.WorktreeID == worktreeID }); index >= 0 {
		p.selected = index
	}
	p.selected = max(min(p.selected, len(p.rows)-1), 0)
}

// Move moves the selection, stopping at both ends.
func (p *WorktreePickerDomain) Move(delta int) {
	p.selected = max(min(p.selected+delta, len(p.rows)-1), 0)
}

// SelectedIndex is the selected row.
func (p *WorktreePickerDomain) SelectedIndex() int { return p.selected }

// Selected is the selected worktree.
func (p *WorktreePickerDomain) Selected() (workspace.WorktreeDto, bool) {
	if p.selected >= len(p.worktree) {
		return workspace.WorktreeDto{}, false
	}
	return p.worktree[p.selected], true
}
