package settings

import "os"

// The daily count is off, and with it what owl is used with, when the
// process environment says so: DO_NOT_TRACK (the cross-tool convention)
// or OWL_NO_STATS set to anything but "", "0" or "false". internal/stats
// and internal/provider's partner counts both ask here, so the two
// switches mean the same thing in both places.

// StatsOff is whether the daily count is off: the environment switches
// above, or NoStats saved (Settings → Privacy).
func StatsOff() bool {
	return statsOffEnv() || Shared().NoStats
}

// UsageStatsOff is StatsOff, and NoUsageStats saved too: the agents,
// providers, models and plugins shared with the count are off, and so
// are the partner counts that go with them.
func UsageStatsOff() bool {
	if statsOffEnv() {
		return true
	}
	s := Shared()
	return s.NoStats || s.NoUsageStats
}

// statsOffEnv is the DO_NOT_TRACK / OWL_NO_STATS switch. Either one, set
// to anything but "", "0" or "false", turns the count off; the value is
// compared as written, so "FALSE" and "False" also count (off means off).
func statsOffEnv() bool {
	for _, k := range []string{"DO_NOT_TRACK", "OWL_NO_STATS"} {
		if v := os.Getenv(k); v != "" && v != "0" && v != "false" {
			return true
		}
	}
	return false
}
