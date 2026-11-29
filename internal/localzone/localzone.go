// Package localzone is this computer's time zone as the process cuts its
// days by it, as a value code can read instead of time.Local.
//
// time.Local is read by time.Now, every timer and every os.Stat, from
// goroutines of their own, so a test that swapped it raced them all
// (#4360), and no wait could outlive them. Code that cuts days by this
// computer's zone reads Local here; a test sets another with SetLocal, and
// nothing reads time.Local itself that way.
package localzone

import (
	"sync/atomic"
	"time"
)

// local is the zone a test set, nil for time.Local.
var local atomic.Pointer[time.Location]

// Local is this computer's zone: time.Local, unless a test set another.
func Local() *time.Location {
	if l := local.Load(); l != nil {
		return l
	}
	return time.Local
}

// SetLocal makes Local answer loc until the returned func puts the zone
// that was there back. It is held atomically, so a background reader in the
// test's process sees one zone or the other, never a half-written one.
// Tests call it through testenv.Zone.
func SetLocal(loc *time.Location) (restore func()) {
	prev := local.Swap(loc)
	return func() { local.Store(prev) }
}
