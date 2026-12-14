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
