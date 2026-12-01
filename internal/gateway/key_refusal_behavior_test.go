package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/istoo/owl/internal/access"
	"github.com/istoo/owl/internal/provider"
)

// TestKeyRefusesUnheldModelsOnEveryRoute is the behavior behind keyRefuses
// (#882, and the missing check P56 names): a gateway key held to some
// models must not reach a vendor with another model or a routing group it
// wasn't given, on any route that forwards a request and names its model in
// that request.
//
// Each such route is sent, through the real server stack (routes, the LAN
// guard and Handler) to a fake vendor: a model the key doesn't hold, a
// group it doesn't name, and then a model it does hold as the probe's own
// check — the last must reach the vendor, so a route whose request was
// built wrong is not read as a refusal. A route in keyRefusalProbes whose
// unheld model reaches the vendor fails.
func TestKeyRefusesUnheldModelsOnEveryRoute(t *testing.T) {
	fresh(t)
	v := &slotVendor{answer: `{"id":"x","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`}
	up := httptest.NewServer(v)
	t.Cleanup(up.Close)
	for _, p := range []provider.Provider{
		{
			ID: "plan", Name: "Plan", Key: "upstream-secret",
			Chat: up.URL + "/v1", Responses: up.URL + "/v1", Anthropic: up.URL,
			Gemini: up.URL + "/v1beta", Decide: up.URL,
			Models: []string{"m1", "m2", "v1", "v2", "gpt-image-1", "whisper-1", "tts-1"},
		},
		{
			ID: "jev", Name: "Jev", Key: "jev-key", Decide: up.URL,
			Models: []string{"dm1", "dm2"},
		},
		{
			ID: "office", Name: "Office", Preset: provider.RemoteOwlPreset, Key: "remote-key",
			Chat: up.URL + "/v1", Responses: up.URL + "/v1", Anthropic: up.URL,
			Models: []string{"rm1", "rm2"},
		},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := provider.SetModelKind("plan/v1", provider.KindVideo); err != nil {
		t.Fatal(err)
	}
	if err := provider.SetModelKind("plan/v2", provider.KindVideo); err != nil {
		t.Fatal(err)
	}
	// a group the key isn't given, whose members are models it doesn't hold
	if err := provider.SaveGroup(provider.Group{ID: "out", Name: "Out", Members: []string{"plan/m2"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	// and one of models it does hold: the group itself is still not the
	// key's (kautism), so only groupGiven refuses it
	if err := provider.SaveGroup(provider.Group{ID: "spare", Name: "Spare", Members: []string{"plan/m1"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	keys, secrets := newCaller(t, "Held")
	held := []string{"plan/m1", "plan/v1", "plan/gpt-image-1", "plan/whisper-1", "plan/tts-1", "jev/dm1", "office/rm1"}
	if _, err := access.Update("models-key", access.Change{Key: keys[0].ID, Models: held}); err != nil {
		t.Fatal(err)
	}
	s := New()
	mux := s.routes()
	gw := lanServer(t, s)

	probes, skipped := keyRefusalProbes(t)
	t.Logf("%d model routes probed, %d model routes skipped (see keyRefusalSkipped)", len(probes), len(skipped))
	registered := map[string]bool{}
	for _, p := range mux.patterns {
		registered[p] = true
	}
	for pattern := range probes {
		if !registered[pattern] {
			t.Errorf("keyRefusalProbes names %q, which routes() no longer registers", pattern)
		}
	}
	for pattern := range skipped {
		if !registered[pattern] {
			t.Errorf("keyRefusalSkipped names %q, which routes() no longer registers", pattern)
		}
	}
	for pattern, p := range probes {
		// the model it does hold reaches the vendor: the probe itself works
		v.forget()
		st := sendSlotProbe(t, gw, secrets[0], p.make(p.allowed))
		if v.count() == 0 {
			t.Errorf("route %q with %q, which the key holds, reached no vendor (answer %d): the probe can't test a refusal", pattern, p.allowed, st)
		}
		badRefs := []struct{ what, ref string }{
			{"a model the key doesn't hold", p.refused},
			{"a group it wasn't given", "group/out"},
		}
		if p.heldGroup {
			// a group whose every member is the key's, which it still
			// wasn't given: only groupGiven refuses this one
			badRefs = append(badRefs, struct{ what, ref string }{"a group of models it holds, not given", "group/spare"})
		}
		for _, bad := range badRefs {
			v.forget()
			st := sendSlotProbe(t, gw, secrets[0], p.make(bad.ref))
			if v.count() > 0 {
				t.Errorf("route %q sent %s (%s, answer %d) to the vendor: the key holds %v, not it", pattern, bad.what, bad.ref, st, held)
			}
		}
	}
}

// keyModelProbe is one route's request as its model changes: make builds
// the request for a model ref, allowed is a model the test's key holds,
// and refused one it doesn't.
type keyModelProbe struct {
	make    func(model string) slotProbe
	allowed string
	refused string
	// heldGroup says the route asks provider.FindGroup, so a group of
	// models the key does hold is judged as a group (groupGiven) and can
	// be sent too.
	heldGroup bool
}

// withHeldGroup marks a probe whose route also gets a group of models the
// key holds.
func withHeldGroup(p keyModelProbe) keyModelProbe {
	p.heldGroup = true
	return p
}

// keyRefusalProbes are the routes that forward a request to a vendor and
// take the model from that request: its body, a multipart field, a path, a
// query or the chat page's cookie.
func keyRefusalProbes(t *testing.T) (map[string]keyModelProbe, map[string]string) {
	t.Helper()
	jsonBody := func(v any) []byte { b, _ := json.Marshal(v); return b }
	chat := jsonBody(map[string]any{"model": "plan/m1", "messages": []map[string]any{{"role": "user", "content": "hi"}}})
	responses := jsonBody(map[string]any{"model": "plan/m1", "input": "hi"})
	anthropic := jsonBody(map[string]any{"model": "plan/m1", "max_tokens": 1, "messages": []map[string]any{{"role": "user", "content": "hi"}}})
	retrieve := jsonBody(map[string]any{"model": "plan/m1", "input": "hi"})
	rerank := jsonBody(map[string]any{"model": "plan/m1", "query": "q", "documents": []string{"d"}})
	systemone := jsonBody(map[string]any{"model": "jev/dm1", "input": "hi"})
	decisions := jsonBody(map[string]any{"model": "office/rm1", "input": "hi", "questions": []map[string]any{{"text": "?"}}})
	speech := jsonBody(map[string]any{"model": "plan/tts-1", "input": "hi", "voice": "alloy"})
	draw := jsonBody(map[string]any{"model": "plan/gpt-image-1", "prompt": "a dot"})
	video := jsonBody(map[string]any{"model": "plan/v1", "prompt": "a dot"})
	ollamaChat := jsonBody(map[string]any{"model": "plan/m1", "stream": false, "messages": []map[string]any{{"role": "user", "content": "hi"}}})
	ollamaGenerate := jsonBody(map[string]any{"model": "plan/m1", "stream": false, "prompt": "hi"})
	gemini := jsonBody(map[string]any{"contents": []map[string]any{{"parts": []map[string]any{{"text": "hi"}}}}})
	codex := jsonBody(map[string]any{"model": "plan/m1", "input": "hi"})
	png := slotPNG(t)

	postWith := func(path string, base []byte, allowed, refused string) keyModelProbe {
		return keyModelProbe{
			make: func(model string) slotProbe {
				return slotProbe{method: "POST", path: path, body: withModel(base, model), ctype: "application/json"}
			},
			allowed: allowed, refused: refused,
		}
	}
	post := func(path string, base []byte) keyModelProbe { return postWith(path, base, "plan/m1", "plan/m2") }
	audio := func(path string) keyModelProbe {
		return keyModelProbe{
			make: func(model string) slotProbe {
				body, ctype := slotMultipart(t, map[string]string{"model": model}, "file", "a.wav", []byte("not really audio"))
				return slotProbe{method: "POST", path: path, body: body, ctype: ctype}
			},
			allowed: "plan/whisper-1", refused: "plan/m2",
		}
	}
	upgrade := http.Header{
		"Upgrade":               {"websocket"},
		"Connection":            {"Upgrade"},
		"Sec-WebSocket-Version": {"13"},
		"Sec-WebSocket-Key":     {"dGhlIHNhbXBsZSBub25jZQ=="},
	}
	return map[string]keyModelProbe{
		"POST /v1/chat/completions":      withHeldGroup(post("/v1/chat/completions", chat)),
		"POST /chat/completions":         withHeldGroup(post("/chat/completions", chat)),
		"POST /v1/responses":             withHeldGroup(post("/v1/responses", responses)),
		"POST /responses":                withHeldGroup(post("/responses", responses)),
		"POST /v1/messages":              withHeldGroup(post("/v1/messages", anthropic)),
		"POST /messages":                 withHeldGroup(post("/messages", anthropic)),
		"POST /v1/messages/count_tokens": withHeldGroup(post("/v1/messages/count_tokens", anthropic)),
		"POST /v1/systemone":             {make: post("/v1/systemone", systemone).make, allowed: "jev/dm1", refused: "jev/dm2"},
		"POST /v1/decisions":             {make: post("/v1/decisions", decisions).make, allowed: "office/rm1", refused: "office/rm2"},
		"POST /decisions":                {make: post("/decisions", decisions).make, allowed: "office/rm1", refused: "office/rm2"},
		"POST /v1/embeddings":            post("/v1/embeddings", retrieve),
		"POST /embeddings":               post("/embeddings", retrieve),
		"POST /v1/rerank":                post("/v1/rerank", rerank),
		"POST /rerank":                   post("/rerank", rerank),
		"POST /v1/audio/speech":          {make: post("/v1/audio/speech", speech).make, allowed: "plan/tts-1", refused: "plan/m2"},
		"POST /audio/speech":             {make: post("/audio/speech", speech).make, allowed: "plan/tts-1", refused: "plan/m2"},
		"POST /v1/videos":                postWith("/v1/videos", video, "plan/v1", "plan/v2"),
		"POST /videos":                   postWith("/videos", video, "plan/v1", "plan/v2"),
		"POST /api/chat":                 post("/api/chat", ollamaChat),
		"POST /api/generate":             post("/api/generate", ollamaGenerate),
		"POST /v1/audio/transcriptions":  audio("/v1/audio/transcriptions"),
		"POST /audio/transcriptions":     audio("/audio/transcriptions"),
		"POST /v1/audio/translations":    audio("/v1/audio/translations"),
		"POST /audio/translations":       audio("/audio/translations"),
		"POST /v1/images/generations": {
			make: func(model string) slotProbe {
				return slotProbe{method: "POST", path: "/v1/images/generations", body: withModel(draw, model), ctype: "application/json"}
			},
			allowed: "plan/gpt-image-1", refused: "plan/m2",
		},
		"POST /images/generations": {
			make: func(model string) slotProbe {
				return slotProbe{method: "POST", path: "/images/generations", body: withModel(draw, model), ctype: "application/json"}
			},
			allowed: "plan/gpt-image-1", refused: "plan/m2",
		},
		"POST /v1/images/edits": {
			make: func(model string) slotProbe {
				body, ctype := slotMultipart(t, map[string]string{"model": model, "prompt": "a dot"}, "image", "a.png", png)
				return slotProbe{method: "POST", path: "/v1/images/edits", body: body, ctype: ctype}
			},
			allowed: "plan/gpt-image-1", refused: "plan/m2",
		},
		"POST /images/edits": {
			make: func(model string) slotProbe {
				body, ctype := slotMultipart(t, map[string]string{"model": model, "prompt": "a dot"}, "image", "a.png", png)
				return slotProbe{method: "POST", path: "/images/edits", body: body, ctype: ctype}
			},
			allowed: "plan/gpt-image-1", refused: "plan/m2",
		},
		"GET /v1/realtime": {
			make: func(model string) slotProbe {
				return slotProbe{method: "GET", path: "/v1/realtime?model=" + url.QueryEscape(model), header: upgrade}
			},
			allowed: "plan/m1", refused: "plan/m2",
		},
		"GET /realtime": {
			make: func(model string) slotProbe {
				return slotProbe{method: "GET", path: "/realtime?model=" + url.QueryEscape(model), header: upgrade}
			},
			allowed: "plan/m1", refused: "plan/m2",
		},
		"POST /v1beta/models/{call...}": {
			make: func(model string) slotProbe {
				return slotProbe{method: "POST", path: "/v1beta/models/" + model + ":generateContent", body: gemini, ctype: "application/json"}
			},
			allowed: "plan/m1", refused: "plan/m2",
		},
		"/backend-api/codex/": {
			make: func(model string) slotProbe {
				return slotProbe{method: "POST", path: "/backend-api/codex/responses", body: withModel(codex, model), ctype: "application/json"}
			},
			allowed: "plan/m1", refused: "plan/m2",
		},
	}, keyRefusalSkipped()
}

// keyRefusalSkipped are the routes that forward a request to a vendor but
// take no model from that request, or whose model can't be sent here, each
// with why. An entry that is no longer a route fails the test.
func keyRefusalSkipped() map[string]string {
	const native = "owl forwards a provider's own API as it came, reading no model, so no key model check applies"
	return map[string]string{
		"GET /v1/owl/native/{provider}/{path...}":    native,
		"POST /v1/owl/native/{provider}/{path...}":   native,
		"PUT /v1/owl/native/{provider}/{path...}":    native,
		"PATCH /v1/owl/native/{provider}/{path...}":  native,
		"DELETE /v1/owl/native/{provider}/{path...}": native,
		"POST /v1/alpha/search":                      "owl's own web search would leave this machine with a searcher set, and the ChatGPT branch needs a real Codex sign-in; the search model is picked by owl's chooser, not refused here",
		"POST /alpha/search":                         "owl's own web search would leave this machine with a searcher set, and the ChatGPT branch needs a real Codex sign-in; the search model is picked by owl's chooser, not refused here",
		"GET /v1/responses":                          "a WebSocket whose turns each name their own model; the POST /v1/responses route carries the model check",
		"GET /responses":                             "a WebSocket whose turns each name their own model; the POST /responses route carries the model check",
		"POST /deepseek-chat/anthropic/v1/messages":  "the page reads its model from the cookie only when the key's own catalog shows it, and otherwise falls back to one it does (chatModel), so the vendor is reached on a model the key holds, never on the named one",
		"POST /deepseek-chat/v1/tools/asr":           "the chat page picks the speech-to-text model itself; the request names none",
		"POST /deepseek-chat/v1/tools/tts":           "the chat page picks the text-to-speech model itself; the request names none",
		"GET /v1/videos/{id}":                        "the model isn't in the request: it is the one the vendor said made the video (videoModelHeld)",
		"GET /v1/videos/{id}/content":                "the model isn't in the request: it is the one the vendor said made the video (videoModelHeld)",
		"GET /videos/{id}":                           "the model isn't in the request: it is the one the vendor said made the video (videoModelHeld)",
		"GET /videos/{id}/content":                   "the model isn't in the request: it is the one the vendor said made the video (videoModelHeld)",
	}
}
