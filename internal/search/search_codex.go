package search

import "github.com/istoo/owl/internal/provider"

// codexSearchModel is the "model" a ChatGPT account searches with when it
// searches by the backend's search: "<provider>/@search" in Settings'
// Searcher. No model id starts with "@".
const CodexSearchModel = "@search"

// codexSearches is whether p searches by the ChatGPT backend's search: a
// ChatGPT account (Codex's sign-in).
func CodexSearches(p provider.Provider) bool {
	return p.Account != nil && p.Account.Agent == "codex"
}
