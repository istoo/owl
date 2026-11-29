package provider

import (
	"reflect"
	"sync"
	"testing"
)

// A cache builds a key once while the stamp stays the same, and again
// once the stamp moves.
func TestCacheRebuildsWhenTheStampMoves(t *testing.T) {
	c := NewCache[string, int](false)
	builds := 0
	build := func() int { builds++; return builds }
	if got := c.Get("k", build); got != 1 {
		t.Fatalf("first: %d", got)
	}
	if got := c.Get("k", build); got != 1 || builds != 1 {
		t.Fatalf("kept while nothing changed: %d, %d builds", got, builds)
	}
	c.mu.Lock()
	e := c.of["k"]
	e.stamp.gen++ // as a write moves StampNow's generation
	c.of["k"] = e
	c.mu.Unlock()
	if got := c.Get("k", build); got != 2 || builds != 2 {
		t.Fatalf("after the stamp moved: %d, %d builds", got, builds)
	}
}

// A rebuild lets go of the keys built under an older stamp, or past
// their minute, that no one asks for again.
func TestCacheLetsGoStaleKeysAsItBuilds(t *testing.T) {
	c := NewCache[string, int](false)
	builds := 0
	build := func() int { builds++; return builds }
	c.Get("a", build)
	c.Get("b", build)
	Changed() // a provider, an account or a setting was written
	if got := c.Get("a", build); got != 3 {
		t.Fatalf("rebuilt: %d", got)
	}
	c.mu.Lock()
	n := len(c.of)
	_, b := c.of["b"]
	c.mu.Unlock()
	if n != 1 || b {
		t.Fatalf("a stale key was kept: %d kept, b there %v", n, b)
	}
}

// An entry past cacheFor is built again on its next ask.
func TestCacheRebuildsPastItsMinute(t *testing.T) {
	c := NewCache[string, int](false)
	builds := 0
	build := func() int { builds++; return builds }
	c.Get("k", build)
	c.mu.Lock()
	e := c.of["k"]
	e.at = e.at.Add(-2 * cacheFor)
	c.of["k"] = e
	c.mu.Unlock()
	if got := c.Get("k", build); got != 2 || builds != 2 {
		t.Fatalf("past its minute: %d, %d builds", got, builds)
	}
}

// A swept cache lets go of the entries no one asks for again, and looks
// again for the rest; a cache without sweep keeps them until their key is
// asked for again or Reset is called.
func TestCacheSweepLetsGoWhatNoOneAsksForAgain(t *testing.T) {
	c := NewCache[string, []string](true)
	build := func() []string { return []string{"a", "b"} }
	c.Get("old", build)
	c.Get("fresh", build)
	c.mu.Lock()
	if !c.sweeping {
		c.mu.Unlock()
		t.Fatal("no sweep armed for what is kept")
	}
	e := c.of["old"]
	e.at = e.at.Add(-2 * cacheFor)
	c.of["old"] = e
	c.mu.Unlock()

	c.swept()
	c.mu.Lock()
	_, old := c.of["old"]
	_, fresh := c.of["fresh"]
	sweeping := c.sweeping
	c.mu.Unlock()
	if old || !fresh || !sweeping {
		t.Fatalf("after a sweep: old kept %v, fresh kept %v, sweep armed %v; want false, true, true", old, fresh, sweeping)
	}

	c.mu.Lock()
	e = c.of["fresh"]
	e.at = e.at.Add(-2 * cacheFor)
	c.of["fresh"] = e
	c.mu.Unlock()
	c.swept()
	c.mu.Lock()
	n, sweeping := len(c.of), c.sweeping
	c.mu.Unlock()
	if n != 0 || sweeping {
		t.Fatalf("after the last went: %d kept, sweep armed %v", n, sweeping)
	}

	// asked again after the sweep, it is built again and the sweep is
	// armed again
	builds := 0
	c.Get("old", func() []string { builds++; return build() })
	if builds != 1 {
		t.Fatal("what was let go was not built again on its next ask")
	}
	c.mu.Lock()
	armed := c.sweeping
	c.mu.Unlock()
	if !armed {
		t.Fatal("no sweep armed for what was kept after the last one went")
	}
}

// Get hands back what it keeps, not a copy: a caller that changes or
// appends to it takes a copy first. A copy per look was 42 MB of what
// twenty window polls allocated.
func TestCacheHandsBackTheValueItKeeps(t *testing.T) {
	c := NewCache[string, []string](false)
	build := func() []string { return []string{"a", "b"} }
	want := append([]string(nil), build()...)
	a, b := c.Get("k", build), c.Get("k", build)
	if &a[0] != &b[0] {
		t.Fatal("a look copies what is kept")
	}
	own := append([]string(nil), a...)
	own[0] = "changed"
	if got := c.Get("k", build); !reflect.DeepEqual(got, want) {
		t.Fatalf("what is kept was written into: %v", got)
	}
}

// Reset lets go of every entry: the next Get builds it again.
func TestCacheResetBuildsAgain(t *testing.T) {
	c := NewCache[string, int](false)
	builds := 0
	build := func() int { builds++; return builds }
	c.Get("k", build)
	if n := c.Len(); n != 1 {
		t.Fatalf("%d keys kept", n)
	}
	c.Reset()
	if n := c.Len(); n != 0 {
		t.Fatalf("%d keys kept after Reset", n)
	}
	if got := c.Get("k", build); got != 2 || builds != 2 {
		t.Fatalf("after Reset: %d, %d builds", got, builds)
	}
}

// Concurrent misses of one key each build it and neither waits on the
// other; this is run under -race, where a map read or write without the
// lock shows.
func TestCacheConcurrentGets(t *testing.T) {
	for _, swept := range []bool{false, true} {
		c := NewCache[string, int](swept)
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := range 100 {
					c.Get("k", func() int { return j })
					c.Get("other", func() int { return j })
					c.Len()
				}
			}()
		}
		wg.Wait()
	}
}
