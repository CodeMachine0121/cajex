package project

import (
	"path/filepath"
	"time"
)

// RegisterProjectDto asks to register the folder Path as a Project, optionally under a chosen name.
type RegisterProjectDto struct {
	Path string
	Name *string
}

// ProjectDto is a Project as shown to clients.
type ProjectDto struct {
	ProjectID string
	Name      string
	// RootPath is the Project Folder.
	RootPath string
	IsOpen   bool
	OpenedAt time.Time
	// CurrentBranch is the branch checked out in the project folder; empty when unknown or HEAD is detached.
	CurrentBranch string
}

// ProjectRepositoryDto is one Project Repository: its place inside the Project Folder ("." when the Project Folder is
// in it) and its top folder.
type ProjectRepositoryDto struct {
	Place  string
	Folder string
}

// LocatePlaceDto asks which Project Repository a place belongs to. Place is absolute or relative to the Project Folder;
// an empty Place means From, the folder the asker works in.
type LocatePlaceDto struct {
	ProjectID string
	Place     string
	From      string
}

// FolderIn is the folder asked for, in a Project whose folder is rootPath; empty when neither Place nor From is given.
func (d LocatePlaceDto) FolderIn(rootPath string) string {
	switch {
	case d.Place == "":
		return d.From
	case filepath.IsAbs(d.Place):
		return d.Place
	}
	return filepath.Join(rootPath, d.Place)
}

// ProjectPlaceDto is a place inside a Project: the Project Repository holding it (its top folder and its Repository
// Place) and the place's folder inside that repository ("." for its top).
type ProjectPlaceDto struct {
	ProjectID        string
	ProjectName      string
	RepositoryFolder string
	RepositoryPlace  string
	SubFolder        string
}
