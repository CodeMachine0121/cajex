package worktree

import (
	"context"
	"slices"
	"sync"
)

// removalListeners are the features told that a worktree is gone.
type removalListeners struct {
	mutex     sync.Mutex
	listeners []IWorktreeRemovalListener
}

// Add adds a listener.
func (l *removalListeners) Add(listener IWorktreeRemovalListener) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.listeners = append(l.listeners, listener)
}

// TellRemoved tells every listener, also when the caller goes away meanwhile: the worktree is gone whatever it does.
func (l *removalListeners) TellRemoved(ctx context.Context, worktreeID string) {
	l.mutex.Lock()
	listeners := slices.Clone(l.listeners)
	l.mutex.Unlock()
	for _, listener := range listeners {
		listener.WorktreeRemoved(context.WithoutCancel(ctx), worktreeID)
	}
}
