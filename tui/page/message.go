// Package page is what the window's frame and its pages say to each other: the messages a page sends up to the frame,
// the ids of the actions both can run, and the hints a page shows on the bottom line.
package page

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// ActionTimeout is how long one change at the Daemon may take.
const ActionTimeout = 5 * time.Second

// StatusLevelVo is how a status message is coloured: emerald success, amber warning, rose error.
type StatusLevelVo int

// The status levels.
const (
	LevelSuccess StatusLevelVo = iota
	LevelWarning
	LevelError
)

// Messages a page sends to the frame, and the one the frame broadcasts to every page.
type (
	// StatusMsg asks the frame to show a message on the bottom line.
	StatusMsg struct {
		Text  string
		Level StatusLevelVo
	}
	// FrameActionMsg asks the frame to run one of its actions.
	FrameActionMsg struct{ ID string }
	// PageSwitchMsg asks the frame to show another page, 1-based, for a target.
	PageSwitchMsg struct {
		Page   int
		Target TargetVo
	}
	// TypingEndedMsg tells the frame that typing into a terminal ended by itself, and why.
	TypingEndedMsg struct{ Name, Reason string }
	// MergeWorktreeMsg asks the frame to merge a worktree into its base branch.
	MergeWorktreeMsg struct{ WorktreeID string }
	// ActionDoneMsg tells the frame that a change at the Daemon was made: it says so and refreshes.
	ActionDoneMsg struct{ Text string }
	// ActionFailedMsg tells the frame that a change at the Daemon was refused or could not be made: it says why and
	// refreshes.
	ActionFailedMsg struct{ Err error }
	// SnapshotChangedMsg tells every page that the window's snapshot (projects, agents, worktrees) changed.
	SnapshotChangedMsg struct{}
)

// StatusCmd tells the frame to show a message on the bottom line.
func StatusCmd(text string, level StatusLevelVo) tea.Cmd {
	return func() tea.Msg { return StatusMsg{Text: text, Level: level} }
}

// FrameCmd asks the frame to run one of its actions.
func FrameCmd(id string) tea.Cmd {
	return func() tea.Msg { return FrameActionMsg{ID: id} }
}

// TargetVo says why a page was opened: the worktree, agent or Board the Developer asked for. The zero value is a plain
// page switch.
type TargetVo struct {
	WorktreeID  string
	AgentID     string
	BoardID     string
	SelectBoard bool
}
