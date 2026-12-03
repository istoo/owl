package media

import (
	"net/url"
	"slices"
	"strings"

	"github.com/istoo/owl/internal/catalog"
	"github.com/istoo/owl/internal/provider"
)

// minimaxVideoModels are the H3 models, in the vendor's order. They make
// videos only: none of them is ever a chat model.
var minimaxVideoModels = []catalog.Model{
	{ID: "MiniMax-H3", Name: "MiniMax H3"},
	{ID: "MiniMax-H3-Highspeed", Name: "MiniMax H3 Highspeed"},
	{ID: "MiniMax-H3-Lite", Name: "MiniMax H3 Lite"},
	{ID: "MiniMax-H3-Max", Name: "MiniMax H3 Max"},
}

// isMiniMaxHost is whether host is MiniMax's API. A var so tests can point a
// MiniMax provider at a fake server, as isArk does.
var IsMiniMaxHost = func(host string) bool {
	switch strings.ToLower(host) {
	case "api.minimax.io", "api.minimaxi.com", "api.minimax.cn":
		return true
	}
	return false
}

// minimaxHost is scheme://host of the MiniMax API p's key is for, from its
// Chat, Anthropic or Responses base: "" when p isn't MiniMax's.
func MinimaxHost(p provider.Provider) string {
	for _, base := range []string{p.Base(provider.Chat), p.Base(provider.Anthropic), p.Base(provider.Responses)} {
		u, err := url.Parse(strings.TrimSpace(base))
		if err != nil || u.Host == "" || !IsMiniMaxHost(u.Host) {
			continue
		}
		return u.Scheme + "://" + u.Host
	}
	return ""
}

// filmsMiniMax is whether p is a MiniMax API key, which makes videos with
// the H3 models: not a subscription's account, another owl or a plugin.
func FilmsMiniMax(p provider.Provider) bool {
	return p.Account == nil && !p.IsRemoteOwl() && !p.IsPlugin() && MinimaxHost(p) != ""
}

// minimaxVideomakers are the H3 models as p's.
func minimaxVideomakers(p provider.Provider) []catalog.Model {
	out := slices.Clone(minimaxVideoModels)
	for i := range out {
		out[i].Provider, out[i].Films = p.ID, true
	}
	return out
}

// makesMiniMaxVideo is whether model is one of p's H3 models.
func MakesMiniMaxVideo(p provider.Provider, model string) bool {
	return FilmsMiniMax(p) && slices.ContainsFunc(minimaxVideoModels, func(m catalog.Model) bool { return m.ID == model })
}
