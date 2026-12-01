package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/settings"
)

func TestOTelPreferencesAPI(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("OWL_OTEL_ENDPOINT", "https://environment.test")
	t.Setenv("OWL_OTEL_HEADERS", "Authorization=PRIVATE-ENV-SECRET")
	h := Handler(nil, nil)
	r := httptest.NewRecorder()
	h.ServeHTTP(r, httptest.NewRequest("POST", "/api/settings", strings.NewReader(`{"otel":{"enabled":true,"endpoint":"https://saved.test/","headers":{"Authorization":"Bearer saved"}}}`)))
	if r.Code != http.StatusOK {
		t.Fatalf("save: %d %s", r.Code, r.Body)
	}
	r = httptest.NewRecorder()
	h.ServeHTTP(r, httptest.NewRequest("GET", "/api/settings", nil))
	var got settingsJSON
	if err := json.Unmarshal(r.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.OTelEnv || !got.OTel.Enabled || got.OTel.Endpoint != "https://saved.test" || strings.Contains(r.Body.String(), "PRIVATE-ENV-SECRET") {
		t.Fatalf("preferences: %s", r.Body)
	}
	r = httptest.NewRecorder()
	h.ServeHTTP(r, httptest.NewRequest("POST", "/api/settings", strings.NewReader(`{"otel":{"enabled":true,"endpoint":"file:///tmp/secret"}}`)))
	if r.Code == http.StatusOK || settings.Load().OTel.Endpoint != "https://saved.test" {
		t.Fatalf("invalid endpoint overwrote preferences: %d %s", r.Code, r.Body)
	}
}

// The page's hint names every variable OTelExport reads: the list is
// settings.OTelEnvNames(), so a variable added there reaches the hint
// without a second list here to update.
func TestOTelEnvHintCoversEveryVariable(t *testing.T) {
	names := settings.OTelEnvNames()
	if len(names) == 0 {
		t.Fatal("settings.OTelEnvNames is empty")
	}
	// A developer's own environment may carry one of these; the subtests
	// check each alone, and t.Setenv restores what was there.
	for _, name := range names {
		if v, ok := os.LookupEnv(name); ok {
			t.Setenv(name, v)
			os.Unsetenv(name)
		}
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			v := "true"
			switch name {
			case "OWL_OTEL_ENDPOINT":
				v = "https://environment.test"
			case "OWL_OTEL_HEADERS":
				v = "Authorization=env"
			}
			t.Setenv(name, v)
			h := Handler(nil, nil)
			r := httptest.NewRecorder()
			h.ServeHTTP(r, httptest.NewRequest("GET", "/api/settings", nil))
			var got settingsJSON
			if err := json.Unmarshal(r.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if !got.OTelEnv {
				t.Fatalf("%s set, otelEnv not reported: %s", name, r.Body)
			}
		})
	}
}
