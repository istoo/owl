package gui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestSliceI18NReducesPayloadPerLanguage(t *testing.T) {
	src, err := os.ReadFile("assets/i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"en", "zh", "zh-TW", "ja", "de"} {
		sliced := sliceI18N(src, lang)
		if len(sliced) >= len(src)/2 {
			t.Errorf("lang=%s: sliced size %d not much smaller than full %d", lang, len(sliced), len(src))
		}
		text := string(sliced)
		if !strings.Contains(text, "const I18N = {") || !strings.Contains(text, "const NOTICES = [") {
			t.Errorf("lang=%s: sliced i18n.js missing I18N or NOTICES wrapper", lang)
		}
		for _, other := range []string{"zh", "zh-TW", "ja", "de"} {
			marker := "  " + other + ": {\n"
			if other == "zh-TW" {
				marker = "  \"zh-TW\": {\n"
			}
			has := strings.Contains(text, marker)
			want := other == lang
			if has != want {
				t.Errorf("lang=%s: contains %s = %v, want %v", lang, other, has, want)
			}
		}
	}

	// HTTP serving with ?lang=zh returns slim payload with ETag and 304 support.
	req := httptest.NewRequest(http.MethodGet, "/i18n.js?lang=zh", nil)
	rec := httptest.NewRecorder()
	if !serveI18N(rec, req) {
		t.Fatal("serveI18N did not handle /i18n.js?lang=zh")
	}
	if rec.Code != http.StatusOK || rec.Body.Len() >= len(src)/2 {
		t.Fatalf("status=%d len=%d (full=%d)", rec.Code, rec.Body.Len(), len(src))
	}
	etag := rec.Header().Get("ETag")
	req2 := httptest.NewRequest(http.MethodGet, "/i18n.js?lang=zh", nil)
	req2.Header.Set("If-None-Match", etag)
	rec2 := httptest.NewRecorder()
	serveI18N(rec2, req2)
	if rec2.Code != http.StatusNotModified {
		t.Fatalf("conditional GET status = %d, want 304", rec2.Code)
	}

	// HEAD must return headers without a body; non-GET/HEAD methods are rejected.
	headReq := httptest.NewRequest(http.MethodHead, "/i18n.js?lang=zh", nil)
	headRec := httptest.NewRecorder()
	if !serveI18N(headRec, headReq) {
		t.Fatal("serveI18N did not handle HEAD /i18n.js?lang=zh")
	}
	if headRec.Code != http.StatusOK || headRec.Body.Len() != 0 || headRec.Header().Get("ETag") != etag {
		t.Fatalf("HEAD status=%d bodyLen=%d etag=%q", headRec.Code, headRec.Body.Len(), headRec.Header().Get("ETag"))
	}

	postReq := httptest.NewRequest(http.MethodPost, "/i18n.js?lang=zh", nil)
	postRec := httptest.NewRecorder()
	if !serveI18N(postRec, postReq) {
		t.Fatal("serveI18N did not handle POST /i18n.js?lang=zh")
	}
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want 405", postRec.Code)
	}
}

func TestSlicePluginI18NAndPageWiring(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", h)
	t.Setenv("XDG_CACHE_HOME", h)

	// Plugin i18n.js files slice cleanly to each language and to empty owl.strings({}) for en.
	for _, plugin := range []string{"library", "routing", "sessions", "usage", "redact", "otel"} {
		path := "plugins/" + plugin + "/i18n.js"
		full, err := os.ReadFile("assets/" + path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for _, lang := range []string{"en", "zh", "zh-TW", "ja", "de"} {
			sl, ok := i18nSliceFor(path, lang, false)
			if !ok {
				t.Fatalf("%s lang=%s: i18nSliceFor failed", path, lang)
			}
			if len(sl.body) >= len(full)/2 {
				t.Errorf("%s lang=%s: sliced %d not much smaller than full %d", path, lang, len(sl.body), len(full))
			}
			if !strings.Contains(string(sl.body), "owl.strings({") {
				t.Errorf("%s lang=%s: missing owl.strings wrapper", path, lang)
			}
		}
	}

	// Core merge=1 endpoint emits owl.strings({ ... }) without redeclaring const I18N.
	mReq := httptest.NewRequest(http.MethodGet, "/i18n.js?lang=ja&merge=1", nil)
	mRec := httptest.NewRecorder()
	if !serveI18N(mRec, mReq) || mRec.Code != http.StatusOK {
		t.Fatalf("merge=1: status=%d", mRec.Code)
	}
	if strings.Contains(mRec.Body.String(), "const I18N") || !strings.HasPrefix(mRec.Body.String(), "owl.strings({\n  ja: {\n") {
		t.Fatalf("merge=1 unexpected body prefix: %q", mRec.Body.String()[:min(80, mRec.Body.Len())])
	}

	// GET / with Accept-Language wires lang= into core & plugin i18n script tags and sets Vary.
	srv := webPageHandler(t, webHost{}, nil)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /: %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `src="i18n.js?lang=zh&v=`) {
		t.Error("GET / with Accept-Language: zh-CN did not wire i18n.js?lang=zh&v=...")
	}
	if !strings.Contains(body, `src="plugins/routing/i18n.js?lang=zh&v=`) {
		t.Error("GET / with Accept-Language: zh-CN did not wire plugins/routing/i18n.js?lang=zh&v=...")
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Accept-Language") {
		t.Errorf("Vary = %q, want Accept-Language", rec.Header().Get("Vary"))
	}

	// Fetching the versioned sliced URL returns immutable Cache-Control.
	idx := strings.Index(body, `src="i18n.js?lang=zh&v=`)
	end := strings.IndexByte(body[idx+5:], '"')
	slicedURL := "/" + body[idx+5:idx+5+end]
	sRec := httptest.NewRecorder()
	srv.ServeHTTP(sRec, httptest.NewRequest(http.MethodGet, slicedURL, nil))
	if sRec.Code != http.StatusOK || sRec.Header().Get("Cache-Control") != "max-age=31536000, immutable" {
		t.Fatalf("GET %s: status=%d cc=%q", slicedURL, sRec.Code, sRec.Header().Get("Cache-Control"))
	}
}
