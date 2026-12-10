package terminals

import "github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"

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
}

// OpenShellDto is the input of opening a terminal in a worktree, in a repository's folder (RepositoryPlace), or, with
// neither, in the project folder.
type OpenShellDto struct {
	ProjectID       string
	WorktreeID      string
	RepositoryPlace string
	Columns         int
	Rows            int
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
