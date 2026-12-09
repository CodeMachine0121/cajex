package tui

import (
	"strings"

	"github.com/CodeMachine0121/cajex/tui/workspace"
)

// SwitcherRowVo is one row of the project switcher: a project, or the "+ Add project" row.
type SwitcherRowVo struct {
	Project workspace.ProjectDto
	// IsAdd marks the last row, which adds a project instead of choosing one.
	IsAdd bool
}

// ProjectSwitcherDomain filters the registered projects by name and tracks the highlighted row; the "+ Add project"
// row is always last.
type ProjectSwitcherDomain struct {
	projects []workspace.ProjectDto
	rows     []SwitcherRowVo
	cursor   int
}

// NewProjectSwitcherDomain lists every project, with the cursor on the current one.
func NewProjectSwitcherDomain(projects []workspace.ProjectDto, currentProjectID string) *ProjectSwitcherDomain {
	switcher := &ProjectSwitcherDomain{projects: projects}
	switcher.Filter("")
	for index, row := range switcher.rows {
		if !row.IsAdd && row.Project.ProjectID == currentProjectID {
			switcher.cursor = index
		}
	}
	return switcher
}

// Filter keeps the projects whose name contains every word of the query, ignoring case, and highlights the first row.
func (s *ProjectSwitcherDomain) Filter(query string) {
	words := strings.Fields(strings.ToLower(query))
	s.rows = nil
	s.cursor = 0
	for _, project := range s.projects {
		name := strings.ToLower(project.DisplayName())
		matched := true
		for _, word := range words {
			matched = matched && strings.Contains(name, word)
		}
		if matched {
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
