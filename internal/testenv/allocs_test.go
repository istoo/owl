package testenv

import (
	"sync/atomic"
	"testing"
)

var allocSink atomic.Pointer[[]byte]

// stray is a goroutine that allocates whenever it is asked, as one an
// earlier test left running does while a later test counts: noisy(n)
// gives it n calls' worth of asks, each waited on, so its allocations
// land inside the measurement.
func stray(t *testing.T) (noisy func(calls int) func()) {
	ask, done := make(chan struct{}), make(chan struct{})
	go func() {
		for range ask {
			for range 100 {
				b := make([]byte, 64)
				allocSink.Store(&b)
			}
			done <- struct{}{}
		}
	}()
	t.Cleanup(func() { close(ask) })
	return func(calls int) func() {
		n := 0
		return func() {
			if n++; n <= calls {
				ask <- struct{}{}
				<-done
			}
		}
	}
}

// TestAllocsLeavesOutAStrayGoroutine: allocations another goroutine makes
// in one round are left out of the lowest round, and f's own are counted
// in full.
func TestAllocsLeavesOutAStrayGoroutine(t *testing.T) {
	noisy := stray(t)
	// AllocsPerRun calls f once to warm up, then runs times
	if n := testing.AllocsPerRun(20, noisy(21)); n == 0 {
		t.Fatal("the stray goroutine's allocations weren't counted by AllocsPerRun; the test proves nothing")
	}
	if n := Allocs(20, noisy(21)); n != 0 {
		t.Fatalf("Allocs counted another goroutine's allocations in its first round: %v", n)
	}
	own := func() { b := make([]byte, 64); allocSink.Store(&b) }
	want := testing.AllocsPerRun(20, own)
	if want == 0 {
		t.Fatal("own allocates nothing here")
	}
	quiet := noisy(21)
	if n := Allocs(20, func() { quiet(); own() }); n != want {
		t.Fatalf("Allocs of f with noise in one round = %v, want f's own %v", n, want)
	}
}
