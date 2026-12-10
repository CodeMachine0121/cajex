// Package project registers folders as Projects, finds the repositories inside them, and keeps the Project Context of
// every open Project.
package project

import "time"

// Project is the persisted record of a registered folder.
type Project struct {
	ProjectID string `gorm:"primaryKey"`
	Name      string `gorm:"uniqueIndex;not null"`
	// RootPath is the Project Folder, links resolved. Projects registered before folder Projects hold their
	// repository's top folder here, which is the same thing for them.
	RootPath  string `gorm:"uniqueIndex;not null"`
	CreatedAt time.Time
}

// ToDomain turns the record into its behaviour-carrying form.
func (p Project) ToDomain() ProjectDomain {
	return ProjectDomain{ProjectID: p.ProjectID, Name: p.Name, RootPath: p.RootPath}
}
