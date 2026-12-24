package review

import (
	"image/color"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

const (
	pickerTitle        = "Pick a worktree to review"
	pickerMinimumWidth = 58
	pickerColumnGap    = 3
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

// View draws the row with its owner and branch in columns of these widths; the selected row stands on a bar.
func (r PickerRowVo) View(ownerWidth, branchWidth int, isSelected bool) string {
	var background color.Color
	paintOwner := paint
	if isSelected {
		background, paintOwner = canvas.ColourBar, paintBold
	}
	mark := paint(" ", canvas.ColourText, background)
	if isSelected {
		mark = paint("▌", canvas.ColourAmber, background)
	}
	owner, branch := sanitizer.SanitizeLine(r.Owner), sanitizer.SanitizeLine(r.Branch)
	line := mark + paint(" ", canvas.ColourText, background) + paintOwner(owner, canvas.ColourText, background) +
		paint(strings.Repeat(" ", ownerWidth-ansi.StringWidth(owner)+pickerColumnGap), canvas.ColourText, background) +
		paint(branch, canvas.ColourTextMuted, background) +
		paint(strings.Repeat(" ", branchWidth-ansi.StringWidth(branch)+pickerColumnGap), canvas.ColourText, background)
	switch {
	case !r.HasCounts:
		return line + paint(r.Summary, canvas.ColourText, background)
	case r.Summary == "no changes":
		return line + paint(r.Summary, canvas.ColourTextMuted, background)
	}
	return line + paint(r.Summary, canvas.ColourText, background) + paint("  ", canvas.ColourText, background) +
		paintCounts(r.Added, r.Removed, canvas.ColourEmerald, canvas.ColourRose, background)
}

// WorktreePickerDomain lists the Current Project's worktrees with what each changed.
type WorktreePickerDomain struct {
	rows      []PickerRowVo
	worktrees []window.WorktreeDto
	selected  int
	isOpen    bool
}

// NewWorktreePickerDomain starts empty.
func NewWorktreePickerDomain() *WorktreePickerDomain { return &WorktreePickerDomain{} }

// Open shows the picker with the worktrees, whose counts are not known yet, and selects the one under review.
func (p *WorktreePickerDomain) Open(worktrees []window.WorktreeDto, reviewedID string) {
	p.isOpen = true
	p.Apply(worktrees, nil)
	p.Select(reviewedID)
}

// Close hides the picker.
func (p *WorktreePickerDomain) Close() { p.isOpen = false }

// IsOpen is true while the picker is shown.
func (p *WorktreePickerDomain) IsOpen() bool { return p.isOpen }

// Lists is true when the picker shows these worktrees and no others.
func (p *WorktreePickerDomain) Lists(worktrees []window.WorktreeDto) bool {
	return len(p.rows) == len(worktrees) && !slices.ContainsFunc(worktrees, func(worktree window.WorktreeDto) bool {
		return !slices.ContainsFunc(p.rows, func(row PickerRowVo) bool { return row.WorktreeID == worktree.WorktreeID })
	})
}

// HandleKey moves the selection; enter accepts the selected worktree, esc, or enter in an empty picker, chooses none.
func (p *WorktreePickerDomain) HandleKey(key tea.KeyPressMsg) page.PopUpAnswerVo {
	switch key.String() {
	case "up", "k":
		p.Move(-1)
	case "down", "j":
		p.Move(1)
	case "esc":
		return page.PopUpDismissed
	case "enter":
		if len(p.rows) == 0 {
			return page.PopUpDismissed
		}
		return page.PopUpAccepted
	}
	return page.PopUpPending
}

// Apply fills the picker grouped by repository (ordered by Repository Place), each group in the order of the
// worktrees; counts holds the Changes of those that could be read. The selection stays on the same worktree.
func (p *WorktreePickerDomain) Apply(worktrees []window.WorktreeDto, counts map[string]ChangeListDto) {
	chosen, _ := p.Selected()
	p.worktrees = slices.Clone(worktrees)
	slices.SortStableFunc(p.worktrees, func(left, right window.WorktreeDto) int {
		return strings.Compare(left.RepositoryPlace, right.RepositoryPlace)
	})
	p.rows = make([]PickerRowVo, 0, len(worktrees))
	for _, worktree := range p.worktrees {
		row := PickerRowVo{
			WorktreeID: worktree.WorktreeID, Repository: worktree.RepositoryPlace, Owner: worktree.OwnerName, Branch: worktree.Branch,
			Summary: "…",
		}
		if list, known := counts[worktree.WorktreeID]; known {
			row.HasCounts, row.Added, row.Removed = true, list.AddedLines, list.RemovedLines
			row.Summary = list.Summary()
		}
		p.rows = append(p.rows, row)
	}
	p.Select(chosen.WorktreeID)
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
	if p.selected >= len(p.worktrees) {
		return window.WorktreeDto{}, false
	}
	return p.worktrees[p.selected], true
}

// View is the picker as a pop-up for a page of pageWidth columns, naming the project its worktrees belong to.
func (p *WorktreePickerDomain) View(pageWidth int, projectName string) []string {
	widest := pageWidth - 4
	if len(p.rows) == 0 {
		empty := paint(sanitizer.SanitizeLine("No worktrees in "+projectName+" yet."), canvas.ColourTextMuted, nil)
		return canvas.PopUp(pickerTitle, []string{"", " " + empty}, min(widest, pickerMinimumWidth))
	}
	ownerWidth, branchWidth := 0, 0
	for _, row := range p.rows {
		ownerWidth = max(ownerWidth, ansi.StringWidth(sanitizer.SanitizeLine(row.Owner)))
		branchWidth = max(branchWidth, ansi.StringWidth(sanitizer.SanitizeLine(row.Branch)))
	}
	width, rows := pickerMinimumWidth, make([]string, 0, len(p.rows))
	for index, row := range p.rows {
		rows = append(rows, row.View(ownerWidth, branchWidth, index == p.selected))
		width = max(width, ansi.StringWidth(rows[index])+6)
	}
	width = min(widest, width)
	lines := []string{""}
	for index, row := range rows {
		if heading, shown := p.HeadingBefore(index); shown {
			lines = append(lines, " "+paintBold(sanitizer.SanitizeLine(heading), canvas.ColourTextMuted, nil))
		}
		if index == p.selected {
			row = padOn(row, width-2, canvas.ColourBar)
		}
		lines = append(lines, row, "")
	}
	lines = append(lines, "", " "+paint(sanitizer.SanitizeLine("Only worktrees of "+projectName+" are listed."), canvas.ColourTextMuted, nil))
	return canvas.PopUp(pickerTitle, lines, width)
}
