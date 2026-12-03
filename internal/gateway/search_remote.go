package gateway

import (
	"context"
	"net/http"
	"strings"

	"github.com/istoo/owl/internal/provider"
	wsearch "github.com/istoo/owl/internal/search"
)

// A Remote owl searches the web for the models it serves as it would
// for its own agents: by the model's provider, when that searches by
// itself, else with its own searcher. Its list says which of the two for
// each model (web_search: "native" or "owl"), and a web search offered
// to one of them goes to it as it was offered rather than being run here
// with this owl's searcher (Player on Discord: remoteOwl/glm-5.3's
// searches went to another model). Only a model it searches by itself,
// natively, is one this owl may search with for its other models: a
// search owl runs for another model is marked (SearchingHeader), and
// the other owl runs no searcher of its own for it, so two owls
// that each name the other never ask each other in turn.

// SearchingHeader marks a request a owl made to search for another
// model, to a remote owl, which then searches only by the model itself.
const SearchingHeader = "X-Magpie-Searching"

// webSearchOf is what this owl's list tells another owl of how it
// searches for e (remoteSearch): owl is whether it has a searcher.
func webSearchOf(e provider.Entry, owl bool) string {
	p := *e.Provider
	if e.Group == "" {
		if p.IsRemoteOwl() && wsearch.RemoteSearch(p, e.Model) == wsearch.SearchNative || codeAssistSearches(p, provider.CodeAssist, e.Model) {
			return wsearch.SearchNative
		}
		for _, proto := range p.Speaks() {
			if wsearch.SearchesItself(p, proto) || wsearch.ModelSearches(p, proto, e.Model) {
				return wsearch.SearchNative
			}
		}
	}
	if owl || searchesOwn(p) {
		return wsearch.SearchOwl
	}
	return ""
}

// markSearching marks a request to a remote owl made for a search.
func markSearching(ctx context.Context, req *http.Request) {
	if searching(ctx) {
		req.Header.Set(SearchingHeader, "1")
	}
}

// searchingFrom is whether a request is a search another owl made.
func searchingFrom(r *http.Request) bool {
	return strings.HasPrefix(r.Header.Get("User-Agent"), "owl/") && r.Header.Get(SearchingHeader) != ""
}
