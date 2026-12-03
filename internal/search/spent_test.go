package search

import (
	"testing"
	"time"

	"github.com/istoo/owl/internal/provider"
)

// TestUnwiredSpentPicksTheFirst is what a process that links no gateway
// gets: no hook reads as no model spent, so the first candidate is picked
// as the old path did. A wired hook that says spent passes it over.
func TestUnwiredSpentPicksTheFirst(t *testing.T) {
	was := Spent
	t.Cleanup(func() { Spent = was })
	Spent = nil
	p := provider.Provider{ID: "p"}
	cs := []SmallCand{{ID: "first", Cost: 1}, {ID: "second", Cost: 2}}
	if c, ready := SmallReadyOf(p, cs, provider.Chat); c.ID != "first" || !ready {
		t.Fatalf("unwired: %q ready=%v, want first ready", c.ID, ready)
	}
	Spent = func(provider.Provider, string, provider.Protocol, time.Time) bool { return true }
	if c, ready := SmallReadyOf(p, cs, provider.Chat); c.ID != "first" || ready {
		t.Fatalf("every candidate spent: %q ready=%v, want the first not ready", c.ID, ready)
	}
	Spent = func(_ provider.Provider, model string, _ provider.Protocol, _ time.Time) bool {
		return model == "first"
	}
	if c, ready := SmallReadyOf(p, cs, provider.Chat); c.ID != "second" || !ready {
		t.Fatalf("first spent: %q ready=%v, want second ready", c.ID, ready)
	}
}
