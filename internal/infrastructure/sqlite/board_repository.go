package sqlite

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

// BoardRepository implements agent.IBoardRepository on the record store.
type BoardRepository struct {
	db *gorm.DB
}

// NewBoardRepository creates the repository and syncs the board table from the entity.
func NewBoardRepository(db *gorm.DB) (*BoardRepository, error) {
	if err := db.AutoMigrate(&agent.Board{}); err != nil {
		return nil, fmt.Errorf("sync board records: %w", err)
	}
	return &BoardRepository{db: db}, nil
}

// Create stores a new Board record.
func (r *BoardRepository) Create(ctx context.Context, record *agent.Board) error {
	return r.db.WithContext(ctx).Create(record).Error
}

// Update saves every field of an existing Board record.
func (r *BoardRepository) Update(ctx context.Context, record *agent.Board) error {
	return r.db.WithContext(ctx).Save(record).Error
}

// Delete removes a Board record by identifier.
func (r *BoardRepository) Delete(ctx context.Context, boardID string) error {
	return r.db.WithContext(ctx).Where("id = ?", boardID).Delete(&agent.Board{}).Error
}

// FindOpenByKey returns the open Board of the project with the lower-case key, or agent.ErrBoardNotFound.
func (r *BoardRepository) FindOpenByKey(ctx context.Context, projectID, nameKey string) (*agent.Board, error) {
	var record agent.Board
	err := r.db.WithContext(ctx).
		Where("project_id = ? AND name_key = ? AND closed_at IS NULL", projectID, nameKey).
		First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, agent.ErrBoardNotFound
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// ListByProject lists the project's persisted Boards, open and closed, oldest first.
func (r *BoardRepository) ListByProject(ctx context.Context, projectID string) ([]agent.Board, error) {
	var records []agent.Board
	if err := r.db.WithContext(ctx).Order("created_at ASC").Where("project_id = ?", projectID).Find(&records).Error; err != nil {
		return nil, err
	}
	return records, nil
}

// ListOpenByProject lists the project's open Boards oldest first.
func (r *BoardRepository) ListOpenByProject(ctx context.Context, projectID string) ([]agent.Board, error) {
	var records []agent.Board
	err := r.db.WithContext(ctx).Order("created_at ASC").Where("project_id = ? AND closed_at IS NULL", projectID).Find(&records).Error
	if err != nil {
		return nil, err
	}
	return records, nil
}

// FindByIDs returns the persisted Boards (open or closed) with the given identifiers.
func (r *BoardRepository) FindByIDs(ctx context.Context, ids []string) ([]agent.Board, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var records []agent.Board
	if err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&records).Error; err != nil {
		return nil, err
	}
	return records, nil
}
