package gateway

import (
	"testing"
	"time"
)

// The one bucket both caps are: a burst is allowed, the next take is over
// with a wait, half a refill period frees nothing, a whole one frees exactly
// one, and reset fills it again. Run for both numbers they are made with,
// so a change to either is caught here (their own tests check the callers).
func TestTokenBucketBurstRefillAndReset(t *testing.T) {
	for _, c := range []struct {
		name   string
		burst  int
		refill time.Duration
	}{
		{"wrong keys", authFailBurst, authFailRefill}, // 50, 1s
		{"join guesses", joinBurst, joinRefill},       // 10, 10s
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newTokenBucket(c.burst, c.refill)
			cur := time.Unix(1_700_000_000, 0)
			b.Lock()
			b.now = func() time.Time { return cur }
			b.Unlock()
			for i := 0; i < c.burst; i++ {
				if over, _ := b.take(); over {
					t.Fatalf("over within the burst, at try %d", i+1)
				}
			}
			over, retry := b.take()
			if !over || retry <= 0 {
				t.Fatalf("past the burst: over=%v retry=%v, want over with a wait", over, retry)
			}
			cur = cur.Add(c.refill / 2)
			if over, _ := b.take(); !over {
				t.Fatal("let a try through before a token refilled")
			}
			cur = cur.Add(c.refill)
			if over, _ := b.take(); over {
				t.Fatal("still over after a token refilled")
			}
			if over, _ := b.take(); !over {
				t.Fatal("let a second try through on one refilled token")
			}
			b.reset()
			for i := 0; i < c.burst; i++ {
				if over, _ := b.take(); over {
					t.Fatalf("reset didn't fill the burst, at try %d", i+1)
				}
			}
			if over, _ := b.take(); !over {
				t.Fatal("reset left more than the burst")
			}
		})
	}
}

// Two buckets never share a count: filling one doesn't hold the other.
func TestTokenBucketsApart(t *testing.T) {
	a, b := newTokenBucket(1, time.Hour), newTokenBucket(1, time.Hour)
	if over, _ := a.take(); over {
		t.Fatal("a's burst")
	}
	if over, _ := a.take(); !over {
		t.Fatal("a should be over")
	}
	if over, _ := b.take(); over {
		t.Fatal("b was held by a's tries")
	}
}
