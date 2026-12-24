package sqlite

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

// AgentWorktreeRepository implements orchestrator.IAgentWorktreeRepository on the record store.
type AgentWorktreeRepository struct {
	db *gorm.DB
}

// NewAgentWorktreeRepository creates the repository and syncs its table from the entity, after giving the column of a store
// written by v1.6.0 or earlier its present name.
func NewAgentWorktreeRepository(db *gorm.DB) (*AgentWorktreeRepository, error) {
	if err := renameColumn[orchestrator.AgentWorktree](db, "cut", "created_for_agent"); err != nil {
		return nil, err
	}
	if err := db.AutoMigrate(&orchestrator.AgentWorktree{}); err != nil {
		return nil, fmt.Errorf("sync agent worktree records: %w", err)
	}
	return &AgentWorktreeRepository{db: db}, nil
}

// Create stores the link between a spawned agent and its worktree.
func (r *AgentWorktreeRepository) Create(ctx context.Context, record *orchestrator.AgentWorktree) error {
	return r.db.WithContext(ctx).Create(record).Error
}

// FindByAgentID returns the agent's link or orchestrator.ErrAgentWorktreeNotFound.
func (r *AgentWorktreeRepository) FindByAgentID(ctx context.Context, agentID string) (*orchestrator.AgentWorktree, error) {
	if agentID == "" {
		return nil, ErrEmptyIdentifier
	}
	return find[orchestrator.AgentWorktree](r.db.WithContext(ctx).Where("agent_id = ?", agentID), orchestrator.ErrAgentWorktreeNotFound)
}

// FindCutByWorktreeID returns the link of the agent a spawn cut the worktree for, or
// orchestrator.ErrAgentWorktreeNotFound when no spawn cut it.
func (r *AgentWorktreeRepository) FindCutByWorktreeID(ctx context.Context, worktreeID string) (*orchestrator.AgentWorktree, error) {
	if worktreeID == "" {
		return nil, ErrEmptyIdentifier
	}
	return find[orchestrator.AgentWorktree](r.db.WithContext(ctx).Where("worktree_id = ? AND created_for_agent = ?", worktreeID, true).Order("created_at ASC"), orchestrator.ErrAgentWorktreeNotFound)
}

// ListByProject returns the links of the project's agents, oldest first.
func (r *AgentWorktreeRepository) ListByProject(ctx context.Context, projectID string) ([]orchestrator.AgentWorktree, error) {
	if projectID == "" {
		return nil, ErrEmptyIdentifier
	}
	var records []orchestrator.AgentWorktree
	err := r.db.WithContext(ctx).Where("project_id = ?", projectID).Order("created_at ASC").Find(&records).Error
	return records, err
}

// DeleteByWorktreeID deletes the links of every agent that worked in the worktree; a worktree without links is fine.
func (r *AgentWorktreeRepository) DeleteByWorktreeID(ctx context.Context, worktreeID string) error {
	if worktreeID == "" {
		return ErrEmptyIdentifier
	}
	return r.db.WithContext(ctx).Where("worktree_id = ?", worktreeID).Delete(&orchestrator.AgentWorktree{}).Error
}

// DeleteByProject deletes the links of every agent of the project; a project without links is fine.
func (r *AgentWorktreeRepository) DeleteByProject(ctx context.Context, projectID string) error {
	if projectID == "" {
		return ErrEmptyIdentifier
	}
	return r.db.WithContext(ctx).Where("project_id = ?", projectID).Delete(&orchestrator.AgentWorktree{}).Error
}
