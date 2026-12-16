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

	"github.com/istoo/owl/internal/settings"
)

// i18nSlimCache caches per-language slices of assets/i18n.js and each built-in
// plugin's assets/plugins/<id>/i18n.js so a page only downloads its active
// language instead of all 4 translations (~3.2 MB combined), while keeping
// the asset files as the single source of truth on disk and in tests.
var i18nSlimCache struct {
	mu    sync.Mutex
	src   map[string][]byte
	byKey map[string]i18nSlice
}

type i18nSlice struct {
	body []byte
	sum  [32]byte
	etag string
}

// isI18NLang reports whether lang is one of the UI's supported language tags.
func isI18NLang(lang string) bool {
	switch lang {
	case "en", "zh", "zh-TW", "ja", "de":
		return true
	}
	return false
}

// isI18NAsset reports whether name (relative to assets/, no leading slash) is
// the core i18n.js or a built-in plugin's plugins/<id>/i18n.js.
func isI18NAsset(name string) bool {
	if name == "i18n.js" {
		return true
	}
	if !strings.HasPrefix(name, "plugins/") || !strings.HasSuffix(name, "/i18n.js") {
		return false
	}
	id := strings.TrimSuffix(strings.TrimPrefix(name, "plugins/"), "/i18n.js")
	return id != "" && !strings.Contains(id, "/") && !strings.Contains(id, "..")
}

// acceptLang maps an HTTP Accept-Language header's primary preference to one of
// owl's UI language tags (matching i18n.js's sysLocale). Returns "" when the
// header is empty or unparseable.
func acceptLang(hdr string) string {
	hdr = strings.TrimSpace(hdr)
	if hdr == "" {
		return ""
	}
	bestTag := ""
	bestQ := -1.0
	for _, part := range strings.Split(hdr, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		tag := part
		q := 1.0
		if semi := strings.IndexByte(part, ';'); semi >= 0 {
			tag = strings.TrimSpace(part[:semi])
			for _, p := range strings.Split(part[semi+1:], ";") {
				p = strings.TrimSpace(p)
				if strings.HasPrefix(p, "q=") || strings.HasPrefix(p, "Q=") {
					if v, err := strconv.ParseFloat(strings.TrimSpace(p[2:]), 64); err == nil {
						q = v
					}
				}
			}
		}
		if tag == "" || tag == "*" || q <= 0 {
			continue
		}
		if q > bestQ {
			bestQ = q
			bestTag = strings.ToLower(tag)
		}
	}
	if bestTag == "" {
		return ""
	}
	if strings.HasPrefix(bestTag, "zh-tw") || strings.HasPrefix(bestTag, "zh-hk") ||
		strings.HasPrefix(bestTag, "zh-mo") || strings.HasPrefix(bestTag, "zh-hant") {
		return "zh-TW"
	}
	switch {
	case strings.HasPrefix(bestTag, "zh"):
		return "zh"
	case strings.HasPrefix(bestTag, "ja"):
		return "ja"
	case strings.HasPrefix(bestTag, "de"):
		return "de"
	default:
		return "en"
	}
}

// pageI18NLang decides which single-language i18n slice GET / should reference
// in its <script> tags. varied is true when Accept-Language determined the choice.
// Returns "" when no language preference is known (so full i18n.js is served).
func pageI18NLang(r *http.Request) (lang string, varied bool) {
	if q := strings.TrimSpace(r.URL.Query().Get("locale")); isI18NLang(q) {
		return q, false
	}
	if s := settings.Load(); isI18NLang(s.Lang) {
		return s.Lang, false
	}
	if al := acceptLang(r.Header.Get("Accept-Language")); al != "" {
		return al, true
	}
	return "", false
}

// extractLangBlock returns the byte span inside block (the contents between
// the opening "{\n" and closing "\n};" / "\n});") for the requested language.
func extractLangBlock(block []byte, lang string) ([]byte, bool) {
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
		return nil, false
	}
	targetIdx := -1
	for i, sp := range spans {
		if sp.name == lang {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return nil, false
	}
	start := spans[targetIdx].start
	end := len(block)
	for _, sp := range spans {
		if sp.start > start && sp.start < end {
			end = sp.start
		}
	}
	return block[start:end], true
}

// sliceI18N keeps only the requested language block from assets/i18n.js
// (or an empty I18N object for "en"), preserving the header and tail
// (NOTICES, t(), setLocale(), etc.) byte-for-byte. If lang is unknown or
// parsing does not match the expected structure, the full source is returned.
func sliceI18N(src []byte, lang string) []byte {
	lang = strings.TrimSpace(lang)
	if !isI18NLang(lang) {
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

	sub, ok := extractLangBlock(src[bodyStart:bodyStart+bodyEnd], lang)
	if !ok {
		return src
	}

	var out bytes.Buffer
	out.Grow(bodyStart + len(sub) + (len(src) - tailStart) + 16)
	out.Write(src[:bodyStart])
	out.Write(sub)
	out.Write(src[tailStart:])
	return out.Bytes()
}

// sliceI18NMerge emits only the requested language's core dictionary as an
// owl.strings({ ... }); call so a page that loaded one language can load
// another at runtime without redeclaring const I18N.
func sliceI18NMerge(src []byte, lang string) []byte {
	lang = strings.TrimSpace(lang)
	if lang == "en" {
		return []byte("owl.strings({});\n")
	}
	if !isI18NLang(lang) {
		return nil
	}
	const headMark = "const I18N = {\n"
	headIdx := bytes.Index(src, []byte(headMark))
	if headIdx < 0 {
		return nil
	}
	bodyStart := headIdx + len(headMark)
	endMark := []byte("\n};\n\n// Every notice")
	bodyEnd := bytes.Index(src[bodyStart:], endMark)
	if bodyEnd < 0 {
		return nil
	}
	sub, ok := extractLangBlock(src[bodyStart:bodyStart+bodyEnd], lang)
	if !ok {
		return nil
	}
	var out bytes.Buffer
	out.Grow(len(sub) + 32)
	out.WriteString("owl.strings({\n")
	out.Write(sub)
	out.WriteString("\n});\n")
	return out.Bytes()
}

// slicePluginI18N keeps only the requested language block from a built-in
// plugin's assets/plugins/<id>/i18n.js (which wraps its translations in
// owl.strings({\n ... \n});).
func slicePluginI18N(src []byte, lang string) []byte {
	lang = strings.TrimSpace(lang)
	if !isI18NLang(lang) {
		return src
	}
	const headMark = "owl.strings({\n"
	headIdx := bytes.Index(src, []byte(headMark))
	if headIdx < 0 {
		return src
	}
	bodyStart := headIdx + len(headMark)
	endMark := []byte("\n});")
	bodyEnd := bytes.LastIndex(src[bodyStart:], endMark)
	if bodyEnd < 0 {
		return src
	}
	tailStart := bodyStart + bodyEnd + 1 // points at "});"

	if lang == "en" {
		return []byte("owl.strings({});\n")
	}
	sub, ok := extractLangBlock(src[bodyStart:bodyStart+bodyEnd], lang)
	if !ok {
		return src
	}
	var out bytes.Buffer
	out.Grow(bodyStart + len(sub) + (len(src) - tailStart) + 16)
	out.Write(src[:bodyStart])
	out.Write(sub)
	out.Write(src[tailStart:])
	return out.Bytes()
}

// i18nSliceFor returns the cached sliced bytes and hash for an i18n asset and
// language (and optional merge mode for /i18n.js).
func i18nSliceFor(name, lang string, merge bool) (i18nSlice, bool) {
	if !isI18NAsset(name) || !isI18NLang(lang) {
		return i18nSlice{}, false
	}
	key := name + "\x00" + lang
	if merge {
		key += "\x00merge"
	}

	i18nSlimCache.mu.Lock()
	defer i18nSlimCache.mu.Unlock()

	if staticFixed {
		if sl, ok := i18nSlimCache.byKey[key]; ok {
			return sl, true
		}
	}
	if i18nSlimCache.src == nil {
		i18nSlimCache.src = map[string][]byte{}
		i18nSlimCache.byKey = map[string]i18nSlice{}
	}
	src, ok := i18nSlimCache.src[name]
	if !ok || !staticFixed {
		b, err := fs.ReadFile(staticFS(), name)
		if err != nil {
			return i18nSlice{}, false
		}
		src = b
		if staticFixed {
			i18nSlimCache.src[name] = b
		}
	}

	var body []byte
	switch {
	case name == "i18n.js" && merge:
		body = sliceI18NMerge(src, lang)
		if body == nil {
			return i18nSlice{}, false
		}
	case name == "i18n.js":
		body = sliceI18N(src, lang)
	default:
		body = slicePluginI18N(src, lang)
	}
	sum := sha256.Sum256(body)
	sl := i18nSlice{
		body: body,
		sum:  sum,
		etag: `"` + hex.EncodeToString(sum[:8]) + `"`,
	}
	if staticFixed {
		i18nSlimCache.byKey[key] = sl
	}
	return sl, true
}

func serveI18N(rw http.ResponseWriter, r *http.Request) bool {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if !isI18NAsset(name) {
		return false
	}
	lang := strings.TrimSpace(r.URL.Query().Get("lang"))
	if !isI18NLang(lang) {
		return false
	}
	merge := name == "i18n.js" && r.URL.Query().Get("merge") == "1"
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		rw.Header().Set("Allow", "GET, HEAD")
		http.Error(rw, "method not allowed", http.StatusMethodNotAllowed)
		return true
	}

	sl, ok := i18nSliceFor(name, lang, merge)
	if !ok {
		return false
	}

	rw.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	cc := "no-cache"
	if v := r.URL.Query().Get("v"); v != "" && v == hex.EncodeToString(sl.sum[:6]) {
		cc = "max-age=31536000, immutable"
	}
	rw.Header().Set("Cache-Control", cc)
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
