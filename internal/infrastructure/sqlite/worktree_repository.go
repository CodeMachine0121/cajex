package sqlite

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// WorktreeRepository implements worktree.IWorktreeRepository on the record store.
type WorktreeRepository struct {
	db *gorm.DB
}

// NewWorktreeRepository creates the repository and syncs the worktree table.
func NewWorktreeRepository(db *gorm.DB) (*WorktreeRepository, error) {
	if err := db.AutoMigrate(&worktree.Worktree{}); err != nil {
		return nil, fmt.Errorf("migrate worktree records: %w", err)
	}
	return &WorktreeRepository{db: db}, nil
}

// Create stores a new record.
func (r *WorktreeRepository) Create(ctx context.Context, record *worktree.Worktree) error {
	return r.db.WithContext(ctx).Create(record).Error
}

// FindByID returns the record, or worktree.ErrWorktreeNotFound.
func (r *WorktreeRepository) FindByID(ctx context.Context, worktreeID string) (*worktree.Worktree, error) {
	record := &worktree.Worktree{}
	err := r.db.WithContext(ctx).Where("id = ?", worktreeID).First(record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, worktree.ErrWorktreeNotFound
	}
	if err != nil {
		return nil, err
	}
	return record, nil
}

// ListByRepository returns the repository's records oldest first.
func (r *WorktreeRepository) ListByRepository(ctx context.Context, repositoryPath string) ([]worktree.Worktree, error) {
	var records []worktree.Worktree
	err := r.db.WithContext(ctx).Where("repository_path = ?", repositoryPath).Order("created_at, id").Find(&records).Error
	return records, err
}

// ListAll returns every record.
func (r *WorktreeRepository) ListAll(ctx context.Context) ([]worktree.Worktree, error) {
	var records []worktree.Worktree
	err := r.db.WithContext(ctx).Order("created_at, id").Find(&records).Error
	return records, err
}

// Delete removes the record.
func (r *WorktreeRepository) Delete(ctx context.Context, worktreeID string) error {
	return r.db.WithContext(ctx).Where("id = ?", worktreeID).Delete(&worktree.Worktree{}).Error
}

// UpdateBaseBranch records the branch the worktree now counts its changes from.
func (r *WorktreeRepository) UpdateBaseBranch(ctx context.Context, worktreeID, baseBranch string) error {
	return r.db.WithContext(ctx).Model(&worktree.Worktree{}).Where("id = ?", worktreeID).Update("base_branch", baseBranch).Error
}

// ListByProject returns the Project's records oldest first.
func (r *WorktreeRepository) ListByProject(ctx context.Context, projectID string) ([]worktree.Worktree, error) {
	var records []worktree.Worktree
	err := r.db.WithContext(ctx).Where("project_id = ?", projectID).Order("created_at, id").Find(&records).Error
	return records, err
}

// UpdateProject records the Project and Repository Place of the worktree.
func (r *WorktreeRepository) UpdateProject(ctx context.Context, worktreeID, projectID, repositoryPlace string) error {
	return r.db.WithContext(ctx).Model(&worktree.Worktree{}).Where("id = ?", worktreeID).
		Select("project_id", "repository_place").
		Updates(worktree.Worktree{ProjectID: projectID, RepositoryPlace: repositoryPlace}).Error
}
