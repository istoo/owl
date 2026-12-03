package provider

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/istoo/owl/internal/catalog"
)

// Antigravity's picker (2.29.0) gathers "<name> (Low)", "(Medium)",
// "(High)", "(XHigh)", "(Max)" into one row with an effort menu; a
// level it has no word for is left out, and a model with one level left
// is listed once, as a menu of one is no choice (YujunT46308 on X).
func TestAntigravityLevels(t *testing.T) {
	t.Cleanup(AntigravityBuiltinForTest()) // the retired built-in route
	for _, c := range []struct {
		in, want []string
	}{
		{[]string{"high", "low"}, []string{"low", "high"}},
		{[]string{"none", "minimal", "low", "medium", "high", "xhigh", "max"}, []string{"low", "medium", "high", "xhigh", "max"}},
		{[]string{"minimal", "high"}, nil},
		{[]string{"high"}, nil},
		{nil, nil},
	} {
		if got := AntigravityLevels(c.in); !slices.Equal(got, c.want) {
			t.Errorf("AntigravityLevels(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

// The model the app starts on is listed as its catalog lists it: at the
// level asked, fitted to the model's, else at medium, as the app's own
// picker starts one, else its weakest; a model with no levels as it is.
func TestAntigravityModelStartsOnALevel(t *testing.T) {
	t.Cleanup(AntigravityBuiltinForTest()) // the retired built-in route
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if err := Save(Provider{ID: "ds", Name: "DS", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"three", "two", "plain"}}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("ds", "http://127.0.0.1:1/v1", []catalog.Model{{ID: "three", Efforts: []string{"low", "medium", "high"}}, {ID: "two", Efforts: []string{"low", "high"}}, {ID: "plain"}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ ref, want, got string }{
		{"ds/three", "", "ds/three:medium"},
		{"ds/three", "high", "ds/three:high"},
		{"ds/three", "xhigh", "ds/three:high"},
		{"ds/two", "", "ds/two:low"},
		{"ds/two", "medium", "ds/two:high"},
		{"ds/plain", "high", "ds/plain"},
		{"ds/gone", "high", "ds/gone"},
	} {
		if got := AntigravityModel(c.ref, c.want); got != c.got {
			t.Errorf("AntigravityModel(%q, %q) = %q, want %q", c.ref, c.want, got, c.got)
		}
	}
}

// TestAntigravityModelGolden compares every answer against the matrix
// recorded on the gateway's code before the move
// (testdata/antigravity_golden.json): five refs, one with five levels,
// one with a single level, one with none, one with two and one missing,
// against five wants.
func TestAntigravityModelGolden(t *testing.T) {
	t.Cleanup(AntigravityBuiltinForTest()) // the retired built-in route
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if err := Save(Provider{ID: "ds", Name: "DS", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"multi", "one", "plain", "two"}}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("ds", "http://127.0.0.1:1/v1", []catalog.Model{
		{ID: "multi", Efforts: []string{"low", "medium", "high", "xhigh", "max"}},
		{ID: "one", Efforts: []string{"high"}},
		{ID: "plain"},
		{ID: "two", Efforts: []string{"low", "high"}},
	}); err != nil {
		t.Fatal(err)
	}
	type row struct {
		Ref  string `json:"ref"`
		Want string `json:"want"`
		Got  string `json:"got"`
	}
	b, err := os.ReadFile("testdata/antigravity_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden []row
	if err := json.Unmarshal(b, &golden); err != nil {
		t.Fatal(err)
	}
	var n int
	for _, ref := range []string{"ds/multi", "ds/one", "ds/plain", "ds/two", "ds/gone"} {
		for _, want := range []string{"", "medium", "xhigh", "HIGH", "ultra"} {
			if n >= len(golden) {
				t.Fatalf("golden has %d rows, the test has more cases", len(golden))
			}
			w := golden[n]
			n++
			if w.Ref != ref || w.Want != want {
				t.Errorf("golden row %d is %q/%q, the test asked %q/%q", n-1, w.Ref, w.Want, ref, want)
				continue
			}
			if got := AntigravityModel(ref, want); got != w.Got {
				t.Errorf("AntigravityModel(%q, %q) = %q, want %q", ref, want, got, w.Got)
			}
		}
	}
	if n != len(golden) {
		t.Errorf("golden has %d rows, the test covered %d", len(golden), n)
	}
}
