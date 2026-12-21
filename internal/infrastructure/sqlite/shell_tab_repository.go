package sqlite

import (
	"context"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/CodeMachine0121/cajex/internal/shell"
)

// ShellTabRepository implements shell.IShellTabRepository on the record store.
type ShellTabRepository struct {
	db *gorm.DB
}

// NewShellTabRepository creates the repository and syncs the shell tab table.
func NewShellTabRepository(db *gorm.DB) (*ShellTabRepository, error) {
	if err := db.AutoMigrate(&shell.ShellTab{}); err != nil {
		return nil, fmt.Errorf("migrate shell tabs: %w", err)
	}
	return &ShellTabRepository{db: db}, nil
}

// Save remembers a tab, replacing what was remembered under its identifier.
func (r *ShellTabRepository) Save(ctx context.Context, record shell.ShellTab) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&record).Error
}

// Delete forgets a tab; forgetting one that is not remembered is fine.
func (r *ShellTabRepository) Delete(ctx context.Context, tabID string) error {
	return r.db.WithContext(ctx).Where("id = ?", tabID).Delete(&shell.ShellTab{}).Error
}

// ListByProject returns the Project's tabs by position, then by identifier.
func (r *ShellTabRepository) ListByProject(ctx context.Context, projectID string) ([]shell.ShellTab, error) {
	var records []shell.ShellTab
	err := r.db.WithContext(ctx).Where("project_id = ?", projectID).Order("position").Order("id").Find(&records).Error
	return records, err
}

// DeleteByProject forgets every tab of the Project.
func (r *ShellTabRepository) DeleteByProject(ctx context.Context, projectID string) error {
	return r.db.WithContext(ctx).Where("project_id = ?", projectID).Delete(&shell.ShellTab{}).Error
}
