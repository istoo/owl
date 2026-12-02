package gateway

import (
	"sync"
	"time"
)

// tokenBucket is a token bucket on an injected clock. A take with a token
// spends one; with none it says how long until one is back. burst is how
// many spare tokens it holds, and refill is how long one takes to come
// back. Both buckets that cap wrong tries (wrong remote keys,
// tooManyAuthFails, and join passwords, tooManyJoins) are this one type:
// they differ only in their numbers, never in what a take does.
type tokenBucket struct {
	sync.Mutex
	burst  float64
	refill time.Duration
	tokens float64
	last   time.Time
	now    func() time.Time
}

func newTokenBucket(burst int, refill time.Duration) *tokenBucket {
	return &tokenBucket{burst: float64(burst), refill: refill, tokens: float64(burst), now: time.Now}
}

// take spends a token and reports whether the caller is over the burst,
// with the wait until one refills when it is. The failure is not charged
// again while the bucket is empty.
func (t *tokenBucket) take() (over bool, retry time.Duration) {
	t.Lock()
	defer t.Unlock()
	now := t.now()
	if t.last.IsZero() {
		t.last = now
	}
	t.tokens += now.Sub(t.last).Seconds() / t.refill.Seconds()
	if t.tokens > t.burst {
		t.tokens = t.burst
	}
	t.last = now
	if t.tokens >= 1 {
		t.tokens--
		return false, 0
	}
	return true, time.Duration((1 - t.tokens) * float64(t.refill))
}

// reset refills the bucket and puts its clock back, so a test can hold it
// again: a counter never carries tries from one test into the next.
func (t *tokenBucket) reset() {
	t.Lock()
	t.tokens, t.last, t.now = t.burst, time.Time{}, time.Now
	t.Unlock()
}
