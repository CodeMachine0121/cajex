// Package change answers what a Worktree changed — its changed files, one file's Changed Sections with Changed
// Words, unchanged lines on demand — and remembers which files the Developer has viewed.
package change

import "time"

// ViewedMark is the stored tick of one file of one Worktree, with the fingerprint of the file's content at that time and
// who set it: an agent, or the Developer when AgentID is empty (as in every record made before agents could).
type ViewedMark struct {
	WorktreeID  string `gorm:"primaryKey"`
	Path        string `gorm:"primaryKey"`
	Fingerprint string
	MarkedAt    time.Time
	AgentID     string
	AgentName   string
}

// ToDomain lifts the stored record into its domain model.
func (m ViewedMark) ToDomain() ViewedMarkDomain {
	return ViewedMarkDomain{worktreeID: m.WorktreeID, path: m.Path, fingerprint: m.Fingerprint, markedAt: m.MarkedAt, marker: MarkerVo{AgentID: m.AgentID, AgentName: m.AgentName}}
}
