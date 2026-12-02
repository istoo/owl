package netproxy

import (
	"testing"
	"time"
)

// resetSystemCache clears what System read, so the platform test's fake
// tool is the one a read asks; it clears it again when the test ends.
func resetSystemCache(t *testing.T) {
	t.Helper()
	clear := func() {
		sysCache.Lock()
		sysCache.at, sysCache.p, sysCache.failed = time.Time{}, Proxy{}, false
		sysCache.reading, sysCache.since = nil, time.Time{}
		sysCache.Unlock()
	}
	clear()
	t.Cleanup(clear)
}
