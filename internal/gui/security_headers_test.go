package gui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestGUISecurityHeaders(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))

	srv := webPageHandler(t, webHost{}, nil)

	// Main page carries CSP, X-Frame-Options: DENY, nosniff, and no-referrer.
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /: %d", rec.Code)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "script-src 'self'", "frame-ancestors 'none'", "object-src 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("GET / CSP = %q, missing %q", csp, want)
		}
	}
	if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("GET / X-Frame-Options = %q, want DENY", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("GET / X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("GET / Referrer-Policy = %q, want no-referrer", got)
	}

	// owl web 401 sign-in page carries strict CSP and framing/sniffing headers.
	wh := webHandler("3430", "0123456789abcdef-sec", 0, nil, srv)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept", "text/html")
	wRec := httptest.NewRecorder()
	wh.ServeHTTP(wRec, req)
	if wRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /: %d", wRec.Code)
	}
	if got := wRec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("401 page X-Frame-Options = %q, want DENY", got)
	}
	if got := wRec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("401 page X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := wRec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("401 page Referrer-Policy = %q, want no-referrer", got)
	}
	if csp401 := wRec.Header().Get("Content-Security-Policy"); !strings.Contains(csp401, "default-src 'none'") || !strings.Contains(csp401, "frame-ancestors 'none'") {
		t.Errorf("401 page CSP = %q", csp401)
	}
}
