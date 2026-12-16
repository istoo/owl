package gui

import (
	"testing"
	"time"

	"github.com/istoo/owl/internal/tune"
)

func TestTuneCallsSinceEachSkipsPreWindowCompactCalls(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	since := now.Add(-24 * time.Hour)
	oldAt := since.Add(-2 * time.Hour)
	newAt := now.Add(-1 * time.Hour)

	f := tuneFile{
		agent:  "claude",
		stream: "s1",
		models: []string{"claude-sonnet-4-6"},
		msgs:   []uint64{11, 22},
		calls: []tuneCall{
			{at: oldAt.UnixNano(), prompt: 12000, out: 300, msg: 0, model: 0},
			{at: newAt.UnixNano(), prompt: 24000, out: 600, msg: 1, model: 0},
		},
	}

	sinceNS := since.UnixNano()
	var kept []tune.Call
	for i := range f.calls {
		if f.calls[i].at != tuneZeroAt && f.calls[i].at < sinceNS {
			continue
		}
		kept = append(kept, f.call(i))
	}
	if len(kept) != 1 || kept[0].Prompt != 24000 || !kept[0].Time.Equal(newAt) {
		t.Fatalf("unexpected kept calls: %+v", kept)
	}
}
