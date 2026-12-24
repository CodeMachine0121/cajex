package project

import (
	"sync"
	"time"
)

// ProjectContextRegistry is the only holder of open Project Contexts.
type ProjectContextRegistry struct {
	mutex    sync.Mutex
	contexts map[string]ProjectContextDomain
}

// NewProjectContextRegistry creates a registry with every Project closed.
func NewProjectContextRegistry() *ProjectContextRegistry {
	return &ProjectContextRegistry{contexts: map[string]ProjectContextDomain{}}
}

// Open gives the Project a context; an already open Project keeps its existing one.
func (r *ProjectContextRegistry) Open(projectID string, now time.Time) ProjectContextDomain {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if existing, ok := r.contexts[projectID]; ok {
		return existing
	}
	created := ProjectContextDomain{ProjectID: projectID, OpenedAt: now}
	r.contexts[projectID] = created
	return created
}

// Close drops the Project's context and tells whether there was one; closing a closed Project does nothing.
func (r *ProjectContextRegistry) Close(projectID string) bool {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	_, wasOpen := r.contexts[projectID]
	delete(r.contexts, projectID)
	return wasOpen
}

// Get returns the Project's context when it is open.
func (r *ProjectContextRegistry) Get(projectID string) (ProjectContextDomain, bool) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	context, ok := r.contexts[projectID]
	return context, ok
}
