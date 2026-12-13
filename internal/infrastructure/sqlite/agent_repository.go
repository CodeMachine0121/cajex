package sqlite

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

// AgentRepository implements agent.IAgentRepository on the record store.
type AgentRepository struct {
	db *gorm.DB
}

// NewAgentRepository creates the repository and syncs the agent table from the entity.
func NewAgentRepository(db *gorm.DB) (*AgentRepository, error) {
	if err := db.AutoMigrate(&agent.Agent{}); err != nil {
		return nil, fmt.Errorf("sync agent records: %w", err)
	}
	return &AgentRepository{db: db}, nil
}

// Create stores a new agent record.
func (r *AgentRepository) Create(ctx context.Context, record *agent.Agent) error {
	return r.db.WithContext(ctx).Create(record).Error
}

// Update saves every field of an existing agent record.
func (r *AgentRepository) Update(ctx context.Context, record *agent.Agent) error {
	return r.db.WithContext(ctx).Save(record).Error
}

// FindByID returns the agent or agent.ErrAgentNotFound.
func (r *AgentRepository) FindByID(ctx context.Context, id string) (*agent.Agent, error) {
	var record agent.Agent
	err := r.db.WithContext(ctx).First(&record, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, agent.ErrAgentNotFound
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// FindAll lists agents oldest first; an empty projectID lists every project.
func (r *AgentRepository) FindAll(ctx context.Context, projectID string) ([]agent.Agent, error) {
	query := r.db.WithContext(ctx).Order("created_at ASC").Order("id ASC")
	if projectID != "" {
		query = query.Where("project_id = ?", projectID)
	}
	var records []agent.Agent
	if err := query.Find(&records).Error; err != nil {
		return nil, err
	}
	return records, nil
}

// FindActive lists the agents recorded as queued, starting, running or frozen, oldest first.
func (r *AgentRepository) FindActive(ctx context.Context) ([]agent.Agent, error) {
	var records []agent.Agent
	err := r.db.WithContext(ctx).Order("created_at ASC").Order("id ASC").
		Where("status IN ?", []string{
			string(agent.AgentStatusQueued), string(agent.AgentStatusStarting),
			string(agent.AgentStatusRunning), string(agent.AgentStatusFrozen),
		}).
		Find(&records).Error
	return records, err
}

// DeleteByProject deletes every agent record of the project; a project without agents is fine.
func (r *AgentRepository) DeleteByProject(ctx context.Context, projectID string) error {
	if projectID == "" {
		return ErrEmptyIdentifier
	}
	return r.db.WithContext(ctx).Where("project_id = ?", projectID).Delete(&agent.Agent{}).Error
}
