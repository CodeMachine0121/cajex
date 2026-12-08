package sqlite

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/internal/project"
)

// ProjectRepository stores registered Projects in the record store.
type ProjectRepository struct {
	db *gorm.DB
}

// NewProjectRepository creates the repository and syncs the Project table.
func NewProjectRepository(db *gorm.DB) (*ProjectRepository, error) {
	if err := db.AutoMigrate(&project.Project{}); err != nil {
		return nil, fmt.Errorf("migrate projects: %w", err)
	}
	return &ProjectRepository{db: db}, nil
}

// Create stores a new Project.
func (r *ProjectRepository) Create(ctx context.Context, record project.Project) error {
	return r.db.WithContext(ctx).Create(&record).Error
}

// FindByID returns the Project with the identifier.
func (r *ProjectRepository) FindByID(ctx context.Context, projectID string) (*project.Project, error) {
	return r.findOne(ctx, "project_id = ?", projectID)
}

// FindByName returns the Project with the display name.
func (r *ProjectRepository) FindByName(ctx context.Context, name string) (*project.Project, error) {
	return r.findOne(ctx, "name = ?", name)
}

// FindByRootPath returns the Project standing for the top folder.
func (r *ProjectRepository) FindByRootPath(ctx context.Context, rootPath string) (*project.Project, error) {
	return r.findOne(ctx, "root_path = ?", rootPath)
}

// List returns every Project ordered by name.
func (r *ProjectRepository) List(ctx context.Context) ([]project.Project, error) {
	var records []project.Project
	if err := r.db.WithContext(ctx).Order("name").Find(&records).Error; err != nil {
		return nil, err
	}
	return records, nil
}

// Delete forgets the Project.
func (r *ProjectRepository) Delete(ctx context.Context, projectID string) error {
	return r.db.WithContext(ctx).Delete(&project.Project{}, "project_id = ?", projectID).Error
}

func (r *ProjectRepository) findOne(ctx context.Context, condition string, value string) (*project.Project, error) {
	var record project.Project
	err := r.db.WithContext(ctx).Where(condition, value).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, project.ErrProjectNotFound
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}
