// Package keyedmutex locks by key: work under one key waits its turn, work under different keys does not.
package keyedmutex

import "sync"

// Mutex is one lock per key; the zero value is ready to use. A key's lock is kept for good, so the keys must be few.
type Mutex struct {
	mutex sync.Mutex
	locks map[string]*sync.Mutex
}

// Lock takes the key's lock, waiting while someone holds it, and returns the function that lets it go.
func (m *Mutex) Lock(key string) (unlock func()) {
	m.mutex.Lock()
	if m.locks == nil {
		m.locks = map[string]*sync.Mutex{}
	}
	lock, found := m.locks[key]
	if !found {
		lock = &sync.Mutex{}
		m.locks[key] = lock
	}
	m.mutex.Unlock()
	lock.Lock()
	return lock.Unlock
}
