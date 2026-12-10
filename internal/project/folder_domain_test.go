package project

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestProjectFolderDomain_RelationTo(t *testing.T) {
	tests := []struct {
		name     string
		folder   string
		other    string
		expected FolderRelation
		contains bool
	}{
		{name: "the same folder", folder: "/home/workspace", other: "/home/workspace/", expected: FolderRelationSame, contains: true},
		{name: "a folder inside the other", folder: "/home/workspace/backend", other: "/home/workspace", expected: FolderRelationInside},
		{name: "a folder holding the other", folder: "/home/workspace", other: "/home/workspace/backend/src", expected: FolderRelationHolds, contains: true},
		{name: "a shared start of the name is apart", folder: "/home/workspace-v2", other: "/home/workspace", expected: FolderRelationApart},
		{name: "a shared start the other way is apart", folder: "/home/workspace", other: "/home/workspace-v2", expected: FolderRelationApart},
		{name: "unrelated folders are apart", folder: "/home/notes", other: "/work/shop", expected: FolderRelationApart},
		{name: "the file system root holds every folder", folder: "/", other: "/home", expected: FolderRelationHolds, contains: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			folder := NewProjectFolderDomain(tt.folder)

			assert.Equal(t, tt.expected, folder.RelationTo(tt.other))
			assert.Equal(t, tt.contains, folder.Contains(tt.other))
		})
	}
}

func TestProjectFolderDomain_PlaceOf(t *testing.T) {
	tests := []struct {
		name     string
		folder   string
		expected string
	}{
		{name: "the folder itself is at .", folder: "/home/workspace/", expected: "."},
		{name: "a folder below is at its path inside", folder: "/home/workspace/services/api", expected: "services/api"},
		{name: "a folder outside has no place", folder: "/home/workspace-v2", expected: "/home/workspace-v2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, NewProjectFolderDomain("/home/workspace").PlaceOf(tt.folder))
		})
	}
}

func TestNewRepositorySearchVo(t *testing.T) {
	search := NewRepositorySearchVo("/home/workspace", "/home/.cajex/worktrees")

	assert.Equal(t, "/home/workspace", search.StartFolder)
	assert.Equal(t, "/home/.cajex/worktrees", search.ExcludedFolder)
	assert.Subset(t, search.SkippedNames, []string{"node_modules", "bower_components", "vendor", "venv", "__pycache__", "target", "Pods"})
}
