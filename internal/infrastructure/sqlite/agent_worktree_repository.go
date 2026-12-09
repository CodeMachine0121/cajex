package sqlite

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

// AgentWorktreeRepository implements orchestrator.IAgentWorktreeRepository on the record store.
type AgentWorktreeRepository struct {
	db *gorm.DB
}

// NewAgentWorktreeRepository creates the repository and syncs its table from the entity.
func NewAgentWorktreeRepository(db *gorm.DB) (*AgentWorktreeRepository, error) {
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
	var record orchestrator.AgentWorktree
	err := r.db.WithContext(ctx).First(&record, "agent_id = ?", agentID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, orchestrator.ErrAgentWorktreeNotFound
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// FindCutByWorktreeID returns the link of the agent a spawn cut the worktree for, or
// orchestrator.ErrAgentWorktreeNotFound when no spawn cut it.
func (r *AgentWorktreeRepository) FindCutByWorktreeID(ctx context.Context, worktreeID string) (*orchestrator.AgentWorktree, error) {
	var record orchestrator.AgentWorktree
	err := r.db.WithContext(ctx).Where(&orchestrator.AgentWorktree{WorktreeID: worktreeID, Cut: true}).Order("created_at ASC").First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, orchestrator.ErrAgentWorktreeNotFound
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// ListByProject returns the links of the project's agents, oldest first.
func (r *AgentWorktreeRepository) ListByProject(ctx context.Context, projectID string) ([]orchestrator.AgentWorktree, error) {
	var records []orchestrator.AgentWorktree
	err := r.db.WithContext(ctx).Where(&orchestrator.AgentWorktree{ProjectID: projectID}).Order("created_at ASC").Find(&records).Error
	return records, err
}
