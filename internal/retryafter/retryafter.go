// Package retryafter reads an HTTP Retry-After header (RFC 9110, section
// 10.2.3). The field value is either delta-seconds or an HTTP-date:
//
//	Retry-After = HTTP-date / delay-seconds
//
// RFC 9110's delay-seconds is a non-negative integer, but vendors send a
// fraction too ("1.5"), so Parse accepts any non-negative float. An
// HTTP-date is read with http.ParseTime.
//
// Parse answers only what the header says, as a duration from now. What a
// caller then does with it is policy, not protocol, and stays with the
// caller: the gateway bounds a vendor's wait, the OTLP exporter holds one
// to a minute, a loader clamps a passed date to zero and reads "none" as
// zero. Keeping those apart is the point of this package; don't move one
// caller's bound in here.
package retryafter

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Parse is how long the Retry-After value v asks to wait, measured from
// now, and whether v was one at all. An empty value or one that is neither
// delta-seconds nor an HTTP-date gives ok false. An HTTP-date gives the
// difference from now, which is zero or negative once it has passed;
// callers bound, clamp or ignore that as their own policy says. Delta-
// seconds too large for a duration are held at the longest wait it can
// say, so a caller's own bound (a minute, an hour) still applies.
func Parse(v string, now time.Time) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	if n, err := strconv.ParseFloat(v, 64); err == nil {
		if n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		if d := n * float64(time.Second); d < float64(math.MaxInt64) {
			return time.Duration(d), true
		}
		return time.Duration(math.MaxInt64), true
	}
	if t, err := http.ParseTime(v); err == nil {
		return t.Sub(now), true
	}
	return 0, false
}
