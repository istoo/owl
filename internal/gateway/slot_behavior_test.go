package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/istoo/owl/internal/provider"
)

// TestKeySlotRoutesReachVendor is the behavior behind TestKeySlotEveryRoute:
// that test holds each route to having declared a slot; this one holds the
// declaration to what the route does. Each non-exempt route is sent a
// smallest request a MaxConcurrency key would send, through the real
// server stack (Handler, its guards and middleware) to a fake vendor, and
// the vendor says whether the route reached it. A route that reaches a
// vendor and says noKeySlot is a cap a key can walk around (#6688's class:
// one model route declared noKeySlot let a MaxConcurrency key run past its
// limit); one that declares a slot but reaches no vendor is a cap nothing
// spends.
//
// The requests are built from the registration alone, so a declaration
// changed to the wrong one is caught: the request doesn't read the slot
// declaration to decide what to send. GET, HEAD, OPTIONS and count_tokens
// are let through before the declaration is read (slotExempt) and are not
// sent: no cap ever holds them. The realtime GET is sent, as its upgrade is
// held.
func TestKeySlotRoutesReachVendor(t *testing.T) {
	fresh(t)
	v := &slotVendor{answer: `{"id":"x","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`}
	up := httptest.NewServer(v)
	t.Cleanup(up.Close)
	for _, p := range []provider.Provider{
		{
			ID: "plan", Name: "Plan", Key: "upstream-secret",
			Chat: up.URL + "/v1", Responses: up.URL + "/v1", Anthropic: up.URL,
			Gemini: up.URL + "/v1beta", Decide: up.URL,
			Models: []string{"m1", "v1", "gpt-image-1", "whisper-1", "tts-1"},
		},
		// a decision API's provider: System One asks one model, any id.
		{
			ID: "jev", Name: "Jev", Key: "jev-key", Decide: up.URL,
			Models: []string{"dm1"},
		},
		// another owl: OpenAI's Decisions API is answered through one, so
		// the decisions route reaches a vendor with no real OpenAI key.
		{
			ID: "office", Name: "Office", Preset: provider.RemoteOwlPreset, Key: "remote-key",
			Chat: up.URL + "/v1", Responses: up.URL + "/v1", Anthropic: up.URL,
			Models: []string{"rm1"},
		},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	// a model the user said makes videos: the video route asks it there
	if err := provider.SetModelKind("plan/v1", provider.KindVideo); err != nil {
		t.Fatal(err)
	}
	keys, secrets := newCaller(t, "Team")
	keyCap(t, keys[0].ID, 1)
	s := New()
	mux := s.routes()
	gw := lanServer(t, s)

	probes := slotProbes(t)
	skipped := slotVendorSkipped()
	probed, reachedN, slotExempted := 0, 0, 0
	for _, p := range mux.patterns {
		if _, ok := skipped[p]; ok {
			continue
		}
		probe, explicit := probes[p]
		if !explicit {
			probe = genericSlotProbe(p)
		}
		decl := mux.access[p].slot
		exempt := slotExempt(mux, probe.request(t))
		if exempt && !explicit {
			// no cap holds it (a GET, HEAD or OPTIONS): nothing to send,
			// and no declaration this route's request can test
			slotExempted++
			continue
		}
		v.forget()
		st := sendSlotProbe(t, gw, secrets[0], probe)
		reached := v.count() > 0
		probed++
		if reached {
			reachedN++
		}
		switch {
		case reached && !exempt && decl == keySlotNone:
			t.Errorf("route %q reached the vendor (%s %s, answer %d) but declares noKeySlot: declare eagerKeySlot or lazyKeySlot so a key's MaxConcurrency holds it", p, probe.method, probe.path, st)
		case reached && exempt && decl != keySlotNone:
			t.Errorf("route %q declares a key slot but slotExempt lets it through before the slot is read", p)
		case !reached && (decl == keySlotEager || decl == keySlotLazy):
			t.Errorf("route %q declares a key slot but its %s %s reached no vendor (answer %d): the slot guards nothing; fix the probe or say in slotVendorSkipped why it can't be sent", p, probe.method, probe.path, st)
		}
	}
	t.Logf("%d routes: %d probed, %d reached a vendor, %d skipped by slotExempt, %d not sent (slotVendorSkipped)", len(mux.patterns), probed, reachedN, slotExempted, len(skipped))
	// a whitelist entry that is no longer a route is stale and would hide
	// a new route behind an old reason
	have := map[string]bool{}
	for _, p := range mux.patterns {
		have[p] = true
	}
	for p := range skipped {
		if !have[p] {
			t.Errorf("slotVendorSkipped names %q, which routes() no longer registers", p)
		}
	}
}

// slotVendor is the fake vendor every provider points at: it remembers
// what reached it and answers enough of a reply that a handler finishes.
type slotVendor struct {
	mu     sync.Mutex
	got    []string
	answer string
}

func (v *slotVendor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	v.got = append(v.got, r.Method+" "+r.URL.Path)
	v.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, v.answer)
}

func (v *slotVendor) forget() {
	v.mu.Lock()
	v.got = nil
	v.mu.Unlock()
}

func (v *slotVendor) count() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.got)
}

// slotProbe is one route's smallest request: the method and path as the
// caller writes them, its body, and any header the vendor's API needs.
type slotProbe struct {
	method string
	path   string
	body   []byte
	ctype  string
	header http.Header
	cookie *http.Cookie
}

func (p slotProbe) request(t *testing.T) *http.Request {
	var body io.Reader
	if p.body != nil {
		body = bytes.NewReader(p.body)
	}
	r, err := http.NewRequest(p.method, "http://owl.test"+p.path, body)
	if err != nil {
		t.Fatalf("probe %s %s: %v", p.method, p.path, err)
	}
	if p.ctype != "" {
		r.Header.Set("Content-Type", p.ctype)
	}
	for k, vs := range p.header {
		for _, v := range vs {
			r.Header.Add(k, v)
		}
	}
	if p.cookie != nil {
		r.AddCookie(p.cookie)
	}
	// the request is built as a server would route it, for slotExempt
	return r
}

// sendSlotProbe sends it through the LAN guard and the real Handler, and
// reads the answer to its end so the handler's slot is given back.
func sendSlotProbe(t *testing.T, gw *httptest.Server, secret string, probe slotProbe) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var body io.Reader
	if probe.body != nil {
		body = bytes.NewReader(probe.body)
	}
	r, err := http.NewRequestWithContext(ctx, probe.method, gw.URL+probe.path, body)
	if err != nil {
		t.Fatalf("probe %s %s: %v", probe.method, probe.path, err)
	}
	r.Header.Set("Authorization", "Bearer "+secret)
	if probe.ctype != "" {
		r.Header.Set("Content-Type", probe.ctype)
	}
	for k, vs := range probe.header {
		for _, v := range vs {
			r.Header.Add(k, v)
		}
	}
	if probe.cookie != nil {
		r.AddCookie(probe.cookie)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatalf("probe %s %s: %v", probe.method, probe.path, err)
	}
	defer res.Body.Close()
	io.Copy(io.Discard, res.Body)
	return res.StatusCode
}

// slotProbes are the routes whose request is more than a JSON object: a
// vendor's own shape, a form, a WebSocket upgrade, or a model named for
// the API rather than the first one.
func slotProbes(t *testing.T) map[string]slotProbe {
	t.Helper()
	jsonBody := func(v any) ([]byte, string) {
		b, _ := json.Marshal(v)
		return b, "application/json"
	}
	chat, _ := jsonBody(map[string]any{"model": "plan/m1", "messages": []map[string]any{{"role": "user", "content": "hi"}}})
	responses, _ := jsonBody(map[string]any{"model": "plan/m1", "input": "hi"})
	anthropic, _ := jsonBody(map[string]any{"model": "plan/m1", "max_tokens": 1, "messages": []map[string]any{{"role": "user", "content": "hi"}}})
	embed, _ := jsonBody(map[string]any{"model": "plan/m1", "input": "hi"})
	rerank, _ := jsonBody(map[string]any{"model": "plan/m1", "query": "q", "documents": []string{"d"}})
	systemone, _ := jsonBody(map[string]any{"model": "jev/dm1", "input": "hi"})
	decisions, _ := jsonBody(map[string]any{"model": "office/rm1", "input": "hi", "questions": []map[string]any{{"text": "?"}}})
	speech, _ := jsonBody(map[string]any{"model": "plan/tts-1", "input": "hi", "voice": "alloy"})
	draw, _ := jsonBody(map[string]any{"model": "plan/gpt-image-1", "prompt": "a dot"})
	video, _ := jsonBody(map[string]any{"model": "plan/v1", "prompt": "a dot"})
	ollamaChat, _ := jsonBody(map[string]any{"model": "plan/m1", "stream": false, "messages": []map[string]any{{"role": "user", "content": "hi"}}})
	ollamaGenerate, _ := jsonBody(map[string]any{"model": "plan/m1", "stream": false, "prompt": "hi"})
	gemini, _ := jsonBody(map[string]any{"contents": []map[string]any{{"parts": []map[string]any{{"text": "hi"}}}}})
	codex, _ := jsonBody(map[string]any{"model": "plan/m1", "input": "hi"})
	chatPage, _ := jsonBody(map[string]any{"model": "plan/m1", "stream": false, "messages": []map[string]any{{"role": "user", "content": "hi"}}})
	ttsPage, _ := jsonBody(map[string]any{"text": "hi", "voice_id": "stella"})

	audioForm := func(model string) slotProbe {
		body, ctype := slotMultipart(t, map[string]string{"model": model}, "file", "a.wav", []byte("not really audio"))
		return slotProbe{method: "POST", body: body, ctype: ctype}
	}
	transcribe := audioForm("plan/whisper-1")
	transcribe.path = "/v1/audio/transcriptions"
	transcribeShort := transcribe
	transcribeShort.path = "/audio/transcriptions"
	translate := audioForm("plan/whisper-1")
	translate.path = "/v1/audio/translations"
	translateShort := translate
	translateShort.path = "/audio/translations"

	png := slotPNG(t)
	editBody, editType := slotMultipart(t, map[string]string{"model": "plan/gpt-image-1", "prompt": "a dot"}, "image", "a.png", png)
	edit := slotProbe{method: "POST", path: "/v1/images/edits", body: editBody, ctype: editType}
	editShort := edit
	editShort.path = "/images/edits"
	pageASR, pageASRType := slotMultipart(t, nil, "file", "a.wav", []byte("not really audio"))

	upgrade := http.Header{
		"Upgrade":               {"websocket"},
		"Connection":            {"Upgrade"},
		"Sec-WebSocket-Version": {"13"},
		"Sec-WebSocket-Key":     {"dGhlIHNhbXBsZSBub25jZQ=="},
	}
	cookie := &http.Cookie{Name: chatModelCookie, Value: "plan%2Fm1"}

	native := func(method string) slotProbe {
		return slotProbe{method: method, path: "/v1/owl/native/plan/anything", body: []byte(`{}`), ctype: "application/json"}
	}
	return map[string]slotProbe{
		"POST /v1/chat/completions":                  {method: "POST", path: "/v1/chat/completions", body: chat, ctype: "application/json"},
		"POST /chat/completions":                     {method: "POST", path: "/chat/completions", body: chat, ctype: "application/json"},
		"POST /v1/responses":                         {method: "POST", path: "/v1/responses", body: responses, ctype: "application/json"},
		"POST /responses":                            {method: "POST", path: "/responses", body: responses, ctype: "application/json"},
		"POST /v1/messages":                          {method: "POST", path: "/v1/messages", body: anthropic, ctype: "application/json"},
		"POST /messages":                             {method: "POST", path: "/messages", body: anthropic, ctype: "application/json"},
		"POST /v1/systemone":                         {method: "POST", path: "/v1/systemone", body: systemone, ctype: "application/json"},
		"POST /v1/embeddings":                        {method: "POST", path: "/v1/embeddings", body: embed, ctype: "application/json"},
		"POST /embeddings":                           {method: "POST", path: "/embeddings", body: embed, ctype: "application/json"},
		"POST /v1/rerank":                            {method: "POST", path: "/v1/rerank", body: rerank, ctype: "application/json"},
		"POST /rerank":                               {method: "POST", path: "/rerank", body: rerank, ctype: "application/json"},
		"POST /v1/decisions":                         {method: "POST", path: "/v1/decisions", body: decisions, ctype: "application/json"},
		"POST /decisions":                            {method: "POST", path: "/decisions", body: decisions, ctype: "application/json"},
		"POST /v1/images/generations":                {method: "POST", path: "/v1/images/generations", body: draw, ctype: "application/json"},
		"POST /images/generations":                   {method: "POST", path: "/images/generations", body: draw, ctype: "application/json"},
		"POST /v1/images/edits":                      edit,
		"POST /images/edits":                         editShort,
		"POST /v1/audio/transcriptions":              transcribe,
		"POST /audio/transcriptions":                 transcribeShort,
		"POST /v1/audio/translations":                translate,
		"POST /audio/translations":                   translateShort,
		"POST /v1/audio/speech":                      {method: "POST", path: "/v1/audio/speech", body: speech, ctype: "application/json"},
		"POST /audio/speech":                         {method: "POST", path: "/audio/speech", body: speech, ctype: "application/json"},
		"POST /v1/videos":                            {method: "POST", path: "/v1/videos", body: video, ctype: "application/json"},
		"POST /videos":                               {method: "POST", path: "/videos", body: video, ctype: "application/json"},
		"POST /api/chat":                             {method: "POST", path: "/api/chat", body: ollamaChat, ctype: "application/json"},
		"POST /api/generate":                         {method: "POST", path: "/api/generate", body: ollamaGenerate, ctype: "application/json"},
		"POST /v1beta/models/{call...}":              {method: "POST", path: "/v1beta/models/plan/m1:generateContent", body: gemini, ctype: "application/json"},
		"/backend-api/codex/":                        {method: "POST", path: "/backend-api/codex/responses", body: codex, ctype: "application/json"},
		"GET /v1/realtime":                           {method: "GET", path: "/v1/realtime?model=plan/m1", header: upgrade},
		"GET /realtime":                              {method: "GET", path: "/realtime?model=plan/m1", header: upgrade},
		"POST /v1/messages/count_tokens":             {method: "POST", path: "/v1/messages/count_tokens", body: anthropic, ctype: "application/json"},
		"POST /deepseek-chat/anthropic/v1/messages":  {method: "POST", path: "/deepseek-chat/anthropic/v1/messages", body: chatPage, ctype: "application/json", cookie: cookie},
		"POST /deepseek-chat/v1/tools/asr":           {method: "POST", path: "/deepseek-chat/v1/tools/asr", body: pageASR, ctype: pageASRType},
		"POST /deepseek-chat/v1/tools/tts":           {method: "POST", path: "/deepseek-chat/v1/tools/tts", body: ttsPage, ctype: "application/json"},
		"POST /v1/owl/native/{provider}/{path...}":   native("POST"),
		"PUT /v1/owl/native/{provider}/{path...}":    native("PUT"),
		"PATCH /v1/owl/native/{provider}/{path...}":  native("PATCH"),
		"DELETE /v1/owl/native/{provider}/{path...}": native("DELETE"),
	}
}

// slotVendorSkipped are the routes this test can't send: each asks a
// vendor outside a model request, starts something, or leaves this
// computer in a way the test would have to undo. Each reason says why the
// declaration it carries isn't checked here.
func slotVendorSkipped() map[string]string {
	const mcp = "an MCP/plugin route: it starts a plugin host or reaches a third-party MCP server, not a model's vendor"
	return map[string]string{
		"POST /v1/owl/quotas/refresh":     "a management action: it asks each account's vendor what is left, not a model request a key's MaxConcurrency counts",
		"POST /v1/owl/quotas/codex-reset": "a management action: it asks Codex to spend a reset, not a model request",
		"POST /v1/owl/update":             "a management action: it asks another owl to update itself",
		"POST /v1/owl/restart":            "it restarts the process the test runs in",
		"/v1/owl/admin/":                  "the management API: it changes providers, settings and keys",
		"POST /v1/owl/keys/oidc":          "it exchanges an OIDC token at the issuer the user configured, which a test has none of",
		"/mcp/{name}":                     mcp,
		"/mcp/run/{name}":                 mcp,
		"/mcp/owl/web-search":             mcp,
		"/mcp/owl/vision":                 mcp,
		"/mcp/owl/memory":                 mcp,
		"/mcp/owl/sessions":               mcp,
		"/mcp/owl/image":                  mcp,
		"/mcp/owl/browser":                mcp,
		"/mcp/owl/image/files/{name}":     mcp,
		"/mcp/owl/tools":                  mcp,
		"/mcp/owl/tools/{plugin}":         mcp,
		"/mcp/owl/hub/{agent}":            mcp,
		"/mcp/owl/hub":                    mcp,
		"POST /_owl/claude-mcp/{token}":   "a subscription's MCP call: it goes through the plugin host to a vendor, not a model route",
		"POST /v1/alpha/search":           "owl's own web search: with no searcher set up the test reaches nothing, and a real one leaves this computer",
		"POST /alpha/search":              "owl's own web search: with no searcher set up the test reaches nothing, and a real one leaves this computer",
	}
}

// genericSlotProbe builds the smallest request a pattern takes when it
// isn't one of slotProbes: the pattern's method and path, wildcards filled
// with a provider and ids, and a JSON object. A method slotExempt lets
// through is built too, and the caller decides from the request itself.
func genericSlotProbe(pattern string) slotProbe {
	method, path := "POST", pattern
	if m, p, ok := strings.Cut(pattern, " "); ok {
		method, path = m, p
	}
	probe := slotProbe{method: method, path: slotPath(path)}
	if method != "GET" && method != "HEAD" {
		probe.body, probe.ctype = []byte(`{}`), "application/json"
	}
	return probe
}

// slotPath fills a ServeMux pattern's wildcards with values a route reads
// (a provider id, the method a Gemini call names), as requestsFor does.
func slotPath(pattern string) string {
	switch {
	case pattern == "/":
		return "/"
	case strings.HasSuffix(pattern, "{$}"):
		return strings.TrimSuffix(pattern, "{$}")
	case strings.HasSuffix(pattern, "/"):
		pattern += "x"
	}
	var b strings.Builder
	for i := 0; i < len(pattern); {
		j := strings.IndexByte(pattern[i:], '{')
		if j < 0 {
			b.WriteString(pattern[i:])
			break
		}
		b.WriteString(pattern[i : i+j])
		end := strings.IndexByte(pattern[i+j:], '}')
		if end < 0 {
			b.WriteString(pattern[i+j:])
			break
		}
		name := pattern[i+j+1 : i+j+end]
		switch {
		case name == "provider":
			b.WriteString("plan")
		case strings.HasPrefix(name, "call"):
			b.WriteString("plan/m1:generateContent")
		case strings.HasPrefix(name, "path"):
			b.WriteString("anything")
		default:
			b.WriteString("x")
		}
		i += j + end + 1
	}
	return b.String()
}

// slotMultipart is a form with fields, and a file named by field.
func slotMultipart(t *testing.T, fields map[string]string, field, name string, data []byte) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if field != "" {
		fw, err := mw.CreateFormFile(field, name)
		if err != nil {
			t.Fatal(err)
		}
		fw.Write(data)
	}
	mw.Close()
	return buf.Bytes(), mw.FormDataContentType()
}

// slotPNG is a 1x1 PNG, for the routes that read an image.
func slotPNG(t *testing.T) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	return b
}
