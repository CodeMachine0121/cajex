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
	// SplitOf opens the shell in the place of another one, in the half of its area it splits off.
	SplitOf *ShellSplitDto
}

// Validate refuses a request that names two places, or splits in a way that is not possible.
func (d OpenShellDto) Validate() error {
	namesPlace := d.WorktreeID != "" || d.RepositoryPlace != ""
	switch {
	case d.WorktreeID != "" && d.RepositoryPlace != "":
		return ErrPlaceAmbiguous
	case d.SplitOf == nil:
		return nil
	case namesPlace:
		return ErrSplitAmbiguous
	case d.SplitOf.Direction != SplitSideBySide && d.SplitOf.Direction != SplitStacked:
		return ErrSplitDirectionUnknown
	case d.Size != nil && (d.Size.Columns < MinSplitColumns || d.Size.Rows < MinSplitRows):
		return ErrSplitNoRoom
	}
	return nil
}

// TerminalSize is the size asked for, else the default one.
func (d OpenShellDto) TerminalSize() agent.TerminalSizeVo {
	if d.Size == nil {
		return agent.DefaultTerminalSize
	}
	return *d.Size
}

// PlaceReference is the place asked for.
func (d OpenShellDto) PlaceReference() ShellPlaceReferenceVo {
	return ShellPlaceReferenceVo{WorktreeID: d.WorktreeID, RepositoryPlace: d.RepositoryPlace}
}

// StartShellDto is a shell to start in a place that was found: a new Terminal, or the remembered one coming back.
type StartShellDto struct {
	ProjectID string
	Place     ShellPlaceVo
	Size      agent.TerminalSizeVo
	// Remembered is the record of a Terminal that comes back; nil for a new one.
	Remembered *Shell
	// SplitOf is the shell a new one splits; nil for one in a tab of its own.
	SplitOf *ShellSplitDto
}

// ToProcessSpec is how the shell's program is started. It is never given an agent's token.
func (d StartShellDto) ToProcessSpec(program string) agent.ProcessSpecDto {
	return agent.ProcessSpecDto{
		Command: program, WorkingDirectory: d.Place.Directory, Size: d.Size, Environment: map[string]string{agent.EnvironmentToken: ""},
	}
}

// ToDomain is the running shell under the name reserved for it; a remembered one keeps its identity and opening time.
func (d StartShellDto) ToDomain(reserved reservedNameVo, now time.Time) *ShellDomain {
	if d.Remembered == nil {
		return NewShellDomain(d.ProjectID, d.Place, reserved.name, reserved.number, now)
	}
	renumbered := *d.Remembered
	renumbered.Number, renumbered.Name = reserved.number, reserved.name
	return renumbered.ToDomain(d.Place)
}

// ShellSettingsVo is what every shell runs with.
type ShellSettingsVo struct {
	// Program is the shell program of every Terminal.
	Program            string
	ScrollbackCapacity int
	// CloseGracePeriod is how long a closed shell may take to end before it is forced to.
	CloseGracePeriod time.Duration
	// ExitForgetDelay is how long a shell that ended by itself waits before it is forgotten.
	ExitForgetDelay time.Duration
}

// ShellSplitDto names the shell a new one splits, and which way.
type ShellSplitDto struct {
	ShellID   string
	Direction SplitDirection
}

// RenameShellDto gives a shell the Developer's Terminal Name.
type RenameShellDto struct {
	ShellID string
	Name    string
}

// ShellTabDto is a tab as callers see it.
type ShellTabDto struct {
	TabID  string
	Layout ShellLayoutVo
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
	// TabID is the tab that shows the shell; empty when it is in none.
	TabID string
}
