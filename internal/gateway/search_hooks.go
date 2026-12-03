package gateway

import (
	"time"

	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/search"
)

// The web search's pick asks whether a model is out of its allowance, and
// that answer is the gateway's routing state (spentModel). internal/search
// must not import the gateway (ADR 0003), so it calls the hook, and the
// gateway registers it here beside the function it supplies. A process
// that links the gateway has it before any search does.
func init() { search.Spent = spentModelOf }

// spentModelOf is spentModel's second answer, for search.Spent.
func spentModelOf(p provider.Provider, model string, from provider.Protocol, now time.Time) bool {
	_, spent := spentModel(p, model, from, now)
	return spent
}
