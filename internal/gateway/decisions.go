package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/istoo/owl/internal/media"
	"github.com/istoo/owl/internal/provider"
)

// decide serves POST /v1/decisions, OpenAI's Decisions API: a model, an
// input shared by every question (text, images, a conversation's items)
// and up to 400 questions, each answered with a probability, a choice or
// a score. Like embeddings it is no chat, so it is not translated: the
// body goes as the agent sent it to a provider that can serve the API
// (canDecide), at its OpenAI-style base + /decisions (Azure's
// /openai/v1/decisions), and the answer comes back as it said it. The
// API isn't streamed, and bills input tokens only. A model that answers
// System One instead is asked there, translated (decideBySystemOne).
func (s *Server) decide(w http.ResponseWriter, r *http.Request) {
	body, admitted := s.requestBody(w, r, provider.Chat)
	if !admitted {
		return
	}
	start := time.Now()
	var req map[string]json.RawMessage
	if json.Unmarshal(body, &req) != nil || req == nil {
		writeError(w, provider.Chat, 400, "the body isn't a JSON object")
		return
	}
	var asked string
	json.Unmarshal(req["model"], &asked)
	if asked == "" {
		writeError(w, provider.Chat, 400, "name the model: \"model\" is a owl model id, as /v1/models lists them (OpenAI's Decisions API takes gpt-6-luna)")
		return
	}
	// a decision model that answers System One, not this API (Bailian's
	// decision-model-preview, Ark's, a Jev, a Clef, a plugin's, or a
	// group of them): asked there, the request and its answer
	// translated (decisions_systemone.go). One that serves this API
	// itself (another owl) is asked here, as it was.
	if ts, ok := systemOneTargets(asked); ok && !slices.ContainsFunc(ts, func(t systemOneTarget) bool { return media.CanDecide(t.p) }) {
		s.decideBySystemOne(w, r, req, asked, ts)
		return
	}
	s.serveRetrieval(w, r, "/decisions", "decisions", start, asked, &decisionRequest{jsonRetrieval{req: req}})
}

// decisionRequest is a Decisions API body: a JSON object, sent only to
// a provider that can serve the API, and counted by its own usage.
type decisionRequest struct{ jsonRetrieval }

// refuses is why p can't be sent the request, "" when it can.
func (d *decisionRequest) refuses(p provider.Provider) string {
	if media.CanDecide(p) {
		return ""
	}
	return fmt.Sprintf("%s can't serve OpenAI's Decisions API (/v1/decisions): only an OpenAI API key, Azure OpenAI and another owl serve it", p.Name)
}

// counted is what the answer's usage says: input_tokens has the cached
// and cache-written tokens in it (input_tokens_details), told apart so
// each is priced at its rate; no output is billed.
func (d *decisionRequest) counted(b []byte) Usage {
	var a struct {
		Usage struct {
			Input   int `json:"input_tokens"`
			Details struct {
				Cached int `json:"cached_tokens"`
				Write  int `json:"cache_write_tokens"`
			} `json:"input_tokens_details"`
		} `json:"usage"`
	}
	if json.Unmarshal(b, &a) != nil {
		return Usage{}
	}
	u := a.Usage
	read, write := max(u.Details.Cached, 0), max(u.Details.Write, 0)
	return Usage{Input: max(u.Input-read-write, 0), CacheRead: read, CacheWrite: write}
}
