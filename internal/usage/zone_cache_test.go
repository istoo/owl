package usage

import (
	"testing"
	"time"

	"github.com/istoo/owl/internal/testenv"
)

// dayIn is t's date in loc.
func dayIn(t time.Time, loc *time.Location) string { return t.In(loc).Format(time.DateOnly) }

// The computer's zone moves the day a call falls on, and neither the
// summary nor the Requests page kept for the old zone is served under the
// new one: a call that is today in UTC and yesterday in a zone thirteen
// hours ahead is counted today before the move and not after it. A key
// that ignored the zone (or a stale constant) would answer the first
// twice.
func TestAnotherComputerZoneIsAnotherDayAndNotAKeptPage(t *testing.T) {
	pageHome(t)
	utc := time.UTC
	far := time.FixedZone("far", 13*3600) // midnight at 11:00 UTC
	// a moment and a call that are one day in UTC and two in far: the
	// call just before far's midnight, the moment just after
	base := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	var now, call time.Time
	for n := 0; n < 48 && now.IsZero(); n++ {
		at := base.Add(time.Duration(n) * time.Hour)
		for h := 1; h < 24; h++ {
			c := at.Add(-time.Duration(h) * time.Hour)
			if dayIn(c, utc) == dayIn(at, utc) && dayIn(c, far) != dayIn(at, far) {
				now, call = at, c
				break
			}
		}
	}
	if now.IsZero() {
		t.Fatal("no moment one day in UTC and two in far")
	}
	holdClock(t, now)
	Append(Record{Time: call, Agent: "claude", Provider: "openai", Model: "m", Input: 10, Status: 200})

	testenv.Zone(t, utc)
	if s := SummarizeTop(Today, 10); s.Calls != 1 {
		t.Errorf("UTC: Summary of today has %d calls, want 1", s.Calls)
	}
	if p := QueryPage(Today, Filter{}, 0, 10); p.Total != 1 {
		t.Errorf("UTC: Requests of today has %d, want 1", p.Total)
	}

	testenv.Zone(t, far)
	if s := SummarizeTop(Today, 10); s.Calls != 0 {
		t.Errorf("far: Summary of today has %d calls, want 0: a summary kept for UTC was reused", s.Calls)
	}
	if p := QueryPage(Today, Filter{}, 0, 10); p.Total != 0 {
		t.Errorf("far: Requests of today has %d, want 0: a page kept for UTC was reused", p.Total)
	}
	// the call is far's yesterday, where the days are read in far
	if p := QueryPage(All, Filter{Day: dayIn(call, far)}, 0, 10); p.Total != 1 {
		t.Errorf("far: Requests on %s has %d, want 1", dayIn(call, far), p.Total)
	}
}
