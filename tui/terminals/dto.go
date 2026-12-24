package terminals

import (
	"strings"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

// ShellDto is one terminal of a project: a shell the Developer owns, kept by the Daemon.
type ShellDto struct {
	ShellID   string
	ProjectID string
	// Name is the Terminal Name: "main", "auth-worker", "main (2)".
	Name string
	// WorktreeID is empty for a terminal in the project folder.
	WorktreeID       string
	WorkingDirectory string
	Exited           bool
	// TabID is the tab the Daemon keeps the terminal in; empty when it is in none.
	TabID string
}

// OpenShellDto is the input of opening a terminal in a worktree, in a repository's folder (RepositoryPlace), or, with
// neither, in the project folder.
type OpenShellDto struct {
	ProjectID       string
	WorktreeID      string
	RepositoryPlace string
	Columns         int
	Rows            int
	// SplitOf opens the terminal in the place of another one, in the half of its area it splits off.
	SplitOf *ShellSplitDto
}

// ShellSplitDto names the terminal a new one splits, and which way.
type ShellSplitDto struct {
	ShellID   string
	Direction SplitDirectionVo
}

// TerminalTabVo is one tab of the Terminals page: the Daemon's identity of it and how it is split.
type TerminalTabVo struct {
	TabID  string
	Layout SplitLayoutVo
}

// DisplayName is the terminal's name made safe to draw: escape and control sequences are dropped so a name can never
// repaint the window.
func (s ShellDto) DisplayName() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(s.Name)
}

// TabLabel is what the terminal's tab reads: its name, and "· exited" once its shell ended.
func (s ShellDto) TabLabel() string {
	if s.Exited {
		return s.DisplayName() + " · exited"
	}
	return s.DisplayName()
}

// DisplayFolder is the terminal's folder made safe to draw, with the Developer's home folder shortened to ~.
func (s ShellDto) DisplayFolder(userHome string) string {
	var sanitizer terminaltext.TerminalTextSanitizer
	folder, home := sanitizer.SanitizeLine(s.WorkingDirectory), strings.TrimSuffix(userHome, "/")
	switch {
	case userHome == "":
		return folder
	case folder == userHome:
		return "~"
	case strings.HasPrefix(folder, home+"/"):
		return "~" + strings.TrimPrefix(folder, home)
	}
	return folder
}
