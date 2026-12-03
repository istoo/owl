package search

import (
	"slices"

	"github.com/istoo/owl/internal/catalog"
	"github.com/istoo/owl/internal/media"
	"github.com/istoo/owl/internal/provider"
)

// Web search as a Remote owl's list says it.
const (
	SearchNative = "native"
	SearchOwl    = "owl"
)

// remoteSearch is how a Remote owl says it searches the web for model,
// "" for another provider or a model it doesn't.
func RemoteSearch(p provider.Provider, model string) string {
	if !p.IsRemoteOwl() {
		return ""
	}
	if i := slices.IndexFunc(p.Available(), func(m catalog.Model) bool { return m.ID == model }); i >= 0 {
		return p.Available()[i].WebSearch
	}
	return ""
}

// remoteSearchesAny is whether a Remote owl searches natively for any
// of its models, which makes it one this owl may search with.
func RemoteSearchesAny(p provider.Provider) bool {
	return p.IsRemoteOwl() && slices.ContainsFunc(p.Available(), func(m catalog.Model) bool { return m.WebSearch == SearchNative })
}

// searchableModel is a model of p that owl may search with: a Gemini
// on a Google sign-in, one a Remote owl searches natively for, one of
// searchModels or a plugin marks that searches by itself (partSearcher),
// any other
// provider's.
func SearchableModel(p provider.Provider, model string) bool {
	switch {
	case media.GoogleAccount(p), GeminiKeySearches(p):
		return SearchModel(model)
	case p.IsRemoteOwl():
		return RemoteSearch(p, model) == SearchNative
	case PartSearcher(p):
		return SearchesAlone(p, model)
	}
	return true
}
