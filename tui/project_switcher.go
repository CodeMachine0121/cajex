package tui

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// SwitcherRowVo is one row of the project switcher: a project, or the "+ Add project" row.
type SwitcherRowVo struct {
	Project window.ProjectDto
	// IsAdd marks the last row, which adds a project instead of choosing one.
	IsAdd bool
}

// SwitcherActionsVo is what the project switcher does with the highlighted row.
type SwitcherActionsVo struct {
	Add    func() tea.Cmd
	Choose func(project window.ProjectDto) tea.Cmd
	Resume func(project window.ProjectDto) tea.Cmd
	Delete func(project window.ProjectDto) tea.Cmd
}

// ProjectSwitcherDomain is the pop-up that finds a registered project by its name; the "+ Add project" row is always
// last.
type ProjectSwitcherDomain struct {
	window   *window.WindowDomain
	actions  SwitcherActionsVo
	input    textinput.Model
	projects []window.ProjectDto
	rows     []SwitcherRowVo
	cursor   int
}

// NewProjectSwitcherDomain lists every project, with the cursor on the current one.
func NewProjectSwitcherDomain(shown *window.WindowDomain, actions SwitcherActionsVo) *ProjectSwitcherDomain {
	switcher := &ProjectSwitcherDomain{window: shown, actions: actions, input: textinput.New(), projects: shown.Projects()}
	switcher.input.Prompt = ""
	switcher.input.Placeholder = "find a project"
	switcher.input.Focus()
	switcher.Filter("")
	current, _ := shown.CurrentProject()
	for index, row := range switcher.rows {
		if !row.IsAdd && row.Project.ProjectID == current.ProjectID {
			switcher.cursor = index
		}
	}
	return switcher
}

func (s *ProjectSwitcherDomain) Focus() FocusVo { return FocusProjectSwitcher }

func (s *ProjectSwitcherDomain) KeyHints() []page.KeyHintVo { return hintsProjectSwitcher }

// HandleKey moves the highlight, acts on the highlighted row, and types everything else into the query. The add row can
// be neither resumed nor deleted.
func (s *ProjectSwitcherDomain) HandleKey(key tea.KeyPressMsg) (page.PopUpAnswerVo, tea.Cmd) {
	row := s.Chosen()
	switch text := key.String(); {
	case text == "esc":
		return page.PopUpDismissed, nil
	case text == "up":
		s.Move(-1)
	case text == "down":
		s.Move(1)
	case text == "enter" && row.IsAdd:
		return page.PopUpAccepted, s.actions.Add()
	case text == "enter":
		return page.PopUpAccepted, s.actions.Choose(row.Project)
	case (text == "ctrl+r" || text == "ctrl+d") && row.IsAdd:
	case text == "ctrl+r":
		return page.PopUpAccepted, s.actions.Resume(row.Project)
	case text == "ctrl+d":
		return page.PopUpAccepted, s.actions.Delete(row.Project)
	default:
		s.input, _ = s.input.Update(key)
		s.Filter(s.input.Value())
	}
	return page.PopUpPending, nil
}

// HandlePaste adds pasted text to the query.
func (s *ProjectSwitcherDomain) HandlePaste(paste tea.PasteMsg) tea.Cmd {
	input, cmd := s.input.Update(paste)
	s.input = input
	s.Filter(s.input.Value())
	return cmd
}

func (s *ProjectSwitcherDomain) View(width, _ int) []string {
	boxWidth := popUpWidth(width)
	lines := []string{s.input.View(), ""}
	current, _ := s.window.CurrentProject()
	for index, row := range s.Rows() {
		isSelected := index == s.Cursor()
		if row.IsAdd {
			lines = append(lines, canvas.Gutter(isSelected, true)+canvas.RowText("+ Add project", isSelected, true))
			continue
		}
		marker := canvas.StyleMuted.Render("○")
		if row.Project.Open {
			marker = canvas.StyleCyan.Render("●")
		}
		note := ""
		if row.Project.ProjectID == current.ProjectID {
			note = canvas.StyleAmber.Render("current") + " "
		}
		lines = append(lines, canvas.Spread(canvas.Gutter(isSelected, true)+marker+" "+canvas.RowText(row.Project.DisplayName(), isSelected, true), note, boxWidth-2))
	}
	return canvas.PopUp("Projects", lines, boxWidth)
}

// Filter keeps the projects whose name contains every word of the query, ignoring case, and highlights the first row.
func (s *ProjectSwitcherDomain) Filter(query string) {
	s.rows = nil
	s.cursor = 0
	for _, project := range s.projects {
		if containsEveryWord(project.DisplayName(), query) {
			s.rows = append(s.rows, SwitcherRowVo{Project: project})
		}
	}
	s.rows = append(s.rows, SwitcherRowVo{IsAdd: true})
}

// Rows are the matching projects followed by the add row.
func (s *ProjectSwitcherDomain) Rows() []SwitcherRowVo { return s.rows }

// Cursor is the highlighted row.
func (s *ProjectSwitcherDomain) Cursor() int { return s.cursor }

// Move moves the highlight, clamped at both ends.
func (s *ProjectSwitcherDomain) Move(delta int) {
	s.cursor = min(max(s.cursor+delta, 0), len(s.rows)-1)
}

// Chosen is the highlighted row.
func (s *ProjectSwitcherDomain) Chosen() SwitcherRowVo { return s.rows[s.cursor] }
