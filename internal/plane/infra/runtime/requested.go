package runtime

import (
	"sync"
	"time"
)

// An event follows its call at once, this only bounds what never gets one.
const requestedFor = time.Minute

// Requested remembers the containers a runtime was asked to end, so that their
// death is not taken for a crash. The zero value is ready to use.
type Requested struct {
	mu  sync.Mutex
	ids map[string]time.Time
}

// Mark takes the full ID of a container that is about to end.
func (r *Requested) Mark(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ids == nil {
		r.ids = map[string]time.Time{}
	}
	for other, at := range r.ids {
		if time.Since(at) > requestedFor {
			delete(r.ids, other)
		}
	}
	r.ids[id] = time.Now()
}

// Take reports whether the end of the container was asked for, once.
func (r *Requested) Take(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	at, ok := r.ids[id]
	delete(r.ids, id)
	return ok && time.Since(at) <= requestedFor
}
