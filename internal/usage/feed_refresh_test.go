package usage

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/istoo/owl/internal/sessions"
)

// A reader that waits for a refresh under way is answered with that
// refresh's rows. A third reader may start another refresh between the
// first one letting go of the lock and waking its waiters; the waiter must
// still get the rows of the refresh it waited for, not the newer one's
// half-written state. Reading the newer state used to give nil rows, so the
// waiter's page said nothing had changed and its cursor advanced past the
// changes for good.
func TestFeedWaiterGetsTheRefreshItWaitedFor(t *testing.T) {
	now := feedTest(t)
	Append(Record{Time: now, Agent: "codex", Provider: "p", Model: "m", Input: 10, Status: 200, Session: "s"})
	// a cursor whose sequence is not -1: a fresh FeedStart would take the
	// read above's memo instead of reaching the refresh
	seed := feedRead(t, FeedStart, 100)
	cursor := seed.Next
	// a change for the refresh under way to find
	Append(Record{Time: now, Agent: "codex", Provider: "p", Model: "m", Input: 11, Status: 200, Session: "s2"})

	var scans atomic.Int32
	scan1, scan2 := make(chan struct{}), make(chan struct{})
	release1, hold2 := make(chan struct{}), make(chan struct{})
	LogCalls = func(time.Time) []sessions.Call {
		switch scans.Add(1) {
		case 1:
			close(scan1)
			<-release1
		case 2:
			close(scan2)
			<-hold2
		}
		return nil
	}

	// knows the waiter is parked on the refresh it found
	waited := make(chan struct{})
	var waitOnce sync.Once
	feedRefreshWaitHook = func() { waitOnce.Do(func() { close(waited) }) }
	// holds the refresh after it has let go of the lock, before it wakes
	// its waiters
	paused := make(chan struct{})
	release := make(chan struct{})
	var doneOnce sync.Once
	feedRefreshDoneHook = func() { doneOnce.Do(func() { close(paused); <-release }) }
	t.Cleanup(func() { feedRefreshWaitHook, feedRefreshDoneHook = nil, nil })

	// let everything go even when an assertion below stops the test: a
	// rerun of a failing test must not leave its readers parked
	var once1, onceRel, once2 sync.Once
	letGo1 := func() { once1.Do(func() { close(release1) }) }
	letGo := func() { onceRel.Do(func() { close(release) }) }
	letThirdGo := func() { once2.Do(func() { close(hold2) }) }
	var wg sync.WaitGroup
	defer func() {
		letGo1()
		letGo()
		letThirdGo()
		wg.Wait()
	}()

	type answer struct {
		page FeedPage
		err  error
	}
	start := func() chan answer {
		out := make(chan answer, 1)
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, err := FeedRead(FeedRequest{Cursor: cursor, Limit: 100})
			out <- answer{p, err}
		}()
		return out
	}

	refresher := start()
	<-scan1 // it is in the ledger, with the refresh recorded
	waiter := start()
	<-waited // the waiter has found that refresh and is about to wait
	letGo1()
	<-paused // the refresh has let go of the lock, its waiters not yet woken
	third := start()
	<-scan2 // another refresh is under way, its answer not in place
	letGo()
	got := <-waiter
	if got.err != nil {
		t.Fatalf("waiter: %v", got.err)
	}
	if len(got.page.Items) == 0 {
		t.Fatal("the waiter got no rows: it was answered by a refresh that had not finished")
	}
	letThirdGo() // the third refresh may finish now
	<-refresher
	<-third
	wg.Wait()
}
