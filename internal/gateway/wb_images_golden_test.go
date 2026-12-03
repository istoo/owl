package gateway

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/istoo/owl/internal/media"
	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/testenv"
)

// The WorkBuddy image-model fetch and cache are recorded here before they
// move to provider (governance batch 79), so the move can be checked line
// for line against what the gateway does today: the first ask, a cache hit,
// a stale list answered at once while it is asked again, the config's HTTP
// and business errors, and each build's own list.

var updateWBImagesGolden = flag.Bool("update-wb-images-golden", false, "rewrite testdata/wb_images_golden.json")

const wbImagesGoldenPath = "testdata/wb_images_golden.json"

type wbImagesGolden struct {
	Scenarios []wbImagesScenario `json:"scenarios"`
}

type wbImagesScenario struct {
	Name    string   `json:"name"`
	Models  []string `json:"models,omitempty"`
	Err     string   `json:"err,omitempty"`
	Configs int      `json:"configs"`
	Drawers []string `json:"drawers,omitempty"`
}

// wbFetchIDs is provider.WBImageModelsOf after the move; only this call
// changes then.
func wbFetchIDs(p provider.Provider, wait bool) ([]string, error) {
	ms, err := provider.WBImageModelsOf(context.Background(), provider.WBConfigClient, p, wait)
	ids := make([]string, 0, len(ms))
	for _, m := range ms {
		ids = append(ids, m.ID)
	}
	return ids, err
}

// wbErrText is what a caller shows of a config error; the move keeps the
// gateway's wording of it.
func wbErrText(err error) string {
	if err == nil {
		return ""
	}
	return wbConfigSaid(err).Error()
}

// wbAgeImages makes p's kept list older than its TTL, as an hour would.
func wbAgeImages(d time.Duration) {
	provider.AgeWBImagesForTest(d)
}

func wbDrawerLines(p provider.Provider) []string {
	var out []string
	for _, m := range media.Drawers(p) {
		s := m.ID
		if m.Images {
			s += ":images"
		}
		out = append(out, s)
	}
	return out
}

func wbAnswerJSON() func(path string, body map[string]any) string {
	return func(path string, body map[string]any) string {
		return `{"code":0,"msg":"OK","data":{"data":[{"b64_json":"` + base64.StdEncoding.EncodeToString(pngBytes) + `"}]}}`
	}
}

// wbWaitConfigs waits until the studio has been asked its config n times, as
// the background refresh does on its own goroutine.
func wbWaitConfigs(t *testing.T, st *wbStudio, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for st.count("GET /v3/config") < n {
		if time.Now().After(deadline) {
			t.Fatalf("the config was asked %d times, want %d", st.count("GET /v3/config"), n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestWBImagesGolden(t *testing.T) {
	// each scenario signs in through the fake plugin, which needs bun: with
	// none every scenario skipped and the golden read as 0 scenarios (red on
	// CI's jobs without bun), so the whole test skips as they would
	testenv.Bun(t)
	var got wbImagesGolden

	add := func(sc wbImagesScenario) { got.Scenarios = append(got.Scenarios, sc) }

	t.Run("first fetch and cache hit", func(t *testing.T) {
		st := &wbStudio{models: wbHunyuanModels, answer: wbAnswerJSON()}
		p := wbSignedIn(t, "workbuddy", st)
		ids, err := wbFetchIDs(p, true)
		add(wbImagesScenario{Name: "first fetch", Models: ids, Err: wbErrText(err), Configs: st.count("GET /v3/config"), Drawers: wbDrawerLines(p)})
		ids, err = wbFetchIDs(p, true)
		add(wbImagesScenario{Name: "cache hit", Models: ids, Err: wbErrText(err), Configs: st.count("GET /v3/config"), Drawers: wbDrawerLines(p)})
	})

	t.Run("stale list refreshes in the background", func(t *testing.T) {
		st := &wbStudio{models: wbHunyuanModels, answer: wbAnswerJSON()}
		p := wbSignedIn(t, "workbuddy", st)
		if _, err := wbFetchIDs(p, true); err != nil {
			t.Fatal(err)
		}
		st.setModels(wbGPTImageModels)
		wbAgeImages(2 * time.Hour)
		stale, err := wbFetchIDs(p, false) // answers at once, asks again behind it
		add(wbImagesScenario{Name: "stale answered", Models: stale, Err: wbErrText(err), Configs: st.count("GET /v3/config"), Drawers: wbDrawerLines(p)})
		wbWaitConfigs(t, st, 2)
		fresh, err := wbFetchIDs(p, true)
		add(wbImagesScenario{Name: "refreshed", Models: fresh, Err: wbErrText(err), Configs: st.count("GET /v3/config"), Drawers: wbDrawerLines(p)})
	})

	t.Run("config refuses with an HTTP error", func(t *testing.T) {
		st := &wbStudio{models: wbHunyuanModels, configStatus: http.StatusBadGateway, configBody: `{"code":14018,"msg":"credits used up"}`, answer: wbAnswerJSON()}
		p := wbSignedIn(t, "workbuddy", st)
		ids, err := wbFetchIDs(p, true)
		add(wbImagesScenario{Name: "config http error", Models: ids, Err: wbErrText(err), Configs: st.count("GET /v3/config"), Drawers: wbDrawerLines(p)})
		ids, err = wbFetchIDs(p, true) // inside wbImagesRetry: the same error, not another ask
		add(wbImagesScenario{Name: "config http error kept", Models: ids, Err: wbErrText(err), Configs: st.count("GET /v3/config"), Drawers: wbDrawerLines(p)})
	})

	t.Run("config refuses with its code", func(t *testing.T) {
		st := &wbStudio{models: wbHunyuanModels, configBody: `{"code":1001,"msg":"model unavailable"}`, answer: wbAnswerJSON()}
		p := wbSignedIn(t, "workbuddy", st)
		ids, err := wbFetchIDs(p, true)
		add(wbImagesScenario{Name: "config business error", Models: ids, Err: wbErrText(err), Configs: st.count("GET /v3/config"), Drawers: wbDrawerLines(p)})
	})

	t.Run("each build lists its own", func(t *testing.T) {
		st := &wbStudio{models: wbHunyuanModels, answer: wbAnswerJSON()}
		p := wbSignedIn(t, "workbuddy", st)
		ids, err := wbFetchIDs(p, true)
		add(wbImagesScenario{Name: "workbuddy", Models: ids, Err: wbErrText(err), Configs: st.count("GET /v3/config"), Drawers: wbDrawerLines(p)})
	})
	t.Run("each build lists its own: ai", func(t *testing.T) {
		st := &wbStudio{models: wbGPTImageModels, answer: wbAnswerJSON()}
		p := wbSignedIn(t, provider.WorkBuddyAIID, st)
		ids, err := wbFetchIDs(p, true)
		add(wbImagesScenario{Name: "workbuddy-ai", Models: ids, Err: wbErrText(err), Configs: st.count("GET /v3/config"), Drawers: wbDrawerLines(p)})
	})

	if *updateWBImagesGolden {
		b, err := json.MarshalIndent(got, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(wbImagesGoldenPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(wbImagesGoldenPath, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(wbImagesGoldenPath)
	if err != nil {
		t.Fatal(err)
	}
	var want wbImagesGolden
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	if len(got.Scenarios) != len(want.Scenarios) {
		t.Fatalf("%d scenarios, want %d", len(got.Scenarios), len(want.Scenarios))
	}
	for i, sc := range got.Scenarios {
		if sc.Name != want.Scenarios[i].Name {
			t.Fatalf("scenario %d is %q, want %q", i, sc.Name, want.Scenarios[i].Name)
		}
		g, w := sc, want.Scenarios[i]
		if g.Configs != w.Configs || g.Err != w.Err || !sameStrings(g.Models, w.Models) || !sameStrings(g.Drawers, w.Drawers) {
			t.Errorf("%s:\n got  models=%v err=%q configs=%d drawers=%v\n want models=%v err=%q configs=%d drawers=%v",
				sc.Name, g.Models, g.Err, g.Configs, g.Drawers, w.Models, w.Err, w.Configs, w.Drawers)
		}
	}
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
