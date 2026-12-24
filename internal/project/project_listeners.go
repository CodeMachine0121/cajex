package project

import (
	"context"
	"slices"
	"sync"
)

// projectListeners are the features told what happens to a Project. They are called without any lock held: they may take
// a while and may call back into the use case.
type projectListeners struct {
	mutex      sync.Mutex
	register   []IProjectRegisterListener
	open       []IProjectOpenListener
	closing    []IProjectCloseListener
	unregister []IProjectUnregisterListener
}

// AddRegister adds a listener for Projects that are registered.
func (l *projectListeners) AddRegister(listener IProjectRegisterListener) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.register = append(l.register, listener)
}

// AddOpen adds a listener for closed Projects that are opened.
func (l *projectListeners) AddOpen(listener IProjectOpenListener) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.open = append(l.open, listener)
}

// AddClose adds a listener for open Projects that are closed.
func (l *projectListeners) AddClose(listener IProjectCloseListener) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.closing = append(l.closing, listener)
}

// AddUnregister adds a listener for Projects that are forgotten.
func (l *projectListeners) AddUnregister(listener IProjectUnregisterListener) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.unregister = append(l.unregister, listener)
}

// TellRegistered tells that the Project was registered.
func (l *projectListeners) TellRegistered(ctx context.Context, projectID string) {
	l.mutex.Lock()
	listeners := slices.Clone(l.register)
	l.mutex.Unlock()
	for _, listener := range listeners {
		listener.ProjectRegistered(ctx, projectID)
	}
}

// TellOpened tells that the Project was opened.
func (l *projectListeners) TellOpened(ctx context.Context, projectID string) {
	l.mutex.Lock()
	listeners := slices.Clone(l.open)
	l.mutex.Unlock()
	for _, listener := range listeners {
		listener.ProjectOpened(ctx, projectID)
	}
}

// TellClosed tells that the Project was closed.
func (l *projectListeners) TellClosed(ctx context.Context, projectID string) {
	l.mutex.Lock()
	listeners := slices.Clone(l.closing)
	l.mutex.Unlock()
	for _, listener := range listeners {
		listener.ProjectClosed(ctx, projectID)
	}
}

// TellUnregistered tells that the Project was forgotten.
func (l *projectListeners) TellUnregistered(ctx context.Context, projectID string) {
	l.mutex.Lock()
	listeners := slices.Clone(l.unregister)
	l.mutex.Unlock()
	for _, listener := range listeners {
		listener.ProjectUnregistered(ctx, projectID)
	}
}
