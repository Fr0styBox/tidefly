package runtime

import (
	"slices"
	"sync"
	"time"
)

// An event follows its call at once, this only bounds what never gets one.
const requestedFor = time.Minute

// Requested remembers the ends a runtime was asked for, so that they are not
// taken for crashes. The zero value is ready to use.
type Requested struct {
	mu  sync.Mutex
	ids map[string][]time.Time
}

// Mark takes the full ID of a container that is about to end. Each call counts:
// the next one may come before the event of this one.
func (r *Requested) Mark(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ids == nil {
		r.ids = map[string][]time.Time{}
	}
	for other, at := range r.ids {
		if at = slices.DeleteFunc(at, expired); len(at) == 0 {
			delete(r.ids, other)
		} else {
			r.ids[other] = at
		}
	}
	r.ids[id] = append(r.ids[id], time.Now())
}

// Take reports whether an end of the container was asked for, once per Mark.
func (r *Requested) Take(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	at := slices.DeleteFunc(r.ids[id], expired)
	if len(at) == 0 {
		delete(r.ids, id)
		return false
	}
	r.ids[id] = at[1:]
	return true
}

func expired(at time.Time) bool { return time.Since(at) > requestedFor }
