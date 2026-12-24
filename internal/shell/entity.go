package shell

import (
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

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

// PlaceReference is the place the Terminal ran in.
func (s Shell) PlaceReference() ShellPlaceReferenceVo {
	return ShellPlaceReferenceVo{WorktreeID: s.WorktreeID, RepositoryPlace: s.RepositoryPlace}
}

// ToStart is the Terminal to start again in its place.
func (s Shell) ToStart(place ShellPlaceVo) StartShellDto {
	return StartShellDto{ProjectID: s.ProjectID, Place: place, Size: agent.DefaultTerminalSize, Remembered: &s}
}

// ShellTab is the remembered tab of a Project's Terminals: where it sits in the tab row and how it is split, so the
// layout comes back with its Terminals after the Daemon restarts.
type ShellTab struct {
	ID        string `gorm:"primaryKey"`
	ProjectID string `gorm:"index"`
	Position  int
	Layout    ShellLayoutRecord `gorm:"serializer:json"`
}

// ShellLayoutRecord is a tab's tree as the record store keeps it: a leaf names one shell; a node has a direction, the
// share of its first half and its two halves.
type ShellLayoutRecord struct {
	ShellID   string             `json:"shell_id,omitempty"`
	Direction string             `json:"direction,omitempty"`
	Ratio     float64            `json:"ratio,omitempty"`
	First     *ShellLayoutRecord `json:"first,omitempty"`
	Second    *ShellLayoutRecord `json:"second,omitempty"`
}

// ToVo is the remembered tab as the tabs domain holds it.
func (t ShellTab) ToVo() ShellTabVo {
	return ShellTabVo{ID: t.ID, Position: t.Position, Layout: t.Layout.ToVo()}
}

// ToVo is the remembered tree as the tabs domain holds it; a node missing a half is read as the half it has.
func (r ShellLayoutRecord) ToVo() ShellLayoutVo {
	switch {
	case r.First == nil && r.Second == nil:
		return ShellLayoutVo{ShellID: r.ShellID}
	case r.First == nil:
		return r.Second.ToVo()
	case r.Second == nil:
		return r.First.ToVo()
	}
	first, second := r.First.ToVo(), r.Second.ToVo()
	return ShellLayoutVo{Direction: SplitDirection(r.Direction), Ratio: r.Ratio, First: &first, Second: &second}
}
