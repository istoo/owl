package gui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestPanelModeTrimsDesktopOnlyAssets(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))

	handler := webPageHandler(t, webHost{}, nil)

	// Full desktop page keeps desktop-only plugin assets.
	wFull := httptest.NewRecorder()
	handler.ServeHTTP(wFull, httptest.NewRequest(http.MethodGet, "/", nil))
	if wFull.Code != http.StatusOK {
		t.Fatalf("GET / = %d", wFull.Code)
	}
	fullHTML := wFull.Body.String()
	for _, want := range []string{"plugins.js", "context.js", "plugins/library/client.js", "plugins/sessions/client.js"} {
		if !strings.Contains(fullHTML, want) {
			t.Fatalf("desktop HTML missing %q", want)
		}
	}

	// Tray panel page (?mode=panel) omits desktop-only plugin scripts and styles
	// while keeping the panel runtime scripts.
	wPanel := httptest.NewRecorder()
	handler.ServeHTTP(wPanel, httptest.NewRequest(http.MethodGet, "/?mode=panel", nil))
	if wPanel.Code != http.StatusOK {
		t.Fatalf("GET /?mode=panel = %d", wPanel.Code)
	}
	panelHTML := wPanel.Body.String()
	for _, drop := range []string{
		"plugins.js",
		"pluginpages.js",
		"context.js",
		"context.css",
		"plugins.css",
		"plugins/library/client.js",
		"plugins/sessions/client.js",
		"plugins/redact/client.js",
		"plugins/otel/page.js",
	} {
		if strings.Contains(panelHTML, drop) {
			t.Fatalf("panel HTML should omit desktop-only asset %q", drop)
		}
	}
	for _, keep := range []string{
		"app.js",
		"kernel.js",
		"plugins/routing/client.js",
		"plugins/usage/client.js",
		"plugins/usage/page.js",
		"start.js",
	} {
		if !strings.Contains(panelHTML, keep) {
			t.Fatalf("panel HTML missing required asset %q", keep)
		}
	}
}
