// Package shell owns the Developer's own shells: one terminal program per Terminal, kept in the Daemon per Project.
// A shell is never an Agent and never goes through the agent code path.
package shell

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

var (
	// ErrShellNotFound means no shell has that identifier.
	ErrShellNotFound = domainerror.New(domainerror.NotFound, "shell not found")
	// ErrShellNotRunning means the shell has already exited.
	ErrShellNotRunning = domainerror.New(domainerror.FailedPrecondition, "shell is not running")
	// ErrProjectNotOpen means shells can only be opened in an open Project.
	ErrProjectNotOpen = domainerror.New(domainerror.FailedPrecondition, "project is not open")
	// ErrWorktreeNotInProject means the worktree is not one of the Project's worktrees.
	ErrWorktreeNotInProject = domainerror.New(domainerror.NotFound, "worktree not found in this project")
	// ErrRepositoryNotInProject means no Project Repository has that Repository Place.
	ErrRepositoryNotInProject = domainerror.New(domainerror.NotFound, "repository not found in this project")
	// ErrPlaceAmbiguous means a worktree and a repository folder were both asked for.
	ErrPlaceAmbiguous = domainerror.New(domainerror.InvalidArgument, "choose a worktree or a repository folder, not both")
	// ErrDaemonStopping means the Daemon is stopping and opens no new shell.
	ErrDaemonStopping = domainerror.New(domainerror.FailedPrecondition, "daemon is stopping")
)

const (
	// mainPlaceName is the Terminal Name of a shell in the project folder.
	mainPlaceName      = "main"
	shellIDPrefix      = "sh-"
	shellIdentityBytes = 4
)

// ShellStatus tells whether the shell program is still running.
type ShellStatus string

const (
	// ShellStatusRunning means the shell program is alive.
	ShellStatusRunning ShellStatus = "running"
	// ShellStatusExited means the shell program has ended.
	ShellStatusExited ShellStatus = "exited"
)

// ShellPlaceVo is where a shell starts: the project folder, a Project Repository's folder or one worktree of the
// Project.
type ShellPlaceVo struct {
	WorktreeID      string
	RepositoryPlace string
	Directory       string
	PlaceName       string
}

// NewProjectFolderPlaceVo is the place of a shell in the project folder.
func NewProjectFolderPlaceVo(rootPath string) ShellPlaceVo {
	return ShellPlaceVo{Directory: rootPath, PlaceName: mainPlaceName}
}

// NewRepositoryPlaceVo is the place of a shell in a Project Repository's folder, named after its Repository Place.
func NewRepositoryPlaceVo(repositoryPlace, folder string) ShellPlaceVo {
	return ShellPlaceVo{RepositoryPlace: repositoryPlace, Directory: folder, PlaceName: repositoryPlace}
}

// NewWorktreePlaceVo is the place of a shell in a worktree, named after the Worktree Owner.
func NewWorktreePlaceVo(worktreeID, checkoutPath, ownerName string) ShellPlaceVo {
	return ShellPlaceVo{WorktreeID: worktreeID, Directory: checkoutPath, PlaceName: ownerName}
}

// ShellNamingDomain chooses Terminal Names.
type ShellNamingDomain struct{}

// Choose gives the next shell of a place its number and Terminal Name: the lowest free number among the shells of the
// same place (exited shells keep theirs until closed), named "main", "main (2)", "main (3)".
func (n ShellNamingDomain) Choose(place string, existing []ShellDto) (int, string) {
	taken := map[int]bool{}
	for _, other := range existing {
		if other.PlaceName == place {
			taken[other.Number] = true
		}
	}
	number := 1
	for taken[number] {
		number++
	}
	return number, n.nameOf(place, number)
}

// Keep gives a remembered shell its own number back when no other shell of its place holds it, and the next free
// number otherwise.
func (n ShellNamingDomain) Keep(place string, number int, existing []ShellDto) (int, string) {
	for _, other := range existing {
		if other.PlaceName == place && other.Number == number {
			return n.Choose(place, existing)
		}
	}
	return number, n.nameOf(place, number)
}

// nameOf is the Terminal Name of a place's shell with that number: "main", "main (2)", "main (3)".
func (ShellNamingDomain) nameOf(place string, number int) string {
	if number == 1 {
		return place
	}
	return fmt.Sprintf("%s (%d)", place, number)
}

// ShellDomain is one shell and the rules of its life.
type ShellDomain struct {
	id        string
	projectID string
	place     ShellPlaceVo
	name      string
	number    int
	status    ShellStatus
	exitCode  *int
	createdAt time.Time
}

// NewShellDomain creates a running shell with a new identity; number is its place's number in its name (1 for the
// plain name).
func NewShellDomain(projectID string, place ShellPlaceVo, name string, number int, now time.Time) *ShellDomain {
	identity := make([]byte, shellIdentityBytes)
	// crypto/rand.Read never fails: it fills the slice entirely or the program ends.
	_, _ = rand.Read(identity)
	return &ShellDomain{
		id: shellIDPrefix + hex.EncodeToString(identity), projectID: projectID, place: place, name: name, number: number,
		status: ShellStatusRunning, createdAt: now,
	}
}

// ID is the shell's identifier.
func (d *ShellDomain) ID() string { return d.id }

// ProjectID is the Project the shell belongs to.
func (d *ShellDomain) ProjectID() string { return d.projectID }

// IsExited says whether the shell program has ended.
func (d *ShellDomain) IsExited() bool { return d.status == ShellStatusExited }

// MarkExited records the end of the shell program.
func (d *ShellDomain) MarkExited(code int) {
	d.status = ShellStatusExited
	d.exitCode = &code
}

// ToDto shows the shell to callers.
func (d *ShellDomain) ToDto() ShellDto {
	return ShellDto{
		ShellID: d.id, ProjectID: d.projectID, Name: d.name, PlaceName: d.place.PlaceName, Number: d.number,
		WorktreeID: d.place.WorktreeID, RepositoryPlace: d.place.RepositoryPlace, WorkingDirectory: d.place.Directory, Status: d.status, ExitCode: d.exitCode, CreatedAt: d.createdAt,
	}
}

// ToEntity is the record that remembers the shell while it stays open.
func (d *ShellDomain) ToEntity() Shell {
	return Shell{
		ID: d.id, ProjectID: d.projectID, WorktreeID: d.place.WorktreeID, RepositoryPlace: d.place.RepositoryPlace,
		PlaceName: d.place.PlaceName, Name: d.name,
		Number: d.number, CreatedAt: d.createdAt,
	}
}
