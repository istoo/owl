package otlp

import (
	"net/http"
	"testing"
	"time"
)

// A collector's Retry-After may be a date as well as delta-seconds, and
// either is held to a minute: a date an hour out must not delay the next
// export for an hour.
func TestRetryDelayHoldsADateToOneMinute(t *testing.T) {
	now := time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC)
	if d, ok := retryDelay(now.Add(10*time.Minute).UTC().Format(http.TimeFormat), now); !ok || d != time.Minute {
		t.Fatalf("a date 10 minutes out = %v, %v; want 1m", d, ok)
	}
	if d, ok := retryDelay("30", now); !ok || d != 30*time.Second {
		t.Fatalf("30 seconds = %v, %v; want 30s", d, ok)
	}
	if d, ok := retryDelay("120", now); !ok || d != time.Minute {
		t.Fatalf("120 seconds = %v, %v; want 1m", d, ok)
	}
	if _, ok := retryDelay(now.Add(-time.Hour).UTC().Format(http.TimeFormat), now); ok {
		t.Error("a date in the past asked for a wait")
	}
	if _, ok := retryDelay("", now); ok {
		t.Error("an empty header asked for a wait")
	}
}
