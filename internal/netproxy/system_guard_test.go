package netproxy

import (
	"testing"
	"time"
)

// resetSystemCache clears what System read, so the platform test's fake
// tool is the one a read asks; it clears it again when the test ends.
//
// A read already under way resolves its tool when its command starts,
// not when System returned: a test that swaps PATH before that read ends
// makes it run the test's fake as though the test had asked for it. On a
// loaded machine System can give up waiting on a read (readWait) and
// leave it running into the next test (an earlier test's leftover, #57),
// so wait for it to end before clearing. holdReads waits the same way.
func resetSystemCache(t *testing.T) {
	t.Helper()
	clear := func() {
		if done := underWay(); done != nil {
			select {
			case <-done:
			case <-time.After(toolWait + 10*time.Second):
				t.Fatal("the read of the system proxy left under way never ended")
			}
		}
		sysCache.Lock()
		sysCache.at, sysCache.p, sysCache.failed = time.Time{}, Proxy{}, false
		sysCache.reading, sysCache.since = nil, time.Time{}
		sysCache.Unlock()
	}
	clear()
	t.Cleanup(clear)
}
