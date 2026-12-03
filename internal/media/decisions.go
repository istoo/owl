package media

import (
	"slices"

	"github.com/istoo/owl/internal/provider"
)

// kindDecision is the kind of model OpenAI's Decisions API is asked of
// (serveRetrieval's "decisions"): a group of it is the providers that
// can serve the API and list the model (servesKind).
const KindDecision = "decision"

// decisionModels are the models OpenAI's Decisions API takes
// (openai-python's DecisionCreateParams.model: gpt-6-luna alone), served
// by a provider that can serve the API even when its list of models to
// chat with leaves them out.
var decisionModels = []string{"gpt-6-luna"}

// canDecide is whether p can serve OpenAI's Decisions API: OpenAI's own
// API with a key (a ChatGPT sign-in's backend has no such route), Azure
// OpenAI, which serves it on its v1 API, or another owl, which routes
// it on. A relay or a plugin, whatever models it lists, is none.
func CanDecide(p provider.Provider) bool {
	if p.IsPlugin() {
		return false
	}
	if p.IsRemoteOwl() || p.IsAzure() {
		return true
	}
	return p.Account == nil && p.Key != "" && provider.HostOf(p.Base(provider.Chat)) == "api.openai.com"
}

// servesDecision is servesKind's for the Decisions API: a provider that
// can serve it with the model on its list, or an OpenAI key asked for a
// model the API takes. Azure's ids are its deployments' and another
// owl's are its own, so each has the model when its list says so.
func ServesDecision(p provider.Provider, model string) bool {
	if !CanDecide(p) {
		return false
	}
	if !offChatList(p, model) {
		return true
	}
	return slices.Contains(decisionModels, model) && !p.IsAzure() && !p.IsRemoteOwl()
}
