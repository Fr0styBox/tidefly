// Package rollout changes the containers of a service. Jobs and the reconciler
// share it, so that both do it the same way and never at the same time.
package rollout

import "sync"

// Locks keeps the writers of one service apart. Whoever holds the lock has to
// read the service and its containers after taking it.
type Locks struct{ m sync.Map }

// NewLocks returns the locks one plane shares.
func NewLocks() *Locks { return &Locks{} }

// Lock waits for the service.
func (l *Locks) Lock(serviceID string) (unlock func()) {
	mu := l.of(serviceID)
	mu.Lock()
	return mu.Unlock
}

// TryLock takes the service only if nobody else works on it.
func (l *Locks) TryLock(serviceID string) (unlock func(), ok bool) {
	mu := l.of(serviceID)
	if !mu.TryLock() {
		return nil, false
	}
	return mu.Unlock, true
}

func (l *Locks) of(serviceID string) *sync.Mutex {
	m, _ := l.m.LoadOrStore(serviceID, &sync.Mutex{})
	return m.(*sync.Mutex)
}
