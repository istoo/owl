package provider

import "time"

// epochWhen reads a vendor's time given as epoch seconds or milliseconds,
// above msAbove meaning milliseconds: false for none, zero and negative.
// The crossover is a byte of the caller's: a reset in seconds at or past
// 1e12 is the year 33658, and one in milliseconds below 1e11 is 1973, so
// a caller says which side its vendor's values can be on. Every real
// time both sides pick the same spelling.
func epochWhen(v any, msAbove float64) (time.Time, bool) {
	n, ok := number(v)
	if !ok || n <= 0 {
		return time.Time{}, false
	}
	if n > msAbove {
		return time.UnixMilli(int64(n)), true
	}
	return time.Unix(int64(n), 0), true
}
