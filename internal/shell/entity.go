package shell

import "time"

// Shell is the remembered record of a Terminal the Developer left open, so it can come back after the Daemon restarts.
// What runs inside it and its screen are never stored.
type Shell struct {
	ID         string `gorm:"primaryKey"`
	ProjectID  string `gorm:"index"`
	WorktreeID string
	// RepositoryPlace is set when the Terminal runs in a Project Repository's own folder.
	RepositoryPlace string
	PlaceName       string
	Name            string
	Number          int
	CreatedAt       time.Time
}

// ToDomain is the remembered Terminal started again in its place: same identity, name, number and opening time.
func (s Shell) ToDomain(place ShellPlaceVo) *ShellDomain {
	return &ShellDomain{
		id: s.ID, projectID: s.ProjectID, place: place, name: s.Name, number: s.Number, status: ShellStatusRunning,
		createdAt: s.CreatedAt,
	}
}
