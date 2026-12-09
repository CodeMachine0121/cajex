package sqlite

import (
	"context"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/CodeMachine0121/cajex/internal/change"
)

// ViewedMarkRepository implements change.IViewedMarkRepository on the record store.
type ViewedMarkRepository struct {
	db *gorm.DB
}

// NewViewedMarkRepository creates the repository and syncs the viewed mark table.
func NewViewedMarkRepository(db *gorm.DB) (*ViewedMarkRepository, error) {
	if err := db.AutoMigrate(&change.ViewedMark{}); err != nil {
		return nil, fmt.Errorf("migrate viewed marks: %w", err)
	}
	return &ViewedMarkRepository{db: db}, nil
}

// Save inserts the mark, or replaces the one of the same Worktree and path.
func (r *ViewedMarkRepository) Save(ctx context.Context, mark *change.ViewedMark) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(mark).Error
}

// Delete removes the mark; having none is fine.
func (r *ViewedMarkRepository) Delete(ctx context.Context, worktreeID, path string) error {
	return r.db.WithContext(ctx).Where("worktree_id = ? AND path = ?", worktreeID, path).Delete(&change.ViewedMark{}).Error
}

// ListByWorktree returns the Worktree's marks by path.
func (r *ViewedMarkRepository) ListByWorktree(ctx context.Context, worktreeID string) ([]change.ViewedMark, error) {
	var marks []change.ViewedMark
	err := r.db.WithContext(ctx).Where("worktree_id = ?", worktreeID).Order("path").Find(&marks).Error
	return marks, err
}
