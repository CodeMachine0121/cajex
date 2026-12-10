package shell

import (
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

// OpenShellDto asks for a new shell in a Project: in a worktree (WorktreeID), in a Project Repository's folder
// (RepositoryPlace), or, with neither, in the Project Folder. A nil Size means 80 by 24.
type OpenShellDto struct {
	ProjectID       string
	WorktreeID      string
	RepositoryPlace string
	Size            *agent.TerminalSizeVo
}

// ShellDto is a shell as callers see it.
type ShellDto struct {
	ShellID          string
	ProjectID        string
	Name             string
	PlaceName        string
	Number           int
	WorktreeID       string
	RepositoryPlace  string
	WorkingDirectory string
	Status           ShellStatus
	ExitCode         *int
	CreatedAt        time.Time
}
