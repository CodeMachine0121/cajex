package review

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// ReviewTargetDomain is what the page reviews: a Worktree of a project, and which of its Changes.
type ReviewTargetDomain struct {
	settings  *ReviewSettingsDomain
	projectID string
	worktree  window.WorktreeDto
	chosen    bool
	// wantedID is a Worktree that was asked for before the window knew it.
	wantedID string
}

// NewReviewTargetDomain starts with nothing under review.
func NewReviewTargetDomain(settings *ReviewSettingsDomain) *ReviewTargetDomain {
	return &ReviewTargetDomain{settings: settings}
}

// Follow makes a project the current one; true when it replaces another.
func (t *ReviewTargetDomain) Follow(projectID string) bool {
	switched := t.projectID != "" && projectID != t.projectID
	t.projectID = projectID
	return switched
}

// Want remembers a Worktree the window does not know yet.
func (t *ReviewTargetDomain) Want(worktreeID string) { t.wantedID = worktreeID }

// TakeWanted is the Worktree asked for before, once the window knows it; it is handed out once.
func (t *ReviewTargetDomain) TakeWanted(current *window.WindowDomain) (window.WorktreeDto, bool) {
	worktree, known := current.WorktreeByID(t.wantedID)
	if t.wantedID == "" || !known {
		return window.WorktreeDto{}, false
	}
	t.wantedID = ""
	return worktree, true
}

// Choose puts a Worktree under review.
func (t *ReviewTargetDomain) Choose(worktree window.WorktreeDto) {
	t.worktree, t.chosen = worktree, true
}

// Clear takes the Worktree out of review.
func (t *ReviewTargetDomain) Clear() { t.worktree, t.chosen = window.WorktreeDto{}, false }

// IsChosen is true while a Worktree is under review.
func (t *ReviewTargetDomain) IsChosen() bool { return t.chosen }

// WorktreeID is the Worktree under review, empty for none.
func (t *ReviewTargetDomain) WorktreeID() string { return t.worktree.WorktreeID }

// ProjectID is the project whose Worktrees can be reviewed.
func (t *ReviewTargetDomain) ProjectID() string { return t.projectID }

// IsGoneFrom is true when the window no longer has the Worktree under review.
func (t *ReviewTargetDomain) IsGoneFrom(current *window.WindowDomain) bool {
	_, known := current.WorktreeByID(t.worktree.WorktreeID)
	return t.chosen && !known
}

// Query asks for the Changes the settings let through.
func (t *ReviewTargetDomain) Query() ChangeQueryDto {
	return ChangeQueryDto{ProjectID: t.projectID, WorktreeID: t.worktree.WorktreeID, Range: t.settings.Range(), IgnoreWhitespace: t.settings.IgnoreWhitespace()}
}

// FileQuery asks for one file of them; the lines of a large one come only when includeLarge is true.
func (t *ReviewTargetDomain) FileQuery(filePath string, includeLarge bool) FileChangeQueryDto {
	return FileChangeQueryDto{ChangeQueryDto: t.Query(), Path: filePath, IncludeLarge: includeLarge}
}

// ViewedQuery names a file to tick off or untick.
func (t *ReviewTargetDomain) ViewedQuery(filePath string) ViewedQueryDto {
	return ViewedQueryDto{ProjectID: t.projectID, WorktreeID: t.worktree.WorktreeID, Path: filePath}
}

// View is the toolbar: what is under review on the left, the settings on the right. In a narrow window the branches go
// first, then the names of the settings.
func (t *ReviewTargetDomain) View(width int) string {
	if !t.chosen {
		return padTo(" "+paint("Reviewing", canvas.ColourTextMuted, nil)+" "+paint("nothing yet", canvas.ColourText, nil), width)
	}
	branch := sanitizer.SanitizeLine(t.worktree.Branch)
	owner := sanitizer.SanitizeLine(t.worktree.OwnerName)
	if owner == "" {
		owner = branch
	}
	chip := " " + paintBold(" "+owner+" ▾ ", canvas.ColourText, canvas.ColourBar)
	branches := paint(" "+branch+" → "+sanitizer.SanitizeLine(t.worktree.BaseBranch), canvas.ColourTextMuted, nil)
	named, bare := make([]string, 0), make([]string, 0)
	for _, group := range t.settings.ButtonGroups(width) {
		buttons := group.View()
		named = append(named, paint(group.Name+" ", canvas.ColourTextMuted, nil)+buttons)
		bare = append(bare, buttons)
	}
	divider := paint("  │  ", canvas.ColourTextMuted, nil)
	left, right := chip, strings.Join(bare, divider)+" "
	for _, wider := range [][2]string{{chip + branches, strings.Join(named, divider) + " "}, {chip, strings.Join(named, divider) + " "}} {
		if ansi.StringWidth(wider[0])+ansi.StringWidth(wider[1]) <= width {
			left, right = wider[0], wider[1]
			break
		}
	}
	gap := max(width-ansi.StringWidth(left)-ansi.StringWidth(right), 0)
	return padTo(left+strings.Repeat(" ", gap)+right, width)
}
