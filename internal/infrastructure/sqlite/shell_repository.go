package sqlite

import (
	"context"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/CodeMachine0121/cajex/internal/shell"
)

// ShellRepository implements shell.IShellRepository on the record store.
type ShellRepository struct {
	db *gorm.DB
}

// NewShellRepository creates the repository and syncs the shell table.
func NewShellRepository(db *gorm.DB) (*ShellRepository, error) {
	if err := db.AutoMigrate(&shell.Shell{}); err != nil {
		return nil, fmt.Errorf("migrate shells: %w", err)
	}
	return &ShellRepository{db: db}, nil
}

// Save remembers a Terminal, replacing what was remembered under its identifier.
func (r *ShellRepository) Save(ctx context.Context, record shell.Shell) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&record).Error
}

// Delete forgets a Terminal; forgetting one that is not remembered is fine.
func (r *ShellRepository) Delete(ctx context.Context, shellID string) error {
	return r.db.WithContext(ctx).Where("id = ?", shellID).Delete(&shell.Shell{}).Error
}

// ListByProject returns the Project's Terminals, oldest opening first, then by identifier.
func (r *ShellRepository) ListByProject(ctx context.Context, projectID string) ([]shell.Shell, error) {
	var records []shell.Shell
	err := r.db.WithContext(ctx).Where("project_id = ?", projectID).Order("created_at").Order("id").Find(&records).Error
	return records, err
}

// DeleteByProject forgets every Terminal of the Project.
func (r *ShellRepository) DeleteByProject(ctx context.Context, projectID string) error {
	return r.db.WithContext(ctx).Where("project_id = ?", projectID).Delete(&shell.Shell{}).Error
}
