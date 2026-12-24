package client

import (
	"sync"
	"time"

	"github.com/CodeMachine0121/cajex/tui/window"
)

// repositoriesLifetime is how long a project's repositories are shown before they are searched for again.
const repositoriesLifetime = 30 * time.Second

// repositoriesMemoDomain is the last search for one project's repositories; it is repeated only after
// repositoriesLifetime or for another project, so a refresh never waits on a search it did a moment ago.
type repositoriesMemoDomain struct {
	mutex        sync.Mutex
	projectID    string
	searchedAt   time.Time
	repositories []window.RepositoryDto
}

// Fresh is the project's repositories; false when they have to be searched for.
func (m *repositoriesMemoDomain) Fresh(projectID string, now time.Time) ([]window.RepositoryDto, bool) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if m.projectID != projectID || now.Sub(m.searchedAt) >= repositoriesLifetime {
		return nil, false
	}
	return m.repositories, true
}

// LastOf is the last repositories found for the project, however long ago; false when the last search was for another.
func (m *repositoriesMemoDomain) LastOf(projectID string) ([]window.RepositoryDto, bool) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if m.projectID != projectID {
		return nil, false
	}
	return m.repositories, true
}

// Remember keeps what a search for the project found, and when it began.
func (m *repositoriesMemoDomain) Remember(projectID string, searchedAt time.Time, repositories []window.RepositoryDto) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.projectID, m.searchedAt, m.repositories = projectID, searchedAt, repositories
}
