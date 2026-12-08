// Package project registers repositories as Projects and keeps the Project Context of every open Project.
package project

import "time"

// Project is the persisted record of a registered repository.
type Project struct {
	ProjectID string `gorm:"primaryKey"`
	Name      string `gorm:"uniqueIndex;not null"`
	RootPath  string `gorm:"uniqueIndex;not null"`
	CreatedAt time.Time
}

// ToDomain turns the record into its behaviour-carrying form.
func (p Project) ToDomain() ProjectDomain {
	return ProjectDomain{ProjectID: p.ProjectID, Name: p.Name, RootPath: p.RootPath}
}
