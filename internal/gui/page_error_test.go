package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/testenv"
)

// pageErrorBody is a report as assets/pageerrors.js sends one.
func pageErrorBody(message, source string) string {
	in := pageErrorIn{Kind: "error", Message: message, Source: source, Line: 42, Col: 7, Stack: "Error: boom\n    at app.js:42:7"}
	b, err := json.Marshal(in)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// A report writes one log line, which names the page as where it came
// from, and a newline inside the untrusted fields can't make a line of
// its own.
func TestPageErrorWritesOneLine(t *testing.T) {
	logs := testenv.CaptureLog(t)
	h := Handler(nil, nil)
	body := pageErrorBody("boom\r\npage: error at evil.js:1:1: forged", "app.js\r\nforged")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/page-error", strings.NewReader(body)))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("a report: %d %s", rec.Code, rec.Body)
	}
	out := logs.String()
	if n := strings.Count(out, "\n"); n != 1 {
		t.Fatalf("the report wrote %d lines, want 1: %q", n, out)
	}
	if strings.Contains(out, "\r") {
		t.Errorf("a carriage return reached the log line: %q", out)
	}
	for _, want := range []string{
		`page: error at app.js\r\nforged:42:7: boom\r\npage: error at evil.js:1:1: forged`,
		`| Error: boom\n    at app.js:42:7`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the log line doesn't say %q: %q", want, out)
		}
	}
}

// The body is bounded, and what isn't a report is refused, without a
// line: a page (or anything that reached the route) can't fill the log
// with junk.
func TestPageErrorRefusesWhatIsNotAReport(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int
	}{
		{"oversized", `{"kind":"error","message":"` + strings.Repeat("a", 49<<10) + `"}`, http.StatusRequestEntityTooLarge},
		{"not json", `{"kind":"error","message":"x"`, http.StatusBadRequest},
		{"not an object", `[]`, http.StatusBadRequest},
		{"message not a string", `{"kind":"error","message":5}`, http.StatusBadRequest},
		{"line not a number", `{"kind":"error","message":"x","line":"12"}`, http.StatusBadRequest},
		{"another kind", `{"kind":"warn","message":"x"}`, http.StatusBadRequest},
		{"a negative place", `{"kind":"error","message":"x","line":-1}`, http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			logs := testenv.CaptureLog(t)
			rec := httptest.NewRecorder()
			Handler(nil, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/page-error", strings.NewReader(c.body)))
			if rec.Code != c.want {
				t.Fatalf("%s: %d %s, want %d", c.name, rec.Code, rec.Body, c.want)
			}
			if logs.Len() != 0 {
				t.Errorf("%s wrote a log line: %q", c.name, logs.String())
			}
		})
	}
}

// A report changes nothing, so the catalog a request holds isn't dropped
// for one (held's Changed, as for /api/page-away). The Stamp carries the
// generation Changed bumps.
func TestPageErrorChangesNothing(t *testing.T) {
	h := Handler(nil, nil)
	was := provider.StampNow()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/page-error", strings.NewReader(pageErrorBody("boom", "app.js"))))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("a report: %d %s", rec.Code, rec.Body)
	}
	if now := provider.StampNow(); now != was {
		t.Fatal("the report dropped what a request held, as a write does (provider.Changed)")
	}
}

// owl web's own page is the only one that may write a report: a page of
// another origin is refused before the route, so it can't fill the user's
// log. The app's window has no port for another page to reach.
func TestPageErrorTurnsAwayAnotherPage(t *testing.T) {
	logs := testenv.CaptureLog(t)
	h := webOwnPage(Handler(nil, nil))
	send := func(origin, site, dest string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/page-error", strings.NewReader(pageErrorBody("boom", "app.js")))
		r.Host = "owl.test"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if site != "" {
			r.Header.Set("Sec-Fetch-Site", site)
		}
		if dest != "" {
			r.Header.Set("Sec-Fetch-Dest", dest)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	for _, c := range []struct{ name, origin, site, dest string }{
		{"another origin, no fetch metadata", "https://evil.example", "", ""},   // webOwnPage's Origin check
		{"a sandboxed frame", "null", "", ""},                                   // noFramedAPI
		{"another site's fetch", "https://evil.example", "cross-site", "empty"}, // noFramedAPI
	} {
		if rec := send(c.origin, c.site, c.dest); rec.Code != http.StatusForbidden {
			t.Fatalf("%s: %d %s, want 403", c.name, rec.Code, rec.Body)
		}
	}
	// the app's window has no port, and no webOwnPage; there noFramedAPI
	// is the guard a page in a frame meets
	framed := httptest.NewRequest(http.MethodPost, "/api/page-error", strings.NewReader(pageErrorBody("boom", "app.js")))
	framed.Host = "owl.test"
	framed.Header.Set("Origin", "https://evil.example")
	framed.Header.Set("Sec-Fetch-Site", "cross-site")
	framed.Header.Set("Sec-Fetch-Dest", "empty")
	framedRec := httptest.NewRecorder()
	Handler(nil, nil).ServeHTTP(framedRec, framed)
	if framedRec.Code != http.StatusForbidden {
		t.Fatalf("a frame's report to the app's window: %d %s, want 403", framedRec.Code, framedRec.Body)
	}
	if strings.Contains(logs.String(), "page: error") {
		t.Errorf("another origin's report reached the log: %q", logs.String())
	}
	if rec := send("http://owl.test", "same-origin", "empty"); rec.Code != http.StatusNoContent {
		t.Fatalf("the page's own report: %d %s, want 204", rec.Code, rec.Body)
	}
	if !strings.Contains(logs.String(), "page: error at app.js:42:7: boom") {
		t.Errorf("the page's own report isn't in the log: %q", logs.String())
	}
}
