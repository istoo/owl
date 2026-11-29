package retryafter

import (
	"math"
	"net/http"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	// A now far from the real clock: a date's answer is measured from the
	// now Parse is given, and reading the wall clock here would show.
	now := time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC)
	date := func(d time.Duration) string {
		return now.Add(d).UTC().Format(http.TimeFormat)
	}
	for _, tt := range []struct {
		name string
		v    string
		want time.Duration
		ok   bool
	}{
		{"integer seconds", "120", 120 * time.Second, true},
		{"fractional seconds", "1.5", 1500 * time.Millisecond, true},
		{"zero", "0", 0, true},
		{"surrounding whitespace", "  \t120 \n", 120 * time.Second, true},
		{"date in the future", date(90 * time.Second), 90 * time.Second, true},
		{"date in the past", date(-time.Hour), -time.Hour, true},
		{"negative", "-5", 0, false},
		{"garbage", "soon", 0, false},
		{"empty", "", 0, false},
		{"whitespace only", "   ", 0, false},
		{"NaN", "NaN", 0, false},
		{"infinite", "+Inf", 0, false},
		{"too large is held at the longest", "1e300", time.Duration(math.MaxInt64), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Parse(tt.v, now)
			if ok != tt.ok || got != tt.want {
				t.Fatalf("Parse(%q) = %v, %v; want %v, %v", tt.v, got, ok, tt.want, tt.ok)
			}
		})
	}
}
