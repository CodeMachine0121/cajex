package project

import "time"

// RegisterProjectDto asks to register the repository containing Path, optionally under a chosen name.
type RegisterProjectDto struct {
	Path string
	Name *string
}

// ProjectDto is a Project as shown to clients.
type ProjectDto struct {
	ProjectID string
	Name      string
	RootPath  string
	IsOpen    bool
	OpenedAt  time.Time
	// CurrentBranch is the branch checked out in the project folder; empty when unknown or HEAD is detached.
	CurrentBranch string
}
