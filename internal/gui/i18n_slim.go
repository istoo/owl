package gui

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// i18nSlimCache caches per-language slices of assets/i18n.js so a page
// requesting /i18n.js?lang=zh (or en/zh-TW/ja/de) only downloads its active
// language (~500 KB) instead of all 4 languages (~2.2 MB), while keeping
// assets/i18n.js as the single source of truth on disk and in tests.
var i18nSlimCache struct {
	mu    sync.Mutex
	src   []byte
	byTag map[string]i18nSlice
}

type i18nSlice struct {
	body []byte
	etag string
}

// sliceI18N keeps only the requested language block from assets/i18n.js
// (or an empty I18N object for "en"), preserving the header and tail
// (NOTICES, t(), setLocale(), etc.) byte-for-byte. If lang is unknown or
// parsing does not match the expected structure, the full source is returned.
func sliceI18N(src []byte, lang string) []byte {
	lang = strings.TrimSpace(lang)
	switch lang {
	case "en", "zh", "zh-TW", "ja", "de":
	default:
		return src
	}
	const headMark = "const I18N = {\n"
	headIdx := bytes.Index(src, []byte(headMark))
	if headIdx < 0 {
		return src
	}
	bodyStart := headIdx + len(headMark)
	endMark := []byte("\n};\n\n// Every notice")
	bodyEnd := bytes.Index(src[bodyStart:], endMark)
	if bodyEnd < 0 {
		return src
	}
	tailStart := bodyStart + bodyEnd + 1 // points at "};\n\n// Every notice"

	if lang == "en" {
		var out bytes.Buffer
		out.Grow(bodyStart + len(src) - tailStart + 16)
		out.Write(src[:bodyStart])
		out.Write(src[tailStart:])
		return out.Bytes()
	}

	// Locate language blocks inside src[bodyStart : bodyStart+bodyEnd].
	block := src[bodyStart : bodyStart+bodyEnd]
	type span struct {
		name  string
		start int
	}
	markers := []struct {
		name string
		line []byte
	}{
		{"zh", []byte("  zh: {\n")},
		{"zh-TW", []byte("  \"zh-TW\": {\n")},
		{"ja", []byte("  ja: {\n")},
		{"de", []byte("  de: {\n")},
	}
	var spans []span
	for _, m := range markers {
		if idx := bytes.Index(block, m.line); idx >= 0 {
			spans = append(spans, span{name: m.name, start: idx})
		}
	}
	if len(spans) == 0 {
		return src
	}
	// Find the requested language span and end it at the next language start or end of block.
	targetIdx := -1
	for i, sp := range spans {
		if sp.name == lang {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return src
	}
	start := spans[targetIdx].start
	end := len(block)
	for _, sp := range spans {
		if sp.start > start && sp.start < end {
			end = sp.start
		}
	}

	var out bytes.Buffer
	out.Grow(bodyStart + (end - start) + (len(src) - tailStart) + 16)
	out.Write(src[:bodyStart])
	out.Write(block[start:end])
	out.Write(src[tailStart:])
	return out.Bytes()
}

func serveI18N(rw http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != "/i18n.js" {
		return false
	}
	lang := strings.TrimSpace(r.URL.Query().Get("lang"))
	if lang == "" {
		return false
	}
	switch lang {
	case "en", "zh", "zh-TW", "ja", "de":
	default:
		return false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		rw.Header().Set("Allow", "GET, HEAD")
		http.Error(rw, "method not allowed", http.StatusMethodNotAllowed)
		return true
	}

	i18nSlimCache.mu.Lock()
	if i18nSlimCache.src == nil {
		b, err := fs.ReadFile(staticFS(), "i18n.js")
		if err != nil {
			i18nSlimCache.mu.Unlock()
			return false
		}
		i18nSlimCache.src = b
		i18nSlimCache.byTag = map[string]i18nSlice{}
	}
	sl, ok := i18nSlimCache.byTag[lang]
	if !ok {
		body := sliceI18N(i18nSlimCache.src, lang)
		sum := sha256.Sum256(body)
		sl = i18nSlice{body: body, etag: `"` + hex.EncodeToString(sum[:8]) + `"`}
		i18nSlimCache.byTag[lang] = sl
	}
	i18nSlimCache.mu.Unlock()

	rw.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	rw.Header().Set("Cache-Control", "no-cache")
	rw.Header().Set("Vary", "Accept-Encoding")
	rw.Header().Set("ETag", sl.etag)
	rw.Header().Set("Content-Length", strconv.Itoa(len(sl.body)))
	if r.Header.Get("If-None-Match") == sl.etag {
		rw.WriteHeader(http.StatusNotModified)
		return true
	}
	if r.Method == http.MethodHead {
		rw.WriteHeader(http.StatusOK)
		return true
	}
	_, _ = rw.Write(sl.body)
	return true
}
