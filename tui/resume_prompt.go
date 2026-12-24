package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/internal/utilities/plural"
	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// ResumePromptDomain is the pop-up that offers to resume the agents of a project that was just entered.
type ResumePromptDomain struct {
	project window.ProjectDto
	count   int
	resume  func() tea.Cmd
}

// NewResumePromptDomain offers to resume count agents of the project.
func NewResumePromptDomain(project window.ProjectDto, count int, resume func() tea.Cmd) *ResumePromptDomain {
	return &ResumePromptDomain{project: project, count: count, resume: resume}
}

func (r *ResumePromptDomain) Focus() FocusVo { return FocusResumeConfirm }

func (r *ResumePromptDomain) KeyHints() []page.KeyHintVo { return hintsResumeConfirm }

// HandleKey resumes with enter and leaves the agents as they are with esc.
func (r *ResumePromptDomain) HandleKey(key tea.KeyPressMsg) (page.PopUpAnswerVo, tea.Cmd) {
	switch key.String() {
	case "enter":
		return page.PopUpAccepted, r.resume()
	case "esc":
		return page.PopUpDismissed, nil
	}
	return page.PopUpPending, nil
}

func (r *ResumePromptDomain) View(width, _ int) []string {
	boxWidth := popUpWidth(width)
	lines := wrapStyled("Resume "+plural.Count(r.count, "agent", "agents")+" of "+r.project.DisplayName()+"?", boxWidth-2, canvas.StyleTextBold)
	lines = append(lines, "", renderHints(hintsResumeConfirm, canvas.StyleTextBold))
	return canvas.PopUp("Resume project", lines, boxWidth)
}
