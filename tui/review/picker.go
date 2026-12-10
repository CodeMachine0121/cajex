package review

import (
	"fmt"
	"slices"
	"strings"

	"github.com/CodeMachine0121/cajex/tui/window"
)

// PickerRowVo is one worktree of the picker with what it changed.
type PickerRowVo struct {
	WorktreeID string
	// Repository is the Repository Place of the worktree's repository.
	Repository string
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
	worktree []window.WorktreeDto
	selected int
}

// NewWorktreePickerDomain starts empty.
func NewWorktreePickerDomain() *WorktreePickerDomain { return &WorktreePickerDomain{} }

// Apply fills the picker grouped by repository (ordered by Repository Place), each group in the order of the
// worktrees; counts holds the Changes of those that could be read. The selection stays on the same worktree.
func (p *WorktreePickerDomain) Apply(worktrees []window.WorktreeDto, counts map[string]ChangeListDto) {
	chosen, _ := p.Selected()
	p.worktree = slices.Clone(worktrees)
	slices.SortStableFunc(p.worktree, func(left, right window.WorktreeDto) int {
		return strings.Compare(left.RepositoryPlace, right.RepositoryPlace)
	})
	p.rows = make([]PickerRowVo, 0, len(worktrees))
	for _, worktree := range p.worktree {
		row := PickerRowVo{
			WorktreeID: worktree.WorktreeID, Repository: worktree.RepositoryPlace, Owner: worktree.OwnerName, Branch: worktree.Branch,
			Summary: "…",
		}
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

// HeadingBefore is the repository heading drawn above the row: the first row of each repository gets one, unless every
// worktree is of the repository at the Project Folder itself (then there is nothing to tell apart).
func (p *WorktreePickerDomain) HeadingBefore(index int) (string, bool) {
	if index < 0 || index >= len(p.rows) || !slices.ContainsFunc(p.rows, func(row PickerRowVo) bool { return row.Repository != "." }) {
		return "", false
	}
	if index > 0 && p.rows[index-1].Repository == p.rows[index].Repository {
		return "", false
	}
	return p.rows[index].Repository, true
}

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
func (p *WorktreePickerDomain) Selected() (window.WorktreeDto, bool) {
	if p.selected >= len(p.worktree) {
		return window.WorktreeDto{}, false
	}
	return p.worktree[p.selected], true
}
