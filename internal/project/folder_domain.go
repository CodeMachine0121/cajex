package project

import (
	"path/filepath"
	"strings"
)

// FolderRelation is how one folder stands to another.
type FolderRelation int

const (
	// FolderRelationApart means neither folder holds the other (folders that only share the start of their name).
	FolderRelationApart FolderRelation = iota + 1
	// FolderRelationSame means both are the same folder.
	FolderRelationSame
	// FolderRelationInside means this folder lies inside the other one.
	FolderRelationInside
	// FolderRelationHolds means this folder holds the other one.
	FolderRelationHolds
)

// ProjectFolderDomain is a folder with links resolved, compared with other folders by whole path segments.
type ProjectFolderDomain struct {
	folder string
}

// NewProjectFolderDomain wraps a resolved, absolute folder; the path is cleaned.
func NewProjectFolderDomain(folder string) ProjectFolderDomain {
	return ProjectFolderDomain{folder: filepath.Clean(folder)}
}

// RelationTo is how this folder stands to the other: the same folder, inside it, holding it, or apart from it.
// "~/workspace-v2" is apart from "~/workspace": only whole path segments count.
func (f ProjectFolderDomain) RelationTo(other string) FolderRelation {
	otherFolder := NewProjectFolderDomain(other)
	switch {
	case f.folder == otherFolder.folder:
		return FolderRelationSame
	case otherFolder.holds(f.folder):
		return FolderRelationInside
	case f.holds(otherFolder.folder):
		return FolderRelationHolds
	default:
		return FolderRelationApart
	}
}

// Contains reports whether the folder is this folder or lies inside it.
func (f ProjectFolderDomain) Contains(folder string) bool {
	relation := f.RelationTo(folder)
	return relation == FolderRelationSame || relation == FolderRelationHolds
}

// CheckOverlap refuses a folder that is, lies inside or holds the folder of a registered Project.
func (f ProjectFolderDomain) CheckOverlap(registered []Project) error {
	for _, other := range registered {
		switch f.RelationTo(other.RootPath) {
		case FolderRelationSame:
			return ErrProjectAlreadyRegistered
		case FolderRelationInside:
			return ErrFolderInsideProject.WithSubject(other.Name)
		case FolderRelationHolds:
			return ErrFolderHoldsProject.WithSubject(other.Name)
		}
	}
	return nil
}

// PlaceOf is where a folder this folder contains lies inside it, by path segments: "." for this folder itself,
// "services/api" for a folder two levels down. A folder it does not contain has no place and is returned cleaned.
func (f ProjectFolderDomain) PlaceOf(folder string) string {
	folder = filepath.Clean(folder)
	switch {
	case folder == f.folder:
		return "."
	case f.holds(folder):
		return strings.TrimPrefix(strings.TrimPrefix(folder, f.folder), string(filepath.Separator))
	default:
		return folder
	}
}

// holds reports whether the cleaned folder lies strictly inside this one.
func (f ProjectFolderDomain) holds(folder string) bool {
	prefix := f.folder
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}
	return strings.HasPrefix(folder, prefix)
}
