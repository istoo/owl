package settings

import (
	"path/filepath"
	"testing"
)

// The two environment switches and the two saved ones mean the same
// thing for the count: off in every spelling the docs name, and either
// variable alone is enough; usage details off stops what is shared but
// not the count of the user.
func TestStatsOffSwitches(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("OWL_NO_STATS", "")

	if StatsOff() || UsageStatsOff() {
		t.Fatal("off with nothing set")
	}
	for _, v := range []string{"", "0", "false"} {
		for _, k := range []string{"DO_NOT_TRACK", "OWL_NO_STATS"} {
			t.Setenv("DO_NOT_TRACK", "")
			t.Setenv("OWL_NO_STATS", "")
			t.Setenv(k, v)
			if StatsOff() || UsageStatsOff() {
				t.Errorf("%s=%q turns the count off", k, v)
			}
		}
	}
	for _, v := range []string{"1", "true", "yes", "FALSE"} {
		for _, k := range []string{"DO_NOT_TRACK", "OWL_NO_STATS"} {
			t.Setenv("DO_NOT_TRACK", "")
			t.Setenv("OWL_NO_STATS", "")
			t.Setenv(k, v)
			if !StatsOff() || !UsageStatsOff() {
				t.Errorf("%s=%q leaves the count on", k, v)
			}
		}
	}

	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("OWL_NO_STATS", "")
	if err := Save(Settings{NoStats: true}); err != nil {
		t.Fatal(err)
	}
	if !StatsOff() || !UsageStatsOff() {
		t.Fatal("NoStats saved, read on")
	}
	if err := Save(Settings{NoUsageStats: true}); err != nil {
		t.Fatal(err)
	}
	if StatsOff() {
		t.Fatal("usage details off must not stop the count of the user")
	}
	if !UsageStatsOff() {
		t.Fatal("NoUsageStats saved, read on")
	}
}
