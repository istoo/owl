package provider

import (
	"sync"
	"time"
)

// cacheFor is how long a Cache keeps an entry while StampNow says nothing
// changed: what the stamp can't see (another app rewriting an account's
// file, a model retired by its date, a provider resting) reaches what was
// built within it.
const cacheFor = time.Minute

// Cache keeps what is built by key while StampNow stays the same, for
// cacheFor at most. Lists and answers built from the providers' were
// built again for every caller though nothing had changed, by the
// gateway's catalog names and the agent's model lists alike; a Cache
// builds each key once per stamp.
//
// Get hands back the value kept as it is: a caller that changes or
// appends to it takes a copy first. Two callers that miss one key at once
// each build it; neither waits on the other.
type Cache[K comparable, V any] struct {
	mu sync.Mutex
	of map[K]cacheEntry[V]
	// sweep says an entry no one asks for again is let go cacheFor after
	// it was built, with a timer, so an idle owl holds none: a model list
	// kept for every agent was ~11 MB of an idle heap after one window
	// poll. A cache of a few small values leaves it off and keeps them
	// until the key is asked for again or Reset is called.
	sweep    bool
	sweeping bool
}

type cacheEntry[V any] struct {
	v     V
	stamp Stamp
	at    time.Time
}

// NewCache returns a cache of what build returns for each key. swept has
// a timer let go of the entries no caller asks for again; a cache of a
// few small values does without.
func NewCache[K comparable, V any](swept bool) *Cache[K, V] {
	return &Cache[K, V]{sweep: swept}
}

// Get is what build returns for k, kept while StampNow is the one it was
// built under and cacheFor has not gone by.
func (c *Cache[K, V]) Get(k K, build func() V) V {
	st := StampNow()
	c.mu.Lock()
	e, ok := c.of[k]
	c.mu.Unlock()
	if ok && e.stamp == st && time.Since(e.at) < cacheFor {
		return e.v
	}
	// built from what is there after st was taken: never older than st
	v := build()
	c.mu.Lock()
	if c.of == nil {
		c.of = map[K]cacheEntry[V]{}
	}
	// built under an older stamp, or past its minute and never asked for
	// again: it would not be served, and is let go as this one is built
	for k2, e2 := range c.of {
		if e2.stamp != st || time.Since(e2.at) >= cacheFor {
			delete(c.of, k2)
		}
	}
	c.of[k] = cacheEntry[V]{v, st, time.Now()}
	if c.sweep && !c.sweeping {
		c.sweeping = true
		time.AfterFunc(cacheFor, c.swept)
	}
	c.mu.Unlock()
	return v
}

// Len is how many keys are kept, for a test that checks nothing was
// built.
func (c *Cache[K, V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.of)
}

// Reset lets go of every entry: the next Get builds each again. For a
// caller whose inputs changed in a way Stamp can't see, and for a test
// that checks nothing more is built.
func (c *Cache[K, V]) Reset() {
	c.mu.Lock()
	c.of = nil
	c.mu.Unlock()
}

// swept lets go of the entries past cacheFor, and looks again when the
// next of the rest will be.
func (c *Cache[K, V]) swept() {
	c.mu.Lock()
	defer c.mu.Unlock()
	next := cacheFor
	for k, e := range c.of {
		if left := cacheFor - time.Since(e.at); left <= 0 {
			delete(c.of, k)
		} else if left < next {
			next = left
		}
	}
	if len(c.of) == 0 {
		c.of, c.sweeping = nil, false
		return
	}
	time.AfterFunc(next, c.swept)
}
