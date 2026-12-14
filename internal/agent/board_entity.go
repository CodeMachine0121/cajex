package agent

import "time"

// Board is the persisted record of one Board inside a Project. Closed Boards stay in the store so agents that ran on
// them still name their Board.
type Board struct {
	ID        string `gorm:"primaryKey"`
	ProjectID string `gorm:"index"`
	Name      string
	NameKey   string `gorm:"index"`
	CreatedAt time.Time
	ClosedAt  *time.Time
}

// ToDomain turns the record into the Board's business model.
func (b *Board) ToDomain() BoardDomain {
	return BoardDomain{
		id:        b.ID,
		projectID: b.ProjectID,
		name:      b.Name,
		nameKey:   b.NameKey,
		createdAt: b.CreatedAt,
		closedAt:  b.ClosedAt,
	}
}

// ToDto turns the record into the shape clients see.
func (b *Board) ToDto() BoardDto {
	return BoardDto{
		ID:        b.ID,
		ProjectID: b.ProjectID,
		Name:      b.Name,
		CreatedAt: b.CreatedAt,
		ClosedAt:  b.ClosedAt,
	}
}
